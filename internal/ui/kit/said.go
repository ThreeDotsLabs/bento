package kit

import (
	"image"
	"image/color"
	"strings"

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
		return u.TermBlock(gtx, Term{ID: "said-by:" + by, By: by, Lines: line})
	}
}

func (u *Kit) SaidLabel(by string) material.LabelStyle {
	return u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, by+" said:")
}

func (u *Kit) SaidLine(line string, maxLines int) material.LabelStyle {
	l := u.TermLabel(line)
	l.MaxLines, l.Truncator = maxLines, "…"
	return l
}

func (u *Kit) SaidTerm(id, words string, maxLines int) layout.Widget {
	sentence := func(id, words string) layout.Widget {
		l := u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, words)
		l.MaxLines, l.LineHeightScale = 0, theme.Leading
		return LabelledBox(id, l.Layout)
	}
	if strings.HasSuffix(words, " said nothing.") {
		return sentence(id, words)
	}
	bentos, programs := said.Split(words)
	by, line, named := strings.Cut(programs, " said: ")
	if !named || strings.ContainsAny(bentos+by, "\n") || strings.Contains(by, ":") {
		bentos, by, line = "", "", words
	}
	return func(gtx layout.Context) layout.Dimensions {
		rows := make([]layout.FlexChild, 0, 3)
		if bentos != "" {
			rows = append(rows, layout.Rigid(sentence(id+":bento", bentos)), Vspace(6))
		}
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.TermBlock(gtx, Term{ID: id + ":block", By: by, Lines: LabelledBox(id, u.SaidLine(line, maxLines).Layout)})
		}))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	}
}
