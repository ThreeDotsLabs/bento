package ui

import (
	"fmt"
	"slices"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const remEnvGroupRows = 5

type remEnvGroupRow struct {
	tick, retry, output, update, remind, stopWait widget.Clickable
	remindMenu                                    menus.Menu
	outputOpen                                    bool
}

type remEnvGroupState struct {
	rows map[core.ID]*remEnvGroupRow
	more map[core.RemEnvGroupKind]*widget.Clickable
	all  map[core.RemEnvGroupKind]bool
	now  []core.RemEnvUpdateGroup
}

func (s *remEnvGroupState) row(id core.ID) *remEnvGroupRow {
	if s.rows == nil {
		s.rows = map[core.ID]*remEnvGroupRow{}
	}
	r, ok := s.rows[id]
	if !ok {
		r = &remEnvGroupRow{}
		s.rows[id] = r
	}
	return r
}

func (s *remEnvGroupState) moreOf(k core.RemEnvGroupKind) *widget.Clickable {
	if s.more == nil {
		s.more = map[core.RemEnvGroupKind]*widget.Clickable{}
	}
	c, ok := s.more[k]
	if !ok {
		c = &widget.Clickable{}
		s.more[k] = c
	}
	return c
}

func (s *remEnvGroupState) forget(has func(core.ID) bool) {
	for id := range s.rows {
		if !has(id) {
			delete(s.rows, id)
		}
	}
}

func (u *UI) remEnvGroupOf(id core.ID) (core.RemEnvUpdateGroup, bool) {
	for _, g := range u.remEnvGroups.now {
		for _, n := range g.Notices {
			if n.ID == id {
				return g, true
			}
		}
	}
	return core.RemEnvUpdateGroup{}, false
}

func (u *UI) remEnvGroupAnchor(g core.RemEnvUpdateGroup) core.Notice {
	for _, n := range u.state.Notices {
		for _, m := range g.Notices {
			if m.ID == n.ID {
				return n
			}
		}
	}
	return g.Notices[0]
}

func (u *UI) remEnvGroupSheet(gtx layout.Context, g core.RemEnvUpdateGroup, anchor core.Notice, b *shipview.NoticeButtons) layout.Dimensions {
	a := u.remEnvGroupAsk(g, anchor)
	u.noticeSheetKeys(gtx, anchor, b, &a)
	guarded := b.Guarded(&u.ShipView, gtx, anchor)
	u.remEnvGroupRowPresses(gtx, g)
	dims, press := b.Sheet.Layout(u.MenusOf(), gtx, &a)
	if guarded {
		return dims
	}
	if g.Kind == core.GroupRuns {
		u.remEnvRunsPress(g, press)
		return dims
	}
	ids := g.IDs()
	if press.Kind == asksheet.PressYes || press.Kind == asksheet.PressOther {
		for _, n := range g.Notices {
			if !n.Unticked && u.offerOff(n) != "" {
				u.sink.Push(core.TickNotice{ID: n.ID, Ticked: false})
			}
		}
	}
	switch press.Kind {
	case asksheet.PressYes:
		if g.Kind == core.GroupOffersEnds {
			u.askUpdateRemEnvsNow(g)
			return dims
		}
		u.sink.Push(core.AnswerRemEnvOffers{IDs: ids, Update: true})
	case asksheet.PressOther:
		u.sink.Push(core.AnswerRemEnvOffers{IDs: ids, WhenIdle: true})
	case asksheet.PressNo, asksheet.PressClose:
		u.sink.Push(core.AnswerRemEnvOffers{IDs: ids, Later: core.RemindTomorrow})
	case asksheet.PressLater:
		if w := remindWhenOf(press.ID); w != 0 {
			u.sink.Push(core.AnswerRemEnvOffers{IDs: ids, Later: w})
		}
	}
	return dims
}

func (u *UI) remEnvGroupAsk(g core.RemEnvUpdateGroup, anchor core.Notice) asksheet.Ask {
	a := asksheet.Ask{ID: "notice:" + string(anchor.ID), Title: core.RemEnvGroupTitle(g), Close: true}
	if g.Kind == core.GroupOffersKeep {
		a.Fact = core.RemEnvKeepWorking(len(g.Notices))
	}
	shown := g.Notices
	more := 0
	if !u.remEnvGroups.all[g.Kind] && len(shown) > remEnvGroupRows {
		more = len(shown) - remEnvGroupRows
		shown = shown[:remEnvGroupRows]
	}
	for _, n := range shown {
		if g.Kind == core.GroupRuns {
			a.Rows = append(a.Rows, u.remEnvRunRow(a.ID, n))
			continue
		}
		a.Rows = append(a.Rows, u.remEnvOfferRow(a.ID, n))
	}
	if more > 0 {
		a.Rows = append(a.Rows, asksheet.Row{ID: "more", Value: fmt.Sprintf("%d more", more), Click: u.remEnvGroups.moreOf(g.Kind)})
	}
	if g.Kind == core.GroupRuns {
		return a
	}
	ticked := 0
	for _, n := range g.Notices {
		if !n.Unticked && u.offerOff(n) == "" {
			ticked++
		}
	}
	a.Yes = asksheet.Button{Label: core.UpdateServersLabel(g.Kind, ticked), Kind: kit.ButtonPrimary}
	if ticked == 0 {
		a.Yes.Off = "Tick a server to update it"
	}
	if g.Kind == core.GroupOffersEnds {
		a.Other = asksheet.Button{Label: "When Idle", Off: a.Yes.Off}
	}
	a.No = asksheet.Button{Label: core.NotNowLabel}
	a.Later, a.LaterItems = remindButton()
	return a
}

func (u *UI) remEnvOfferRow(ask string, n core.Notice) asksheet.Row {
	r := u.remEnvGroups.row(n.ID)
	row := asksheet.Row{ID: "server:" + n.RemEnvName, Value: n.RemEnvName, Mono: true, Sub: n.RemEnvLine,
		Check: asksheet.Check{Click: &r.tick, On: !n.Unticked}, Faint: n.Unticked}
	if why := u.offerOff(n); why != "" {
		row.Check, row.Tick, row.TickGreyed, row.Faint = asksheet.Check{}, &widget.Bool{}, why, true
		row.Sub = why + "."
	}
	if n.Ends != "" {
		ends, id := n.Ends, row.ID
		row.Below = func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeNote, theme.Batch, ends)
			l.MaxLines = 0
			return u.Area(ask+":row:"+id+":ends", l.Layout)(gtx)
		}
	}
	return row
}

