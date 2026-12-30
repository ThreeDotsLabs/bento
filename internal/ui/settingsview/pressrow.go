package settingsview

import (
	"image"
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type PressRow struct {
	ID     string
	Name   string
	Mono   bool
	Named  string
	Tile   layout.Widget
	Words  string
	Ink    kit.Colour
	Tail   []string
	Under  string
	Click  *widget.Clickable
	Button layout.Widget
	Menu   *menus.Menu
	Items  func() []menus.MenuItem
}

const pressRowNarrow unit.Dp = 460

func (u *SettingsView) PressRowView(gtx layout.Context, r PressRow) layout.Dimensions {
	if r.Menu == nil || r.Items == nil {
		return u.pressRow(gtx, r)
	}
	return r.Menu.LayoutLazy(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
		return u.pressRow(gtx, r)
	}, r.Items)
}

func (u *SettingsView) pressRow(gtx layout.Context, r PressRow) layout.Dimensions {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	width := gtx.Constraints.Max.X
	padX, padY := gtx.Dp(lookRowPadX), gtx.Dp(lookRowPadY)
	inner := width - 2*padX
	line := LookLine
	if r.Tile != nil {
		inner -= gtx.Dp(thingTile + thingGap)
		line = 18
	}
	narrow := width < gtx.Dp(pressRowNarrow) || r.Tile != nil

	var btn layout.Dimensions
	var btnCall op.CallOp
	if r.Button != nil {
		m := op.Record(gtx.Ops)
		g := gtx
		g.Constraints.Min = image.Point{}
		g.Constraints.Max.X = inner / 2
		btn = r.Button(g)
		btnCall = m.Stop()
	}
	chevron := u.Label(theme.FontUI, theme.TextSizeTitle, theme.TextDim, "›")
	chevronW := func() int {
		m := op.Record(gtx.Ops)
		g := gtx
		g.Constraints = layout.Constraints{Max: image.Pt(1<<20, 1<<20)}
		w := chevron.Layout(g).Size.X
		m.Stop()
		return w
	}()
	gap := gtx.Dp(10)
	rightLine := line
	if r.Tile != nil {
		rightLine = thingTile
	}
	right := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if r.Button == nil {
					return layout.Dimensions{}
				}
				return layout.Dimensions{Size: image.Pt(gap+btn.Size.X, max(btn.Size.Y, gtx.Dp(rightLine)))}
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: unit.Dp(float32(gap) / gtx.Metric.PxPerDp)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return inMiddle(gtx, gtx.Dp(rightLine), u.Area("press-row-chevron:"+r.ID, chevron.Layout))
				})
			}),
		)
	}
	rightW := gap + chevronW
	if r.Button != nil {
		rightW += gap + btn.Size.X
	}
	nameFont, nameSize := theme.FontUI, theme.TextSize
	if r.Tile != nil {
		nameFont = theme.FontUIMedium
	}
	if r.Mono && r.Tile == nil {
		nameFont, nameSize = theme.FontMono, theme.TextSizeMono
	}
	nameMax := inner / 2
	columns := r.Tile != nil && width >= gtx.Dp(thingColumns)
	switch {
	case columns:
		x, _ := stateColumn(gtx, width-2*padX, rightW)
		nameMax = x - gtx.Dp(thingTile+thingGap) - gtx.Dp(16)
	case narrow:
		nameMax = inner - rightW
	}
	nameW, cut := u.nameWidth(gtx, nameFont, nameSize, r.Name, nameMax)
	if !narrow {
		nameW = max(nameW, min(gtx.Dp(LookLabelColumn), inner*2/5))
	}
	name := func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X, gtx.Constraints.Max.X = nameW, nameW
		l := u.Label(nameFont, nameSize, theme.Text, r.Name)
		l.MaxLines, l.Truncator = 1, "…"
		w := func(gtx layout.Context) layout.Dimensions {
			return inMiddle(gtx, gtx.Dp(line), u.Area("press-row-name:"+r.ID, l.Layout))
		}
		if !cut {
			return w(gtx)
		}
		return u.winTip(gtx, "press-row-name:"+r.ID, r.Name, w)
	}
	tail := func(i int, text string) layout.Widget {
		return u.Area("press-row-tail:"+r.ID+":"+string(rune('0'+i)), func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, text)
			l.MaxLines = 1
			return l.Layout(gtx)
		})
	}
	state := func(gtx layout.Context) layout.Dimensions {
		size := theme.TextSize
		words := u.Area("press-row-words:"+r.ID, func(gtx layout.Context) layout.Dimensions {
			f := theme.FontUI
			if r.Tile != nil {
				f = theme.FontUIMedium
			}
			l := u.Label(f, theme.TextSize, r.Ink, r.Words)
			l.MaxLines = 0
			return l.Layout(gtx)
		})
		if columns {
			col := []layout.FlexChild{layout.Rigid(words)}
			for i := 1; i < len(r.Tail); i++ {
				col = append(col, layout.Rigid(tail(i, r.Tail[i])))
			}
			if r.Under != "" {
				col = append(col, layout.Rigid(u.Area("press-row-under:"+r.ID, u.NoteColour(r.Under, theme.TextDim))))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, col...)
		}
		if r.Tile != nil {
			size = theme.TextSizeNote
		}
		var after, starts []layout.Widget
		for i, t := range r.Tail {
			id := "press-row-tail:" + r.ID + ":" + string(rune('0'+i))
			for _, text := range []string{"· " + t, t} {
				w := u.Area(id, func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, size, theme.TextDim, text)
					l.MaxLines = 0
					return l.Layout(gtx)
				})
				if text == t {
					starts = append(starts, w)
				} else {
					after = append(after, w)
				}
			}
		}
		col := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return flowFacts(gtx, gtx.Dp(5), gtx.Dp(line), words, after, starts)
		})}
		if r.Under != "" {
			col = append(col, kit.Vspace(2), layout.Rigid(u.Area("press-row-under:"+r.ID, u.NoteColour(r.Under, theme.TextDim))))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, col...)
	}

	content := func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: unit.Dp(float32(padY) / gtx.Metric.PxPerDp), Bottom: unit.Dp(float32(padY) / gtx.Metric.PxPerDp),
			Left: unit.Dp(float32(padX) / gtx.Metric.PxPerDp), Right: unit.Dp(float32(padX) / gtx.Metric.PxPerDp)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			if columns {
				stateX, stateW := stateColumn(gtx, gtx.Constraints.Max.X, rightW)
				lead := gtx.Dp(thingTile + thingGap)
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(thingTile), gtx.Dp(thingTile)))
						return r.Tile(gtx)
					}),
					kit.Hspace(thingGap),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						col := []layout.FlexChild{layout.Rigid(name)}
						if len(r.Tail) > 0 {
							col = append(col, layout.Rigid(tail(0, r.Tail[0])))
						}
						w := stateX - lead - gtx.Dp(16)
						gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
						dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx, col...)
						dims.Size.X = w
						return dims
					}),
					kit.Hspace(16),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints = layout.Constraints{Max: image.Pt(stateW, gtx.Constraints.Max.Y)}
						dims := state(gtx)
						dims.Size.X = stateW
						return dims
					}),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						return layout.E.Layout(gtx, right)
					}),
				)
			}
			if r.Tile != nil {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(thingTile), gtx.Dp(thingTile)))
						return r.Tile(gtx)
					}),
					kit.Hspace(thingGap),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(name), kit.Vspace(1), layout.Rigid(state))
					}),
					layout.Rigid(right),
				)
			}
			if narrow {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								d := name(gtx)
								d.Size.X = gtx.Constraints.Max.X
								return d
							}),
							layout.Rigid(right))
					}),
					kit.Vspace(2),
					layout.Rigid(state),
				)
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
				layout.Rigid(name),
				kit.Hspace(14),
				layout.Flexed(1, state),
				layout.Rigid(right),
			)
		})
	}
	m := op.Record(gtx.Ops)
	dims := content(gtx)
	contentCall := m.Stop()
	at := image.Pt(width-padX-chevronW-gap-btn.Size.X, padY+max(gtx.Dp(rightLine)-btn.Size.Y, 0)/2)
	if columns {
		at.Y = (dims.Size.Y - btn.Size.Y) / 2
	}

	c := r.Click
	ringed := func(gtx layout.Context, w layout.Widget) layout.Dimensions { return w(gtx) }
	if cut {
		ringed = func(gtx layout.Context, w layout.Widget) layout.Dimensions {
			t := u.Tip("press-row-ring:" + r.ID)
			d := u.KeyRowArea(gtx, t, gtx.Focused(c), w)
			if t.RingShowing(gtx.Now) {
				l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, r.Name)
				l.MaxLines = 0
				u.TooltipBox(gtx, "tooltip:press-row-ring:"+r.ID, d.Size, kit.TipBelow, 340, l.Layout)
			}
			return d
		}
	}
	row := ringed(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.ringedPressRow(gtx, r.ID, c, dims, contentCall)
	})
	if r.Button != nil {
		st := op.Offset(at).Push(gtx.Ops)
		btnCall.Add(gtx.Ops)
		st.Pop()
	}
	return row
}

