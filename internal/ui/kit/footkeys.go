package kit

import (
	"image"
	"image/color"
	"strings"

	"gioui.org/gesture"
	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type FootKey struct {
	ID         string
	Keys, Word string
	Short      string
	Dim        bool
	Press      bool
}

func FootKeyOf(id, word string, names ...key.Name) FootKey {
	var keys strings.Builder
	for _, n := range names {
		keys.WriteString(keymap.KeyWord(n))
	}
	return FootKey{ID: id, Keys: keys.String(), Word: word}
}

func FootChord(id, word string, c keymap.Chord) FootKey {
	return FootKey{ID: id, Keys: c.String(), Word: word}
}

func FootEsc(word string) FootKey {
	return FootKey{ID: "esc", Keys: keymap.KeyWord(key.NameEscape), Word: word, Press: true}
}

func FootSays(words string) FootKey { return FootKey{ID: "says", Word: words} }

const footSep unit.Dp = 6

func (u *Kit) FootKeys(gtx layout.Context, place string) layout.Dimensions {
	if u.FootOf == nil {
		return layout.Dimensions{}
	}
	return u.FootKeysOf(gtx, place, u.FootOf(place))
}

func (u *Kit) FootRoom(place string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		room := gtx.Constraints.Max.X
		gtx.Constraints.Min.X = 0
		gtx.Constraints.Max.X = max(0, room-gtx.Dp(theme.Pad))
		dims := u.FootKeys(gtx, place)
		return layout.Dimensions{Size: image.Pt(room, dims.Size.Y)}
	}
}

func (u *Kit) FootWidth(gtx layout.Context, place string) int {
	if u.FootOf == nil {
		return 0
	}
	keys := u.FootOf(place)
	free := gtx
	free.Constraints = layout.Constraints{Max: image.Pt(1<<20, gtx.Constraints.Max.Y)}
	width := func(w layout.Widget) int {
		m := op.Record(gtx.Ops)
		dims := w(free)
		m.Stop()
		return dims.Size.X
	}
	sep := width(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: footSep, Right: footSep}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextFaint, "·").Layout)
	})
	total := 0
	for i, k := range keys {
		total += width(func(gtx layout.Context) layout.Dimensions { return u.footKey(gtx, place, k) })
		if i > 0 {
			total += sep
		}
	}
	return total
}

func (u *Kit) FootKeysOf(gtx layout.Context, place string, keys []FootKey) layout.Dimensions {
	if len(keys) == 0 {
		return layout.Dimensions{}
	}
	room := gtx.Constraints.Max.X
	free := gtx
	free.Constraints = layout.Constraints{Max: image.Pt(1<<20, gtx.Constraints.Max.Y)}
	record := func(w layout.Widget) (op.CallOp, image.Point) {
		m := op.Record(gtx.Ops)
		dims := w(free)
		return m.Stop(), dims.Size
	}
	sepCall, sep := record(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: footSep, Right: footSep}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextFaint, "·").Layout)
	})
	moreCall, more := record(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: footSep}.Layout(gtx, u.Label(theme.FontUIMedium, theme.TextSizeNote, theme.TextDim, "…").Layout)
	})
	type item struct {
		call op.CallOp
		size image.Point
		keep bool
	}
	items := make([]item, len(keys))
	total, h := 0, max(sep.Y, more.Y)
	for i := range keys {
		call, size := record(func(gtx layout.Context) layout.Dimensions { return u.footKey(gtx, place, keys[i]) })
		items[i] = item{call: call, size: size, keep: true}
		total += size.X
		if i > 0 {
			total += sep.X
		}
		h = max(h, size.Y)
	}
	cut := total > room
	if cut {
		total += more.X
		last := len(items) - 1
		if short := keys[last]; short.Short != "" {
			short.Word = short.Short
			call, size := record(func(gtx layout.Context) layout.Dimensions { return u.footKey(gtx, place, short) })
			total += size.X - items[last].size.X
			items[last] = item{call: call, size: size, keep: true}
		}
		for i := last - 1; i >= 0 && total > room; i-- {
			items[i].keep = false
			total -= items[i].size.X + sep.X
		}
		if total > room {
			return layout.Dimensions{}
		}
	}
	return LabelBox(gtx, "foot-keys:"+place, func(gtx layout.Context) layout.Dimensions {
		x := 0
		put := func(call op.CallOp, size image.Point) {
			t := op.Offset(image.Pt(x, (h-size.Y)/2)).Push(gtx.Ops)
			call.Add(gtx.Ops)
			t.Pop()
			x += size.X
		}
		first := true
		for _, it := range items {
			if !it.keep {
				continue
			}
			if !first {
				put(sepCall, sep)
			}
			first = false
			put(it.call, it.size)
		}
		if cut {
			put(moreCall, more)
		}
		return layout.Dimensions{Size: image.Pt(x, h)}
	})
}

