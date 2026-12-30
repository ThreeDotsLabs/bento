package settingsview

import (
	"image"

	"gioui.org/font"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const (
	thingTile unit.Dp = 28
	thingGap  unit.Dp = 12
)

type Thing struct {
	ID         string
	Tile       layout.Widget
	Name       string
	NameMono   bool
	Beside     string
	BesideMono bool
	State      string
	StateUnder string
	Ink        kit.Colour
	StateW     layout.Widget
	After      layout.Widget
	Actions    layout.Widget
	Line       string
	Problem    string
	LineW      layout.Widget
	More       layout.Widget
	Caution    bool
	Grey       string
}

func StateBad() kit.Colour   { return theme.Danger }
func StateWaits() kit.Colour { return uiview.SbAmber() }
func StateFine() kit.Colour  { return theme.TextDim }

const (
	thingColumns    unit.Dp = 620
	thingNarrow     unit.Dp = 440
	thingStateLeast unit.Dp = 108
)

func stateColumn(gtx layout.Context, inner, end int) (x, w int) {
	gap := gtx.Dp(16)
	if end > 0 {
		end += gap
	}
	x = inner * 58 / 100
	if room := inner - end - x; room < gtx.Dp(thingStateLeast) {
		x = max(inner-end-gtx.Dp(thingStateLeast), inner/3)
	}
	return x, max(inner-end-x, 0)
}

func (u *SettingsView) ThingView(gtx layout.Context, t Thing) layout.Dimensions {
	ink := theme.Text
	if t.Grey != "" {
		ink = theme.TextFaint
	}
	f, size := theme.FontUIMedium, theme.TextSize
	if t.NameMono {
		f, size = theme.FontMono, theme.TextSizeMono
	}
	name := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !t.Caution {
					return layout.Dimensions{}
				}
				return layout.Inset{Right: 5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.Caution(gtx, "setting:"+t.ID, kit.CautionSizeSmall)
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.Label(f, size, ink, t.Name)
				l.MaxLines = 1
				return kit.LabelledBox("setting-label:"+t.ID, l.Layout)(gtx)
			}),
		)
	}
	beside := func(gtx layout.Context) layout.Dimensions {
		bf := theme.FontUI
		if t.BesideMono {
			bf = theme.FontMono
		}
		if t.After == nil {
			return u.middleCut(gtx, "setting-sub:"+t.ID, bf, theme.TextSizeNote, theme.TextDim, t.Beside)
		}
		if t.Beside == "" {
			return t.After(gtx)
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = gtx.Constraints.Max.X * 2 / 3
				return u.middleCut(gtx, "setting-sub:"+t.ID, bf, theme.TextSizeNote, theme.TextDim, t.Beside)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 6, Right: 6}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextFaint, "·").Layout)
			}),
			layout.Flexed(1, t.After),
		)
	}
	hasState := t.State != "" || t.StateW != nil
	state := func(gtx layout.Context) layout.Dimensions {
		if t.StateW != nil {
			return t.StateW(gtx)
		}
		return u.StateWords(gtx, t.ID+":words", t.State, t.StateUnder, t.Ink)
	}
	words := func(column bool) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			children := []layout.FlexChild{layout.Rigid(name)}
			if t.Beside != "" || t.After != nil {
				children = append(children, kit.Vspace(2), layout.Rigid(beside))
			}
			if hasState && !column {
				children = append(children, kit.Vspace(2), layout.Rigid(state))
			}
			switch {
			case t.LineW != nil:
				children = append(children, kit.Vspace(3), layout.Rigid(t.LineW))
			case t.Problem != "":
				children = append(children, kit.Vspace(3), layout.Rigid(u.Area("settings-problem:"+t.ID, u.NoteColour(t.Problem, theme.Danger))))
			case t.Grey != "":
				children = append(children, kit.Vspace(3), layout.Rigid(u.Area("setting-grey:"+t.ID, u.NoteColour(t.Grey, theme.TextDim))))
			case t.Line != "":
				children = append(children, kit.Vspace(3), layout.Rigid(u.Area("setting-line:"+t.ID, u.NoteColour(t.Line, theme.TextDim))))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		}
	}
	return u.Area("setting-row:"+t.ID, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		noteKind(gtx, "thing", t.ID)
		narrow := gtx.Constraints.Max.X < gtx.Dp(thingNarrow)
		column := hasState && gtx.Constraints.Max.X >= gtx.Dp(thingColumns)
		return layout.Inset{Top: lookRowPadY, Bottom: lookRowPadY, Left: lookRowPadX, Right: lookRowPadX}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			lead := thingTile
			if t.Tile == nil {
				lead = 0
			}
			row := func(gtx layout.Context) layout.Dimensions {
				var acts layout.Dimensions
				var actsCall op.CallOp
				if t.Actions != nil && !narrow {
					m := op.Record(gtx.Ops)
					g := gtx
					g.Constraints.Min = image.Point{}
					acts = t.Actions(g)
					actsCall = m.Stop()
				}
				inner := gtx.Constraints.Max.X
				stateX, stateW := stateColumn(gtx, inner, acts.Size.X)
				children := []layout.FlexChild{}
				before := 0
				if t.Tile != nil {
					before = gtx.Dp(thingTile + thingGap)
					children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(thingTile), gtx.Dp(thingTile)))
						return t.Tile(gtx)
					}), kit.Hspace(thingGap))
				}
				wide := inner - before
				switch {
				case column:
					wide = stateX - gtx.Dp(16) - before
				case acts.Size.X > 0:
					wide -= acts.Size.X + gtx.Dp(16)
				}
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints = layout.Constraints{Min: image.Pt(wide, 0), Max: image.Pt(wide, gtx.Constraints.Max.Y)}
					dims := InMiddle(gtx, gtx.Dp(max(lead, LookLine)), words(column))
					dims.Size.X = wide
					return dims
				}))
				if column {
					children = append(children, kit.Hspace(16), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints = layout.Constraints{Max: image.Pt(stateW, gtx.Constraints.Max.Y)}
						dims := state(gtx)
						dims.Size.X = stateW
						return dims
					}))
				}
				if acts.Size.X > 0 {
					children = append(children, kit.Hspace(16), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						actsCall.Add(gtx.Ops)
						return acts
					}))
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
			}
			under := func(w layout.Widget) layout.Widget {
				return func(gtx layout.Context) layout.Dimensions {
					in := unit.Dp(0)
					if t.Tile != nil {
						in = thingTile + thingGap
					}
					return layout.Inset{Left: in, Top: 10}.Layout(gtx, w)
				}
			}
			children := []layout.FlexChild{layout.Rigid(row)}
			if t.Actions != nil && narrow {
				children = append(children, layout.Rigid(under(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min = image.Point{}
					return t.Actions(gtx)
				})))
			}
			if t.More != nil {
				children = append(children, layout.Rigid(under(t.More)))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})
	})(gtx)
}

