package kit

import (
	"image"
	"image/color"
	"slices"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type KeyPlace uint8

const (
	KeyOnCorner KeyPlace = iota
	KeyOnFoot
	KeyOnTopRight
)

type heldKey struct {
	id       string
	cap      keymap.Keycap
	place    KeyPlace
	on, at   image.Rectangle
	text     op.CallOp
	textSize image.Point
}

func (u *Kit) HeldKey(gtx layout.Context, id string, act keymap.Action, size image.Point, place KeyPlace) {
	if !u.KeysHeld || u.KeycapOf == nil || act == "" {
		return
	}
	c := u.KeycapOf(id, act)
	if c.IsZero() {
		return
	}
	for i := range u.heldKeys {
		if u.heldKeys[i].id == id {
			return
		}
	}
	probe := u.Tag(u.keyLabel("keyprobe:", id, ""))
	pass := pointer.PassOp{}.Push(gtx.Ops)
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	event.Op(gtx.Ops, probe)
	area.Pop()
	pass.Pop()
	shown, on, ok := gtx.Source.Shown(probe)
	if !ok {
		u.KeysMissed = true
		return
	}
	if shown != on {
		return
	}
	u.heldKeys = append(u.heldKeys, heldKey{id: id, cap: c, place: place, on: on})
}

func (u *Kit) DropHeldKeys() { u.heldKeys, u.KeysMissed = u.heldKeys[:0], false }

const (
	keycapHeight = 16
	keycapSide   = 3
	keycapLeast  = 14
	keycapGap    = 2
)

func KeycapGround(whole bool) color.NRGBA {
	if whole {
		return theme.Mix(theme.Surface, theme.Text, 0.08)
	}
	return theme.Mix(theme.SurfaceRaised, theme.Text, 0.08)
}

func (u *Kit) LayoutHeldKeys(gtx layout.Context) {
	keys := u.heldKeys
	defer u.DropHeldKeys()
	if len(keys) == 0 {
		return
	}
	for i := range keys {
		u.measureHeldKey(gtx, &keys[i])
	}
	keys = spreadKeys(keys, image.Rectangle{Max: u.WinSize}.Inset(gtx.Dp(keycapGap)), gtx.Dp(keycapGap))
	for i := range keys {
		k := &keys[i]
		kind := "keycap:"
		if k.cap.Whole {
			kind = "keycap-whole:"
		}
		t := op.Offset(k.at.Min).Push(gtx.Ops)
		area := clip.Rect{Max: k.at.Size()}.Push(gtx.Ops)
		semantic.LabelOp(u.keyLabel(kind, k.id, k.cap.String())).Add(gtx.Ops)
		FillRoundRect(gtx, k.at.Size(), KeycapGround(k.cap.Whole), min(gtx.Dp(4), k.at.Dy()/2))
		in := op.Offset(k.at.Size().Sub(k.textSize).Div(2)).Push(gtx.Ops)
		k.text.Add(gtx.Ops)
		in.Pop()
		area.Pop()
		t.Pop()
	}
}

func (u *Kit) measureHeldKey(gtx layout.Context, k *heldKey) {
	ink, leadInk := theme.Text, theme.TextDim
	if k.cap.Whole {
		ink, leadInk = theme.TextDim, theme.TextFaint
	}
	lgtx := gtx
	lgtx.Constraints = layout.Constraints{Max: image.Pt(1<<16, 1<<16)}
	m := op.Record(gtx.Ops)
	dims := layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(lgtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if k.cap.Lead == "" {
				return layout.Dimensions{}
			}
			return u.Label(theme.FontUI, theme.TextSizeSmall, leadInk, k.cap.Lead).Layout(gtx)
		}),
		layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSizeSmall, ink, k.cap.Key).Layout),
	)
	k.text, k.textSize = m.Stop(), dims.Size
	size := image.Pt(max(dims.Size.X+2*gtx.Dp(keycapSide), gtx.Dp(keycapLeast)), gtx.Dp(keycapHeight))
	var min image.Point
	switch {
	case k.place == KeyOnFoot:
		min = image.Pt(k.on.Max.X-size.X, k.on.Max.Y-size.Y/2)
	case k.place == KeyOnTopRight:
		min = image.Pt(k.on.Max.X-size.X-gtx.Dp(4), k.on.Min.Y+gtx.Dp(4))
	case size.X*4 > k.on.Dx()*3:
		min = image.Pt((k.on.Min.X+k.on.Max.X-size.X)/2, k.on.Max.Y-gtx.Dp(5))
	default:
		min = image.Pt(k.on.Max.X+gtx.Dp(2)-size.X, k.on.Max.Y+gtx.Dp(3)-size.Y)
	}
	k.at = image.Rectangle{Min: min, Max: min.Add(size)}
}

func spreadKeys(keys []heldKey, win image.Rectangle, gap int) []heldKey {
	meets := func(a, b image.Rectangle) bool {
		return a.Min.X < b.Max.X+gap && b.Min.X < a.Max.X+gap && a.Min.Y < b.Max.Y+gap && b.Min.Y < a.Max.Y+gap
	}
	for i := range keys {
		r := keys[i].at
		r = r.Add(image.Pt(min(0, win.Max.X-r.Max.X), min(0, win.Max.Y-r.Max.Y)))
		r = r.Add(image.Pt(max(0, win.Min.X-r.Min.X), max(0, win.Min.Y-r.Min.Y)))
		keys[i].at = r
	}
	slices.SortStableFunc(keys, func(a, b heldKey) int {
		if d := a.on.Min.X - b.on.Min.X; d != 0 {
			return d
		}
		return a.at.Min.X - b.at.Min.X
	})
	for i := range keys {
		for moved := true; moved; {
			moved = false
			for j := 0; j < i; j++ {
				if meets(keys[i].at, keys[j].at) {
					keys[i].at = keys[i].at.Add(image.Pt(keys[j].at.Max.X+gap-keys[i].at.Min.X, 0))
					moved = true
				}
			}
		}
	}
	slices.SortStableFunc(keys, func(a, b heldKey) int { return b.at.Max.X - a.at.Max.X })
	for i := range keys {
		if over := keys[i].at.Max.X - win.Max.X; over > 0 {
			keys[i].at = keys[i].at.Sub(image.Pt(over, 0))
		}
		for moved := true; moved; {
			moved = false
			for j := 0; j < i; j++ {
				if meets(keys[i].at, keys[j].at) {
					keys[i].at = keys[i].at.Sub(image.Pt(keys[i].at.Max.X+gap-keys[j].at.Min.X, 0))
					moved = true
				}
			}
		}
	}
	kept := keys[:0]
	for _, k := range keys {
		ok := k.at.In(win)
		for i := 0; ok && i < len(kept); i++ {
			ok = !meets(k.at, kept[i].at)
		}
		if ok {
			kept = append(kept, k)
		}
	}
	return kept
}
