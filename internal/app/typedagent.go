package app

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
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
		a.typedStart(ctx, pane, req, func(l agent.TypedLaunch, err error) { reply <- typedReply{l, err} })
	})
	select {
	case r := <-reply:
		return r.l, r.err
	case <-ctx.Done():
		return agent.TypedLaunch{}, ctx.Err()
	}
}

var asTyped = agent.TypedLaunch{Plain: true}

func (a *App) typedStart(ctx context.Context, pane core.ID, req agent.TypedRequest, done func(agent.TypedLaunch, error)) {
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
	sb := core.Sandbox{}
	if p.InSandbox {
		sb = a.paneSandbox(sp, p)
	}
	dir := req.Dir
	var oc agent.TypedOpencode
	if kind == core.AgentOpencode {
		var session bool
		oc, session = agent.ParseTypedOpencode(req.Args)
		switch {
		case sb.On():
			done(agent.TypedLaunch{Plain: true, Note: typedOpencodeInSandbox(sb.Type)}, nil)
			return
		case !session || a.StartController == nil:
			done(asTyped, nil)
			return
		case oc.Folder != "":
			dir = oc.Folder
			if !filepath.IsAbs(dir) {
				dir = filepath.Join(req.Dir, dir)
			}
		}
	}
	cfg, _ := a.agentConfig(sp)
	l := agent.Launch{Files: a.Files, AgentKind: kind, Command: kind.Name(), SessionID: core.NewSessionID(), PaneID: pane, Dir: dir, UserSettings: a.UserSettings, Shell: a.Shell, PluginDir: a.pluginDir(), NoTrack: a.State.Settings.AskNotToTrack}
	if !typedFlag(req.Args, "--effort") && p.AgentPick == "" && cfg.Effort != "" && a.State.AgentTypeOf(cfg.Command) == kind {
		l.Effort, l.EffortFrom = cfg.Effort, core.EffortFromSpace
	}
	userArgs := req.Args
	if kind == core.AgentClaude {
		if l.Effort != "" && !a.effort.known {
			if _, known := a.claudeHelp(l.Command, func() { a.typedStart(ctx, pane, req, done) }); !known {
				return
			}
		}
		if a.effort.noEffort {
			l.Effort = ""
		}
	}
	if sb.Type.Containers() {
		a.typedInContainer(pane, sp, wt, sb, kind, l, userArgs, done)
		return
	}
	if sb.On() {
		l.PluginDir = ""
		if plugin := a.macSandboxPlugin(sp.ID); a.dirExists(plugin) {
			l.PluginDir = plugin
		}
	}
	l.Key, _ = a.handOverKey(pane, kind, sp, !sb.On(), false)
	tools := a.typedTools(sb)
	tok := a.hooks.Grant(pane, tools)
	l.HookURL = tok.HookURL(a.hooks.Base())
	if tools {
		l.ToolsURL = tok.ToolsURL(a.hooks.Base())
		l.MCPConfig = concierge.Config(l.ToolsURL)
	}
	if a.State.Settings.Channels {
		l.Channel = a.ChannelBinary
	}
	l.ManagedMCP = a.managedMCPOn()
	a.startMCP(&l, pane, sp, wt, kind, dir)
	a.setToolScope(pane, a.typedScope(sp, sb))
	if kind == core.AgentOpencode {
		a.typedOpencode(ctx, pane, l, oc, done)
		return
	}
	if kind == core.AgentCodex && !sb.On() {
		if controlled, ok := typedCodexCommand(req.Args); ok && a.StartController != nil {
			l.Command = controlled.command
			l.Resume, l.SessionID = controlled.resume != "", cmpOr(controlled.resume, l.SessionID)
			a.typedCodex(pane, l, done)
			return
		}
	}
	if kind == core.AgentClaude {
		if len(req.Args) > 0 {
			l.Command = agent.ClaudeCommandLine(req.Args)
		}
		t := l.Typed(nil)
		if why := l.OwnSettingsProblem(); why != "" {
			t.Note = why + ": Claude Code reads one --settings, so bento's hooks aren't added and this tab won't show claude's status"
		}
		done(t, nil)
		return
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
				done(agent.TypedLaunch{}, fmt.Errorf("codex's session didn't start: %w", err))
				return
			}
			s := a.sessions[pane]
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
	s := a.sessions[pane]
	if s == nil {
		return
	}
	if run := s.typedOpencode; run != nil {
		run.live.Store(false)
		s.typedOpencode = nil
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

func (a *App) typedTools(sb core.Sandbox) bool {
	return a.State.Settings.Concierge.Agents != core.AgentsNone && a.ConciergeDir != "" && (!sb.On() || sb.Tools != core.ToolsOff)
}

func (a *App) typedScope(sp core.Space, sb core.Sandbox) toolScope {
	if !sb.On() {
		return allSpaces
	}
	return a.scopeFor(sp, sb)
}

func (a *App) typedInContainer(pane core.ID, sp core.Space, wt core.Worktree, sb core.Sandbox, kind core.AgentKind, l agent.Launch, userArgs []string, done func(agent.TypedLaunch, error)) {
	host, _ := a.bentoInContainer(sb)
	base := "http://" + host + ":" + strconv.Itoa(a.hooks.Port())
	tok := a.hooks.Grant(pane, a.typedTools(sb))
	toolsURL := tok.ToolsURL(base)
	key, _ := a.handOverKey(pane, kind, sp, false, false)
	a.setToolScope(pane, a.scopeFor(sp, sb))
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
	flags := sandboxAgentFlags(key.Ask, nil, nil, "", false, toolsURL, nil, l.Effort, l.Model)
	flags = append(flags, agent.PluginArgs(agent.SandboxPluginDir)...)
	if key.Proxy && !key.Ask {
		t.Note = strings.TrimPrefix(t.Note+"; ", "; ") + "the space's account reaches agent tabs in this sandbox, not a claude typed in its shell: this one uses the sandbox's own sign-in"
	}
	t.Argv = append(append(t.Argv, flags...), userArgs...)
	done(t, nil)
}
