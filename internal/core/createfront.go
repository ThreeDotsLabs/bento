package core

import (
	"slices"
	"time"
)

type CreateFront struct {
	Notice        ID
	SpaceID       ID
	Branch        string
	From, FromTab ID
}

type CreateStart struct {
	Agent   string
	Shell   bool
	Sandbox SandboxType
	RemEnv  ID
}

type FrontCreate struct{ Notice ID }

type PaneCreation struct {
	Steps []StartStep
	Began time.Time
	Task  string
}

type CarryCreate struct {
	PaneID   ID
	Creation PaneCreation
}

func (FrontCreate) isCommand() {}
func (CarryCreate) isCommand() {}

func (s *State) CreationInFront() (CreateFront, Notice, bool) {
	f := s.CreateFront
	if f == nil {
		return CreateFront{}, Notice{}, false
	}
	for _, n := range s.Notices {
		if n.ID == f.Notice {
			return *f, n, true
		}
	}
	return CreateFront{}, Notice{}, false
}

func (a *applier) applyCreateFront(cmd Command) error {
	switch c := cmd.(type) {
	case FrontCreate:
		i := slices.IndexFunc(a.s.Notices, func(n Notice) bool { return n.ID == c.Notice })
		if i < 0 {
			return NotFoundError{"notice", c.Notice}
		}
		n := a.s.Notices[i]
		if n.Kind != CreateKind || n.MoveOf != "" {
			return ValidationError{"that is no creation of a worktree"}
		}
		sp := a.s.space(n.SpaceID)
		if sp == nil {
			return NotFoundError{"space", n.SpaceID}
		}
		f := CreateFront{Notice: n.ID, SpaceID: sp.ID, Branch: n.Branch}
		if old := a.s.CreateFront; old != nil {
			f.From, f.FromTab = old.From, old.FromTab
		} else {
			t, _ := a.s.ActiveTab()
			f.From, f.FromTab = a.s.ActiveWorktreeID, t.ID
		}
		a.s.CreateFront = &f
		if o := &a.s.Overview; o.Open {
			o.Open = false
			a.emit(OverviewChanged{})
		}
		if a.s.ActiveSpaceID != sp.ID || a.s.ActiveWorktreeID != "" {
			a.s.ActiveSpaceID, a.s.ActiveWorktreeID = sp.ID, ""
			a.emit(SelectionChanged{SpaceID: sp.ID})
		}
		return nil
	case CarryCreate:
		p := a.s.pane(c.PaneID)
		if p == nil {
			return NotFoundError{"pane", c.PaneID}
		}
		cr := c.Creation
		cr.Steps = slices.Clone(cr.Steps)
		p.Creation = &cr
		a.emit(AgentStartChanged{c.PaneID})
		return nil
	}
	return ErrUnknownCommand
}

func (a *applier) settleCreateFront() {
	f := a.s.CreateFront
	if f == nil {
		return
	}
	if a.s.ActiveWorktreeID != "" || a.s.ActiveSpaceID != f.SpaceID {
		a.s.CreateFront = nil
		return
	}
	if !slices.ContainsFunc(a.s.Notices, func(n Notice) bool { return n.ID == f.Notice }) {
		a.leaveCreate()
	}
}

func (a *applier) leaveCreate() bool {
	f := a.s.CreateFront
	if f == nil {
		return false
	}
	a.s.CreateFront = nil
	sp, wt := a.s.worktree(f.From)
	if wt == nil {
		return false
	}
	tab := wt.ActiveTabID
	if slices.ContainsFunc(wt.Tabs, func(t Tab) bool { return t.ID == f.FromTab }) {
		tab = f.FromTab
	}
	a.selectPlace(sp.ID, wt.ID, tab, false)
	return true
}
