package app

import (
	"slices"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
)

func (a *App) startAllowed(sp core.Space) error {
	st := a.State.Sandboxing
	if err := spacesettings.AllowedSandbox(sp, st, sp.Sandbox); err != nil {
		return err
	}
	if cmd := a.fileCommands[sp.ID]; cmd != "" && sp.LegacyAgentCommand == "" {
		if err := spacesettings.Allowed(sp, st, "agent.command", cmd); err != nil {
			return err
		}
	}
	if sp.Account != "" {
		if err := spacesettings.Allowed(sp, st, "account", sp.Account); err != nil {
			return err
		}
	}
	for _, acc := range sp.Accounts {
		if err := accountAllowed(sp, st, acc); err != nil {
			return err
		}
	}
	return mcpAllowed(sp, st)
}

func accountAllowed(sp core.Space, st core.SandboxSettings, acc core.Account) error {
	if acc.FromSecret != "" {
		return nil
	}
	return spacesettings.Allowed(sp, st, spacefile.JoinPath("accounts", acc.Name), spacefile.FlowText(spacefile.AccountNode(acc)))
}

func mcpAllowed(sp core.Space, st core.SandboxSettings) error {
	if sp.MCP.Through != "" {
		if err := spacesettings.Allowed(sp, st, "mcp.through", string(sp.MCP.Through)); err != nil {
			return err
		}
	}
	names := make([]string, 0, len(sp.MCP.Servers))
	for n := range sp.MCP.Servers {
		names = append(names, n)
	}
	slices.Sort(names)
	for _, n := range names {
		if t := sp.MCP.Servers[n].Through; t != "" {
			if err := spacesettings.Allowed(sp, st, spacefile.JoinPath("mcp", "servers", n, "through"), string(t)); err != nil {
				return err
			}
		}
	}
	return nil
}

func sandboxAllowed(sp core.Space, st core.SandboxSettings) func(core.Sandbox) error {
	return func(sb core.Sandbox) error {
		if sb.Type != sp.Sandbox.Type {
			sb.Type, sb.Network = sp.Sandbox.Type, sp.Sandbox.Network
		}
		return spacesettings.AllowedSandbox(sp, st, sb)
	}
}

func (s *sandboxStart) ownNetwork(ask func(core.Sandbox) error) func(core.Sandbox) error {
	if !s.openNetwork {
		return ask
	}
	return func(sb core.Sandbox) error {
		sb.Network = s.sp.Sandbox.Network
		return ask(sb)
	}
}

func (a *App) accountRefused(acc core.Account) error {
	if !acc.Project() {
		return nil
	}
	sp, ok := a.State.Space(acc.SpaceID)
	if !ok {
		return nil
	}
	st := a.State.Sandboxing
	if acc.FromSecret != "" {
		sec, ok := sp.Sandbox.Secret(acc.FromSecret)
		if !ok {
			return nil
		}
		return spacesettings.AllowedSecret(sp, st, sec)
	}
	return accountAllowed(sp, st, acc)
}

func (a *App) refuseStart(now time.Time, pane core.ID, sp core.Space, err error) {
	a.apply(now, core.SetPaneSandbox{PaneID: pane, Sandbox: core.PaneSandbox{Type: sp.Sandbox.Type, Phase: core.PhaseBlocked, Problem: err.Error(), Row: core.RowOf(err)}})
	a.apply(now, core.SetPaneStart{PaneID: pane, Error: err.Error(), File: spacefile.Project.Rel(), Row: core.RowOf(err)})
	a.agentStartFailed(pane, err)
}