func (u *SettingsView) ringedPressRow(gtx layout.Context, id string, c *widget.Clickable, dims layout.Dimensions, contentCall op.CallOp) layout.Dimensions {
	return u.RingedRow(gtx, c, true, func(gtx layout.Context) layout.Dimensions {
		return u.Area("press-row:"+id, func(gtx layout.Context) layout.Dimensions {
			return c.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				switch held := u.Held(c, "press-row:"+id); {
				case gtx.Focused(c):
					kit.GroupRowFace(gtx, dims.Size, kit.GroupChosenFill(true))
				case held || c.Hovered():
					kit.GroupRowFace(gtx, dims.Size, kit.GroupRowOver(held))
				}
				contentCall.Add(gtx.Ops)
				return dims
			})
		})(gtx)
	})
}

func flowFacts(gtx layout.Context, gap, line int, first layout.Widget, after, starts []layout.Widget) layout.Dimensions {
	g := gtx
	g.Constraints.Min = image.Point{}
	type piece struct {
		call op.CallOp
		size image.Point
	}
	lay := func(w layout.Widget) piece {
		m := op.Record(gtx.Ops)
		d := w(g)
		return piece{m.Stop(), d.Size}
	}
	maxW := gtx.Constraints.Max.X
	var lines [][]piece
	cur := []piece{lay(first)}
	x := cur[0].size.X
	for i := range after {
		if p := lay(after[i]); x+gap+p.size.X <= maxW {
			cur, x = append(cur, p), x+gap+p.size.X
			continue
		}
		lines = append(lines, cur)
		p := lay(starts[i])
		cur, x = []piece{p}, p.size.X
	}
	lines = append(lines, cur)
	y, width := 0, 0
	for i, ps := range lines {
		h := 0
		if i == 0 {
			h = line
		}
		for _, p := range ps {
			h = max(h, p.size.Y)
		}
		x := 0
		for _, p := range ps {
			st := op.Offset(image.Pt(x, y+(h-p.size.Y)/2)).Push(gtx.Ops)
			p.call.Add(gtx.Ops)
			st.Pop()
			x += p.size.X + gap
		}
		width, y = max(width, x-gap), y+h
	}
	return layout.Dimensions{Size: image.Pt(width, y)}
}

