package asksheet

import (
	"image"
	"image/color"

	"gioui.org/font"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type Ask struct {
	ID, TitleID      string
	Title            string
	Caution          bool
	Reason, By, Fact string
	ReasonMono       bool
	Words            layout.Widget
	Rows             []Row
	WellID           string
	Well             layout.Widget
	No, Other, Yes   Button
	More             []Item
	Dots             []Item
	Link             Button
	Fold             bool
	Then             []Then
	Lit              string
	Deaf             bool
	Warn             string
}

type Button struct {
	ID       string
	Label    string
	Chord    string
	ChordOff bool
	Kind     kit.ButtonKind
	Off      string
	Busy     bool
	Click    *widget.Clickable
}

type Item struct {
	ID, Label string
	Line      string
	Hint      string
	Caution   bool
	Off       bool
	Danger    bool
	Ticked    bool
}

type Then struct {
	ID, Title string
	Caution   bool
}

type Row struct {
	ID            string
	Kind          string
	KindMono      bool
	KindLost      bool
	Prefix, Value string
	Mono          bool
	Aside         string
	AsideClick    *widget.Clickable
	Sub           string
	SubClick      *widget.Clickable
	Tick          *widget.Bool
	Mark          Mark
	Caution       bool
	Any           bool
	Click         *widget.Clickable
	Field         layout.Widget
	Check         Check
	Facts         []Fact
	Below         layout.Widget
	Faint         bool
}

type Check struct {
	Click *widget.Clickable
	On    bool
}

type Fact struct {
	ID, Kind, Value     string
	Lost, Caution, Mono bool
}

type Mark uint8

const (
	MarkNone Mark = iota
	MarkRan
	MarkFailed
	MarkSkipped
)

type PressKind uint8

const (
	PressNone PressKind = iota
	PressNo
	PressYes
	PressOther
	PressMore
	PressDots
	PressLink
	PressThen
	PressFold
)

type Press struct {
	Kind PressKind
	ID   string
}

type Sheet struct {
	no, other, yes, arrow, dots, fold, link widget.Clickable
	moreMenu, dotsMenu                      menus.Menu
	then                                    []widget.Clickable
	picked                                  Press
	list                                    widget.List
	firstRow                                int
	Shrink                                  int
	col                                     Column
	footY                                   int
}

func (s *Sheet) MoreLit() string { return s.moreMenu.LitID() }

const (
	PadX      unit.Dp = 18
	PadTop    unit.Dp = 16
	PadBottom unit.Dp = 14
	Gap       unit.Dp = 12
	Radius    unit.Dp = 12
	WellR     unit.Dp = 9
	rowX      unit.Dp = 12
	rowY      unit.Dp = 8
	tickW     unit.Dp = 15
	colGap    unit.Dp = 11
	KindGap           = colGap
	kindMin   unit.Dp = 62
	kindMost  unit.Dp = 132
	MaxWidth  unit.Dp = 600
	SheetTop          = theme.TitleBarHeight + 24
)

func Frame(k *kit.Kit, gtx layout.Context, content layout.Widget) layout.Dimensions {
	return k.Surface(gtx, gtx.Dp(Radius), func(gtx layout.Context) layout.Dimensions {
		return Pad(gtx, content)
	})
}

func Pad(gtx layout.Context, content layout.Widget) layout.Dimensions {
	return layout.Inset{Top: PadTop, Bottom: PadBottom, Left: PadX, Right: PadX}.Layout(gtx, content)
}

func (s *Sheet) Layout(m *menus.Menus, gtx layout.Context, a *Ask) (layout.Dimensions, Press) {
	press := s.input(gtx, a)
	gtx.Constraints.Min.Y = 0
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	rec := func(w layout.Widget) (op.CallOp, layout.Dimensions) {
		r := op.Record(gtx.Ops)
		g := gtx
		g.Constraints.Max.Y = 1 << 20
		d := w(g)
		return r.Stop(), d
	}
	headC, headD := rec(func(gtx layout.Context) layout.Dimensions { return s.head(m, gtx, a) })
	foot := a.No.Label != "" || a.Other.Label != "" || a.Yes.Label != "" || len(a.Dots) > 0 || a.Link.Label != ""
	var footC op.CallOp
	var footD layout.Dimensions
	if foot {
		footC, footD = rec(func(gtx layout.Context) layout.Dimensions { return s.foot(m, gtx, a) })
	}
	var thenC op.CallOp
	var thenD layout.Dimensions
	if len(a.Then) > 0 {
		thenC, thenD = rec(func(gtx layout.Context) layout.Dimensions { return s.thens(m, gtx, a) })
	}
	gap := gtx.Dp(Gap)
	y := 0
	place := func(c op.CallOp, d layout.Dimensions) {
		st := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
		c.Add(gtx.Ops)
		st.Pop()
		y += d.Size.Y
	}
	place(headC, headD)
	s.Shrink = 0
	if a.Well != nil {
		y += gap
		room := gtx.Constraints.Max.Y - y - thenD.Size.Y
		if foot {
			room -= gap + footD.Size.Y
		}
		g := gtx
		g.Constraints.Min.Y = 0
		g.Constraints.Max.Y = max(room, gtx.Dp(36))
		st := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
		d := s.ownWell(m, g, a)
		st.Pop()
		y += d.Size.Y
		s.Shrink = max(d.Size.Y-gtx.Dp(36), 0)
	} else if len(a.Rows) > 0 {
		y += gap
		room := gtx.Constraints.Max.Y - y - thenD.Size.Y
		if foot {
			room -= gap + footD.Size.Y
		}
		g := gtx
		g.Constraints.Max.Y = max(room, gtx.Dp(36))
		st := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
		d := s.well(m, g, a)
		st.Pop()
		y += d.Size.Y
		s.Shrink = max(d.Size.Y-s.firstRow, 0)
	}
	if foot {
		y += gap
		s.footY = y
		place(footC, footD)
	}
	if len(a.Then) > 0 {
		place(thenC, thenD)
	}
	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, y)}, press
}

