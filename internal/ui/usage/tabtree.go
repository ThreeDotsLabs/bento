package usage

import (
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type treeCols struct {
	part, bar, hour, today, budget int
}

const treeRowHeight unit.Dp = 26

const treeNameRoom unit.Dp = 220

const treeBudgetWide unit.Dp = 240

func treeColsOf(gtx layout.Context, w int, lately bool) treeCols {
	c := treeCols{part: gtx.Dp(230), bar: gtx.Dp(160), hour: gtx.Dp(80), today: gtx.Dp(70), budget: gtx.Dp(treeBudgetWide)}
	if !lately {
		c.hour, c.today = 0, 0
	}
	left := func() int {
		return w - gtx.Dp(treeNameRoom) - c.part - c.hour - c.today - c.budget - gtx.Dp(8+16)
	}
	if left() < 0 || w < gtx.Dp(tabNarrow) {
		c.part, c.bar = gtx.Dp(80), 0
	}
	if left() < 0 {
		c.budget = gtx.Dp(170)
	}
	if left() < 0 {
		c.hour = 0
	}
	if left() < 0 {
		c.today = 0
	}
	if left() < 0 {
		c.budget = max(c.budget+left(), gtx.Dp(110))
	}
	if left() > 0 {
		c.budget = min(c.budget+left(), gtx.Dp(treeBudgetWide))
	}
	return c
}

func (t *Tab) treeHead(gtx layout.Context, m *tabModel) layout.Dimensions {
	c := treeColsOf(gtx, gtx.Constraints.Max.X, m.key.rng == RangeThisWeek)
	head := func(text string, w int, right bool) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if w == 0 {
				return layout.Dimensions{}
			}
			gtx.Constraints.Min.X = w
			if !right {
				gtx.Constraints.Max.X = w
			}
			l := t.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, text)
			l.MaxLines = 1
			if right {
				return layout.E.Layout(gtx, l.Layout)
			}
			return l.Layout(gtx)
		})
	}
	return layout.Inset{Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
								layout.Rigid(t.Area("usage:tree-head", t.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.Text, "Who used it").Layout)),
								kit.Hspace(6),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return t.wholeOrNothing(gtx, t.Label(theme.FontUI, theme.TextSizeSmall, theme.TextFaint, "· "+sharesSplit))
								}),
							)
						}),
						kit.Hspace(12),
						head(m.PartHead, c.part, true),
						kit.Hspace(8),
						head("Last hour", c.hour, true),
						head("Today", c.today, true),
						kit.Hspace(16),
						head("Budget", c.budget, false),
					)
				})
			}),
			layout.Rigid(kit.Hline(theme.Border)),
		)
	})
}

func (t *Tab) wholeOrNothing(gtx layout.Context, l material.LabelStyle) layout.Dimensions {
	l.MaxLines = 1
	room := gtx.Constraints.Max.X
	gtx.Constraints.Min.X, gtx.Constraints.Max.X = 0, 1<<20
	rec := op.Record(gtx.Ops)
	dims := l.Layout(gtx)
	call := rec.Stop()
	if dims.Size.X > room {
		return layout.Dimensions{}
	}
	call.Add(gtx.Ops)
	return dims
}

func (t *Tab) fitsWhole(gtx layout.Context, l material.LabelStyle) bool {
	l.MaxLines = 1
	room := gtx.Constraints.Max.X
	gtx.Constraints.Min.X, gtx.Constraints.Max.X = 0, 1<<20
	rec := op.Record(gtx.Ops)
	dims := l.Layout(gtx)
	rec.Stop()
	return dims.Size.X <= room
}

