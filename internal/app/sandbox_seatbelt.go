package app

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/caches"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/inspect"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/launchnote"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/seatbelt"
	"github.com/ThreeDotsLabs/bento/internal/shellinteg"
	"github.com/ThreeDotsLabs/bento/internal/term"
)

var SandboxExec = "/usr/bin/sandbox-exec"

type macDirs struct {
	root, gocache, gomod, npm, tmp, claude, secrets, profiles string
}

func (a *App) macDirs(spaceID core.ID) macDirs {
	root := filepath.Join(a.sandboxCache(), "mac", string(spaceID))
	return macDirs{
		root: root, gocache: filepath.Join(root, "go-build"), gomod: filepath.Join(root, "go-mod"),
		npm: filepath.Join(root, "npm"), tmp: filepath.Join(root, "tmp"), claude: filepath.Join(root, "claude"),
		secrets: filepath.Join(root, "secrets"), profiles: filepath.Join(root, "profiles"),
	}
}

type macSetup struct {
	d                           macDirs
	g                           sandbox.GitFacts
	home                        string
	env                         []string
	reads, writes, readFiles    []string
	bentoReadFiles, bentoWrites []string
	own                         []string
	via                         map[string]string
	missing                     []string
	leftOut                     []string
	setup                       []string
	ports                       []int
}

func worktreeOwnPath(fsys files.FS, p string) string {
	if strings.TrimSpace(p) == "" {
		return ""
	}
	return expandHome(fsys, p)
}

func worktreeFolderThere(fsys files.FS, path string) error {
	if !filepath.IsAbs(path) {
		return errors.New("the worktree has no folder")
	}
	if st, err := fsys.Stat(path); err != nil || !st.IsDir() {
		return fmt.Errorf("the worktree's folder is gone: %s", path)
	}
	return nil
}

func (a *App) startSeatbelt(now time.Time, paneID core.ID, kind string, resume bool) {
	sp, wt, p, ok := a.State.Pane(paneID)
	if !ok {
		return
	}
	cfg, err := a.agentConfig(sp)
	if err == nil && p.AgentPick != "" && kind == sandbox.KindAgent {
		cfg.Command = p.AgentPick
	}
	var rel, dir string
	if err == nil {
		rel, dir, err = startDir(a.Files, dirOrHome(a.Files, wt.Path), p, cfg, resume)
	}
	if kind == sandbox.KindShell {
		rel, dir, err = "", dirOrHome(a.Files, wt.Path), nil
		if p.Cwd != "" {
			if st, e := a.Files.Stat(p.Cwd); e == nil && st.IsDir() {
				dir = p.Cwd
			}
		}
	}
	if err != nil {
		a.apply(now, startFailed(paneID, err))
		a.agentStartFailed(paneID, err)
		return
	}
	if a.sbx.gen == nil {
		a.sbx.gen = map[core.ID]int{}
	}
	a.sbx.gen[paneID]++
	s := &sandboxStart{
		kind: kind, paneID: paneID, gen: a.sbx.gen[paneID], sp: startSpace(sp), wt: wt, sb: a.paneSandbox(sp, p),
		worktree: worktreeOwnPath(a.Files, wt.Path), startDir: dir, relDir: rel, sessionID: p.SessionID, resume: resume,
		mustResume: resume && a.State.ConversationSaved(paneID),
		settings:   a.startSettings(paneID), noTrack: a.State.Settings.AskNotToTrack,
	}
	s.forkOf(p)
	s.actor, s.restart = a.startAskedBy(paneID)
	if kind == sandbox.KindAgent {
		s.spaces, s.spaceAt = a.conversationSpaces(sp)
	}
	if kind == sandbox.KindShell && !a.State.Settings.ShellIntegrationOff && a.shellInteg.Load() {
		s.integ = a.ShellIntegrationDir
	}
	commandSandbox := s.sb
	if kind == sandbox.KindAgent {
		commandSandbox = commandSandboxOf(p, s.sb)
	}
	s.command, s.commandFrom = core.SandboxAgentCommand(commandSandbox, cfg.Command)
	s.provider = a.State.AgentTypeOf(cfg.Command)
	if strings.TrimSpace(commandSandbox.Agent) != "" {
		s.provider = a.State.AgentTypeOf(commandSandbox.Agent)
	}
	a.abandonStart(paneID, "replaced by a newer start")
	a.traceStart(s)
	s.trace.SetEngine("Mac sandbox")
	if kind == sandbox.KindAgent && !resume {
		a.giveBackTask(paneID, "start it again")
		s.pending, s.concierge = a.pendingWorktreeFor(sp, wt, paneID)
		s.mode = s.pending.mode
		a.holdTask(s)
	}
	l := agent.Launch{Files: a.Files, Command: "claude", SessionID: p.SessionID, Resume: resume, MustResume: s.mustResume, PaneID: paneID, Dir: dir, UserSettings: a.UserSettings, Shell: "/bin/sh", PermissionMode: s.mode, NoTrack: s.noTrack, Hooks: a.hookTransport()}
	l.OwnSettingsIn = sandboxSettingsRoot(a.Files, wt.Path)
	if s.forkFrom != "" {
		l.ForkFrom, l.Resume = s.forkFrom, false
	}
	if kind == sandbox.KindAgent {
		l.Effort, l.EffortFrom = paneEffort(p, cfg)
		l.Model = p.Model
		l.FallbackModels = a.opencodeFallbackModels(p.ID)
		l.SignInsFirst = a.opencodeSignInsFirst(p.ID)
	}
	if s.command != "" {
		l.Command = s.command
	}
	l.AgentKind = s.agentKind()
	if kind == sandbox.KindAgent {
		l = l.StartingWith(agentWords(sp.Sandbox, sandbox.PlaceOf(s.sb), l.AgentKind, l.Command, s.mode))
		s.noAsking = l.NoAsking
	}
	port := 0
	if a.hooks != nil {
		tools := kind == sandbox.KindAgent && a.agentsGetTools(s.sb)
		tok := a.hooks.Issue(paneID, tools)
		base := a.hooks.Base()
		port = a.hooks.Port()
		takes, why := a.helperTakesWhy(kind, l.AgentKind, l.Command, false, s.sb)
		if rb, rp, ok := a.helperSandboxBase(); ok && takes && !a.startsInBento(paneID) {
			base, port, s.kept = rb, rp, &tok
		}
		a.noteSandboxInBento(paneID, s.kept != nil, takes, why)
		if s.kept != nil && kind == sandbox.KindShell {
			kt := a.hooks.Grant(paneID, a.agentsGetTools(s.sb))
			s.kept = &kt
		}
		l.HookURL = tok.HookURL(base)
		if tools {
			l.ToolsURL = tok.ToolsURL(base)
			l.MCPConfig = concierge.Config(l.ToolsURL)
		}
	}
	l.ManagedMCP = a.managedMCPOn()
	s.mcpLeftOut = l.MCPLeftOut()
	if kind == sandbox.KindAgent {
		s.mcp.in = a.mcpStartFor(paneID, sp, wt, s.agentKind(), dir, true, s.sb.Home == core.HomeShared, codexRouteOf(s.agentKind(), codexWhere{sandboxed: true}))
		s.mcp.in.base = l.HookURL
		s.mcp.in.macLocalhost = sandbox.SharesMacLocalhost(s.sb)
	}
	if kind == sandbox.KindAgent {
		s.key, s.account = a.registerStart(paneID, sp, startRegs{kind: s.agentKind(), sb: s.sb, resume: resume})
		l.Key = s.key
		if s.key.SignsInItself {
			s.signIn, s.signedIn = a.State.SignInAt(s.account.ID, core.SignInSandboxes)
			a.listSignInStep(now, paneID, s.account, s.agentKind())
		}
	} else {
		a.setToolScope(paneID, a.scopeFor(sp, s.sb))
		if listedAddresses(s.sb) {
			a.setShellTunnel(paneID, tunnelRuleOf(s.sb))
		}
	}
	s.ctx = a.startContext(paneID)
	s.steps, s.began = a.stepsFor(s), now
	a.apply(now, core.SetPaneSandbox{PaneID: paneID, Sandbox: core.PaneSandbox{Type: core.SandboxMac, Phase: core.PhasePreparing, Progress: "Preparing the Mac sandbox", Steps: s.steps, Began: now}})
	progress := core.PaneSandbox{Type: core.SandboxMac, Phase: core.PhasePreparing, Steps: slices.Clone(s.steps), Began: now}
	var mu sync.Mutex
	update := func(f func(*core.PaneSandbox)) {
		mu.Lock()
		before := progress.Progress
		f(&progress)
		showProgress(&progress, before, progress.Progress)
		snap := progress
		snap.Steps = slices.Clone(progress.Steps)
		mu.Unlock()
		a.post(func() {
			if a.sbx.gen[s.paneID] == s.gen {
				a.apply(a.now(), core.SetPaneSandbox{PaneID: s.paneID, Sandbox: snap})
			}
		})
	}
	a.background(func() {
		opts, ps, err := a.prepareSeatbelt(s, l, port, update)
		err = macSandboxNotReady(err)
		var stop *core.StartStop
		if err != nil {
			stop = a.stopOf(s, err, "")
		}
		a.post(func() {
			if a.sbx.gen[s.paneID] != s.gen {
				s.trace.Finish(errorString("replaced by a newer start"))
				return
			}
			if _, _, _, alive := a.State.Pane(s.paneID); !alive {
				s.trace.Finish(errorString("the pane closed before its sandbox was ready"))
				return
			}
			if err != nil {
				s.trace.Finish(err)
				mu.Lock()
				failed := progress
				failed.Steps = slices.Clone(progress.Steps)
				mu.Unlock()
				failed.Phase, failed.Problem, failed.Progress, failed.Stop, failed.Row = core.PhaseBlocked, err.Error(), "", stop, core.RowOf(err)
				if out := errOutput(err); out != "" {
					failed.Log = out
				}
				endStep(&failed, a.now(), core.StepFailed)
				a.apply(a.now(), core.SetPaneSandbox{PaneID: s.paneID, Sandbox: failed})
				a.sandboxFailed(s, err)
				a.countStopped(s, stop, err)
				a.giveBackTask(s.paneID, a.tryAgainWaits(s.paneID))
				return
			}
			if ps.Phase == core.PhaseNeedsGrant {
				a.giveBackTask(s.paneID, "answer whether its commands run on your Mac")
				s.trace.Finish(errorString("waiting for a grant"))
				a.apply(a.now(), core.SetPaneSandbox{PaneID: s.paneID, Sandbox: ps})
				return
			}
			mu.Lock()
			ps.Steps = finishSteps(progress.Steps, a.now())
			mu.Unlock()
			ps.Began = s.began
			finish := func() {
				a.ranAfterStop(s.paneID)
				a.finishSeatbelt(s, opts, ps)
			}
			if kind == sandbox.KindAgent {
				home, _ := a.Files.UserHomeDir()
				a.noteSandboxClaude(s.paneID, a.macSignInRunner(home))
			}
			if kind == sandbox.KindAgent && !a.awaitSignIn(a.now(), s.paneID, s.account, s.agentKind(), func() { a.reseedMac(s, finish) }, nil) {
				return
			}
			finish()
		})
	})
}