func (s *Sheet) input(gtx layout.Context, a *Ask) Press {
	press := s.picked
	s.picked = Press{}
	if a.No.Click == nil && s.no.Clicked(gtx) && press.Kind == PressNone && a.No.Label != "" && a.No.Off == "" && !a.No.Busy {
		press = Press{Kind: PressNo}
	}
	if a.Other.Click == nil && s.other.Clicked(gtx) && press.Kind == PressNone && a.Other.Label != "" && a.Other.Off == "" && !a.Other.Busy {
		press = Press{Kind: PressOther}
	}
	if a.Yes.Click == nil && s.yes.Clicked(gtx) && press.Kind == PressNone && a.Yes.Label != "" && a.Yes.Off == "" && !a.Yes.Busy {
		press = Press{Kind: PressYes}
	}
	if s.link.Clicked(gtx) && press.Kind == PressNone && a.Link.Label != "" {
		press = Press{Kind: PressLink}
	}
	for len(s.then) < len(a.Then) {
		s.then = append(s.then, widget.Clickable{})
	}
	for i := range a.Then {
		if s.then[i].Clicked(gtx) && press.Kind == PressNone {
			press = Press{Kind: PressThen, ID: a.Then[i].ID}
		}
	}
	if a.Fold && s.fold.Clicked(gtx) && press.Kind == PressNone {
		press = Press{Kind: PressFold}
	}
	if a.Deaf && press.Kind != PressDots && press.Kind != PressThen && press.Kind != PressFold {
		return Press{}
	}
	return press
}

func (s *Sheet) head(m *menus.Menus, gtx layout.Context, a *Ask) layout.Dimensions {
	title := func(gtx layout.Context) layout.Dimensions {
		return m.Area(kit.CmpOr(a.TitleID, a.ID+":title"), para(m, theme.FontUIBold, theme.TextSizeTitle, theme.Text, a.Title))(gtx)
	}
	reason := func(gtx layout.Context) layout.Dimensions {
		switch {
		case a.Words != nil && (a.Reason != "" || a.Fact != ""):
			return a.Words(gtx)
		case a.Reason != "":
			text := "“" + a.Reason + "”"
			if a.By != "" {
				text += " · " + a.By
			}
			if a.ReasonMono {
				return m.Area(a.ID+":reason", para(m, theme.FontMono, theme.TextSizeMono, theme.TextDim, text))(gtx)
			}
			return m.Area(a.ID+":reason", para(m, theme.FontUI, theme.TextSize, theme.TextDim, text))(gtx)
		case a.Fact != "":
			return m.Area(a.ID+":reason", para(m, theme.FontUI, theme.TextSize, theme.TextDim, a.Fact))(gtx)
		}
		return layout.Dimensions{}
	}
	words := func(gtx layout.Context) layout.Dimensions {
		if a.Reason == "" && a.Fact == "" {
			return title(gtx)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(title),
			kit.Vspace(3),
			layout.Rigid(reason),
		)
	}
	marked := words
	if a.Caution {
		marked = func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 2, Right: 7}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return m.Caution(gtx, a.ID, kit.CautionSize)
					})
				}),
				layout.Flexed(1, words),
			)
		}
	}
	if !a.Fold {
		return marked(gtx)
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
		layout.Flexed(1, marked),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return m.IconButton(gtx, &s.fold, a.ID+":fold", m.Icons().Close, false, 22)
			})
		}),
	)
}

