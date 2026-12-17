package app

import (
	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

type paneRegs struct {
	Bound      bool
	Account    core.ID
	Dir        string
	Allowed    bool
	Proxy      bool
	Net        tunnelRule
	Providers  map[core.Provider]core.ID
	MCP        *paneMCP
	Scope      toolScope
	Tokens     agent.Tokens
	HasTokens  bool
	Aliases    map[string]string
	Controlled bool
}

var paneRegistryFields = []string{
	"App.keys.panes",
	"App.keys.providers",
	"App.mcpx.panes",
	"App.conc.scopes",
	"App.hooks.panes",
	"App.hooks.aliases",
	"App.hooks.codexControls",
}

func (a *App) paneRegistrations(pane core.ID) paneRegs {
	var r paneRegs
	a.keys.mu.Lock()
	if b, ok := a.keys.panes[pane]; ok {
		r.Bound, r.Account, r.Dir, r.Allowed, r.Proxy, r.Net = true, b.account.ID, b.dir, b.allowed, b.proxy, b.net
	}
	for p, b := range a.keys.providers[pane] {
		if r.Providers == nil {
			r.Providers = map[core.Provider]core.ID{}
		}
		r.Providers[p] = b.account.ID
	}
	a.keys.mu.Unlock()
	if m, ok := a.mcpx.pane(pane); ok {
		c := *m
		r.MCP = &c
	}
	r.Scope = a.scopeOf(pane)
	r.Scope.reach = nil
	if a.hooks != nil {
		r.Tokens, r.HasTokens = a.hooks.TokensOf(pane)
		r.Aliases = a.hooks.MCPAliasesOf(pane)
		_, r.Controlled = a.hooks.CodexController(pane)
	}
	return r
}

type startRegs struct {
	kind         core.AgentKind
	sb           core.Sandbox
	others       []sandbox.OtherSpaceFiles
	typed        bool
	kept, resume bool
}

func (a *App) registerStart(pane core.ID, sp core.Space, r startRegs) (agent.AccountKey, core.Account) {
	var key agent.AccountKey
	var acc core.Account
	onMac := !r.sb.On()
	if r.kept {
		a.bindAccountRan(pane, r.kind, sp, onMac)
	} else {
		key, acc = a.handOverKey(pane, r.kind, sp, onMac, r.resume)
	}
	switch {
	case r.typed:
		a.setToolScope(pane, a.typedScope(sp, r.sb))
	case onMac:
		a.setToolScope(pane, allSpaces)
	default:
		a.setToolScope(pane, a.mountedScope(sp, r.sb, r.others))
	}
	a.setTunnelRule(pane, tunnelRuleOf(a.reachOfStart(pane, r)))
	return key, acc
}

func (a *App) reachOfStart(pane core.ID, r startRegs) core.Sandbox {
	if !r.kept && !r.typed {
		a.apply(a.now(), core.SetPaneReach{PaneID: pane, Reach: core.SandboxReachOf(r.sb)})
		return r.sb
	}
	_, _, p, ok := a.State.Pane(pane)
	if !ok || p.Reach == nil || (p.Kind == core.PaneShell && !p.InSandbox) {
		return r.sb
	}
	return p.Reach.Sandbox()
}

func (a *App) keptTypedAliases() {
	base := a.helperBase()
	if base == "" {
		return
	}
	for _, p := range a.State.KeptPanes() {
		sp, _, _, ok := a.State.Pane(p.ID)
		if !ok || a.keptKind(p.ID) != core.AgentCodex || p.InSandbox || a.paneSandbox(sp, p).On() {
			continue
		}
		if len(a.hooks.MCPAliasesOf(p.ID)) > 0 {
			continue
		}
		tok, ok := a.hooks.TokensOf(p.ID)
		if !ok {
			continue
		}
		aliases := map[string]string{}
		if m, ok := a.mcpx.pane(p.ID); ok {
			for name, t := range m.targets {
				if t.GitHub {
					aliases[agent.CodexMCPAlias(name, tok.HookURL(base)+agent.MCPProxyPath+name)] = name
				}
			}
		}
		if tok.Tools != "" {
			aliases[agent.CodexMCPAlias("bento", tok.ToolsURL(base))] = "bento"
		}
		if len(aliases) > 0 {
			a.hooks.SetMCPAliases(p.ID, aliases)
		}
	}
}
