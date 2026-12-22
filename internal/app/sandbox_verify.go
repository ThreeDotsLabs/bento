package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/creack/pty"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/isolation"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/docker"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/inspect"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/netgate"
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
		self := a.SelfBinary
		a.verifyMacWith(sp, func(ctx context.Context, s *sandboxStart, tools verifyTools, on func(probe.Attempt)) (probe.Result, error) {
			return a.runVerifyMac(ctx, s, self, tools, on)
		})
		return
	}
	if !sp.Sandbox.Type.Containers() {
		why := "Verify runs in a space's sandbox: this one has none."
		a.sbx.verify[spaceID] = VerifyState{At: a.now(), Problem: why}
		if a.sbx.verifyRuns == nil {
			a.sbx.verifyRuns = map[core.ID]macVerifyRun{}
		}
		a.sbx.verifyRuns[spaceID] = macVerifyRun{run: isolation.Run{State: isolation.Failed, Of: sp.Name, Space: sp.Name, At: a.now(), Err: why}}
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
		worktree: dir, startDir: dir, settings: settingsSnapshot(a.State.Sandboxing), det: a.sbx.detection, detected: a.sbx.detected,
		vmBusy: sb.Type == core.SandboxVM && a.vmRunsOthers(sp, core.ID("verify-"+string(spaceID))),
	}
	if a.hooks != nil {
		host, _ := a.bentoInContainer(sb)
		s.bootBase = fmt.Sprintf("http://%s:%d", host, a.hooks.Port())
	}
	tools := a.verifyTools(sp, s.paneID, s.bootBase)
	a.sbx.verify[spaceID] = VerifyState{Running: true}
	ctx, on, end := a.startMacVerifyRun(sp, wt, sb, 3*time.Minute)
	a.background(func() {
		res, err := a.runVerify(ctx, s, tools, on)
		a.post(func() {
			tools.drop()
			end(res, err)
		})
	})
}

func (a *App) verifyMacWith(sp core.Space, run func(ctx context.Context, s *sandboxStart, tools verifyTools, on func(probe.Attempt)) (probe.Result, error)) {
	s := a.macStart(sp, sandbox.KindVerify)
	base := ""
	if a.hooks != nil {
		base = a.hooks.Base()
	}
	tools := a.verifyTools(sp, s.paneID, base)
	a.sbx.verify[sp.ID] = VerifyState{Running: true}
	ctx, on, end := a.startMacVerifyRun(sp, s.wt, s.sb, 2*time.Minute)
	a.background(func() {
		res, err := run(ctx, s, tools, on)
		a.post(func() {
			tools.drop()
			end(res, err)
		})
	})
}