func (a *App) finishSeatbelt(s *sandboxStart, opts term.Options, ps core.PaneSandbox) {
	now := a.now()
	if a.agentRunner() == nil || a.sandboxStartGated(s) {
		return
	}
	if a.asksByNow(s.paneID, sandbox.PlaceOf(s.sb), s.noAsking) {
		a.startAgainAsking(now, s)
		return
	}
	a.recordStart(s.paneID, sandbox.PlaceOf(s.sb), s.noAsking)
	if s.ocProfile != "" {
		a.finishOpencodeSandbox(s, ps)
		return
	}
	a.awaitFirstHook(s)
	t, run, err := a.startSandboxedOrKept(s, opts)
	if err != nil {
		a.abandonStart(s.paneID, err.Error())
		a.apply(now, startFailedAt(s.paneID, err, now))
		a.programFailed(now, s, ps, err)
		return
	}
	if s.kind != sandbox.KindAgent {
		a.abandonStart(s.paneID, "")
	}
	sess := &session{term: t, run: run, agent: s.kind == sandbox.KindAgent, resume: s.resume, started: now, shared: s.shared, gitCommon: s.mainGitCommon}
	sess.pasteMac, sess.pasteInside = a.pasteTargets(s)
	a.sandboxedAgent(sess, s)
	a.sessions.put(s.paneID, sess)
	a.noteStarted(now, s.paneID)
	delete(a.sbx.starting, s.paneID)
	a.endStartContext(s.paneID)
	if s.kind == sandbox.KindAgent {
		a.apply(now, core.SetPaneStart{PaneID: s.paneID, Dir: s.relDir, At: now, ManagedMCP: s.mcpLeftOut})
	}
	a.apply(now, core.SetPaneSandbox{PaneID: s.paneID, Sandbox: ps})
	a.sandboxUp(s, now)
	if s.kind == sandbox.KindAgent {
		a.startStep(now, s.paneID, core.StepClaudeStarting, claudeDetail(s.resume, s.sessionID))
	}
	if s.concierge {
		a.taskRan(s)
		a.handOver(now, s.paneID, s.pending)
	}
}

func (a *App) macSandboxedSession(s *sandboxStart) {
	sess := a.sessions.get(s.paneID)
	if sess == nil {
		return
	}
	sess.gitCommon = s.mainGitCommon
	sess.pasteMac, sess.pasteInside = a.pasteTargets(s)
}

var macFixedCaches = []string{"go-build", "go-mod", "npm"}

type macCachePlaces struct {
	own, shared, home string
}

type macCacheSetup struct {
	dirs, writes, reads, fixed, env []string
	goMac                           bool
}

func macCaches(fsys files.FS, main string, saved []core.CacheChoice, at macCachePlaces) macCacheSetup {
	var out macCacheSetup
	found, _ := caches.Detect(fsys, main)
	choices := caches.Choices(saved, found)
	var ordered []core.CacheChoice
	for _, name := range macFixedCaches {
		c := core.CacheChoice{Name: name, Strategy: caches.KindOf(core.CacheChoice{Name: name}).Strategies[0]}
		for _, s := range choices {
			if s.Name == name {
				c, c.Off = s, false
			}
		}
		ordered = append(ordered, c)
	}
	for _, c := range choices {
		if !slices.Contains(macFixedCaches, c.Name) && !c.Off {
			ordered = append(ordered, c)
		}
	}
	for _, c := range ordered {
		if c.Name == "" || c.Name == "." || c.Name == ".." || strings.ContainsAny(c.Name, "/\\\x00") {
			continue
		}
		k, known := caches.Lookup(c.Name)
		mac := ""
		if known && k.MacPath != nil {
			mac = k.MacPath(at.home, fsys.Getenv)
		}
		dir := filepath.Join(at.own, "caches", c.Name)
		if slices.Contains(macFixedCaches, c.Name) {
			dir = filepath.Join(at.own, c.Name)
		}
		switch {
		case c.Strategy == core.CacheShared:
			dir = filepath.Join(at.shared, c.Name)
		case c.Strategy == core.CacheMac && mac != "":
			dir = mac
		}
		vars := caches.EnvOf(c, dir)
		if len(vars) == 0 {
			continue
		}
		if dir != mac {
			out.dirs = append(out.dirs, dir)
		}
		out.writes = append(out.writes, dir)
		to := &out.env
		if slices.Contains(macFixedCaches, c.Name) {
			to = &out.fixed
		}
		for _, kv := range vars {
			*to = append(*to, kv.Key+"="+kv.Value)
		}
		switch c.Strategy {
		case core.CacheGoMac:
			out.goMac = true
		case core.CacheMacRead:
			if st, err := fsys.Stat(mac); mac != "" && err == nil && st.IsDir() && len(k.MacReadEnv) > 0 {
				out.reads = append(out.reads, mac)
				for _, kv := range caches.EnvAt(k.MacReadEnv, dir, mac) {
					out.env = append(out.env, kv.Key+"="+kv.Value)
				}
			}
		}
	}
	return out
}

