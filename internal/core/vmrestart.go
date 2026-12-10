package core

type VMRestart struct {
	Folders  []string
	Settings bool
	AsIs     bool
}

type RestartVMFor struct{ PaneID ID }

type StartVMAsIs struct{ PaneID ID }

func (RestartVMFor) isCommand() {}
func (StartVMAsIs) isCommand()  {}

type VMRestartAsked struct{ SpaceID, PaneID ID }

type VMAsIsAsked struct{ PaneID ID }

func (VMRestartAsked) isEvent() {}
func (VMAsIsAsked) isEvent()    {}

func (a *applier) applyVMRestart(cmd Command) error {
	switch c := cmd.(type) {
	case RestartVMFor:
		sp, p, err := a.vmRestartPane(c.PaneID)
		if err != nil {
			return err
		}
		a.emit(VMRestartAsked{SpaceID: sp.ID, PaneID: p.ID})
		return nil
	case StartVMAsIs:
		_, p, err := a.vmRestartPane(c.PaneID)
		if err != nil {
			return err
		}
		if !p.Sandbox.VMRestart.AsIs {
			return ValidationError{"its own worktree is among what the VM doesn't see: it can't start without a restart of the VM"}
		}
		a.emit(VMAsIsAsked{PaneID: p.ID})
		return nil
	}
	return ErrUnknownCommand
}

func (a *applier) vmRestartPane(id ID) (*Space, *Pane, error) {
	for i := range a.s.Spaces {
		sp := &a.s.Spaces[i]
		for j := range sp.Worktrees {
			for k := range sp.Worktrees[j].Tabs {
				t := &sp.Worktrees[j].Tabs[k]
				for l := range t.Panes {
					p := &t.Panes[l]
					if p.ID != id {
						continue
					}
					if p.Sandbox.VMRestart == nil {
						return nil, nil, ValidationError{"that tab isn't waiting for its VM"}
					}
					return sp, p, nil
				}
			}
		}
	}
	return nil, nil, NotFoundError{"pane", id}
}