func (s *Sheet) well(m *menus.Menus, gtx layout.Context, a *Ask) layout.Dimensions {
	ticks := HasTicks(a.Rows)
	kindW := s.col.Width(m, gtx, a.Rows)
	r := gtx.Dp(WellR)
	rows := func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		children := make([]layout.FlexChild, 0, 2*len(a.Rows))
		for i := range a.Rows {
			row := &a.Rows[i]
			if i > 0 {
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return Hair(gtx, ticks)
				}))
			}
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				d := DrawRow(m, gtx, a.ID, row, ticks, kindW)
				if i == 0 {
					s.firstRow = d.Size.Y
				}
				return d
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
	s.list.Axis = layout.Vertical
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			kit.FillRoundRect(gtx, gtx.Constraints.Min, theme.Well, r)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			list := func(gtx layout.Context) layout.Dimensions {
				defer clip.UniformRRect(image.Rectangle{Max: gtx.Constraints.Max}, r).Push(gtx.Ops).Pop()
				return m.MaterialList(gtx, &s.list, 1, func(gtx layout.Context, _ int) layout.Dimensions { return rows(gtx) })
			}
			if a.WellID != "" {
				return m.Area(a.WellID, list)(gtx)
			}
			return list(gtx)
		},
	)
}

func (s *Sheet) ownWell(m *menus.Menus, gtx layout.Context, a *Ask) layout.Dimensions {
	r := gtx.Dp(WellR)
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			WellBackground(gtx, gtx.Constraints.Min)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			defer clip.UniformRRect(image.Rectangle{Max: gtx.Constraints.Max}, r).Push(gtx.Ops).Pop()
			if a.WellID != "" {
				return m.Area(a.WellID, a.Well)(gtx)
			}
			return a.Well(gtx)
		},
	)
}

type Column struct {
	key     uint64
	for_, w int
}

func (c *Column) Width(m *menus.Menus, gtx layout.Context, rows []Row) int {
	key := uint64(14695981039346656037)
	mix := func(k string) {
		for j := 0; j < len(k); j++ {
			key = (key ^ uint64(k[j])) * 1099511628211
		}
		key = (key ^ 0) * 1099511628211
	}
	for i := range rows {
		mix(rows[i].Kind)
		for _, f := range rows[i].Facts {
			mix(f.Kind)
		}
	}
	if key == c.key && c.for_ == gtx.Dp(100) && c.w > 0 {
		return c.w
	}
	w := gtx.Dp(kindMin)
	g := gtx
	g.Constraints = layout.Constraints{Max: image.Pt(1<<20, 1<<20)}
	measure := func(l layout.Widget) {
		rec := op.Record(g.Ops)
		d := l(g)
		rec.Stop()
		w = max(w, d.Size.X)
	}
	for i := range rows {
		measure(kindLabel(m, &rows[i]).Layout)
		for _, f := range rows[i].Facts {
			measure(m.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, f.Kind).Layout)
		}
	}
	w = min(w, gtx.Dp(kindMost))
	c.key, c.for_, c.w = key, gtx.Dp(100), w
	return w
}

func HasTicks(rows []Row) bool {
	for i := range rows {
		if rows[i].Tick != nil || rows[i].Check.Click != nil || rows[i].Mark != MarkNone {
			return true
		}
	}
	return false
}

func Hair(gtx layout.Context, ticks bool) layout.Dimensions {
	left := gtx.Dp(rowX)
	if ticks {
		left += gtx.Dp(tickW) + gtx.Dp(colGap)
	}
	h := max(gtx.Dp(1), 1)
	kit.FillRectAt(gtx, image.Rect(left, 0, gtx.Constraints.Max.X, h), theme.Hair)
	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, h)}
}

func WellBackground(gtx layout.Context, size image.Point) {
	kit.FillRoundRect(gtx, size, theme.Well, gtx.Dp(WellR))
}

func kindLabel(m *menus.Menus, r *Row) widgetLabel {
	f, size := theme.FontUI, theme.TextSizeNote
	if r.KindMono {
		f, size = theme.FontMono, theme.TextSizeNote
	}
	ink := theme.TextDim
	if r.KindLost {
		ink = theme.Danger
	}
	l := m.Label(f, size, ink, r.Kind)
	l.MaxLines = 2
	return widgetLabel{l.Layout}
}

