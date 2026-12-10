package core

import (
	"fmt"
	"slices"
	"strings"
)

const TerminalHome ID = "terminal"

const TerminalName = "Terminal"

func (s *State) terminalReopenLine() string {
	return s.KeyOf(KeyTerminalWindow) + " opens it again with a new shell in ~"
}

const TerminalWindowKey = "terminal"

var terminalKinds = []PaneKind{PaneShell}

type TerminalWindow struct {
	TabStrip
	Reveal int `json:"-"`
}

type ShowTerminalTab struct{ ID ID }

func (ShowTerminalTab) isCommand() {}

func (a *applier) showTerminalTab(c ShowTerminalTab) error {
	h, t := a.s.tabHome(c.ID)
	if t == nil || !h.IsWindow() {
		return NotFoundError{"tab of the Terminal window", c.ID}
	}
	a.selectTabIn(h, t.ID)
	a.s.Terminal.Reveal++
	return nil
}

func (w TerminalWindow) IsZero() bool { return len(w.Tabs) == 0 && w.ActiveTabID == "" }

type TabHome struct {
	Space    *Space
	Worktree *Worktree
	Strip    *TabStrip
}

func (h TabHome) IsWindow() bool { return h.Strip != nil && h.Worktree == nil }

func (h TabHome) ID() ID {
	if h.Worktree == nil {
		return TerminalHome
	}
	return h.Worktree.ID
}

func (h TabHome) SpaceID() ID {
	if h.Space == nil {
		return ""
	}
	return h.Space.ID
}

func (h TabHome) DisplayName() string {
	if h.Worktree == nil {
		return TerminalName
	}
	return h.Worktree.DisplayName()
}

func (s *State) terminalHome() TabHome { return TabHome{Strip: &s.Terminal.TabStrip} }

func (s *State) homeOf(wt *Worktree) TabHome {
	sp, _ := s.worktree(wt.ID)
	return TabHome{Space: sp, Worktree: wt, Strip: &wt.TabStrip}
}

func (s *State) homeByID(id ID) (TabHome, bool) {
	if id == TerminalHome {
		return s.terminalHome(), true
	}
	sp, wt := s.worktree(id)
	if wt == nil {
		return TabHome{}, false
	}
	return TabHome{Space: sp, Worktree: wt, Strip: &wt.TabStrip}, true
}

func (s *State) tabHome(id ID) (TabHome, *Tab) {
	if sp, wt, t := s.tab(id); t != nil {
		return TabHome{Space: sp, Worktree: wt, Strip: &wt.TabStrip}, t
	}
	w := &s.Terminal.TabStrip
	for i := range w.Tabs {
		if w.Tabs[i].ID == id {
			return s.terminalHome(), &w.Tabs[i]
		}
	}
	return TabHome{}, nil
}

func (s *State) paneHome(id ID) (TabHome, *Tab) {
	if sp, wt, t := s.tabOfPane(id); t != nil {
		return TabHome{Space: sp, Worktree: wt, Strip: &wt.TabStrip}, t
	}
	if t := s.terminalTabOfPane(id); t != nil {
		return s.terminalHome(), t
	}
	return TabHome{}, nil
}

func (s *State) terminalTabOfPane(id ID) *Tab {
	w := &s.Terminal.TabStrip
	for i := range w.Tabs {
		for p := range w.Tabs[i].Panes {
			if w.Tabs[i].Panes[p].ID == id {
				return &w.Tabs[i]
			}
		}
	}
	return nil
}

func (s *State) TabHomeOf(tabID ID) (TabHome, *Tab, bool) {
	h, t := s.tabHome(tabID)
	return h, t, t != nil
}

func (s *State) PaneHome(id ID) (TabHome, *Tab, *Pane, bool) {
	h, t := s.paneHome(id)
	if t == nil {
		return TabHome{}, nil, nil, false
	}
	return h, t, t.pane(id), true
}

func (s *State) InTerminalWindow(paneID ID) bool {
	return s.terminalTabOfPane(paneID) != nil
}

func (s *State) TerminalTabActive() (Tab, bool) {
	w := &s.Terminal.TabStrip
	for i := range w.Tabs {
		if w.Tabs[i].ID == w.ActiveTabID {
			return w.Tabs[i], true
		}
	}
	return Tab{}, false
}

func (s *State) EachTerminalPane(f func(t *Tab, p *Pane)) {
	w := &s.Terminal.TabStrip
	for i := range w.Tabs {
		for p := range w.Tabs[i].Panes {
			f(&w.Tabs[i], &w.Tabs[i].Panes[p])
		}
	}
}

func (a *applier) newTerminalTab(c NewTab) error {
	kind := c.Kind
	if kind == "" {
		kind = PaneShell
	}
	switch {
	case !slices.Contains(terminalKinds, kind):
		return ValidationError{fmt.Sprintf("the Terminal window holds shells only, not a %s tab", kind)}
	case c.InSandbox:
		return ValidationError{"the Terminal window's shells run on your Mac, as you: never in a sandbox"}
	case c.Sandbox != nil, strings.TrimSpace(c.Agent) != "", strings.TrimSpace(c.Prompt) != "", c.Effort != "", c.Model != "",
		c.Budget > 0, c.Unlimited, c.FromOutbox != "":
		return ValidationError{"the Terminal window holds shells only: no agent, so no sandbox, prompt, effort, model or budget"}
	}
	h := a.s.terminalHome()
	a.openTab(h, c.Title, PaneShell, c.Command, c.Background)
	a.setNewPaneCwd(h, c.Dir)
	return nil
}

func (s *State) TerminalShown() bool {
	return slices.Contains(s.OpenToolWindows, TerminalWindowKey)
}
