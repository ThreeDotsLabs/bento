package windowview

import (
	"fmt"

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
)

func shellCardWhere(s *OvShown) string {
	e := s.pane.Ended
	shell := e.Shell
	if shell == "" {
		shell = "Run"
	}
	wt := ""
	if s.wt != nil {
		wt = s.wt.DisplayName()
	}
	return e.RanWords() + " · " + wt + " · " + shell
}

func (d *ovDeckView) shellDone(u *WindowView, v *OverviewView, id core.ID) {
	_, _, p, ok := u.State().Pane(id)
	if !ok || !p.Ended.Mark() {
		return
	}
	u.CountUse(func(c *reportpb.Usage) { c.Overview.CardMarkedDone++ })
	v.Undo.push(u, fmt.Sprintf("Done on %q", p.Ended.Line), core.RestoreShellEnds{Ends: []core.PaneEnd{{PaneID: id, End: *p.Ended}}}, core.RestoreDeck{Deck: u.State().Overview.Deck})
	u.notePlaceDid(id, "Done")
	if id == u.State().InFront() {
		d.expectNext(u, v, id)
		u.Sink().Push(core.DeckDone{PaneID: id})
		return
	}
	u.Sink().Push(core.ShellEndHandled{PaneID: id})
}

func (d *ovDeckView) shellAgain(u *WindowView, v *OverviewView, id core.ID) {
	if id == u.State().InFront() {
		d.expectNext(u, v, id)
		u.Sink().Push(core.DeckLeave{PaneID: id})
	}
	u.Sink().Push(core.ShellRunAgain{PaneID: id})
}

func (d *ovDeckView) extraShell(u *WindowView, v *OverviewView, id core.ID, turn core.Turn) {
	if _, ok := v.ShownOf(id); ok {
		return
	}
	s := OvShown{It: OvItem{PaneID: id, Turn: turn}}
	if !u.OvResolve(&s) || s.Agent != nil || s.pane.Kind != core.PaneShell && s.pane.Kind != core.PaneRun {
		return
	}
	d.extra = append(d.extra, s)
}
