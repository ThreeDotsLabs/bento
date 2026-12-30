package core

import (
	"fmt"
	"slices"
)

type Overview struct {
	Open         bool              `json:"open,omitempty"`
	Opened       bool              `json:"opened,omitempty"`
	New          bool              `json:"new,omitempty"`
	Hidden       []ID              `json:"hidden,omitempty"`
	HiddenSpaces []ID              `json:"hiddenSpaces,omitempty"`
	LegacySpace  ID                `json:"space,omitempty"`
	Shells       bool              `json:"shells,omitempty"`
	Deck         OverviewDeck      `json:"deck,omitzero"`
	Columns      []OverviewColumn  `json:"columns,omitempty"`
	Digits       []OverviewDigit   `json:"digits,omitempty"`
	Zoom         int               `json:"zoom,omitempty"`
	Fit          bool              `json:"fit,omitempty"`
	Selected     ID                `json:"selected,omitempty"`
	Balloons     []OverviewBalloon `json:"balloons,omitempty"`
	Grids        []OverviewGrid    `json:"grids,omitempty"`
	Joined       []ID              `json:"-"`
	Folded       ID                `json:"-"`
	File         string            `json:"file,omitempty"`
}

func (o Overview) IsZero() bool {
	return !o.Open && !o.Opened && o.File == "" && len(o.Hidden) == 0 && len(o.HiddenSpaces) == 0 && o.LegacySpace == "" && !o.Shells && o.Deck.IsZero() && len(o.Columns) == 0 && len(o.Digits) == 0 &&
		o.Zoom == 0 && !o.Fit && o.Selected == "" && len(o.Balloons) == 0 && len(o.Grids) == 0
}

type (
	SetOverviewOpen struct{ Open, Away bool }
	HideInOverview  struct {
		PaneIDs []ID
		Show    bool
	}
	SetOverviewSpace        struct{ SpaceID ID }
	SetOverviewHiddenSpaces struct{ IDs []ID }
	SetOverviewShells       struct{ Show bool }
)

func (SetOverviewOpen) isCommand()         {}
func (HideInOverview) isCommand()          {}
func (SetOverviewSpace) isCommand()        {}
func (SetOverviewHiddenSpaces) isCommand() {}
func (SetOverviewShells) isCommand()       {}

func (a *applier) applyOverview(cmd Command) error {
	o := &a.s.Overview
	switch c := cmd.(type) {
	case SetOverviewOpen:
		inside, closing, opening := a.s.InFront(), o.Open && !c.Open, !o.Open && c.Open
		if inside == "" {
			inside = o.Folded
		}
		if opening || closing {
			o.Folded = ""
		}
		if opening && !o.EverOpened() {
			o.New = true
		}
		o.Open, o.Opened = c.Open, o.Opened || c.Open
		a.emit(OverviewChanged{})
		if opening {
			a.openDeck()
		}
		if closing && !c.Away {
			a.landFromOverview(inside)
		}
		return nil
	case HideInOverview:
		kept := o.Hidden[:0:0]
		for _, id := range o.Hidden {
			if a.s.pane(id) != nil && !(c.Show && slices.Contains(c.PaneIDs, id)) {
				kept = append(kept, id)
			}
		}
		if !c.Show {
			for _, id := range c.PaneIDs {
				if a.s.pane(id) == nil {
					return NotFoundError{"pane", id}
				}
				if !slices.Contains(kept, id) {
					kept = append(kept, id)
				}
			}
		}
		o.Hidden = kept
		a.emit(SettingsChanged{})
		return nil
	case SetOverviewSpace:
		var hide []ID
		if c.SpaceID != "" {
			if _, ok := a.s.Space(c.SpaceID); !ok {
				return NotFoundError{"space", c.SpaceID}
			}
			for i := range a.s.Spaces {
				sp := &a.s.Spaces[i]
				if sp.ID != c.SpaceID {
					hide = append(hide, sp.ID)
				}
			}
		}
		a.setHiddenSpaces(hide)
		return nil
	case SetOverviewHiddenSpaces:
		hide := make([]ID, 0, len(c.IDs))
		for _, id := range c.IDs {
			if _, ok := a.s.Space(id); !ok {
				return NotFoundError{"space", id}
			}
			if !slices.Contains(hide, id) {
				hide = append(hide, id)
			}
		}
		if len(a.s.Spaces) > 0 && len(hide) == len(a.s.Spaces) {
			return fmt.Errorf("one space stays on the Overview: %d of %d spaces would be hidden", len(hide), len(a.s.Spaces))
		}
		a.setHiddenSpaces(hide)
		return nil
	case SetOverviewShells:
		o.Shells = c.Show
		a.emit(SettingsChanged{})
		return nil
	}
	return ErrUnknownCommand
}

