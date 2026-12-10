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
	"github.com/ThreeDotsLabs/bento/internal/ui/codeview"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *UI) SendBackShows(card core.ApprovalCard) bool {
	return card.IsShip() && card.Open() && !card.Revising() && u.ReviseIsNote(card) && u.NotesToBatch(card)
}

func (u *UI) OpenSendBack(card core.ApprovalCard) {
	if !u.SendBackShows(card) {
		return
	}
	c, ok := u.PlaceComposer(codeview.ComposerState{Ctx: core.ThreadContext{Kind: core.ContextCard}, Quote: []string{u.CardTitle(card)}, Card: card.ID, Agent: u.CallerOf(card), SendBack: true})
	if ok {
		c.Focused = false
	}
}

func (u *UI) SendBackNow(wt core.Worktree) bool {
	c := &u.review.Composer
	card, ok := u.state.Card(c.Card)
	body := strings.TrimSpace(c.Editor.Text())
	if !ok || !card.Open() || body == "" {
		return false
	}
	threads, _ := u.CardBatch(card)
	u.sink.Push(core.ReviseCard{CardID: card.ID, Note: body, Threads: threads, At: u.now})
	u.ForgetNote(wt.ID)
	u.CloseComposer()
	return true
}

func (u *UI) SendBackHere(pane core.ID) (core.ApprovalCard, bool) {
	c := &u.review.Composer
	if !c.Open || !c.SendBack {
		return core.ApprovalCard{}, false
	}
	card, ok := u.state.Card(c.Card)
	if !ok || card.Caller != pane {
		return core.ApprovalCard{}, false
	}
	return card, true
}

func (u *UI) SendBackOverTerminal(gtx layout.Context, pane core.ID, size image.Point, top int) {
	card, ok := u.SendBackHere(pane)
	if !ok {
		return
	}
	wt, _ := u.WorktreeByID(card.WorktreeID)
	margin := gtx.Dp(12)
	w := min(size.X-2*margin, gtx.Dp(720))
	if w <= 0 {
		return
	}
	m := op.Record(gtx.Ops)
	cgtx := gtx
	cgtx.Constraints = layout.Constraints{Min: image.Pt(w, 0), Max: image.Pt(w, max(size.Y-top-2*margin, 0))}
	dims := layout.UniformInset(10).Layout(cgtx, func(gtx layout.Context) layout.Dimensions {
		return u.LayoutComposer(gtx, wt)
	})
	call := m.Stop()
	at := image.Pt((size.X-w)/2, top+margin)
	defer op.Offset(at).Push(gtx.Ops).Pop()
	r := image.Rectangle{Max: image.Pt(w, dims.Size.Y)}
	defer clip.Rect(r).Push(gtx.Ops).Pop()
	for {
		if _, ok := gtx.Event(pointer.Filter{Target: &u.review.SendBackTag, Kinds: pointer.Press}); !ok {
			break
		}
	}
	event.Op(gtx.Ops, &u.review.SendBackTag)
	rad := min(gtx.Dp(theme.RadiusWindow), min(r.Dx(), r.Dy())/2)
	kit.FillRoundRect(gtx, r.Size(), theme.Popup, rad)
	if c := &u.review.Composer; gtx.Focused(&c.Editor) || gtx.Focused(&c.Suggestion) {
		u.Strokes.Band(gtx, r, rad, max(1, gtx.Dp(kit.RingWidth)), theme.Accent)
	} else {
		u.Strokes.Rrect(gtx, r, rad, 1, kit.SurfaceEdge())
	}
	call.Add(gtx.Ops)
}

func (u *UI) SendBackButton(gtx layout.Context, c *shipview.ShipCtx) layout.Dimensions {
	w := u.CardWidgets(c.Card.ID)
	return u.Tipped(gtx, "tooltip:ship:send-back", shipview.SendBackTip(c.Callee), func(gtx layout.Context) layout.Dimensions {
		return u.ShipButton(gtx, &w.SendBack, "ship:send-back", shipview.SendBackLabel(c.Callee), "", kit.ButtonPlain)
	})
}

func (u *UI) SendBackBox(gtx layout.Context, c *shipview.ShipCtx) layout.Dimensions {
	if !u.NoteHere(c.Card, "card") || !u.review.Composer.SendBack {
		return layout.Dimensions{}
	}
	return layout.Inset{Left: unit.Dp(28), Right: unit.Dp(28), Top: 8, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.LayoutComposer(gtx, c.Wt)
	})
}

func (u *UI) sendBackCardHere() (core.ApprovalCard, bool) {
	if u.OverviewInside() {
		if c := u.Overview.Cur.Card; c.ID != "" && u.SendBackShows(c) {
			return c, true
		}
		return core.ApprovalCard{}, false
	}
	if _, _, card, ok := u.ShipTabView(); ok && u.SendBackShows(card) {
		return card, true
	}
	if tab, ok := u.state.ActiveTab(); ok && len(tab.Panes) > 0 {
		if card, ok := u.BarCard(tab.Active().ID); ok && u.SendBackShows(card) {
			return card, true
		}
	}
	return core.ApprovalCard{}, false
}