func (u *UI) remEnvGroupRowPresses(gtx layout.Context, g core.RemEnvUpdateGroup) {
	if u.remEnvGroups.moreOf(g.Kind).Clicked(gtx) {
		if u.remEnvGroups.all == nil {
			u.remEnvGroups.all = map[core.RemEnvGroupKind]bool{}
		}
		u.remEnvGroups.all[g.Kind] = true
	}
	if g.Kind == core.GroupRuns {
		u.remEnvRunRowPresses(gtx, g)
		return
	}
	for _, n := range g.Notices {
		if u.remEnvGroups.row(n.ID).tick.Clicked(gtx) && u.offerOff(n) == "" {
			u.sink.Push(core.TickNotice{ID: n.ID, Ticked: n.Unticked})
		}
	}
}

func (u *UI) askUpdateRemEnvsNow(g core.RemEnvUpdateGroup) {
	var lines []string
	for _, n := range g.Ticked() {
		if u.offerOff(n) != "" {
			continue
		}
		lines = append(lines, n.RemEnvName+": "+n.Ends)
	}
	if len(lines) == 0 {
		return
	}
	u.OpenConfirm(uiview.ConfirmSpec{
		Title:   fmt.Sprintf("Update %s now?", serversWords(len(lines))),
		Message: strings.Join(lines, "\n"),
		Action:  "Update Now",
		Cmd:     core.AnswerRemEnvOffers{IDs: g.IDs(), Update: true},
		Plain:   true,
	})
}

func serversWords(n int) string {
	if n == 1 {
		return "1 server"
	}
	return fmt.Sprintf("%d servers", n)
}

func (u *UI) remEnvsDue() []core.RemEnv {
	var due []core.RemEnv
	for _, h := range u.state.Settings.RemEnvs {
		if u.remEnvUpdateDue(h) {
			due = append(due, h)
		}
	}
	return due
}

func remEnvNames(hs []core.RemEnv) string {
	var names []string
	for i, h := range hs {
		if i == 3 {
			names = append(names, fmt.Sprintf("%d more", len(hs)-3))
			break
		}
		names = append(names, h.Name)
	}
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

func (u *UI) offerRemEnvUpdates() {
	for _, h := range u.remEnvsDue() {
		up := u.remEnvUpdate(h)
		if c := u.remEnvSrc.RemEnvCarried(h.Facts.Arch); c.Revision == h.Revision {
			up.OtherBuild = c.SHA256
		}
		if slices.ContainsFunc(u.state.Notices, func(n core.Notice) bool {
			return n.Kind == core.RemEnvUpdateOfferKind && n.RemEnvID == h.ID
		}) {
			continue
		}
		u.sink.Push(core.AddNotice{Notice: core.RemEnvUpdateNotice(h, up)})
	}
}
