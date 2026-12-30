package app

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"maps"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/perf"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/caches"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/claudebin"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/cnf"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/detect"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/docker"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/image"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/inspect"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/tools"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/vm"
	"github.com/ThreeDotsLabs/bento/internal/statusline"
	"github.com/ThreeDotsLabs/bento/internal/term"
)

type sandboxStart struct {
	kind                                 string
	openNetwork                          bool
	skillsLeft                           []string
	heldLeft                             []string
	noSocket                             string
	cols, rows                           int
	at                                   string
	board                                *waitBoard
	ocLaunch                             agent.Launch
	ocProfile                            string
	ocEnv                                []string
	macScripts                           []string
	ocPassword                           string
	ocSettings                           []byte
	ocDeclared                           []byte
	ocInShell                            bool
	paneID                               core.ID
	gen                                  int
	sp                                   core.Space
	wt                                   core.Worktree
	sb                                   core.Sandbox
	command, commandFrom                 string
	noAsking                             bool
	toolsAt                              map[string]string
	integ                                string
	hook                                 bool
	hookOwn                              []cnf.Own
	hookReady                            bool
	provider                             core.AgentKind
	otherFiles                           []sandbox.OtherSpaceFiles
	spaces                               []sandbox.SpaceFolders
	spaceAt                              int
	shared                               []string
	worktree                             string
	startDir                             string
	relDir                               string
	sessionID                            string
	resume                               bool
	mustResume                           bool
	forkFrom, forkDir                    string
	mode                                 string
	effort, effortFrom                   string
	model                                string
	opencodeSignIns                      func(context.Context, agent.OpencodeSignIns)
	pending                              pendingWorktree
	concierge                            bool
	hookURL, toolsURL, macHook, bootBase string
	settings                             core.SandboxSettings
	engines                              []core.EngineFact
	try                                  bool
	noTrack                              bool
	mcpLeftOut                           bool
	mcp                                  struct {
		in  mcpStart
		out mcpStarted
	}
	macTools struct {
		paths, env []string
		store      string
	}
	image         string
	mainGitCommon string
	trace         *perf.Tracer
	engineName    string
	mounted       map[string]bool
	det           detect.Detection
	detected      bool
	key           agent.AccountKey
	account       core.Account
	signIn        core.SignInReading
	signedIn      bool
	sessions      string
	boot          sandbox.Boot
	macClaude     string
	fallback      bool
	diskOK        bool
	helperKept    bool
	vmAnswer      vmAnswer
	vmWithout     []string
	vmMac         netip.Addr
	ctx           context.Context
	steps         []core.StartStep
	began         time.Time
	say           func(string)
	vmBusy        bool
	actor         analytics.Actor
	restart       bool
	kept          *agent.Tokens
	relayPort     int
}

func (s *sandboxStart) termSize() sandbox.TermSize {
	if s.cols <= 0 || s.rows <= 0 {
		return sandbox.TermSize{Cols: defaultGrid[0], Rows: defaultGrid[1]}
	}
	return sandbox.TermSize{Cols: s.cols, Rows: s.rows}
}

func (s *sandboxStart) forkOf(p core.Pane) {
	if s.kind != sandbox.KindAgent || p.Fork == nil || p.Saved {
		return
	}
	s.forkFrom, s.forkDir, s.mustResume = p.Fork.Session, p.Fork.Dir, false
}

type sandboxContainer struct {
	id         string
	engine     sandbox.Engine
	worktree   string
	locked     bool
	pane       core.ID
	gitCommon  string
	began      time.Time
	bentoPorts []int
	volumes    []string
	noOpencode bool
}

func mounted(engine, volume string) string { return engine + "\x00" + volume }

func (a *App) mountedVolumes() map[string]bool {
	out := map[string]bool{}
	for _, c := range a.sbx.containers {
		for _, v := range c.volumes {
			out[v] = true
		}
	}
	return out
}

func (a *App) scopeFor(sp core.Space, sb core.Sandbox) toolScope {
	rank := sandbox.Rank(sb)
	if rank == 0 {
		return toolScope{rank: rank, sandboxed: sb.On(), others: sb.Worktrees}
	}
	return toolScope{space: sp.ID, rank: rank, sandboxed: sb.On(), others: sb.Worktrees}
}

func (a *App) mountedScope(sp core.Space, sb core.Sandbox, others []sandbox.OtherSpaceFiles) toolScope {
	sc := a.scopeFor(sp, sb)
	for _, o := range others {
		if sc.mounted == nil {
			sc.mounted = map[core.ID]bool{}
		}
		sc.mounted[o.Space] = true
	}
	return sc
}

func (a *App) otherFilesOf(sp core.Space) []sandbox.OtherSpaceFiles {
	var out []sandbox.OtherSpaceFiles
	for _, other := range a.State.Spaces {
		if other.ID == sp.ID || !a.State.ReachFrom(sp, other).Read {
			continue
		}
		o := sandbox.OtherSpaceFiles{Space: other.ID, Name: other.Name}
		seen := map[string]bool{}
		for _, p := range append([]string{other.Path}, worktreePaths(other)...) {
			if p = filepath.Clean(expandPath(a.Files, p)); !seen[p] {
				seen[p] = true
				o.Paths = append(o.Paths, p)
			}
		}
		out = append(out, o)
	}
	return out
}

func worktreePaths(sp core.Space) []string {
	out := make([]string, 0, len(sp.Worktrees))
	for _, wt := range sp.Worktrees {
		out = append(out, wt.Path)
	}
	return out
}

func startSpace(sp core.Space) core.Space {
	sp.Worktrees = slices.Clone(sp.Worktrees)
	return sp
}

func (a *App) paneSandbox(sp core.Space, p core.Pane) core.Sandbox {
	return sandbox.ForPane(sp, p, a.State.Sandboxing.UsualNetwork)
}

func (a *App) startSandboxed(now time.Time, paneID core.ID, kind string, resume bool) {
	sp, wt, p, ok := a.State.Pane(paneID)
	if !ok {
		return
	}
	if !a.fileGate(now, paneID, sp) {
		delete(a.sbx.starting, paneID)
		return
	}
	sp, _ = a.State.Space(sp.ID)
	sb := a.paneSandbox(sp, p)
	if kind == sandbox.KindShell {
		a.apply(now, core.SetPaneReach{PaneID: paneID, Reach: core.SandboxReachOf(sb)})
	}
	if sb.Type != core.SandboxDocker && sb.Type != core.SandboxVM {
		a.startSeatbelt(now, paneID, kind, resume)
		return
	}
	a.closeSandboxed(paneID)
	a.abandonStart(paneID, "replaced by a newer start")
	cfg, err := a.agentConfig(sp)
	if err == nil && p.AgentPick != "" && kind == sandbox.KindAgent {
		cfg.Command = p.AgentPick
	}
	var rel, dir string
	if err == nil {
		rel, dir, err = startDir(a.Files, expandHome(a.Files, wt.Path), p, cfg, resume)
	}
	if kind == sandbox.KindShell {
		rel, dir, err = "", expandHome(a.Files, wt.Path), nil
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
		kind: kind, paneID: paneID, gen: a.sbx.gen[paneID], sp: startSpace(sp), wt: wt, sb: sb,
		worktree: expandHome(a.Files, wt.Path), startDir: dir, relDir: rel, sessionID: p.SessionID, resume: resume,
		mustResume: a.mustResume(paneID, resume),
		settings:   a.startSettings(paneID), det: a.sbx.detection, detected: a.sbx.detected, fallback: a.sbx.fallback[paneID],
		diskOK: a.sbx.diskOK[paneID], vmAnswer: a.sbx.vmAnswer[paneID], noTrack: a.State.Settings.AskNotToTrack,
		mounted: a.mountedVolumes(), engines: slices.Clone(a.State.Engines),
		helperKept: a.helperKeepsContainer(paneID), try: a.trying(paneID),
	}
	s.cols, s.rows = a.startSize(paneID)
	s.forkOf(p)
	s.actor, s.restart = a.startAskedBy(paneID)
	s.openNetwork = p.OpenNetwork
	if kind == sandbox.KindAgent && sb.Contains() {
		s.otherFiles = a.otherFilesOf(sp)
	}
	if kind == sandbox.KindAgent {
		s.spaces, s.spaceAt = a.conversationSpaces(sp)
	}
	commandSandbox := s.sb
	if kind == sandbox.KindAgent {
		commandSandbox = commandSandboxOf(p, s.sb)
	}
	s.command, s.commandFrom, s.provider = a.containedAgent(commandSandbox, cfg.Command)
	if kind != sandbox.KindAgent && !s.provider.BuiltIn() {
		s.command, _ = core.SandboxAgentCommand(commandSandbox, cfg.Command)
	}
	if kind == sandbox.KindAgent {
		s.effort, s.effortFrom = paneEffort(p, cfg)
		s.model = p.Model
		s.opencodeSignIns = a.opencodeSignInsFirst(paneID)
	}
	if kind == sandbox.KindShell && !a.State.Settings.ShellIntegrationOff && a.shellInteg.Load() {
		s.integ = a.ShellIntegrationDir
	}
	if (kind == sandbox.KindAgent || kind == sandbox.KindShell) && sb.Type.Containers() {
		s.hook, s.hookOwn = true, a.ownToolsForHook()
	}
	delete(a.sbx.fallback, paneID)
	delete(a.sbx.diskOK, paneID)
	delete(a.sbx.vmAnswer, paneID)
	a.traceStart(s)
	if kind == sandbox.KindAgent && !resume {
		a.giveBackTask(paneID, "start it again")
		s.pending, s.concierge = a.pendingWorktreeFor(sp, wt, paneID)
		s.mode = s.pending.mode
		a.holdTask(s)
	}
	if kind == sandbox.KindAgent {
		s.command, s.noAsking = agentWords(sp.Sandbox, sandbox.PlaceOf(sb), s.agentKind(), s.command, s.mode)
	}
	if a.hooks != nil {
		host, _ := a.bentoInContainer(s.sb)
		port, macBase := a.hooks.Port(), a.hooks.Base()
		tools := kind == sandbox.KindAgent && a.agentsGetTools(s.sb)
		tok := a.hooks.Issue(paneID, tools)
		takes, why := a.helperTakesWhy(kind, s.agentKind(), s.command, false, s.sb)
		if rb, rp, ok := a.helperSandboxBase(); ok && takes && !a.startsInBento(paneID) {
			port, macBase, s.kept = rp, rb, &tok
		}
		a.noteSandboxInBento(paneID, s.kept != nil, takes, why)
		if s.kept != nil && kind == sandbox.KindShell {
			kt := a.hooks.Grant(paneID, a.agentsGetTools(s.sb))
			s.kept = &kt
		}
		if r := a.helperRun.relayAddr(); r != "" {
			s.relayPort = keptPort("http://" + r)
		}
		s.bootBase = "http://" + host + ":" + strconv.Itoa(port)
		s.hookURL, s.toolsURL = tok.HookURL(s.bootBase), tok.ToolsURL(s.bootBase)
		s.macHook = tok.HookURL(macBase)
	}
	if kind == sandbox.KindAgent {
		s.mcp.in = a.mcpStartFor(paneID, sp, wt, s.agentKind(), s.startDir, true, s.sb.Home == core.HomeShared, codexRouteOf(s.agentKind(), codexWhere{sandboxed: true}))
		s.mcp.in.managed, s.mcp.in.base = false, s.hookURL
	}
	if kind == sandbox.KindAgent {
		s.key, s.account = a.registerStart(paneID, sp, startRegs{kind: s.agentKind(), sb: s.sb, others: s.otherFiles, resume: resume})
		if s.key.SignsInItself {
			s.signIn, s.signedIn = a.State.SignInAt(s.account.ID, core.SignInSandboxes)
			a.listSignInStep(now, paneID, s.account, s.agentKind())
		}
	} else {
		a.setToolScope(paneID, a.mountedScope(sp, s.sb, s.otherFiles))
		if listedAddresses(s.sb) {
			a.setShellTunnel(paneID, tunnelRuleOf(s.sb))
		}
	}
	s.ctx = a.startContext(paneID)
	s.steps, s.began = a.stepsFor(s), now
	if s.sb.Type == core.SandboxVM {
		s.vmBusy = a.vmRunsOthers(sp, paneID) && s.vmAnswer != vmRestarted
	}
	a.apply(now, core.SetPaneSandbox{PaneID: paneID, Sandbox: core.PaneSandbox{Type: s.sb.Type, Phase: core.PhasePreparing, Progress: "Preparing the sandbox", Steps: s.steps, Began: now}})
	a.background(func() { a.runSandboxStart(s) })
}