func (a *App) macBase(ctx context.Context, s *sandboxStart, secrets bool) (macSetup, error) {
	var m macSetup
	if pending := sandbox.Ungranted(s.sb, s.sp, "", s.settings, sandboxAllowed(s.sp, s.settings)); len(pending) > 0 {
		return m, notApproved(pending[0])
	}
	done := s.step("Git")
	g, err := a.gitFactsOf(s.sp, s.worktree)
	done(err)
	if err != nil {
		return m, err
	}
	m.g, m.d = g, a.macDirs(s.sp.ID)
	for _, dir := range []string{m.d.secrets, m.d.profiles} {
		if err := a.Files.MkdirAll(dir, 0o700); err != nil {
			return m, fileFailed(noMacFolders, err)
		}
	}
	for _, dir := range []string{m.d.gocache, m.d.gomod, m.d.npm, m.d.tmp, m.d.claude} {
		if err := ownWritable(a.Files, dir); err != nil {
			return m, fileFailed(noMacFolders, err)
		}
	}
	m.own = append(m.own, m.d.tmp)
	m.home, _ = a.Files.UserHomeDir()
	if hp := g.HooksPath; hp != "" && strings.HasPrefix(hp, s.worktree+"/") {
		if err := makeHooksIn(a.Files, s.worktree, hp); err != nil {
			return m, fileFailed("bento couldn't make the worktree's hooks folder", err)
		}
	}
	done = s.step("Login shell's PATH")
	path, err := macSources{shell: a.Shell, progs: a.programs(), fsys: a.Files, store: a.secrets()}.Env(ctx, "PATH")
	done(err)
	if err != nil || path == "" {
		path = "/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin"
	}
	standIns, err := a.macStandIns()
	if err != nil {
		return m, err
	}
	path = standIns + string(filepath.ListSeparator) + path
	if t := s.macTools; len(t.paths) > 0 {
		path = standIns + string(filepath.ListSeparator) + strings.Join(t.paths, string(filepath.ListSeparator)) + strings.TrimPrefix(path, standIns)
		m.reads = append(m.reads, t.store)
	}
	defaults := []string{"USER=" + a.Files.Getenv("USER"), "LOGNAME=" + a.Files.Getenv("USER"),
		"LANG=" + firstNonEmpty(a.Files.Getenv("LANG"), "en_US.UTF-8")}
	own := []string{
		"HOME=" + m.home, "SHELL=" + a.Files.Getenv("SHELL"), "PATH=" + path, "TMPDIR=" + m.d.tmp + "/",
		"CLAUDE_CODE_TMPDIR=" + m.d.tmp,
		"DISABLE_AUTOUPDATER=1",
	}
	for _, dir := range filepath.SplitList(path) {
		if _, err := a.Files.EvalSymlinks(dir); err == nil {
			m.reads = append(m.reads, dir)
		}
	}
	cs := macCaches(a.Files, expandPath(a.Files, s.sp.Path), s.sb.Caches,
		macCachePlaces{own: m.d.root, shared: filepath.Join(a.sandboxCache(), "mac-shared", "caches"), home: m.home})
	for _, dir := range cs.dirs {
		if err := ownWritable(a.Files, dir); err != nil {
			return m, fileFailed(noMacFolders, err)
		}
	}
	m.own = append(m.own, cs.dirs...)
	for _, w := range cs.writes {
		if !slices.Contains(cs.dirs, w) {
			makeMissing(a.Files, w)
		}
	}
	own = append(own, cs.fixed...)
	done = s.step("Go toolchain")
	defer func() { done(nil) }()
	if modCache, private := inspect.Go(a.runOutput); modCache != "" {
		m.reads = append(m.reads, filepath.Join(filepath.Dir(modCache), "sumdb"))
		if dl, err := inspect.GoDownloads(a.Files, modCache); err == nil && cs.goMac {
			m.reads = append(m.reads, modCache)
			defaults = append(defaults, "GOPROXY=file://"+dl+",https://proxy.golang.org,direct", "GONOPROXY=none")
			if private != "" {
				defaults = append(defaults, "GONOSUMDB="+private)
			}
		}
		if out, err := a.programs().Command(ctx, "go", "env", "GOROOT").Output(); err == nil {
			if real, err := a.Files.EvalSymlinks(strings.TrimSpace(string(out))); err == nil {
				m.reads = append(m.reads, real)
			}
		}
	}
	if s.sb.Git == core.GitHidden {
		defaults = append(defaults, "GOFLAGS=-buildvcs=false")
	}
	own = append(own, s.macTools.env...)
	m.env = core.StartEnv(defaults, sandbox.SpaceEnv(s.sb, a.Files.Getenv, s.toolsAt), own)
	reads, writes := macFolders(s.sb.Mounts, m.home)
	m.reads, m.writes = append(m.reads, reads...), append(m.writes, writes...)
	m.writes = append(append(m.writes, m.d.tmp), cs.writes...)
	m.reads, m.env = append(m.reads, cs.reads...), sandbox.JoinEnv(m.env, cs.env)
	if xc := inspect.XcrunCache(a.Files, a.runOutput); xc != "" {
		m.readFiles = append(m.readFiles, xc)
	}
	done(nil)
	if !secrets {
		return m, nil
	}
	done = s.step("Secrets")
	sec, err := a.macSecrets(ctx, s, m.d.secrets)
	if err != nil {
		return m, err
	}
	m.env, m.readFiles = append(m.env, sec.env...), append(m.readFiles, sec.readFiles...)
	m.setup, m.missing = sec.setup, append(m.missing, sec.missing...)
	return m, nil
}

type macSecretSet struct {
	env, readFiles, setup, missing []string
}

func (a *App) macSecrets(ctx context.Context, s *sandboxStart, dir string) (macSecretSet, error) {
	var out macSecretSet
	may := secretsMay(s.sp, s.settings)
	for _, sec := range s.sb.Secrets {
		if !sec.InSandbox() || sec.LeftOut() || (s.kind != sandbox.KindAgent && sec.Delivery == core.DeliverAgent) {
			continue
		}
		if sec.Group == core.SecretSignIn || sec.Name == "CLAUDE_CODE_OAUTH_TOKEN" {
			continue
		}
		v, st := a.resolver().Resolve(ctx, s.sp.ID, expandPath(a.Files, s.sp.Path), sec, may, false)
		if v.Empty() {
			if sec.Required {
				return out, fmt.Errorf("The secret %s couldn't be read. %s", sec.Name, st.Err)
			}
			out.missing = append(out.missing, sec.Name)
			continue
		}
		if sec.Delivery == core.DeliverFile {
			p := filepath.Join(dir, sec.Name)
			if err := a.Files.WriteFile(p, []byte(v.Reveal()), 0o600); err != nil {
				return out, fileFailed("bento couldn't write the secret "+sec.Name+" for the Mac sandbox", err)
			}
			out.env = append(out.env, sec.Name+"="+p)
			out.readFiles = append(out.readFiles, p)
		} else {
			out.env = append(out.env, sec.Name+"="+v.Reveal())
		}
		if strings.TrimSpace(sec.Setup) != "" {
			out.setup = append(out.setup, sec.Setup)
		}
	}
	return out, nil
}

