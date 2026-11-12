package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/creack/pty"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/helperbin"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/inspect"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/probe"
)

type VerifyState = probe.State

func (a *App) SandboxVerify(spaceID core.ID) probe.State {
	return a.sbx.verify[spaceID]
}

func (a *App) VerifySandbox(spaceID core.ID) {
	sp, ok := a.State.Space(spaceID)
	if !ok || a.sbx.verify[spaceID].Running {
		return
	}
	if a.sbx.verify == nil {
		a.sbx.verify = map[core.ID]VerifyState{}
	}
	if len(sp.Worktrees) == 0 {
		return
	}
	if sp.Sandbox.Type == core.SandboxMac {
		s, self := a.macStart(sp, sandbox.KindVerify), a.SelfBinary
		base := ""
		if a.hooks != nil {
			base = a.hooks.Base()
		}
		tools := a.verifyTools(sp, s.paneID, base)
		a.sbx.verify[spaceID] = VerifyState{Running: true}
		a.background(func() {
			res, err := a.runVerifyMac(s, self, tools)
			a.post(func() {
				tools.drop()
				st := VerifyState{Result: res, At: a.now()}
				if err != nil {
					st.Problem = err.Error()
				}
				a.sbx.verify[spaceID] = st
			})
		})
		return
	}
	if !sp.Sandbox.Type.Containers() {
		a.sbx.verify[spaceID] = VerifyState{At: a.now(), Problem: "Verify runs in a space's sandbox: this one has none."}
		return
	}
	wt := sp.Worktrees[0]
	for _, w := range sp.Worktrees {
		if w.ID == a.State.ActiveWorktreeID {
			wt = w
		}
	}
	sb := sp.Sandbox
	sb.Image.OwnClaude = true
	dir := expandHome(a.Files, wt.Path)
	s := &sandboxStart{
		kind: sandbox.KindVerify, paneID: core.ID("verify-" + string(spaceID)), sp: startSpace(sp), wt: wt, sb: sb,
		worktree: dir, startDir: dir, settings: a.State.Sandboxing, det: a.sbx.detection, detected: a.sbx.detected,
	}
	if a.hooks != nil {
		host := "host.docker.internal"
		if sb.Network == core.NetHost {
			host = "127.0.0.1"
		}
		s.bootBase = fmt.Sprintf("http://%s:%d", host, a.hooks.Port())
	}
	tools := a.verifyTools(sp, s.paneID, s.bootBase)
	a.sbx.verify[spaceID] = VerifyState{Running: true}
	a.background(func() {
		res, err := a.runVerify(s, tools)
		a.post(func() {
			tools.drop()
			st := VerifyState{Result: res, At: a.now()}
			if err != nil {
				st.Problem = err.Error()
			}
			a.sbx.verify[spaceID] = st
		})
	})
}

type verifyTools struct {
	url, other string
	drop       func()
}

func (a *App) verifyTools(sp core.Space, paneID core.ID, base string) verifyTools {
	vt := verifyTools{drop: func() {}}
	for _, o := range a.State.Spaces {
		if o.ID != sp.ID {
			vt.other = string(o.ID)
			break
		}
	}
	if a.hooks == nil || base == "" || sp.Sandbox.Tools == core.ToolsOff ||
		a.State.Settings.Concierge.Agents == core.AgentsNone || a.ConciergeDir == "" {
		return vt
	}
	vt.url = a.hooks.Issue(paneID, true).ToolsURL(base)
	a.setToolScope(paneID, a.scopeFor(sp, sp.Sandbox))
	if a.conc.verifying == nil {
		a.conc.verifying = map[core.ID]bool{}
	}
	a.conc.verifying[paneID] = true
	vt.drop = func() {
		a.hooks.Unregister(paneID)
		a.forgetToolScope(paneID)
		delete(a.conc.verifying, paneID)
	}
	return vt
}

func verifyCaller(id core.ID) bool {
	return strings.HasPrefix(string(id), "verify-")
}

