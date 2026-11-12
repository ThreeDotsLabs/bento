package ui

import (
	"fmt"
	"image"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

func shellCardWhere(s *ovShown) string {
	e := s.pane.Ended
	shell := e.Shell
	if shell == "" {
		shell = "Run"
	}
	wt := ""
	if s.wt != nil {
		wt = s.wt.DisplayName()
	}
	return "ran " + shortDuration(e.Ran()) + " · " + wt + " · " + shell
}

func (v *overviewView) cardPlace(u *UI, id core.ID) image.Rectangle {
	if r := v.tileRectOf(id); !r.Empty() {
		return r
	}
	_, _, p, ok := u.state.Pane(id)
	if !ok || p.Kind != core.PaneShell && p.Kind != core.PaneRun {
		return image.Rectangle{}
	}
	return v.shellsChip
}

func (d *ovDeckView) shellDone(u *UI, v *overviewView, id core.ID) {
	_, _, p, ok := u.state.Pane(id)
	if !ok || !p.Ended.Mark() {
		return
	}
	v.undo.push(u, fmt.Sprintf("Done on %q", p.Ended.Line), core.RestoreShellEnds{Ends: []core.PaneEnd{{PaneID: id, End: *p.Ended}}}, core.RestoreDeck{Deck: u.state.Overview.Deck})
	u.notePlaceDid(id, "Done")
	if id == u.state.InFront() {
		v.motion.fly(id, d.cardR, v.cardPlace(u, id), ovLeaveFor, false, u.now)
		d.expectNext(u, v, id)
		u.sink.Push(core.DeckDone{PaneID: id})
		return
	}
	u.sink.Push(core.ShellEndHandled{PaneID: id})
}

func (d *ovDeckView) shellAgain(u *UI, v *overviewView, id core.ID) {
	if id == u.state.InFront() {
		v.motion.fly(id, d.cardR, v.cardPlace(u, id), ovLeaveFor, false, u.now)
		d.expectNext(u, v, id)
		u.sink.Push(core.DeckLeave{PaneID: id})
	}
	u.sink.Push(core.ShellRunAgain{PaneID: id})
}

func (d *ovDeckView) extraShell(u *UI, v *overviewView, id core.ID, turn core.Turn) {
	if _, ok := v.shownOf(id); ok {
		return
	}
	s := ovShown{it: ovItem{PaneID: id, Turn: turn}}
	if !u.ovResolve(&s) || s.agent != nil || s.pane.Kind != core.PaneShell && s.pane.Kind != core.PaneRun {
		return
	}
	d.extra = append(d.extra, s)
}
