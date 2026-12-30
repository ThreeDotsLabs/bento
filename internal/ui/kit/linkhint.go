package kit

import (
	"image"

	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type LinkWay struct{ Keys, Words string }

func LinkKeys() (cmd, alt string) {
	if keymap.Shortcut() == key.ModCommand {
		if keymap.KeyWords() {
			return "Cmd", "Opt+Cmd"
		}
		return "⌘", "⌥⌘"
	}
	return "Ctrl", "Ctrl+Alt"
}

func LinkHintAt(box image.Point, x, top, bottom, gap, pad int, size image.Point) image.Point {
	y := top - gap - box.Y
	if y < 0 {
		y = bottom + gap
	}
	x = max(min(x, size.X-pad-box.X), pad)
	return image.Pt(x, y)
}

func (u *Kit) LinkHintChip(gtx layout.Context, id string, ways []LinkWay, lit int) layout.Dimensions {
	return u.Surface(gtx, gtx.Dp(theme.Radius), func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 7, Right: 7, Top: 2, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.LinkHintWays(gtx, id, ways, lit)
		})
	})
}

func (u *Kit) LinkHintWays(gtx layout.Context, id string, ways []LinkWay, lit int) layout.Dimensions {
	children := make([]layout.FlexChild, 0, 2*len(ways))
	for i, w := range ways {
		if i > 0 {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 6, Right: 6}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextFaint, "·").Layout)
			}))
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.linkHintHalf(gtx, id, w, lit, i)
		}))
	}
	return layout.Flex{Alignment: layout.Baseline}.Layout(gtx, children...)
}

func (u *Kit) linkHintHalf(gtx layout.Context, id string, w LinkWay, lit, i int) layout.Dimensions {
	keyInk, wordInk := theme.Text, theme.TextDim
	switch {
	case lit == i:
		wordInk = theme.Text
	case lit >= 0:
		keyInk, wordInk = theme.TextFaint, theme.TextFaint
	}
	keys := u.Label(theme.FontUI, theme.TextSizeSmall, keyInk, w.Keys).Layout
	if keymap.Shortcut() != key.ModCommand {
		keys = LabelledBox(id+"-key:"+w.Keys, linkHintKeycap(keys))
	}
	m := op.Record(gtx.Ops)
	dims := layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
		layout.Rigid(keys),
		layout.Rigid(layout.Spacer{Width: unit.Dp(4)}.Layout),
		layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, wordInk, w.Words).Layout),
	)
	call := m.Stop()
	defer clip.Rect{Max: dims.Size}.Push(gtx.Ops).Pop()
	semantic.LabelOp(id + ":" + w.Keys + " " + w.Words).Add(gtx.Ops)
	semantic.SelectedOp(lit == i).Add(gtx.Ops)
	call.Add(gtx.Ops)
	return dims
}

func linkHintKeycap(keys layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				KeyFace(gtx, gtx.Constraints.Min)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 4, Right: 4}.Layout(gtx, keys)
			},
		)
	}
}
