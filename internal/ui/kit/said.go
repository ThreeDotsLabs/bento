package kit

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *Kit) Said(size unit.Sp, ink color.NRGBA, sentence, saidID string, maxLines int) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		bentos, programs, two := u.saidStyles(size, ink, sentence)
		if !two {
			bentos.MaxLines = maxLines
			return bentos.Layout(gtx)
		}
		var first layout.Dimensions
		if bentos.Text != "" {
			first = bentos.Layout(gtx)
		}
		programs.MaxLines = maxLines
		defer op.Offset(image.Pt(0, first.Size.Y)).Push(gtx.Ops).Pop()
		second := LabelBox(gtx, saidID, programs.Layout)
		baseline := second.Baseline
		if bentos.Text != "" {
			baseline = second.Size.Y + first.Baseline
		}
		return layout.Dimensions{Size: image.Pt(max(first.Size.X, second.Size.X), first.Size.Y+second.Size.Y), Baseline: baseline}
	}
}

func (u *Kit) saidStyles(size unit.Sp, ink color.NRGBA, sentence string) (bentos, programs material.LabelStyle, two bool) {
	b, p := said.Split(sentence)
	bentos = u.Label(theme.FontUI, size, ink, b)
	bentos.MaxLines = 0
	if p == "" {
		return bentos, programs, false
	}
	programs = u.Label(theme.FontMono, min(size, theme.TextSizeSmall), ink, p)
	programs.MaxLines, programs.Truncator = 0, "…"
	return bentos, programs, true
}

func (u *Kit) SaidBy(by string, line layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(u.SaidLabel(by).Layout),
			Hspace(6),
			layout.Flexed(1, line),
		)
	}
}

func (u *Kit) SaidLabel(by string) material.LabelStyle {
	return u.Label(theme.FontUIMedium, theme.TextSize, theme.Text, by+" said:")
}

func (u *Kit) SaidLine(line string, maxLines int) material.LabelStyle {
	l := u.Label(theme.FontMono, theme.TextSizeMono, theme.TextDim, line)
	l.MaxLines, l.Truncator = maxLines, "…"
	return l
}
