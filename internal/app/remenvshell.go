package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/claudebin"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/image"
	"github.com/ThreeDotsLabs/bento/internal/semver"
	"github.com/ThreeDotsLabs/bento/internal/term"
)

func (a *App) startRemEnvContainerShell(paneID core.ID, h core.RemEnv, wt core.Worktree, p core.Pane, remote, dir string) *term.Session {
	had := p.RemEnvTerm
	spec := remenv.AgentSpec{WorktreeDir: remote, Image: image.Tag(), Docker: h.Docker, ImageUser: remEnvAgentImageUser, Volume: wt.AgentFolder(), Shell: true}
	if spec.Docker == "" {
		spec.Docker = remenv.AnswerAccount
	}
	if dir != remote {
		spec.Args = []string{"--cwd", dir}
	}
	spec.StartID = newStartID()
	if repo, _, err := remEnvWorktreeDirs(h, macDirOf(a.State, wt.ID), wt.Branch); err == nil {
		spec.RepoDir = repo
	}
	macDir := expandHome(a.Files, macDirOf(a.State, wt.ID))
	envIn := agentStartEnvIn{kind: sandbox.KindShell, agent: core.AgentClaude, pane: paneID, session: p.SessionID, noTrack: a.State.Settings.AskNotToTrack}
	var pkgs []string
	var toolSpace *core.Space
	noAccount := ""
	toolSettings := a.startSettings(paneID)
	receiver := a.hooks
	var tokens agent.Tokens
	if receiver != nil {
		tokens = receiver.Issue(paneID, false)
	}
	typed := &remEnvTypedShell{a: a, h: h}
	tools, toolsPort, typedOld := false, remEnvToolsPort(), a.remEnvTypedOld(h)
	if sp, _, ok := a.worktreeOf(wt.ID); ok {
		toolSpace = &sp
		envIn.sb = sp.Sandbox
		spec.Git, spec.NoNetwork, spec.MemoryMB, spec.CPUs = remEnvSandbox(sp.Sandbox, h, spec.Docker)
		spec.Network = remEnvNetRule(sp.Sandbox)
		spec.Account, noAccount = a.remEnvShellAccount(paneID, h)
		if spec.Account != nil {
			acc, _, _ := a.State.AccountFor(paneID, core.AgentClaude)
			typed.account = acc.ID
			if r, read := a.State.SignInAt(acc.ID, core.SignInOnRemEnv(h.ID)); read && spec.Account.Kind == remenv.KeySignIn {
				spec.OAuthAccount = oauthAccountOf(r)
			}
		}
		pkgs = remEnvPackages(sp.Sandbox.Packages)
		tools = h.Tools && a.remEnvToolsOn(sp)
	} else {
		spec.Git = remenv.GitReadOnly
	}
	others := a.remEnvShellOthersOf(paneID, h, toolSpace, wt, remote)
	takeTyped := func(id string, caps []string) {
		if receiver == nil || !remEnvServesTyped(caps) {
			return
		}
		typed.term = id
		if slices.Contains(caps, remenvapi.AgentsTypedOthers) {
			typed.others = true
		}
		a.post(func() { a.keepRemEnvTypedShell(paneID, typed) })
		a.attachRemEnvHooks(h, paneID, id, receiver, tokens)
		if remEnvServesTools(caps) {
			a.attachRemEnvShellTools(h, paneID, id)
		}
	}
	if len(pkgs) > 0 {
		spec.Image = image.PackagesTag(image.Tag(), pkgs)
	}
	syncOf := claudeSyncFor(envIn.sb)
	if toolSpace != nil {
		syncOf.hold = a.skillHoldFor(*toolSpace, envIn.sb, toolSettings)
	}
	store, claudeRel := a.claudeStore(), a.claudeRelease()
	link, fsys := a.RemEnvs.Link, a.Files
	var run *remEnvRun
	begin := func() {
		now := a.now()
		run = a.newRemEnvRun(paneID, h, spaceNameOf(toolSpace), wt.Branch, sandbox.KindShell, false)
		steps := a.remEnvPlan(paneID, core.AgentClaude, toolSpace, sandbox.KindShell, false)
		a.apply(now, core.SetPaneSandbox{PaneID: paneID, Sandbox: core.PaneSandbox{Type: core.SandboxDocker, Phase: core.PhasePreparing, Steps: steps, Began: now}})
	}
	if had == "" {
		begin()
	} else {
		a.remEnvAttachAgain(a.now(), paneID, p, had)
	}
	var under semver.Version
	create := func(ctx context.Context, raw remenv.API, tty io.Writer, cols, rows int) (_ string, err error) {
		if had != "" {
			if runs, err := a.keptRuns(ctx, raw, h, paneID, had, cols, rows); err != nil {
				return "", err
			} else if runs {
				if cfg, err := raw.AgentConfig(ctx, spec.Volume); err == nil {
					a.post(func() { a.keepRemEnvShellPaste(paneID, h, cfg) })
				}
				if hello, err := raw.Hello(ctx); err == nil {
					takeTyped(had, hello.Capabilities)
				}
				return had, nil
			}
			held := false
			if err := a.onLoop(ctx, func() {
				if held = a.remEnvShellHeld(paneID, wt); !held {
					begin()
				}
			}); err != nil {
				return "", err
			}
			if held {
				return "", remEnvHeld{}
			}
		}
		var screen io.Writer = sandboxLog{a: a, pane: paneID}
		fresh, release, err := a.remEnvServerFirst(ctx, h, raw, a.startSays(paneID, run))
		if err != nil {
			return "", err
		}
		defer release()
		raw = fresh
		if hello, err := raw.Hello(ctx); err == nil {
			if !slices.Contains(hello.Capabilities, remenvapi.AgentsShell) {
				return "", &remenv.Failed{Sentence: fmt.Sprintf("A shell in this sandbox needs bento's server %d on %s.", core.RemEnvShellSince, h.Name)}
			}
			under = hello.VersionOf()
		}
		if err := remEnvNetHeldNow(ctx, raw, spec.Network, h); err != nil {
			return "", err
		}
		api := run.api(raw)
		run.enter(stepGit, wt.Branch)
		cfg, err := api.AgentConfig(ctx, spec.Volume)
		if err != nil {
			return "", err
		}
		a.post(func() { a.keepRemEnvShellPaste(paneID, h, cfg) })
		if err := a.readySandbox(ctx, api, moveCopy{pane: paneID, remEnv: h, docker: spec.Docker, pkgs: pkgs, log: screen, step: stepImage, run: run}); err != nil {
			return "", err
		}
		start := spec
		if toolSpace != nil {
			if len(toolSpace.Sandbox.Toolchains) > 0 {
				run.enter(stepTools, "")
			}
			if start.ToolsLock, start.Tools, err = a.remEnvSpaceTools(ctx, api, h, *toolSpace, toolSettings, spec.Image, spec.Docker, screen, false); err != nil {
				return "", err
			}
		}
		version, err := a.agentVersion(ctx, claudeRel)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(screen, "Readying Claude Code %s for %s…\r\n", version, h.Name)
		run.enter(stepClaude, version)
		dl := run.download("Claude Code", version)
		bin, err := store.Ensure(ctx, version, claudebin.Platform(h.Facts.Arch, false), dl.count)
		dl.close()
		if err != nil {
			return "", err
		}
		program := filepath.Join(bin, "claude")
		sum, err := a.fileSHA256(program)
		if err != nil {
			return "", err
		}
		start.ClaudeVersion, start.ClaudeSHA256 = version, sum
		start.Cols, start.Rows = cols, rows
		start.ClaudeJSON = macClaudeJSON(fsys, macDir, remote)
		there, hasErr := api.HasClaude(ctx, version, start.ClaudeSHA256)
		if hasErr == nil && !there {
			if _, err := a.sendRemEnvClaude(ctx, run, link, h, version, program, start.ClaudeSHA256, screen); err != nil {
				return "", err
			}
		}
		claudeThere := hasErr == nil
		copying := run.line("copy ~/.claude", "ssh", "This Mac is copying ~/.claude to "+h.Name+" over ssh")
		skipped, err := a.syncRemEnvConfig(ctx, rawAPI(api), cfg, h.Name, syncOf, func(done, total int) {
			copying.count(int64(done), int64(total), core.WaitFiles)
		})
		copying.close()
		if err != nil {
			return "", remEnvStepFailed("Your Claude settings weren't put on "+h.Name, err)
		}
		if line := claudeLeftOut(skipped, h.Name); line != "" {
			fmt.Fprintf(screen, "%s\r\n", line)
		}
		run.enter(stepVolumes, "")
		var caps []string
		if hello, err := api.Hello(ctx); err == nil {
			caps = hello.Capabilities
			if slices.Contains(caps, remenvapi.AgentsEnv) {
				start.Env = remEnvStartEnv(a.remEnvEnvFacts(envIn, start))
			}
			start.Setup = remEnvStartSetup(caps, envIn.sb)
		}
		switch {
		case receiver != nil && remEnvServesTyped(caps):
			withTools := tools && remEnvServesTools(caps)
			start.SettingsJSON, start.MCPConfigJSON = remEnvTypedFiles(withTools, toolsPort, a.remEnvStatusLine(toolSpace, h.Name))
			if withTools {
				start.ToolsPort, typed.toolsPort = toolsPort, toolsPort
			}
			if slices.Contains(caps, remenvapi.AgentsTypedOthers) {
				if err := a.addShellOthers(ctx, api, run, h, others, &start, typed, withTools, toolsPort, screen); err != nil {
					return "", err
				}
			}
		case typedOld != "":
			fmt.Fprintf(tty, "%s\r\n", typedOld)
		}
		if noAccount != "" {
			fmt.Fprintf(tty, "A claude typed here can't reach its account yet: %s\r\n", noAccount)
		}
		run.enter(stepContainer, "")
		if err := a.onLoop(ctx, func() { a.recordStart(paneID, sandbox.RemEnvPlace(envIn.sb), false) }); err != nil {
			return "", err
		}
		started := run.call("start", "starting the container")
		id, err := api.StartAgent(ctx, start)
		started(err)
		if errors.Is(err, remenv.ErrNoClaude) && !claudeThere {
			if _, err := a.sendRemEnvClaude(ctx, run, link, h, version, program, start.ClaudeSHA256, screen); err != nil {
				return "", err
			}
			id, err = api.StartAgent(ctx, start)
		}
		if errors.Is(err, remenv.ErrNoClaude) && start.CodexVersion != "" {
			if err := a.sendShellCodex(ctx, run, h, start, typed.codexDir, screen); err != nil {
				return "", err
			}
			id, err = api.StartAgent(ctx, start)
		}
		if err == nil {
			takeTyped(id, caps)
		}
		return id, err
	}
	create = a.acrossDrops(paneID, h, nil, create)
	tried := create
	create = func(ctx context.Context, api remenv.API, screen io.Writer, cols, rows int) (string, error) {
		id, err := tried(ctx, api, screen, cols, rows)
		if run != nil {
			a.remEnvShellStarted(paneID, run, under, err)
		}
		return id, err
	}
	create = a.remEnvCancellable(paneID, create)
	once := create
	create = func(ctx context.Context, api remenv.API, screen io.Writer, cols, rows int) (string, error) {
		id, err := once(ctx, api, screen, cols, rows)
		if err != nil {
			a.remEnvShellStoppedWait(tabClosing(ctx), paneID)
			return "", stoppedOnStep{err}
		}
		return id, nil
	}
	unreached := func(gone <-chan struct{}, err error) {
		attached := ""
		if run == nil {
			attached = "its shell"
			a.post(func() {
				now := a.now()
				a.apply(now, core.SetPaneSandbox{PaneID: paneID, Sandbox: core.PaneSandbox{Type: core.SandboxDocker, Phase: core.PhasePreparing, Began: now}})
			})
		}
		a.remEnvShellStarted(paneID, run, semver.Version{}, remEnvUnreachedFailed(h.Name, attached, err))
		a.remEnvShellStoppedWait(gone, paneID)
	}
	return a.serverTerminalStopping(paneID, h, a.paneGrid(paneID, had != ""), create, a.keepRemEnvPaneTerm(paneID, h), a.remEnvPaneLink(paneID), nil, nil, &remEnvStops{unreached: unreached})
}

