package core

import "slices"

type Overview struct {
	Open     bool              `json:"-"`
	Hidden   []ID              `json:"hidden,omitempty"`
	Space    ID                `json:"space,omitempty"`
	Shells   bool              `json:"shells,omitempty"`
	Deck     OverviewDeck      `json:"deck,omitzero"`
	Columns  []OverviewColumn  `json:"columns,omitempty"`
	Digits   []OverviewDigit   `json:"digits,omitempty"`
	Zoom     int               `json:"zoom,omitempty"`
	Fit      bool              `json:"fit,omitempty"`
	Selected ID                `json:"selected,omitempty"`
	Balloons []OverviewBalloon `json:"balloons,omitempty"`
	Grids    []OverviewGrid    `json:"grids,omitempty"`
	Joined   []ID              `json:"-"`
	Folded   ID                `json:"-"`
	File     string            `json:"-"`
}

func (o Overview) IsZero() bool {
	return len(o.Hidden) == 0 && o.Space == "" && !o.Shells && o.Deck.IsZero() && len(o.Columns) == 0 && len(o.Digits) == 0 &&
		o.Zoom == 0 && !o.Fit && o.Selected == "" && len(o.Balloons) == 0 && len(o.Grids) == 0
}

type (
	SetOverviewOpen struct{ Open, Away bool }
	HideInOverview  struct {
		PaneIDs []ID
		Show    bool
	}
	SetOverviewSpace  struct{ SpaceID ID }
	SetOverviewShells struct{ Show bool }
)

func (SetOverviewOpen) isCommand()   {}
func (HideInOverview) isCommand()    {}
func (SetOverviewSpace) isCommand()  {}
func (SetOverviewShells) isCommand() {}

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
		o.Open = c.Open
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
		if c.SpaceID != "" {
			if _, ok := a.s.Space(c.SpaceID); !ok {
				return NotFoundError{"space", c.SpaceID}
			}
		}
		if o.Space != c.SpaceID {
			o.Folded = ""
		}
		o.Space = c.SpaceID
		a.emit(SettingsChanged{})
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
	if o.Space != "" {
		if _, ok := a.s.Space(o.Space); !ok {
			o.Space = ""
		}
	}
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