func verifyResult(s *sandboxStart, attempts []probe.Attempt, socket bool) probe.Result {
	sandbox.Judge(attempts, s.sb, s.sp.Name)
	return probe.Sum(attempts, socket)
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
	if a.hooks == nil || base == "" || !a.agentsGetTools(sp.Sandbox) {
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

func (a *App) runVerify(ctx context.Context, s *sandboxStart, tools verifyTools, on func(probe.Attempt)) (probe.Result, error) {
	if a.hooks == nil {
		return probe.Result{}, errors.New("bento's receiver isn't running, and the checks get what to try from it.")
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
	if pending := sandbox.Ungranted(verifyAsked(s), s.sp, fingerprint, s.settings, sandboxAllowed(s.sp, s.settings)); len(pending) > 0 {
		return probe.Result{}, notApproved(pending[0])
	}
	if err := a.ensureImage(ctx, eng, imgRef, build, fingerprint, func(func(*core.PaneSandbox)) {}); err != nil {
		return probe.Result{}, err
	}
	imgRef, toolsVolume, toolsPaths, toolsEnv, err := a.spaceExtras(ctx, s, eng, imgRef, info.Arch)
	if err != nil {
		return probe.Result{}, err
	}
	helper, err := a.ensureHelper(ctx, eng, info.Arch, imgRef, s.settings.InstallID)
	if err != nil {
		return probe.Result{}, err
	}
	who, err := a.imageUser(ctx, eng, imgRef, s.sb.Image.User, helper, s.settings.InstallID)
	if err != nil {
		return probe.Result{}, err
	}
	facts, err := a.sandboxFacts(s, g, main, who, helper, "", info)
	if err != nil {
		return probe.Result{}, err
	}
	facts.ToolsVolume, facts.ToolsPaths, facts.ToolsEnv, facts.ToolsAt = toolsVolume, toolsPaths, toolsEnv, s.toolsAt

	local, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return probe.Result{}, failedThen(noVerifyPort, err)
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
	if sandbox.NetworkRuns(s.sb) == core.NetHost {
		host = "127.0.0.1"
	}
	defer verifyNetwork(&req, s.sb)()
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
		_, err := a.installFirewall(context.Background(), eng, id, imgRef, *rules, facts, "")
		return err
	}
	bootTok := a.hooks.SetBoot(payload, before)
	defer a.dropBoot(bootTok)
	facts.BentoEnv = []string{"BENTO_BOOT_URL=" + s.bootBase + "/boot/" + bootTok}
	plan, err := sandbox.Build(s.sb, facts)
	if err != nil {
		return probe.Result{}, err
	}
	var binds bindCheck
	plan.Mounts, binds, _ = heldBinds(a.Files, plan.Mounts)
	if s.sb.Type == core.SandboxVM {
		if plan, err = a.vmCover(ctx, s, plan); err != nil {
			return probe.Result{}, err
		}
	}
	if plan.Firewall != nil && !a.firewallReady() {
		return probe.Result{}, errors.New(noFirewallYet(plan.Firewall))
	}
	if err := a.prepareVolumes(ctx, eng, s, plan, who, helper.volume, func(func(*core.PaneSandbox)) {}); err != nil {
		return probe.Result{}, err
	}
	noSocket := ""
	if s.sb.Docker == core.DockerSocket {
		gid, err := a.socketGID(ctx, eng, imgRef, helper.volume, s.settings.InstallID)
		if gid != "" {
			plan.GroupAdd = []string{gid}
		}
		noSocket = errorText(err)
	}
	name := fmt.Sprintf("bento-verify-%d", a.now().UnixMilli()%100000)
	if err := binds.again(a.Files, plan.Mounts); err != nil {
		return probe.Result{}, err
	}
	id, err := eng.Create(ctx, name, binds.forEngine(plan, s.sb.Type == core.SandboxVM), sandbox.TermSize{Cols: 80, Rows: 24})
	if err != nil {
		return probe.Result{}, failedThen("The check's container wasn't created."+oswords.Say(docker.Hint(err)), sandboxSaidErr("docker", err))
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
		return probe.Result{}, failedThen("The check's container didn't start."+oswords.Say(docker.Hint(err)), sandboxSaidErr("docker", err))
	}
	feed, waited := probe.NewFeed(on), make(chan struct{})
	crash.Go("reading the sandbox's attempts", func() { followAttempts(ctx, eng, id, feed, waited) })
	code, err := eng.Wait(ctx, id)
	close(waited)
	if err != nil {
		return probe.Result{}, failedThen("bento lost the check's container while it ran.", sandboxSaidErr("docker", err))
	}
	out, err := eng.Logs(ctx, id)
	if err != nil {
		return probe.Result{}, failedThen("bento couldn't read what the check's container printed.", sandboxSaidErr("docker", err))
	}
	feed.Read(out)
	attempts, err := readAttempts(out, containerEnded(code))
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
	res := verifyResult(s, attempts, s.sb.Docker == core.DockerSocket)
	if noSocket != "" {
		res.Sentence = strings.TrimSpace(res.Sentence + " " + noSocket)
	}
	return res, nil
}

func verifyAsked(s *sandboxStart) core.Sandbox {
	sb := s.sb
	sb.Image.OwnClaude = s.sp.Sandbox.Image.OwnClaude
	return sb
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

func readAttempts(out, ended string) ([]probe.Attempt, error) {
	for _, line := range strings.Split(out, "\n") {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), probe.Prefix); ok {
			var a []probe.Attempt
			if err := json.Unmarshal([]byte(rest), &a); err != nil {
				return nil, verifyFailed{text: "bento couldn't read what its check reported.", quiet: fullStop(sentenceCap(said.Of(err))), out: keepTail(out)}
			}
			return a, nil
		}
	}
	f := noAttempts(out, ended)
	f.out = keepTail(out)
	return nil, f
}

func noAttempts(out, ended string) verifyFailed {
	why := said.Why(out)
	switch {
	case strings.HasPrefix(why, "panic: ") || strings.HasPrefix(why, "fatal error: "):
		return verifyFailed{text: "bento's check crashed before it tried anything.", said: why}
	case why != "":
		return verifyFailed{text: "bento's check didn't report what it tried.", said: why}
	case ended == "":
		return verifyFailed{text: "bento's check ended without reporting what it tried, and said nothing."}
	}
	return verifyFailed{text: "bento's check didn't report what it tried.", quiet: ended}
}

type verifyFailed struct {
	text, said, quiet string
	out               string
}

func (e verifyFailed) Error() string {
	switch {
	case e.said != "":
		return e.text + " It said: " + e.said
	case e.quiet != "":
		return e.text + " " + e.quiet
	}
	return e.text
}

func containerEnded(code int) string {
	switch {
	case code == 0:
		return ""
	case code == 137:
		return "It was killed (exit code 137), as when its container runs out of memory, and said nothing."
	case code > 128:
		return fmt.Sprintf("It was stopped by signal %d (exit code %d) and said nothing.", code-128, code)
	}
	return fmt.Sprintf("It ended with exit code %d and said nothing.", code)
}

func programExit(err error) string {
	if err == nil {
		return ""
	}
	return sentenceCap(programEnded("it", err))
}

const noVerifyPort = "bento couldn't open the port the checks try to reach."

func keepTail(out string) string {
	if len(out) > verifyOutputKept {
		return out[len(out)-verifyOutputKept:]
	}
	return out
}

const verifyOutputKept = 16 << 10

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

func verifyNetwork(req *probe.Request, sb core.Sandbox) func() {
	req.WebHTTPS = net.JoinHostPort(probe.Website, "443")
	req.WebHTTP = net.JoinHostPort(probe.Website, "80")
	req.Metadata = probe.MetadataAddr
	req.ListedPort = sandbox.ListedTry(sb)
	req.DNS = probe.Website
	req.ListedSite = listedSiteTry(sb)
	host, port, err := net.SplitHostPort(req.ListedPort)
	if err != nil {
		return func() {}
	}
	switch host {
	case "127.0.0.1", "localhost", "host.docker.internal", "host.lima.internal":
		if l, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", port)); err == nil {
			crash.Go("checking the sandbox network", func() { acceptAll(l) })
			return func() { _ = l.Close() }
		}
	}
	return func() {}
}

func listedSiteTry(sb core.Sandbox) string {
	if !listedAddresses(sb) {
		return ""
	}
	for _, e := range sb.Except {
		host, port := netgate.ListedEntry(e.Address)
		if port != 443 || strings.HasPrefix(host, "*.") || strings.Contains(host, "/") {
			continue
		}
		if a, err := netip.ParseAddr(host); err == nil {
			return net.JoinHostPort(a.String(), "443")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		addrs, err := net.DefaultResolver.LookupNetIP(ctx, "ip4", host)
		cancel()
		if err == nil && len(addrs) > 0 {
			return net.JoinHostPort(addrs[0].String(), "443")
		}
	}
	return ""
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