func (a *App) remEnvShellStoppedWait(gone <-chan struct{}, paneID core.ID) {
	a.stopSaid(gone, func() {
		st := a.remEnvsState()
		if st.shellStopped == nil {
			st.shellStopped = map[core.ID]bool{}
		}
		st.shellStopped[paneID] = true
		a.closeSession(paneID)
	})
}

func (a *App) remEnvShellAccount(paneID core.ID, h core.RemEnv) (*remenv.AgentAccount, string) {
	acct, why := a.remEnvAgentAccount(paneID, h, core.AgentClaude)
	if why == "" {
		return acct, ""
	}
	acc, _, _ := a.State.AccountFor(paneID, core.AgentClaude)
	if acc.SignsInItself() {
		return nil, why
	}
	return remEnvAgentAccountOf(acc), why
}

func (a *App) remEnvShellStarted(paneID core.ID, run *remEnvRun, under semver.Version, err error) {
	if err == nil {
		run.started()
		a.noteStartedUnder(paneID, under)
	} else {
		run.failed(err)
	}
	a.post(func() {
		_, _, p, ok := a.State.Pane(paneID)
		if !ok || p.Sandbox.Phase != core.PhasePreparing {
			return
		}
		now := a.now()
		ps := p.Sandbox
		ps.Steps = slices.Clone(ps.Steps)
		if err == nil {
			endStep(&ps, now, core.StepDone)
			ps.Phase, ps.Progress = core.PhaseRunning, ""
		} else {
			problem := err.Error()
			if errors.Is(err, errStartCancelled) {
				problem = core.StartCancelledWords
			}
			var unreached serverUnreached
			if errors.As(err, &unreached) {
				ps.Unattached = unreached.attach
				ps.Steps = slices.Insert(ps.Steps, 0, core.StartStep{Name: core.StepServer, State: core.StepNow, Began: now})
				for i := 1; i < len(ps.Steps); i++ {
					if ps.Steps[i].State == core.StepNow {
						ps.Steps[i].State = core.StepTodo
					}
				}
			}
			if !errors.Is(err, errStartCancelled) {
				out := remenv.Line(err.Error(), remenv.MaxDetail)
				var failed *remenv.Failed
				if errors.As(err, &failed) && failed.Said() != "" {
					out = failed.Said()
				}
				for i := range ps.Steps {
					if ps.Steps[i].State == core.StepNow {
						ps.Steps[i].Output = out
					}
				}
			}
			endStep(&ps, now, core.StepFailed)
			ps.Phase, ps.Problem, ps.Progress = core.PhaseBlocked, problem, ""
			if _, wt, _, ok := a.State.Pane(paneID); ok && !errors.Is(err, errStartCancelled) {
				ps.ServerOlder = a.serverOlder(wt.RemEnv)
				ps.DiskFull = a.State.WorktreePlace(wt).ReachedThroughItsServer() && noSpace(problem+"\n"+ps.Log)
			}
		}
		a.apply(now, core.SetPaneSandbox{PaneID: paneID, Sandbox: ps})
		if _, wt, _, ok := a.State.Pane(paneID); ok && ps.DiskFull {
			a.remoteDiskFailure(paneID, wt.RemEnv)
		}
	})
}

type sandboxLog struct {
	a    *App
	pane core.ID
}

func (l sandboxLog) Write(b []byte) (int, error) {
	line := strings.ReplaceAll(string(b), "\r", "")
	l.a.post(func() {
		_, _, p, ok := l.a.State.Pane(l.pane)
		if !ok || p.Sandbox.Phase != core.PhasePreparing {
			return
		}
		ps := p.Sandbox
		ps.Log += line
		if n := len(ps.Log); n > core.StartLogMax {
			ps.Log = ps.Log[n-core.StartLogMax:]
		}
		l.a.apply(l.a.now(), core.SetPaneSandbox{PaneID: l.pane, Sandbox: ps})
	})
	return len(b), nil
}

func (a *App) keepRemEnvShellPaste(paneID core.ID, h core.RemEnv, cfg string) {
	if s, ok := a.sessions.lookup(paneID); ok {
		s.pasteMac, s.pasteInside = remenv.RemEnvPath(string(h.ID), path.Join(cfg, "bento-paste")), remenv.AgentPasteDir
	}
}
