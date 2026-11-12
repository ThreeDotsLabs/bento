package ui

import (
	"fmt"
	"image"
	"math"
	"slices"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/term"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const (
	ovBalloonFor                 = 10 * time.Second
	ovBalloonsShown              = 3
	ovBalloonW           unit.Dp = 404
	ovBalloonGap         unit.Dp = 10
	ovBalloonRight       unit.Dp = 20
	ovBalloonFoot        unit.Dp = 14
	ovBalloonOverButtons unit.Dp = 72
	ovBalloonRows                = 6
	ovBalloonScale               = 0.8
)

type ovBalloonKind uint8

const (
	ovSent ovBalloonKind = iota
	ovElsewhere
	ovNote
	ovDiscarded
)

type ovBalloon struct {
	id                                   int
	kind                                 ovBalloonKind
	pane                                 core.ID
	sent                                 string
	did                                  bool
	title, text                          string
	undo                                 bool
	at, until                            time.Time
	hovered                              bool
	rect                                 image.Rectangle
	tag                                  int
	sinceTurn                            time.Time
	card                                 core.ID
	discarded                            core.ID
	back, interrupt, pin, undoBtn, click widget.Clickable
}

type ovBalloonNote struct {
	pane        core.ID
	title, text string
	undo        bool
}

type ovBalloons struct {
	list  []*ovBalloon
	seq   int
	shown []*ovBalloon
}

func (b *ovBalloons) add(x *ovBalloon) {
	b.seq++
	x.id = b.seq
	b.list = slices.DeleteFunc(b.list, func(o *ovBalloon) bool {
		return o.pane == x.pane && x.pane != "" && o.kind != ovNote && x.kind != ovNote
	})
	b.list = append(b.list, x)
}

func (b *ovBalloons) sent(u *UI, v *overviewView, id core.ID, what string) {
	x := &ovBalloon{kind: ovSent, pane: id, sent: what, at: u.now, until: u.now.Add(ovBalloonFor)}
	if c, ok := deckCard(v.deckNow, id); ok {
		x.sinceTurn = c.Turn.Since
	}
	b.add(x)
	u.wakeAt(x.until)
}

func (b *ovBalloons) left(u *UI) {
	b.list = slices.DeleteFunc(b.list, func(x *ovBalloon) bool {
		return x.kind != ovSent || !u.state.Overview.BalloonPinned(x.pane)
	})
	b.shown = b.shown[:0]
}

func (b *ovBalloons) back(pane core.ID) {
	if pane == "" {
		return
	}
	drop := func(x *ovBalloon) bool { return x.pane == pane && x.kind != ovNote }
	b.list = slices.DeleteFunc(b.list, drop)
	b.shown = slices.DeleteFunc(b.shown, drop)
}

func (b *ovBalloons) rectOf(pane core.ID) (image.Rectangle, bool) {
	for i := len(b.shown) - 1; i >= 0; i-- {
		if x := b.shown[i]; x.pane == pane && !x.rect.Empty() {
			return x.rect, true
		}
	}
	return image.Rectangle{}, false
}

func (b *ovBalloons) shipping(pane, card core.ID) {
	for i := len(b.list) - 1; i >= 0; i-- {
		if x := b.list[i]; x.pane == pane && x.kind == ovSent {
			x.card = card
			return
		}
	}
}

func (b *ovBalloons) shipOf(u *UI, x *ovBalloon) (core.ApprovalCard, bool) {
	if x.card == "" {
		return core.ApprovalCard{}, false
	}
	for _, c := range u.state.Approvals {
		if c.ID == x.card {
			return c, true
		}
	}
	return core.ApprovalCard{}, false
}

func (b *ovBalloons) discarded(u *UI, pane, card core.ID) {
	b.add(&ovBalloon{kind: ovDiscarded, pane: pane, discarded: card, at: u.now, until: u.now.Add(ovBalloonFor)})
	u.wakeAt(u.now.Add(ovBalloonFor))
}

