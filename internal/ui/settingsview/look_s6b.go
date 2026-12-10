package settingsview

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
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
	return func(gtx layout.Context) layout.Dimensions {
		type part struct {
			call op.CallOp
			dims layout.Dimensions
		}
		var parts []part
		used := 0
		for _, a := range actions {
			if a == nil {
				continue
			}
			m := op.Record(gtx.Ops)
			g := gtx
			g.Constraints.Min = image.Point{}
			g.Constraints.Max.X = max(gtx.Constraints.Max.X-used, 0)
			d := a(g)
			parts = append(parts, part{m.Stop(), d})
			used += d.Size.X + gtx.Dp(8)
		}
		children := make([]layout.FlexChild, 0, 2*len(parts)+1)
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = image.Point{}
			gtx.Constraints.Max.X = max(gtx.Constraints.Max.X-used, 0)
			if value == nil {
				return layout.Dimensions{}
			}
			return value(gtx)
		}))
		for _, p := range parts {
			children = append(children, kit.Hspace(8), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				p.call.Add(gtx.Ops)
				return p.dims
			}))
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	}
}

func (u *SettingsView) shortField(id string, ed *widget.Editor, width unit.Dp) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		w := gtx.Dp(width)
		gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
		return u.lookEditor(gtx, id, ed, "", true)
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
		mark, markInk, ink := "", theme.TextDim, theme.Text
		switch r {
		case testDone:
			mark, markInk = "✓", uiview.SbGreen()
		case testFailed:
			mark = "✕"
			markInk = theme.Text
		default:
			ink = theme.TextDim
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(u.resultMark(mark, markInk)),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeNote, ink, text)
				l.MaxLines = 2
				return l.Layout(gtx)
			}),
		)
	}
}

func (u *SettingsView) resultMark(mark string, ink color.NRGBA) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if mark == "" {
			return layout.Dimensions{}
		}
		return layout.Inset{Right: 6}.Layout(gtx, u.Label(theme.FontUIBold, theme.TextSizeNote, ink, mark).Layout)
	}
}

func (u *SettingsView) failedLineLead(gtx layout.Context) int {
	gtx.Constraints.Min = image.Point{}
	m := op.Record(gtx.Ops)
	d := u.resultMark("✕", theme.Text)(gtx)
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