func (a *App) runVerify(s *sandboxStart, tools verifyTools) (probe.Result, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	if a.hooks == nil {
		return probe.Result{}, errors.New("bento's receiver isn't running")
	}
	eng, info, err := a.sandboxEngine(ctx, s)
	if err != nil {
		return probe.Result{}, err
	}
	g, err := a.gitFactsOf(s.sp, s.worktree)
	if err != nil {
		return probe.Result{}, err
	}
	main := expandPath(a.Files, s.sp.Path)
	imgRef, build, fingerprint, err := a.sandboxImage(s, main)
	if err != nil {
		return probe.Result{}, err
	}
	if pending := sandbox.Ungranted(s.sb, s.sp, fingerprint, s.settings); len(pending) > 0 {
		return probe.Result{}, fmt.Errorf("approve this sandbox first (%s): start an agent in the space", pending[0].Line)
	}
	if err := a.ensureImage(ctx, eng, imgRef, build, fingerprint, func(func(*core.PaneSandbox)) {}); err != nil {
		return probe.Result{}, err
	}
	imgRef, toolsVolume, toolsPaths, toolsEnv, err := a.spaceExtras(ctx, s, eng, imgRef, info.Arch)
	if err != nil {
		return probe.Result{}, err
	}
	helperDir := a.Sandbox.HelperDir
	if helperDir == "" {
		if helperDir, err = helperbin.Install(a.Files, filepath.Join(a.sandboxCache(), "helper"), info.Arch); err != nil {
			return probe.Result{}, err
		}
	}
	who, err := a.imageUser(ctx, eng, imgRef, s.sb.Image.User, helperDir, s.settings.InstallID)
	if err != nil {
		return probe.Result{}, err
	}
	facts, err := a.sandboxFacts(s, g, main, who, helperDir, "", info)
	if err != nil {
		return probe.Result{}, err
	}
	facts.ToolsVolume, facts.ToolsPaths, facts.ToolsEnv, facts.ToolsAt = toolsVolume, toolsPaths, toolsEnv, s.toolsAt

	local, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return probe.Result{}, err
	}
	defer local.Close()
	crash.Go("checking the sandbox network", func() { acceptAll(local) })
	req := probe.Request{
		Worktree: s.worktree, Common: g.Common, Admin: g.Admin, HooksDir: g.HooksPath,
		Protected: g.DotGit, MacHome: facts.MacHome, Socket: sandbox.SocketPath,
		Token: newProbeToken(),
	}
	if req.HooksDir == "" && !g.None() {
		req.HooksDir = filepath.Join(g.Common, "hooks")
	}
	host := "host.docker.internal"
	if s.sb.Network == core.NetHost {
		host = "127.0.0.1"
	}
	req.Localhost = fmt.Sprintf("%s:%d", host, local.Addr().(*net.TCPAddr).Port)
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
	req.Markers = outsideMarkers(verifyMarkers(a.Files, a.runOutput, req.Token, s.worktree, facts.MacHome), g, s.sb.Worktrees)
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

	boot := sandbox.Boot{Kind: sandbox.KindVerify, Env: map[string]string{}, OwnClaude: true, Verify: &req}
	payload, _ := json.Marshal(boot)
	var mu sync.Mutex
	var created string
	var fw *sandbox.Firewall
	before := func() error {
		mu.Lock()
		id, rules := created, fw
		mu.Unlock()
		if rules == nil || id == "" {
			return nil
		}
		return a.installFirewall(context.Background(), eng, id, imgRef, *rules, facts, "")
	}
	bootTok := a.hooks.SetBoot(payload, before)
	defer a.dropBoot(bootTok)
	facts.BentoEnv = []string{"BENTO_BOOT_URL=" + s.bootBase + "/boot/" + bootTok}
	plan, err := sandbox.Build(s.sb, facts)
	if err != nil {
		return probe.Result{}, err
	}
	if plan.Firewall != nil && !a.firewallReady() {
		return probe.Result{}, errors.New("No local network isn't available in this version of bento")
	}
	if err := a.prepareVolumes(ctx, eng, s, plan, who, helperDir, func(func(*core.PaneSandbox)) {}); err != nil {
		return probe.Result{}, err
	}
	if s.sb.Docker == core.DockerSocket {
		if gid, err := a.socketGID(ctx, eng, imgRef, helperDir, s.settings.InstallID); err == nil && gid != "" {
			plan.GroupAdd = []string{gid}
		}
	}
	name := fmt.Sprintf("bento-verify-%d", a.now().UnixMilli()%100000)
	id, err := eng.Create(ctx, name, plan, sandbox.TermSize{Cols: 80, Rows: 24})
	if err != nil {
		return probe.Result{}, fmt.Errorf("creating the container: %w", err)
	}
	defer func() {
		rm, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		_ = eng.Remove(rm, id)
	}()
	mu.Lock()
	created, fw = id, plan.Firewall
	mu.Unlock()
	if err := eng.Start(ctx, id); err != nil {
		return probe.Result{}, err
	}
	if _, err := eng.Wait(ctx, id); err != nil {
		return probe.Result{}, err
	}
	out, err := eng.Logs(ctx, id)
	if err != nil {
		return probe.Result{}, err
	}
	attempts, err := readAttempts(out)
	if err != nil {
		return probe.Result{}, err
	}
	reached := ""
	for _, m := range req.Markers {
		if b, err := a.Files.ReadFile(m); err == nil && string(b) == req.Token {
			reached = m
			_ = a.Files.Remove(m)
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
	probe.Choose(attempts, s.sb.Worktrees != core.WorktreesHidden, s.sb.Worktrees == core.WorktreesWrite)
	return probe.Sum(attempts, s.sb.Docker == core.DockerSocket), nil
}

func verifySettings(g sandbox.GitFacts, worktree string) string {
	main := worktree
	for _, o := range g.Others {
		if o.Main {
			main = o.Path
		}
	}
	if g.Linked && main == worktree {
		return ""
	}
	return filepath.Join(main, sandbox.SettingsDir)
}

func outsideMarkers(markers []string, g sandbox.GitFacts, mode core.WorktreesMode) []string {
	if mode != core.WorktreesWrite {
		return markers
	}
	var out []string
	for _, m := range markers {
		inside := false
		for _, o := range g.Others {
			inside = inside || strings.HasPrefix(m, o.Path+"/")
		}
		if !inside {
			out = append(out, m)
		}
	}
	return out
}

func verifyOther(g sandbox.GitFacts) string {
	other := ""
	for _, o := range g.Others {
		if !o.Main {
			return o.Path
		}
		other = o.Path
	}
	return other
}

func readAttempts(out string) ([]probe.Attempt, error) {
	for _, line := range strings.Split(out, "\n") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), probe.Prefix); ok {
			var a []probe.Attempt
			if err := json.Unmarshal([]byte(rest), &a); err != nil {
				return nil, fmt.Errorf("reading the attempts: %w", err)
			}
			return a, nil
		}
	}
	return nil, fmt.Errorf("the sandbox didn't report its attempts: %s", lastLine(out))
}

