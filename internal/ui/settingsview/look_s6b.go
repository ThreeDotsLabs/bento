package settingsview

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *SettingsView) dimLink(gtx layout.Context, c *widget.Clickable, id, text string) layout.Dimensions {
	return u.LinkWith(gtx, c, id, text, theme.TextSizeNote, theme.TextDim, theme.Text, theme.Text)
}

func (u *SettingsView) plainWords(id, text string, dim bool) layout.Widget {
	ink := theme.Text
	if dim {
		ink = theme.TextDim
	}
	return func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontUI, theme.TextSize, ink, text)
		l.MaxLines = 2
		if id == "" {
			return l.Layout(gtx)
		}
		return u.Area(id, l.Layout)(gtx)
	}
}

func besides(value layout.Widget, actions ...layout.Widget) layout.Widget {
	return Apart(value, actions...)
}

func Apart(value layout.Widget, actions ...layout.Widget) layout.Widget {
	acts := Actions(actions...)
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Point{}
		if acts == nil {
			if value == nil {
				return layout.Dimensions{}
			}
			return value(gtx)
		}
		m := op.Record(gtx.Ops)
		act := acts(gtx)
		call := m.Stop()
		if value == nil {
			call.Add(gtx.Ops)
			return act
		}
		width, gap := gtx.Constraints.Max.X, gtx.Dp(lookRowGap)
		room := width - act.Size.X - gap
		if room < gtx.Dp(apartLeast) {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(value),
				kit.Vspace(6),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					call.Add(gtx.Ops)
					return act
				}),
			)
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = room
				return value(gtx)
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 0)}
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				call.Add(gtx.Ops)
				return act
			}),
		)
	}
}

const apartLeast unit.Dp = 120

func (u *SettingsView) shortField(id string, ed *widget.Editor, width unit.Dp) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		w := gtx.Dp(width)
		gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
		return u.lookEditor(gtx, id, ed, "", kit.FieldNumber)
	}
}

type testResult uint8

const (
	testNone testResult = iota
	testDone
	testFailed
)

func (u *SettingsView) resultLine(text string, r testResult) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		ink := theme.Text
		if r == testNone {
			ink = theme.TextDim
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(u.resultMark(r)),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeNote, ink, text)
				l.MaxLines = 2
				return l.Layout(gtx)
			}),
		)
	}
}

func (u *SettingsView) resultMark(r testResult) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		mark := kit.StepDone
		switch r {
		case testNone:
			return layout.Dimensions{}
		case testFailed:
			mark = kit.StepFailed
		}
		return layout.Inset{Right: 6}.Layout(gtx, kit.LabelledBox("result:"+mark.Name(), u.StepMarkOn(theme.TextSizeNote, mark)))
	}
}

func (u *SettingsView) failedLineLead(gtx layout.Context) int {
	gtx.Constraints.Min = image.Point{}
	m := op.Record(gtx.Ops)
	d := u.resultMark(testFailed)(gtx)
	m.Stop()
	return d.Size.X
}

func testResultOf(t core.AccountTest) testResult {
	if t.OK && !t.Limited {
		return testDone
	}
	return testFailed
}

func (u *SettingsView) switchLine(id string, b *widget.Bool, words string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.Switch(gtx, id, b) }),
			kit.Hspace(10),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSize, theme.Text, words)
				l.MaxLines = 3
				return l.Layout(gtx)
			}),
		)
	}
}
