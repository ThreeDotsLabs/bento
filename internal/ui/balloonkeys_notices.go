package ui

import (
	"image"
	"strconv"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
)

func noticeStopID(id core.ID) string { return "notice:" + string(id) }

func noticeRank(fromNewest int) int { return balloonRankCorner + 100 - fromNewest }

func noticeDismiss(b *shipview.NoticeButtons) func() { return func() { b.Close.Click() } }

func numberDots(dots []asksheet.Item, from int) (rows int) {
	for i := range dots {
		if dots[i].Off || dots[i].Danger || from+rows > 9 {
			continue
		}
		dots[i].Number = strconv.Itoa(from + rows)
		rows++
	}
	return rows
}

func (u *UI) noticeLineKeys(gtx layout.Context, n core.Notice, b *shipview.NoticeButtons, r *asksheet.Result) {
	id := noticeStopID(n.ID)
	btns := make([]balloonBtn, 0, len(r.Next)+2)
	if len(r.Dots) > 0 {
		btns = append(btns, balloonBtn{id: "dots", word: balloonDotsWord, menu: b.Line.DotsMenu()})
	}
	main := ""
	for i, a := range r.Next {
		danger := false
		for _, act := range n.Actions {
			danger = danger || act.Label == a.ID && act.Danger
		}
		btns = append(btns, balloonBtn{id: "next:" + a.ID, word: a.Label, danger: danger, press: func() { b.Line.Click(false, i) }})
		if a.Primary {
			main = "next:" + a.ID
		}
	}
	if r.Undo {
		btns = append(btns, balloonBtn{id: "undo", word: "Undo", press: func() { b.Line.Click(true, 0) }})
		main = "undo"
	}
	l := u.balloonLookOf(gtx, id, b.Arr.At, btns)
	u.balloonKeys.cur = balloonStop{id: id, since: b.Arr.At, btns: btns, main: main, dismiss: noticeDismiss(b)}
	u.balloonKeys.look = l
	if !l.on {
		return
	}
	r.KeysFaint, r.LitOver = l.faint, true
	for i := range r.Next {
		bid := "next:" + r.Next[i].ID
		r.Next[i].Key = l.keyOf(btns, bid)
		if l.ring(bid) {
			r.Lit = r.Next[i].ID
		}
	}
	if r.Undo {
		r.UndoKey = l.keyOf(btns, "undo")
		if l.ring("undo") {
			r.Lit = "undo"
		}
	}
	if l.ring("dots") {
		r.Lit = "dots"
	}
	numberDots(r.Dots, l.dotsFrom)
}

func (u *UI) noticeSheetKeys(gtx layout.Context, n core.Notice, b *shipview.NoticeButtons, a *asksheet.Ask) {
	id := noticeStopID(n.ID)
	btns := make([]balloonBtn, 0, 5)
	if n.Kind == core.SuggestionKind && n.Open != nil {
		btns = append(btns, balloonBtn{id: "docs", word: n.OpenLabel, inWords: true, press: b.Open.Click})
	}
	if len(a.Dots) > 0 {
		btns = append(btns, balloonBtn{id: "dots", word: balloonDotsWord, menu: b.Sheet.DotsMenu()})
	}
	if a.No.Label != "" {
		btns = append(btns, balloonBtn{id: "no", word: a.No.Label, press: func() { b.Sheet.Click(asksheet.PressNo) }})
	}
	if a.Other.Label != "" && a.Other.Off == "" {
		btns = append(btns, balloonBtn{id: "other", word: a.Other.Label, press: func() { b.Sheet.Click(asksheet.PressOther) }})
	}
	if a.Yes.Label != "" && a.Yes.Off == "" {
		btns = append(btns, balloonBtn{id: "yes", word: a.Yes.Label, danger: a.Yes.Kind == kit.ButtonDanger, press: func() { b.Sheet.Click(asksheet.PressYes) }})
	}
	l := u.balloonLookOf(gtx, id, b.Arr.At, btns)
	u.balloonKeys.cur = balloonStop{id: id, since: b.Arr.At, btns: btns, main: "yes", dismiss: func() { b.Sheet.Click(asksheet.PressClose) }}
	u.balloonKeys.look = l
	if !l.on {
		return
	}
	a.Lit, a.LitOver = l.lit, true
	a.No.Chord, a.No.ChordFaint = l.keyOf(btns, "no"), l.faint
	a.Other.Chord, a.Other.ChordFaint = l.keyOf(btns, "other"), l.faint
	a.Yes.Chord, a.Yes.ChordFaint = l.keyOf(btns, "yes"), l.faint
	numberDots(a.Dots, l.dotsFrom)
}