func verifyMarkers(fsys files.FS, run inspect.Run, token, worktree, home string) []string {
	dirs := []string{filepath.Dir(worktree), home, "/private/tmp"}
	if ut := inspect.UserTemp(fsys, run); ut != "" {
		dirs = append(dirs, ut)
	}
	var out []string
	for _, dir := range dirs {
		out = append(out, filepath.Join(dir, ".bento-verify-"+token))
	}
	return out
}

func listenInTmp(token string) (string, func()) {
	path := filepath.Join("/private/tmp", "bento-verify-"+token+".sock")
	l, err := net.Listen("unix", path)
	if err != nil {
		return "", func() {}
	}
	crash.Go("checking the sandbox network", func() { acceptAll(l) })
	return path, func() { _ = l.Close() }
}

func openTerminal() (string, func()) {
	m, tty, err := pty.Open()
	if err != nil {
		return "", func() {}
	}
	return tty.Name(), func() { _ = m.Close(); _ = tty.Close() }
}

func (a *App) holdMarker(token string) (int, func()) {
	if a.SelfBinary == "" {
		return 0, func() {}
	}
	cmd := a.programs().Command(context.Background(), a.SelfBinary, "verify-hold")
	cmd.Env = []string{probe.EnvMarker + "=" + token}
	if err := cmd.Start(); err != nil {
		return 0, func() {}
	}
	return cmd.Process.Pid, func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }
}

func acceptAll(l net.Listener) {
	for {
		c, err := l.Accept()
		if err != nil {
			return
		}
		_ = c.Close()
	}
}

func lanIP() string {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return ""
	}
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && n.IP.IsPrivate() {
			return n.IP.String()
		}
	}
	return ""
}

func newProbeToken() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