func (u *SettingsView) nameWidth(gtx layout.Context, f font.Font, size unit.Sp, name string, max int) (int, bool) {
	m := op.Record(gtx.Ops)
	g := gtx
	g.Constraints = layout.Constraints{Max: image.Pt(1<<20, 1<<20)}
	l := u.Label(f, size, theme.Text, strings.TrimSpace(name))
	l.MaxLines = 1
	w := l.Layout(g).Size.X
	m.Stop()
	if w > max {
		return max, true
	}
	return w, false
}

func (u *SettingsView) FoldRowView(gtx layout.Context, c *widget.Clickable, open bool, r LookRow) layout.Dimensions {
	icon := u.Icons().Collapsed
	if open {
		icon = u.Icons().Expanded
	}
	r.Before = func(gtx layout.Context) layout.Dimensions {
		return kit.SmallIconColour(gtx, icon, 14, theme.TextDim)
	}
	m := op.Record(gtx.Ops)
	dims := u.LookRowView(gtx, r)
	call := m.Stop()
	return u.ringedPressRow(gtx, r.ID, c, dims, call)
}

func (u *SettingsView) spaceLinkRow(gtx layout.Context, id, link, space, state, words, line string, c *widget.Clickable) layout.Dimensions {
	m := op.Record(gtx.Ops)
	t := Thing{ID: id, Name: space, Line: line,
		Tile: func(gtx layout.Context) layout.Dimensions { return u.SpaceTileAt(gtx, space, thingTile) },
		Actions: func(gtx layout.Context) layout.Dimensions {
			return kit.SmallIconColour(gtx, u.Icons().Collapsed, 14, theme.TextDim)
		}}
	if state != "" {
		t.After = u.Area(words, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, state).Layout)
	}
	dims := u.ThingView(gtx, t)
	call := m.Stop()
	return u.Area(link, func(gtx layout.Context) layout.Dimensions { return u.ringedPressRow(gtx, id, c, dims, call) })(gtx)
}