func (a *App) macProfile(ctx context.Context, s *sandboxStart, m macSetup, bentoPort int, name string) (string, error) {
	gpu, webkit, terminals := false, false, false
	for _, x := range s.sb.Extras {
		gpu = gpu || x == core.ExtraGPU
		webkit = webkit || x == core.ExtraWebKit
		terminals = terminals || x == core.ExtraTerminals
	}
	var ports []int
	for _, p := range s.sb.Ports {
		ports = append(ports, p.Port)
	}
	ports = append(ports, m.ports...)
	policy := seatbelt.Policy{
		Worktree: s.worktree, Git: m.g, Level: s.sb.Git, Worktrees: s.sb.Worktrees, Home: m.home,
		Reads: append(slices.Clip(m.reads), seatbelt.GitConfigDir(m.home)), Writes: m.writes,
		ReadFiles:      append(slices.Clip(m.readFiles), seatbelt.HomeFiles(m.home)...),
		BentoReadFiles: m.bentoReadFiles, BentoWrites: m.bentoWrites, Own: m.own,
		Network: sandbox.NetworkRuns(s.sb), BentoPort: bentoPort, Ports: ports, GPU: gpu, WebKit: webkit, Terminals: terminals,
		UserTemp: inspect.UserTemp(a.Files, a.runOutput),
		ReadOnly: []string{filepath.Join(expandPath(a.Files, s.sp.Path), sandbox.SettingsDir)},
	}
	s.heldLeft = realPathsVia(a.Files, &policy, m.via)
	profile := filepath.Join(m.d.profiles, strings.ToLower(name)+".sb")
	if err := a.Files.WriteFile(profile, []byte(seatbelt.Profile(policy)), 0o600); err != nil {
		return "", fileFailed("bento couldn't write the Mac sandbox's profile", err)
	}
	if out, err := a.programs().Command(ctx, SandboxExec, "-f", profile, "/usr/bin/true").CombinedOutput(); err != nil {
		return "", profileRefused(string(out), err)
	}
	return profile, nil
}

const noMacFolders = "bento couldn't make the Mac sandbox's folders"

func profileRefused(out string, err error) error {
	return outputErr{text: sandboxSaid("The Mac sandbox's profile was refused.", "sandbox-exec", out, err), out: out, err: err}
}

