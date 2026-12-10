package kit

import (
	"image"

	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type keyMark struct{ id, text string }

func (u *Kit) keyLabel(kind, id, text string) string {
	k := keyMark{id, text}
	labels := u.keyLabels[kind]
	if l, ok := labels[k]; ok {
		return l
	}
	if labels == nil {
		labels = map[keyMark]string{}
		if u.keyLabels == nil {
			u.keyLabels = map[string]map[keyMark]string{}
		}
		u.keyLabels[kind] = labels
	}
	l := kind + id + "=" + text
	labels[k] = l
	return l
}

const DigitsAtRest = false

func (u *Kit) KeyDigit(gtx layout.Context, id string, act keymap.Action, lit bool, size image.Point) {
	if !DigitsAtRest || u.DigitOf == nil {
		return
	}
	digit := u.DigitOf(act)
	if digit == "" {
		return
	}
	if u.KeysHeld && u.KeycapOf != nil && !u.KeycapOf(id, act).IsZero() {
		return
	}
	ink := theme.TextDim
	if lit {
		ink = theme.Text
	}
	lgtx := gtx
	lgtx.Constraints.Min = image.Point{}
	m := op.Record(gtx.Ops)
	dims := u.Label(theme.FontUIMedium, theme.TextSizeSmall, ink, digit).Layout(lgtx)
	call := m.Stop()
	inset := gtx.Dp(2)
	defer op.Offset(image.Pt(size.X-dims.Size.X-inset, size.Y-dims.Size.Y+inset)).Push(gtx.Ops).Pop()
	defer clip.Rect{Max: dims.Size}.Push(gtx.Ops).Pop()
	semantic.LabelOp(u.keyLabel("keydigit:", id, digit)).Add(gtx.Ops)
	call.Add(gtx.Ops)
}
