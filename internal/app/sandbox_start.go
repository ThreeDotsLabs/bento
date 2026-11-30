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
	"github.com/ThreeDotsLabs/bento/internal/perf"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/caches"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/claudebin"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/cnf"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/detect"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/docker"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/image"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/inspect"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/tools"
	"github.com/ThreeDotsLabs/bento/internal/term"
)

type sandboxStart struct {
	kind                                 string
	ocLaunch                             agent.Launch
	ocProfile                            string
	ocEnv                                []string
	paneID                               core.ID
	gen                                  int
	sp                                   core.Space
	wt                                   core.Worktree
	sb                                   core.Sandbox
	command, commandFrom                 string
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
	pending                              pendingWorktree
	concierge                            bool
	hookURL, toolsURL, macHook, bootBase string
	settings                             core.SandboxSettings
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
	mainGit       core.MainGitAnswer
	mainGitCommon string
	trace         *perf.Tracer
	engineName    string
	det           detect.Detection
	detected      bool
	key           agent.AccountKey
	account       core.Account
	fallback      bool
	diskOK        bool
	ctx           context.Context
	steps         []core.StartStep
	began         time.Time
	say           func(string)
	vmBusy        bool
	actor         analytics.Actor
	restart       bool
}

func (s *sandboxStart) forkOf(p core.Pane) {
	if s.kind != sandbox.KindAgent || p.Fork == nil || p.Saved {
		return
	}
	s.forkFrom, s.forkDir, s.mustResume = p.Fork.Session, p.Fork.Dir, false
}

type sandboxContainer struct {
	id        string
	engine    sandbox.Engine
	worktree  string
	locked    bool
	pane      core.ID
	gitCommon string
	began     time.Time
}

func (a *App) scopeFor(sp core.Space, sb core.Sandbox) toolScope {
	rank := sandbox.Rank(sb)
	if rank == 0 {
		return toolScope{rank: rank, sandboxed: sb.On(), others: sb.Worktrees}
	}
	return toolScope{space: sp.ID, rank: rank, sandboxed: sb.On(), others: sb.Worktrees}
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
		mustResume: resume && a.State.ConversationSaved(paneID),
		settings:   a.startSettings(paneID), det: a.sbx.detection, detected: a.sbx.detected, fallback: a.sbx.fallback[paneID],
		diskOK: a.sbx.diskOK[paneID], mainGit: p.MainGit, noTrack: a.State.Settings.AskNotToTrack,
	}
	s.forkOf(p)
	s.actor, s.restart = a.startAskedBy(paneID)
	if kind == sandbox.KindAgent && sb.Contains() {
		s.otherFiles = a.otherFilesOf(sp)
	}
	if kind == sandbox.KindAgent {
		s.spaces, s.spaceAt = a.conversationSpaces(sp)
	}
	commandSandbox := s.sb
	if p.AgentPick != "" && kind == sandbox.KindAgent {
		commandSandbox.Agent = ""
	}
	s.command, s.commandFrom = core.SandboxAgentCommand(commandSandbox, cfg.Command)
	if kind == sandbox.KindAgent {
		s.effort, s.effortFrom = paneEffort(p, cfg)
		s.model = p.Model
	}
	if kind == sandbox.KindShell && !a.State.Settings.ShellIntegrationOff && a.shellInteg.Load() {
		s.integ = a.ShellIntegrationDir
	}
	if (kind == sandbox.KindAgent || kind == sandbox.KindShell) && sb.Type.Containers() {
		s.hook, s.hookOwn = true, a.ownToolsForHook()
	}
	s.provider = a.State.AgentTypeOf(cfg.Command)
	if strings.TrimSpace(commandSandbox.Agent) != "" {
		s.provider = a.State.AgentTypeOf(commandSandbox.Agent)
	}
	if s.provider == core.AgentCodex && core.AgentKindOf(s.command) != core.AgentCodex {
		s.command = "codex"
	}
	delete(a.sbx.fallback, paneID)
	delete(a.sbx.diskOK, paneID)
	a.traceStart(s)
	if kind == sandbox.KindAgent && !resume {
		a.giveBackTask(paneID, "start it again")
		s.pending, s.concierge = a.pendingWorktreeFor(sp, wt, paneID)
		s.mode = s.pending.mode
		a.holdTask(s)
	}
	if a.hooks != nil {
		host, _ := a.bentoInContainer(s.sb)
		s.bootBase = "http://" + host + ":" + strconv.Itoa(a.hooks.Port())
		tools := kind == sandbox.KindAgent && s.sb.Tools != core.ToolsOff &&
			a.State.Settings.Concierge.Agents != core.AgentsNone && a.ConciergeDir != ""
		tok := a.hooks.Issue(paneID, tools)
		s.hookURL, s.toolsURL = tok.HookURL(s.bootBase), tok.ToolsURL(s.bootBase)
		s.macHook = tok.HookURL(a.hooks.Base())
	}
	if kind == sandbox.KindAgent {
		s.mcp.in = a.mcpStartFor(paneID, sp, wt, s.agentKind(), s.startDir, true, s.sb.Home == core.HomeShared)
		s.mcp.in.managed, s.mcp.in.base = false, s.hookURL
	}
	sc := a.scopeFor(sp, s.sb)
	for _, o := range s.otherFiles {
		if sc.mounted == nil {
			sc.mounted = map[core.ID]bool{}
		}
		sc.mounted[o.Space] = true
	}
	a.setToolScope(paneID, sc)
	if kind == sandbox.KindAgent {
		s.key, s.account = a.handOverKey(paneID, s.agentKind(), sp, false, resume)
		a.setTunnelRule(paneID, tunnelRuleOf(s.sb))
	}
	s.ctx = a.startContext(paneID)
	s.steps, s.began = a.stepsFor(s), now
	if s.sb.Type == core.SandboxVM {
		s.vmBusy = a.vmRunsOthers(sp, paneID)
	}
	a.apply(now, core.SetPaneSandbox{PaneID: paneID, Sandbox: core.PaneSandbox{Type: s.sb.Type, Phase: core.PhasePreparing, Progress: "Preparing the sandbox", Steps: s.steps, Began: now}})
	a.background(func() { a.runSandboxStart(s) })
}

