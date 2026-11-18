package windowview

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
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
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
	line                                 asksheet.ResultLine
}

type ovBalloonNote struct {
	pane        core.ID
	title, text string
	undo        bool
}

type ovBalloons struct {
	List  []*ovBalloon
	seq   int
	Shown []*ovBalloon
}

func (b *ovBalloons) add(x *ovBalloon) {
	b.seq++
	x.id = b.seq
	b.List = slices.DeleteFunc(b.List, func(o *ovBalloon) bool {
		return o.pane == x.pane && x.pane != "" && o.kind != ovNote && x.kind != ovNote
	})
	b.List = append(b.List, x)
}

func (b *ovBalloons) sent(u *WindowView, v *OverviewView, id core.ID, what string) {
	x := &ovBalloon{kind: ovSent, pane: id, sent: what, at: u.Now(), until: u.Now().Add(ovBalloonFor)}
	if c, ok := deckCard(v.deckNow, id); ok {
		x.sinceTurn = c.Turn.Since
	}
	b.add(x)
	u.WakeAt(x.until)
}

func (b *ovBalloons) left(u *WindowView) {
	b.List = slices.DeleteFunc(b.List, func(x *ovBalloon) bool {
		return x.kind != ovSent || !u.State().Overview.BalloonPinned(x.pane)
	})
	b.Shown = b.Shown[:0]
}

func (b *ovBalloons) back(pane core.ID) {
	if pane == "" {
		return
	}
	drop := func(x *ovBalloon) bool { return x.pane == pane && x.kind != ovNote }
	b.List = slices.DeleteFunc(b.List, drop)
	b.Shown = slices.DeleteFunc(b.Shown, drop)
}

func (b *ovBalloons) rectOf(pane core.ID) (image.Rectangle, bool) {
	for i := len(b.Shown) - 1; i >= 0; i-- {
		if x := b.Shown[i]; x.pane == pane && !x.rect.Empty() {
			return x.rect, true
		}
	}
	return image.Rectangle{}, false
}

func (b *ovBalloons) shipping(pane, card core.ID) {
	for i := len(b.List) - 1; i >= 0; i-- {
		if x := b.List[i]; x.pane == pane && x.kind == ovSent {
			x.card = card
			return
		}
	}
}

func (b *ovBalloons) shipOf(u *WindowView, x *ovBalloon) (core.ApprovalCard, bool) {
	if x.card == "" {
		return core.ApprovalCard{}, false
	}
	for _, c := range u.State().Approvals {
		if c.ID == x.card {
			return c, true
		}
	}
	return core.ApprovalCard{}, false
}

func (b *ovBalloons) discarded(u *WindowView, pane, card core.ID) {
	b.add(&ovBalloon{kind: ovDiscarded, pane: pane, discarded: card, at: u.Now(), until: u.Now().Add(ovBalloonFor)})
	u.WakeAt(u.Now().Add(ovBalloonFor))
}

func (b *ovBalloons) elsewhere(u *WindowView, v *OverviewView, id core.ID) {
	b.add(&ovBalloon{kind: ovElsewhere, pane: id, at: u.Now(), until: u.Now().Add(ovBalloonFor)})
	u.WakeAt(u.Now().Add(ovBalloonFor))
}

func (b *ovBalloons) notice(u *WindowView, n ovBalloonNote) {
	b.add(&ovBalloon{kind: ovNote, pane: n.pane, title: n.title, text: n.text, undo: n.undo, at: u.Now(), until: u.Now().Add(ovBalloonFor)})
	u.WakeAt(u.Now().Add(ovBalloonFor))
}

func (b *ovBalloons) pinNewest(u *WindowView, v *OverviewView) {
	var pick *ovBalloon
	for _, x := range b.Shown {
		if x.kind == ovSent && (pick == nil || x.hovered) {
			pick = x
		}
	}
	if pick == nil {
		return
	}
	b.togglePin(u, pick)
}

func (b *ovBalloons) togglePin(u *WindowView, x *ovBalloon) {
	o := &u.State().Overview
	title := "the agent"
	if s, ok := u.Overview.ShownOf(x.pane); ok {
		title = s.Title
	}
	if o.BalloonPinned(x.pane) {
		u.Overview.Undo.push(u, fmt.Sprintf("Unpin the Balloon of %q", title), core.PinBalloon{PaneID: x.pane, Sent: x.sent})
		u.Sink().Push(core.PinBalloon{PaneID: x.pane, Off: true})
		x.until = u.Now().Add(ovBalloonFor)
		return
	}
	if len(o.Balloons) < core.MaxPinnedBalloons {
		u.Overview.Undo.push(u, fmt.Sprintf("Pin the Balloon of %q", title), core.PinBalloon{PaneID: x.pane, Off: true})
	}
	u.Sink().Push(core.PinBalloon{PaneID: x.pane, Sent: x.sent})
}

