package kit

import (
	"image"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *Kit) Choices(gtx layout.Context, members []*widget.Clickable, on int, arrows Arrows) {
	if on < 0 || on >= len(members) {
		on = 0
		if len(members) == 0 {
			return
		}
	}
	at := -1
	u.grouped = append(u.grouped, nil)
	for i, m := range members {
		u.grouped = append(u.grouped, m)
		if i != on {
			u.notChosen = append(u.notChosen, m)
		}
		if at < 0 && gtx.Focused(m) {
			at = i
		}
	}
	if at < 0 {
		for _, m := range members {
			if u.arrowed == event.Tag(m) {
				u.arrowed = nil
			}
		}
		return
	}
	cur := members[at]
	u.ringIn = RingGroup{In: true, Arrows: arrows, Vertical: u.lieVertical(gtx, members)}
	if at == on && u.arrowed == event.Tag(cur) {
		u.arrowed = nil
	}
	for {
		ev, ok := gtx.Event(
			key.Filter{Focus: cur, Name: key.NameTab, Optional: key.ModShift},
			key.Filter{Focus: cur, Name: key.NameLeftArrow},
			key.Filter{Focus: cur, Name: key.NameUpArrow},
			key.Filter{Focus: cur, Name: key.NameRightArrow},
			key.Filter{Focus: cur, Name: key.NameDownArrow},
		)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		switch e.Name {
		case key.NameTab:
			back := e.Modifiers.Contain(key.ModShift)
			u.focusLater = u.pastChoices(gtx, members, back)
			u.tabFrom, u.tabBack = cur, back
			return
		case key.NameLeftArrow, key.NameUpArrow:
			u.stepChoice(gtx, members, at, -1, arrows)
			return
		default:
			u.stepChoice(gtx, members, at, +1, arrows)
			return
		}
	}
	if on >= 0 && on < len(members) && at != on && u.arrowed != event.Tag(cur) && u.inOrder(gtx, members[on]) {
		u.focusLater, u.focusWeak = members[on], true
	}
}

type RingGroup struct {
	In       bool
	Arrows   Arrows
	Vertical bool
}

func (u *Kit) RingGroup() RingGroup { return u.ringInDrawn }

func (u *Kit) lieVertical(gtx layout.Context, members []*widget.Clickable) bool {
	if len(members) < 2 {
		return false
	}
	a, okA := gtx.Source.Origin(members[0])
	b, okB := gtx.Source.Origin(members[1])
	if !okA || !okB {
		return false
	}
	dx, dy := b.X-a.X, b.Y-a.Y
	return dy*dy > dx*dx
}

type Arrows uint8

const (
	ArrowChooses Arrows = iota + 1
	ArrowMoves
)

func (u *Kit) stepChoice(gtx layout.Context, members []*widget.Clickable, at, step int, arrows Arrows) {
	for j := at + step; j >= 0 && j < len(members); j += step {
		if !u.inOrder(gtx, members[j]) {
			continue
		}
		if arrows != ArrowMoves && !u.isGreyedMember(members[j]) {
			u.clickLater = members[j]
		}
		u.arrowed = members[j]
		u.focusLater = members[j]
		return
	}
}

func (u *Kit) inOrder(gtx layout.Context, tag event.Tag) bool {
	u.tabOrder = gtx.Source.FocusOrder(u.tabOrder[:0])
	for _, t := range u.tabOrder {
		if t == tag {
			return true
		}
	}
	return false
}

func (u *Kit) pastChoices(gtx layout.Context, members []*widget.Clickable, back bool) event.Tag {
	order := gtx.Source.FocusOrder(u.tabOrder[:0])
	u.tabOrder = order
	first, last := -1, -1
	for i, t := range order {
		for _, m := range members {
			if t == event.Tag(m) {
				if first < 0 {
					first = i
				}
				last = i
			}
		}
	}
	if first < 0 || len(order) == 0 {
		return nil
	}
	if back {
		return order[(first-1+len(order))%len(order)]
	}
	return order[(last+1)%len(order)]
}

func (u *Kit) SameChoices(a, b event.Tag) bool {
	if a == nil || b == nil {
		return false
	}
	if a == b {
		return true
	}
	hasA, hasB := false, false
	for _, t := range u.drawnGrouped {
		switch t {
		case nil:
			hasA, hasB = false, false
		case a:
			hasA = true
		case b:
			hasB = true
		}
		if hasA && hasB {
			return true
		}
	}
	return false
}

func ChosenOf(on ...bool) int {
	for i, b := range on {
		if b {
			return i
		}
	}
	return -1
}

func (u *Kit) ChoicesIn(gtx layout.Context, clicks []widget.Clickable, on int, arrows Arrows) {
	u.choiceBuf = u.choiceBuf[:0]
	for i := range clicks {
		u.choiceBuf = append(u.choiceBuf, &clicks[i])
	}
	u.Choices(gtx, u.choiceBuf, on, arrows)
}

func Moved(gtx layout.Context, member event.Tag, chosen bool) bool {
	return !chosen && gtx.Source.Focused(member)
}

func (u *Kit) MoveHint(gtx layout.Context, anchor, at image.Point, id, words string) {
	if u.Quiet {
		return
	}
	measure := op.Record(gtx.Ops)
	mgtx := gtx
	mgtx.Constraints = layout.Constraints{Max: image.Pt(gtx.Dp(320), gtx.Dp(600))}
	l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, words)
	l.MaxLines = 6
	dims := u.Surface(mgtx, 4, u.Area(id, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(8).Layout(gtx, l.Layout)
	}))
	box := measure.Stop()
	gap := gtx.Dp(6)
	off := image.Pt(anchor.X+gap, (anchor.Y-dims.Size.Y)/2)
	if _, b, ok := gtx.Source.Focus(); ok && u.WinSize.X > 0 {
		off = KeepInWindow(off, b.Min.Sub(at), dims.Size, anchor, TipRight, u.WinSize, gap)
	}
	place := op.Record(gtx.Ops)
	op.Offset(off).Add(gtx.Ops)
	box.Add(gtx.Ops)
	Defer(gtx, place.Stop())
}