func noteKind(gtx layout.Context, kind, id string) {
	defer clip.Rect{Max: image.Pt(1, 1)}.Push(gtx.Ops).Pop()
	semantic.LabelOp("setting-" + kind + ":" + id).Add(gtx.Ops)
}

func (u *SettingsView) StateWords(gtx layout.Context, id, words, under string, ink kit.Colour) layout.Dimensions {
	first := func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontUIMedium, theme.TextSize, ink, words)
		l.MaxLines = 2
		return u.Area(id, l.Layout)(gtx)
	}
	if under == "" {
		return first(gtx)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(first), kit.Vspace(1), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, under)
		l.MaxLines = 2
		return u.Area(id+":under", l.Layout)(gtx)
	}))
}

func (u *SettingsView) middleCut(gtx layout.Context, id string, f font.Font, size unit.Sp, ink kit.Colour, s string) layout.Dimensions {
	fits := func(s string) bool {
		m := op.Record(gtx.Ops)
		g := gtx
		g.Constraints = layout.Constraints{Max: image.Pt(1<<20, 1<<20)}
		w := u.Label(f, size, ink, s).Layout(g).Size.X
		m.Stop()
		return w <= gtx.Constraints.Max.X
	}
	if fits(s) {
		return u.Area(id, u.Label(f, size, ink, s).Layout)(gtx)
	}
	r := []rune(s)
	lo, hi := 0, len(r)
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if fits(string(r[:mid-mid/2]) + "…" + string(r[len(r)-mid/2:])) {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	if lo < 6 {
		return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 0)}
	}
	cut := string(r[:lo-lo/2]) + "…" + string(r[len(r)-lo/2:])
	return u.winTip(gtx, id, s, u.Label(f, size, ink, cut).Layout)
}

