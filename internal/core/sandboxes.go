package core

const PaneSandboxes PaneKind = "sandboxes"

const SandboxesTabTitle = "Sandboxes"

type OpenSandboxes struct {
	SpaceID ID
}

func (OpenSandboxes) isCommand() {}

func sandboxesTabOf(wt *Worktree) *Tab {
	for i := range wt.Tabs {
		t := &wt.Tabs[i]
		if t.Kind() == PaneSandboxes {
			return t
		}
	}
	return nil
}

func (a *applier) openSandboxes(c OpenSandboxes) error {
	sp, wt := a.s.worktree(a.s.ActiveWorktreeID)
	if wt == nil {
		return ValidationError{"no worktree is open"}
	}
	if c.SpaceID != "" && a.s.space(c.SpaceID) == nil {
		return NotFoundError{"space", c.SpaceID}
	}
	t := sandboxesTabOf(wt)
	if t == nil {
		a.addTab(a.s.homeOf(wt), Tab{ID: a.s.newID("tab"), Title: SandboxesTabTitle}, PaneSandboxes, "", "")
		t = sandboxesTabOf(wt)
		if c.SpaceID == "" {
			c.SpaceID = sp.ID
		}
	}
	if c.SpaceID != "" {
		t.only().ShowsSpace = c.SpaceID
	}
	a.setSelection(sp.ID, wt.ID, t.ID)
	return nil
}
