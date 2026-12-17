package kit

import (
	"image"
	"image/color"
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *Kit) TitleLink(gtx layout.Context, c *widget.Clickable, id, title, number string) layout.Dimensions {
	gtx.Constraints.Min = image.Point{}
	dims := c.Layout(gtx, LabelledBox(id, func(gtx layout.Context) layout.Dimensions {
		held, over := u.Held(c, id), c.Hovered()
		ink := StateFill(theme.Text, theme.Accent, theme.AccentPressed, held, over)
		measure := func(f font.Font, ink color.NRGBA, text string) (layout.Dimensions, op.CallOp) {
			m := op.Record(gtx.Ops)
			mg := gtx
			mg.Constraints = layout.Constraints{Max: image.Pt(1<<20, gtx.Constraints.Max.Y)}
			l := u.Label(f, theme.TextSizeTitle, ink, text)
			l.MaxLines = 1
			d := l.Layout(mg)
			return d, m.Stop()
		}
		num, numCall := measure(theme.FontUI, theme.TextDim, number)
		gap, maxX := gtx.Dp(theme.PadSmall), gtx.Constraints.Max.X
		words := strings.Fields(title)
		lines := []string{title}
		if d, _ := measure(theme.FontUIBold, ink, title); d.Size.X+gap+num.Size.X > maxX && len(words) > 1 {
			first := 1
			for first < len(words) {
				if d, _ := measure(theme.FontUIBold, ink, strings.Join(words[:first+1], " ")); d.Size.X > maxX {
					break
				}
				first++
			}
			if first < len(words) {
				lines = []string{strings.Join(words[:first], " "), strings.Join(words[first:], " ")}
			}
		}
		y, w, lastX, lastBase := 0, 0, 0, 0
		for i, line := range lines {
			lg := gtx
			lg.Constraints = layout.Constraints{Max: image.Pt(maxX, gtx.Constraints.Max.Y)}
			if i == len(lines)-1 {
				lg.Constraints.Max.X = max(maxX-gap-num.Size.X, maxX/2)
			}
			l := u.Label(theme.FontUIBold, theme.TextSizeTitle, ink, line)
			l.MaxLines = 1
			st := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
			d := l.Layout(lg)
			st.Pop()
			lastX, lastBase = d.Size.X, y+d.Size.Y-d.Baseline
			y += d.Size.Y
			w = max(w, d.Size.X)
		}
		x := lastX + gap
		st := op.Offset(image.Pt(x, lastBase-(num.Size.Y-num.Baseline))).Push(gtx.Ops)
		numCall.Add(gtx.Ops)
		st.Pop()
		size := image.Pt(max(w, x+num.Size.X), y)
		LinkCursor(gtx.Ops)
		return layout.Dimensions{Size: size}
	}))
	u.RingLine(gtx, c, dims.Size)
	return dims
}

func (u *Kit) HeadLink(gtx layout.Context, c *widget.Clickable, id string, glyph *widget.Icon, glyphInk color.NRGBA, words string) layout.Dimensions {
	gtx.Constraints.Min = image.Point{}
	dims := c.Layout(gtx, LabelledBox(id, func(gtx layout.Context) layout.Dimensions {
		held, over := u.Held(c, id), c.Hovered()
		ink := StateFill(theme.TextDim, theme.Text, theme.Text, held, over)
		dims := layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if glyph == nil {
					return layout.Dimensions{}
				}
				return SmallIconColour(gtx, glyph, theme.IconInline, glyphInk)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if words == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: 3}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, ink, words).Layout)
			}),
		)
		LinkCursor(gtx.Ops)
		return dims
	}))
	u.RingLine(gtx, c, dims.Size)
	return dims
}