func Actions(ws ...layout.Widget) layout.Widget {
	var children []layout.FlexChild
	for _, w := range ws {
		if w == nil {
			continue
		}
		if len(children) > 0 {
			children = append(children, kit.Hspace(8))
		}
		children = append(children, layout.Rigid(w))
	}
	if len(children) == 0 {
		return nil
	}
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	}
}

func (u *SettingsView) Monogram(name string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions { return u.Kit.Monogram(gtx, name, thingTile) }
}

func (u *SettingsView) IconMark(icon string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions { return kit.IconTile(gtx, icon, thingTile) }
}

type Hero struct {
	ID     string
	Tile   layout.Widget
	Title  string
	TitleW layout.Widget
	Ink    kit.Colour
	Under  layout.Widget
	Action layout.Widget
	Line   layout.Widget
}

const heroTile unit.Dp = 40

func (u *SettingsView) HeroIcon(icon string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions { return kit.IconTile(gtx, icon, heroTile) }
}

func (u *SettingsView) HeroView(gtx layout.Context, h Hero) layout.Dimensions {
	return u.Area(h.ID, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.UniformInset(lookRowPadX).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if h.Tile == nil {
						return layout.Dimensions{}
					}
					return layout.Inset{Right: 14}.Layout(gtx, h.Tile)
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					children := []layout.FlexChild{
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if h.TitleW != nil {
								return h.TitleW(gtx)
							}
							ink := theme.Text
							if h.Ink.A != 0 {
								ink = h.Ink
							}
							l := u.Label(theme.FontUIBold, theme.TextSizeTitle, ink, h.Title)
							l.MaxLines = 0
							return u.Area(h.ID+":title", l.Layout)(gtx)
						}),
					}
					if h.Under != nil {
						children = append(children, kit.Vspace(3), layout.Rigid(h.Under))
					}
					if h.Line != nil {
						children = append(children, kit.Vspace(4), layout.Rigid(h.Line))
					}
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if h.Action == nil {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: 16}.Layout(gtx, h.Action)
				}),
			)
		})
	})(gtx)
}

type Col struct {
	Head       string
	W          unit.Dp
	Flex       float32
	Mono       bool
	Dim        bool
	End, Wraps bool
}

type TableRow struct {
	ID          string
	Cells       []string
	Find, Named string
	Sub         string
	Inks        map[int]kit.Colour
	CellW       map[int]layout.Widget
	Line        string
	LineW       layout.Widget
	Caution     bool
	Tips        map[int]string
	End         layout.Widget
}

const (
	tableRowH      unit.Dp = 32
	tableControlH  unit.Dp = 40
	tableTwoH      unit.Dp = 50
	tableHeadH     unit.Dp = 30
	tableFlexLeast unit.Dp = 150
)

func tableStacks(gtx layout.Context, cols []Col) bool {
	need := 2 * lookRowPadX
	for i, c := range cols {
		if i > 0 {
			need += 16
		}
		if c.Flex > 0 {
			need += tableFlexLeast
		} else {
			need += c.W
		}
	}
	return gtx.Constraints.Max.X < gtx.Dp(need)
}