func (b *ovBalloons) follow(u *WindowView, gtx layout.Context, v *OverviewView) {
	now := gtx.Now
	for _, p := range u.State().Overview.Balloons {
		if !slices.ContainsFunc(b.List, func(x *ovBalloon) bool { return x.pane == p.PaneID && x.kind == ovSent }) {
			b.add(&ovBalloon{kind: ovSent, pane: p.PaneID, sent: p.Sent, at: p.At, until: p.At.Add(ovBalloonFor)})
		}
	}
	b.List = slices.DeleteFunc(b.List, func(x *ovBalloon) bool {
		if x.kind != ovNote && x.pane != "" && x.pane != core.CallerConcierge {
			if _, _, _, ok := u.State().Pane(x.pane); !ok {
				return true
			}
		}
		if x.kind == ovSent && u.State().Overview.BalloonPinned(x.pane) {
			return false
		}
		if x.kind == ovDiscarded {
			if c, ok := u.State().Card(x.discarded); !ok || c.State != core.CardRejected {
				return true
			}
		}
		if x.hovered {
			x.until = maxTime(x.until, now.Add(2*time.Second))
		}
		gone := !now.Before(x.until)
		if gone && (x.kind == ovSent || x.kind == ovDiscarded) && u.State().InFront() != x.pane {
			v.Motion.fly(x.pane, x.rect, v.TileRectOf(x.pane), OvLeaveFor, false, now)
		}
		return gone
	})
	b.Shown = b.Shown[:0]
	pinned := 0
	for _, x := range b.List {
		if x.kind == ovSent && u.State().Overview.BalloonPinned(x.pane) {
			pinned++
		}
	}
	room := max(ovBalloonsShown, pinned)
	for i := len(b.List) - 1; i >= 0 && len(b.Shown) < room; i-- {
		x := b.List[i]
		if len(b.Shown) >= ovBalloonsShown-pinned && !(x.kind == ovSent && u.State().Overview.BalloonPinned(x.pane)) {
			continue
		}
		b.Shown = append(b.Shown, x)
	}
	slices.Reverse(b.Shown)
	for _, x := range b.List {
		if x.until.After(now) {
			u.WakeAt(x.until)
		}
	}
}

func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func (b *ovBalloons) layout(u *WindowView, gtx layout.Context, v *OverviewView, area image.Rectangle) {
	if len(b.Shown) == 0 {
		return
	}
	w := gtx.Dp(ovBalloonW)
	right := area.Max.X - gtx.Dp(ovBalloonRight)
	y := area.Max.Y - gtx.Dp(ovBalloonFoot)
	lift := 0
	if u.OverviewInside() && v.frontDecides(u) {
		lift = gtx.Dp(ovBalloonOverButtons)
	}
	if u.NoticesHeight() > 0 {
		lift = max(lift, u.NoticesHeight()+gtx.Dp(NoticeEdge)+gtx.Dp(ovBalloonGap)-gtx.Dp(ovBalloonFoot))
	}
	y -= lift
	gap := gtx.Dp(ovBalloonGap)
	for i := len(b.Shown) - 1; i >= 0; i-- {
		x := b.Shown[i]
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

func (b *ovBalloons) balloon(u *WindowView, gtx layout.Context, v *OverviewView, x *ovBalloon) layout.Dimensions {
	b.input(u, gtx, v, x)
	pinned := x.kind == ovSent && u.State().Overview.BalloonPinned(x.pane)
	m := op.Record(gtx.Ops)
	var dims layout.Dimensions
	if x.kind == ovDiscarded {
		dims = asksheet.ResultPad(gtx, func(gtx layout.Context) layout.Dimensions { return b.discardLine(u, gtx, v, x) })
	} else {
		dims = b.content(u, gtx, v, x, pinned)
	}
	call := m.Stop()
	rad := gtx.Dp(14)
	r := image.Rectangle{Max: dims.Size}
	u.Surface(gtx, rad, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: dims.Size} })
	kit.FillRoundRectAt(gtx, r, theme.Popup, rad)
	ring, width := theme.BorderLight, float32(1)
	switch {
	case pinned:
		ring, width = theme.Accent, 1.5
	case b.asksAgain(u, x):
		ring, width = theme.StatusColor(core.Blocked), 1.5
	}
	u.Strokes.Rrect(gtx, r, rad, width, ring)
	defer clip.Rect(r).Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &x.tag)
	x.click.Layout(gtx, kit.Labelled("overview-balloon:"+BalloonID(x), func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: dims.Size}
	}))
	call.Add(gtx.Ops)
	return dims
}

