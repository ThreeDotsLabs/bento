package app

import (
	"context"
	"slices"
	"strconv"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi"
	"github.com/ThreeDotsLabs/bento/internal/statusline"
)

type typedPlace interface {
	refuses(kind core.AgentKind) string
	start(pane core.ID, sp core.Space, kind core.AgentKind, l agent.Launch, req agent.TypedRequest, done func(agent.TypedLaunch, error))
}

func (a *App) typedPlaceOf(pane core.ID) typedPlace {
	if s := a.sessions.get(pane); s != nil {
		return s.typedPlace
	}
	return nil
}

type remEnvTypedShell struct {
	a                             *App
	h                             core.RemEnv
	account                       core.ID
	term                          string
	toolsPort                     uint32
	others                        bool
	codexWhy, opencodeWhy         string
	codexAccount, opencodeAccount core.ID
	codexDir                      string
}

func remEnvTypedFiles(tools bool, port uint32, line statusline.Line) (settingsJSON, mcpJSON string) {
	spec := remenv.AgentSpec{Args: remEnvTypedArgs(tools, port, line)}
	remEnvOwnFiles(&spec)
	return spec.SettingsJSON, spec.MCPConfigJSON
}

func remEnvTypedArgs(tools bool, port uint32, line statusline.Line) []string {
	args, _ := remEnvConnectorsOff([]string{"--settings", agent.SandboxSettings(remenv.AgentServerPath, false, nil, nil, mcp.Answers{}, line)})
	args = append(args, agent.StrictMCPFlag)
	if tools {
		args = append(remEnvToolArgs(port, true, nil, nil), args...)
	}
	return args
}

func remEnvTypedFlags(files []string, tools bool) (settings, mcp []string) {
	spec := remenv.AgentSpec{Args: remEnvTypedArgs(true, 1, statusline.Line{})}
	remEnvOwnFiles(&spec)
	i := slices.Index(spec.Args, "--settings")
	if slices.Contains(files, remenv.AgentStartSettings) {
		settings = spec.Args[i:]
	}
	if tools && slices.Contains(files, remenv.AgentStartMCP) {
		mcp = spec.Args[:i]
	}
	return settings, mcp
}

func (s *remEnvTypedShell) refuses(kind core.AgentKind) string {
	newTab := s.a.State.KeyOf(core.KeyNewTab)
	if kind == core.AgentClaude || s.others {
		return ""
	}
	return "typed in a shell on " + s.h.Name + ", " + kind.Name() + " runs as typed, without bento's status and tools: " + typedOthersOld(s.h) + ", or " + newTab + " › Agent with… › " + kind.Display() + " runs it as bento's agent there now"
}

func (s *remEnvTypedShell) start(pane core.ID, sp core.Space, kind core.AgentKind, l agent.Launch, req agent.TypedRequest, done func(agent.TypedLaunch, error)) {
	a := s.a
	h := s.h
	if now, ok := a.State.RemEnv(h.ID); ok {
		h = now
	}
	if _, _, serves := agent.BoxServe(kind); serves {
		s.startTypedOpencode(pane, sp, h, kind, l, req, done)
		return
	}
	if kind != core.AgentClaude {
		s.startTypedCodex(pane, sp, h, kind, l, req, done)
		return
	}
	settings, mcp := remEnvTypedFlags(req.Files, h.Tools && a.remEnvToolsOn(sp))
	if len(settings) == 0 {
		done(agent.TypedLaunch{Plain: true, Note: "this shell started without bento's hooks for claude, so it runs as typed: a new shell tab has them"}, nil)
		return
	}
	a.setToolScope(pane, a.remEnvToolScope(sp))
	a.apply(a.now(), core.SetPaneAccountRan{PaneID: pane, ID: s.account})
	a.hooks.Grant(pane, len(mcp) > 0)
	t := agent.TypedLaunch{Env: append([]string{"BENTO_PANE_ID=" + string(pane), "BENTO_AGENT=" + kind.Name()}, core.NoTrackEnv(l.NoTrack)...)}
	t.Argv = []string{"claude"}
	if !agent.ClaudeResumes(req.Args) {
		t.Argv = append(t.Argv, "--session-id", l.SessionID)
		t.Env = append(t.Env, "BENTO_SESSION_ID="+l.SessionID)
	}
	t.Argv = append(t.Argv, mcp...)
	answer := func(settings []string) {
		t.Argv = append(t.Argv, settings...)
		t.Argv = append(t.Argv, agent.ClaudeModelArgs(l.Model)...)
		t.Argv = append(t.Argv, agent.ClaudeEffortArgs(l.Effort)...)
		t.Argv = append(t.Argv, req.Args...)
		done(t, nil)
	}
	if typedFlag(req.Args, "--settings") {
		t.Note = "your --settings goes alone: Claude Code reads one --settings, so bento's hooks aren't added and this tab won't show claude's status"
		answer(nil)
		return
	}
	if !l.NoAsking {
		answer(settings)
		return
	}
	a.background(func() {
		line := a.remEnvStatusLine(&sp, h.Name)
		a.post(func() { answer(agent.NoWarning(remEnvTypedArgs(false, 0, line))) })
	})
}

func remEnvServesTyped(caps []string) bool { return slices.Contains(caps, remenvapi.AgentsTyped) }

func (a *App) remEnvTypedOld(h core.RemEnv) string {
	if a.State.Settings.TypedAgentsPlain || a.hooks == nil {
		return ""
	}
	return "A claude typed here runs as typed, without bento's status and tools. That needs bento's server " + strconv.Itoa(remenvapi.TypedSince) + " on " + h.Name + ": " + core.UpdateRemEnvWay(h.Name)
}

func (a *App) keepRemEnvTypedShell(paneID core.ID, ts *remEnvTypedShell) {
	if s, ok := a.sessions.lookup(paneID); ok {
		s.typedPlace = ts
	}
}

func (a *App) attachRemEnvShellTools(h core.RemEnv, paneID core.ID, id string) {
	link, receiver := a.RemEnvs.Link, a.hooks
	if link == nil || receiver == nil {
		return
	}
	serve := receiver.RemEnvToolsOf(paneID)
	a.keepRemEnvAttached(h.ID, paneID, "tools", func(ctx context.Context) error {
		return link.AttachTools(ctx, h.Name, h.Target, h.Revision, id, serve)
	})
}