var errNotBuilt = errors.New("this sandbox isn't available in this version of bento")

func (a *App) runSandboxStart(s *sandboxStart) {
	ps := core.PaneSandbox{Type: s.sb.Type, Phase: core.PhasePreparing, Steps: slices.Clone(s.steps), Began: s.began}
	var mu sync.Mutex
	var update func(f func(*core.PaneSandbox))
	var starts []perf.StartTrace
	if st := a.perfStore(); st != nil {
		starts = st.Starts()
	}
	s.board = newPlaceBoard(a.now, "", starts, a.usual(), func(step string, waits []core.StepWait) {
		update(func(p *core.PaneSandbox) { putWaits(p.Steps, step, waits) })
	})
	ctx := withBoard(stepsOf(s.ctx, s.trace, s.board), s.board)
	var queued *core.PaneSandbox
	update = func(f func(*core.PaneSandbox)) {
		mu.Lock()
		before := ps.Progress
		f(&ps)
		showProgress(&ps, before, ps.Progress)
		snap := ps
		snap.Steps = slices.Clone(ps.Steps)
		waits := queued != nil
		queued = &snap
		mu.Unlock()
		if waits {
			return
		}
		a.post(func() {
			mu.Lock()
			snap := *queued
			queued = nil
			mu.Unlock()
			if a.sbx.gen[s.paneID] == s.gen {
				a.apply(a.now(), core.SetPaneSandbox{PaneID: s.paneID, Sandbox: snap})
			}
		})
	}
	enter := func(name, detail string) {
		s.board.enterPane(name)
		update(func(p *core.PaneSandbox) {
			enterStep(p, name, a.now())
			for i := range p.Steps {
				if p.Steps[i].Name == name && detail != "" {
					p.Steps[i].Detail = detail
				}
			}
		})
	}
	var vmEng sandbox.Engine
	stoppedFor := func(waits string) {
		a.post(func() {
			if a.sbx.gen[s.paneID] == s.gen {
				a.giveBackTask(s.paneID, waits)
			}
		})
	}
	stopped := func() {
		a.post(func() {
			if a.sbx.gen[s.paneID] == s.gen {
				a.giveBackTask(s.paneID, a.tryAgainWaits(s.paneID))
			}
		})
	}
	fail := func(err error) {
		problem := err.Error()
		if out := errOutput(err); out != "" {
			update(func(p *core.PaneSandbox) { p.Log = out })
		}
		var log string
		update(func(p *core.PaneSandbox) { log = p.Log })
		stop := a.stopOf(s, err, log)
		update(func(p *core.PaneSandbox) {
			p.Phase, p.Problem, p.Progress, p.Stop, p.Row = core.PhaseBlocked, problem, "", stop, core.RowOf(err)
			var need vmRestartNeeded
			if errors.As(err, &need) {
				p.VMRestart = &need.VMRestart
			}
			endStep(p, a.now(), core.StepFailed)
		})
		a.diskFailure(s, vmEng, problem, update)
		a.engineDiskFailure(s, problem+"\n"+log, update)
		if s.sb.Type == core.SandboxVM && noSpace(problem) {
			err = analytics.WrapFailure(err, func(u *reportpb.Usage) { u.Sandboxes.StartFailed.VmDiskFull++ })
		}
		a.sandboxFailed(s, err)
		a.countStopped(s, stop, err)
		s.trace.Finish(errorString(problem))
		stopped()
	}
	if s.sb.Type != core.SandboxMac && a.selfGone() {
		fail(errSelfGone)
		return
	}
	if s.sb.Type == core.SandboxVM {
		enter(stepVM, a.vmName(s.sp.ID))
		s.say = func(what string) {
			update(func(p *core.PaneSandbox) { p.Progress = what; buildLine(p, what) })
		}
	}
	done := s.step("Engine")
	eng, info, err := a.sandboxEngine(ctx, s)
	done(err)
	if err != nil {
		var down engineDown
		errors.As(err, &down)
		if s.joinsEngineWait(down) {
			a.post(func() { a.joinEngineWait(s, down) })
			s.trace.Finish(errorString(down.problem))
			return
		}
		update(func(p *core.PaneSandbox) {
			p.Phase, p.Problem, p.Progress, p.EngineDown = core.PhaseBlocked, err.Error(), "", down.name
			var need vmRestartNeeded
			if errors.As(err, &need) {
				p.VMRestart = &need.VMRestart
			}
			if out := errOutput(err); out != "" {
				p.Log = out
			}
			endStep(p, a.now(), core.StepFailed)
		})
		a.sandboxFailed(s, err)
		a.countStopped(s, nil, err)
		if down.name != "" {
			stoppedFor("start " + down.name)
			return
		}
		stopped()
		return
	}
	s.trace.SetEngine(engineName(info))
	s.engineName = info.Name
	s.board.setEngine(info.Name, starts)
	if s.sb.Type == core.SandboxVM {
		vmEng = eng
		if !a.vmDiskGate(ctx, s, eng, update) {
			s.trace.Finish(errorString("the VM's disk is full"))
			a.sandboxFailed(s, analytics.NewFailure("the VM's disk is full", func(u *reportpb.Usage) { u.Sandboxes.StartFailed.VmDiskFull++ }))
			return
		}
	}
	eng = tracedEngine{eng}
	enter(stepGit, s.wt.Branch)
	done = s.step("Git")
	g, err := a.gitFactsOf(s.sp, s.worktree)
	done(err)
	if err != nil {
		fail(err)
		return
	}
	if hooks, ok := startHooksOf(s.sb, g, s.worktree); ok {
		id, common := s.sp.ID, filepath.Clean(g.Common)
		a.post(func() { a.apply(a.now(), core.RecordStartHooks{SpaceID: id, Common: common, Hooks: hooks}) })
	}
	main := expandPath(a.Files, s.sp.Path)
	done = s.step("Image recipe")
	imgRef, build, fingerprint, err := a.sandboxImage(s, main)
	done(err)
	if err != nil {
		fail(err)
		return
	}
	if hasStep(s.steps, stepApprovals) {
		enter(stepApprovals, "")
	}
	if pending := sandbox.Ungranted(s.sb, s.sp, fingerprint, s.settings, s.ownNetwork(sandboxAllowed(s.sp, s.settings))); len(pending) > 0 {
		if err := sandbox.NotAllowedIn(pending); err != nil {
			fail(err)
			return
		}
		update(func(p *core.PaneSandbox) {
			p.Phase, p.Progress, p.Pending = core.PhaseNeedsGrant, "", grantItems(pending)
		})
		a.post(func() {
			if a.sbx.gen[s.paneID] == s.gen {
				a.giveBackTask(s.paneID, "answer whether its commands run on your Mac")
			}
		})
		s.trace.Finish(errorString("waiting for a grant"))
		return
	}
	enter(stepImage, imgRef)
	done = s.step("Image")
	a.freshArgs(ctx, s, build, update)
	there, err := a.ensureImageThere(ctx, eng, imgRef, build, fingerprint, update)
	done(err)
	if err == nil {
		s.checked(a, imageWords(imgRef), imgRef, there)
	}
	if err != nil {
		fail(err)
		return
	}
	if tag, layer := packagesLayer(s.sb, imgRef); layer != nil {
		var named sync.Once
		building := func(f func(*core.PaneSandbox)) {
			named.Do(func() {
				update(func(p *core.PaneSandbox) {
					stepDetail(p, stepImage, "the space's packages: "+strings.Join(s.sb.Packages, ", "))
				})
			})
			update(f)
		}
		done = s.step("Packages")
		there, err := a.ensureImageThere(ctx, eng, tag, layer, "", building)
		done(err)
		if err == nil {
			s.checked(a, "the space's packages", tag, there)
		}
		if err != nil {
			fail(fmt.Errorf("%w%s", err, a.keptImage(s.sp.ID)))
			return
		}
		imgRef = tag
	}
	s.image = imgRef
	update(func(p *core.PaneSandbox) { stepDetail(p, stepImage, "ready") })
	done = s.step("Helper")
	helper, err := a.ensureHelper(ctx, eng, info.Arch, imgRef, s.settings.InstallID)
	done(err)
	if err != nil {
		fail(err)
		return
	}
	s.hookReady = a.installHook(s, helper.dir)
	done = s.step("Image user")
	who, err := a.imageUser(ctx, eng, imgRef, s.sb.Image.User, helper, s.settings.InstallID)
	done(err)
	if err != nil {
		fail(err)
		return
	}
	var toolsVolume string
	var toolsPaths, toolsEnv []string
	if len(s.sb.Toolchains) > 0 {
		enter(stepTools, tools.Words(s.sb.Toolchains))
		done = s.step(stepTools)
		toolsVolume, toolsPaths, toolsEnv, err = a.engineTools(ctx, s, eng, imgRef, info.Arch, update)
		done(err)
		if err != nil {
			fail(err)
			return
		}
	}
	var svcProblems []string
	if s.kind == sandbox.KindAgent && len(s.sb.Services) > 0 {
		enter(stepServices, "")
		done = s.step("Services")
		svcProblems = a.ensureServices(ctx, s.sp, main, s.settings, update)
		done(nil)
	}
	var claudeDir, claudeVersion string
	if step := s.linuxProgram(); step != "" {
		update(func(p *core.PaneSandbox) { p.Progress = "Getting " + step })
		enter(step, "")
		done = s.step(step)
		switch step {
		case stepCodex:
			claudeDir, claudeVersion, err = a.codexForSandbox(ctx, who, update)
		case stepOpencode:
			claudeDir, claudeVersion, err = a.opencodeForSandbox(ctx, s, who, update)
		default:
			claudeDir, claudeVersion, err = a.claudeForSandbox(ctx, who, update)
		}
		done(err)
		if err != nil {
			fail(err)
			return
		}
	}
	facts, err := a.sandboxFacts(s, g, main, who, helper, claudeDir, info)
	if err != nil {
		fail(err)
		return
	}
	if s.kind == sandbox.KindShell {
		facts.CodexBinDir = a.codexHeld(ctx, who)
		a.opencodeInShell(ctx, s, who, &facts)
	}
	facts.ToolsVolume, facts.ToolsPaths, facts.ToolsEnv, facts.ToolsAt = toolsVolume, toolsPaths, toolsEnv, s.toolsAt
	if s.key.SignsInItself && s.kind == sandbox.KindAgent {
		if s.sessions, err = a.planSessions(s.account); err != nil {
			fail(err)
			return
		}
		facts.ClaudeSessions = s.sessions
	}
	for _, c := range facts.Conversations {
		s.shared = append(s.shared, c.Path)
	}
	sweptAt := s.trace.Step(stepPlantedLinks)
	swept := make(chan struct{})
	crash.Go("sandbox-planted-links", func() {
		defer close(swept)
		removePlantedLinks(a.Files, s.shared)
		sweptAt(nil)
	})
	var noGPU, noSocket string
	if s.sb.GPU() {
		if facts.GPU, noGPU = a.startGPU(ctx, s, eng, info, imgRef, helper.volume); noGPU != "" {
			noGPU = "GPU on, none found: " + noGPU
		}
	}
	if sandbox.ClaudeAgent(facts.Agent) && s.sb.Home == core.HomeShared && a.Sandbox.SharedConfig != "" {
		<-swept
		done = s.step("Claude config")
		facts.SharedConfig, err = a.sharedConfig(ctx, facts.ClaudeHome, a.macEngine(ctx, s, eng), imgRef)
		done(err)
		if err != nil {
			fail(err)
			return
		}
		done = s.step("Conversations into the Mac's folders")
		err = a.sharedConversationsHome(s, facts)
		done(err)
		if err != nil {
			fail(err)
			return
		}
	}
	done = s.step("Secrets and boot")
	boot, missing, err := a.sandboxBoot(ctx, s, main, facts)
	done(err)
	if err != nil {
		fail(err)
		return
	}
	s.boot = boot
	payload, _ := json.Marshal(boot)
	var fw *sandbox.Firewall
	var created, img string
	var engMu sync.Mutex
	before := func() (err error) {
		endBoot := a.bootRequested(s.paneID)
		defer func() {
			endBoot(err)
			a.bootServed(s.paneID, err)
			row, fault := core.RowOf(err), netFaultIn(err)
			a.post(func() { a.bootRefused(s.paneID, row, fault) })
			if err == nil && s.kind == sandbox.KindAgent {
				a.post(func() {
					a.stepAfter(a.now(), s.paneID, core.StepContainerStarting, core.StepClaudeStarting, claudeDetail(s.resume, s.sessionID))
				})
			}
		}()
		engMu.Lock()
		id, rules, ref := created, fw, img
		engMu.Unlock()
		if rules == nil || id == "" {
			return nil
		}
		watch := ""
		if s.hookURL != "" {
			watch = s.hookURL + "/" + agent.HookBlocked
		}
		notFound, err := a.installFirewall(context.Background(), eng, id, ref, *rules, facts, watch)
		return a.netLimitsWent(s, info, notFound, err)
	}
	bootTok := ""
	if a.hooks != nil {
		bootTok = a.hooks.SetBoot(payload, before)
	}
	facts.BentoEnv = a.bentoEnv(s, bootTok)
	plan, err := sandbox.Build(s.sb, facts)
	if err != nil {
		a.dropBoot(bootTok)
		fail(err)
		return
	}
	var volumes chan error
	if s.sb.Type != core.SandboxVM && (plan.Firewall == nil || a.firewallReady()) {
		enter(stepVolumes, caches.MountsWords(facts.Caches))
		volumes = make(chan error, 1)
		done := s.step("Volumes")
		planned := plan
		crash.Go("sandbox-volumes", func() {
			err := a.prepareVolumes(ctx, eng, s, planned, who, helper.volume, update)
			done(err)
			volumes <- err
		})
	}
	<-swept
	var binds bindCheck
	plan.Mounts, binds, s.heldLeft = heldBinds(a.Files, plan.Mounts)
	if sandbox.MainCheckoutGitWritable(s.sb, facts) {
		s.mainGitCommon = g.Common
	}
	if s.sb.Type == core.SandboxVM {
		done = s.step("The VM's folders")
		plan, err = a.vmCover(ctx, s, plan)
		done(err)
		if err != nil {
			a.dropBoot(bootTok)
			fail(err)
			return
		}
	}
	engMu.Lock()
	fw, img = plan.Firewall, plan.Image
	engMu.Unlock()
	if plan.Firewall != nil && !a.firewallReady() {
		a.dropBoot(bootTok)
		fail(core.OnRow("sandbox.network", errors.New(noFirewallYet(plan.Firewall)+" Choose "+sandbox.NetworkName(core.NetOpen)+" or "+sandbox.NetworkName(core.NetHost)+".")))
		return
	}
	if volumes != nil {
		err = <-volumes
	} else {
		enter(stepVolumes, caches.MountsWords(facts.Caches))
		if s.sb.Type == core.SandboxVM {
			done = s.step("Volumes from your Mac")
			err = a.seedVMVolumes(ctx, s, eng, plan, update)
			done(err)
			if err != nil {
				a.dropBoot(bootTok)
				fail(err)
				return
			}
		}
		done = s.step("Volumes")
		err = a.prepareVolumes(ctx, eng, s, plan, who, helper.volume, update)
		done(err)
	}
	if err != nil {
		a.dropBoot(bootTok)
		fail(err)
		return
	}
	if s.sb.Docker == core.DockerSocket {
		done = s.step("Docker socket group")
		gid, err := a.socketGID(ctx, eng, imgRef, helper.volume, s.settings.InstallID)
		if gid != "" {
			plan.GroupAdd = []string{gid}
		}
		noSocket = errorText(err)
		done(err)
	}
	name := fmt.Sprintf("bento-%s-%s-%d", strings.ToLower(string(s.paneID)), s.kind, a.now().UnixMilli()%100000)
	enter(stepContainer, "")
	done = s.step("Container")
	removeLeftOfPane(ctx, eng, s)
	if err := binds.again(a.Files, plan.Mounts); err != nil {
		done(err)
		a.dropBoot(bootTok)
		fail(err)
		return
	}
	id, err := eng.Create(ctx, name, binds.forEngine(plan, s.sb.Type == core.SandboxVM), s.termSize())
	done(err)
	if err != nil {
		a.dropBoot(bootTok)
		created := failedThen("The sandbox's container wasn't created."+oswords.Say(docker.Hint(err)), sandboxSaidErr("docker", err))
		fail(analytics.WrapFailure(created, func(u *reportpb.Usage) { u.Sandboxes.StartFailed.ContainerCreateFailed++ }))
		return
	}
	engMu.Lock()
	created = id
	engMu.Unlock()
	locked := false
	if g.Linked && s.kind == sandbox.KindAgent {
		locked = a.lockWorktree(main, s.worktree)
	}
	amber := []string{}
	for _, l := range sandbox.Loosenings(s.sb, fingerprint) {
		if l.Opt == sandbox.OptGPU && noGPU != "" {
			continue
		}
		amber = append(amber, l.Line)
	}
	if noGPU != "" {
		amber = append(amber, noGPU)
	}
	for _, name := range missing {
		amber = append(amber, "Secret "+name+" didn't resolve")
	}
	amber = append(amber, svcProblems...)
	amber = append(amber, s.skillsLeft...)
	amber = append(amber, s.heldLeft...)
	if noSocket != "" {
		amber = append(amber, noSocket)
	}
	a.noteGood(s.sp.ID, imgRef)
	facts2 := chipFacts(s.sb, g, plan)
	var env core.AgentEnv
	if s.kind == sandbox.KindAgent {
		env = containerEnv(envStart{sb: s.sb, git: g, worktree: s.worktree, macHome: facts.MacHome, gpu: s.sb.GPU() && noGPU == "", missing: missing}, plan, info.Arch)
	}
	mu.Lock()
	steps := finishSteps(ps.Steps, a.now())
	mu.Unlock()
	a.post(func() {
		finish := func() {
			a.finishSandboxStart(s, plan, id, eng, bootTok, locked, core.PaneSandbox{
				Type: s.sb.Type, Phase: core.PhaseRunning, Facts: facts2, Amber: amber, Missing: missing,
				Image: imgRef, ClaudeVersion: claudeVersion, Started: a.now(), Key: sandbox.Key(s.sb),
				MemoryMB: int(plan.Memory >> 20), Steps: steps, Began: s.began, Env: env, VMWithout: s.vmWithout,
			})
		}
		if s.kind == sandbox.KindAgent && a.sbx.gen[s.paneID] == s.gen {
			signedIn := func() {
				a.reseedBoot(s, bootTok)
				finish()
			}
			a.noteSandboxClaude(s.paneID, a.containerSignIn(s.sb.Type, eng, imgRef, who.User, claudeDir, s.settings.InstallID))
			if !a.awaitSignIn(a.now(), s.paneID, s.account, s.agentKind(), signedIn, finish) {
				return
			}
		}
		finish()
	})
}