func (u *Kit) footKey(gtx layout.Context, place string, k FootKey) layout.Dimensions {
	id := "foot-keys:" + place + ":" + k.ID
	keyInk, wordInk := theme.Text, theme.TextDim
	if k.Dim {
		keyInk, wordInk = theme.TextFaint, theme.TextFaint
	}
	words := func(gtx layout.Context) layout.Dimensions {
		if k.Keys == "" {
			return u.Label(theme.FontUI, theme.TextSizeNote, wordInk, k.Word).Layout(gtx)
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return footCap(gtx, u, k.Keys, keyInk) }),
			layout.Rigid(layout.Spacer{Width: footCapGap}.Layout),
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, wordInk, k.Word).Layout),
		)
	}
	switch {
	case k.Dim:
		return LabelBox(gtx, id+":dim", words)
	case !k.Press:
		return LabelBox(gtx, id, words)
	}
	c := u.footBtn(id)
	for {
		e, ok := c.Update(gtx.Source)
		if !ok {
			break
		}
		if e.Kind == gesture.KindClick && u.FootPress != nil {
			u.FootPress(place, k.ID)
		}
	}
	m := op.Record(gtx.Ops)
	dims := words(gtx)
	call := m.Stop()
	if c.Hovered() || c.Pressed() {
		x, y := gtx.Dp(theme.PadSmall), gtx.Dp(2)
		FillRoundRectAt(gtx, image.Rect(-x, -y, dims.Size.X+x, dims.Size.Y+y), ToolFill(false, c.Pressed()), ButtonRadius(gtx))
	}
	defer clip.Rect{Max: dims.Size}.Push(gtx.Ops).Pop()
	semantic.LabelOp(id).Add(gtx.Ops)
	c.Add(gtx.Ops)
	call.Add(gtx.Ops)
	return dims
}

const (
	footCapSide unit.Dp = 4
	footCapRise unit.Dp = 2
	footCapGap  unit.Dp = 5
)

func footCap(gtx layout.Context, u *Kit, keys string, ink color.NRGBA) layout.Dimensions {
	m := op.Record(gtx.Ops)
	lg := gtx
	lg.Constraints.Min = image.Point{}
	label := u.Label(theme.FontUIMedium, theme.TextSizeNote, ink, keys)
	label.MaxLines = 1
	dims := label.Layout(lg)
	call := m.Stop()
	side, rise := gtx.Dp(footCapSide), gtx.Dp(footCapRise)
	size := image.Pt(dims.Size.X+2*side, dims.Size.Y+2*rise)
	size.X = max(size.X, size.Y)
	KeyFace(gtx, size)
	at := op.Offset(image.Pt((size.X-dims.Size.X)/2, rise)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	at.Pop()
	return layout.Dimensions{Size: size, Baseline: rise + dims.Baseline}
}

func (u *Kit) FootHeight(gtx layout.Context) int {
	m := op.Record(gtx.Ops)
	free := gtx
	free.Constraints = layout.Constraints{Max: image.Pt(1<<20, gtx.Constraints.Max.Y)}
	dims := footCap(free, u, keymap.KeyWord(key.NameReturn), theme.Text)
	m.Stop()
	return dims.Size.Y
}

func (u *Kit) footBtn(id string) *gesture.Click {
	c, ok := u.footBtns[id]
	if !ok {
		if u.footBtns == nil {
			u.footBtns = map[string]*gesture.Click{}
		}
		c = &gesture.Click{}
		u.footBtns[id] = c
	}
	return c
}