func (b *ovBalloons) elsewhere(u *UI, v *overviewView, id core.ID) {
	b.add(&ovBalloon{kind: ovElsewhere, pane: id, at: u.now, until: u.now.Add(ovBalloonFor)})
	u.wakeAt(u.now.Add(ovBalloonFor))
}

func (b *ovBalloons) notice(u *UI, n ovBalloonNote) {
	b.add(&ovBalloon{kind: ovNote, pane: n.pane, title: n.title, text: n.text, undo: n.undo, at: u.now, until: u.now.Add(ovBalloonFor)})
	u.wakeAt(u.now.Add(ovBalloonFor))
}

func (b *ovBalloons) pinNewest(u *UI, v *overviewView) {
	var pick *ovBalloon
	for _, x := range b.shown {
		if x.kind == ovSent && (pick == nil || x.hovered) {
			pick = x
		}
	}
	if pick == nil {
		return
	}
	b.togglePin(u, pick)
}

func (b *ovBalloons) togglePin(u *UI, x *ovBalloon) {
	o := &u.state.Overview
	title := "the agent"
	if s, ok := u.overview.shownOf(x.pane); ok {
		title = s.title
	}
	if o.BalloonPinned(x.pane) {
		u.overview.undo.push(u, fmt.Sprintf("Unpin the Balloon of %q", title), core.PinBalloon{PaneID: x.pane, Sent: x.sent})
		u.sink.Push(core.PinBalloon{PaneID: x.pane, Off: true})
		x.until = u.now.Add(ovBalloonFor)
		return
	}
	if len(o.Balloons) < core.MaxPinnedBalloons {
		u.overview.undo.push(u, fmt.Sprintf("Pin the Balloon of %q", title), core.PinBalloon{PaneID: x.pane, Off: true})
	}
	u.sink.Push(core.PinBalloon{PaneID: x.pane, Sent: x.sent})
}

func (b *ovBalloons) follow(u *UI, gtx layout.Context, v *overviewView) {
	now := gtx.Now
	for _, p := range u.state.Overview.Balloons {
		if !slices.ContainsFunc(b.list, func(x *ovBalloon) bool { return x.pane == p.PaneID && x.kind == ovSent }) {
			b.add(&ovBalloon{kind: ovSent, pane: p.PaneID, sent: p.Sent, at: p.At, until: p.At.Add(ovBalloonFor)})
		}
	}
	b.list = slices.DeleteFunc(b.list, func(x *ovBalloon) bool {
		if x.kind != ovNote && x.pane != "" && x.pane != core.CallerConcierge {
			if _, _, _, ok := u.state.Pane(x.pane); !ok {
				return true
			}
		}
		if x.kind == ovSent && u.state.Overview.BalloonPinned(x.pane) {
			return false
		}
		if x.kind == ovDiscarded {
			if c, ok := u.state.Card(x.discarded); !ok || c.State != core.CardRejected {
				return true
			}
		}
		if x.hovered {
			x.until = maxTime(x.until, now.Add(2*time.Second))
		}
		gone := !now.Before(x.until)
		if gone && (x.kind == ovSent || x.kind == ovDiscarded) && u.state.InFront() != x.pane {
			v.motion.fly(x.pane, x.rect, v.tileRectOf(x.pane), ovLeaveFor, false, now)
		}
		return gone
	})
	b.shown = b.shown[:0]
	pinned := 0
	for _, x := range b.list {
		if x.kind == ovSent && u.state.Overview.BalloonPinned(x.pane) {
			pinned++
		}
	}
	room := max(ovBalloonsShown, pinned)
	for i := len(b.list) - 1; i >= 0 && len(b.shown) < room; i-- {
		x := b.list[i]
		if len(b.shown) >= ovBalloonsShown-pinned && !(x.kind == ovSent && u.state.Overview.BalloonPinned(x.pane)) {
			continue
		}
		b.shown = append(b.shown, x)
	}
	slices.Reverse(b.shown)
	for _, x := range b.list {
		if x.until.After(now) {
			u.wakeAt(x.until)
		}
	}
}

