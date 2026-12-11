package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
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
	missing                     []string
	setup                       []string
	ports                       []int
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
		worktree: dirOrHome(a.Files, wt.Path), startDir: dir, relDir: rel, sessionID: p.SessionID, resume: resume,
		mustResume: resume && a.State.ConversationSaved(paneID),
		settings:   a.startSettings(paneID), noTrack: a.State.Settings.AskNotToTrack,
	}
	s.forkOf(p)
	s.actor, s.restart = a.startAskedBy(paneID)
	if kind == sandbox.KindAgent {
		s.spaces, s.spaceAt = a.conversationSpaces(sp)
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
	l := agent.Launch{Files: a.Files, Command: "claude", SessionID: p.SessionID, Resume: resume, MustResume: s.mustResume, PaneID: paneID, Dir: dir, UserSettings: a.UserSettings, Shell: "/bin/sh", PermissionMode: s.mode, NoTrack: s.noTrack}
	if s.forkFrom != "" {
		l.ForkFrom, l.Resume = s.forkFrom, false
	}
	if kind == sandbox.KindAgent {
		l.Effort, l.EffortFrom = paneEffort(p, cfg)
		l.Model = p.Model
	}
	if s.command != "" {
		l.Command = s.command
	}
	l.AgentKind = s.agentKind()
	port := 0
	if a.hooks != nil {
		tools := kind == sandbox.KindAgent && s.sb.Tools != core.ToolsOff &&
			a.State.Settings.Concierge.Agents != core.AgentsNone && a.ConciergeDir != ""
		tok := a.hooks.Issue(paneID, tools)
		base := a.hooks.Base()
		port = a.hooks.Port()
		takes, why := a.helperTakesWhy(kind, l.AgentKind, l.Command, false, s.sb)
		if rb, rp, ok := a.helperSandboxBase(); ok && takes && !a.startsInBento(paneID) {
			base, port, s.kept = rb, rp, &tok
		}
		a.noteSandboxInBento(paneID, s.kept != nil, takes, why)
		if s.kept != nil && kind == sandbox.KindShell {
			kt := a.hooks.Grant(paneID, a.typedTools(s.sb))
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
		s.mcp.in = a.mcpStartFor(paneID, sp, wt, s.agentKind(), dir, true, s.sb.Home == core.HomeShared)
		s.mcp.in.base = l.HookURL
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
				failed.Phase, failed.Problem, failed.Progress, failed.Stop = core.PhaseBlocked, err.Error(), "", stop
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
	if pending := sandbox.Ungranted(s.sb, s.sp, "", s.settings); len(pending) > 0 {
		return m, notApproved(pending[0])
	}
	done := s.step("Git")
	g, err := a.gitFactsOf(s.sp, s.worktree)
	done(err)
	if err != nil {
		return m, err
	}
	m.g, m.d = g, a.macDirs(s.sp.ID)
	for _, dir := range []string{m.d.gocache, m.d.gomod, m.d.npm, m.d.tmp, m.d.claude, m.d.secrets, m.d.profiles} {
		if err := a.Files.MkdirAll(dir, 0o700); err != nil {
			return m, fileFailed(noMacFolders, err)
		}
	}
	m.home, _ = a.Files.UserHomeDir()
	if hp := g.HooksPath; hp != "" && strings.HasPrefix(hp, s.worktree+"/") {
		if err := a.Files.MkdirAll(hp, 0o755); err != nil {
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
	m.env = []string{
		"HOME=" + m.home, "USER=" + a.Files.Getenv("USER"), "LOGNAME=" + a.Files.Getenv("USER"), "SHELL=" + a.Files.Getenv("SHELL"),
		"LANG=" + firstNonEmpty(a.Files.Getenv("LANG"), "en_US.UTF-8"), "PATH=" + path, "TMPDIR=" + m.d.tmp + "/",
		"CLAUDE_CODE_TMPDIR=" + m.d.tmp,
		"DISABLE_AUTOUPDATER=1",
	}
	for _, dir := range filepath.SplitList(path) {
		if real, err := a.Files.EvalSymlinks(dir); err == nil {
			m.reads = append(m.reads, real)
		}
	}
	cs := macCaches(a.Files, expandPath(a.Files, s.sp.Path), s.sb.Caches,
		macCachePlaces{own: m.d.root, shared: filepath.Join(a.sandboxCache(), "mac-shared", "caches"), home: m.home})
	for _, dir := range cs.dirs {
		if err := a.Files.MkdirAll(dir, 0o700); err != nil {
			return m, fileFailed(noMacFolders, err)
		}
	}
	m.env = append(m.env, cs.fixed...)
	done = s.step("Go toolchain")
	defer func() { done(nil) }()
	if modCache, private := inspect.Go(a.runOutput); modCache != "" {
		m.reads = append(m.reads, filepath.Join(filepath.Dir(modCache), "sumdb"))
		if dl, err := inspect.GoDownloads(a.Files, modCache); err == nil && cs.goMac {
			m.reads = append(m.reads, modCache)
			m.env = append(m.env, "GOPROXY=file://"+dl+",https://proxy.golang.org,direct", "GONOPROXY=none")
			if private != "" {
				m.env = append(m.env, "GONOSUMDB="+private)
			}
		}
		if out, err := a.programs().Command(ctx, "go", "env", "GOROOT").Output(); err == nil {
			if real, err := a.Files.EvalSymlinks(strings.TrimSpace(string(out))); err == nil {
				m.reads = append(m.reads, real)
			}
		}
	}
	if s.sb.Git == core.GitHidden {
		m.env = append(m.env, "GOFLAGS=-buildvcs=false")
	}
	m.env = append(m.env, s.macTools.env...)
	for _, e := range s.sb.Env {
		v := e.Value
		if e.FromMac {
			if v = a.Files.Getenv(e.Name); v == "" {
				continue
			}
		}
		m.env = append(m.env, e.Name+"="+sandbox.ExpandTools(v, s.toolsAt))
	}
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
	approved := func(cmd string) bool { return s.settings.Granted(core.GrantCommand, s.sp.ID, s.sp.Repo(), cmd) }
	for _, sec := range s.sb.Secrets {
		if !sec.InSandbox() || (s.kind != sandbox.KindAgent && sec.Delivery == core.DeliverAgent) {
			continue
		}
		if sec.Group == core.SecretSignIn || sec.Name == "CLAUDE_CODE_OAUTH_TOKEN" {
			continue
		}
		v, st := a.resolver().Resolve(ctx, s.sp.ID, expandPath(a.Files, s.sp.Path), sec, approved, false)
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
		Reads: m.reads, Writes: m.writes, ReadFiles: m.readFiles,
		BentoReadFiles: m.bentoReadFiles, BentoWrites: m.bentoWrites,
		Network: s.sb.Network, BentoPort: bentoPort, Ports: ports, GPU: gpu, WebKit: webkit, Terminals: terminals,
		UserTemp: inspect.UserTemp(a.Files, a.runOutput),
		ReadOnly: []string{filepath.Join(expandPath(a.Files, s.sp.Path), sandbox.SettingsDir)},
	}
	realPaths(a.Files, &policy)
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
	enter := func(name string) {
		update(func(p *core.PaneSandbox) { enterStep(p, name, a.now()) })
	}
	if hasStep(s.steps, stepApprovals) {
		enter(stepApprovals)
	}
	if pending := sandbox.Ungranted(s.sb, s.sp, "", s.settings); len(pending) > 0 {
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
			back := a.beforeGivingSettings(s, filepath.Join(state, codexBack.file), codexBack)
			entries, err := codexConfig(a.Files, a.terminalCodexHome(), state, s.sb.Home, s.mcp.out.swapped)
			if err != nil {
				return term.Options{}, core.PaneSandbox{}, err
			}
			back()
			for _, entry := range entries {
				target := filepath.Join(state, entry.Name)
				if st, err := a.Files.Lstat(target); err == nil {
					if st.Mode()&os.ModeSymlink == 0 {
						return term.Options{}, core.PaneSandbox{}, saidErr{fmt.Errorf("Codex's imported %s is no longer a link. Restore it before restarting.", entry.Name)}
					}
					if err := a.Files.Remove(target); err != nil {
						return term.Options{}, core.PaneSandbox{}, err
					}
				}
				if err := a.Files.Symlink(entry.Source, target); err != nil {
					return term.Options{}, core.PaneSandbox{}, err
				}
				m.reads = append(m.reads, entry.Source)
				for _, l := range entry.Links {
					m.reads = append(m.reads, l.Source)
				}
			}
			reads, writes, err := macCodexSkills(a.Files, state, a.terminalCodexHome(), m.home, s.sb.Skills)
			if err != nil {
				return term.Options{}, core.PaneSandbox{}, err
			}
			m.reads, m.writes = append(m.reads, reads...), append(m.writes, writes...)
			m.writes = append(m.writes, state)
			l.Key.Env = codexEnvWithoutHome(l.Key.Env)
			l.Key.Env = append(l.Key.Env, "CODEX_HOME="+state)
			l.PrivateCodexHome = state
			l.CodexMCP = append(l.CodexMCP, `sandbox_mode="danger-full-access"`)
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
			if real, err := a.Files.EvalSymlinks(program); err == nil {
				m.reads = append(m.reads, filepath.Dir(filepath.Dir(real)), filepath.Dir(real), filepath.Dir(program))
			}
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
		m.writes = append(m.writes, conversations...)
		if s.key.SignsInItself {
			if s.sessions, err = a.planSessions(s.account); err != nil {
				return term.Options{}, core.PaneSandbox{}, err
			}
			if s.sessions != "" {
				m.bentoWrites = append(m.bentoWrites, s.sessions)
				m.env = append(m.env, "CLAUDE_SECURESTORAGE_CONFIG_DIR="+s.sessions)
			}
			s.macClaude = m.d.claude
			if err := seedMacSignIn(a.Files, m.d.claude, s.signIn, s.signedIn); err != nil {
				return term.Options{}, core.PaneSandbox{}, err
			}
		}
		reads, writes, err := macClaudeSkills(a.Files, m.d.claude, claudeHome, s.sb.Skills)
		if err != nil {
			return term.Options{}, core.PaneSandbox{}, err
		}
		m.reads, m.writes = append(m.reads, reads...), append(m.writes, writes...)
		if s.forkFrom != "" {
			switch {
			case claudeTranscriptIn(a.Files, m.d.claude, s.sessionID):
				l.ForkFrom, l.Resume = "", true
			case !claudeTranscriptIn(a.Files, m.d.claude, s.forkFrom):
				return term.Options{}, core.PaneSandbox{}, fmt.Errorf("claude's conversation %s, which this tab goes on with, isn't in this sandbox's home, so it can't go on here; bento starts no new one in its place", s.forkFrom)
			}
		}
		m.env = append(m.env, "CLAUDE_CONFIG_DIR="+m.d.claude)
		program := agent.ResolveClaude(a.Files)
		if f := strings.Fields(l.Command); len(f) > 0 && strings.HasPrefix(f[0], "/") {
			program = f[0]
		}
		if strings.HasPrefix(program, "/") {
			if real, err := a.Files.EvalSymlinks(program); err == nil {
				m.reads = append(m.reads, filepath.Dir(filepath.Dir(real)), filepath.Dir(real), filepath.Dir(program))
			}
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
			if typed := a.typedEnv(s.integ, a.TypedHelper); len(typed) > 0 {
				m.env = append(m.env, typed...)
				m.reads = append(m.reads, filepath.Dir(a.TypedHelper))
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
			line = l.Key.Prelude() + "exec " + shellQuoteApp(a.SelfBinary) + " codex-controlled"
		}
		lines := agent.Explain(l.Invocation(agent.Provenance{Command: s.commandFrom, Sandbox: "the Mac sandbox", Asked: s.mcp.out.asked}))
		a.post(func() { a.setPaneCommand(s.paneID, lines) })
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
	facts := []string{macGitFact(s.sb, m.g), sandbox.NetworkName(s.sb.Network) + " network", "your Mac's toolchains"}
	if s.kind == sandbox.KindAgent && s.sb.Git == core.GitCommit && !m.g.Linked && !m.g.None() {
		s.mainGitCommon = m.g.Common
	}
	ps := core.PaneSandbox{Type: core.SandboxMac, Phase: core.PhaseRunning, Facts: facts, Amber: amber, Missing: m.missing, Started: a.now(), Key: sandbox.Key(s.sb)}
	if s.kind == sandbox.KindAgent {
		ps.Env = macEnv(envStart{sb: s.sb, git: m.g, worktree: s.worktree, macHome: m.home, missing: m.missing}, filepath.Join(expandPath(a.Files, s.sp.Path), sandbox.SettingsDir))
	}
	return term.Options{Command: argv[0], Args: argv[1:], Dir: s.startDir, Env: m.env, OnlyEnv: true}, ps, nil
}

func realPaths(fsys files.FS, p *seatbelt.Policy) {
	real := func(s string) string {
		if s == "" {
			return s
		}
		if r, err := fsys.EvalSymlinks(s); err == nil {
			return r
		}
		if r, err := fsys.EvalSymlinks(filepath.Dir(s)); err == nil {
			return filepath.Join(r, filepath.Base(s))
		}
		return s
	}
	p.Worktree, p.Home, p.UserTemp = real(p.Worktree), real(p.Home), real(p.UserTemp)
	g := &p.Git
	g.DotGit, g.Common, g.Admin, g.HooksPath = real(g.DotGit), real(g.Common), real(g.Admin), real(g.HooksPath)
	for i := range g.Nested {
		g.Nested[i] = real(g.Nested[i])
	}
	for i := range g.Others {
		g.Others[i].Path, g.Others[i].Hooks = real(g.Others[i].Path), real(g.Others[i].Hooks)
	}
	for _, list := range []*[]string{&p.Reads, &p.Writes, &p.ReadFiles, &p.WriteFiles, &p.Deny, &p.ReadOnly, &p.BentoReadFiles, &p.BentoWrites} {
		for i := range *list {
			(*list)[i] = real((*list)[i])
		}
	}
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
		if err := own.relink(e.Name, e.Source); err != nil {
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
		cur, _ = io.ReadAll(f)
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
	type place struct{ dir, at string }
	places := []place{{filepath.Join(claudeHome, "skills"), ".claude/skills"}}
	if kind == core.AgentCodex {
		places = []place{{filepath.Join(macHome, ".agents", "skills"), ".agents/skills"}, {filepath.Join(codexHome, "skills"), ".codex/skills"}}
	}
	var out []sandbox.SkillsFolder
	for _, p := range places {
		if s, ok := inspect.Skills(fsys, p.dir, p.at); ok {
			out = append(out, s)
		}
	}
	return out
}

func skillsPaths(folders []sandbox.SkillsFolder, mode core.SkillsMode) (reads, writes []string) {
	var paths []string
	for _, s := range folders {
		paths = append(paths, s.Source)
		for _, l := range s.Links {
			paths = append(paths, l.Source)
		}
	}
	if mode == core.SkillsWrite {
		return nil, paths
	}
	return paths, nil
}

func linkSkills(fsys files.FS, link, source string) (bool, error) {
	if st, err := fsys.Lstat(link); err == nil {
		if st.Mode()&os.ModeSymlink == 0 {
			return false, nil
		}
		if err := fsys.Remove(link); err != nil {
			return false, err
		}
	}
	if source == "" {
		return false, nil
	}
	return true, fsys.Symlink(source, link)
}

func macClaudeSkills(fsys files.FS, dir, claudeHome string, mode core.SkillsMode) (reads, writes []string, err error) {
	var folders []sandbox.SkillsFolder
	if mode != core.SkillsOff {
		folders = skillsFolders(fsys, core.AgentClaude, claudeHome, "", "")
	}
	source := ""
	if len(folders) > 0 {
		source = folders[0].Source
	}
	linked, err := linkSkills(fsys, filepath.Join(dir, "skills"), source)
	if err != nil || !linked {
		return nil, nil, err
	}
	reads, writes = skillsPaths(folders, mode)
	return reads, writes, nil
}

func macCodexSkills(fsys files.FS, state, codexHome, macHome string, mode core.SkillsMode) (reads, writes []string, err error) {
	var folders []sandbox.SkillsFolder
	if mode != core.SkillsOff {
		folders = skillsFolders(fsys, core.AgentCodex, "", codexHome, macHome)
	}
	source := ""
	for _, s := range folders {
		if s.At == ".codex/skills" {
			source = s.Source
		}
	}
	if _, err := linkSkills(fsys, filepath.Join(state, "skills"), source); err != nil {
		return nil, nil, err
	}
	reads, writes = skillsPaths(folders, mode)
	return reads, writes, nil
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
		b, err := io.ReadAll(f)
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
