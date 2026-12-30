package app

import (
	"context"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/shellinteg"
)

func (a *App) sayOldHooks() {
	if a.State.Settings.OldHooksSaid || len(a.OldHookFiles) == 0 {
		return
	}
	paths := slices.Clone(a.OldHookFiles)
	a.background(func() {
		var say core.SayOldHooks
		for _, path := range paths {
			bin := agent.OldHooks(a.Files, path)
			if bin == "" {
				continue
			}
			say.Files = append(say.Files, tildePath(a.Files, path))
			if say.Command == "" {
				say.Command = bin + agent.HookCommandSuffix
			}
		}
		if len(say.Files) == 0 {
			return
		}
		a.post(func() { a.apply(a.now(), say) })
	})
}

type typedReply struct {
	l   agent.TypedLaunch
	err error
}

func (a *App) answerTyped(ctx context.Context, pane core.ID, req agent.TypedRequest) (agent.TypedLaunch, error) {
	reply := make(chan typedReply, 1)
	a.post(func() {
		a.typedStart(ctx, pane, req, func(l agent.TypedLaunch, err error) {
			if err == nil && !l.Plain {
				a.post(func() { _ = a.Dispatch(a.now(), core.SetPaneStartedUnder{PaneID: pane, Typed: true}) })
			}
			reply <- typedReply{l, err}
		}, nil)
	})
	select {
	case r := <-reply:
		return r.l, r.err
	case <-ctx.Done():
		return agent.TypedLaunch{}, ctx.Err()
	}
}

var asTyped = agent.TypedLaunch{Plain: true}