func (b *ovBalloons) content(u *WindowView, gtx layout.Context, v *OverviewView, x *ovBalloon, pinned bool) layout.Dimensions {
	return layout.Inset{Left: 14, Right: 14, Top: 11, Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		children := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return b.headLine(u, gtx, v, x, pinned) }),
		}
		switch x.kind {
		case ovSent, ovElsewhere:
			children = append(children, kit.Vspace(7), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				label, what := "↳ You sent ", x.sent
				switch {
				case x.kind == ovElsewhere:
					label, what = "↳ Answered ", "in its tab"
				case x.did:
					label = "↳ You "
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, label).Layout),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, what)
						l.MaxLines = 1
						return u.Area("overview-balloon-sent:"+string(x.pane), l.Layout)(gtx)
					}),
				)
			}))
			if c, ok := b.shipOf(u, x); ok {
				children = append(children, kit.Vspace(7), layout.Rigid(func(gtx layout.Context) layout.Dimensions { return b.shipSteps(u, gtx, c) }))
			} else if x.kind == ovSent {
				children = append(children, kit.Vspace(7), layout.Rigid(func(gtx layout.Context) layout.Dimensions { return b.liveRows(u, gtx, x) }))
			}
		case ovDiscarded:
			children = append(children, kit.Vspace(7), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				c, _ := u.State().Card(x.discarded)
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "↳ ").Layout),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, u.discardedTold(c))
						l.MaxLines = 2
						return u.Area("overview-balloon-told:"+string(x.pane), l.Layout)(gtx)
					}),
				)
			}))
		case ovNote:
			children = append(children, kit.Vspace(7), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(u.Area("overview-note:"+x.title, u.Label(theme.FontUIBold, theme.TextSize, theme.Text, x.title).Layout)),
					kit.Vspace(3),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, x.text)
						l.LineHeightScale = 1.4
						return l.Layout(gtx)
					}),
				)
			}))
		}
		if x.hovered && x.kind == ovSent || x.undo || b.undoable(u, x) {
			children = append(children, kit.Vspace(8), layout.Rigid(func(gtx layout.Context) layout.Dimensions { return b.buttons(u, gtx, v, x, pinned) }))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (b *ovBalloons) discardLine(u *WindowView, gtx layout.Context, v *OverviewView, x *ovBalloon) layout.Dimensions {
	c, _ := u.State().Card(x.discarded)
	u.UndoWake(c, gtx.Now)
	name, _, _ := b.words(u, v, x, gtx.Now)
	what := "Discarded " + discardedWhat(u, c)
	if name != "" {
		what += " in " + name
	}
	r := asksheet.Result{ID: "overview-balloon-line:" + BalloonID(x), Mark: asksheet.ResultNo, What: what + ".",
		Line: u.discardedTold(c) + ".", Undo: c.RejectUndoable(gtx.Now)}
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	dims, press := x.line.Layout(u.MenusOf(), gtx, &r)
	if press.Undo {
		v.Undo.undoDiscard(u, x.discarded)
		x.until = u.Now()
	}
	return dims
}

func discardedWhat(u *WindowView, c core.ApprovalCard) string {
	n := len(c.Items)
	what := uiview.Changes(n)
	if c.IsShip() {
		what = "1 step"
		if n != 1 {
			what = uiview.Itoa(n) + " steps"
		}
	}
	if who := u.CardCallee(c); who != "" {
		return who + "'s " + what
	}
	return what
}

func BalloonID(x *ovBalloon) string {
	if x.pane != "" {
		return string(x.pane)
	}
	return x.title
}

func (b *ovBalloons) input(u *WindowView, gtx layout.Context, v *OverviewView, x *ovBalloon) {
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
		v.Open(u, x.pane)
	}
	if x.interrupt.Clicked(gtx) {
		v.Deck.interrupt(u, x.pane)
	}
	if x.pin.Clicked(gtx) {
		b.togglePin(u, x)
	}
	if x.undoBtn.Clicked(gtx) {
		if x.kind == ovDiscarded {
			v.Undo.undoDiscard(u, x.discarded)
		} else {
			v.Undo.undo(u)
		}
		x.until = u.Now()
	}
}