var errNotBuilt = errors.New("this sandbox isn't available in this version of bento")

func (a *App) runSandboxStart(s *sandboxStart) {
	ctx := stepsOf(s.ctx, s.trace)
	ps := core.PaneSandbox{Type: s.sb.Type, Phase: core.PhasePreparing, Steps: slices.Clone(s.steps), Began: s.began}
	var mu sync.Mutex
	update := func(f func(*core.PaneSandbox)) {
		mu.Lock()
		before := ps.Progress
		f(&ps)
		showProgress(&ps, before, ps.Progress)
		snap := ps
		snap.Steps = slices.Clone(ps.Steps)
		mu.Unlock()
		a.post(func() {
			if a.sbx.gen[s.paneID] == s.gen {
				a.apply(a.now(), core.SetPaneSandbox{PaneID: s.paneID, Sandbox: snap})
			}
		})
	}
	enter := func(name, detail string) {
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
	stopped := func() { stoppedFor("try again: its sandbox didn't start") }
	fail := func(err error) {
		problem := err.Error()
		update(func(p *core.PaneSandbox) {
			p.Phase, p.Problem, p.Progress = core.PhaseBlocked, problem, ""
			endStep(p, a.now(), core.StepFailed)
		})
		a.diskFailure(s, vmEng, problem, update)
		if s.sb.Type == core.SandboxVM && noSpace(problem) {
			err = analytics.WrapFailure(err, func(u *reportpb.Usage) { u.Sandboxes.StartFailed.VmDiskFull++ })
		}
		a.sandboxFailed(s, err)
		s.trace.Finish(errorString(problem))
		stopped()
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
		update(func(p *core.PaneSandbox) {
			p.Phase, p.Problem, p.Progress, p.EngineDown = core.PhaseBlocked, err.Error(), "", down.name
			endStep(p, a.now(), core.StepFailed)
		})
		a.sandboxFailed(s, err)
		if down.name != "" {
			stoppedFor("start " + down.name)
			return
		}
		stopped()
		return
	}
	s.trace.SetEngine(engineName(info))
	s.engineName = info.Name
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
	if pending := sandbox.Ungranted(s.sb, s.sp, fingerprint, s.settings); len(pending) > 0 {
		update(func(p *core.PaneSandbox) {
			p.Phase, p.Progress, p.Pending = core.PhaseNeedsGrant, "", grantItems(pending)
		})
		a.post(func() { a.giveBackTask(s.paneID, "answer whether its commands run on your Mac") })
		s.trace.Finish(errorString("waiting for a grant"))
		return
	}
	enter(stepImage, imgRef)
	done = s.step("Image")
	a.freshArgs(ctx, s, build, update)
	err = a.ensureImage(ctx, eng, imgRef, build, fingerprint, update)
	done(err)
	if err != nil {
		fail(err)
		return
	}
	if tag, layer := packagesLayer(s.sb, imgRef); layer != nil {
		update(func(p *core.PaneSandbox) {
			for i := range p.Steps {
				if p.Steps[i].Name == stepImage {
					p.Steps[i].Detail = "the packages' layer: " + strings.Join(s.sb.Packages, ", ")
				}
			}
		})
		done = s.step("Packages")
		err = a.ensureImage(ctx, eng, tag, layer, "", update)
		done(err)
		if err != nil {
			fail(fmt.Errorf("%w%s", err, a.keptImage(s.sp.ID)))
			return
		}
		imgRef = tag
	}
	s.image = imgRef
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
	if s.kind == sandbox.KindAgent && s.agentKind() == core.AgentCodex {
		update(func(p *core.PaneSandbox) { p.Progress = "Getting Codex for Linux" })
		enter(stepCodex, "")
		done = s.step(stepCodex)
		claudeDir, claudeVersion, err = a.codexForSandbox(ctx, who, update)
		done(err)
		if err != nil {
			fail(err)
			return
		}
	} else if !s.sb.Image.OwnClaude {
		update(func(p *core.PaneSandbox) { p.Progress = "Getting Claude Code for Linux" })
		enter(stepClaude, "")
		done = s.step("Claude Code for Linux")
		claudeDir, claudeVersion, err = a.claudeForSandbox(ctx, who, update)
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
	facts.ToolsVolume, facts.ToolsPaths, facts.ToolsEnv, facts.ToolsAt = toolsVolume, toolsPaths, toolsEnv, s.toolsAt
	for _, c := range facts.Conversations {
		s.shared = append(s.shared, c.Path)
	}
	removePlantedLinks(a.Files, s.shared)
	var noGPU string
	if s.sb.GPU() {
		if facts.GPU, noGPU = a.startGPU(ctx, s, eng, info, imgRef, helper.volume); noGPU != "" {
			noGPU = "GPU on, none found: " + noGPU
		}
	}
	if s.agentKind() != core.AgentCodex && s.sb.Home == core.HomeShared && a.Sandbox.SharedConfig != "" {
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
	payload, _ := json.Marshal(boot)
	var fw *sandbox.Firewall
	var created, img string
	var engMu sync.Mutex
	before := func() (err error) {
		endBoot := a.bootRequested(s.paneID)
		defer func() {
			endBoot(err)
			a.bootServed(s.paneID, err)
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
		return a.installFirewall(context.Background(), eng, id, ref, *rules, facts, watch)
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
	held, ok := heldMainGit(s, g, plan, s.mainGit == core.MainGitRefused)
	a.mainGit.set(s.paneID, held, ok)
	if facts.MainCheckoutWrites && !g.Linked && s.sb.Git == core.GitCommit && g.MainCheckoutWhyNot() == "" {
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
		fail(errors.New("No local network isn't available in this version of bento: choose Open or Host"))
		return
	}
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
	if err != nil {
		a.dropBoot(bootTok)
		fail(err)
		return
	}
	if s.sb.Docker == core.DockerSocket {
		done = s.step("Docker socket group")
		if gid, err := a.socketGID(ctx, eng, imgRef, helper.volume, s.settings.InstallID); err == nil && gid != "" {
			plan.GroupAdd = []string{gid}
		}
		done(nil)
	}
	name := fmt.Sprintf("bento-%s-%s-%d", strings.ToLower(string(s.paneID)), s.kind, a.now().UnixMilli()%100000)
	enter(stepContainer, "")
	done = s.step("Container")
	id, err := eng.Create(ctx, name, plan, sandbox.TermSize{Cols: 80, Rows: 24})
	done(err)
	if err != nil {
		a.dropBoot(bootTok)
		fail(analytics.WrapFailure(fmt.Errorf("Creating the container: %w", err), func(u *reportpb.Usage) { u.Sandboxes.StartFailed.ContainerCreateFailed++ }))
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
	a.noteGood(s.sp.ID, imgRef)
	facts2 := chipFacts(s.sb, g, plan, s.mainGit == core.MainGitAllowed)
	mu.Lock()
	steps := finishSteps(ps.Steps, a.now())
	mu.Unlock()
	a.post(func() {
		a.finishSandboxStart(s, plan, id, eng, bootTok, locked, core.PaneSandbox{
			Type: s.sb.Type, Phase: core.PhaseRunning, Facts: facts2, Amber: amber, Missing: missing,
			Image: imgRef, ClaudeVersion: claudeVersion, Started: a.now(), Key: sandbox.Key(s.sb),
			MemoryMB: int(plan.Memory >> 20), Steps: steps, Began: s.began,
		})
	})
}

func (a *App) dropBoot(tok string) {
	if a.hooks != nil && tok != "" {
		a.hooks.DropBoot(tok)
	}
}

func chipFacts(sb core.Sandbox, g sandbox.GitFacts, p sandbox.Plan, session bool) []string {
	var out []string
	mainReadOnly := slices.Contains(p.Notes, sandbox.MainCheckoutReadOnly)
	switch {
	case g.None(), sb.Git == core.GitHidden:
		out = append(out, "no git")
	case mainReadOnly:
		out = append(out, "git read-only in the main checkout")
	case sb.Git == core.GitCommit && session && !g.Linked && sb.MainCheckout != core.MainCheckoutAllowed:
		out = append(out, "git writes in the main checkout (allowed until you close this tab)")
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
	out = append(out, sandbox.NetworkName(sb.Network)+" network")
	for _, n := range p.Notes {
		if n != sandbox.MainCheckoutReadOnly {
			out = append(out, n)
		}
	}
	return out
}

func (a *App) finishSandboxStart(s *sandboxStart, plan sandbox.Plan, id string, eng sandbox.Engine, bootTok string, locked bool, ps core.PaneSandbox) {
	now := a.now()
	_, _, _, alive := a.State.Pane(s.paneID)
	if !alive || a.sbx.gen[s.paneID] != s.gen || a.agentRunner() == nil {
		a.dropBoot(bootTok)
		a.removeContainer(sandboxContainer{id: id, engine: eng, worktree: s.worktree, locked: locked, pane: s.paneID})
		s.trace.Finish(errorString("the pane closed or restarted before its sandbox was ready"))
		return
	}
	opts := a.sandboxTerminal(s, plan, id, eng)
	a.awaitBoot(s)
	t, run, err := a.startSandboxedTerminal(s, opts)
	if err != nil {
		a.abandonStart(s.paneID, err.Error())
		a.dropBoot(bootTok)
		a.removeContainer(sandboxContainer{id: id, engine: eng, worktree: s.worktree, locked: locked, pane: s.paneID})
		a.apply(now, core.SetPaneStart{PaneID: s.paneID, Error: err.Error(), At: now})
		a.sandboxFailed(s, err)
		return
	}
	sess := &session{term: t, run: run, agent: s.kind == sandbox.KindAgent, resume: s.resume, started: now, fallback: s.fallback, shared: s.shared}
	sess.pasteMac, sess.pasteInside = a.pasteTargets(s)
	a.sandboxedAgent(sess, s)
	a.sessions[s.paneID] = sess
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
	a.sbx.containers[s.paneID] = sandboxContainer{id: id, engine: eng, worktree: s.worktree, locked: locked, pane: s.paneID, gitCommon: s.mainGitCommon, began: now}
	a.noteEngine(eng, s.engineName)
	if s.kind == sandbox.KindAgent {
		a.apply(now, core.SetPaneStart{PaneID: s.paneID, Dir: s.relDir, At: now})
	}
	a.apply(now, core.SetPaneSandbox{PaneID: s.paneID, Sandbox: ps})
	a.sandboxUp(s, now)
	if s.kind == sandbox.KindAgent {
		a.startStep(now, s.paneID, core.StepContainerStarting, "")
	}
	if s.concierge {
		a.taskRan(s)
		a.handOver(now, s.paneID, s.pending)
	}
	if len(plan.Ports) > 0 {
		gen := s.gen
		a.background(func() {
			var st sandbox.ContainerState
			for try := 0; try < 20; try++ {
				time.Sleep(250 * time.Millisecond)
				if st2, err := eng.Inspect(context.Background(), id); err == nil && st2.Running {
					st = st2
					break
				}
			}
			a.post(func() {
				if a.sbx.gen[s.paneID] != gen {
					return
				}
				_, _, p, ok := a.State.Pane(s.paneID)
				if !ok {
					return
				}
				ps := p.Sandbox
				ps.Ports = nil
				for _, pm := range plan.Ports {
					mp := core.MappedPort{Port: pm.Port, Name: pm.Name}
					if host := st.Ports[pm.Port]; host > 0 {
						mp.HostURL = "http://127.0.0.1:" + strconv.Itoa(host)
					}
					ps.Ports = append(ps.Ports, mp)
				}
				a.apply(a.now(), core.SetPaneSandbox{PaneID: s.paneID, Sandbox: ps})
			})
		})
	}
}

type SandboxTerminal struct {
	Endpoint  string
	Container string
	Plan      sandbox.Plan
	HookURL   string
}

func (a *App) sandboxTerminal(s *sandboxStart, plan sandbox.Plan, id string, eng sandbox.Engine) term.Options {
	t := SandboxTerminal{Endpoint: eng.Endpoint(), Container: id, Plan: plan, HookURL: s.macHook}
	if a.Sandbox.Terminal != nil {
		return a.Sandbox.Terminal(t)
	}
	return term.Options{
		Command: a.SelfBinary,
		Args:    []string{"sandbox-attach", "--endpoint", t.Endpoint, "--container", id},
		Dir:     a.Files.TempDir(),
		Env:     []string{"BENTO_PANE_ID=" + string(s.paneID)},
	}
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

type engineDown struct{ name, problem string }

func (e engineDown) Error() string { return e.problem }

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
	det := s.det
	if !s.detected {
		det = a.sandboxDetect()(ctx)
	}
	e, ok := det.Engine(s.settings.Engine)
	if !ok {
		if down, isDown := det.Down(); isDown {
			return nil, detect.Engine{}, analytics.WrapFailure(engineDown{name: down.Name, problem: det.Problem()}, engineProblem(det))
		}
		return nil, detect.Engine{}, analytics.NewFailure(det.Problem(), engineProblem(det))
	}
	a.sbx.mu.Lock()
	defer a.sbx.mu.Unlock()
	if a.sbx.clients == nil {
		a.sbx.clients = map[string]sandbox.Engine{}
	}
	if c, ok := a.sbx.clients[e.Endpoint]; ok {
		return c, e, nil
	}
	c, err := docker.Dial(e.Endpoint)
	if err != nil {
		return nil, e, err
	}
	a.sbx.clients[e.Endpoint] = c
	return c, e, nil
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
		return "", nil, "", fmt.Errorf("the Dockerfile %s isn't inside its build folder", s.sb.Image.Dockerfile)
	}
	tarball, fp, err := contextTar(a.Files, ctxDir)
	if err != nil {
		return "", nil, "", err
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
	exists, err := eng.ImageExists(ctx, ref)
	if err != nil {
		return err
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
	if exists {
		return nil
	}
	if build == nil {
		update(func(p *core.PaneSandbox) { p.Phase, p.Progress = core.PhaseBuilding, "Pulling "+ref })
		_, err := once(&a.sbx.flight, "pull:"+ref, func() (struct{}, error) {
			return struct{}{}, eng.Pull(ctx, ref, "", nil)
		})
		return err
	}
	_, err = once(&a.sbx.flight, "build:"+ref+":"+fp, func() (struct{}, error) {
		return struct{}{}, a.buildImage(ctx, eng, ref, *build, update)
	})
	return err
}

func (a *App) buildImage(ctx context.Context, eng sandbox.Engine, ref string, build sandbox.BuildRequest, update func(func(*core.PaneSandbox))) (err error) {
	var logMu sync.Mutex
	var log []string
	began := a.now()
	defer func() {
		logMu.Lock()
		text := strings.Join(log, "\n")
		logMu.Unlock()
		a.noteBuild(ref, began, text, err)
	}()
	step := ""
	update(func(p *core.PaneSandbox) { p.Phase, p.Progress = core.PhaseBuilding, "Building this space's image" })
	err = eng.Build(ctx, build, func(line string) {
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
		return fmt.Errorf("building the image %s: %w", ref, err)
	}
	return nil
}

func (a *App) imageUser(ctx context.Context, eng sandbox.Engine, ref, override string, helper helperPlace, owner string) (sandbox.Whoami, error) {
	cfg, err := eng.ImageConfig(ctx, ref)
	if err != nil {
		return sandbox.Whoami{}, imageUserFailed(err)
	}
	user := override
	if user == "" {
		user = cfg.User
	}
	if user == "" || user == "root" || user == "0" || strings.HasPrefix(user, "0:") {
		return sandbox.Whoami{}, imageUserFailed(sandbox.ErrRootImage)
	}
	key := ref + "\x00" + user
	a.sbx.mu.Lock()
	w, ok := a.sbx.who[key]
	a.sbx.mu.Unlock()
	if ok {
		return w, nil
	}
	ask := func() (int, string, error) {
		return eng.RunOnce(ctx, sandbox.OneShot{
			Image: ref, User: user, Entrypoint: []string{sandbox.Helper}, Cmd: []string{"whoami"},
			Mounts: []sandbox.Mount{sandbox.HelperMount(helper.volume)},
			Labels: map[string]string{sandbox.LabelManaged: "true", sandbox.LabelOwner: owner}, Network: "none",
		})
	}
	code, out, err := ask()
	if err == nil && helperDied(code, out) {
		if err := a.refillHelper(ctx, eng, helper, ref, owner); err != nil {
			log.Printf("sandbox: %v", err)
		}
		code, out, err = ask()
	}
	if err != nil {
		return sandbox.Whoami{}, imageUserFailed(fmt.Errorf("asking the image %s who runs in it: %w", ref, err))
	}
	if code != 0 {
		err := fmt.Errorf("asking the image %s who runs in it: %s", ref, helperExit(code, out))
		if helperDied(code, out) {
			return sandbox.Whoami{}, analytics.WrapFailure(err, func(u *reportpb.Usage) { u.Sandboxes.StartFailed.BentoHelperDied++ })
		}
		return sandbox.Whoami{}, imageUserFailed(err)
	}
	if err := json.Unmarshal([]byte(lastLine(out)), &w); err != nil {
		return sandbox.Whoami{}, imageUserFailed(fmt.Errorf("asking the image %s who runs in it: %w", ref, err))
	}
	if w.UID == 0 {
		return sandbox.Whoami{}, imageUserFailed(sandbox.ErrRootImage)
	}
	w.User = user
	a.sbx.mu.Lock()
	if a.sbx.who == nil {
		a.sbx.who = map[string]sandbox.Whoami{}
	}
	a.sbx.who[key] = w
	a.sbx.mu.Unlock()
	return w, nil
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

func helperExit(code int, out string) string {
	if strings.TrimSpace(out) != "" {
		return fmt.Sprintf("exit %d: %s", code, lastLine(out))
	}
	if helperDied(code, out) {
		return fmt.Sprintf("bento's helper crashed (exit %d) before it printed anything", code)
	}
	return fmt.Sprintf("bento's helper ended with exit %d and printed nothing", code)
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return lines[len(lines)-1]
}

func (a *App) claudeForSandbox(ctx context.Context, who sandbox.Whoami, update func(func(*core.PaneSandbox))) (dir, version string, err error) {
	version = a.Sandbox.ClaudeVersion
	if version == "" {
		update(func(p *core.PaneSandbox) { p.Progress = "Asking your Mac's claude which version it is" })
		res := agent.CheckClaude(a.Files, "claude")
		version = claudebin.ParseVersion(res.Version)
	}
	if version == "" {
		return "", "", analytics.NewFailure("Claude Code isn't installed on this Mac, so bento doesn't know which version to run: install it, or use the image's own claude (Space Settings › Sandbox › Image)", func(u *reportpb.Usage) { u.Sandboxes.StartFailed.ClaudeCodeVersionUnknown++ })
	}
	store := a.Sandbox.Claude
	store.Files = a.Files
	if store.Dir == "" {
		store.Dir = filepath.Join(a.sandboxCache(), "claude")
	}
	platform := claudebin.Platform(who.Arch, who.Musl)
	dir, err = once(&a.sbx.flight, "claude:"+version+":"+platform, func() (string, error) {
		return store.Ensure(ctx, version, platform, func(done, total int64) {
			if total > 0 {
				update(func(p *core.PaneSandbox) {
					p.Progress = fmt.Sprintf("Downloading Claude Code %s for Linux · %d%% of %s", version, done*100/total, megabytesText(total))
				})
			}
		})
	})
	return dir, version, err
}

func (a *App) sandboxFacts(s *sandboxStart, g sandbox.GitFacts, main string, who sandbox.Whoami, helper helperPlace, claudeDir string, info detect.Engine) (sandbox.Facts, error) {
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
	f := sandbox.Facts{
		Agent: s.agentKind(),
		Kind:  s.kind, SpaceID: s.sp.ID, SpaceName: s.sp.Name, PaneID: s.paneID, InstallID: s.settings.InstallID,
		Main: main, Worktree: s.worktree, StartDir: s.startDir, Git: g,
		MacHome: macHome, ClaudeHome: claudeHome,
		DefaultImage: firstNonEmpty(s.image, image.Tag()), ImageUser: who.User, ImageHome: who.Home,
		HelperVolume: helper.volume, CnfDir: cnfDir(s, helper), ClaudeBinDir: claudeDir,
		EngineMemory: info.Memory, EngineCPUs: info.CPUs, MacEnv: macEnv,
		ShellIntegration:   s.integ,
		MainCheckoutWrites: s.sb.MainCheckout == core.MainCheckoutAllowed || s.mainGit == core.MainGitAllowed,
	}
	if s.kind != sandbox.KindAgent {
		f.Agent = core.AgentClaude
	}
	if f.Agent == core.AgentCodex {
		f.CodexBinDir, f.ClaudeBinDir = claudeDir, ""
		f.CodexState = a.codexState(s)
	}
	if a.hooks != nil {
		f.ReceiverPort = a.hooks.Port()
		_, f.ReceiverSocket = a.bentoInContainer(s.sb)
	}
	if hp := g.HooksPath; hp != "" && strings.HasPrefix(hp, s.worktree+"/") {
		if err := a.Files.MkdirAll(hp, 0o755); err != nil {
			return f, fmt.Errorf("making the hooks folder %s: %w", hp, err)
		}
	}
	if !g.Linked {
		tbd := filepath.Join(s.worktree, sandbox.SettingsDir)
		if err := a.Files.MkdirAll(tbd, 0o755); err != nil {
			return f, fmt.Errorf("making %s: %w", tbd, err)
		}
	}
	if s.sb.Worktrees == core.WorktreesWrite {
		for _, o := range g.Others {
			if !o.Main {
				continue
			}
			tbd := filepath.Join(o.Path, sandbox.SettingsDir)
			if err := a.Files.MkdirAll(tbd, 0o755); err != nil {
				return f, fmt.Errorf("making %s: %w", tbd, err)
			}
		}
	}
	f.OtherSpaces, f.OtherSpacesMissing = presentOtherFiles(a.Files, s.otherFiles)
	if a.Sandbox.Identity != nil {
		f.UserName, f.UserEmail = a.Sandbox.Identity()
	} else {
		f.UserName, f.UserEmail = inspect.Identity(a.Files)
	}
	if s.mcp.in.pane != "" {
		s.mcp.out = a.planMCP(s.mcp.in)
	}
	if f.Agent == core.AgentCodex {
		var err error
		f.Home, err = codexConfig(a.Files, a.terminalCodexHome(), f.CodexState, s.sb.Home, s.mcp.out.swapped)
		if err != nil {
			return f, err
		}
	} else {
		if s.kind == sandbox.KindAgent && s.sb.Home != core.HomeNone {
			var err error
			if f.Conversations, err = a.conversationsOf(s, claudeHome); err != nil {
				return f, err
			}
		}
		switch s.sb.Home {
		case core.HomeLive:
			f.Home = inspect.Home(a.Files, claudeHome)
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
	if s.sb.Skills != core.SkillsOff {
		f.Skills = skillsFolders(a.Files, f.Agent, claudeHome, a.terminalCodexHome(), macHome)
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
	for i, c := range f.Caches {
		if c.MacRead == "" {
			continue
		}
		if st, err := a.Files.Stat(c.MacRead); err != nil || !st.IsDir() {
			f.Caches[i].MacRead, f.Caches[i].MacReadEnv = "", nil
		}
	}
	return f, nil
}

func (a *App) bentoEnv(s *sandboxStart, bootTok string) []string {
	env := []string{
		"BENTO_PANE_ID=" + string(s.paneID),
		"BENTO_SESSION_ID=" + s.sessionID,
		"BENTO_HOOK_URL=" + s.hookURL,
		"BENTO_AGENT=" + s.agentKind().Name(),
		"BENTO_HOOKS=http",
	}
	if bootTok != "" {
		env = append(env, "BENTO_BOOT_URL="+s.bootBase+"/boot/"+bootTok)
	}
	return env
}

func (a *App) sandboxBoot(ctx context.Context, s *sandboxStart, main string, f sandbox.Facts) (sandbox.Boot, []string, error) {
	b := sandbox.Boot{Kind: s.kind, Env: map[string]string{}, OwnClaude: s.sb.Image.OwnClaude, Root: sandbox.RootAllowed(s.sb), ShellIntegration: s.integ != ""}
	approved := func(cmd string) bool { return s.settings.Granted(core.GrantCommand, s.sp.ID, s.sp.Repo(), cmd) }
	var missing []string
	for _, sec := range s.sb.Secrets {
		if !sec.InSandbox() {
			continue
		}
		if sec.Group == core.SecretSignIn || sec.Name == "CLAUDE_CODE_OAUTH_TOKEN" {
			continue
		}
		if s.kind != sandbox.KindAgent && sec.Delivery != core.DeliverAll && sec.Delivery != core.DeliverFile {
			continue
		}
		v, st := a.resolver().Resolve(ctx, s.sp.ID, main, sec, approved, false)
		if v.Empty() {
			if sec.Required {
				return b, nil, fmt.Errorf("the secret %s couldn't be resolved: %s", sec.Name, st.Err)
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
	if s.hookReady {
		for k, v := range cnf.Env(sandbox.HelperDir, s.kind == sandbox.KindShell, func(k string) string { return sandboxEnv(s.sb, k) }) {
			b.Env[k] = v
		}
	}
	for _, kv := range core.NoTrackEnv(s.noTrack) {
		name, value, _ := strings.Cut(kv, "=")
		b.Env[name] = value
	}
	b.Setup = append(b.Setup, s.sb.Setup...)
	if s.agentKind() == core.AgentCodex && s.kind == sandbox.KindAgent {
		b.Env["CODEX_HOME"] = filepath.Join(f.ImageHome, ".codex")
		if s.sb.Home == core.HomeLive {
			b.Env["CODEX_HOME"] = filepath.Join(f.MacHome, ".codex")
		}
	} else {
		switch s.sb.Home {
		case core.HomeLive:
			b.Home.Mode = "live"
			if settings, err := a.Files.ReadFile(filepath.Join(f.ClaudeHome, "settings.json")); err == nil {
				b.Home.Settings = safeSettings(settings)
			}
			cj, _ := a.Files.ReadFile(filepath.Join(f.MacHome, ".claude.json"))
			b.Home.ClaudeJSON = swappedKeys(claudeJSONKeys(cj, s.startDir), s.startDir, s.mcp.out.swapped)
		case core.HomeShared:
			b.Home.Mode, b.Home.StripHooks = "shared", "bento hook"
			cj, _ := a.Files.ReadFile(filepath.Join(f.MacHome, ".claude.json"))
			b.Home.ClaudeJSON = swappedKeys(claudeJSONKeys(cj, s.startDir), s.startDir, s.mcp.out.swapped)
		default:
			b.Home.Mode = "none"
		}
	}
	if s.kind == sandbox.KindShell {
		b.Files = append(b.Files, pluginBootFiles()...)
	}
	if s.kind == sandbox.KindAgent {
		argv, err := sandboxArgv(s.command)
		if err != nil {
			return b, nil, err
		}
		if s.model != "" {
			argv = append(argv[:1:1], agent.WithoutOwnModel(s.agentKind(), argv[1:])...)
		}
		flags := sandboxAgentFlags(s.key.Ask, s.mcp.out.ask, s.mcp.out.deny, s.mode, s.resume, s.toolsURL, s.mcp.out.servers, s.effort, s.model)
		if s.agentKind() == core.AgentCodex {
			flags = agent.SandboxCodexFlags(s.key, s.hookURL, s.toolsURL, s.mcp.out.servers, s.effort, s.model, s.noTrack)
		} else {
			b.Files = append(b.Files, pluginBootFiles()...)
			flags = append(flags, agent.PluginArgs(agent.SandboxPluginDir)...)
		}
		b.Agent = sandbox.BootAgent{Kind: s.agentKind().Name(), Argv: argv, Flags: flags, SessionID: s.sessionID, Resume: s.resume, MustResume: s.mustResume, ForkFrom: s.forkFrom}
		if s.agentKind() == core.AgentCodex {
			b.Agent.Controlled, b.Agent.Mode = true, s.mode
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
		secrets := agentSecrets(s.sp.Sandbox)
		var transport []string
		for _, name := range slices.Sorted(maps.Keys(b.Env)) {
			if !slices.Contains(secrets, name) && !core.IsNoTrack(name) {
				transport = append(transport, name)
			}
		}
		secrets = slices.DeleteFunc(secrets, func(n string) bool { _, ok := b.Env[n]; return !ok })
		inv := sandboxInvocation(argv, flags, s.sessionID, s.resume, s.command, s.commandFrom, s.mcp.out.asked, secrets, transport)
		inv.From.Effort, inv.From.Model = s.effortFrom, s.model
		inv.Env = core.NoTrackEnv(s.noTrack)
		lines := agent.Explain(inv)
		a.post(func() { a.setPaneCommand(s.paneID, lines) })
	}
	return b, missing, nil
}

func sandboxArgv(command string) ([]string, error) {
	if strings.TrimSpace(command) == "" {
		return []string{"claude"}, nil
	}
	return splitArgs(command)
}

func sandboxAgentFlags(askKey bool, ask, deny []string, mode string, resume bool, toolsURL string, servers map[string]any, effort, model string) []string {
	flags := []string{"--settings", agent.SandboxSettings(sandbox.Helper, askKey, ask, deny)}
	if mode != "" && !resume {
		flags = append(flags, "--permission-mode", mode)
	}
	flags = append(flags, agent.ClaudeEffortArgs(effort)...)
	flags = append(flags, agent.ClaudeModelArgs(model)...)
	cfg := ""
	if toolsURL != "" {
		cfg = concierge.Config(toolsURL)
	}
	if cfg = withServers(cfg, servers); cfg != "" {
		flags = append(flags, "--mcp-config", cfg)
	}
	if toolsURL != "" {
		flags = append(flags, "--allowedTools", "mcp__bento__*")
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
	need := false
	for _, v := range p.Volumes {
		var labels map[string]string
		if v.Owned {
			labels = map[string]string{sandbox.LabelManaged: "true", sandbox.LabelOwner: s.settings.InstallID}
			if !v.Shared {
				labels[sandbox.LabelSpace] = string(s.sp.ID)
			}
		}
		created, err := eng.EnsureVolume(ctx, v.Name, labels)
		if err != nil {
			return err
		}
		var target string
		for _, m := range p.Mounts {
			if m.Kind == sandbox.Volume && m.Source == v.Name {
				target = m.Target
			}
		}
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
	update(func(ps *core.PaneSandbox) { ps.Progress = "Preparing this space's volumes" })
	mounts = append(mounts, sandbox.HelperMount(helperVolume))
	run := func() (any, error) {
		if a.volumesPrepared(key) && !need {
			return nil, nil
		}
		code, out, err := eng.RunOnce(ctx, sandbox.OneShot{
			Image: p.Image, User: "0:0", Entrypoint: []string{sandbox.Helper}, Cmd: args, Mounts: mounts,
			Labels: map[string]string{sandbox.LabelManaged: "true", sandbox.LabelOwner: s.settings.InstallID}, Network: "none",
		})
		if err != nil {
			return nil, fmt.Errorf("preparing the volumes: %w", err)
		}
		if code != 0 {
			return nil, fmt.Errorf("preparing the volumes: %s", helperExit(code, out))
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
		_, err := a.sbx.flight.do("prepare\x00"+key, run)
		if err != nil && errors.Is(err, context.Canceled) && ctx.Err() == nil {
			continue
		}
		return err
	}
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
	if err != nil || code != 0 {
		return "", fmt.Errorf("reading the socket's group: %v", err)
	}
	return strings.TrimSpace(lastLine(out)), nil
}

func (a *App) closeSandboxed(paneID core.ID) (removed func()) {
	if c, ok := a.sbx.containers[paneID]; ok {
		delete(a.sbx.containers, paneID)
		return a.removeContainer(c)
	}
	return func() {}
}

func (a *App) removeContainer(c sandboxContainer) (removed func()) {
	a.mainGit.set(c.pane, mainGitHold{}, false)
	stillLocked := false
	for _, o := range a.sbx.containers {
		if o.worktree == c.worktree && o.locked {
			stillLocked = true
		}
	}
	stops := a.stopsOf(c.worktree)
	stops.Add(1)
	return a.backgroundDone(func() {
		defer stops.Done()
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_ = c.engine.Stop(ctx, c.id, 2*time.Second)
		_ = c.engine.Remove(ctx, c.id)
		removeSidecars(ctx, c)
		if c.gitCommon != "" {
			a.clearGitLock(c)
		}
		if c.locked && !stillLocked {
			a.unlockWorktree(c.worktree)
		}
	})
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

func (a *App) stopAllSandboxes() {
	var wg sync.WaitGroup
	for id, c := range a.sbx.containers {
		delete(a.sbx.containers, id)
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
	anySandbox := false
	for _, sp := range a.State.Spaces {
		if sp.Sandbox.On() {
			anySandbox = true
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
	s := &sandboxStart{settings: a.State.Sandboxing}
	swept := make(chan struct{})
	a.sbx.swept = swept
	a.background(func() {
		defer close(swept)
		for _, main := range mains {
			a.unlockLeftovers(main)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		eng, _, err := a.engineNow(ctx, s)
		if err != nil {
			return
		}
		list, err := eng.List(ctx, map[string]string{sandbox.LabelOwner: owner})
		if err != nil {
			return
		}
		for _, c := range list {
			_ = eng.Remove(ctx, c.ID)
		}
	})
}

func (a *App) firewallReady() bool { return a.Sandbox.NoFirewall == false && firewallBuilt }

func (a *App) lockWorktree(main, dir string) bool {
	return a.gitAt(main).Lock(context.Background(), dir, lockReason) == nil
}

func (a *App) unlockWorktree(dir string) {
	_ = a.gitAt(dir).Unlock(context.Background(), dir)
}

func (a *App) unlockLeftovers(main string) {
	list, err := a.gitAt(main).List(context.Background())
	if err != nil {
		return
	}
	for _, w := range list {
		if w.Locked == lockReason && w.Path != "" {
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