func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func (b *ovBalloons) layout(u *UI, gtx layout.Context, v *overviewView, area image.Rectangle) {
	if len(b.shown) == 0 {
		return
	}
	w := gtx.Dp(ovBalloonW)
	right := area.Max.X - gtx.Dp(ovBalloonRight)
	y := area.Max.Y - gtx.Dp(ovBalloonFoot)
	lift := 0
	if u.overviewInside() && v.frontDecides(u) {
		lift = gtx.Dp(ovBalloonOverButtons)
	}
	if u.noticesHeight > 0 {
		lift = max(lift, u.noticesHeight+gtx.Dp(noticeEdge)+gtx.Dp(ovBalloonGap)-gtx.Dp(ovBalloonFoot))
	}
	y -= lift
	gap := gtx.Dp(ovBalloonGap)
	for i := len(b.shown) - 1; i >= 0; i-- {
		x := b.shown[i]
		m := op.Record(gtx.Ops)
		g := gtx
		g.Constraints = layout.Constraints{Min: image.Pt(w, 0), Max: image.Pt(w, area.Dy())}
		dims := b.balloon(u, g, v, x)
		call := m.Stop()
		y -= dims.Size.Y
		x.rect = image.Rectangle{Min: image.Pt(right-w, y), Max: image.Pt(right, y+dims.Size.Y)}
		func() {
			defer op.Offset(image.Pt(right-w, y)).Push(gtx.Ops).Pop()
			call.Add(gtx.Ops)
		}()
		y -= gap
	}
}

func (b *ovBalloons) balloon(u *UI, gtx layout.Context, v *overviewView, x *ovBalloon) layout.Dimensions {
	b.input(u, gtx, v, x)
	pinned := x.kind == ovSent && u.state.Overview.BalloonPinned(x.pane)
	m := op.Record(gtx.Ops)
	dims := layout.Inset{Left: 14, Right: 14, Top: 11, Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		children := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return b.headLine(u, gtx, v, x, pinned) }),
		}
		switch x.kind {
		case ovSent, ovElsewhere:
			children = append(children, vspace(7), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				label, what := "↳ You sent ", x.sent
				switch {
				case x.kind == ovElsewhere:
					label, what = "↳ Answered ", "in its tab"
				case x.did:
					label = "↳ You "
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, label).Layout),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := u.label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, what)
						l.MaxLines = 1
						return u.area("overview-balloon-sent:"+string(x.pane), l.Layout)(gtx)
					}),
				)
			}))
			if c, ok := b.shipOf(u, x); ok {
				children = append(children, vspace(7), layout.Rigid(func(gtx layout.Context) layout.Dimensions { return b.shipSteps(u, gtx, c) }))
			} else if x.kind == ovSent {
				children = append(children, vspace(7), layout.Rigid(func(gtx layout.Context) layout.Dimensions { return b.liveRows(u, gtx, x) }))
			}
		case ovDiscarded:
			children = append(children, vspace(7), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				c, _ := u.state.Card(x.discarded)
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "↳ ").Layout),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := u.label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, u.discardedTold(c))
						l.MaxLines = 2
						return u.area("overview-balloon-told:"+string(x.pane), l.Layout)(gtx)
					}),
				)
			}))
		case ovNote:
			children = append(children, vspace(7), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(u.area("overview-note:"+x.title, u.label(theme.FontUIBold, theme.TextSize, theme.Text, x.title).Layout)),
					vspace(3),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, x.text)
						l.LineHeightScale = 1.4
						return l.Layout(gtx)
					}),
				)
			}))
		}
		if x.hovered && x.kind == ovSent || x.undo || b.undoable(u, x) {
			children = append(children, vspace(8), layout.Rigid(func(gtx layout.Context) layout.Dimensions { return b.buttons(u, gtx, v, x, pinned) }))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
	call := m.Stop()
	rad := gtx.Dp(14)
	r := image.Rectangle{Max: dims.Size}
	u.surface(gtx, rad, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: dims.Size} })
	fillRoundRectAt(gtx, r, theme.Popup, rad)
	ring, width := theme.BorderLight, float32(1)
	switch {
	case pinned:
		ring, width = theme.Accent, 1.5
	case b.asksAgain(u, x):
		ring, width = theme.StatusColor(core.Blocked), 1.5
	}
	u.strokes.rrect(gtx, r, rad, width, ring)
	defer clip.Rect(r).Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &x.tag)
	x.click.Layout(gtx, labelled("overview-balloon:"+balloonID(x), func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: dims.Size}
	}))
	call.Add(gtx.Ops)
	return dims
}