func para(m *menus.Menus, f font.Font, size unit.Sp, ink color.NRGBA, text string) layout.Widget {
	l := m.Label(f, size, ink, text)
	l.MaxLines = 0
	return l.Layout
}

var fontMonoMedium = font.Font{Typeface: theme.FontMono.Typeface, Weight: font.Medium}

type widgetLabel struct{ Layout layout.Widget }

func DrawRow(m *menus.Menus, gtx layout.Context, prefix string, r *Row, ticks bool, kindW int) layout.Dimensions {
	off := r.Tick != nil && !r.Tick.Value || r.Check.Click != nil && !r.Check.On || r.Faint
	id := prefix + ":row:" + r.ID
	return layout.Inset{Top: rowY, Bottom: rowY, Left: rowX, Right: rowX}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		children := make([]layout.FlexChild, 0, 5)
		if ticks {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(tickW), gtx.Dp(tickW)+gtx.Dp(3)))
				return layout.Inset{Top: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					switch {
					case r.Tick != nil:
						return tickBox(m, gtx, r.Tick, id+":tick")
					case r.Check.Click != nil:
						return checkBox(m, gtx, &r.Check, id+":tick")
					case r.Mark != MarkNone:
						return markGlyph(m, gtx, r.Mark, id+":mark")
					}
					return layout.Dimensions{Size: gtx.Constraints.Min}
				})
			}), kit.Hspace(colGap))
		}
		children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if len(r.Facts) == 0 && r.Below == nil {
				return mainLine(m, gtx, r, id, off, kindW)
			}
			parts := make([]layout.FlexChild, 0, 2+len(r.Facts))
			parts = append(parts, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return mainLine(m, gtx, r, id, off, kindW) }))
			for i := range r.Facts {
				f := &r.Facts[i]
				parts = append(parts, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return DrawFact(m, gtx, f, id+":fact:"+f.ID, off, kindW)
					})
				}))
			}
			if r.Below != nil {
				parts = append(parts, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 6}.Layout(gtx, r.Below)
				}))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, parts...)
		}))
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx, children...)
	})
}

func mainLine(m *menus.Menus, gtx layout.Context, r *Row, id string, off bool, kindW int) layout.Dimensions {
	return m.Area(id+":title", func(gtx layout.Context) layout.Dimensions { return kindAndValue(m, gtx, r, id, off, kindW) })(gtx)
}

func kindAndValue(m *menus.Menus, gtx layout.Context, r *Row, id string, off bool, kindW int) layout.Dimensions {
	if r.Kind == "" {
		return value(m, gtx, r, id, off)
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X, gtx.Constraints.Max.X = kindW, kindW
			l := kindLabel(m, r)
			if off {
				f := theme.FontUI
				if r.KindMono {
					f = theme.FontMono
				}
				ink := theme.TextFaint
				if r.KindLost {
					ink = theme.Danger
				}
				ll := m.Label(f, theme.TextSizeNote, ink, r.Kind)
				ll.MaxLines = 2
				l = widgetLabel{ll.Layout}
			}
			return m.Area(id+":kind", l.Layout)(gtx)
		}),
		kit.Hspace(colGap),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return value(m, gtx, r, id, off)
		}),
	)
}

func DrawFact(m *menus.Menus, gtx layout.Context, f *Fact, id string, off bool, kindW int) layout.Dimensions {
	kind, ink := theme.TextDim, theme.Text
	if off {
		kind, ink = theme.TextFaint, theme.TextFaint
	}
	if f.Lost {
		kind = theme.Danger
	}
	face := theme.FontUI
	if f.Mono {
		face = theme.FontMono
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X, gtx.Constraints.Max.X = kindW, kindW
			l := m.Label(theme.FontUI, theme.TextSizeNote, kind, f.Kind)
			l.MaxLines = 2
			return m.Area(id+":kind", l.Layout)(gtx)
		}),
		kit.Hspace(colGap),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			words := m.Area(id, para(m, face, theme.TextSizeNote, ink, f.Value))
			if !f.Caution {
				return words(gtx)
			}
			return m.CautionBefore(gtx, id, words)
		}),
	)
}