func (t *Tab) treeRow(gtx layout.Context, m *tabModel, i int) layout.Dimensions {
	v := &t.view
	for len(v.rows) < len(m.Tree) {
		v.rows = append(v.rows, widget.Clickable{})
		v.menus = append(v.menus, menus.Menu{})
	}
	r := &m.Tree[i]
	c := treeColsOf(gtx, gtx.Constraints.Max.X, m.key.rng == RangeThisWeek)
	click := &v.rows[i]
	body := func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			size := gtx.Constraints.Min
			pressable := r.Foldable || r.AgentID != ""
			switch {
			case pressable && t.Held(click, r.ID):
				kit.FillRect(gtx, size, theme.Pressed)
			case pressable && click.Hovered():
				kit.FillRect(gtx, size, theme.Hover)
			}
			kit.FillRectAt(gtx, image.Rect(0, size.Y-1, size.X, size.Y), theme.Border)
			return layout.Dimensions{Size: size}
		}, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			gtx.Constraints.Min.Y = 0
			align, top := layout.Middle, 0
			if r.Sub != "" {
				align, top = layout.Start, gtx.Dp(treeSubPadding)
			}
			rec := op.Record(gtx.Ops)
			dims := layout.Flex{Axis: layout.Horizontal, Alignment: align}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return t.treeName(gtx, r) }),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					defer op.Offset(image.Pt(0, top)).Push(gtx.Ops).Pop()
					return lowered(t.treePart(gtx, m, r, c), top)
				}),
				kit.Hspace(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					defer op.Offset(image.Pt(0, top)).Push(gtx.Ops).Pop()
					return lowered(t.treeNumber(gtx, &r.HourCell, c.hour, r.Hour >= 5), top)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					defer op.Offset(image.Pt(0, top)).Push(gtx.Ops).Pop()
					return lowered(t.treeNumber(gtx, &r.TodayCell, c.today, false), top)
				}),
				kit.Hspace(16),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					defer op.Offset(image.Pt(0, top)).Push(gtx.Ops).Pop()
					gtx.Constraints.Min.X, gtx.Constraints.Max.X = c.budget, c.budget
					font := theme.FontUI
					if r.BudgetInk == inkRed {
						font = theme.FontUIMedium
					}
					l := t.Label(font, theme.TextSizeSmall, inkOf(r.BudgetInk), r.Budget)
					l.MaxLines = 1
					if c.budget < gtx.Dp(treeBudgetWide) && r.Budget != "" {
						return lowered(t.Tipped(gtx, r.BudgetTipID, r.Budget, t.Area(r.BudgetID, l.Layout)), top)
					}
					return lowered(t.Area(r.BudgetID, l.Layout)(gtx), top)
				}),
			)
			call := rec.Stop()
			down := 0
			if h := gtx.Dp(treeRowHeight); dims.Size.Y < h {
				down, dims.Size.Y = (h-dims.Size.Y)/2, h
			}
			st := op.Offset(image.Pt(0, down)).Push(gtx.Ops)
			call.Add(gtx.Ops)
			st.Pop()
			return dims
		})
	}
	row := func(gtx layout.Context) layout.Dimensions {
		if !r.Foldable && r.AgentID == "" {
			return t.Area(r.ID, body)(gtx)
		}
		return click.Layout(gtx, kit.Labelled(r.ID, body))
	}
	switch {
	case r.Kind == rowAgent && r.AgentID != "":
		id := r.AgentID
		return v.menus[i].LayoutLazy(t.TabMenus(), gtx, row, func() []menus.MenuItem {
			ag, ok := t.State().Agent(id)
			if !ok {
				return nil
			}
			return t.AgentMenuItems(ag)
		})
	case r.Kind == rowSpace && r.Note == "":
		id := r.Owner
		return v.menus[i].LayoutLazy(t.TabMenus(), gtx, row, func() []menus.MenuItem { return t.SpaceMenuItems(id) })
	case r.Kind == rowWorktree && r.Note == "":
		id := r.Owner
		return v.menus[i].LayoutLazy(t.TabMenus(), gtx, row, func() []menus.MenuItem { return t.WorktreeMenuItems(gtx, id) })
	}
	return row(gtx)
}

func lowered(d layout.Dimensions, top int) layout.Dimensions {
	d.Size.Y += top
	return d
}

const (
	treeCaretBox   unit.Dp = 16
	treeSwatch     unit.Dp = 9
	treeSwatchGap  unit.Dp = 7
	treeSubPadding unit.Dp = 4
)

func fromWordsRow(r *treeRow) bool {
	return r.Kind == rowItself || r.Kind == rowOutside || r.Kind == rowSource
}

func headRow(r *treeRow) bool {
	return r.Kind == rowSpace || r.Kind == rowOutside && r.Foldable
}

func (t *Tab) treeName(gtx layout.Context, r *treeRow) layout.Dimensions {
	name := func(gtx layout.Context) layout.Dimensions {
		if r.Sub == "" {
			return t.treeNameLine(gtx, r)
		}
		return layout.Inset{Top: treeSubPadding, Bottom: treeSubPadding}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return t.treeNameLine(gtx, r) }),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					left := unit.Dp(18*r.Depth) + treeCaretBox + treeSwatch + treeSwatchGap
					return layout.Inset{Left: left}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						l := t.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, r.Sub)
						l.MaxLines = 2
						return t.Area(r.ID+":sub", l.Layout)(gtx)
					})
				}),
			)
		})
	}
	if r.Tip == "" {
		return name(gtx)
	}
	return t.Tipped(gtx, r.TipID, r.Tip, t.Area(r.ID+":name", name))
}