func balloonID(x *ovBalloon) string {
	if x.pane != "" {
		return string(x.pane)
	}
	return x.title
}

func (b *ovBalloons) input(u *UI, gtx layout.Context, v *overviewView, x *ovBalloon) {
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &x.tag, Kinds: pointer.Enter | pointer.Leave | pointer.Move})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok {
			x.hovered = e.Kind != pointer.Leave
		}
	}
	if x.back.Clicked(gtx) || x.click.Clicked(gtx) && x.kind != ovNote {
		v.open(u, x.pane)
	}
	if x.interrupt.Clicked(gtx) {
		v.deck.interrupt(u, x.pane)
	}
	if x.pin.Clicked(gtx) {
		b.togglePin(u, x)
	}
	if x.undoBtn.Clicked(gtx) {
		if x.kind == ovDiscarded {
			v.undo.undoDiscard(u, x.discarded)
		} else {
			v.undo.undo(u)
		}
		x.until = u.now
	}
}

func (b *ovBalloons) headLine(u *UI, gtx layout.Context, v *overviewView, x *ovBalloon, pinned bool) layout.Dimensions {
	name, word, ink := b.words(u, v, x, gtx.Now)
	if x.kind == ovSent && !pinned {
		u.wakeAt(gtx.Now.Add(time.Second))
	}
	if c, ok := u.state.Card(x.discarded); ok && x.kind == ovDiscarded {
		u.undoWake(c, gtx.Now)
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if s, ok := v.shownOf(x.pane); ok {
				return u.overview.board.dot(u, gtx, s)
			}
			return u.dot(gtx, core.Idle, true)
		}),
		hspace(8),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.label(theme.FontUIBold, theme.TextSize, theme.Text, name)
					l.MaxLines = 1
					return l.Layout(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 8}.Layout(gtx, labelledBox("overview-balloon-state:"+balloonID(x)+":"+word, u.label(theme.FontUI, theme.TextSizeNote, ink, word).Layout))
				}),
			)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !pinned {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: 6}.Layout(gtx, u.area("overview-balloon-pinned:"+string(x.pane), func(gtx layout.Context) layout.Dimensions {
				return smallIconColour(gtx, u.icons.pin, 13, theme.Accent)
			}))
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if x.pane == "" {
				return layout.Dimensions{}
			}
			return digitBox(u, gtx, x.pane, 16)
		}),
	)
}

func (b *ovBalloons) words(u *UI, v *overviewView, x *ovBalloon, now time.Time) (name, word string, ink colour) {
	if x.kind == ovNote {
		return x.title, "", theme.TextDim
	}
	s, ok := v.shownOf(x.pane)
	if !ok {
		return string(x.pane), "", theme.TextDim
	}
	name = s.title
	if x.kind == ovElsewhere {
		return name, "Answered elsewhere", theme.TextDim
	}
	if x.kind == ovDiscarded {
		c, _ := u.state.Card(x.discarded)
		if c.RejectUndoable(now) {
			return name, "Discarded · Undo for " + forWords(core.RejectUndoFor), theme.TextDim
		}
		return name, "Discarded", theme.TextDim
	}
	if c, ok := b.shipOf(u, x); ok {
		word, ink := shipBalloonWords(u, c, now.Sub(x.at))
		return name, word, ink
	}
	if c, ok := deckCard(v.deckNow, x.pane); ok && c.Turn.Since.After(x.sinceTurn) {
		switch {
		case c.Asks():
			return name, "Asks again · in the pile", theme.StatusColor(core.Blocked)
		case c.Turn.Why == core.ResultStopped:
			return name, "Interrupted · in the pile", theme.TextDim
		case c.Turn.Why == core.ResultCut:
			return name, "Interrupted · in the pile", theme.StatusColor(core.Interrupted)
		}
		return name, "Finished · in the pile", theme.StatusColor(core.Done)
	}
	if s.agent != nil && s.agent.Status == core.Working {
		return name, "Working · " + secondsWords(now.Sub(x.at)), theme.TextDim
	}
	if s.agent == nil && !s.pane.Running.None() {
		return name, "Running · " + secondsWords(now.Sub(x.at)), theme.TextDim
	}
	return name, "Sent · " + secondsWords(now.Sub(x.at)), theme.TextDim
}

