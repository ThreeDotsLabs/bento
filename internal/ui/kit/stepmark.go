package kit

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"golang.org/x/exp/shiny/materialdesign/icons"

	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type StepMark uint8

const (
	StepToCome StepMark = iota
	StepDone
	StepFailed
	StepSkipped
)

var stepIcons = map[StepMark]*widget.Icon{
	StepToCome:  MustIcon(icons.ToggleRadioButtonUnchecked),
	StepDone:    MustIcon(icons.NavigationCheck),
	StepFailed:  MustIcon(icons.NavigationClose),
	StepSkipped: MustIcon(icons.ContentRemove),
}

const StepMarkSize unit.Dp = 14

func (m StepMark) Name() string {
	switch m {
	case StepDone:
		return "done"
	case StepFailed:
		return "failed"
	case StepSkipped:
		return "skipped"
	}
	return "to-come"
}

func StepInk(m StepMark) color.NRGBA {
	switch m {
	case StepDone:
		return theme.PROpen
	case StepFailed:
		return theme.Danger
	case StepSkipped:
		return theme.TextDim
	}
	return theme.TextFaint
}

func DrawStepMark(gtx layout.Context, m StepMark, size unit.Dp) layout.Dimensions {
	return SmallIconColour(gtx, stepIcons[m], size, StepInk(m))
}

func lineMark(text unit.Sp) unit.Dp { return unit.Dp(text) + 2 }

func (u *Kit) OnLine(text unit.Sp, size unit.Dp, mark layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		g := gtx
		g.Constraints = layout.Constraints{Max: image.Pt(1<<15, 1<<15)}
		rec := op.Record(gtx.Ops)
		line := u.Label(theme.FontUI, text, theme.Text, "x").Layout(g.Disabled())
		rec.Stop()
		px := gtx.Dp(size)
		at := op.Offset(image.Pt(0, (line.Size.Y-px)/2)).Push(gtx.Ops)
		mark(gtx)
		at.Pop()
		return layout.Dimensions{Size: image.Pt(max(px, gtx.Constraints.Min.X), line.Size.Y), Baseline: line.Baseline}
	}
}

func (u *Kit) StepMarkOn(text unit.Sp, m StepMark) layout.Widget {
	size := lineMark(text)
	return u.OnLine(text, size, func(gtx layout.Context) layout.Dimensions { return DrawStepMark(gtx, m, size) })
}

func (u *Kit) StepBefore(gtx layout.Context, id string, m StepMark, w layout.Widget) layout.Dimensions {
	return MarkBefore(gtx, StepMarkSize, LabelledBox("step:"+id+":"+m.Name(), func(gtx layout.Context) layout.Dimensions {
		return DrawStepMark(gtx, m, StepMarkSize)
	}), w)
}

func WaitsDot(gtx layout.Context) layout.Dimensions {
	d := gtx.Dp(theme.Dot)
	size := image.Pt(d, d)
	FillEllipse(gtx, image.Rectangle{Max: size}, theme.Batch)
	return layout.Dimensions{Size: size}
}