func (t *Tab) treeNameLine(gtx layout.Context, r *treeRow) layout.Dimensions {
	return layout.Inset{Left: unit.Dp(18 * r.Depth)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				size := image.Pt(gtx.Dp(treeCaretBox), gtx.Dp(treeCaretBox))
				if !r.Foldable {
					return layout.Dimensions{Size: size}
				}
				caret := "▾"
				if r.Folded {
					caret = "▸"
				}
				gtx.Constraints.Min = size
				return layout.Center.Layout(gtx, t.Label(theme.FontUI, theme.TextSizeSmall, theme.TextFaint, caret).Layout)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				switch r.Kind {
				case rowAgent:
					return layout.Inset{Right: 7}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return t.DotSized(gtx, r.Status, false, theme.DotSmall)
					})
				case rowWorktree:
					return layout.Dimensions{}
				}
				sz := gtx.Dp(treeSwatch)
				t.swatch(gtx, image.Pt(sz, sz), gtx.Dp(2), r.Colour)
				return layout.Dimensions{Size: image.Pt(sz+gtx.Dp(treeSwatchGap), sz)}
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				font, c := theme.FontUI, theme.Text
				switch {
				case headRow(r):
					font = theme.FontUIMedium
				case r.Kind == rowOther || r.Note != "":
					c = theme.TextDim
				}
				room := gtx.Constraints.Max.X
				if r.Note != "" {
					room -= gtx.Dp(52)
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Max.X = max(room, 0)
						l := t.Label(font, theme.TextSizeSmall, c, r.Label)
						l.MaxLines = 1
						if fromWordsRow(r) {
							l.MaxLines = 2
						}
						return l.Layout(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if r.Note == "" {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: 8}.Layout(gtx, t.Area(r.ID+":note", t.Label(theme.FontUI, theme.TextSizeNote, theme.TextFaint, r.Note).Layout))
					}),
				)
			}),
		)
	})
}

func (t *Tab) treePart(gtx layout.Context, m *tabModel, r *treeRow, c treeCols) layout.Dimensions {
	gtx.Constraints.Min.X, gtx.Constraints.Max.X = c.part, c.part
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if c.bar == 0 {
				return layout.Dimensions{}
			}
			h := gtx.Dp(6)
			size := image.Pt(c.bar, h)
			kit.FillRoundRect(gtx, size, theme.BorderLight, h/2)
			if m.MaxPart > 0 && r.Part > 0 {
				w := max(int(float64(c.bar)*r.Part/m.MaxPart), h)
				t.swatch(gtx, image.Pt(w, h), h/2, r.Colour)
			}
			return layout.Dimensions{Size: size}
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			font := theme.FontUI
			if headRow(r) {
				font = theme.FontUIMedium
			}
			return layout.E.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return t.cell(gtx, &r.PartCell, t.Label(font, theme.TextSizeSmall, theme.Text, r.PartCell.Text))
			})
		}),
	)
}

func (t *Tab) cell(gtx layout.Context, c *treeCell, l material.LabelStyle) layout.Dimensions {
	if c.ID == "" {
		return l.Layout(gtx)
	}
	return t.Tipped(gtx, c.TipID, c.Tip, t.Area(c.ID, l.Layout))
}

func (t *Tab) treeNumber(gtx layout.Context, cell *treeCell, w int, burns bool) layout.Dimensions {
	if w == 0 {
		return layout.Dimensions{}
	}
	gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
	c, font := theme.TextFaint, theme.FontUI
	if cell.ID != "" {
		c = theme.Text
		if burns {
			c, font = theme.StatusColor(core.Working), theme.FontUIMedium
		}
	}
	return layout.E.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return t.cell(gtx, cell, t.Label(font, theme.TextSizeSmall, c, cell.Text))
	})
}

func seriesColour(i int) color.NRGBA {
	switch {
	case i == colourOther:
		return theme.PerfOther
	case i == colourItself:
		return theme.UsageItself
	case i == colourMore:
		return theme.TextFaint
	case i == colourBefore:
		return withAlpha(theme.TextFaint, 0x30)
	case i >= 0 && i < len(theme.PerfSeries):
		return theme.PerfSeries[i]
	}
	return theme.PerfOther
}

func (t *Tab) swatch(gtx layout.Context, size image.Point, radius, colour int) {
	kit.FillRoundRect(gtx, size, seriesColour(colour), radius)
	if colour != colourBefore {
		return
	}
	area := image.Rectangle{Max: size}
	hatch(gtx, area, theme.TextFaint)
	t.Strokes.Rrect(gtx, area, radius, 1, theme.TextFaint)
}

func hatch(gtx layout.Context, area image.Rectangle, c color.NRGBA) {
	defer clip.Rect(area).Push(gtx.Ops).Pop()
	step, h := gtx.Dp(4), area.Dy()
	var p clip.Path
	p.Begin(gtx.Ops)
	for x := area.Min.X - h; x < area.Max.X; x += step {
		p.MoveTo(f32.Pt(float32(x), float32(area.Max.Y)))
		p.LineTo(f32.Pt(float32(x+h), float32(area.Min.Y)))
	}
	paint.FillShape(gtx.Ops, c, clip.Stroke{Path: p.End(), Width: float32(gtx.Dp(1))}.Op())
}