func (a *App) typedStart(ctx context.Context, pane core.ID, req agent.TypedRequest, done func(agent.TypedLaunch, error), ahead *launchAhead) {
	a.typedCalledIn(pane)
	if a.State.Settings.TypedAgentsPlain || a.hooks == nil {
		done(asTyped, nil)
		return
	}
	sp, wt, p, ok := a.State.Pane(pane)
	if _, busy := a.State.AgentForPane(pane); !ok || p.Kind != core.PaneShell || busy {
		done(asTyped, nil)
		return
	}
	kind := core.AgentClaude
	switch req.Agent {
	case string(core.AgentCodex):
		kind = core.AgentCodex
	case string(core.AgentOpencode):
		kind = core.AgentOpencode
	}
	if req.Program != "" && !a.declaredWrapper(req.Program, kind) {
		done(asTyped, nil)
		return
	}
	if w := a.fileWaits(sp.ID); w != nil {
		done(agent.TypedLaunch{Stop: true, Note: w.Error() + ", in Settings › " + w.Space + " › Overview"}, nil)
		return
	}
	there := a.typedPlaceOf(pane)
	if there != nil {
		if why := there.refuses(kind); why != "" {
			done(agent.TypedLaunch{Plain: true, Note: why}, nil)
			return
		}
	}
	sb := a.typedSandbox(sp, p)
	at, known := typedStartPlace(p, there != nil)
	if req.Program != "" && (there != nil || sb.On()) {
		done(agent.TypedLaunch{Plain: true, Note: req.Program + " runs as typed: a launch script starts as bento's agent only in a shell on this Mac without a sandbox"}, nil)
		return
	}
	dir := req.Dir
	var oc agent.TypedOpencode
	if kind == core.AgentOpencode {
		var session bool
		oc, session = agent.ParseTypedOpencode(req.Args)
		switch {
		case !session:
			done(asTyped, nil)
			return
		case there != nil:
		case sb.Type == core.SandboxMac && a.SelfBinary == "":
			done(asTyped, nil)
			return
		case !sb.On() && a.StartController == nil && !(p.HelperTerm != "" && a.serverInHelper(kind, kind.Name())):
			done(asTyped, nil)
			return
		}
		if oc.Folder != "" {
			dir = oc.Folder
			if !filepath.IsAbs(dir) {
				dir = filepath.Join(req.Dir, dir)
			}
		}
	}
	cfg, _ := a.agentConfig(sp)
	typed, noAsking := req, false
	if known {
		req.Args, noAsking = agentArgs(sp.Sandbox, at, kind, req.Args, "")
		a.recordStart(pane, at, noAsking)
	}
	oc.Auto = oc.Auto || noAsking
	l := agent.Launch{Files: a.Files, AgentKind: kind, Command: cmpOr(req.Program, kind.Name()), NoAsking: noAsking, SessionID: core.NewSessionID(), PaneID: pane, Dir: dir, UserSettings: a.UserSettings, Shell: a.Shell, NoTrack: a.State.Settings.AskNotToTrack, Hooks: a.hookTransport()}
	if !typedFlag(req.Args, "--effort") && p.AgentPick == "" && cfg.Effort != "" && a.State.AgentTypeOf(cfg.Command) == kind {
		l.Effort, l.EffortFrom = cfg.Effort, core.EffortFromSpace
	}
	userArgs := req.Args
	if kind == core.AgentClaude {
		if l.Effort != "" && !a.effort.known {
			if _, known := a.claudeHelp(l.Command, func() { a.typedStart(ctx, pane, typed, done, ahead) }); !known {
				return
			}
		}
		if a.effort.noEffort {
			l.Effort = ""
		}
	}
	if there != nil {
		there.start(pane, sp, kind, l, req, done)
		return
	}
	if sb.Type.Containers() {
		if agent.KeepsServer(kind, l.Command) {
			a.typedOpencodeBox(ctx, pane, sp, wt, sb, l, oc, done)
			return
		}
		a.typedInContainer(pane, sp, wt, sb, kind, l, userArgs, done)
		return
	}
	home := ""
	if acc, ok := a.startsOn(pane, kind, false); ok && kind == core.AgentClaude {
		h, ready, err := a.planHome(pane, acc, kind, func() { a.typedStart(ctx, pane, typed, done, ahead) })
		if !ready {
			return
		}
		if err != nil {
			done(agent.TypedLaunch{}, err)
			return
		}
		home = h
	}
	l.Key, _ = a.registerStart(pane, sp, startRegs{kind: kind, sb: sb, typed: true})
	if home != "" {
		l.Key.Env = append(l.Key.Env, "CLAUDE_CONFIG_DIR="+home)
	}
	tools := a.typedTools(sp, sb)
	tok, base := a.typedTokens(p, tools)
	l.HookURL = tok.HookURL(base)
	if tools && tok.Tools != "" {
		l.ToolsURL = tok.ToolsURL(base)
		l.MCPConfig = concierge.Config(l.ToolsURL)
	}
	if a.State.Settings.Channels {
		l.Channel = a.ChannelBinary
	}
	l.ManagedMCP = a.managedMCPOn()
	if agent.KeepsServer(kind, l.Command) && sb.On() {
		a.typedOpencodeMac(ctx, pane, sp, wt, sb, l, oc, done)
		return
	}
	_, controllable := typedCodexCommand(req.Args)
	if _, own := agent.MCPKindOf(kind).(agent.ProjectMCPReader); own && (ahead == nil || ahead.dir != dir) {
		wtPath := expandHome(a.Files, wt.Path)
		a.background(func() {
			read := a.readMCPAhead(kind, dir, wtPath)
			a.post(func() { a.typedStart(ctx, pane, typed, done, read) })
		})
		return
	}
	a.startMCP(&l, pane, sp, wt, kind, dir, codexRouteOf(kind, codexWhere{typed: true, sandboxed: sb.On(), controlled: controllable && !sb.On() && a.StartController != nil}), ahead)
	if kind == core.AgentOpencode {
		a.typedOpencode(ctx, pane, l, oc, done)
		return
	}
	if kind == core.AgentCodex && !sb.On() {
		if controlled, ok := typedCodexCommand(req.Args); ok && a.StartController != nil {
			l.Command = asProgram(controlled.command, req.Program)
			l.Resume, l.SessionID = controlled.resume != "", cmpOr(controlled.resume, l.SessionID)
			a.typedCodex(pane, l, done)
			return
		}
	}
	if kind == core.AgentClaude {
		if len(req.Args) > 0 {
			l.Command = asProgram(agent.ClaudeCommandLine(req.Args), req.Program)
		}
		answer := func(l agent.Launch) {
			t := l.Typed(nil)
			if why := l.OwnSettingsProblem(); why != "" {
				t.Note = why + ": Claude Code reads one --settings, so bento's hooks aren't added and this tab won't show claude's status"
			}
			done(t, nil)
		}
		if sb.On() && sb.Type == core.SandboxMac {
			l.OwnSettingsIn = sandboxSettingsRoot(a.Files, wt.Path)
			macHome, _ := a.Files.UserHomeDir()
			claudeHome, _ := a.macClaudeHome()
			a.background(func() {
				line, _ := a.macSandboxLine(sp.Name, sb, macHome, claudeHome)
				a.post(func() {
					l.MacSandbox = &line
					answer(l)
				})
			})
			return
		}
		answer(l)
		return
	}
	if l.NoAsking {
		l.CodexMCP = append(l.CodexMCP, `sandbox_mode="danger-full-access"`)
	}
	done(l.Typed(userArgs), nil)
}