func shipBalloonWords(u *UI, c core.ApprovalCard, since time.Duration) (string, colour) {
	switch {
	case c.Running() && c.CommitsOnly():
		return "Committing · " + secondsWords(since), theme.StatusColor(core.Working)
	case c.Running():
		return "Shipping · " + secondsWords(since), theme.StatusColor(core.Working)
	case c.State == core.CardDone:
		if it, failed := firstUndone(c); failed {
			return shipStepName(it) + " did not happen", theme.StatusColor(core.Blocked)
		}
		if c.CommitsOnly() {
			return "Committed", theme.StatusColor(core.Done)
		}
		return "Shipped", theme.StatusColor(core.Done)
	}
	return capitalise(u.shipEndedShort(c)), theme.TextDim
}

func (b *ovBalloons) shipSteps(u *UI, gtx layout.Context, c core.ApprovalCard) layout.Dimensions {
	var rows []layout.FlexChild
	for _, it := range c.Items {
		if !it.Kind.Ships() || it.Off {
			continue
		}
		mark, ink, words := "·", theme.TextFaint, shipStepName(it)
		switch it.Result {
		case core.ResultDone:
			mark, ink, words = "✓", theme.StatusColor(core.Done), shipDone(it)
		case core.ResultRunning:
			mark, ink, words = "●", theme.StatusColor(core.Working), strings.TrimSuffix(shipRunning(it), "…")
		case core.ResultFailed:
			mark, ink, words = "✕", theme.StatusColor(core.Blocked), shipStepName(it)+" did not happen"
		}
		text := theme.Text
		if it.Result == core.ResultPending {
			text = theme.TextFaint
		}
		if len(rows) > 0 {
			rows = append(rows, vspace(4))
		}
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(16)
					return u.label(theme.FontUIMedium, theme.TextSizeNote, ink, mark).Layout(gtx)
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.label(theme.FontUI, theme.TextSizeNote, text, words)
					l.MaxLines = 1
					return u.area("overview-ship-step:"+mark+" "+words, l.Layout)(gtx)
				}),
			)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func (b *ovBalloons) asksAgain(u *UI, x *ovBalloon) bool {
	if x.kind != ovSent {
		return false
	}
	for _, c := range u.overview.deckNow {
		if c.PaneID == x.pane && c.Asks() && c.Turn.Since.After(x.sinceTurn) {
			return true
		}
	}
	return false
}

func secondsWords(d time.Duration) string {
	switch {
	case d < time.Minute:
		return itoa(int(d/time.Second)) + " s"
	case d < time.Hour:
		return itoa(int(d/time.Minute)) + " min"
	}
	return itoa(int(d/time.Hour)) + " h"
}

func (b *ovBalloons) undoable(u *UI, x *ovBalloon) bool {
	if x.kind != ovDiscarded {
		return false
	}
	c, ok := u.state.Card(x.discarded)
	return ok && c.RejectUndoable(u.now)
}

func (u *UI) discardedTold(card core.ApprovalCard) string {
	if core.IsShipCaller(card.Caller) {
		return "Nothing ran"
	}
	told := " will be told"
	if card.Delivered {
		told = " was told"
	}
	return u.cardCallee(card) + told + " nothing ran and to ask you before trying again"
}