func tableLine(gtx layout.Context, cols []Col, h unit.Dp, end layout.Widget, cell func(gtx layout.Context, i int) layout.Dimensions) layout.Dimensions {
	return layout.Inset{Left: lookRowPadX, Right: lookRowPadX}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		gtx.Constraints.Min.Y = gtx.Dp(h)
		children := make([]layout.FlexChild, 0, 2*len(cols)+1)
		for i, c := range cols {
			if i > 0 {
				children = append(children, kit.Hspace(16))
			}
			w := func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X, gtx.Constraints.Min.Y = gtx.Constraints.Max.X, 0
				if !c.End {
					dims := cell(gtx, i)
					dims.Size.X = max(dims.Size.X, gtx.Constraints.Min.X)
					return dims
				}
				return layout.E.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min = image.Point{}
					return cell(gtx, i)
				})
			}
			if c.Flex > 0 {
				children = append(children, layout.Flexed(c.Flex, w))
				continue
			}
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(c.W))
				return w(gtx)
			}))
		}
		if end != nil {
			children = append(children, kit.Hspace(16), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min = image.Point{}
				return end(gtx)
			}))
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	})
}

func (u *SettingsView) TableHead(gtx layout.Context, cols []Col) layout.Dimensions {
	if tableStacks(gtx, cols) {
		return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 0)}
	}
	return u.tableHeads(gtx, cols)
}

func (u *SettingsView) tableHeads(gtx layout.Context, cols []Col) layout.Dimensions {
	return tableLine(gtx, cols, tableHeadH, nil, func(gtx layout.Context, i int) layout.Dimensions {
		if cols[i].Head == "" {
			return layout.Dimensions{}
		}
		l := u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, cols[i].Head)
		l.MaxLines = 1
		return l.Layout(gtx)
	})
}

func wordsColumn(cols []Col) int {
	for i, c := range cols {
		if c.Flex > 0 || !c.Mono && !c.Dim {
			return i
		}
	}
	return 0
}

func (u *SettingsView) tableCell(gtx layout.Context, cols []Col, r TableRow, i int) layout.Dimensions {
	if w := r.CellW[i]; w != nil {
		return w(gtx)
	}
	c := cols[i]
	f, size, ink := theme.FontUI, theme.TextSize, theme.Text
	if c.Mono {
		f, size = theme.FontMono, theme.TextSizeMono
	}
	if c.Dim {
		ink = theme.TextDim
	}
	if own, ok := r.Inks[i]; ok {
		ink = own
	}
	if i >= len(r.Cells) || r.Cells[i] == "" {
		return layout.Dimensions{}
	}
	text := func(gtx layout.Context) layout.Dimensions {
		l := u.Label(f, size, ink, r.Cells[i])
		l.MaxLines = 1
		if c.Wraps {
			l.MaxLines = 2
		}
		return u.Area(r.ID+":"+c.Head, l.Layout)(gtx)
	}
	if tip := r.Tips[i]; tip != "" {
		plain := text
		text = func(gtx layout.Context) layout.Dimensions {
			wide := gtx.Constraints.Min.X
			gtx.Constraints.Min.X = 0
			d := u.winTip(gtx, r.ID+":"+c.Head+":tip", tip, plain)
			d.Size.X = max(d.Size.X, wide)
			return d
		}
	}
	if i == 0 && r.Sub != "" {
		name := text
		text = func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(name), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.middleCut(gtx, r.ID+":sub", theme.FontUI, theme.TextSizeNote, theme.TextDim, r.Sub)
			}))
		}
	}
	if !r.Caution || i != wordsColumn(cols) {
		return text(gtx)
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Right: 5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.Caution(gtx, "setting:"+r.ID, kit.CautionSizeSmall)
			})
		}),
		layout.Flexed(1, text),
	)
}

func (u *SettingsView) TableRowView(gtx layout.Context, cols []Col, r TableRow) layout.Dimensions {
	return u.Area("setting-row:"+r.ID, func(gtx layout.Context) layout.Dimensions {
		noteKind(gtx, "table", r.ID)
		if tableStacks(gtx, cols) {
			return u.tableRowStacked(gtx, cols, r)
		}
		h := tableRowH
		switch {
		case r.Sub != "":
			h = tableTwoH
		case len(r.CellW) > 0 || r.End != nil:
			h = tableControlH
		}
		line := func(gtx layout.Context) layout.Dimensions {
			return tableLine(gtx, cols, h, r.End, func(gtx layout.Context, i int) layout.Dimensions { return u.tableCell(gtx, cols, r, i) })
		}
		under := r.LineW
		if under == nil && r.Line != "" {
			under = u.Area("setting-line:"+r.ID, u.NoteColour(r.Line, theme.TextDim))
		}
		if under == nil {
			return line(gtx)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(line),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				in := lookRowPadX
				for _, c := range cols[:wordsColumn(cols)] {
					in += c.W + 16
				}
				return layout.Inset{Left: in, Right: lookRowPadX, Bottom: 8}.Layout(gtx, under)
			}),
		)
	})(gtx)
}

