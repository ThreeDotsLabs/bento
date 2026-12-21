package core

import (
	"slices"
	"time"
)

type PastBento struct {
	Program    string
	Line       string
	At         time.Time
	Dir        string
	Shell      string
	PID        int
	Cause      PastBentoCause
	Adding     bool
	AddedLine  int
	AddErr     string
	CanRestart bool
	Restarting bool
	RestartErr string
}

type PastBentoKind string

const (
	PastBentoUnknown  PastBentoKind = ""
	PastBentoPath     PastBentoKind = "path"
	PastBentoAlias    PastBentoKind = "alias"
	PastBentoFullPath PastBentoKind = "full-path"
)

type PastBentoCause struct {
	Kind       PastBentoKind
	File       string
	Line       int
	Text       string
	Dir        string
	Program    string
	Looked     []string
	FixFile    string
	FixLine    int
	FixText    string
	FixPresent bool
}

func (b PastBento) Fixable() bool {
	return b.Cause.FixFile != "" && !b.Cause.FixPresent && b.AddedLine == 0
}

type ShowPastBento struct {
	PaneID ID
	Bar    PastBento
}

type DismissPastBento struct{ PaneID ID }

type AddPastBentoLine struct{ PaneID ID }

type PastBentoLineAdded struct {
	PaneID ID
	Line   int
	Err    string
}

type RestartPastBento struct{ PaneID ID }

type PastBentoRestarted struct {
	PaneID    ID
	SessionID string
	AgentDir  string
	Kind      AgentKind
	Err       string
}

func (ShowPastBento) isCommand()      {}
func (DismissPastBento) isCommand()   {}
func (AddPastBentoLine) isCommand()   {}
func (PastBentoLineAdded) isCommand() {}
func (RestartPastBento) isCommand()   {}
func (PastBentoRestarted) isCommand() {}

type PastBentoAddRequested struct{ PaneID ID }

type PastBentoRestartRequested struct {
	PaneID ID
	Bar    PastBento
}

func (PastBentoAddRequested) isEvent()     {}
func (PastBentoRestartRequested) isEvent() {}

func (a *applier) applyPastBento(cmd Command) error {
	switch c := cmd.(type) {
	case ShowPastBento:
		p := a.s.pane(c.PaneID)
		if p == nil || p.Kind != PaneShell || p.PastBento != nil {
			return nil
		}
		if c.Bar.PID == 0 && (p.Cmd == nil || !p.Cmd.At.Equal(c.Bar.At)) {
			return nil
		}
		bar := c.Bar
		bar.Cause.Looked = slices.Clone(bar.Cause.Looked)
		p.PastBento = &bar
		a.emit(PaneChanged{c.PaneID})
		return nil
	case DismissPastBento:
		p := a.s.pane(c.PaneID)
		if p == nil || p.PastBento == nil {
			return nil
		}
		p.PastBento = nil
		a.emit(PaneChanged{c.PaneID})
		return nil
	case AddPastBentoLine:
		p := a.s.pane(c.PaneID)
		if p == nil || p.PastBento == nil {
			return NotFoundError{"bar", c.PaneID}
		}
		if !p.PastBento.Fixable() || p.PastBento.Adding {
			return nil
		}
		bar := *p.PastBento
		bar.Adding, bar.AddErr = true, ""
		p.PastBento = &bar
		a.emit(PaneChanged{c.PaneID})
		a.emit(PastBentoAddRequested{PaneID: c.PaneID})
		return nil
	case PastBentoLineAdded:
		p := a.s.pane(c.PaneID)
		if p == nil || p.PastBento == nil {
			return nil
		}
		bar := *p.PastBento
		bar.Adding = false
		if c.Err != "" {
			bar.AddErr = c.Err
		} else {
			bar.AddedLine = c.Line
		}
		p.PastBento = &bar
		a.emit(PaneChanged{c.PaneID})
		return nil
	case RestartPastBento:
		p := a.s.pane(c.PaneID)
		if p == nil || p.PastBento == nil {
			return NotFoundError{"bar", c.PaneID}
		}
		if !p.PastBento.CanRestart || p.PastBento.Restarting {
			return nil
		}
		bar := *p.PastBento
		bar.Restarting, bar.RestartErr = true, ""
		p.PastBento = &bar
		a.emit(PaneChanged{c.PaneID})
		a.emit(PastBentoRestartRequested{PaneID: c.PaneID, Bar: bar})
		return nil
	case PastBentoRestarted:
		return a.pastBentoRestarted(c)
	}
	return ErrUnknownCommand
}

func (a *applier) pastBentoRestarted(c PastBentoRestarted) error {
	p := a.s.pane(c.PaneID)
	if c.Err != "" {
		if p != nil && p.PastBento != nil {
			bar := *p.PastBento
			bar.Restarting, bar.RestartErr = false, c.Err
			p.PastBento = &bar
			a.emit(PaneChanged{c.PaneID})
		}
		return nil
	}
	sp, w, _, ok := a.s.Pane(c.PaneID)
	if !ok {
		return NotFoundError{"pane", c.PaneID}
	}
	_, wt := a.s.worktree(w.ID)
	if wt == nil || wt.Removing {
		return NotFoundError{"worktree", w.ID}
	}
	if p.PastBento != nil {
		p.PastBento = nil
		a.emit(PaneChanged{c.PaneID})
	}
	index := len(wt.Tabs)
	for i := range wt.Tabs {
		if slices.ContainsFunc(wt.Tabs[i].Panes, func(x Pane) bool { return x.ID == c.PaneID }) {
			index = i + 1
		}
	}
	title := a.s.newAgentName(a.s.homeOf(wt).Space, "")
	tab := Tab{ID: a.s.newID("tab"), Title: title}
	a.insertTab(a.s.homeOf(wt), tab, PaneAgent, "", c.SessionID, "", index, nil)
	if c.AgentDir != "" {
		wt.Tabs[index].only().AgentDir = c.AgentDir
	}
	if c.Kind != "" {
		if err := a.setAgentName(SetAgentName{AgentID: wt.Tabs[index].only().AgentID, Name: c.Kind.Name()}); err != nil {
			return err
		}
	}
	a.setSelection(sp.ID, wt.ID, tab.ID)
	return nil
}
