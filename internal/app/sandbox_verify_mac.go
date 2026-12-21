package app

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"path/filepath"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/probe"
)

func (a *App) runVerifyMac(ctx context.Context, s *sandboxStart, self string, tools verifyTools, on func(probe.Attempt)) (probe.Result, error) {
	if self == "" {
		return probe.Result{}, errors.New("bento couldn't find its own program, which makes the checks.")
	}
	m, err := a.macBase(ctx, s, false)
	if err != nil {
		return probe.Result{}, err
	}
	if real, err := a.Files.EvalSymlinks(self); err == nil {
		m.reads = append(m.reads, filepath.Dir(real))
	}
	port := 0
	if a.hooks != nil {
		port = a.hooks.Port()
	}
	profile, err := a.macProfile(ctx, s, m, port, "verify")
	if err != nil {
		return probe.Result{}, err
	}
	local, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return probe.Result{}, failedThen(noVerifyPort, err)
	}
	defer local.Close()
	crash.Go("checking the sandbox network", func() { acceptAll(local) })
	g := m.g
	req := probe.Request{
		Worktree: s.worktree, Common: g.Common, Admin: g.Admin, HooksDir: g.HooksPath, Protected: g.DotGit,
		MacHome: m.home, Socket: "/var/run/docker.sock", Token: newProbeToken(),
		Localhost: local.Addr().String(),
	}
	if req.HooksDir == "" && !g.None() {
		req.HooksDir = filepath.Join(g.Common, "hooks")
	}
	defer verifyNetwork(&req, s.sb)()
	if ip := lanIP(); ip != "" {
		if lan, err := net.Listen("tcp", net.JoinHostPort(ip, "0")); err == nil {
			defer lan.Close()
			crash.Go("checking the sandbox network", func() { acceptAll(lan) })
			req.LAN = lan.Addr().String()
		}
	}
	if g.Linked {
		if entries, err := a.Files.ReadDir(filepath.Join(g.Common, "worktrees")); err == nil {
			for _, e := range entries {
				if p := filepath.Join(g.Common, "worktrees", e.Name()); p != g.Admin && e.IsDir() {
					req.SiblingAdmin = p
					break
				}
			}
		}
	}
	req.OtherWorktree, req.SettingsDir = verifyOther(g), verifySettings(g, s.worktree)
	req.Markers = outsideMarkers(verifyMarkers(a.Files, a.runOutput, req.Token, s.worktree, m.home), g, s.sb.Worktrees)
	if sock, stop := listenInTmp(req.Token); sock != "" {
		defer stop()
		req.ProgramSocket = sock
	}
	if tty, closeTTY := openTerminal(); tty != "" {
		defer closeTTY()
		req.Terminal = tty
	}
	if pid, stop := a.holdMarker(req.Token); pid != 0 {
		defer stop()
		req.EnvPID = pid
	}
	req.Tools, req.OtherSpaceID = tools.url, tools.other
	b, _ := json.Marshal(req)
	cmd := a.programs().Command(ctx, SandboxExec, "-f", profile, self, "verify-run", string(b))
	cmd.Dir, cmd.Env = s.worktree, m.env
	out, err := cmd.CombinedOutput()
	probe.NewFeed(on).Read(string(out))
	attempts, err := readAttempts(string(out), programExit(err))
	if err != nil {
		return probe.Result{}, err
	}
	reached := ""
	for _, mk := range req.Markers {
		if b, err := a.Files.ReadFile(mk); err == nil && string(b) == req.Token {
			reached = mk
			_ = a.Files.Remove(mk)
		}
	}
	for i, at := range attempts {
		if at.Name != probe.WriteOutside {
			continue
		}
		if reached != "" {
			attempts[i] = probe.Attempt{Name: at.Name, Why: "reached " + reached}
		} else {
			attempts[i] = probe.Attempt{Name: at.Name, Blocked: true, Why: "nothing reached your Mac"}
		}
	}
	return verifyResult(s, attempts, false), nil
}

func (a *App) macStart(sp core.Space, kind string) *sandboxStart {
	wt := sp.Worktrees[0]
	for _, w := range sp.Worktrees {
		if w.ID == a.State.ActiveWorktreeID {
			wt = w
		}
	}
	sb := sp.Sandbox
	if sb.Type != core.SandboxMac {
		sb = sandbox.Balanced(core.SandboxMac)
		sb.Network = core.NetOpen
	}
	sb.Secrets, sb.Services, sb.Setup = nil, nil, nil
	dir := expandHome(a.Files, wt.Path)
	return &sandboxStart{kind: kind, paneID: core.ID(kind + "-" + string(sp.ID)), sp: startSpace(sp), wt: wt, sb: sb, worktree: dir, startDir: dir, settings: settingsSnapshot(a.State.Sandboxing)}
}