func (s *State) inFront(id ID) bool {
	if id == CallerConcierge {
		_, ok := s.CardOf(CallerConcierge)
		return ok || slices.ContainsFunc(s.MCP.GitHubReads, func(r GitHubRead) bool { return r.Caller == CallerConcierge })
	}
	return s.pane(id) != nil
}

func (a *applier) settleOverview() {
	o := &a.s.Overview
	a.s.settleHiddenSpaces()
	a.settleDeck()
	a.settleBoard()
	if a.s.InFront() != "" {
		o.Folded = ""
	}
	a.noteOverviewNav()
}

type OverviewChanged struct{}

func (OverviewChanged) isEvent() {}

func (a *applier) landFromOverview(inside ID) {
	if inside != "" {
		if sp, wt, t := a.s.tabOfPane(inside); t != nil {
			a.setSelection(sp.ID, wt.ID, t.ID)
			if len(t.Panes) > 1 && a.focusPane(t, inside) {
				a.emit(LayoutChanged{t.ID})
				a.retitle(t)
			}
			return
		}
	}
	if tab, ok := a.s.ActiveTab(); ok {
		a.noteNav(tab.ID, false)
	}
}

func (s *State) visibleTab() ID {
	if s.WindowAway {
		return ""
	}
	return s.ShownTab()
}

func (s *State) ShownTab() ID {
	if s.Overview.Open {
		front := s.InFront()
		if front == "" {
			return ""
		}
		tab, _ := s.TabOfPane(front)
		return tab.ID
	}
	if _, wt := s.worktree(s.ActiveWorktreeID); wt != nil {
		return wt.ActiveTabID
	}
	return ""
}

func (a *applier) setHiddenSpaces(hide []ID) {
	o := &a.s.Overview
	slices.SortFunc(hide, func(x, y ID) int { return a.s.spaceIndex(x) - a.s.spaceIndex(y) })
	if !slices.Equal(o.HiddenSpaces, hide) {
		o.Folded = ""
	}
	o.HiddenSpaces = hide
	if len(hide) == 0 {
		o.HiddenSpaces = nil
	}
	a.leaveHiddenSpaces()
	a.emit(SettingsChanged{})
}

func (a *applier) leaveHiddenSpaces() {
	d := &a.s.Overview.Deck
	hidden := func(id ID) bool {
		sp, _, t := a.s.tabOfPane(id)
		return t != nil && !a.s.Overview.ShowsSpace(sp.ID)
	}
	if slices.ContainsFunc(d.Behind, hidden) {
		d.Behind = slices.DeleteFunc(slices.Clone(d.Behind), hidden)
	}
	if d.Front == "" || !hidden(d.Front) {
		return
	}
	if d.Up {
		a.deckAfter(d.Front)
		d.Behind = slices.DeleteFunc(slices.Clone(d.Behind), hidden)
		return
	}
	d.Front = ""
}

func (s *State) settleHiddenSpaces() {
	o := &s.Overview
	o.HiddenSpaces = slices.DeleteFunc(o.HiddenSpaces, func(id ID) bool { return s.spaceIndex(id) < 0 })
	if len(o.HiddenSpaces) == 0 || len(o.HiddenSpaces) >= len(s.Spaces) {
		o.HiddenSpaces = nil
	}
}

func (s *State) spaceIndex(id ID) int {
	return slices.IndexFunc(s.Spaces, func(sp Space) bool { return sp.ID == id })
}

func (o Overview) ShowsSpace(id ID) bool { return !slices.Contains(o.HiddenSpaces, id) }

func (s *State) MigrateOverviewSpace() {
	o := &s.Overview
	if o.LegacySpace == "" {
		return
	}
	if s.spaceIndex(o.LegacySpace) >= 0 {
		o.HiddenSpaces = nil
		for i := range s.Spaces {
			sp := &s.Spaces[i]
			if sp.ID != o.LegacySpace {
				o.HiddenSpaces = append(o.HiddenSpaces, sp.ID)
			}
		}
	}
	o.LegacySpace = ""
	s.settleHiddenSpaces()
}
