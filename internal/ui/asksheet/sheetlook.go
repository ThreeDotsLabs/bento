package asksheet

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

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

func failBadge(gtx layout.Context, side int) {
	d, ring := gtx.Dp(15), gtx.Dp(2)
	at := image.Pt(side-d+gtx.Dp(4), side-d+gtx.Dp(4))
	kit.FillEllipse(gtx, image.Rectangle{Min: at, Max: at.Add(image.Pt(d, d))}.Inset(-ring), theme.Popup)
	kit.FillEllipse(gtx, image.Rectangle{Min: at, Max: at.Add(image.Pt(d, d))}.Inset(gtx.Dp(3)), color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff})
	defer op.Offset(at).Push(gtx.Ops).Pop()
	kit.FailMark(gtx, d)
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
			return m.Area(a.ID+":reason", sentences(m, theme.FontUI, theme.TextSize, theme.TextDim, words))(gtx)
		case a.Fact != "":
			return m.Area(a.ID+":reason", sentences(m, theme.FontUI, theme.TextSize, theme.TextDim, a.Fact))(gtx)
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
					return layout.Inset{Top: 1, Right: 7}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return m.Caution(gtx, a.ID, kit.CautionSize)
					})
				}),
				layout.Flexed(1, title),
			)
		})}
		if a.Due != "" {
			children = append(children, kit.Vspace(4), layout.Rigid(m.Area(a.ID+":due", sentences(m, theme.FontUI, theme.TextSize, theme.Batch, a.Due))))
		}
		if said {
			children = append(children, kit.Vspace(4), layout.Rigid(reason))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
	call, has := op.CallOp{}, false
	if !IsInPage(gtx) && HeadIcon != nil {
		rec := op.Record(gtx.Ops)
		has = HeadIcon(gtx, a, gtx.Dp(markSide))
		if has && (a.News == NewsFailed || a.Failed) {
			side := image.Pt(gtx.Dp(markSide), gtx.Dp(markSide))
			m.Area(a.ID+":mark:failed", func(layout.Context) layout.Dimensions { return layout.Dimensions{Size: side} })(gtx)
			failBadge(gtx, side.X)
		}
		call = rec.Stop()
	}
	body := func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		align := layout.Middle
		if said || a.Due != "" {
			align = layout.Start
		}
		children := make([]layout.FlexChild, 0, 3)
		if has {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				px := gtx.Dp(markSide)
				call.Add(gtx.Ops)
				return layout.Dimensions{Size: image.Pt(px, px)}
			}), kit.Hspace(markGap))
		}
		children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			said := func(gtx layout.Context) layout.Dimensions { return layout.Inset{Right: side}.Layout(gtx, words) }
			if !a.Close || align == layout.Start || !has {
				return said(gtx)
			}
			rec := op.Record(gtx.Ops)
			dims := said(gtx)
			call := rec.Stop()
			lift := max((gtx.Dp(markSide)-dims.Size.Y)/2, 0)
			defer op.Offset(image.Pt(0, lift)).Push(gtx.Ops).Pop()
			call.Add(gtx.Ops)
			dims.Size.Y += lift
			return dims
		}))
		if a.Close {
			align = layout.Start
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: align}.Layout(gtx, children...)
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

func FoldRow(m *menus.Menus, gtx layout.Context, c *widget.Clickable, id, words, sub string, open bool) layout.Dimensions {
	icon := "caret-right"
	if open {
		icon = "caret-down"
	}
	return m.RingedRow(gtx, c, false, func(gtx layout.Context) layout.Dimensions {
		return c.Layout(gtx, kit.Labelled(id, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Inset{Top: rowPadY, Bottom: rowPadY, Left: rowPadX, Right: rowPadX}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						px := gtx.Dp(theme.IconChevron)
						gtx.Constraints = layout.Exact(image.Pt(px, px))
						if kit.NamedIcon == nil || kit.NamedIcon(icon) == nil {
							return layout.Dimensions{Size: gtx.Constraints.Max}
						}
						return kit.DrawIcon(gtx, kit.NamedIcon(icon), theme.TextDim)
					}),
					kit.Hspace(8),
					layout.Rigid(m.Label(theme.FontUI, theme.TextSize, theme.Text, words).Layout),
					kit.Hspace(8),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						if sub == "" {
							return layout.Dimensions{}
						}
						l := m.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, sub)
						l.MaxLines = 1
						return l.Layout(gtx)
					}),
				)
			})
		}))
	})
}
