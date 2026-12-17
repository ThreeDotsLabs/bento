package asksheet

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func RowPadX() unit.Dp { return rowPadX }

const GroupGap = groupGap

const (
	sheetPadX      unit.Dp = 20
	sheetPadTop    unit.Dp = 20
	sheetPadBottom unit.Dp = 16
	rowPadX        unit.Dp = 14
	rowPadY        unit.Dp = 10
)

func groupRadius(gtx layout.Context) int {
	return gtx.Dp(theme.RadiusGroup)
}

func groupFill() color.NRGBA {
	return kit.GroupFill()
}

func hairFill() color.NRGBA {
	return kit.GroupHair()
}

const groupGap unit.Dp = 8

const CornerLift unit.Dp = 4

var HeadIcon func(gtx layout.Context, a *Ask, side int) bool

func AlertTitleSize() unit.Sp {
	return 15
}

func (s *Sheet) headTitle(m *menus.Menus, gtx layout.Context, a *Ask) layout.Dimensions {
	side := unit.Dp(0)
	if a.Fold || a.Close {
		side = 30
	}
	title := m.Area(kit.CmpOr(a.TitleID, a.ID+":title"), para(m, theme.FontUIBold, AlertTitleSize(), theme.Text, a.Title))
	reason := func(gtx layout.Context) layout.Dimensions {
		switch {
		case a.Words != nil && (a.Reason != "" || a.Fact != ""):
			return a.Words(gtx)
		case a.Reason != "" && a.ReasonMono && a.By != "":
			return m.SaidBy(a.By, m.Area(a.ID+":reason", m.SaidLine(a.Reason, 0).Layout))(gtx)
		case a.Reason != "":
			words := "“" + a.Reason + "”"
			if a.By != "" {
				words += " · " + a.By
			}
			if a.ReasonMono {
				return m.Area(a.ID+":reason", para(m, theme.FontMono, theme.TextSizeMono, theme.TextDim, words))(gtx)
			}
			return m.Area(a.ID+":reason", para(m, theme.FontUI, theme.TextSize, theme.TextDim, words))(gtx)
		case a.Fact != "":
			return m.Area(a.ID+":reason", para(m, theme.FontUI, theme.TextSize, theme.TextDim, a.Fact))(gtx)
		}
		return layout.Dimensions{}
	}
	said := a.Reason != "" || a.Fact != ""
	words := func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !a.Caution {
				return title(gtx)
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 2, Right: 7}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return m.Caution(gtx, a.ID, kit.CautionSize)
					})
				}),
				layout.Flexed(1, title),
			)
		})}
		if a.Due != "" {
			children = append(children, kit.Vspace(4), layout.Rigid(m.Area(a.ID+":due", para(m, theme.FontUI, theme.TextSize, theme.Batch, a.Due))))
		}
		if said {
			children = append(children, kit.Vspace(4), layout.Rigid(reason))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
	mark := func(px unit.Dp) (op.CallOp, bool) {
		if HeadIcon == nil {
			return op.CallOp{}, false
		}
		rec := op.Record(gtx.Ops)
		ok := HeadIcon(gtx, a, gtx.Dp(px))
		return rec.Stop(), ok
	}
	const markSide unit.Dp = 32
	call, has := op.CallOp{}, false
	if !IsInPage(gtx) {
		call, has = mark(markSide)
	}
	body := func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		children := make([]layout.FlexChild, 0, 3)
		if has {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				px := gtx.Dp(markSide)
				call.Add(gtx.Ops)
				return layout.Dimensions{Size: image.Pt(px, px)}
			}), kit.Hspace(12))
		}
		children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Right: side}.Layout(gtx, words)
		}))
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	}
	if !a.Fold && !a.Close {
		return body(gtx)
	}
	ic, tip := m.Icons().Hide, "Fold"
	if a.Close {
		ic, tip = m.Icons().Close, ""
	}
	return layout.Stack{Alignment: layout.NE}.Layout(gtx,
		layout.Stacked(body),
		layout.Stacked(func(gtx layout.Context) layout.Dimensions {
			defer op.Offset(image.Pt(gtx.Dp(3), -gtx.Dp(CornerLift))).Push(gtx.Ops).Pop()
			btn := func(gtx layout.Context) layout.Dimensions {
				return m.IconButton(gtx, &s.fold, a.ID+":fold", ic, false, 22)
			}
			if tip == "" {
				return btn(gtx)
			}
			return m.Tipped(gtx, "tooltip:"+a.ID+":fold", tip, btn)
		}),
	)
}

func RowGroups(gtx layout.Context, n int, ticks bool, before func(i int) bool, row func(gtx layout.Context, i int) layout.Dimensions) layout.Dimensions {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	var groups []layout.FlexChild
	for start := 0; start < n; {
		end := start + 1
		for end < n && (before == nil || !before(end)) {
			end++
		}
		from, to := start, end
		if from > 0 {
			groups = append(groups, kit.Vspace(groupGap))
		}
		groups = append(groups, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return Group(gtx, func(gtx layout.Context) layout.Dimensions {
				children := make([]layout.FlexChild, 0, 2*(to-from))
				for i := from; i < to; i++ {
					if i > from {
						children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return Hair(gtx, ticks) }))
					}
					children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return row(gtx, i) }))
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
			})
		}))
		start = end
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, groups...)
}

func Group(gtx layout.Context, content layout.Widget) layout.Dimensions {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	rec := op.Record(gtx.Ops)
	dims := content(gtx)
	call := rec.Stop()
	kit.FillRoundRect(gtx, dims.Size, groupFill(), groupRadius(gtx))
	call.Add(gtx.Ops)
	return dims
}

func kindsBreak(rows []Row) func(i int) bool {
	return func(i int) bool { return i > 0 && rows[i].KindMono != rows[i-1].KindMono }
}

func FootLine(gtx layout.Context, w int) {
	_, _, x := pads(gtx)
	px := gtx.Dp(x)
	kit.FillRectAt(gtx, image.Rect(-px, 0, w+px, max(gtx.Dp(1), 1)), hairFill())
}