func value(m *menus.Menus, gtx layout.Context, r *Row, id string, off bool) layout.Dimensions {
	ink, dim := theme.Text, theme.TextDim
	if off {
		ink, dim = theme.TextFaint, theme.TextFaint
	}
	main := func(gtx layout.Context) layout.Dimensions {
		if r.Field != nil {
			return r.Field(gtx)
		}
		f, fp, size := theme.FontUIMedium, theme.FontUI, theme.TextSize
		if r.Mono {
			f, fp, size = fontMonoMedium, theme.FontMono, theme.TextSizeMono
		}
		pre := dim
		if r.Any {
			return m.Area(id+":any", anyPart(m, fp, size, r.Value))(gtx)
		}
		val := func(gtx layout.Context) layout.Dimensions {
			if r.Prefix == "" {
				return para(m, f, size, ink, r.Value)(gtx)
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(m.Label(fp, size, pre, r.Prefix).Layout),
				layout.Flexed(1, para(m, f, size, ink, r.Value)),
			)
		}
		if r.Click != nil {
			return r.Click.Layout(gtx, kit.Labelled(id+":value", func(gtx layout.Context) layout.Dimensions {
				pointer.CursorText.Add(gtx.Ops)
				return val(gtx)
			}))
		}
		return m.Area(id+":value", val)(gtx)
	}
	line := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !r.Caution {
					return layout.Dimensions{}
				}
				return layout.Inset{Top: 3, Right: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return m.Caution(gtx, id, kit.CautionSizeSmall)
				})
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				if r.Aside == "" {
					return main(gtx)
				}
				gtx.Constraints.Min.X = 0
				full := gtx.Constraints.Max.X
				gap := gtx.Dp(10)
				rec := op.Record(gtx.Ops)
				ad := aside(m, gtx, r.Aside, r.AsideClick, id+":aside", dim)
				acall := rec.Stop()
				gv := gtx
				room := full - ad.Size.X - gap
				beside := room >= full/2
				if !beside {
					room = full
				}
				gv.Constraints.Max.X = room
				vd := main(gv)
				first := vd.Size.Y - vd.Baseline
				if !beside {
					st := op.Offset(image.Pt(0, vd.Size.Y)).Push(gtx.Ops)
					acall.Add(gtx.Ops)
					st.Pop()
					h := vd.Size.Y + ad.Size.Y
					return layout.Dimensions{Size: image.Pt(full, h), Baseline: h - first}
				}
				dy := 0
				if vd.Baseline > 0 && ad.Baseline > 0 {
					dy = first - (ad.Size.Y - ad.Baseline)
				}
				st := op.Offset(image.Pt(vd.Size.X+gap, max(dy, 0))).Push(gtx.Ops)
				acall.Add(gtx.Ops)
				st.Pop()
				h := max(vd.Size.Y, max(dy, 0)+ad.Size.Y)
				return layout.Dimensions{Size: image.Pt(full, h), Baseline: h - first}
			}),
		)
	}
	if r.Sub == "" {
		return line(gtx)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(line),
		kit.Vspace(1),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return aside(m, gtx, r.Sub, r.SubClick, id+":sub", dim)
		}),
	)
}

func aside(m *menus.Menus, gtx layout.Context, text string, c *widget.Clickable, id string, dim color.NRGBA) layout.Dimensions {
	if c == nil {
		return m.Area(id, para(m, theme.FontUI, theme.TextSizeNote, dim, text))(gtx)
	}
	ink := dim
	if c.Hovered() {
		ink = theme.Text
	}
	return c.Layout(gtx, kit.Labelled(id, func(gtx layout.Context) layout.Dimensions {
		pointer.CursorPointer.Add(gtx.Ops)
		return para(m, theme.FontUI, theme.TextSizeNote, ink, text)(gtx)
	}))
}

func tickBox(m *menus.Menus, gtx layout.Context, b *widget.Bool, id string) layout.Dimensions {
	return b.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return tickFace(m, gtx, b.Value, b.Hovered(), id)
	})
}

func TickLine(m *menus.Menus, gtx layout.Context, b *widget.Bool, id, label string, off bool) layout.Dimensions {
	ink := theme.Text
	if off {
		ink = theme.TextFaint
	}
	return m.Area(id, func(gtx layout.Context) layout.Dimensions {
		return b.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			pointer.CursorPointer.Add(gtx.Ops)
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return tickFace(m, gtx, b.Value, b.Hovered(), id+":tick")
				}),
				kit.Hspace(8),
				layout.Rigid(m.Label(theme.FontUI, theme.TextSizeNote, ink, label).Layout),
			)
		})
	})(gtx)
}

