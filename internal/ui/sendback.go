package ui

import (
	"image"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func sendBackLabel(callee string) string { return "Send Back to " + callee + "…" }

func sendBackTip(callee string) string {
	return callee + " gets your note now and changes this card. Nothing runs until you approve."
}

func (u *UI) sendBackShows(card core.ApprovalCard) bool {
	return card.IsShip() && card.Open() && !card.Revising() && u.reviseIsNote(card) && u.notesToBatch(card)
}

func (u *UI) openSendBack(card core.ApprovalCard) {
	if !u.sendBackShows(card) {
		return
	}
	c, ok := u.placeComposer(composerState{ctx: core.ThreadContext{Kind: core.ContextCard}, quote: []string{u.cardTitle(card)}, card: card.ID, agent: u.callerOf(card), sendBack: true})
	if ok {
		c.focused = false
	}
}

func (u *UI) sendBackNow(wt core.Worktree) bool {
	c := &u.review.composer
	card, ok := u.state.Card(c.card)
	body := strings.TrimSpace(c.editor.Text())
	if !ok || !card.Open() || body == "" {
		return false
	}
	threads, _ := u.cardBatch(card)
	u.sink.Push(core.ReviseCard{CardID: card.ID, Note: body, Threads: threads, At: u.now})
	u.forgetNote(wt.ID)
	u.closeComposer()
	return true
}

func (u *UI) sendBackHere(pane core.ID) (core.ApprovalCard, bool) {
	c := &u.review.composer
	if !c.open || !c.sendBack {
		return core.ApprovalCard{}, false
	}
	card, ok := u.state.Card(c.card)
	if !ok || card.Caller != pane {
		return core.ApprovalCard{}, false
	}
	return card, true
}

func (u *UI) sendBackOverTerminal(gtx layout.Context, pane core.ID, size image.Point, top int) {
	card, ok := u.sendBackHere(pane)
	if !ok {
		return
	}
	wt, _ := u.worktreeByID(card.WorktreeID)
	margin := gtx.Dp(12)
	w := min(size.X-2*margin, gtx.Dp(720))
	if w <= 0 {
		return
	}
	m := op.Record(gtx.Ops)
	cgtx := gtx
	cgtx.Constraints = layout.Constraints{Min: image.Pt(w, 0), Max: image.Pt(w, max(size.Y-top-2*margin, 0))}
	dims := layout.UniformInset(10).Layout(cgtx, func(gtx layout.Context) layout.Dimensions {
		return u.layoutComposer(gtx, wt)
	})
	call := m.Stop()
	at := image.Pt((size.X-w)/2, top+margin)
	defer op.Offset(at).Push(gtx.Ops).Pop()
	r := image.Rectangle{Max: image.Pt(w, dims.Size.Y)}
	defer clip.Rect(r).Push(gtx.Ops).Pop()
	for {
		if _, ok := gtx.Event(pointer.Filter{Target: &u.review.sendBackTag, Kinds: pointer.Press}); !ok {
			break
		}
	}
	event.Op(gtx.Ops, &u.review.sendBackTag)
	fillRoundRect(gtx, r.Size(), theme.Popup, gtx.Dp(8))
	u.strokes.rrect(gtx, r, gtx.Dp(8), 1, theme.Accent)
	call.Add(gtx.Ops)
}

func (u *UI) sendBackButton(gtx layout.Context, c *shipCtx) layout.Dimensions {
	w := u.cardWidgets(c.card.ID)
	return u.tipped(gtx, "tooltip:ship:send-back", sendBackTip(c.callee), func(gtx layout.Context) layout.Dimensions {
		return u.shipButton(gtx, &w.sendBack, "ship:send-back", sendBackLabel(c.callee), "", buttonPlain)
	})
}

func (u *UI) sendBackBox(gtx layout.Context, c *shipCtx) layout.Dimensions {
	if !u.noteHere(c.card, "card") || !u.review.composer.sendBack {
		return layout.Dimensions{}
	}
	return layout.Inset{Left: unit.Dp(28), Right: unit.Dp(28), Top: 8, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.layoutComposer(gtx, c.wt)
	})
}

func (u *UI) sendBackCardHere() (core.ApprovalCard, bool) {
	if u.overviewInside() {
		if c := u.overview.cur.card; c.ID != "" && u.sendBackShows(c) {
			return c, true
		}
		return core.ApprovalCard{}, false
	}
	if _, _, card, ok := u.shipTabView(); ok && u.sendBackShows(card) {
		return card, true
	}
	if tab, ok := u.state.ActiveTab(); ok && len(tab.Panes) > 0 {
		if card, ok := u.barCard(tab.Active().ID); ok && u.sendBackShows(card) {
			return card, true
		}
	}
	return core.ApprovalCard{}, false
}
