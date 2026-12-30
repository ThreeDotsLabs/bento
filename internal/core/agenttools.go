package core

func AgentToolsLine(space string) string {
	return "Every agent in " + space + " can send you a notification (a title, a message and a sound, at most one every 5 s) " +
		"and propose new worktrees with agents on a card you approve, until you turn this off here. " +
		"It can't create a worktree, start an agent or open anything without your approval."
}

type SetSpaceAgentTools struct {
	SpaceID ID
	Off     bool
}

func (SetSpaceAgentTools) isCommand() {}

func (s *State) AgentsGetTools(sb Sandbox) bool {
	return s.Settings.Concierge.Agents != AgentsNone && sb.Tools != ToolsOff
}

func (s *State) NoToolsWhy(pane ID) (brief, why string) {
	sp, _, p, ok := s.Pane(pane)
	switch {
	case !ok:
		return "", ""
	case p.ManagedMCP:
		return "your organisation manages MCP", "your organisation manages MCP on this Mac"
	case s.Settings.Concierge.Agents == AgentsNone:
		return "its tools are off in Settings › Concierge", AgentTabsCanPlace + " is " + AgentsNone.Label()
	case !s.AgentsGetTools(sp.Sandbox):
		return "its tools are off in " + sp.Name + "'s Space Settings", "Agents use bento's MCP is Off in " + sp.Name + "'s Space Settings"
	}
	return "", ""
}

func (s *State) AgentToolsOff(pane ID) bool {
	sp, _, _, ok := s.Pane(pane)
	return ok && sp.AgentToolsOff
}

func (a *applier) applyAgentTools(cmd Command) error {
	c, ok := cmd.(SetSpaceAgentTools)
	if !ok {
		return ErrUnknownCommand
	}
	sp := a.s.space(c.SpaceID)
	if sp == nil {
		return NotFoundError{"space", c.SpaceID}
	}
	if sp.AgentToolsOff != c.Off {
		a.made(macChange(*sp, AgentToolsKey, "Agents › Notify you and propose new worktrees", onOff(!sp.AgentToolsOff), onOff(!c.Off)))
		sp.AgentToolsOff = c.Off
		a.emit(SettingsChanged{})
	}
	return nil
}