func tickFace(m *menus.Menus, gtx layout.Context, on, hovered bool, id string) layout.Dimensions {
	size := gtx.Dp(14)
	sz := image.Pt(size, size)
	r := gtx.Dp(3)
	semanticTick(gtx, id, on)
	if on {
		kit.FillRoundRect(gtx, sz, theme.TextDim, r)
		func() {
			defer op.Offset(image.Pt(gtx.Dp(1), gtx.Dp(1))).Push(gtx.Ops).Pop()
			g := gtx
			g.Constraints = layout.Exact(image.Pt(size-2*gtx.Dp(1), size-2*gtx.Dp(1)))
			kit.DrawIcon(g, m.Icons().Tick, theme.Popup)
		}()
	} else {
		if hovered {
			kit.FillRoundRect(gtx, sz, theme.Hover, r)
		}
		m.Strokes.Rrect(gtx, image.Rectangle{Max: sz}, r, 1, theme.BorderLight)
	}
	return layout.Dimensions{Size: sz}
}

func checkBox(m *menus.Menus, gtx layout.Context, c *Check, id string) layout.Dimensions {
	return c.Click.Layout(gtx, kit.Labelled(id, func(gtx layout.Context) layout.Dimensions {
		pointer.CursorPointer.Add(gtx.Ops)
		return tickFace(m, gtx, c.On, c.Click.Hovered(), id)
	}))
}

func semanticTick(gtx layout.Context, id string, on bool) {
	state := ":off"
	if on {
		state = ":on"
	}
	defer clip.Rect{Max: image.Pt(gtx.Dp(14), gtx.Dp(14))}.Push(gtx.Ops).Pop()
	kit.Labelled(id+state, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{} })(gtx)
}

func markGlyph(m *menus.Menus, gtx layout.Context, mk Mark, id string) layout.Dimensions {
	text, ink, name := "✓", theme.StatusColor(core.Done), "ran"
	switch mk {
	case MarkFailed:
		text, ink, name = "✕", theme.Text, "failed"
	case MarkSkipped:
		text, ink, name = "–", theme.TextFaint, "skipped"
	}
	gtx.Constraints.Min = image.Point{}
	return kit.LabelledBox(id+":"+name, m.Label(theme.FontUIBold, theme.TextSizeNote, ink, text).Layout)(gtx)
}

func (s *Sheet) foot(m *menus.Menus, gtx layout.Context, a *Ask) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if len(a.Dots) == 0 {
				return layout.Dimensions{}
			}
			return s.dotsMenu.LayoutLazy(m, gtx, func(gtx layout.Context) layout.Dimensions {
				s.dotsMenu.Area.Activation = pointer.ButtonPrimary
				return m.IconButton(gtx, &s.dots, a.ID+":dots", m.Icons().More, s.dotsMenu.Area.Active(), 26)
			}, func() []menus.MenuItem { return s.sheetItems(a.Dots, PressDots) })
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if a.Link.Label == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return s.button(m, gtx, &s.link, kit.CmpOr(a.Link.ID, a.ID+":link"), a.Link, false)
			})
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			why, id, ink := kit.CmpOr(a.Yes.Off, a.Other.Off), a.ID+":why", theme.TextDim
			if why == "" {
				why, id, ink = a.Warn, a.ID+":warn", theme.Batch
			}
			if why == "" {
				return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 0)}
			}
			return layout.Inset{Left: theme.Pad, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return m.Area(id, para(m, theme.FontUI, theme.TextSizeNote, ink, why))(gtx)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if a.No.Label == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				c := &s.no
				if a.No.Click != nil {
					c = a.No.Click
				}
				return s.button(m, gtx, c, kit.CmpOr(a.No.ID, a.ID+":no"), a.No, a.Lit == "no")
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if a.Other.Label == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return s.answer(m, gtx, a.ID, &s.other, kit.CmpOr(a.Other.ID, a.ID+":other"), a.Other, a.Lit == "other", a.More)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if a.Yes.Label == "" {
				return layout.Dimensions{}
			}
			more := a.More
			if a.Other.Label != "" {
				more = nil
			}
			return s.answer(m, gtx, a.ID, &s.yes, kit.CmpOr(a.Yes.ID, a.ID+":yes"), a.Yes, a.Lit == "yes", more)
		}),
	)
}

func (s *Sheet) answer(m *menus.Menus, gtx layout.Context, sheet string, own *widget.Clickable, id string, b Button, lit bool, more []Item) layout.Dimensions {
	c := own
	if b.Click != nil {
		c = b.Click
	}
	if len(more) == 0 || b.Off != "" {
		return s.button(m, gtx, c, id, b, lit)
	}
	return s.split(m, gtx, sheet, c, id, b, lit, more)
}