func typedFlag(args []string, flag string) bool {
	for _, a := range args {
		if name, _, _ := strings.Cut(a, "="); name == flag {
			return true
		}
	}
	return false
}

type typedCodexStart struct {
	command string
	resume  string
}

func typedCodexCommand(args []string) (typedCodexStart, bool) {
	if len(args) == 2 && args[0] == "resume" && core.PlainSessionID(args[1]) {
		return typedCodexStart{command: "codex", resume: args[1]}, true
	}
	if !agent.CodexControllable(args) {
		return typedCodexStart{}, false
	}
	return typedCodexStart{command: agent.CodexCommandLine(args)}, true
}

func (a *App) typedCodex(pane core.ID, l agent.Launch, done func(agent.TypedLaunch, error)) {
	start := a.StartController
	l.Key.Env = append([]string(nil), l.Key.Env...)
	wake := a.OnOutput
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		backend, err := start(ctx, l, func(agent.Event) {
			if wake != nil {
				wake()
			}
		})
		a.post(func() {
			if err != nil {
				done(agent.TypedLaunch{}, controlledStartWords("Codex", err))
				return
			}
			s := a.sessions.get(pane)
			if s == nil {
				a.background(func() { _ = backend.Close() })
				done(asTyped, nil)
				return
			}
			a.releaseCodexNow(s)
			s.codex = backend
			snapshot := backend.Snapshot()
			l = backend.PreparedLaunch()
			l.RemoteURL, l.SessionID = backend.Endpoint(), snapshot.ThreadID
			done(l.Typed(nil), nil)
		})
	})
}

func (a *App) typedEnded(pane core.ID) {
	_, _, p, ok := a.State.Pane(pane)
	if !ok || p.Kind != core.PaneShell || a.hooks == nil {
		return
	}
	a.hooks.Grant(pane, false)
	s := a.sessions.get(pane)
	if s == nil {
		return
	}
	if run := s.typedOpencode; run != nil {
		run.live.Store(false)
		s.typedOpencode = nil
		if run.kept {
			a.helperRun.setServer(pane, "")
			if srv := s.codex; srv != nil {
				s.codex, s.control = nil, nil
				a.background(func() {
					if d, ok := srv.(interface{ Detach() error }); ok {
						_ = d.Detach()
						return
					}
					_ = srv.Close()
				})
			}
			dir, fsys := a.keptServerDir(pane), a.Files
			a.background(func() { _ = fsys.RemoveAll(dir) })
			return
		}
		a.releaseCodex(s)
		return
	}
	if s.codex != nil {
		a.releaseCodexNow(s)
	}
}

func (a *App) typedEnv(dir, helper string) []string {
	if dir == "" || helper == "" || !a.shellInteg.Load() {
		return nil
	}
	return shellinteg.TypedEnv(dir, helper, a.childGetenv("PATH"))
}

func (a *App) typedTools(sp core.Space, sb core.Sandbox) bool {
	if !sb.On() {
		sb = sp.Sandbox
	}
	return a.agentsGetTools(sb)
}

func (a *App) typedSandbox(sp core.Space, p core.Pane) core.Sandbox {
	if !p.InSandbox {
		return core.Sandbox{}
	}
	sb := a.paneSandbox(sp, p)
	if t, known := startedType(p); known && t != core.SandboxNone {
		return sandbox.Pick(sb, t, a.State.Sandboxing.UsualNetwork)
	}
	return sb
}