func (a *App) dropBoot(tok string) {
	if a.hooks != nil && tok != "" {
		a.hooks.DropBoot(tok)
	}
}

func chipFacts(sb core.Sandbox, g sandbox.GitFacts, p sandbox.Plan) []string {
	var out []string
	switch {
	case g.None(), sb.Git == core.GitHidden:
		out = append(out, "no git")
	case sb.Git == core.GitCommit:
		out = append(out, "git: can commit")
	default:
		out = append(out, "git read-only")
	}
	switch sb.Worktrees {
	case core.WorktreesRead:
		out = append(out, "other worktrees: read-only")
	case core.WorktreesWrite:
		out = append(out, "other worktrees: read and write")
	}
	out = append(out, sandbox.NetworkRunsName(sb)+" network")
	out = append(out, p.Notes...)
	return out
}

func (a *App) programFailed(now time.Time, s *sandboxStart, ps core.PaneSandbox, err error) {
	stop := a.stopOf(s, err, "")
	blocked := ps
	blocked.Steps = slices.Clone(ps.Steps)
	blocked.Phase, blocked.Problem, blocked.Progress, blocked.Stop, blocked.Row = core.PhaseBlocked, err.Error(), "", stop, core.RowOf(err)
	endStep(&blocked, now, core.StepFailed)
	a.apply(now, core.SetPaneSandbox{PaneID: s.paneID, Sandbox: blocked})
	a.sandboxFailed(s, err)
	a.countStopped(s, stop, err)
	a.giveBackTask(s.paneID, a.tryAgainWaits(s.paneID))
}

func (a *App) sandboxStartGated(s *sandboxStart) bool {
	if s.kind != sandbox.KindAgent {
		return false
	}
	why := cmp.Or(a.State.StartRefused(s.paneID), a.signInRefused(s.paneID))
	if why == "" {
		return false
	}
	a.abandonStart(s.paneID, why)
	delete(a.sbx.starting, s.paneID)
	a.unqueue(s.paneID)
	return true
}

func (a *App) startAgainAsking(now time.Time, s *sandboxStart) {
	if a.sbx.tasks[s.paneID] == s {
		delete(a.sbx.tasks, s.paneID)
		pw := s.pending
		pw.grants, pw.pane = nil, s.paneID
		a.pendTask(string(s.sp.ID)+"\x00"+s.wt.Branch, pw)
	}
	s.trace.Finish(errorString("its space went back to asking before edits and commands: it starts again"))
	delete(a.sbx.starting, s.paneID)
	a.startAgent(now, s.paneID, s.resume)
}

