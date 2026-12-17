package core

import "slices"

type SandboxReach struct {
	Type    SandboxType    `json:"type,omitempty"`
	Network NetworkMode    `json:"network,omitempty"`
	Except  []NetException `json:"except,omitempty"`
	Ports   []SandboxPort  `json:"ports,omitempty"`
}

func SandboxReachOf(sb Sandbox) SandboxReach {
	return SandboxReach{Type: sb.Type, Network: sb.Network, Except: slices.Clone(sb.Except), Ports: slices.Clone(sb.Ports)}
}

func (r SandboxReach) Sandbox() Sandbox {
	return Sandbox{Type: r.Type, Network: r.Network, Except: slices.Clone(r.Except), Ports: slices.Clone(r.Ports)}
}

type SetPaneReach struct {
	PaneID ID
	Reach  SandboxReach
}

func (SetPaneReach) isCommand() {}

func (a *applier) applyStartedReach(cmd Command) error {
	c, ok := cmd.(SetPaneReach)
	if !ok {
		return ErrUnknownCommand
	}
	p := a.pane(c.PaneID)
	if p == nil {
		return NotFoundError{"pane", c.PaneID}
	}
	r := c.Reach
	p.Reach = &r
	return nil
}
