package core

func StrandedPanes(sp Space, next Sandbox) []Pane {
	if sp.Sandbox.Type != SandboxVM || next.Type == SandboxVM {
		return nil
	}
	var out []Pane
	for i := range sp.Worktrees {
		wt := &sp.Worktrees[i]
		for i := range wt.Tabs {
			t := &wt.Tabs[i]
			for i := range t.Panes {
				p := &t.Panes[i]
				if p.Kind != PaneAgent && p.Kind != PaneShell {
					continue
				}
				if p.SandboxPick != nil {
					continue
				}
				if p.Sandbox.Type == SandboxVM && p.Sandbox.Phase == PhaseRunning && !p.Sandbox.Unsandboxed {
					out = append(out, *p)
				}
			}
		}
	}
	return out
}

func VMPanes(sp Space) []Pane {
	var out []Pane
	for i := range sp.Worktrees {
		wt := &sp.Worktrees[i]
		for i := range wt.Tabs {
			t := &wt.Tabs[i]
			for i := range t.Panes {
				p := &t.Panes[i]
				if p.Kind != PaneAgent && p.Kind != PaneShell {
					continue
				}
				if p.Sandbox.Type == SandboxVM && p.Sandbox.Phase == PhaseRunning && !p.Sandbox.Unsandboxed {
					out = append(out, *p)
				}
			}
		}
	}
	return out
}

type RestartSandboxedPanes struct{ SpaceID ID }

type SandboxedPanesRestartRequested struct{ SpaceID ID }

func (RestartSandboxedPanes) isCommand() {}

func (SandboxedPanesRestartRequested) isEvent() {}