func (a *App) finishSandboxStart(s *sandboxStart, plan sandbox.Plan, id string, eng sandbox.Engine, bootTok string, locked bool, ps core.PaneSandbox) {
	now := a.now()
	_, _, _, alive := a.State.Pane(s.paneID)
	gated := a.sandboxStartGated(s)
	if !alive || a.sbx.gen[s.paneID] != s.gen || a.agentRunner() == nil || gated {
		a.dropBoot(bootTok)
		a.removeContainer(sandboxContainer{id: id, engine: eng, worktree: s.worktree, locked: locked, pane: s.paneID})
		s.trace.Finish(errorString("the pane closed or restarted before its sandbox was ready"))
		return
	}
	if a.asksByNow(s.paneID, sandbox.PlaceOf(s.sb), s.noAsking) {
		a.dropBoot(bootTok)
		a.removeContainer(sandboxContainer{id: id, engine: eng, worktree: s.worktree, locked: locked, pane: s.paneID})
		a.startAgainAsking(now, s)
		return
	}
	a.ranAfterStop(s.paneID)
	opts := a.sandboxTerminal(s, plan, id, eng)
	a.awaitBoot(s)
	if s.kept != nil && s.ocPassword != "" {
		a.helperRun.setServer(s.paneID, s.ocPassword)
	} else if s.kept != nil {
		a.helperRun.setServer(s.paneID, "")
	}
	a.recordStart(s.paneID, sandbox.PlaceOf(s.sb), s.noAsking)
	t, run, err := a.startSandboxedOrKept(s, opts)
	if err != nil {
		a.abandonStart(s.paneID, err.Error())
		a.dropBoot(bootTok)
		a.removeContainer(sandboxContainer{id: id, engine: eng, worktree: s.worktree, locked: locked, pane: s.paneID})
		a.apply(now, startFailedAt(s.paneID, err, now))
		a.programFailed(now, s, ps, err)
		return
	}
	sess := &session{term: t, run: run, agent: s.kind == sandbox.KindAgent, resume: s.resume, started: now, fallback: s.fallback, shared: s.shared}
	sess.pasteMac, sess.pasteInside = a.pasteTargets(s)
	a.sandboxedAgent(sess, s)
	a.sessions.put(s.paneID, sess)
	a.noteStarted(now, s.paneID)
	opencode := s.kind == sandbox.KindAgent && s.agentKind() == core.AgentOpencode
	delete(a.sbx.starting, s.paneID)
	a.endStartContext(s.paneID)
	if a.sbx.plans == nil {
		a.sbx.plans = map[core.ID]sandbox.Plan{}
	}
	if s.kind == sandbox.KindAgent {
		a.sbx.plans[s.wt.ID] = plan
	}
	if a.sbx.containers == nil {
		a.sbx.containers = map[core.ID]sandboxContainer{}
	}
	var volumes []string
	if s.sb.Type != core.SandboxVM {
		for _, v := range plan.Volumes {
			volumes = append(volumes, mounted(s.engineName, v.Name))
		}
	}
	a.sbx.containers[s.paneID] = sandboxContainer{id: id, engine: eng, worktree: s.worktree, locked: locked, pane: s.paneID, gitCommon: s.mainGitCommon, began: now, volumes: volumes, bentoPorts: bentoPortsOf(keptPort(s.bootBase)),
		noOpencode: s.kind == sandbox.KindShell && !s.ocInShell}
	a.watchSandboxSettings(s, id)
	a.noteEngine(eng, s.engineName)
	a.sweepFirstSight(eng)
	if s.sb.Type == core.SandboxVM {
		a.engineIsVM(eng.Endpoint(), s.sp.ID)
	}
	if s.sb.Type == core.SandboxDocker {
		a.engineSeen(now, eng)
	}
	if s.kind != sandbox.KindAgent {
		a.apply(now, core.EnginePaneBack{PaneID: s.paneID})
	}
	if s.kind == sandbox.KindAgent {
		a.apply(now, core.SetPaneStart{PaneID: s.paneID, Dir: s.relDir, At: now})
	}
	a.apply(now, core.SetPaneSandbox{PaneID: s.paneID, Sandbox: ps})
	if opencode {
		a.attachBoxOpencode(s, sess, id, eng)
	}
	a.sandboxUp(s, now)
	if s.kind == sandbox.KindAgent {
		a.startStep(now, s.paneID, core.StepContainerStarting, "")
		t := a.typicalTail(s.paneID, core.StepContainerStarting)
		wait := core.StepWait{What: "Docker is starting the container", Who: "Docker", Since: now, Typical: t.usual, Forecast: t.forecast}
		if slow := s.board.slowLine(); slow != "" {
			wait.Slow, wait.Typical, wait.Forecast = slow, 0, 0
		}
		a.setTailWait(now, s.paneID, wait)
	}
	if s.concierge {
		a.taskRan(s)
		a.handOver(now, s.paneID, s.pending)
	}
	a.forwardsSandboxUp(s.paneID)
}

type SandboxTerminal struct {
	Endpoint  string
	Container string
	Plan      sandbox.Plan
	HookURL   string
	Kept      bool
}

func (a *App) sandboxTerminal(s *sandboxStart, plan sandbox.Plan, id string, eng sandbox.Engine) term.Options {
	t := SandboxTerminal{Endpoint: eng.Endpoint(), Container: id, Plan: plan, HookURL: s.macHook, Kept: s.kept != nil}
	if a.Sandbox.Terminal != nil {
		return a.Sandbox.Terminal(t)
	}
	opts := bridgeOptions(a.SelfBinary, t, s.paneID)
	opts.Env = []string{"BENTO_PANE_ID=" + string(s.paneID)}
	return opts
}

func (a *App) bentoInContainer(sb core.Sandbox) (host, socket string) {
	switch {
	case sb.Network == core.NetHost:
		return "127.0.0.1", ""
	case sb.Type == core.SandboxDocker && a.hooks.Socket() != "":
		return "127.0.0.1", a.hooks.Socket()
	}
	return "host.docker.internal", ""
}

type engineDown struct{ name, key, problem string }

func (e engineDown) Error() string { return e.problem }

func (s *sandboxStart) lastEngine() (core.EngineFact, bool) {
	var found core.EngineFact
	ok := false
	for _, f := range s.engines {
		if f.RemEnv != "" {
			continue
		}
		switch {
		case f.Key == s.settings.Engine && s.settings.Engine != "":
			return f, true
		case f.Down() && (!ok || !found.Down()):
			found, ok = f, true
		case !ok:
			found, ok = f, true
		}
	}
	return found, ok
}

func (s *sandboxStart) joinsEngineWait(down engineDown) bool {
	if s.try || down.key == "" || s.kind != sandbox.KindAgent && s.kind != sandbox.KindShell {
		return false
	}
	if s.resume {
		return true
	}
	for _, f := range s.engines {
		if f.Key == down.key && f.Down() {
			return true
		}
	}
	return false
}

func (a *App) joinEngineWait(s *sandboxStart, down engineDown) {
	if a.sbx.gen[s.paneID] != s.gen {
		return
	}
	f, known := a.State.Engine(down.key)
	name, app, _ := a.engineWords(down.key)
	if known {
		name, app = f.Name, f.App
	}
	at := time.Time{}
	if known && f.Down() {
		at = f.StoppedAt
	}
	a.apply(a.now(), core.SetPaneSandbox{PaneID: s.paneID, Sandbox: core.PaneSandbox{Type: s.sb.Type}})
	a.abandonStart(s.paneID, down.problem)
	a.endStart(a.now(), s.paneID)
	a.apply(a.now(), core.EngineStopped{Key: down.key, Name: name, App: app, At: at, PaneIDs: []core.ID{s.paneID}})
}

func (a *App) sandboxEngine(ctx context.Context, s *sandboxStart) (sandbox.Engine, detect.Engine, error) {
	if a.sbx.swept != nil {
		select {
		case <-a.sbx.swept:
		case <-ctx.Done():
			return nil, detect.Engine{}, ctx.Err()
		}
	}
	return a.engineNow(ctx, s)
}

func (a *App) engineNow(ctx context.Context, s *sandboxStart) (sandbox.Engine, detect.Engine, error) {
	if s.sb.Type == core.SandboxVM {
		return a.vmEngine(ctx, s)
	}
	if a.Sandbox.Engine != nil {
		return a.Sandbox.Engine, a.Sandbox.EngineInfo, nil
	}
	e, det, ok := a.engineFound(ctx, s)
	if !ok {
		if down, isDown := det.Down(); isDown {
			return nil, detect.Engine{}, analytics.WrapFailure(engineDown{name: down.Name, key: down.Endpoint, problem: oswords.Say(det.Problem())}, engineProblem(det))
		}
		if f, known := s.lastEngine(); known {
			return nil, detect.Engine{}, analytics.WrapFailure(engineDown{name: f.Name, key: f.Key, problem: f.Name + " isn't running"}, engineProblem(det))
		}
		return nil, detect.Engine{}, analytics.NewFailure(oswords.Say(det.Problem()), engineProblem(det))
	}
	a.sbx.mu.Lock()
	defer a.sbx.mu.Unlock()
	if a.sbx.clients == nil {
		a.sbx.clients = map[string]sandbox.Engine{}
	}
	if c, ok := a.sbx.clients[e.Endpoint]; ok {
		return c, e, nil
	}
	c, err := a.dialEngine(e.Endpoint, engineName(e))
	if err != nil {
		return nil, e, err
	}
	a.sbx.clients[e.Endpoint] = c
	return c, e, nil
}

func (a *App) engineFound(ctx context.Context, s *sandboxStart) (detect.Engine, detect.Detection, bool) {
	if !s.detected {
		det := a.sandboxDetect()(ctx)
		if det.Unheard() {
			det.Engines = a.sandboxEnginesPatiently()(ctx)
		}
		e, ok := det.Engine(s.settings.Engine)
		return e, det, ok
	}
	det := s.det
	if e, ok := det.Engine(s.settings.Engine); ok {
		return e, det, true
	}
	det.Engines = a.sandboxEngines()(ctx)
	if det.Unheard() {
		det.Engines = a.sandboxEnginesPatiently()(ctx)
	}
	e, ok := det.Engine(s.settings.Engine)
	if ok {
		a.post(func() { a.sbx.detection.Engines = det.Engines })
	}
	return e, det, ok
}

func (a *App) sandboxImage(s *sandboxStart, main string) (ref string, build *sandbox.BuildRequest, fingerprint string, err error) {
	if s.sb.Image.Dockerfile == "" {
		return image.Tag(), &sandbox.BuildRequest{Tag: image.Tag(), Context: image.Context(), Dockerfile: "Dockerfile", Labels: map[string]string{sandbox.LabelManaged: "true"}}, "", nil
	}
	dockerfile := filepath.Join(main, s.sb.Image.Dockerfile)
	ctxDir := filepath.Dir(dockerfile)
	if s.sb.Image.Context != "" {
		ctxDir = filepath.Join(main, s.sb.Image.Context)
	}
	rel, err := filepath.Rel(ctxDir, dockerfile)
	if err != nil || strings.HasPrefix(rel, "..") {
		return "", nil, "", saidErr{fmt.Errorf("The Dockerfile %s isn't inside its build folder.", s.sb.Image.Dockerfile)}
	}
	if err := inCheckout(a.Files, main, ctxDir, dockerfile); err != nil {
		return "", nil, "", saidErr{fmt.Errorf("The build folder %s of %s leads out of its checkout: %w.", cmp.Or(s.sb.Image.Context, filepath.Dir(s.sb.Image.Dockerfile)), s.sb.Image.Dockerfile, err)}
	}
	walk := ctxDir
	if real, err := a.Files.EvalSymlinks(ctxDir); err == nil {
		walk = real
	}
	tarball, fp, err := contextTar(a.Files, main, walk)
	if err != nil {
		return "", nil, "", buildFolderUnread(main, ctxDir, err)
	}
	tag := s.sb.Image.Tag
	if tag == "" {
		tag = "bento/space-" + strings.ToLower(string(s.sp.ID)) + ":latest"
	}
	args := map[string]string{}
	for _, kv := range s.sb.Image.Args {
		args[kv.Key] = kv.Value
	}
	return tag, &sandbox.BuildRequest{Tag: tag, Context: tarball, Dockerfile: rel, Args: args, Labels: map[string]string{sandbox.LabelManaged: "true", labelFingerprint: fp}}, fp, nil
}

const labelFingerprint = "dev.bento.fingerprint"

