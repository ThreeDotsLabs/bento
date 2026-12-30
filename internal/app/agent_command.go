package app

import (
	"errors"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

type commandViews struct {
	read    map[string]commandRead
	reading map[string]bool
}

type commandRead struct {
	lines []core.CommandLine
	at    time.Time
}

const commandFresh = 3 * time.Second

const (
	newSession = "<new for each tab>"
	newToken   = "00000000000000000000000000000000"
)

func (a *App) AgentCommand(space core.ID, kind core.AgentKind, staged core.CommandInputs) ([]core.CommandLine, bool) {
	v := &a.cmdv
	key := string(space) + "\x00" + kind.Name() + "\x00" + staged.Key()
	r, ok := v.read[key]
	if !ok || a.now().Sub(r.at) > commandFresh {
		a.readAgentCommand(key, space, kind, staged)
	}
	return r.lines, ok
}

type commandIn struct {
	kind                       core.AgentKind
	sb                         core.Sandbox
	command                    string
	sbCommand, sbFrom          string
	noAsking                   bool
	launch                     agent.Launch
	mcp                        mcpStart
	own                        mcpStart
	mcpOn, github              bool
	toolsURL                   string
	secrets                    []string
	askKey                     bool
	signsInItself              bool
	controlled                 bool
	space, macHome, claudeHome string
}

func (a *App) readAgentCommand(key string, space core.ID, kind core.AgentKind, staged core.CommandInputs) {
	v := &a.cmdv
	if v.reading[key] {
		return
	}
	store := func(lines []core.CommandLine) {
		if v.read == nil {
			v.read = map[string]commandRead{}
		}
		v.read[key] = commandRead{lines: lines, at: a.now()}
	}
	sp, ok := a.State.Space(space)
	if !ok {
		return
	}
	if v.reading == nil {
		v.reading = map[string]bool{}
	}
	v.reading[key] = true
	a.background(func() {
		read := a.readConfigOf(sp.Path)
		a.post(func() {
			sp, ok := a.State.Space(space)
			if !ok {
				delete(v.reading, key)
				return
			}
			var in commandIn
			var err error
			a.withConfigAhead(sp.Path, read, func() { in, err = a.commandIn(sp, kind, staged) })
			if err != nil {
				delete(v.reading, key)
				store([]core.CommandLine{{Text: "—", Why: errLine(err), Setting: core.CommandFromAgents}})
				return
			}
			a.background(func() {
				lines := a.previewCommand(in)
				a.post(func() {
					delete(v.reading, key)
					store(lines)
				})
			})
		})
	})
}

func agentSecrets(sb core.Sandbox) []string {
	var out []string
	for _, sec := range sb.Secrets {
		if sec.InSandbox() && !sec.LeftOut() && sec.Group != core.SecretSignIn && sec.Name != "CLAUDE_CODE_OAUTH_TOKEN" {
			out = append(out, sec.Name)
		}
	}
	return out
}

func (a *App) commandIn(sp core.Space, kind core.AgentKind, staged core.CommandInputs) (commandIn, error) {
	if staged.MCP != nil {
		sp.MCP = *staged.MCP
	}
	if staged.SandboxAgent != nil {
		sp.Sandbox.Agent = *staged.SandboxAgent
	}
	in := commandIn{kind: kind, sb: sp.Sandbox, space: sp.Name}
	in.macHome, _ = a.Files.UserHomeDir()
	in.claudeHome, _ = a.macClaudeHome()
	cfg, err := a.agentConfig(sp)
	if err != nil {
		return in, err
	}
	in.command = cfg.Command
	if staged.Agent != nil {
		in.command = *staged.Agent
	}
	in.sbCommand, in.sbFrom = core.SandboxAgentCommand(sp.Sandbox, in.command)
	if a.State.AgentTypeOf(in.command).Name() != kind.Name() {
		in.command = kind.Name()
	}
	if len(sp.Worktrees) == 0 {
		return in, errors.New("the space has no worktree yet")
	}
	wt := sp.Worktrees[0]
	for _, w := range sp.Worktrees {
		if w.Path == sp.Path {
			wt = w
		}
	}
	dir := expandPath(a.Files, wt.Path)
	acc, _, ok := a.State.SpaceAccount(sp.ID, kind)
	if !ok {
		acc, ok = a.State.DefaultAccount(kind)
	}
	sandboxed := sp.Sandbox.On()
	if sandboxed && !core.AgentRunsIn(kind.Name(), sp.Sandbox.Type) {
		return in, errors.New(a.State.NotInSandbox(a.State.AgentTypeName(kind), kind.Name(), sp.Sandbox.Type))
	}
	l := agent.Launch{Files: a.Files, AgentKind: kind, Command: in.command, SessionID: newSession, PaneID: "<tab>", Dir: dir, UserSettings: a.UserSettings, NoTrack: a.State.Settings.AskNotToTrack, Hooks: a.hookTransport()}
	l.Effort, l.EffortFrom = paneEffort(core.Pane{}, cfg)
	base := ""
	if a.hooks != nil {
		base = a.hooks.Base()
		l.HookURL = base + "/hook/" + newToken
	}
	tools := a.agentsGetTools(sp.Sandbox) && base != ""
	if tools {
		in.toolsURL = base + "/mcp/" + newToken
		l.ToolsURL = in.toolsURL
		l.MCPConfig = concierge.Config(in.toolsURL)
	}
	if a.State.Settings.Channels && !sandboxed {
		l.Channel = a.ChannelBinary
	}
	if ok && kind.Name() != string(core.AgentCodex) {
		k, _, _ := a.claudeKeyFor(acc, kind, !sandboxed, a.State.WorktreePlace(wt))
		l.Key = k
		in.askKey, in.signsInItself = k.Ask, k.SignsInItself
	} else if ok {
		l.Key, l.SourceConfigHome = a.codexKeyFor(acc), a.terminalCodexHome()
	}
	l.Key, _ = a.throughBento(l.Key, sp.Sandbox, carriedIn(kind, sp.Sandbox, a.State.WorktreePlace(wt)))
	switch {
	case sandboxed && sp.Sandbox.Type == core.SandboxMac:
		l.Command, l.Shell = "claude", "/bin/sh"
		if in.sbCommand != "" {
			l.Command = in.sbCommand
		}
		l.OwnSettingsIn = sandboxSettingsRoot(a.Files, wt.Path)
		l.Channel = ""
		l = l.StartingWith(agentWords(sp.Sandbox, sandbox.PlaceOf(sp.Sandbox), kind, l.Command, ""))
		l.ManagedMCP = a.managedMCPOn()
		in.mcp = a.mcpStartFor("", sp, wt, kind, dir, true, sp.Sandbox.Home == core.HomeShared, codexRouteOf(kind, codexWhere{sandboxed: true}))
		in.mcp.base, in.mcpOn = l.HookURL, l.HookURL != ""
		l = l.InMacSandbox(a.codexStateOf(sp.ID, sp.Sandbox.Home))
	case sandboxed:
		in.sbCommand, in.noAsking = agentWords(sp.Sandbox, sandbox.PlaceOf(sp.Sandbox), kind, in.sbCommand, "")
		in.mcp = a.mcpStartFor("", sp, wt, kind, dir, true, sp.Sandbox.Home == core.HomeShared, codexRouteOf(kind, codexWhere{sandboxed: true}))
		in.mcp.managed, in.mcp.base, in.mcpOn = false, l.HookURL, l.HookURL != ""
		in.secrets = agentSecrets(sp.Sandbox)
	default:
		l.ManagedMCP = a.managedMCPOn()
		controlled := a.controlled(kind, l.Command)
		st := a.mcpStartFor("", sp, wt, kind, dir, false, true, codexRouteOf(kind, codexWhere{controlled: controlled, helper: controlled && a.keepsCodex(kind, l.Command)}))
		in.github = st.github && (!l.ManagedMCP || kind != core.AgentClaude) && l.HookURL != ""
		st.base = l.HookURL
		in.own = st
	}
	in.launch = l
	in.controlled = (a.StartController != nil || a.StartCodex != nil) && agent.CanControlSession(l)
	return in, nil
}

func (a *App) previewCommand(in commandIn) []core.CommandLine {
	l := in.launch
	if in.github {
		gh := a.githubServer()
		l.MCPConfig = withServers(l.MCPConfig, agent.MCPKindOf(in.kind).Config(map[string]string{gh.Name: l.HookURL + agent.MCPProxyPath + gh.Name}))
	}
	if !in.sb.On() && !in.mcpOn {
		if proxied, _ := a.secretServers(l, in.own); len(proxied) > 0 {
			l.MCPConfig = withServers(l.MCPConfig, agent.MCPKindOf(in.kind).Config(proxied))
		}
	}
	var out mcpStarted
	if in.mcpOn {
		out, _ = a.mcpPlanned(in.mcp, a.planUses(in.mcp))
	}
	if !in.sb.On() {
		if in.controlled {
			return agent.ExplainControlledConfiguration(l, agent.Provenance{Command: core.CommandFromAgents})
		}
		return agent.Explain(l.Invocation(agent.Provenance{Command: core.CommandFromAgents}))
	}
	if in.sb.Type == core.SandboxMac {
		l.MCPConfig = withServers(l.MCPConfig, out.servers)
		l.AskMCP, l.DenyMCP, l.RepoMCP = out.ask, out.deny, out.repo
		if in.controlled && l.PrivateCodexHome == "" {
			return agent.ExplainControlledConfiguration(l, agent.Provenance{Command: in.sbFrom, Sandbox: "the Mac sandbox", Asked: out.asked})
		}
		return agent.Explain(l.Invocation(agent.Provenance{Command: in.sbFrom, Sandbox: "the Mac sandbox", Asked: out.asked}))
	}
	if program, args, ok := agent.BoxServe(in.kind); ok {
		inv := agent.Invocation{Kind: in.kind, Program: program, Args: args, Secrets: in.secrets, Env: core.NoTrackEnv(l.NoTrack),
			From: agent.Provenance{Command: in.sbFrom, Words: in.sbCommand, Sandbox: "its sandbox", Asked: out.asked, Effort: l.EffortFrom, Model: l.Model, NoAsking: in.noAsking}}
		return agent.Explain(inv)
	}
	argv, err := sandboxArgv(in.sbCommand)
	if err != nil {
		return []core.CommandLine{{Text: in.sbCommand, Why: errLine(err), Setting: in.sbFrom}}
	}
	flags := sandboxAgentFlags(in.askKey, out.ask, out.deny, out.repo, "", false, in.toolsURL, out.servers, l.Effort, l.Model, a.sandboxStatusLine(in.space, in.sb, in.macHome, in.claudeHome))
	if in.kind == core.AgentCodex {
		flags = agent.SandboxCodexFlags(l.Key, l.HookURL, in.toolsURL, out.servers, l.Effort, l.Model, l.NoTrack)
	}
	if in.noAsking {
		flags = agent.NoWarning(flags)
	}
	inv := sandboxInvocation(argv, flags, newSession, false, in.sbCommand, in.sbFrom, out.asked, in.secrets, nil)
	inv.From.Effort, inv.From.NoAsking = l.EffortFrom, in.noAsking
	inv.Env = core.NoTrackEnv(l.NoTrack)
	inv.HookURL = l.HookURL
	return agent.Explain(inv.WithServers(withServers(l.MCPConfig, out.servers), in.toolsURL))
}