func (u *SettingsView) tableRowStacked(gtx layout.Context, cols []Col, r TableRow) layout.Dimensions {
	return layout.Inset{Left: lookRowPadX, Right: lookRowPadX, Top: lookRowPadY, Bottom: lookRowPadY}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		var words, drawn []layout.Widget
		for i := range cols {
			w := func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min = image.Point{}
				return u.tableCell(gtx, cols, r, i)
			}
			switch {
			case r.CellW[i] != nil:
				drawn = append(drawn, w)
			case i < len(r.Cells) && r.Cells[i] != "":
				words = append(words, w)
			}
		}
		if r.End != nil {
			drawn = append(drawn, r.End)
		}
		children := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions { return flowLines(gtx, 12, 2, 0, words) })}
		if r.LineW != nil {
			children = append(children, kit.Vspace(4), layout.Rigid(r.LineW))
		} else if r.Line != "" {
			children = append(children, kit.Vspace(4), layout.Rigid(u.Area("setting-line:"+r.ID, u.NoteColour(r.Line, theme.TextDim))))
		}
		if len(drawn) > 0 {
			children = append(children, kit.Vspace(6), layout.Rigid(func(gtx layout.Context) layout.Dimensions { return flowLines(gtx, 8, 6, 0, drawn) }))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (u *SettingsView) factView(gtx layout.Context, r LookRow) layout.Dimensions {
	return u.Area("setting-row:"+r.ID, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		noteKind(gtx, "fact", r.ID)
		return layout.Inset{Top: 5, Bottom: 5, Left: lookRowPadX, Right: lookRowPadX}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			inner := gtx.Constraints.Max.X
			col := min(gtx.Dp(LookLabelColumn), inner*2/5)
			value := r.Control
			if r.Says != "" || value == nil {
				l := u.Label(theme.FontUI, theme.TextSize, theme.Text, r.Says)
				l.MaxLines, l.LineHeightScale = 0, theme.Leading
				says := u.Area("setting-says:"+r.ID, l.Layout)
				value = says
				if r.Control != nil {
					value = stacked(6, says, r.Control)
				}
			}
			if gtx.Constraints.Max.X < gtx.Dp(thingNarrow) {
				name := u.Label(theme.FontUI, theme.TextSize, theme.TextDim, r.Label)
				line := r.LineW
				if line == nil && r.Line != "" {
					line = u.Area("setting-line:"+r.ID, u.NoteColour(r.Line, theme.TextDim))
				}
				return stacked(2, kit.LabelledBox("setting-label:"+r.ID, name.Layout), value, line)(gtx)
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X, gtx.Constraints.Max.X = col, col
							return layout.Inset{Right: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								name := func(gtx layout.Context) layout.Dimensions {
									l := u.Label(theme.FontUI, theme.TextSize, theme.TextDim, r.Label)
									l.MaxLines = 2
									return kit.LabelledBox("setting-label:"+r.ID, l.Layout)(gtx)
								}
								if !r.Caution {
									return name(gtx)
								}
								return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										return layout.Inset{Right: 5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
											return u.Caution(gtx, "setting:"+r.ID, kit.CautionSizeSmall)
										})
									}),
									layout.Rigid(name),
								)
							})
						}),
						kit.Hspace(lookRowGap),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min = image.Point{}
							return value(gtx)
						}),
					)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					line := r.LineW
					if line == nil {
						if r.Line == "" {
							return layout.Dimensions{}
						}
						line = u.Area("setting-line:"+r.ID, u.NoteColour(r.Line, theme.TextDim))
					}
					return layout.Inset{Top: 2, Left: unit.Dp(float32(col)/gtx.Metric.PxPerDp) + lookRowGap}.Layout(gtx, line)
				}),
			)
		})
	})(gtx)
}