func imageKey(fp string, build *sandbox.BuildRequest) string {
	if build == nil || len(build.Args) == 0 {
		return fp
	}
	keys := make([]string, 0, len(build.Args))
	for k := range build.Args {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	h := sha256.New()
	h.Write([]byte(fp))
	for _, k := range keys {
		fmt.Fprintf(h, "\x00%s=%s", k, build.Args[k])
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

func (a *App) ensureImage(ctx context.Context, eng sandbox.Engine, ref string, build *sandbox.BuildRequest, fp string, update func(func(*core.PaneSandbox))) error {
	_, err := a.ensureImageThere(ctx, eng, ref, build, fp, update)
	return err
}

func (a *App) ensureImageThere(ctx context.Context, eng sandbox.Engine, ref string, build *sandbox.BuildRequest, fp string, update func(func(*core.PaneSandbox))) (bool, error) {
	exists, err := eng.ImageExists(ctx, ref)
	if err != nil {
		return false, failedThen("bento couldn't check "+imageWords(ref)+" in Docker.", sandboxSaidErr("docker", err))
	}
	fp = imageKey(fp, build)
	if build != nil {
		build.Labels[labelFingerprint] = fp
	}
	if exists && fp != "" {
		if cfg, err := eng.ImageConfig(ctx, ref); err == nil && cfg.Labels[labelFingerprint] != fp {
			exists = false
		}
	}
	if exists && fp == "" && build != nil {
		if cfg, err := eng.ImageConfig(ctx, ref); err == nil && cfg.Labels[labelFingerprint] != "" {
			exists = false
		}
	}
	if exists {
		return true, nil
	}
	if build == nil {
		update(func(p *core.PaneSandbox) { p.Phase, p.Progress = core.PhaseBuilding, "Pulling "+ref })
		_, err := onceCtx(ctx, &a.sbx.flight, engineKey(eng, "pull:"+ref), func(ctx context.Context) (struct{}, error) {
			return struct{}{}, eng.Pull(ctx, ref, "", nil)
		})
		if err != nil {
			return false, imageFailed{what: imageWords(ref), verb: "download", err: err}
		}
		return false, nil
	}
	_, err = onceCtx(ctx, &a.sbx.flight, engineKey(eng, "build:"+ref+":"+fp), func(ctx context.Context) (struct{}, error) {
		return struct{}{}, a.buildImage(ctx, eng, ref, *build, update)
	})
	return false, err
}

func (a *App) buildImage(ctx context.Context, eng sandbox.Engine, ref string, build sandbox.BuildRequest, update func(func(*core.PaneSandbox))) (err error) {
	var logMu sync.Mutex
	var log []string
	began := a.now()
	defer func() {
		logMu.Lock()
		text := strings.Join(log, "\n")
		logMu.Unlock()
		if err != nil {
			var failed imageFailed
			if errors.As(err, &failed) {
				text = strings.TrimLeft(text+"\n"+ref+": "+failed.err.Error(), "\n")
			}
		}
		a.noteBuild(ref, began, text, err)
	}()
	step := ""
	board := boardIn(ctx)
	update(func(p *core.PaneSandbox) { p.Phase, p.Progress = core.PhaseBuilding, "Building this space's image" })
	err = eng.Build(ctx, build, func(line string) {
		if done, total, ok := buildCount(line); ok {
			board.buildAt(done, total)
		}
		logMu.Lock()
		log = append(log, line)
		if len(log) > 400 {
			log = log[len(log)-400:]
		}
		if strings.HasPrefix(line, "Step ") {
			step = strings.SplitN(line, " : ", 2)[0]
		}
		text, progress := strings.Join(log, "\n"), "Building this space's image"
		if step != "" {
			progress += " · " + strings.ToLower(step[:1]) + step[1:]
		}
		logMu.Unlock()
		update(func(p *core.PaneSandbox) {
			p.Log, p.Progress = text, progress
			buildLine(p, line)
		})
	})
	if err != nil {
		logMu.Lock()
		text := strings.Join(log, "\n")
		logMu.Unlock()
		return imageFailed{what: imageWords(ref), verb: "build", log: text, err: err}
	}
	return nil
}

func (a *App) imageUser(ctx context.Context, eng sandbox.Engine, ref, override string, helper helperPlace, owner string) (sandbox.Whoami, error) {
	asking := "bento couldn't ask " + imageWords(ref) + " who runs in it."
	cfg, err := eng.ImageConfig(ctx, ref)
	if err != nil {
		return sandbox.Whoami{}, imageUserFailed(failedThen(asking, sandboxSaidErr("docker", err)))
	}
	user := override
	if user == "" {
		user = cfg.User
	}
	if user == "" || user == "root" || user == "0" || strings.HasPrefix(user, "0:") {
		return sandbox.Whoami{}, imageUserFailed(sandbox.ErrRootImage)
	}
	key, keep := ref+"\x00"+user, cfg.ID != ""
	if keep {
		key = imageUserKey(cfg.ID, user, helper.volume)
	}
	w, ok := a.imageUserOf(key)
	if ok {
		return w, nil
	}
	probe := sandbox.WhoamiProbe(ref, user, helper.volume, map[string]string{sandbox.LabelManaged: "true", sandbox.LabelOwner: owner})
	wait := a.Sandbox.ProbeWait
	if wait == 0 {
		wait = probeWait
	}
	ask := func() (int, string, error) {
		ctx, cancel := context.WithTimeout(ctx, wait)
		defer cancel()
		return eng.RunOnce(ctx, probe)
	}
	code, out, err := ask()
	if err == nil && helperDidntSpeak(code, out) {
		if err := a.refillHelper(ctx, eng, helper, ref, owner); err != nil {
			log.Printf("sandbox: %v", err)
		}
		code, out, err = ask()
	}
	kept := func(err error, how string) error {
		return outputErr{text: err.Error(), out: probeLog(out, how, probe), err: err}
	}
	if err != nil {
		how := "docker didn't run it to its end"
		if errors.Is(err, context.DeadlineExceeded) {
			how = "docker didn't say it ended, in " + wait.String()
		}
		return sandbox.Whoami{}, imageUserFailed(kept(failedThen(asking, sandboxSaidErr("docker", err)), how))
	}
	if code != 0 {
		err := kept(errors.New(asking+" "+helperExit(code, out)), fmt.Sprintf("it ended with exit %d", code))
		if helperDied(code, out) {
			return sandbox.Whoami{}, analytics.WrapFailure(err, func(u *reportpb.Usage) { u.Sandboxes.StartFailed.BentoHelperDied++ })
		}
		return sandbox.Whoami{}, imageUserFailed(err)
	}
	if err := json.Unmarshal([]byte(answerLine(out)), &w); err != nil {
		return sandbox.Whoami{}, imageUserFailed(kept(failedThen(asking, err), "it ended with exit 0"))
	}
	if w.UID == 0 {
		return sandbox.Whoami{}, imageUserFailed(sandbox.ErrRootImage)
	}
	w.User = user
	a.keepImageUser(key, w, keep)
	return w, nil
}

const probeWait = 2 * time.Minute

func probeLog(out, how string, probe sandbox.OneShot) string {
	var b strings.Builder
	if out = strings.TrimRight(out, "\n"); out != "" {
		b.WriteString(out + "\n\n")
	}
	b.WriteString("The container bento ran to ask the image who runs in it (" + how + "):\n")
	b.WriteString(probe.Described())
	return b.String()
}

func cnfDir(s *sandboxStart, helper helperPlace) string {
	if !s.hookReady {
		return ""
	}
	return filepath.Join(helper.dir, cnf.Dir)
}

func helperDied(code int, out string) bool {
	return code > 128 && strings.TrimSpace(out) == ""
}

func helperDidntSpeak(code int, out string) bool {
	if code == 0 {
		return false
	}
	for _, line := range said.Lines(out) {
		if strings.HasPrefix(line, "bento: ") {
			return false
		}
	}
	return true
}

func helperExit(code int, out string) string {
	if why := helperSaid(out); why != "" {
		return why
	}
	if helperDied(code, out) {
		return fmt.Sprintf("bento-agent crashed (exit %d) before it printed anything.", code)
	}
	return fmt.Sprintf("bento-agent ended with exit %d and printed nothing.", code)
}

func helperSaid(out string) string {
	why := said.Why(out)
	if why == "" {
		return ""
	}
	if line, ok := strings.CutPrefix(why, "bento: "); ok {
		return "bento-agent said: " + line
	}
	return "The container said: " + why
}

func answerLine(out string) string {
	lines := said.Lines(out)
	if len(lines) == 0 {
		return ""
	}
	return strings.TrimSpace(lines[len(lines)-1])
}

func (a *App) claudeForSandbox(ctx context.Context, who sandbox.Whoami, update func(func(*core.PaneSandbox))) (dir, version string, err error) {
	update(func(p *core.PaneSandbox) { p.Progress = "Asking your Mac's claude which version it is" })
	version, err = a.agentVersion(ctx, a.claudeRelease())
	if err != nil {
		return "", "", analytics.NewFailure(err.Error(), func(u *reportpb.Usage) { u.Sandboxes.StartFailed.ClaudeCodeVersionUnknown++ })
	}
	store := a.claudeStore()
	platform := claudebin.Platform(who.Arch, who.Musl)
	dl := &downloadLine{board: boardIn(ctx), what: "This Mac is downloading Claude Code " + version + " for Linux"}
	defer dl.close()
	dir, err = once(&a.sbx.flight, "claude:"+version+":"+platform, func() (string, error) {
		return store.Ensure(ctx, version, platform, func(done, total int64) {
			dl.count(done, total)
			if total > 0 {
				update(func(p *core.PaneSandbox) {
					p.Progress = fmt.Sprintf("Downloading Claude Code %s for Linux · %d%% of %s", version, done*100/total, megabytesText(total))
				})
			}
		})
	})
	return dir, version, err
}

func (a *App) macAddrs(s *sandboxStart) []netip.Addr {
	var out []netip.Addr
	if a.Sandbox.MacAddresses != nil {
		out = a.Sandbox.MacAddresses()
	}
	if s.vmMac.IsValid() {
		out = append(out, s.vmMac)
	}
	return out
}

func (a *App) sandboxFacts(s *sandboxStart, g sandbox.GitFacts, main string, who sandbox.Whoami, helper helperPlace, claudeDir string, info detect.Engine) (f sandbox.Facts, err error) {
	end := s.step(stepMacFacts)
	defer func() { end(err); err = macNotReady(err) }()
	next := func(name string) {
		end(nil)
		end = s.step(name)
	}
	macHome, _ := a.Files.UserHomeDir()
	macEnv := a.Files.Getenv
	claudeHome := a.Sandbox.ClaudeHome
	if claudeHome == "" {
		var err error
		if claudeHome, err = inspect.ClaudeDir(a.Files); err != nil {
			return sandbox.Facts{}, err
		}
	}
	cache := a.sandboxCache()
	f = sandbox.Facts{
		Agent: s.agentKind(),
		Kind:  s.kind, SpaceID: s.sp.ID, SpaceName: s.sp.Name, PaneID: s.paneID, InstallID: s.settings.InstallID,
		Main: main, Worktree: s.worktree, StartDir: s.startDir, Git: g,
		MacHome: macHome, ClaudeHome: claudeHome,
		DefaultImage: firstNonEmpty(s.image, image.Tag()), ImageUser: who.User, ImageHome: who.Home,
		HelperVolume: helper.volume, CnfDir: cnfDir(s, helper), ClaudeBinDir: claudeDir,
		EngineMemory: info.Memory, EngineCPUs: info.CPUs, MacEnv: macEnv,
		ShellIntegration: s.integ,
	}
	if s.kind != sandbox.KindAgent {
		f.Agent = core.AgentClaude
	}
	switch {
	case f.Agent == core.AgentCodex:
		f.CodexBinDir, f.ClaudeBinDir = claudeDir, ""
		f.CodexState = a.codexState(s)
	case f.Agent == core.AgentOpencode:
		f.OpencodeBinDir, f.ClaudeBinDir = claudeDir, ""
		f.OpencodeState = a.opencodeStateOf(s.sp.ID)
		if err := a.Files.MkdirAll(f.OpencodeState, 0o700); err != nil {
			return f, err
		}
	case !sandbox.ClaudeAgent(f.Agent):
		f.ClaudeBinDir = ""
	}
	if a.hooks != nil {
		f.ReceiverPort = a.hooks.Port()
		if s.kept != nil {
			f.ReceiverPort = keptPort(s.bootBase)
		}
		_, f.ReceiverSocket = a.bentoInContainer(s.sb)
	}
	f.MacAddrs = a.macAddrs(s)
	if hp := g.HooksPath; hp != "" && strings.HasPrefix(hp, s.worktree+"/") {
		if err := makeHooksIn(a.Files, s.worktree, hp); err != nil {
			return f, fileFailed("bento couldn't make the worktree's hooks folder", err)
		}
	}
	if !g.Linked {
		if err := settingsFolder(a.Files, s.worktree); err != nil {
			return f, settingsFolderFailed(a.Files, s.worktree, "the worktree's", err)
		}
	}
	if s.sb.Worktrees == core.WorktreesWrite {
		for _, o := range g.Others {
			if !o.Main {
				continue
			}
			if err := settingsFolder(a.Files, o.Path); err != nil {
				return f, settingsFolderFailed(a.Files, o.Path, "the main checkout's", err)
			}
		}
	}
	f.OtherSpaces, f.OtherSpacesMissing = presentOtherFiles(a.Files, s.otherFiles)
	next(stepGitIdentity)
	if a.Sandbox.Identity != nil {
		f.UserName, f.UserEmail = a.Sandbox.Identity()
	} else {
		f.UserName, f.UserEmail = inspect.Identity(a.Files)
	}
	next(stepMCPPlan)
	if s.mcp.in.pane != "" {
		s.mcp.out = a.planMCP(s.mcp.in)
	}
	next(stepAgentHome)
	switch {
	case f.Agent == core.AgentCodex:
		var err error
		back := a.beforeGivingSettings(s, filepath.Join(f.CodexState, codexBack.file), codexBack)
		f.Home, err = codexConfig(a.Files, a.terminalCodexHome(), f.CodexState, s.sb.Home, s.mcp.out.swapped)
		if err != nil {
			return f, err
		}
		back()
	case f.Agent == core.AgentOpencode:
		var err error
		f.Home, s.ocSettings, err = opencodeBoxSettings(a.Files, filepath.Dir(agent.OpencodeConfigFile(a.Files)), s.sb.Home, s.sb.Skills)
		if err != nil {
			return f, err
		}
		f.OpencodeCarried = a.opencodeCarriedOf(s.sp.ID)
		if s.ocDeclared, err = carryOpencodeSettings(a.Files, s.ocSettings, f.OpencodeCarried, s.sb.Home); err != nil {
			return f, fileFailed("bento couldn't keep OpenCode's settings for this space", err)
		}
		s.ocSettings = nil
	case !sandbox.ClaudeAgent(f.Agent):
	default:
		if s.kind == sandbox.KindAgent && s.sb.Home != core.HomeNone {
			var err error
			if f.Conversations, err = a.conversationsOf(s, claudeHome); err != nil {
				return f, err
			}
		}
		switch s.sb.Home {
		case core.HomeLive:
			f.Home = inspect.Home(a.Files, claudeHome)
			f.Home = append(f.Home, a.statusLineMounts(s.sb, macHome, claudeHome)...)
		case core.HomeShared:
			f.Seed = inspect.Seed(a.Files, claudeHome)
			snap := filepath.Join(a.paneCache(s.sb.Type, s.sp.ID, "claude-json"), string(s.paneID)+".json")
			if b, err := readWholeJSON(a.Files, filepath.Join(macHome, ".claude.json")); err == nil {
				if b, err = agent.MCPKindOf(core.AgentClaude).Swap(b, s.startDir, s.mcp.out.swapped); err != nil {
					return f, err
				}
				if err := a.Files.MkdirAll(filepath.Dir(snap), 0o700); err == nil && writeAtomic(a.Files, snap, b, 0o600) == nil {
					f.ClaudeJSON = snap
				}
			}
		}
	}
	next(stepSandboxFolders)
	if s.sb.Skills != core.SkillsOff {
		f.Skills, s.skillsLeft = a.skillHoldFor(s.sp, s.sb, s.settings).hold(skillsFolders(a.Files, f.Agent, claudeHome, a.terminalCodexHome(), macHome))
	}
	for _, name := range []string{"paste", "empty"} {
		if err := a.Files.MkdirAll(filepath.Join(cache, name), 0o755); err != nil {
			return f, err
		}
	}
	f.PasteDir, _ = a.pasteTargets(s)
	if err := a.Files.MkdirAll(f.PasteDir, 0o755); err != nil {
		return f, err
	}
	f.EmptyFile = filepath.Join(cache, "empty", "gitfile")
	if e, err := a.Files.OpenFile(f.EmptyFile, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o444); err == nil {
		_ = e.Close()
	} else if !errors.Is(err, os.ErrExist) {
		return f, err
	}
	next(stepCacheFacts)
	found, _ := caches.Detect(a.Files, main)
	choices := caches.Choices(s.sb.Caches, found)
	modCache, private := "", ""
	for _, c := range choices {
		if c.Strategy == core.CacheGoMac && !c.Off {
			modCache, private = inspect.Go(a.runOutput)
		}
	}
	downloads, _ := inspect.GoDownloads(a.Files, modCache)
	f.GoPrivate = private
	f.Caches = caches.Resolve(s.settings.InstallID, s.sp.ID, choices, macHome, downloads, a.Files.Getenv)
	makeMacCaches(a.Files, f.Caches)
	for i, c := range f.Caches {
		if c.MacRead == "" {
			continue
		}
		if st, err := a.Files.Stat(c.MacRead); err != nil || !st.IsDir() {
			f.Caches[i].MacRead, f.Caches[i].MacReadEnv = "", nil
		}
	}
	f.ListedHosts = listedHosts(context.Background(), sandbox.ListedNames(s.sb))
	return f, nil
}

func makeMacCaches(fsys files.FS, cs []sandbox.CacheMount) {
	for _, c := range cs {
		if c.Strategy == core.CacheMac && c.MacPath != "" {
			makeMissing(fsys, c.MacPath)
		}
	}
}

func (a *App) bentoEnv(s *sandboxStart, bootTok string) []string {
	env := agentStartEnvOf(startEnvIn(s, sandbox.Facts{})).Bento
	env = append(env, "BENTO_HOOK_URL="+s.hookURL, "BENTO_HOOKS=http")
	if bootTok != "" {
		env = append(env, "BENTO_BOOT_URL="+s.bootBase+"/boot/"+bootTok)
	}
	return env
}

func (a *App) sandboxBoot(ctx context.Context, s *sandboxStart, main string, f sandbox.Facts) (sandbox.Boot, []string, error) {
	b := sandbox.Boot{Kind: s.kind, Env: map[string]string{}, OwnClaude: s.sb.Image.OwnClaude, Root: sandbox.RootAllowed(s.sb), ShellIntegration: s.integ != ""}
	may := secretsMay(s.sp, s.settings)
	var missing []string
	for _, sec := range s.sb.Secrets {
		if !sec.InSandbox() {
			continue
		}
		if sec.LeftOut() {
			continue
		}
		if sec.Group == core.SecretSignIn || sec.Name == "CLAUDE_CODE_OAUTH_TOKEN" {
			continue
		}
		if s.kind != sandbox.KindAgent && sec.Delivery != core.DeliverAll && sec.Delivery != core.DeliverFile {
			continue
		}
		v, st := a.resolver().Resolve(ctx, s.sp.ID, main, sec, may, false)
		if v.Empty() {
			if sec.Required {
				return b, nil, fmt.Errorf("The secret %s couldn't be read. %s", sec.Name, st.Err)
			}
			missing = append(missing, sec.Name)
			continue
		}
		switch sec.Delivery {
		case core.DeliverFile:
			b.Files = append(b.Files, sandbox.BootFile{Path: sec.Path, Mode: 0o600, Content: v.Reveal()})
			b.Env[sec.Name] = sec.Path
		default:
			b.Env[sec.Name] = v.Reveal()
		}
		if sec.Setup != "" {
			b.Setup = append(b.Setup, sec.Setup)
		}
	}
	if s.kind == sandbox.KindAgent {
		if err := a.bootKey(ctx, s, &b); err != nil {
			return b, nil, err
		}
	}
	if s.kind == sandbox.KindShell && listedAddresses(s.sb) && s.hookURL != "" {
		if err := a.bootListedHTTPS(s, &b); err != nil {
			return b, nil, err
		}
	}
	if s.hookReady {
		for k, v := range cnf.Env(sandbox.HelperDir, s.kind == sandbox.KindShell, func(k string) string { return sandboxEnv(s.sb, k) }) {
			b.Env[k] = v
		}
	}
	for _, kv := range agentStartEnvOf(startEnvIn(s, f)).Own {
		name, value, _ := strings.Cut(kv, "=")
		b.Env[name] = value
	}
	b.Setup = append(b.Setup, s.sb.Setup...)
	if s.agentKind() == core.AgentCodex && s.kind == sandbox.KindAgent {
		b.Env["CODEX_HOME"] = filepath.Join(f.ImageHome, ".codex")
		if s.sb.Home == core.HomeLive {
			b.Env["CODEX_HOME"] = filepath.Join(f.MacHome, ".codex")
		}
	} else if s.kind != sandbox.KindAgent || sandbox.ClaudeAgent(s.agentKind()) {
		switch s.sb.Home {
		case core.HomeLive:
			b.Home.Mode = "live"
			a.takeBackShared(ctx, containerBackWhere(s), claudeBack)
			if settings, err := a.Files.ReadFile(filepath.Join(f.ClaudeHome, "settings.json")); err == nil {
				b.Home.Settings = string(a.withOffered(containerBackWhere(s), claudeBack, []byte(safeSettings(settings))))
				a.gaveSettings(containerBackWhere(s), claudeBack, []byte(b.Home.Settings))
			}
			cj, _ := a.Files.ReadFile(filepath.Join(f.MacHome, ".claude.json"))
			b.Home.ClaudeJSON = swappedKeys(claudeJSONKeys(cj, s.startDir, s.sp.Path), s.startDir, s.mcp.out.swapped)
		case core.HomeShared:
			b.Home.Mode, b.Home.StripHooks = "shared", "bento hook"
			cj, _ := a.Files.ReadFile(filepath.Join(f.MacHome, ".claude.json"))
			b.Home.ClaudeJSON = swappedKeys(claudeJSONKeys(cj, s.startDir, s.sp.Path), s.startDir, s.mcp.out.swapped)
		default:
			b.Home.Mode = "none"
		}
		if s.kind == sandbox.KindAgent && s.key.SignsInItself {
			b.Home.ClaudeJSON = seedSignIn(b.Home.ClaudeJSON, s.signIn, s.signedIn)
		}
	}
	if s.kind == sandbox.KindAgent && !sandbox.ClaudeAgent(s.agentKind()) && s.agentKind() != core.AgentCodex {
		inv := agent.Invocation{Kind: s.agentKind(), From: agent.Provenance{Command: s.commandFrom, Words: s.command, Sandbox: "its sandbox", Asked: s.mcp.out.asked, NoAsking: s.noAsking}}
		if s.agentKind() == core.AgentOpencode {
			if err := a.opencodeBoot(s, &b); err != nil {
				return b, nil, err
			}
			inv.Program, inv.Args = "opencode", []string{"serve"}
			inv.From.Effort, inv.From.Model = s.effortFrom, s.model
		} else {
			argv, err := sandboxArgv(s.command)
			if err != nil {
				return b, nil, err
			}
			b.Agent = sandbox.BootAgent{Kind: sandbox.CommandAgent, Argv: argv}
			inv.Program, inv.Own, inv.Wrapped = argv[0], argv[1:], true
		}
		inv.Secrets, inv.Transport = bootNames(s, b)
		inv.Env = core.NoTrackEnv(s.noTrack)
		lines := agent.Explain(inv)
		a.post(func() { a.setPaneCommand(s.paneID, lines, inv.Wrapped) })
		return b, missing, nil
	}
	if s.kind == sandbox.KindAgent {
		argv, err := agentArgv(s.command, s.agentKind(), s.model)
		if err != nil {
			return b, nil, err
		}
		line := a.sandboxStatusLine(s.sp.Name, s.sb, f.MacHome, f.ClaudeHome)
		flags := sandboxAgentFlags(s.key.Ask, s.mcp.out.ask, s.mcp.out.deny, s.mcp.out.repo, s.mode, s.resume, s.toolsURL, s.mcp.out.servers, s.effort, s.model, line)
		if s.agentKind() == core.AgentCodex {
			flags = agent.SandboxCodexFlags(s.key, s.hookURL, s.toolsURL, s.mcp.out.servers, s.effort, s.model, s.noTrack)
		}
		if s.noAsking {
			flags = agent.NoWarning(flags)
		}
		b.Agent = sandbox.BootAgent{Kind: s.agentKind().Name(), Argv: argv, Flags: flags, SessionID: s.sessionID, Resume: s.resume, MustResume: s.mustResume, ForkFrom: s.forkFrom}
		if s.agentKind() != core.AgentCodex && len(f.Conversations) > 0 {
			b.Agent.FormerProjects = sandbox.FormerProjects(s.sb.Home)
		}
		if s.agentKind() == core.AgentCodex {
			b.Agent.Controlled, b.Agent.Mode = true, s.mode
			b.Agent.KeepControl = s.kept != nil
			b.Agent.AskMCP, b.Agent.DenyMCP = s.mcp.out.ask, s.mcp.out.deny
			b.Agent.ToolsURL = s.toolsURL
			if s.toolsURL != "" {
				b.Agent.MCPConfig = concierge.Config(s.toolsURL)
			}
			b.Agent.MCPConfig = withServers(b.Agent.MCPConfig, s.mcp.out.servers)
			if a.hooks != nil {
				a.hooks.SetMCPAliases(s.paneID, agent.CodexMCPAliases(b.Agent.MCPConfig, s.toolsURL))
			}
		}
		secrets, transport := bootNames(s, b)
		inv := sandboxInvocation(argv, flags, s.sessionID, s.resume, s.command, s.commandFrom, s.mcp.out.asked, secrets, transport)
		inv.From.Effort, inv.From.Model, inv.From.NoAsking = s.effortFrom, s.model, s.noAsking
		inv.HookURL = s.hookURL
		inv = inv.WithServers(b.Agent.MCPConfig, s.toolsURL)
		inv.Env = core.NoTrackEnv(s.noTrack)
		lines := agent.Explain(inv)
		a.post(func() { a.setPaneCommand(s.paneID, lines, inv.Wrapped) })
	}
	return b, missing, nil
}

func bootNames(s *sandboxStart, b sandbox.Boot) (secrets, transport []string) {
	secrets = agentSecrets(s.sp.Sandbox)
	for _, name := range slices.Sorted(maps.Keys(b.Env)) {
		if !slices.Contains(secrets, name) && !core.IsNoTrack(name) {
			transport = append(transport, name)
		}
	}
	secrets = slices.DeleteFunc(secrets, func(n string) bool { _, ok := b.Env[n]; return !ok })
	return secrets, transport
}

func sandboxArgv(command string) ([]string, error) {
	if strings.TrimSpace(command) == "" {
		return []string{"claude"}, nil
	}
	return splitArgs(command)
}

func sandboxAgentFlags(askKey bool, ask, deny []string, repo mcp.Answers, mode string, resume bool, toolsURL string, servers map[string]any, effort, model string, line statusline.Line) []string {
	flags := []string{"--settings", agent.SandboxSettings(sandbox.Helper, askKey, ask, deny, repo, line)}
	if mode != "" && !resume {
		flags = append(flags, "--permission-mode", mode)
	}
	flags = append(flags, agent.ClaudeEffortArgs(effort)...)
	flags = append(flags, agent.ClaudeModelArgs(model)...)
	cfg := ""
	if toolsURL != "" {
		cfg = concierge.Config(toolsURL)
	}
	if cfg = agent.WithRepoServers(withServers(cfg, servers), repo.Servers); cfg != "" {
		flags = append(flags, "--mcp-config", cfg)
	}
	if toolsURL != "" {
		flags = append(flags, "--allowedTools", "mcp__bento__*")
	}
	if repo.Strict {
		flags = append(flags, agent.StrictMCPFlag)
	}
	if repo.NoRepoSettings {
		flags = append(flags, agent.RepoSettingsOff...)
	}
	return flags
}

func sandboxInvocation(argv, flags []string, sessionID string, resume bool, command, from string, asked map[string]string, secrets, transport []string) agent.Invocation {
	if core.AgentKindOf(command) == core.AgentCodex {
		var session []string
		if resume {
			session = []string{"resume", sessionID}
		}
		return agent.Invocation{Kind: core.AgentCodex, Program: argv[0], Own: argv[1:], Args: append(session, flags...), Secrets: secrets, Transport: transport,
			From: agent.Provenance{Command: from, Words: command, Sandbox: "its sandbox", Asked: asked}}
	}
	session := []string{"--session-id", sessionID}
	if resume {
		session = []string{"--resume", sessionID}
	}
	own := argv[1:]
	if i := slices.Index(own, "--settings"); i >= 0 && i+1 < len(own) {
		own = slices.Delete(slices.Clone(own), i, i+2)
	}
	return agent.Invocation{Kind: core.AgentClaude, Program: argv[0], Own: own, Args: append(session, flags...), Secrets: secrets, Transport: transport,
		From: agent.Provenance{Command: from, Words: cmp.Or(strings.TrimSpace(command), "claude"), Sandbox: "its sandbox", Asked: asked}}
}

func (a *App) prepareVolumes(ctx context.Context, eng sandbox.Engine, s *sandboxStart, p sandbox.Plan, who sandbox.Whoami, helperVolume string, update func(func(*core.PaneSandbox))) error {
	args := []string{"prepare", "--uid", strconv.Itoa(who.UID), "--gid", strconv.Itoa(who.GID)}
	var mounts []sandbox.Mount
	var copies []string
	need := false
	for _, v := range p.Volumes {
		var labels map[string]string
		if v.Owned {
			labels = map[string]string{sandbox.LabelManaged: "true", sandbox.LabelOwner: s.settings.InstallID}
			if !v.Shared {
				labels[sandbox.LabelSpace] = string(s.sp.ID)
			}
		}
		created := false
		if s.sb.Type == core.SandboxVM || !s.mounted[mounted(s.engineName, v.Name)] {
			update(func(ps *core.PaneSandbox) { ps.Progress = "Asking Docker for volume " + v.Name })
			var err error
			if created, err = eng.EnsureVolume(ctx, v.Name, labels); err != nil {
				return failedThen("bento couldn't make this space's volumes.", sandboxSaidErr("docker", err))
			}
		}
		target := volumeTarget(p.Mounts, v.Name)
		if target == "" {
			continue
		}
		mounts = append(mounts, sandbox.Mount{Kind: sandbox.Volume, Source: v.Name, Target: target})
		if v.Owned || created {
			args = append(args, "--own", target)
		}
		if created && v.CopyFrom != "" {
			src := "/opt/bento/copy/" + v.Name
			mounts = append(mounts, sandbox.Mount{Kind: sandbox.Bind, Source: v.CopyFrom, Target: src, ReadOnly: true})
			args = append(args, "--copy", src+":"+target)
			copies = append(copies, v.Name)
		}
		if created {
			need = true
		}
	}
	for _, pr := range p.Prepare {
		if pr.File {
			args = append(args, "--file", pr.Path)
		} else {
			args = append(args, "--dir", pr.Path)
		}
	}
	key := string(s.sp.ID) + "\x00" + strings.Join(args, " ")
	if a.volumesPrepared(key) && !need {
		return nil
	}
	if len(mounts) == 0 {
		return nil
	}
	mounts = append(mounts, sandbox.HelperMount(helperVolume))
	run := func() (any, error) {
		if a.volumesPrepared(key) && !need {
			return nil, nil
		}
		update(func(ps *core.PaneSandbox) { ps.Progress = "Preparing this space's volumes" })
		code, out, err := eng.RunOnce(ctx, sandbox.OneShot{
			Image: p.Image, User: "0:0", Entrypoint: []string{sandbox.Helper}, Cmd: args, Mounts: mounts,
			Labels: map[string]string{sandbox.LabelManaged: "true", sandbox.LabelOwner: s.settings.InstallID}, Network: "none",
		})
		if err != nil || code != 0 {
			for _, v := range copies {
				_ = eng.RemoveVolume(context.WithoutCancel(ctx), v)
			}
		}
		if err != nil {
			return nil, failedThen("bento couldn't prepare this space's volumes.", sandboxSaidErr("docker", err))
		}
		if code != 0 {
			return nil, errors.New("bento couldn't prepare this space's volumes. " + helperExit(code, out))
		}
		a.sbx.mu.Lock()
		if a.sbx.prepared == nil {
			a.sbx.prepared = map[string]bool{}
		}
		a.sbx.prepared[key] = true
		a.sbx.mu.Unlock()
		return nil, nil
	}
	for {
		if a.sbx.flight.busy("prepare\x00" + key) {
			update(func(ps *core.PaneSandbox) {
				ps.Progress = "Waiting for another " + s.sp.Name + " tab to prepare the same volumes"
			})
		}
		_, err := a.sbx.flight.do("prepare\x00"+key, run)
		if err != nil && errors.Is(err, context.Canceled) && ctx.Err() == nil {
			continue
		}
		return err
	}
}

func volumeTarget(mounts []sandbox.Mount, volume string) string {
	for _, m := range mounts {
		if m.Kind == sandbox.Volume && m.Source == volume && m.Target != sandbox.FormerConfig {
			return m.Target
		}
	}
	return ""
}

func (a *App) volumesPrepared(key string) bool {
	a.sbx.mu.Lock()
	defer a.sbx.mu.Unlock()
	return a.sbx.prepared[key]
}

func (a *App) socketGID(ctx context.Context, eng sandbox.Engine, img, helperVolume, owner string) (string, error) {
	code, out, err := eng.RunOnce(ctx, sandbox.OneShot{
		Image: img, User: "0:0", Entrypoint: []string{sandbox.Helper}, Cmd: []string{"gid", sandbox.SocketPath},
		Mounts: []sandbox.Mount{
			sandbox.HelperMount(helperVolume),
			{Kind: sandbox.Bind, Source: sandbox.SocketPath, Target: sandbox.SocketPath},
		},
		Labels: map[string]string{sandbox.LabelManaged: "true", sandbox.LabelOwner: owner}, Network: "none",
	})
	const reading = "bento couldn't read the group of Docker's socket, so docker in the sandbox may be refused."
	if err != nil {
		return "", failedThen(reading, sandboxSaidErr("docker", err))
	}
	if code != 0 {
		return "", errors.New(reading + " " + helperExit(code, out))
	}
	return answerLine(out), nil
}

func (a *App) closeSandboxed(paneID core.ID) (removed func()) {
	return a.closeSandboxedAfter(paneID, nil)
}

func (a *App) closeSandboxedAfter(paneID core.ID, first func()) (removed func()) {
	says := a.closeSandboxedSays(paneID, first)
	return func() { _ = says() }
}

func (a *App) closeSandboxedSays(paneID core.ID, first func()) (removed func() error) {
	if c, ok := a.sbx.containers[paneID]; ok {
		delete(a.sbx.containers, paneID)
		a.endForwards(paneID)
		return a.removeContainerSays(c, first)
	}
	return func() error { return nil }
}

func (a *App) removeContainer(c sandboxContainer) (removed func()) {
	return a.removeContainerAfter(c, nil)
}

func (a *App) removeContainerAfter(c sandboxContainer, first func()) (removed func()) {
	says := a.removeContainerSays(c, first)
	return func() { _ = says() }
}

type errContainerStillRuns struct{ line string }

func (e errContainerStillRuns) Error() string {
	return e.line + ": " + remenv.ErrStillRuns.Error()
}

func (e errContainerStillRuns) Is(target error) bool { return target == remenv.ErrStillRuns }

func (a *App) removeContainerSays(c sandboxContainer, first func()) (removed func() error) {
	stillLocked := false
	for _, o := range a.sbx.containers {
		if o.worktree == c.worktree && o.locked {
			stillLocked = true
		}
	}
	if src, ok := a.back.sources[c.pane]; ok && src.container != "" && src.containerID == c.id {
		src = src.withContainer(c)
		then := first
		first = func() {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			a.takeBackNow(ctx, c.pane, src)
			cancel()
			if then != nil {
				then()
			}
		}
		a.forgetSettings(c.pane)
	}
	stops := a.stopsOf(c.worktree)
	stops.Add(1)
	var said error
	done := a.backgroundDone(func() {
		defer stops.Done()
		if first != nil {
			first()
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_ = c.engine.Stop(ctx, c.id, 2*time.Second)
		if err := c.engine.Remove(ctx, c.id); err != nil {
			said = errContainerStillRuns{line: remenv.Line(err.Error(), remenv.MaxDetail)}
		}
		removeSidecars(ctx, c)
		if c.gitCommon != "" {
			a.clearGitLock(c)
		}
		if c.locked && !stillLocked {
			a.unlockWorktree(c.worktree)
		}
	})
	return func() error {
		done()
		return said
	}
}

func removeSidecars(ctx context.Context, c sandboxContainer) {
	if c.pane == "" {
		return
	}
	list, err := c.engine.List(ctx, map[string]string{sandbox.LabelPane: string(c.pane), sandbox.LabelKind: sandbox.KindFirewall})
	if err != nil {
		return
	}
	for _, s := range list {
		_ = c.engine.Remove(ctx, s.ID)
	}
}

func (a *App) stopAllSandboxes(q *Quitting) {
	a.closeAllForwards()
	var wg sync.WaitGroup
	var going []sandboxContainer
	for id, c := range a.sbx.containers {
		delete(a.sbx.containers, id)
		if a.helperKeepsContainer(id) {
			continue
		}
		going = append(going, c)
	}
	if n := len(going); n > 0 {
		q.phase("Docker is removing " + plural(n, "container", "containers"))
	}
	for _, c := range going {
		wg.Add(1)
		crash.Go("removing a container", func() {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
			defer cancel()
			_ = c.engine.Remove(ctx, c.id)
			removeSidecars(ctx, c)
			if c.locked {
				a.unlockWorktree(c.worktree)
			}
		})
	}
	wg.Wait()
}

func (a *App) sweepSandboxes() {
	if a.State.Sandboxing.InstallID == "" {
		return
	}
	anySandbox, anyVM := false, false
	for _, sp := range a.State.Spaces {
		if sp.Sandbox.On() {
			anySandbox = true
		}
		if vmWanted(sp) {
			anyVM = true
		}
	}
	if !anySandbox && a.Sandbox.Engine == nil {
		return
	}
	owner := a.State.Sandboxing.InstallID
	var mains []string
	for _, sp := range a.State.Spaces {
		if sp.Sandbox.On() && !sp.NoGit {
			mains = append(mains, expandHome(a.Files, sp.Path))
		}
	}
	s := &sandboxStart{settings: settingsSnapshot(a.State.Sandboxing)}
	keptPanes, keptDirs := a.keptSandboxes()
	keep := func(c sandbox.Container) bool { return keptPanes[c.Labels[sandbox.LabelPane]] }
	anyVM = anyVM && (a.Sandbox.VM != nil || a.Sandbox.Engine == nil)
	swept := make(chan struct{})
	a.sbx.swept = swept
	a.background(func() {
		defer close(swept)
		for _, main := range mains {
			a.unlockLeftovers(main, keptDirs)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if a.Sandbox.Engine == nil || anyVM && a.Sandbox.VM == nil {
			s.det, s.detected = a.sandboxDetect()(ctx), true
		}
		var done []string
		if eng, _, err := a.engineNow(ctx, s); err == nil && sweepEngine(eng, owner, keep) == nil {
			done = append(done, eng.Endpoint())
		}
		if anyVM {
			done = append(done, a.sweepVMs(s.det, owner, keep)...)
		}
		a.post(func() { a.sweptEngines(done) })
	})
}

func sweepEngine(eng sandbox.Engine, owner string, keep func(sandbox.Container) bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	list, err := eng.List(ctx, map[string]string{sandbox.LabelOwner: owner})
	cancel()
	if err != nil {
		return err
	}
	for _, c := range list {
		if keep(c) {
			continue
		}
		rctx, rcancel := context.WithTimeout(context.Background(), 10*time.Second)
		_ = eng.Remove(rctx, c.ID)
		rcancel()
	}
	return nil
}

func (a *App) sweepVMs(det detect.Detection, owner string, keep func(sandbox.Container) bool) []string {
	if !a.limaThere(det) {
		return nil
	}
	l := a.lima(det)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	all, err := l.List(ctx)
	cancel()
	if err != nil {
		return nil
	}
	prefix := vm.Name(owner, "")
	var done []string
	for _, i := range all {
		if !i.Running() || !strings.HasPrefix(i.Name, prefix) {
			continue
		}
		dctx, dcancel := context.WithTimeout(context.Background(), 10*time.Second)
		eng, _, err := a.vmDocker(dctx, l.Socket(i.Name))
		dcancel()
		if err == nil && sweepEngine(eng, owner, keep) == nil {
			done = append(done, eng.Endpoint())
		}
	}
	return done
}

func (a *App) sweptEngines(keys []string) {
	if a.engines.swept == nil {
		a.engines.swept = map[string]bool{}
	}
	for _, k := range keys {
		a.engines.swept[k] = true
	}
}

func (a *App) sweepFirstSight(eng sandbox.Engine) {
	owner := a.State.Sandboxing.InstallID
	if eng == nil || owner == "" || a.sbx.swept == nil {
		return
	}
	if a.engines.swept == nil {
		a.engines.swept = map[string]bool{}
	}
	if a.engines.swept[eng.Endpoint()] {
		return
	}
	a.engines.swept[eng.Endpoint()] = true
	known := map[string]bool{}
	for i := range a.State.Spaces {
		anyPane(a.State.Spaces[i], func(p core.Pane) bool { known[string(p.ID)] = true; return false })
	}
	for _, c := range a.State.ClosedSpaces {
		anyPane(c.Space, func(p core.Pane) bool { known[string(p.ID)] = true; return false })
	}
	for i := range a.State.Tries {
		known[string(a.State.Tries[i].PaneID())] = true
	}
	keptPanes, _ := a.keptSandboxes()
	keep := func(c sandbox.Container) bool {
		switch c.Labels[sandbox.LabelKind] {
		case sandbox.KindAgent, sandbox.KindShell:
		default:
			return true
		}
		pane := c.Labels[sandbox.LabelPane]
		return pane == "" || known[pane] || keptPanes[pane]
	}
	a.background(func() { _ = sweepEngine(eng, owner, keep) })
}

func removeLeftOfPane(ctx context.Context, eng sandbox.Engine, s *sandboxStart) {
	if s.helperKept || s.settings.InstallID == "" || s.paneID == "" {
		return
	}
	lctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	list, err := eng.List(lctx, map[string]string{sandbox.LabelOwner: s.settings.InstallID, sandbox.LabelPane: string(s.paneID), sandbox.LabelKind: s.kind})
	cancel()
	if err != nil {
		return
	}
	for _, c := range list {
		rctx, rcancel := context.WithTimeout(ctx, 10*time.Second)
		_ = eng.Remove(rctx, c.ID)
		rcancel()
	}
}

func (a *App) firewallReady() bool { return a.Sandbox.NoFirewall == false && firewallBuilt }

func (a *App) lockWorktree(main, dir string) bool {
	return a.gitAt(main).Lock(context.Background(), dir, lockReason) == nil
}

func (a *App) unlockWorktree(dir string) {
	_ = a.gitAt(dir).Unlock(context.Background(), dir)
}

func (a *App) unlockLeftovers(main string, kept map[string]bool) {
	list, err := a.gitAt(main).List(context.Background())
	if err != nil {
		return
	}
	for _, w := range list {
		if w.Locked == lockReason && w.Path != "" && !kept[w.Path] {
			a.unlockWorktree(w.Path)
		}
	}
}

const lockReason = "bento: a sandboxed agent works here"

func megabytesText(n int64) string { return fmt.Sprintf("%.0f MB", float64(n)/1e6) }

func (a *App) bootKey(ctx context.Context, s *sandboxStart, b *sandbox.Boot) error {
	for _, kv := range s.key.Env {
		name, value, _ := strings.Cut(kv, "=")
		b.Env[name] = value
	}
	if s.key.Ask {
		name, value, _ := strings.Cut(s.key.TTLEnv(), "=")
		b.Env[name] = value
	}
	if s.key.Variable != "" {
		key, err := a.keyFor(ctx, s.paneID)
		if err != nil {
			return fmt.Errorf("%s has no key: %w: Settings › Accounts › %s, Sign In…", s.account.Name, err, s.account.Name)
		}
		b.Env[s.key.Variable] = key
	}
	if s.key.Proxy {
		return a.bootProxy(ctx, s, b)
	}
	if s.key.ListedHTTPS {
		return a.bootListedHTTPS(s, b)
	}
	return nil
}

func presentOtherFiles(fs files.FS, others []sandbox.OtherSpaceFiles) (have []sandbox.OtherSpaceFiles, missing []string) {
	for _, o := range others {
		there := sandbox.OtherSpaceFiles{Space: o.Space, Name: o.Name}
		for _, p := range o.Paths {
			if _, err := fs.Stat(p); err != nil {
				missing = append(missing, o.Name+"'s folder "+p+" isn't there: this agent started without it")
				continue
			}
			there.Paths = append(there.Paths, p)
		}
		if len(there.Paths) > 0 {
			have = append(have, there)
		}
	}
	return have, missing
}

func bentoPortsOf(port int) []int {
	if port <= 0 {
		return nil
	}
	return []int{port}
}

func settingsFolder(fsys files.FS, checkout string) error {
	or, err := fsys.OpenRoot(checkout)
	if err != nil {
		return err
	}
	r, err := files.Fence(or)
	if err != nil {
		or.Close()
		return err
	}
	defer r.Close()
	return r.MkdirAll(sandbox.SettingsDir, 0o755)
}

func settingsFolderFailed(fsys files.FS, checkout, whose string, err error) error {
	if errors.Is(err, files.ErrFenced) {
		p := filepath.Join(checkout, sandbox.SettingsDir)
		where := tildeHome(fsys, p)
		st, lerr := fsys.Lstat(p)
		switch {
		case lerr == nil && st.Mode()&os.ModeSymlink != 0:
			return sentenceErr{text: where + " is a link, and a sandbox starts only where .bento is a folder: make it one, then start again.", err: err}
		case lerr == nil && !st.IsDir():
			return sentenceErr{text: where + " is a file, and a sandbox starts only where .bento is a folder: make it one, then start again.", err: err}
		}
		return sentenceErr{text: where + " changed while Bento opened it: start again.", err: err}
	}
	return fileFailed("bento couldn't make "+whose+" "+sandbox.SettingsDir+" folder", err)
}

func inCheckout(fsys files.FS, main string, paths ...string) error {
	root, err := fsys.EvalSymlinks(main)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, p := range paths {
		real, err := fsys.EvalSymlinks(p)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return err
		}
		if rel, err := filepath.Rel(root, real); err != nil || rel == ".." || strings.HasPrefix(rel, "../") || filepath.IsAbs(rel) {
			return fmt.Errorf("%s is %s", p, real)
		}
	}
	return nil
}

func heldBinds(fsys files.FS, mounts []sandbox.Mount) ([]sandbox.Mount, bindCheck, []string) {
	written := writtenBinds(fsys, mounts)
	check := bindCheck{}
	out := mounts[:0:0]
	var left []string
	for _, m := range mounts {
		if localBind(m) {
			held, link, ok := heldPath(fsys, m.Source, written)
			if !ok {
				log.Printf("sandbox: %s is left out of the start: a link inside a folder the sandbox writes leads there", m.Source)
				left = append(left, heldLeftOut(m.Source, link))
				continue
			}
			check[m.Source] = held
		}
		out = append(out, m)
	}
	return out, check, left
}

type bindCheck map[string]string

func (c bindCheck) again(fsys files.FS, mounts []sandbox.Mount) error {
	written := writtenBinds(fsys, mounts)
	for _, m := range mounts {
		was, checked := c[m.Source]
		if !localBind(m) || !checked {
			continue
		}
		if held, _, ok := heldPath(fsys, m.Source, written); !ok || held != was {
			return fmt.Errorf("%s changed while the sandbox started: a link was put on its way, which may be an agent's. Nothing was started: start again, and Bento leaves it out", m.Source)
		}
	}
	return nil
}

func (c bindCheck) forEngine(p sandbox.Plan, vm bool) sandbox.Plan {
	if vm {
		return p
	}
	mounts := slices.Clone(p.Mounts)
	for i, m := range mounts {
		if held, ok := c[m.Source]; ok && localBind(m) {
			mounts[i].Source = held
		}
	}
	p.Mounts = mounts
	p.Labels = maps.Clone(p.Labels)
	if p.Labels == nil {
		p.Labels = map[string]string{}
	}
	p.Labels[sandbox.LabelHeldBinds] = "1"
	return p
}

func localBind(m sandbox.Mount) bool {
	if m.Kind != sandbox.Bind || m.Source == "" {
		return false
	}
	_, _, remote := remEnvSplit(m.Source)
	return !remote
}

func writtenBinds(fsys files.FS, mounts []sandbox.Mount) []string {
	var written []string
	for _, m := range mounts {
		if !localBind(m) || m.ReadOnly {
			continue
		}
		src := m.Source
		if r, err := fsys.EvalSymlinks(src); err == nil {
			src = r
		}
		written = append(written, filepath.Clean(src))
	}
	return written
}