func (a *App) prepareSeatbelt(s *sandboxStart, l agent.Launch, bentoPort int, update func(func(*core.PaneSandbox))) (term.Options, core.PaneSandbox, error) {
	parent := s.ctx
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithTimeout(parent, time.Minute)
	defer cancel()
	if err := worktreeFolderThere(a.Files, s.worktree); err != nil {
		return term.Options{}, core.PaneSandbox{}, err
	}
	enter := func(name string) {
		update(func(p *core.PaneSandbox) { enterStep(p, name, a.now()) })
	}
	if hasStep(s.steps, stepApprovals) {
		enter(stepApprovals)
	}
	if pending := sandbox.Ungranted(s.sb, s.sp, "", s.settings, sandboxAllowed(s.sp, s.settings)); len(pending) > 0 {
		if err := sandbox.NotAllowedIn(pending); err != nil {
			return term.Options{}, core.PaneSandbox{Type: core.SandboxMac, Phase: core.PhaseBlocked, Problem: err.Error(), Began: s.began, Row: core.RowOf(err)}, err
		}
		return term.Options{}, core.PaneSandbox{Type: core.SandboxMac, Phase: core.PhaseNeedsGrant, Pending: grantItems(pending), Began: s.began}, nil
	}
	var svcProblems []string
	if s.kind == sandbox.KindAgent && len(s.sb.Services) > 0 {
		enter(stepServices)
		svcProblems = a.ensureServices(ctx, s.sp, expandPath(a.Files, s.sp.Path), s.settings, update)
	}
	if len(s.sb.Toolchains) > 0 {
		enter(stepTools)
		tctx, tcancel := context.WithTimeout(parent, 10*time.Minute)
		paths, env, store, err := a.macTools(tctx, s, func(what string) { update(func(p *core.PaneSandbox) { toolsStepSays(p, what) }) })
		tcancel()
		var asks needsScriptGrant
		if errors.As(err, &asks) {
			return term.Options{}, core.PaneSandbox{Type: core.SandboxMac, Phase: core.PhaseNeedsGrant, Pending: asks.items, Began: s.began}, nil
		}
		if err != nil {
			return term.Options{}, core.PaneSandbox{}, saidErr{err}
		}
		s.macTools.paths, s.macTools.env, s.macTools.store = paths, env, store
	}
	enter(stepProfile)
	m, err := a.macBase(ctx, s, true)
	if err != nil {
		return term.Options{}, core.PaneSandbox{}, err
	}
	if s.kind == sandbox.KindAgent || s.kind == sandbox.KindShell {
		paste, _ := a.pasteTargets(s)
		if err := a.Files.MkdirAll(paste, 0o700); err != nil {
			return term.Options{}, core.PaneSandbox{}, err
		}
		m.reads = append(m.reads, paste)
	}
	if l.Key.CAPath != "" {
		m.bentoReadFiles = append(m.bentoReadFiles, l.Key.CAPath)
	}
	switch s.kind {
	case sandbox.KindAgent:
		if s.agentKind() == core.AgentCodex {
			if s.mcp.in.pane != "" {
				s.mcp.out = a.planMCP(s.mcp.in)
				l.MCPConfig = withServers(l.MCPConfig, s.mcp.out.servers)
				l.AskMCP, l.DenyMCP = s.mcp.out.ask, s.mcp.out.deny
			}
			if a.hooks != nil {
				a.hooks.SetMCPAliases(s.paneID, agent.CodexMCPAliases(l.MCPConfig, l.ToolsURL))
			}
			state := a.codexState(s)
			if err := ownWritable(a.Files, state); err != nil {
				return term.Options{}, core.PaneSandbox{}, fileFailed(noMacFolders, err)
			}
			m.own = append(m.own, state)
			back := a.beforeGivingSettings(s, filepath.Join(state, codexBack.file), codexBack)
			entries, err := codexConfig(a.Files, a.terminalCodexHome(), state, s.sb.Home, s.mcp.out.swapped)
			if err != nil {
				return term.Options{}, core.PaneSandbox{}, err
			}
			back()
			if err := linkCodexEntries(a.Files, state, entries); err != nil {
				return term.Options{}, core.PaneSandbox{}, err
			}
			for _, entry := range entries {
				m.reads = append(m.reads, entry.Source)
				for _, l := range entry.Links {
					m.reads = append(m.reads, l.Source)
				}
			}
			reads, writes, left, err := macCodexSkills(a.Files, state, a.terminalCodexHome(), m.home, s.sb.Skills, a.skillHoldFor(s.sp, s.sb, s.settings))
			if err != nil {
				return term.Options{}, core.PaneSandbox{}, err
			}
			m.reads, m.writes, m.leftOut = append(m.reads, reads...), append(m.writes, writes...), append(m.leftOut, left...)
			m.writes = append(m.writes, state)
			l = l.InMacSandbox(state)
			l.ControlDir, err = a.macCodexControlDir(s)
			if err != nil {
				return term.Options{}, core.PaneSandbox{}, err
			}
			m.writes = append(m.writes, l.ControlDir)
			if agent.IsBareCodex(l.Command) {
				if a.SelfBinary == "" {
					return term.Options{}, core.PaneSandbox{}, saidErr{errors.New("bento couldn't find its own program, which Codex in the Mac sandbox runs under.")}
				}
				m.readFiles = append(m.readFiles, a.SelfBinary)
			}
			program := agent.ResolveCodex(a.Files)
			if f := strings.Fields(l.Command); len(f) > 0 && strings.HasPrefix(f[0], "/") {
				program = f[0]
			}
			m.readProgram(a.programReads(program, m.home), program)
			break
		}
		if s.agentKind() == core.AgentOpencode {
			if err := a.prepareOpencodeSandbox(s, &l, &m); err != nil {
				return term.Options{}, core.PaneSandbox{}, err
			}
			break
		}
		claudeHome := a.Sandbox.ClaudeHome
		if claudeHome == "" {
			if claudeHome, err = inspect.ClaudeDir(a.Files); err != nil {
				return term.Options{}, core.PaneSandbox{}, err
			}
		}
		if s.mcp.in.pane != "" {
			s.mcp.out = a.planMCP(s.mcp.in)
			l.MCPConfig = withServers(l.MCPConfig, s.mcp.out.servers)
			l.AskMCP, l.DenyMCP, l.RepoMCP = s.mcp.out.ask, s.mcp.out.deny, s.mcp.out.repo
		}
		endConfig := s.step("Claude Code config")
		back := a.beforeGivingSettings(s, filepath.Join(m.d.claude, claudeBack.file), claudeBack)
		cdir, err := macClaudeConfig(a.Files, m.d.claude, claudeHome, m.home, s.startDir, s.sp.Path, s.sb.Home, s.mcp.out.swapped)
		if err == nil {
			back()
		}
		var conversations []string
		if err == nil && s.sb.Home == core.HomeNone {
			err = unlinkConversations(a.Files, m.d.claude)
		}
		if err == nil && s.sb.Home != core.HomeNone {
			var share, space []sandbox.ConversationFolder
			if share, space, err = a.macConversations(s, claudeHome); err == nil {
				conversations, err = linkConversations(a.Files, m.d.claude, share, space)
			}
			if err == nil {
				s.shared = conversations
				removePlantedLinks(a.Files, s.shared)
			}
		}
		endConfig(err)
		if err != nil {
			return term.Options{}, core.PaneSandbox{}, err
		}
		m.reads = append(m.reads, cdir...)
		line, scripts := a.macSandboxLine(s.sp.Name, s.sb, m.home, claudeHome)
		l.MacSandbox = &line
		m.readFiles = append(m.readFiles, scripts...)
		m.writes = append(m.writes, m.d.claude)
		m.own = append(m.own, m.d.claude)
		m.writes = append(m.writes, conversations...)
		if s.key.SignsInItself {
			if s.sessions, err = a.planSessions(s.account); err != nil {
				return term.Options{}, core.PaneSandbox{}, err
			}
			if s.sessions != "" {
				if err := ownWritable(a.Files, s.sessions); err != nil {
					return term.Options{}, core.PaneSandbox{}, fileFailed(noMacFolders, err)
				}
				m.bentoWrites, m.own = append(m.bentoWrites, s.sessions), append(m.own, s.sessions)
				m.env = append(m.env, "CLAUDE_SECURESTORAGE_CONFIG_DIR="+s.sessions)
			}
			s.macClaude = m.d.claude
			if err := seedMacSignIn(a.Files, m.d.claude, s.signIn, s.signedIn); err != nil {
				return term.Options{}, core.PaneSandbox{}, err
			}
		}
		reads, writes, left, err := macClaudeSkills(a.Files, m.d.claude, claudeHome, a.terminalCodexHome(), m.home, s.sb.Skills, a.skillHoldFor(s.sp, s.sb, s.settings))
		if err != nil {
			return term.Options{}, core.PaneSandbox{}, err
		}
		m.reads, m.writes, m.leftOut = append(m.reads, reads...), append(m.writes, writes...), append(m.leftOut, left...)
		if s.forkFrom != "" {
			switch {
			case claudeTranscriptIn(a.Files, m.d.claude, s.sessionID):
				l.ForkFrom, l.Resume = "", true
			case !claudeTranscriptIn(a.Files, m.d.claude, s.forkFrom):
				return term.Options{}, core.PaneSandbox{}, fmt.Errorf("can't resume claude conversation %s: transcript not found in this sandbox's home", s.forkFrom)
			}
		}
		m.env = append(m.env, "CLAUDE_CONFIG_DIR="+m.d.claude)
		program := agent.ResolveClaude(a.Files)
		if f := strings.Fields(l.Command); len(f) > 0 && strings.HasPrefix(f[0], "/") {
			program = f[0]
		}
		if strings.HasPrefix(program, "/") {
			m.readProgram(a.programReads(program, m.home), program)
		}
	case sandbox.KindShell:
		for _, rc := range []string{".zshrc", ".zprofile", ".zshenv", ".zlogin", ".bashrc", ".bash_profile", ".profile"} {
			m.readFiles = append(m.readFiles, filepath.Join(m.home, rc))
		}
		if s.integ != "" {
			m.reads = append(m.reads, s.integ)
		}
		m.env = append(m.env, core.NoTrackEnv(s.noTrack)...)
		if l.HookURL != "" {
			m.env = append(m.env, "BENTO_HOOK_URL="+l.HookURL)
			if listedAddresses(s.sb) {
				m.env = append(m.env, agent.HTTPSEnv(l.HookURL, a.agentCA().CertPath())...)
			}
			if typed := a.typedEnv(s.integ, a.TypedHelper); len(typed) > 0 {
				m.env = append(m.env, typed...)
				m.reads = append(m.reads, filepath.Dir(a.TypedHelper))
				a.macShellOpencode(s, &m)
			}
		}
	}
	if s.kept != nil && s.kind == sandbox.KindAgent {
		dir := filepath.Join(m.d.root, "agent-args", fileSafe(string(s.paneID)))
		l.ArgsDir = dir
		m.reads = append(m.reads, dir)
	}
	s.macScripts = append(slices.Clone(m.setup), s.sb.Setup...)
	done := s.step("Profile")
	profile, err := a.macProfile(ctx, s, m, bentoPort, string(s.paneID))
	done(err)
	if err != nil {
		return term.Options{}, core.PaneSandbox{}, err
	}
	var argv []string
	switch {
	case s.kind == sandbox.KindShell:
		sh := firstNonEmpty(a.Files.Getenv("SHELL"), "/bin/zsh")
		var integ []string
		if s.integ != "" {
			if st, ok := shellinteg.For(s.integ, sh, envLookup(m.env)); ok {
				integ = st.Args
				m.env = append(m.env, st.Env...)
			}
		}
		argv = append(append([]string{SandboxExec, "-f", profile, sh}, integ...), "-i")
		if setup := setupLine(s.macScripts, false); setup != "" {
			line := "exec " + shellQuoteApp(sh)
			for _, a := range integ {
				line += " " + shellQuoteApp(a)
			}
			argv = []string{SandboxExec, "-f", profile, "/bin/sh", "-c", setup + line + " -i"}
		}
	case s.kind == sandbox.KindAgent && s.agentKind() == core.AgentOpencode:
		s.ocLaunch, s.ocProfile, s.ocEnv = l, profile, slices.Clone(m.env)
		argv = []string{SandboxExec}
	default:
		opts := l.Options()
		m.env = append(m.env, opts.Env...)
		line := opts.Args[len(opts.Args)-1]
		if s.kind == sandbox.KindAgent && s.agentKind() == core.AgentCodex && agent.IsBareCodex(l.Command) {
			spec := agent.CodexControlledLaunch{Program: agent.ResolveCodex(a.Files), Overrides: l.CodexOverrides(), SessionID: l.SessionID, Resume: l.Resume, ForkFrom: l.ForkFrom, Mode: l.PermissionMode,
				HookURL: l.HookURL, ToolsURL: l.ToolsURL, MCPConfig: l.MCPConfig, AskMCP: l.AskMCP, DenyMCP: l.DenyMCP, HomePrepared: true, ControlDir: l.ControlDir, KeepControl: s.kept != nil}
			if strings.TrimSpace(l.Command) != "codex" {
				spec.Program = l.Command
			}
			payload, _ := json.Marshal(spec)
			m.env = append(m.env, agent.CodexControlledEnv+"="+string(payload))
			line = codexControlledLine(l, a.SelfBinary)
		}
		inv := l.Invocation(agent.Provenance{Command: s.commandFrom, Sandbox: "the Mac sandbox", Asked: s.mcp.out.asked})
		lines := agent.Explain(inv)
		a.post(func() { a.setPaneCommand(s.paneID, lines, inv.Wrapped) })
		argv = []string{SandboxExec, "-f", profile, "/bin/sh", "-c", launcherLine(setupLine(s.macScripts, true)) + line}
	}
	amber := append([]string{}, svcProblems...)
	for _, lo := range sandbox.Loosenings(s.sb, "") {
		amber = append(amber, lo.Line)
	}
	for _, name := range m.missing {
		amber = append(amber, "Secret "+name+" didn't resolve")
	}
	amber = append(amber, sandbox.MacOtherwise(s.sb, m.home, m.missing)...)
	amber = append(amber, m.leftOut...)
	amber = append(amber, s.heldLeft...)
	facts := []string{macGitFact(s.sb, m.g), sandbox.NetworkRunsName(s.sb) + " network", "your Mac's toolchains"}
	if s.kind == sandbox.KindAgent && s.sb.Git == core.GitCommit && !m.g.Linked && !m.g.None() {
		s.mainGitCommon = m.g.Common
	}
	ps := core.PaneSandbox{Type: core.SandboxMac, Phase: core.PhaseRunning, Facts: facts, Amber: amber, Missing: m.missing, Started: a.now(), Key: sandbox.Key(s.sb)}
	if s.kind == sandbox.KindAgent {
		ps.Env = macEnv(envStart{sb: s.sb, git: m.g, worktree: s.worktree, macHome: m.home, missing: m.missing}, filepath.Join(expandPath(a.Files, s.sp.Path), sandbox.SettingsDir))
	}
	return term.Options{Command: argv[0], Args: argv[1:], Dir: s.startDir, Env: m.env, OnlyEnv: true}, ps, nil
}