func (s *Sheet) sheetItems(its []Item, kind PressKind) []menus.MenuItem {
	return menuItems(its, func(id string) { s.picked = Press{Kind: kind, ID: id} })
}

func menuItems(its []Item, pick func(id string)) []menus.MenuItem {
	out := make([]menus.MenuItem, 0, len(its))
	for _, it := range its {
		id := it.ID
		out = append(out, menus.MenuItem{Id: id, Label: it.Label, Line: it.Line, Hint: it.Hint, Caution: it.Caution,
			Disabled: it.Off, Danger: it.Danger, Ticked: it.Ticked, Action: func() { pick(id) }})
	}
	return out
}

func (s *Sheet) button(m *menus.Menus, gtx layout.Context, c *widget.Clickable, id string, b Button, lit bool) layout.Dimensions {
	var dims layout.Dimensions
	switch {
	case b.Off != "":
		dims = m.Tipped(gtx, "tooltip:"+id, b.Off, m.Area(id+":disabled", func(gtx layout.Context) layout.Dimensions {
			return layout.Background{}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					r := kit.ButtonRadius(gtx)
					m.Strokes.Rrect(gtx, image.Rectangle{Max: gtx.Constraints.Min}, r, 1, theme.Border)
					return layout.Dimensions{Size: gtx.Constraints.Min}
				},
				func(gtx layout.Context) layout.Dimensions {
					return kit.ButtonInset(kit.ButtonRegular).Layout(gtx, m.Label(theme.FontUIMedium, theme.TextSize, theme.TextFaint, b.Label).Layout)
				})
		}))
	default:
		dims = m.ButtonWith(gtx, c, id, b.Kind, kit.ButtonRegular, chordLabel(m, b))
	}
	if lit {
		litRing(m, gtx, id, dims.Size)
	}
	return dims
}

func litRing(m *menus.Menus, gtx layout.Context, id string, size image.Point) {
	m.Strokes.Rrect(gtx, image.Rectangle{Max: size}.Inset(-2), kit.ButtonRadius(gtx)+2, 2, theme.Accent)
	g := gtx
	g.Constraints = layout.Exact(size)
	kit.LabelledBox(id+":lit", func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: size} })(g)
}

func chordLabel(m *menus.Menus, b Button) func(color.NRGBA) layout.Widget {
	return func(ink color.NRGBA) layout.Widget {
		if b.Busy {
			return func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(m.Loader(ink, kit.LoaderSize{Box: 14, Text: theme.TextSize})),
					kit.Hspace(6),
					layout.Rigid(m.Label(theme.FontUIMedium, theme.TextSize, ink, b.Label).Layout),
				)
			}
		}
		if b.Chord == "" {
			return m.Label(theme.FontUIMedium, theme.TextSize, ink, b.Label).Layout
		}
		chord := theme.TextDim
		if b.Kind != kit.ButtonPlain {
			chord = theme.Mix(ink, theme.Accent, 0.3)
		}
		return func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(m.Label(theme.FontUIMedium, theme.TextSize, ink, b.Label).Layout),
				kit.Hspace(7),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					l := m.Label(theme.FontUI, theme.TextSizeSmall, chord, b.Chord)
					if !b.ChordOff {
						return l.Layout(gtx)
					}
					rec := op.Record(gtx.Ops)
					d := l.Layout(gtx)
					rec.Stop()
					return d
				}),
			)
		}
	}
}