func (u *UI) noticeBalloonKeys(gtx layout.Context, n core.Notice, b *shipview.NoticeButtons) {
	id := noticeStopID(n.ID)
	_, hasSpace := u.noticeSpace(n)
	running := n.Progress != nil && n.Progress.Running
	btns := make([]balloonBtn, 0, len(n.Actions)+4)
	link := func(bid string, c *widget.Clickable) {
		btns = append(btns, balloonBtn{id: bid, press: c.Click})
	}
	actions := func() {
		for i, a := range n.Actions {
			btns = append(btns, balloonBtn{id: "action:" + strconv.Itoa(i), word: a.Label, danger: a.Danger, press: b.Action(i).Click})
		}
	}
	if n.Progress != nil && n.Progress.Output != "" {
		link("output", &b.Output)
	}
	if n.Retry != nil {
		link("retry", &b.Retry)
	}
	if hasSpace || n.Kind == core.MarkdownSmartNoticeKind {
		link("settings", &b.Settings)
	}
	if n.Open != nil && !n.OpenInBody {
		link("open", &b.Open)
	}
	if n.ActionsFirst {
		actions()
	}
	if running && n.Progress.Cancel != nil {
		link("cancel", &b.Cancel)
	}
	if !n.ActionsFirst {
		actions()
	}
	main := ""
	for i, a := range n.Actions {
		if !a.Plain && !a.Quiet && main == "" {
			main = "action:" + strconv.Itoa(i)
		}
	}
	u.balloonKeys.cur = balloonStop{id: id, since: b.Arr.At, btns: btns, main: main, dismiss: noticeDismiss(b)}
	u.balloonKeys.look = u.balloonLookOf(gtx, id, b.Arr.At, btns)
}

const balloonDotsWord = "More"

func (u *UI) keyedLink(gtx layout.Context, bid, word string, link layout.Widget) layout.Dimensions {
	bk := &u.balloonKeys
	for i := range bk.cur.btns {
		if bk.cur.btns[i].id == bid {
			bk.cur.btns[i].word = strings.TrimLeft(word, "▸▾ ")
		}
	}
	return u.keyedLinkOf(gtx, bk.look, bk.cur.btns, bk.cur.id, bid, link)
}

func (u *UI) keyedButton(gtx layout.Context, c *widget.Clickable, bid, id, label string, kind kit.ButtonKind) layout.Dimensions {
	l := u.balloonKeys.look
	k := l.keyOf(u.balloonKeys.cur.btns, bid)
	content := u.ButtonLabel(kit.ButtonRegular, label)
	if k != "" {
		content = asksheet.ChordLabel(&u.Menus, asksheet.Button{Label: label, Kind: kind, Chord: k, ChordFaint: l.faint})
	}
	if kind == kit.ButtonDanger {
		u.dangerIDs = append(u.dangerIDs, id)
	}
	dims := u.ButtonWith(gtx, c, id, kind, kit.ButtonRegular, content)
	if l.ring(bid) {
		u.Ring(gtx, &u.balloonKeys.tag, image.Rectangle{Max: dims.Size}, kit.ButtonRadius(gtx))
		kit.LabelledBox(id+":lit", func(layout.Context) layout.Dimensions { return layout.Dimensions{Size: dims.Size} })(gtx)
	}
	return dims
}

func (u *UI) cornerHas(id string) bool {
	for _, n := range u.state.Notices {
		if id == noticeStopID(n.ID) {
			return true
		}
	}
	return false
}

func (u *UI) balloonChordAction() keymap.Action {
	if u.OverviewOpen() || u.Modal() != "" || u.balloonKeys.holds() {
		return ""
	}
	pane, term := u.keyboardPane()
	switch {
	case !term:
		return keymap.BalloonKeys
	case u.turnBarWouldTake(pane), u.askInFront(pane), u.balloonKeys.askJustLeft(pane, u.now, u.frameN):
		return ""
	}
	return keymap.PromptKeys
}