func realPaths(fsys files.FS, p *seatbelt.Policy) { realPathsVia(fsys, p, nil) }

func realPathsVia(fsys files.FS, p *seatbelt.Policy, via map[string]string) (left []string) {
	written := writtenFolders(fsys, p)
	own := map[string]bool{}
	for _, o := range p.Own {
		own[o] = true
	}
	leave := func(path, link, what string) {
		log.Printf("sandbox: %s is left out of the Mac sandbox's %s: a link inside a folder it writes leads there", path, what)
		left = append(left, heldLeftOut(path, link))
	}
	reads := p.Reads[:0]
	for _, r := range p.Reads {
		if v, ok := via[r]; ok && linkInWritten(fsys, v, written) {
			_, link, _ := heldPath(fsys, v, written)
			leave(r, cmp.Or(link, v), "reads")
			continue
		}
		if held, link, ok := heldPath(fsys, r, written); ok {
			reads = append(reads, held)
		} else {
			leave(r, link, "reads")
		}
	}
	p.Reads = reads
	for _, list := range []*[]string{&p.Writes, &p.WriteFiles, &p.ReadFiles} {
		what := "writes"
		if list == &p.ReadFiles {
			what = "reads"
		}
		kept := (*list)[:0]
		for _, w := range *list {
			if own[w] {
				kept = append(kept, w)
				continue
			}
			if held, link, ok := heldPath(fsys, w, written); ok {
				kept = append(kept, held)
			} else {
				leave(w, link, what)
			}
		}
		*list = kept
	}
	real := func(s string) string {
		if s == "" {
			return s
		}
		if r, err := fsys.EvalSymlinks(s); err == nil && !own[s] {
			return r
		}
		if r, err := fsys.EvalSymlinks(filepath.Dir(s)); err == nil {
			return filepath.Join(r, filepath.Base(s))
		}
		return s
	}
	saidGit := false
	gitReal := func(s string) string {
		if s == "" {
			return s
		}
		if _, link, ok := heldPath(fsys, s, written); !ok {
			if !saidGit {
				saidGit = true
				log.Printf("sandbox: git's folder %s is reached through a link inside a folder the sandbox writes: its rules name no real path", s)
				left = append(left, "Git left as it is at "+s+": it goes through the link "+link+", in a folder this sandbox writes, which may be an agent's")
			}
			return filepath.Clean(s)
		}
		return real(s)
	}
	p.Worktree, p.Home, p.UserTemp = real(p.Worktree), real(p.Home), real(p.UserTemp)
	g := &p.Git
	g.DotGit, g.Common, g.Admin, g.HooksPath = gitReal(g.DotGit), gitReal(g.Common), gitReal(g.Admin), gitReal(g.HooksPath)
	for i := range g.Nested {
		g.Nested[i] = gitReal(g.Nested[i])
	}
	for i := range g.Others {
		g.Others[i].Path, g.Others[i].Hooks = gitReal(g.Others[i].Path), gitReal(g.Others[i].Hooks)
	}
	for _, list := range []*[]string{&p.Deny, &p.ReadOnly} {
		var both []string
		for _, d := range *list {
			both = append(both, real(d))
			if _, _, ok := heldPath(fsys, d, written); !ok {
				both = append(both, filepath.Clean(d))
			}
		}
		*list = both
	}
	for _, list := range []*[]string{&p.BentoReadFiles, &p.BentoWrites, &p.Own} {
		for i := range *list {
			(*list)[i] = real((*list)[i])
		}
	}
	for _, list := range []*[]string{&p.Writes, &p.WriteFiles} {
		for i, w := range *list {
			if own[w] {
				(*list)[i] = real(w)
			}
		}
	}
	return left
}

func makeMissing(fsys files.FS, dir string) {
	dir = filepath.Clean(dir)
	var missing []string
	at := dir
	for {
		fi, err := fsys.Lstat(at)
		if err == nil {
			if !fi.IsDir() || len(missing) == 0 {
				return
			}
			break
		}
		if !errors.Is(err, fs.ErrNotExist) || filepath.Dir(at) == at {
			return
		}
		missing = append([]string{filepath.Base(at)}, missing...)
		at = filepath.Dir(at)
	}
	t, err := openTree(fsys, at, false)
	if err != nil {
		return
	}
	defer t.close()
	if made, err := t.walk(true, missing...); err == nil {
		made.close()
	}
}

func heldPath(fsys files.FS, path string, written []string) (string, string, bool) {
	p := filepath.Clean(path)
	for range 40 {
		parts := strings.Split(strings.TrimPrefix(p, "/"), "/")
		cur, jumped := "/", false
		for i, part := range parts {
			if part == "" {
				continue
			}
			next := filepath.Join(cur, part)
			fi, err := fsys.Lstat(next)
			if err != nil {
				return filepath.Join(append([]string{cur}, parts[i:]...)...), "", true
			}
			if fi.Mode()&fs.ModeSymlink == 0 {
				cur = next
				continue
			}
			if insideAny(fsys, next, written) {
				return "", next, false
			}
			t, err := fsys.Readlink(next)
			if err != nil {
				return "", next, false
			}
			if !filepath.IsAbs(t) {
				t = filepath.Join(cur, t)
			}
			p = filepath.Join(append([]string{t}, parts[i+1:]...)...)
			jumped = true
			break
		}
		if !jumped {
			return cur, "", true
		}
	}
	return "", path, false
}