func (b *ovBalloons) headLine(u *WindowView, gtx layout.Context, v *OverviewView, x *ovBalloon, pinned bool) layout.Dimensions {
	name, word, ink := b.words(u, v, x, gtx.Now)
	if x.kind == ovSent && !pinned {
		u.WakeAt(gtx.Now.Add(time.Second))
	}
	if c, ok := u.State().Card(x.discarded); ok && x.kind == ovDiscarded {
		u.UndoWake(c, gtx.Now)
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if s, ok := v.ShownOf(x.pane); ok {
				return u.Overview.Board.dot(u, gtx, s)
			}
			return u.Dot(gtx, core.Idle, true)
		}),
		kit.Hspace(8),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUIBold, theme.TextSize, theme.Text, name)
					l.MaxLines = 1
					return l.Layout(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 8}.Layout(gtx, kit.LabelledBox("overview-balloon-state:"+BalloonID(x)+":"+word, u.Label(theme.FontUI, theme.TextSizeNote, ink, word).Layout))
				}),
			)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !pinned {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: 6}.Layout(gtx, u.Area("overview-balloon-pinned:"+string(x.pane), func(gtx layout.Context) layout.Dimensions {
				return kit.SmallIconColour(gtx, u.Icons().Pin, 13, theme.Accent)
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

func (b *ovBalloons) words(u *WindowView, v *OverviewView, x *ovBalloon, now time.Time) (name, word string, ink kit.Colour) {
	if x.kind == ovNote {
		return x.title, "", theme.TextDim
	}
	s, ok := v.ShownOf(x.pane)
	if !ok {
		return string(x.pane), "", theme.TextDim
	}
	name = s.Title
	if x.kind == ovElsewhere {
		return name, "Answered elsewhere", theme.TextDim
	}
	if x.kind == ovDiscarded {
		c, _ := u.State().Card(x.discarded)
		if c.RejectUndoable(now) {
			return name, "Discarded · Undo for " + uiview.ForWords(core.RejectUndoFor), theme.TextDim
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
			return name, "Stopped by you · in the pile", theme.TextDim
		case c.Turn.Why == core.ResultCut:
			return name, "Interrupted · in the pile", theme.StatusColor(core.Interrupted)
		}
		return name, "Finished · in the pile", theme.StatusColor(core.Done)
	}
	if s.Agent != nil && s.Agent.Status == core.Working {
		return name, "Working · " + secondsWords(now.Sub(x.at)), theme.TextDim
	}
	if s.Agent == nil && !s.pane.Running.None() {
		return name, "Running · " + secondsWords(now.Sub(x.at)), theme.TextDim
	}
	return name, "Sent · " + secondsWords(now.Sub(x.at)), theme.TextDim
}

func shipBalloonWords(u *WindowView, c core.ApprovalCard, since time.Duration) (string, kit.Colour) {
	switch {
	case c.Running() && c.CommitsOnly():
		return "Committing · " + secondsWords(since), theme.StatusColor(core.Working)
	case c.Running():
		return "Shipping · " + secondsWords(since), theme.StatusColor(core.Working)
	case c.State == core.CardDone:
		if it, failed := uiview.FirstUndone(c); failed {
			return uiview.ShipStepName(it) + " did not happen", theme.StatusColor(core.Blocked)
		}
		if c.CommitsOnly() {
			return "Committed", theme.StatusColor(core.Done)
		}
		return "Shipped", theme.StatusColor(core.Done)
	}
	return uiview.Capitalise(u.shipEndedShort(c)), theme.TextDim
}

func (b *ovBalloons) shipSteps(u *WindowView, gtx layout.Context, c core.ApprovalCard) layout.Dimensions {
	var rows []layout.FlexChild
	for _, it := range c.Items {
		if !it.Kind.Ships() || it.Off {
			continue
		}
		mark, ink, words := "·", theme.TextFaint, uiview.ShipStepName(it)
		switch it.Result {
		case core.ResultDone:
			mark, ink, words = "✓", theme.StatusColor(core.Done), uiview.ShipDone(it)
		case core.ResultRunning:
			mark, ink, words = "●", theme.StatusColor(core.Working), strings.TrimSuffix(uiview.ShipRunning(it), "…")
		case core.ResultFailed:
			mark, ink, words = "✕", theme.StatusColor(core.Blocked), uiview.ShipStepName(it)+" did not happen"
		}
		text := theme.Text
		if it.Result == core.ResultPending {
			text = theme.TextFaint
		}
		if len(rows) > 0 {
			rows = append(rows, kit.Vspace(4))
		}
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(16)
					return u.Label(theme.FontUIMedium, theme.TextSizeNote, ink, mark).Layout(gtx)
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSizeNote, text, words)
					l.MaxLines = 1
					return u.Area("overview-ship-step:"+mark+" "+words, l.Layout)(gtx)
				}),
			)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func (b *ovBalloons) asksAgain(u *WindowView, x *ovBalloon) bool {
	if x.kind != ovSent {
		return false
	}
	for _, c := range u.Overview.deckNow {
		if c.PaneID == x.pane && c.Asks() && c.Turn.Since.After(x.sinceTurn) {
			return true
		}
	}
	return false
}

func secondsWords(d time.Duration) string {
	switch {
	case d < time.Minute:
		return uiview.Itoa(int(d/time.Second)) + " s"
	case d < time.Hour:
		return uiview.Itoa(int(d/time.Minute)) + " min"
	}
	return uiview.Itoa(int(d/time.Hour)) + " h"
}

func (b *ovBalloons) undoable(u *WindowView, x *ovBalloon) bool {
	if x.kind != ovDiscarded {
		return false
	}
	c, ok := u.State().Card(x.discarded)
	return ok && c.RejectUndoable(u.Now())
}

func (u *WindowView) discardedTold(card core.ApprovalCard) string {
	if core.IsShipCaller(card.Caller) {
		return "Nothing ran"
	}
	if card.Ask && !card.AskTellsDiscard() {
		return u.CardCallee(card) + " was told nothing"
	}
	if card.Ask {
		return u.CardCallee(card) + " is told its request was discarded"
	}
	told := " will be told"
	if card.Delivered {
		told = " was told"
	}
	return u.CardCallee(card) + told + " nothing ran and to ask you before trying again"
}

func (b *ovBalloons) buttons(u *WindowView, gtx layout.Context, v *OverviewView, x *ovBalloon, pinned bool) layout.Dimensions {
	if x.kind == ovDiscarded {
		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.SmallButton(gtx, &x.undoBtn, "overview-balloon-undo:"+BalloonID(x), "Undo", false)
		}))
	}
	if x.undo {
		return u.SmallButton(gtx, &x.undoBtn, "overview-balloon-undo:"+BalloonID(x), "Undo "+u.Hint(keymap.OverviewUndo), false)
	}
	pin := "Pin"
	if pinned {
		pin = "Unpin"
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.SmallButton(gtx, &x.back, "overview-balloon-back:"+string(x.pane), "Back "+u.Hint(keymap.OverviewPrevious), false)
		}),
		kit.Hspace(8),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.SmallButtonKind(gtx, &x.interrupt, "overview-balloon-interrupt:"+string(x.pane), "Interrupt", kit.ButtonTintWork)
		}),
		kit.Hspace(8),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.SmallButton(gtx, &x.pin, "overview-balloon-pin:"+string(x.pane), pin+" "+u.Hint(keymap.OverviewPin), false)
		}),
	)
}

func (b *ovBalloons) liveRows(u *WindowView, gtx layout.Context, x *ovBalloon) layout.Dimensions {
	t := u.Shells()(x.pane)
	tp := &u.Term
	tp.sc = theme.TerminalOf(u.TerminalModeNow())
	tp.Measure(u, gtx)
	rowH := int(math.Ceil(float64(tp.CellH) * ovBalloonScale))
	pad := gtx.Dp(7)
	size := image.Pt(gtx.Constraints.Max.X, ovBalloonRows*rowH+pad+gtx.Dp(5))
	rad := gtx.Dp(8)
	kit.FillRoundRectAt(gtx, image.Rectangle{Max: size}, tp.sc.BG, rad)
	u.Strokes.Rrect(gtx, image.Rectangle{Max: size}, rad, 1, theme.Border)
	if t == nil {
		return layout.Dimensions{Size: size}
	}
	u.TermWatch.Drew(t)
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
		tp.drawRows(u, gtx, sub, &u.Term.State(x.pane).Drawn, nil, nil, false)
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