func (s *Sheet) split(m *menus.Menus, gtx layout.Context, sheet string, btn *widget.Clickable, id string, b Button, lit bool, more []Item) layout.Dimensions {
	ink := kit.ButtonInk(b.Kind)
	inset := kit.ButtonInset(kit.ButtonRegular)
	gtx.Constraints.Min = image.Point{}
	rec := op.Record(gtx.Ops)
	ld := inset.Layout(gtx, chordLabel(m, b)(ink))
	lcall := rec.Stop()
	h := ld.Size.Y
	aw := gtx.Dp(26)
	r := kit.ButtonRadius(gtx)
	plain := b.Kind == kit.ButtonPlain
	fill := func(c *widget.Clickable, cid string) color.NRGBA {
		held, over := m.Held(c, cid), c.Hovered()
		switch b.Kind {
		case kit.ButtonDanger:
			return kit.StateFill(theme.Danger, theme.DangerHover, theme.DangerPressed, held, over)
		case kit.ButtonPlain:
			if held || over {
				return kit.StateFill(theme.Hover, theme.Hover, theme.Pressed, held, over)
			}
			return color.NRGBA{}
		}
		return kit.StateFill(theme.Accent, theme.AccentHover, theme.AccentPressed, held, over)
	}

	left := m.Ringed(gtx, btn, r, func(gtx layout.Context) layout.Dimensions {
		return btn.Layout(gtx, kit.Labelled(id, func(gtx layout.Context) layout.Dimensions {
			rr := clip.RRect{Rect: image.Rect(0, 0, ld.Size.X, h), NW: r, SW: r}
			paintRRect(gtx, rr, fill(btn, id))
			lcall.Add(gtx.Ops)
			return layout.Dimensions{Size: image.Pt(ld.Size.X, h), Baseline: ld.Baseline}
		}))
	})
	if lit {
		litRing(m, gtx, id, left.Size)
	}
	if b.Kind == kit.ButtonPrimary {
		m.PrimaryIDs = append(m.PrimaryIDs, id)
	}
	func() {
		defer op.Offset(image.Pt(ld.Size.X, 0)).Push(gtx.Ops).Pop()
		s.moreMenu.Area.Activation = pointer.ButtonPrimary
		s.moreMenu.Leftward = true
		s.moreMenu.Width = 420
		s.moreMenu.Lift = s.footY + gtx.Dp(PadTop)
		s.moreMenu.LayoutLazy(m, gtx, func(gtx layout.Context) layout.Dimensions {
			return m.Ringed(gtx, &s.arrow, r, func(gtx layout.Context) layout.Dimensions {
				return s.arrow.Layout(gtx, kit.Labelled(sheet+":more", func(gtx layout.Context) layout.Dimensions {
					rr := clip.RRect{Rect: image.Rect(0, 0, aw, h), NE: r, SE: r}
					f := fill(&s.arrow, sheet+":more")
					if s.moreMenu.Area.Active() && !plain {
						f = theme.AccentPressed
					}
					paintRRect(gtx, rr, f)
					line := ink
					line.A = 70
					kit.FillRectAt(gtx, image.Rect(0, gtx.Dp(5), max(gtx.Dp(1), 1), h-gtx.Dp(5)), line)
					g := gtx
					g.Constraints = layout.Exact(image.Pt(aw, h))
					layout.Center.Layout(g, func(gtx layout.Context) layout.Dimensions {
						return kit.SmallIconColour(gtx, m.Icons().Dropdown, 14, ink)
					})
					return layout.Dimensions{Size: image.Pt(aw, h)}
				}))
			})
		}, func() []menus.MenuItem { return s.sheetItems(more, PressMore) })
	}()
	if plain {
		m.Strokes.Rrect(gtx, image.Rect(0, 0, ld.Size.X+aw, h), r, 1, theme.BorderLight)
	}
	return layout.Dimensions{Size: image.Pt(ld.Size.X+aw, h), Baseline: ld.Baseline}
}

func anyPart(m *menus.Menus, f font.Font, size unit.Sp, words string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = 0
		macro := op.Record(gtx.Ops)
		dims := layout.Inset{Left: 6, Right: 6, Top: 1, Bottom: 2}.Layout(gtx, m.Label(f, size, theme.Caution, words).Layout)
		call := macro.Stop()
		call.Add(gtx.Ops)
		m.Strokes.Rrect(gtx, image.Rectangle{Max: dims.Size}, gtx.Dp(4), 1, theme.Caution)
		return dims
	}
}

func paintRRect(gtx layout.Context, rr clip.RRect, c color.NRGBA) {
	defer rr.Push(gtx.Ops).Pop()
	paint.ColorOp{Color: c}.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
}

func (s *Sheet) thens(m *menus.Menus, gtx layout.Context, a *Ask) layout.Dimensions {
	children := make([]layout.FlexChild, 0, 2*len(a.Then))
	for i := range a.Then {
		t := a.Then[i]
		c := &s.then[i]
		children = append(children, kit.Vspace(theme.Pad), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return m.QuietControl(gtx, c, a.ID+":then:"+t.ID, func(gtx layout.Context) layout.Dimensions {
				words := func(gtx layout.Context) layout.Dimensions {
					l := m.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, t.Title+"  ›")
					l.MaxLines = 1
					return l.Layout(gtx)
				}
				if !t.Caution {
					return words(gtx)
				}
				return m.CautionBefore(gtx, a.ID+":then:"+t.ID, words)
			})
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}