func heldLeftOut(path, link string) string {
	return "Left out " + path + ": it goes through the link " + link + ", in a folder this sandbox writes, which may be an agent's"
}

func insideAny(fsys files.FS, path string, dirs []string) bool {
	if slices.ContainsFunc(dirs, func(d string) bool { return seatbelt.Below(path, d) }) {
		return true
	}
	var there []fs.FileInfo
	for _, d := range dirs {
		if fi, err := fsys.Stat(d); err == nil && fi.IsDir() {
			there = append(there, fi)
		}
	}
	if len(there) == 0 {
		return false
	}
	for a := filepath.Dir(path); ; a = filepath.Dir(a) {
		if fi, err := fsys.Stat(a); err == nil {
			for _, d := range there {
				if same, known := files.SameFile(fi, d); same && known {
					return true
				}
			}
		}
		if a == filepath.Dir(a) {
			return false
		}
	}
}

func (m *macSetup) readProgram(dirs []string, program string) {
	if m.via == nil {
		m.via = map[string]string{}
	}
	for _, d := range dirs {
		m.reads = append(m.reads, d)
		m.via[d] = program
	}
}

func writtenFolders(fsys files.FS, p *seatbelt.Policy) []string {
	list := append([]string{p.Worktree}, p.Writes...)
	list = append(list, p.BentoWrites...)
	if p.Worktrees == core.WorktreesWrite {
		for _, o := range p.Git.Others {
			list = append(list, o.Path)
		}
	}
	var out []string
	for _, w := range list {
		if w == "" {
			continue
		}
		if r, err := fsys.EvalSymlinks(w); err == nil {
			w = r
		}
		out = append(out, filepath.Clean(w))
	}
	return out
}

func linkInWritten(fsys files.FS, path string, written []string) bool {
	p := filepath.Clean(path)
	for range 40 {
		parts := strings.Split(strings.TrimPrefix(p, "/"), "/")
		cur, jumped := "/", false
		for i, part := range parts {
			if part == "" {
				continue
			}
			next := filepath.Join(cur, part)
			fi, err := fsys.Lstat(next)
			if err != nil {
				return false
			}
			if fi.Mode()&fs.ModeSymlink == 0 {
				cur = next
				continue
			}
			if insideAny(fsys, next, written) {
				return true
			}
			t, err := fsys.Readlink(next)
			if err != nil {
				return false
			}
			if !filepath.IsAbs(t) {
				t = filepath.Join(cur, t)
			}
			p = filepath.Join(append([]string{t}, parts[i+1:]...)...)
			jumped = true
			break
		}
		if !jumped {
			return false
		}
	}
	return true
}

func setupLine(scripts []string, stop bool) string {
	var b strings.Builder
	for _, c := range scripts {
		if strings.TrimSpace(c) == "" {
			continue
		}
		if stop {
			fmt.Fprintf(&b, "/bin/sh -e -c %s || { c=$?; %s; exit $c; }; ", shellQuoteApp(c), launchnote.ShellFailed(launchnote.CauseSetup, setupWords(c), "c"))
			continue
		}
		said := fmt.Sprintf("bento: the space's setup script stopped at %q: it ended with exit code ", setupWords(c))
		fmt.Fprintf(&b, "/bin/sh -e -c %s || { c=$?; echo %s\"$c.\" >&2; }; ", shellQuoteApp(c), shellQuoteApp(said))
	}
	return b.String()
}

func launcherLine(setup string) string {
	if setup == "" {
		return ""
	}
	note := func(kind string) string { return `printf '\033]` + launchnote.OSC + `;` + kind + `;\007' >&2; ` }
	return note(launchnote.KindAsking) + setup + note(launchnote.KindExec)
}

func setupWords(c string) string {
	f := strings.Fields(c)
	if len(f) > 3 {
		f = append(f[:3], "…")
	}
	return strings.Join(f, " ")
}

func macClaudeConfig(fsys files.FS, dir, claudeHome, home, startDir, mainDir string, mode core.HomeMode, swapped map[string]bool) (reads []string, err error) {
	if mode == core.HomeNone {
		return nil, nil
	}
	own, err := ownFolder(fsys, dir)
	if err != nil {
		return nil, err
	}
	defer own.close()
	for _, e := range inspect.Home(fsys, claudeHome) {
		if e.Store {
			err = linkPlugins(fsys, own, e.Name, e.Source)
		} else {
			err = own.relink(e.Name, e.Source)
		}
		if err != nil {
			return nil, err
		}
		reads = append(reads, e.Source)
		for _, l := range e.Links {
			reads = append(reads, l.Source)
		}
	}
	if b, err := fsys.ReadFile(filepath.Join(claudeHome, "settings.json")); err == nil {
		if err := own.replace("settings.json", strings.NewReader(safeSettings(b)), time.Now()); err != nil {
			return nil, err
		}
	}
	cj, _ := fsys.ReadFile(filepath.Join(home, ".claude.json"))
	if keys := swappedKeys(claudeJSONKeys(cj, startDir, mainDir), startDir, swapped); keys != "" {
		if err := mergeJSONIn(own, ".claude.json", keys); err != nil {
			return nil, err
		}
	}
	return reads, nil
}

func linkPlugins(fsys files.FS, own tree, name, source string) error {
	entries, err := fsys.ReadDir(source)
	if err != nil {
		return err
	}
	plugins, err := own.own(name)
	if err != nil {
		return err
	}
	defer plugins.close()
	for _, e := range entries {
		if e.Name() == path.Base(sandbox.PluginStore) {
			continue
		}
		if err := plugins.relink(e.Name(), filepath.Join(source, e.Name())); err != nil {
			return err
		}
	}
	store, err := plugins.own(path.Base(sandbox.PluginStore))
	if err != nil {
		return err
	}
	store.close()
	return nil
}

const maxClaudeJSON = 64 << 20

func seedMacSignIn(fsys files.FS, dir string, r core.SignInReading, read bool) error {
	if !read {
		return nil
	}
	own, err := ownFolder(fsys, dir)
	if err != nil {
		return err
	}
	defer own.close()
	var cur []byte
	if f, err := own.open(".claude.json"); err == nil {
		cur, _ = files.ReadAllMax(f, ".claude.json", maxClaudeJSON)
		f.Close()
	}
	b, err := withSignIn(cur, r)
	if err != nil {
		return err
	}
	return own.replace(".claude.json", bytes.NewReader(b), time.Now())
}

func (a *App) reseedMac(s *sandboxStart, goOn func()) {
	r, ok := a.State.SignInAt(s.account.ID, core.SignInSandboxes)
	a.background(func() {
		err := seedMacSignIn(a.Files, s.macClaude, r, ok && s.macClaude != "")
		a.post(func() {
			if a.sbx.gen[s.paneID] != s.gen {
				return
			}
			if _, _, _, alive := a.State.Pane(s.paneID); !alive {
				return
			}
			if err != nil {
				a.apply(a.now(), startFailed(s.paneID, err))
				a.agentStartFailed(s.paneID, err)
				return
			}
			goOn()
		})
	})
}

func skillsFolders(fsys files.FS, kind core.AgentKind, claudeHome, codexHome, macHome string) []sandbox.SkillsFolder {
	facts, _ := core.FactsOf(kind)
	roots := inspect.SkillsRoots(claudeHome, codexHome, macHome)
	var out []sandbox.SkillsFolder
	for _, at := range facts.SkillsAt {
		var base string
		switch at {
		case ".claude/skills":
			base = claudeHome
		case ".agents/skills":
			base = filepath.Join(macHome, ".agents")
		case ".codex/skills":
			base = codexHome
		}
		if base == "" || base == ".agents" {
			continue
		}
		if s, ok := inspect.Skills(fsys, filepath.Join(base, "skills"), at, roots); ok {
			out = append(out, s)
		}
	}
	return out
}