func (b *ovBalloons) buttons(u *UI, gtx layout.Context, v *overviewView, x *ovBalloon, pinned bool) layout.Dimensions {
	if x.kind == ovDiscarded {
		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.smallButton(gtx, &x.undoBtn, "overview-balloon-undo:"+balloonID(x), "Undo", false)
		}))
	}
	if x.undo {
		return u.smallButton(gtx, &x.undoBtn, "overview-balloon-undo:"+balloonID(x), "Undo "+u.hint(keymap.OverviewUndo), false)
	}
	pin := "Pin"
	if pinned {
		pin = "Unpin"
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.smallButton(gtx, &x.back, "overview-balloon-back:"+string(x.pane), "Back "+u.hint(keymap.OverviewPrevious), false)
		}),
		hspace(8),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.smallButtonKind(gtx, &x.interrupt, "overview-balloon-interrupt:"+string(x.pane), "Interrupt", buttonTintWork)
		}),
		hspace(8),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.smallButton(gtx, &x.pin, "overview-balloon-pin:"+string(x.pane), pin+" "+u.hint(keymap.OverviewPin), false)
		}),
	)
}

func (b *ovBalloons) liveRows(u *UI, gtx layout.Context, x *ovBalloon) layout.Dimensions {
	t := u.shells(x.pane)
	tp := &u.term
	tp.sc = theme.TerminalOf(u.terminalMode())
	tp.measure(u, gtx)
	rowH := int(math.Ceil(float64(tp.cellH) * ovBalloonScale))
	pad := gtx.Dp(7)
	size := image.Pt(gtx.Constraints.Max.X, ovBalloonRows*rowH+pad+gtx.Dp(5))
	rad := gtx.Dp(8)
	fillRoundRectAt(gtx, image.Rectangle{Max: size}, tp.sc.BG, rad)
	u.strokes.rrect(gtx, image.Rectangle{Max: size}, rad, 1, theme.Border)
	if t == nil {
		return layout.Dimensions{Size: size}
	}
	u.termWatch.drew(t)
	snap := t.Snapshot()
	from, n := balloonRows(snap, ovBalloonRows)
	if n <= 0 {
		return layout.Dimensions{Size: size}
	}
	sub := snap
	sub.Rows = n
	sub.Cells = snap.Cells[from*snap.Cols : (from+n)*snap.Cols]
	sub.Wrapped = nil
	if len(snap.RowHash) >= from+n {
		sub.RowHash = snap.RowHash[from : from+n]
	} else {
		sub.RowHash = nil
	}
	func() {
		defer clip.Rect{Min: image.Pt(gtx.Dp(10), pad), Max: image.Pt(size.X-gtx.Dp(10), pad+ovBalloonRows*rowH)}.Push(gtx.Ops).Pop()
		defer op.Offset(image.Pt(gtx.Dp(10), pad)).Push(gtx.Ops).Pop()
		defer op.Affine(f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(ovBalloonScale, ovBalloonScale))).Push(gtx.Ops).Pop()
		tp.drawRows(u, gtx, sub, &u.term.state(x.pane).drawn, nil, nil, false)
	}()
	return layout.Dimensions{Size: size}
}

func balloonRows(snap term.Snapshot, n int) (from, rows int) {
	if snap.Rows == 0 || snap.Cols == 0 {
		return 0, 0
	}
	end := aboveInputBox(snap, lastWrittenRow(snap))
	from = max(0, end+1-n)
	for row := end; row >= max(0, end+1-n); row-- {
		if promptEcho(snap, row) {
			from = row
			break
		}
	}
	return from, min(n, end+1-from)
}

func promptEcho(snap term.Snapshot, row int) bool {
	cells := snap.Cells[row*snap.Cols : (row+1)*snap.Cols]
	return len(cells) > 1 && (cells[0].Text == ">" || cells[0].Text == "❯") && (cells[1].Text == " " || cells[1].Text == "")
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b strings.Builder
	if n < 0 {
		b.WriteByte('-')
		n = -n
	}
	var digits [20]byte
	i := len(digits)
	for n > 0 {
		i--
		digits[i] = byte('0' + n%10)
		n /= 10
	}
	b.Write(digits[i:])
	return b.String()
}