func typedStartPlace(p core.Pane, there bool) (at sandbox.Place, known bool) {
	if !p.InSandbox && !there {
		return sandbox.Place{}, true
	}
	return p.StartedPlace()
}

func (a *App) typedScope(sp core.Space, sb core.Sandbox) toolScope {
	if !sb.On() {
		return allSpaces
	}
	return a.scopeFor(sp, sb)
}

func (a *App) typedInContainer(pane core.ID, sp core.Space, wt core.Worktree, sb core.Sandbox, kind core.AgentKind, l agent.Launch, userArgs []string, done func(agent.TypedLaunch, error)) {
	host, _ := a.bentoInContainer(sb)
	_, _, p, _ := a.State.Pane(pane)
	tools := a.typedTools(sp, sb)
	tok, mac := a.typedTokens(p, tools)
	base := "http://" + host + ":" + strconv.Itoa(keptPort(mac))
	toolsURL := ""
	if tools && tok.Tools != "" {
		toolsURL = tok.ToolsURL(base)
	}
	key, _ := a.registerStart(pane, sp, startRegs{kind: kind, sb: sb, typed: true})
	t := agent.TypedLaunch{Env: append([]string{"BENTO_PANE_ID=" + string(pane), "BENTO_AGENT=" + kind.Name(), "BENTO_HOOKS=http"}, core.NoTrackEnv(l.NoTrack)...)}
	if kind == core.AgentCodex {
		t.Argv = append(append([]string{"codex"}, userArgs...), agent.SandboxCodexFlags(key, tok.HookURL(base), toolsURL, nil, l.Effort, l.Model, l.NoTrack)...)
		done(t, nil)
		return
	}
	t.Argv = []string{"claude"}
	if !agent.ClaudeResumes(userArgs) {
		t.Argv = append(t.Argv, "--session-id", l.SessionID)
		t.Env = append(t.Env, "BENTO_SESSION_ID="+l.SessionID)
	}
	root := expandPath(a.Files, wt.Path)
	dir, outside := typedPlanDir(l.Dir, root)
	st := a.mcpStartFor(pane, sp, wt, kind, dir, true, true, codexNoRoute)
	if key.Proxy && !key.Ask {
		t.Note = strings.TrimPrefix(t.Note+"; ", "; ") + "the space's account reaches agent tabs in this sandbox, not a claude typed in its shell: this one uses the sandbox's own sign-in"
	}
	macHome, _ := a.Files.UserHomeDir()
	claudeHome, _ := a.macClaudeHome()
	a.background(func() {
		line := a.sandboxStatusLine(sp.Name, sb, macHome, claudeHome)
		repo := a.spaceRepoAnswers(st)
		repo.Strict = repo.Strict || outside
		a.post(func() {
			flags := sandboxAgentFlags(key.Ask, nil, nil, repo, "", false, toolsURL, nil, l.Effort, l.Model, line)
			if l.NoAsking {
				flags = agent.NoWarning(flags)
			}
			t.Argv = append(append(t.Argv, flags...), userArgs...)
			done(t, nil)
		})
	})
}

func typedPlanDir(dir, root string) (string, bool) {
	if dir == "" {
		return root, false
	}
	rel, err := filepath.Rel(root, filepath.Clean(dir))
	if err != nil || rel == ".." || strings.HasPrefix(rel, "../") {
		return root, true
	}
	return filepath.Clean(dir), false
}

func (a *App) typedTokens(p core.Pane, tools bool) (agent.Tokens, string) {
	if p.HelperTerm != "" {
		if base := a.helperBase(); base != "" {
			if tok, ok := a.hooks.TokensOf(p.ID); ok {
				return tok, base
			}
		}
	}
	return a.hooks.Grant(p.ID, tools), a.hooks.Base()
}

func (a *App) declaredWrapper(program string, kind core.AgentKind) bool {
	for _, t := range a.State.Settings.AgentTypes {
		if t.Command == program && t.Provider == kind {
			return true
		}
	}
	return false
}

func asProgram(line, program string) string {
	if program == "" {
		return line
	}
	_, args, _ := strings.Cut(line, " ")
	return strings.TrimSpace(program + " " + args)
}