func skillsPaths(folders []sandbox.SkillsFolder, mode core.SkillsMode) (reads, writes []string) {
	add := func(p string, ro bool) {
		if ro || mode != core.SkillsWrite {
			reads = append(reads, p)
		} else {
			writes = append(writes, p)
		}
	}
	for _, s := range folders {
		add(s.Source, false)
		for _, l := range s.Links {
			add(l.Source, l.ReadOnly)
		}
	}
	return reads, writes
}

func linkSkills(fsys files.FS, link, source string) (bool, error) {
	r, rel, err := inOwn(fsys, filepath.Dir(link))
	if err != nil {
		return false, err
	}
	defer r.Close()
	name := filepath.Join(rel, filepath.Base(link))
	if st, err := r.Lstat(name); err == nil {
		if st.Mode()&os.ModeSymlink == 0 {
			return false, nil
		}
		if err := r.Remove(name); err != nil {
			return false, err
		}
	}
	if source == "" {
		return false, nil
	}
	return true, r.Symlink(source, name)
}

func inOwn(fsys files.FS, dir string) (files.Root, string, error) {
	r, err := fsys.OpenRoot(filepath.Dir(dir))
	if err != nil {
		return nil, "", err
	}
	f, err := files.Fence(r)
	if err != nil {
		r.Close()
		return nil, "", err
	}
	return f, filepath.Base(dir), nil
}

func linkCodexEntries(fsys files.FS, state string, entries []sandbox.HomeEntry) error {
	if len(entries) == 0 {
		return nil
	}
	r, rel, err := inOwn(fsys, state)
	if err != nil {
		return err
	}
	defer r.Close()
	for _, entry := range entries {
		if err := plainName(state, entry.Name); err != nil {
			return err
		}
		target := filepath.Join(rel, entry.Name)
		if st, err := r.Lstat(target); err == nil {
			if st.Mode()&os.ModeSymlink == 0 {
				return saidErr{fmt.Errorf("Codex's imported %s is no longer a link. Restore it before restarting.", entry.Name)}
			}
			if err := r.Remove(target); err != nil {
				return err
			}
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if err := r.Symlink(entry.Source, target); err != nil {
			return err
		}
	}
	return nil
}

func replaceInOwn(fsys files.FS, dir, name string, b []byte) error {
	r, rel, err := inOwn(fsys, dir)
	if err != nil {
		return err
	}
	defer r.Close()
	var id [8]byte
	_, _ = rand.Read(id[:])
	tmp := filepath.Join(rel, ".bento-"+hex.EncodeToString(id[:]))
	f, err := r.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = r.Rename(tmp, filepath.Join(rel, name))
	}
	if err != nil {
		_ = r.Remove(tmp)
	}
	return err
}

func macClaudeSkills(fsys files.FS, dir, claudeHome, codexHome, macHome string, mode core.SkillsMode, hold skillHold) (reads, writes, left []string, err error) {
	var folders []sandbox.SkillsFolder
	if hold.fsys == nil {
		hold.fsys = fsys
	}
	if mode != core.SkillsOff {
		folders, left = hold.hold(skillsFolders(fsys, core.AgentClaude, claudeHome, codexHome, macHome))
	}
	source := ""
	if len(folders) > 0 {
		source = folders[0].Source
	}
	linked, err := linkSkills(fsys, filepath.Join(dir, "skills"), source)
	if err != nil || !linked {
		return nil, nil, nil, err
	}
	reads, writes = skillsPaths(folders, mode)
	return reads, writes, left, nil
}

func macCodexSkills(fsys files.FS, state, codexHome, macHome string, mode core.SkillsMode, hold skillHold) (reads, writes, left []string, err error) {
	var folders []sandbox.SkillsFolder
	if hold.fsys == nil {
		hold.fsys = fsys
	}
	if mode != core.SkillsOff {
		folders, left = hold.hold(skillsFolders(fsys, core.AgentCodex, "", codexHome, macHome))
	}
	source := ""
	for _, s := range folders {
		if s.At == ".codex/skills" {
			source = s.Source
		}
	}
	if _, err := linkSkills(fsys, filepath.Join(state, "skills"), source); err != nil {
		return nil, nil, nil, err
	}
	reads, writes = skillsPaths(folders, mode)
	return reads, writes, left, nil
}

func claudeTranscriptIn(fsys files.FS, dir, id string) bool {
	if !core.PlainSessionID(id) {
		return false
	}
	return len(agent.TranscriptFiles(fsys, dir, id+".jsonl")) > 0
}

func mergeJSONIn(t tree, name, keys string) error {
	var add map[string]json.RawMessage
	if err := json.Unmarshal([]byte(keys), &add); err != nil {
		return err
	}
	cur := map[string]json.RawMessage{}
	if f, err := t.open(name); err == nil {
		b, err := files.ReadAllMax(f, name, maxClaudeJSON)
		f.Close()
		if err == nil {
			_ = json.Unmarshal(b, &cur)
		}
	}
	for k, v := range add {
		if k != "projects" {
			cur[k] = v
			continue
		}
		var have, extra map[string]json.RawMessage
		_ = json.Unmarshal(cur["projects"], &have)
		_ = json.Unmarshal(v, &extra)
		if have == nil {
			have = map[string]json.RawMessage{}
		}
		for p, pv := range extra {
			var into, keys map[string]json.RawMessage
			_ = json.Unmarshal(have[p], &into)
			_ = json.Unmarshal(pv, &keys)
			if into == nil {
				into = map[string]json.RawMessage{}
			}
			for k, v := range keys {
				into[k] = v
			}
			have[p], _ = json.Marshal(into)
		}
		b, _ := json.Marshal(have)
		cur["projects"] = b
	}
	b, err := json.MarshalIndent(cur, "", "  ")
	if err != nil {
		return err
	}
	return t.replace(name, bytes.NewReader(b), time.Now())
}

func firstNonEmpty(vs ...string) string {
	for _, v := range vs {
		if v != "" {
			return v
		}
	}
	return ""
}

func macFolders(mounts []core.SandboxMount, home string) (reads, writes []string) {
	for _, mt := range mounts {
		source, _ := mt.Paths(home, home)
		if mt.ReadOnly {
			reads = append(reads, source)
		} else {
			writes = append(writes, source)
		}
	}
	return reads, writes
}

func macGitFact(sb core.Sandbox, g sandbox.GitFacts) string {
	switch {
	case sb.Git == core.GitHidden, g.None():
		return "no git"
	case sb.Git == core.GitCommit:
		return "git: can commit"
	}
	return "git read-only"
}

func (a *App) programReads(program, home string) []string {
	real, err := a.Files.EvalSymlinks(program)
	if err != nil {
		return nil
	}
	var out []string
	for _, d := range []string{filepath.Dir(filepath.Dir(real)), filepath.Dir(real), filepath.Dir(program)} {
		d = filepath.Clean(d)
		switch {
		case d == "/":
		case filepath.Dir(d) == "/" && !programFolder(d, program, real):
		case home != "" && within(d, home):
		case within(d, filepath.Join(a.sandboxCache(), "mac", "x")):
		default:
			if !slices.Contains(out, d) {
				out = append(out, d)
			}
		}
	}
	return out
}

func programFolder(d, program, real string) bool {
	return filepath.Dir(program) == d || filepath.Dir(real) == d
}

func within(dir, path string) bool {
	return dir != "" && (path == dir || strings.HasPrefix(path, dir+"/"))
}

func codexControlledLine(l agent.Launch, self string) string {
	return l.MacKey().Prelude() + "exec " + shellQuoteApp(self) + " codex-controlled"
}
