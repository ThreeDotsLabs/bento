package asksheet

import (
	"image"
	"image/color"
	"slices"
	"strconv"

	"gioui.org/font"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type Ask struct {
	FootKeys         string
	Lead             bool
	News             News
	Failed           bool
	Who              string
	ID, TitleID      string
	Title            string
	Caution          bool
	Concierge        bool
	Own              bool
	Notices          []Notice
	Band             *kit.Notice
	Reason, By, Fact string
	Due              string
	ReasonMono       bool
	Words            layout.Widget
	Rows             []Row
	WellID           string
	Cols             []Col
	Well             layout.Widget
	OwnGroups        bool
	Body             layout.Widget
	Answers          layout.Widget
	No, Other, Yes   Button
	More             []Item
	Dots             []Item
	FeedbackAbout    layout.Widget
	Later            Button
	LaterItems       []Item
	LaterOnNo        bool
	Link             Button
	LinkByOther      bool
	Fold             bool
	Small            bool
	Close            bool
	Then             []Then
	Lit              string
	LitOver          bool
	Deaf             bool
	Warn             string
	Waits            string
	Aside            Aside
	Caption          layout.Widget
	Under            []Under
	FootApart        bool
}

type Foot struct {
	Call   op.CallOp
	At     image.Point
	H      int
	Ground image.Rectangle
}

type Aside struct {
	Text, Link     string
	Opens, LightAt string
}

type Under struct {
	Label, Line, Off string
}

type Button struct {
	ID         string
	Label      string
	Chord      string
	ChordOff   bool
	ChordFaint bool
	Kind       kit.ButtonKind
	Lost       bool
	Menu       bool
	Count      string
	Off        string
	OffUnder   bool
	Busy       bool
	Click      *widget.Clickable
}

type Item struct {
	ID, Label string
	Line      string
	Hint      string
	Caution   bool
	Grants    bool
	Off       bool
	Danger    bool
	Ticked    bool
	Number    string
}

type Then struct {
	ID, Title string
	Caution   bool
}

type Row struct {
	ID                   string
	Head                 string
	Apart                bool
	HeadLost             bool
	Kind                 string
	KindMono             bool
	KindLost             bool
	KindAccent           bool
	Prefix, Value        string
	Mono                 bool
	Aside                string
	AsideClick           *widget.Clickable
	AsideRed             bool
	AsideAmber           bool
	AsideRuns            bool
	Sub                  string
	SubClick             *widget.Clickable
	SubField             layout.Widget
	SubCaution           bool
	Tick                 *widget.Bool
	TickGreyed           string
	Option               bool
	Mark                 Mark
	Caution, CautionRoom bool
	Any                  bool
	Click                *widget.Clickable
	Field                layout.Widget
	Radio                Check
	Check                Check
	Facts                []Fact
	Below                layout.Widget
	Faint                bool
	Undecided            bool
	Cells                []Cell
	Count                string
	Read                 layout.Widget
}

type Col struct {
	Head string
	W    unit.Dp
	End  bool
}

type Cell struct {
	Text               string
	Lost, Dim, Caution bool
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
	MarkWaits
	MarkRuns
	MarkWarn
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
	PressLater
	PressThen
	PressFold
	PressShrink
	PressGrow
	PressClose
)

type Press struct {
	Kind PressKind
	ID   string
}

type Sheet struct {
	no, other, yes, arrow, dots, fold, link, grow, later, aside widget.Clickable
	moreMenu, dotsMenu, laterMenu                               menus.Menu
	then                                                        []widget.Clickable
	picked                                                      Press
	list                                                        widget.List
	firstRow                                                    int
	Shrink                                                      int
	footH                                                       int
	col                                                         Column
	lift                                                        int
	Foot                                                        Foot
}

func (s *Sheet) MoreLit() string { return s.moreMenu.LitID() }

func (s *Sheet) DotsMenu() *menus.Menu { return &s.dotsMenu }

func (s *Sheet) Click(k PressKind) {
	switch k {
	case PressNo:
		s.no.Click()
	case PressYes:
		s.yes.Click()
	case PressOther:
		s.other.Click()
	case PressClose:
		s.fold.Click()
	}
}

const (
	PadTop           = sheetPadTop
	Gap      unit.Dp = 12
	Radius   unit.Dp = 12
	tickW            = kit.MarkSize
	tickGap          = 26 - tickW
	colGap   unit.Dp = 11
	KindGap          = colGap
	kindMin  unit.Dp = 62
	kindMost unit.Dp = 132
	MaxWidth unit.Dp = 600
	SheetTop         = theme.TitleBarHeight + 24
)

const tightKey = "asksheet.tight"

const (
	tightPadTop    unit.Dp = 8
	tightPadBottom unit.Dp = 8
	tightFootSide  unit.Dp = 6
)

func Tight(gtx layout.Context) layout.Context {
	return withValue(gtx, tightKey, true)
}

func pads(gtx layout.Context) (top, bottom, x unit.Dp) {
	switch {
	case IsTight(gtx):
		return tightPadTop, tightPadBottom, sheetPadX
	case inPage(gtx) >= 0:
		return pagePad, pagePad, pagePad
	}
	return sheetPadTop, sheetPadBottom, sheetPadX
}

const inPageKey = "asksheet.inpage"

const pagePad unit.Dp = 16

func InPage(gtx layout.Context, valueX int) layout.Context {
	return withValue(gtx, inPageKey, valueX)
}

func inPage(gtx layout.Context) int {
	if x, ok := gtx.Values[inPageKey].(int); ok {
		return x
	}
	return -1
}

func IsInPage(gtx layout.Context) bool { return inPage(gtx) >= 0 }

func IsTight(gtx layout.Context) bool {
	on, _ := gtx.Values[tightKey].(bool)
	return on
}

func Frame(k *kit.Kit, gtx layout.Context, content layout.Widget) layout.Dimensions {
	return k.Surface(gtx, gtx.Dp(theme.RadiusWindow), func(gtx layout.Context) layout.Dimensions {
		return Pad(k, gtx, content)
	})
}

func Pad(k *kit.Kit, gtx layout.Context, content layout.Widget) layout.Dimensions {
	k.SheetPad.Open++
	k.SheetPad.FootLine = -1
	top, bottom, x := pads(gtx)
	d := layout.Inset{Top: top, Bottom: bottom, Left: x, Right: x}.Layout(gtx, content)
	k.SheetPad.Open--
	if y := k.SheetPad.FootLine; y >= 0 {
		top := gtx.Dp(top) + y
		kit.FillRectAt(gtx, image.Rect(0, top, d.Size.X, top+max(gtx.Dp(1), 1)), hairFill())
	}
	k.SheetPad.FootLine = -1
	return d
}

func withValue(gtx layout.Context, key string, v any) layout.Context {
	vals := make(map[string]any, len(gtx.Values)+1)
	for k, x := range gtx.Values {
		vals[k] = x
	}
	vals[key] = v
	gtx.Values = vals
	return gtx
}

func (s *Sheet) Layout(m *menus.Menus, gtx layout.Context, a *Ask) (layout.Dimensions, Press) {
	gtx = litOver(gtx, a.LitOver && a.Lit != "")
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
	foot := a.Answers != nil || a.No.Label != "" || a.Other.Label != "" || a.Yes.Label != "" || a.Later.Label != "" || len(a.Dots) > 0 || a.FeedbackAbout != nil || a.Link.Label != "" || a.Waits != "" || a.small()
	answers := func(gtx layout.Context) layout.Dimensions {
		if a.Answers != nil {
			return a.Answers(gtx)
		}
		return s.foot(m, gtx, a)
	}
	var footC op.CallOp
	var footD layout.Dimensions
	switch {
	case foot && a.Body != nil:
		footD.Size.Y = s.footH
		if s.footH == 0 {
			footD.Size.Y = gtx.Dp(kit.ControlRegular.Height())
		}
	case foot:
		footC, footD = rec(answers)
	}
	var thenC op.CallOp
	var thenD layout.Dimensions
	if len(a.Then) > 0 {
		thenC, thenD = rec(func(gtx layout.Context) layout.Dimensions { return s.thens(m, gtx, a) })
	}
	var asideC op.CallOp
	var asideD layout.Dimensions
	if a.Aside.Link != "" {
		s.openAside(m, gtx, a)
		asideC, asideD = rec(func(gtx layout.Context) layout.Dimensions { return s.asideLine(m, gtx, a) })
		asideD.Size.Y += gtx.Dp(asideGap)
		thenD.Size.Y += asideD.Size.Y
	}
	gap := gtx.Dp(16)
	side := gtx.Dp(16)
	switch {
	case IsTight(gtx):
		side = gtx.Dp(tightFootSide)
	case IsInPage(gtx):
		gap, side = gtx.Dp(12), gtx.Dp(12)
	}
	footGap := side + max(gtx.Dp(1), 1) + side
	if a.News != NoNews {
		footGap = gtx.Dp(12)
	}
	y := 0
	place := func(c op.CallOp, d layout.Dimensions) {
		st := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
		c.Add(gtx.Ops)
		st.Pop()
		y += d.Size.Y
	}
	place(headC, headD)
	if a.Band != nil {
		y += gap
		bandC, bandD := rec(func(gtx layout.Context) layout.Dimensions { return m.NoticeView(gtx, *a.Band) })
		place(bandC, bandD)
		gap = gtx.Dp(12)
	}
	s.Shrink = 0
	if a.small() {
	} else if a.Body != nil {
		room := gtx.Constraints.Max.Y - y - gap - thenD.Size.Y
		if foot {
			room -= footGap + footD.Size.Y
		}
		g := gtx
		g.Constraints.Max.Y = max(room, 0)
		r := op.Record(gtx.Ops)
		d := a.Body(g)
		body := r.Stop()
		if d.Size.Y > 0 {
			y += gap
			place(body, d)
		}
		if foot {
			footC, footD = rec(answers)
			if footD.Size.Y != s.footH {
				s.footH = footD.Size.Y
				gtx.Execute(op.InvalidateCmd{})
			}
		}
	} else if a.Well != nil {
		y += gap
		room := gtx.Constraints.Max.Y - y - thenD.Size.Y
		if foot {
			room -= footGap + footD.Size.Y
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
			room -= footGap + footD.Size.Y
		}
		g := gtx
		g.Constraints.Max.Y = max(room, gtx.Dp(36))
		st := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
		d := s.well(m, g, a)
		st.Pop()
		y += d.Size.Y
		s.Shrink = max(d.Size.Y-s.firstRow, 0)
	}
	if a.Aside.Link != "" {
		thenD.Size.Y -= asideD.Size.Y
		y += gtx.Dp(asideGap)
		asideD.Size.Y -= gtx.Dp(asideGap)
		place(asideC, asideD)
	}
	s.Foot = Foot{}
	apart := foot && a.FootApart && m.SheetPad.Open > 0
	bandTop := y
	if foot && !apart && a.News == NoNews {
		at := y + side
		if a.Caption != nil {
			st := op.Offset(image.Pt(0, at)).Push(gtx.Ops)
			kit.LabelledBox(a.ID+":foot-line", func(gtx layout.Context) layout.Dimensions {
				return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, max(gtx.Dp(1), 1))}
			})(gtx)
			st.Pop()
		}
		if m.SheetPad.Open > 0 {
			m.SheetPad.FootLine = at
		} else {
			kit.FillRectAt(gtx, image.Rect(0, at, gtx.Constraints.Max.X, at+max(gtx.Dp(1), 1)), hairFill())
		}
	}
	if foot {
		y += footGap
		top, _, _ := pads(gtx)
		s.lift = y + gtx.Dp(top)
		if apart {
			s.lift = y - bandTop
			s.Foot = s.footBand(gtx, footC, footD, side, y-bandTop)
			s.Foot.At.Y += bandTop
			y += footD.Size.Y
		} else {
			place(footC, footD)
		}
	}
	if len(a.Under) > 0 {
		underC, underD := rec(func(gtx layout.Context) layout.Dimensions { return s.under(m, gtx, a) })
		place(underC, underD)
	}
	if len(a.Then) > 0 {
		place(thenC, thenD)
	}
	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, y)}, press
}

func (s *Sheet) footBand(gtx layout.Context, footC op.CallOp, footD layout.Dimensions, side, footAt int) Foot {
	top, bottom, x := pads(gtx)
	padX, padTop, padBottom := gtx.Dp(x), gtx.Dp(top), gtx.Dp(bottom)
	w := gtx.Constraints.Max.X
	h := footAt + footD.Size.Y + padBottom
	rec := op.Record(gtx.Ops)
	edge := max(gtx.Dp(1), 1)
	ground := image.Rect(-padX+edge, 0, w+padX-edge, h-edge)
	r := min(max(gtx.Dp(theme.RadiusWindow)-edge, 0), ground.Dy()/2)
	kit.FillRoundRectAt(gtx, ground, theme.Popup, r)
	kit.FillRectAt(gtx, image.Rect(ground.Min.X, ground.Min.Y, ground.Max.X, ground.Max.Y-r), theme.Popup)
	kit.FillRectAt(gtx, image.Rect(-padX, side, w+padX, side+edge), hairFill())
	st := op.Offset(image.Pt(0, footAt)).Push(gtx.Ops)
	footC.Add(gtx.Ops)
	st.Pop()
	return Foot{Call: rec.Stop(), At: image.Pt(padX, padTop), H: h - edge, Ground: ground}
}

const asideGap unit.Dp = 10

func (s *Sheet) openAside(m *menus.Menus, gtx layout.Context, a *Ask) {
	if !s.aside.Clicked(gtx) {
		return
	}
	menu := &s.moreMenu
	if a.Aside.Opens == "dots" {
		menu = &s.dotsMenu
	}
	menu.LightAt = a.Aside.LightAt
	menu.OpenByKey(gtx, m, &s.aside)
}

func (s *Sheet) asideLine(m *menus.Menus, gtx layout.Context, a *Ask) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return m.Area(a.ID+":aside-text", para(m, theme.FontUI, theme.TextSizeNote, theme.TextDim, a.Aside.Text+" · "))(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return m.LinkSized(gtx, &s.aside, a.ID+":aside", a.Aside.Link, theme.TextSizeNote)
		}))
}

func (s *Sheet) under(m *menus.Menus, gtx layout.Context, a *Ask) layout.Dimensions {
	var rows []layout.FlexChild
	for i, u := range a.Under {
		id := a.ID + ":under:" + strconv.Itoa(i)
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 8}.Layout(gtx, m.Area(id, func(gtx layout.Context) layout.Dimensions {
				lines := []layout.FlexChild{
					layout.Rigid(para(m, theme.FontUIBold, theme.TextSizeNote, theme.Text, u.Label)),
				}
				if u.Line != "" {
					lines = append(lines, layout.Rigid(para(m, theme.FontUI, theme.TextSizeNote, theme.TextDim, u.Line)))
				}
				if u.Off != "" {
					lines = append(lines, layout.Rigid(m.Area(id+":why", para(m, theme.FontUI, theme.TextSizeNote, theme.TextDim, u.Off))))
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
			}))
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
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
	if (a.Fold || a.Close) && s.fold.Clicked(gtx) && press.Kind == PressNone {
		switch {
		case a.Close:
			press = Press{Kind: PressClose}
		case a.hasWell() && !a.Small:
			press = Press{Kind: PressShrink}
		default:
			press = Press{Kind: PressFold}
		}
	}
	if a.Small && s.grow.Clicked(gtx) && press.Kind == PressNone {
		press = Press{Kind: PressGrow}
	}
	if a.Deaf && press.Kind != PressDots && press.Kind != PressThen && press.Kind != PressFold && press.Kind != PressShrink && press.Kind != PressGrow {
		return Press{}
	}
	return press
}

type Notice struct {
	ID, Lead, Text string
}

func notice(m *menus.Menus, gtx layout.Context, id string, n Notice) layout.Dimensions {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	macro := op.Record(gtx.Ops)
	dims := layout.Inset{Left: 10, Right: 10, Top: 7, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return m.Caution(gtx, id, kit.CautionSizeSmall)
				})
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(m.Area(id+":lead", para(m, theme.FontUIBold, theme.TextSize, theme.Caution, n.Lead))),
					kit.Vspace(1),
					layout.Rigid(m.Area(id+":text", para(m, theme.FontUI, theme.TextSize, theme.Text, n.Text))),
				)
			}),
		)
	})
	call := macro.Stop()
	kit.NoticeFace(gtx, dims.Size, theme.Caution)
	call.Add(gtx.Ops)
	return dims
}

func (s *Sheet) head(m *menus.Menus, gtx layout.Context, a *Ask) layout.Dimensions {
	if len(a.Notices) == 0 {
		return s.headTitle(m, gtx, a)
	}
	children := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions { return s.headTitle(m, gtx, a) })}
	for _, n := range a.Notices {
		children = append(children, kit.Vspace(8), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return notice(m, gtx, a.ID+":notice:"+n.ID, n)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (s *Sheet) well(m *menus.Menus, gtx layout.Context, a *Ask) layout.Dimensions {
	kindW := s.col.Width(m, gtx, a.Rows)
	r := groupRadius(gtx)
	rows := func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		var groups []layout.FlexChild
		for _, g := range wellGroups(a) {
			if len(groups) > 0 {
				groups = append(groups, kit.Vspace(g.gap))
			}
			groups = append(groups, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return s.group(m, gtx, a, g, kindW)
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, groups...)
	}
	s.list.Axis = layout.Vertical
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	list := func(gtx layout.Context) layout.Dimensions {
		defer clip.UniformRRect(image.Rectangle{Max: gtx.Constraints.Max}, r).Push(gtx.Ops).Pop()
		return m.OverlayList(gtx, &s.list, 1, func(gtx layout.Context, _ int) layout.Dimensions { return rows(gtx) })
	}
	if a.WellID != "" {
		return m.Area(a.WellID, list)(gtx)
	}
	return list(gtx)
}

type wellGroup struct {
	from, to int
	gap      unit.Dp
	bare     bool
	head     string
	lost     bool
}

func wellGroups(a *Ask) []wellGroup {
	kinds := kindsBreak(a.Rows)
	var out []wellGroup
	for i := range a.Rows {
		bare := a.Rows[i].Option && a.Rows[i].Kind == ""
		if i > 0 && a.Rows[i].Head == "" && !a.Rows[i].Apart && bare == out[len(out)-1].bare && !kinds(i) && (a.Rows[i].Cells != nil) == (a.Rows[i-1].Cells != nil) {
			out[len(out)-1].to = i + 1
			continue
		}
		gap := groupGap
		switch {
		case a.Rows[i].Head != "":
			gap = 20
		case bare:
			gap = 14
		}
		out = append(out, wellGroup{from: i, to: i + 1, gap: gap, bare: bare, head: a.Rows[i].Head, lost: a.Rows[i].HeadLost})
	}
	return out
}

func (s *Sheet) group(m *menus.Menus, gtx layout.Context, a *Ask, g wellGroup, kindW int) layout.Dimensions {
	if g.head != "" {
		head := g.head
		g.head = ""
		ink := theme.Text
		if g.lost {
			ink = theme.Danger
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(m.Area(a.ID+":head:"+head, m.Label(theme.FontUIBold, theme.TextSize, ink, head).Layout)),
			kit.Vspace(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return s.group(m, gtx, a, g, kindW) }),
		)
	}
	rows := a.Rows[g.from:g.to]
	ticks := HasTicks(rows)
	if g.bare {
		children := make([]layout.FlexChild, 0, len(rows))
		for i := range rows {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				d := optionLine(m, gtx, a.ID, &rows[i], i > 0)
				if g.from+i == 0 {
					s.firstRow = d.Size.Y
				}
				return d
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
	return Group(gtx, func(gtx layout.Context) layout.Dimensions {
		var children []layout.FlexChild
		table := len(a.Cols) > 0 && rows[0].Cells != nil
		counts := table && slices.ContainsFunc(rows, func(r Row) bool { return r.Count != "" })
		heads := table && slices.ContainsFunc(a.Cols, func(c Col) bool { return c.Head != "" })
		if heads {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return TableHeads(m, gtx, a.Cols, ticks) }))
		}
		for i := range rows {
			if i > 0 || heads {
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return Hair(gtx, ticks && !table) }))
			}
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				var d layout.Dimensions
				if table {
					d = tableRow(m, gtx, a.ID, &rows[i], a.Cols, ticks, counts)
				} else {
					d = DrawRow(m, gtx, a.ID, &rows[i], ticks, kindW)
				}
				if g.from+i == 0 {
					s.firstRow = d.Size.Y
				}
				return d
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func optionLine(m *menus.Menus, gtx layout.Context, prefix string, r *Row, next bool) layout.Dimensions {
	top := unit.Dp(0)
	if next {
		top = 8
	}
	id := prefix + ":row:" + r.ID
	return layout.Inset{Top: top, Right: rowPadX}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 1, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return rowTick(m, gtx, r, id)
				})
			}),
			layout.Flexed(1, m.Area(id+":title", func(gtx layout.Context) layout.Dimensions {
				words := func(gtx layout.Context) layout.Dimensions { return value(m, gtx, r, id, r.Faint) }
				if r.Tick == nil || r.TickGreyed != "" || r.SubClick != nil || r.AsideClick != nil {
					return words(gtx)
				}
				return r.Tick.Layout(gtx, words)
			})),
		)
	})
}

func tableCells(gtx layout.Context, cols []Col, ticks bool, align layout.Alignment, tick, lead layout.Widget, cell func(gtx layout.Context, i int) layout.Dimensions) layout.Dimensions {
	children := make([]layout.FlexChild, 0, 2*len(cols)+2)
	if ticks {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(tickW), gtx.Dp(tickW)))
			if tick == nil {
				return layout.Dimensions{Size: gtx.Constraints.Max}
			}
			return tick(gtx)
		}), kit.Hspace(tickGap))
	}
	for i, c := range cols {
		w := func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X, gtx.Constraints.Min.Y = gtx.Constraints.Max.X, 0
			if i == 0 {
				return lead(gtx)
			}
			if c.End {
				return layout.E.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return cell(gtx, i) })
			}
			return cell(gtx, i)
		}
		if i > 0 {
			children = append(children, kit.Hspace(tableGap))
		}
		if c.W == 0 {
			children = append(children, layout.Flexed(1, w))
			continue
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(c.W))
			return w(gtx)
		}))
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: align}.Layout(gtx, children...)
}

const tableGap unit.Dp = 16

func TableLine(gtx layout.Context, cols []Col, cell func(gtx layout.Context, i int) layout.Dimensions) layout.Dimensions {
	return layout.Inset{Top: 8, Bottom: 8, Left: rowPadX, Right: rowPadX}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return tableCells(gtx, cols, false, layout.Middle, nil, func(gtx layout.Context) layout.Dimensions { return cell(gtx, 0) }, cell)
	})
}

func TableHeads(m *menus.Menus, gtx layout.Context, cols []Col, ticks bool) layout.Dimensions {
	head := func(gtx layout.Context, i int) layout.Dimensions {
		l := m.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, cols[i].Head)
		l.MaxLines = 1
		return l.Layout(gtx)
	}
	return layout.Inset{Top: 8, Bottom: 7, Left: rowPadX, Right: rowPadX}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return tableCells(gtx, cols, ticks, layout.Middle, nil, func(gtx layout.Context) layout.Dimensions { return head(gtx, 0) }, head)
	})
}

func tableRow(m *menus.Menus, gtx layout.Context, prefix string, r *Row, cols []Col, ticks, counts bool) layout.Dimensions {
	unticked := r.Tick != nil && !r.Tick.Value || r.Check.Click != nil && !r.Check.On
	off := unticked && !r.Undecided || r.Faint
	id := prefix + ":row:" + r.ID
	cells := func(gtx layout.Context) layout.Dimensions {
		return tableCells(gtx, cols, ticks, layout.Middle,
			func(gtx layout.Context) layout.Dimensions { return rowTick(m, gtx, r, id) },
			m.Area(id+":title", func(gtx layout.Context) layout.Dimensions {
				words := func(gtx layout.Context) layout.Dimensions { return value(m, gtx, r, id, off) }
				if counts {
					words = counted(m, r, id, words)
				}
				if r.Tick == nil || r.TickGreyed != "" {
					return words(gtx)
				}
				return r.Tick.Layout(gtx, words)
			}),
			func(gtx layout.Context, i int) layout.Dimensions {
				if i-1 >= len(r.Cells) {
					return layout.Dimensions{}
				}
				c := r.Cells[i-1]
				ink := theme.Text
				switch {
				case off:
					ink = theme.TextFaint
				case c.Lost:
					ink = theme.Danger
				case c.Dim:
					ink = theme.TextDim
				}
				words := m.Area(id+":"+strconv.Itoa(i), para(m, theme.FontUI, theme.TextSize, ink, c.Text))
				if c.Caution {
					return m.CautionBefore(gtx, id+":"+strconv.Itoa(i), words)
				}
				if cols[i].End {
					gtx.Constraints.Min.X = 0
				}
				return words(gtx)
			})
	}
	return layout.Inset{Top: rowPadY - 1, Bottom: rowPadY - 1, Left: rowPadX, Right: rowPadX}.Layout(gtx, m.Area(id, func(gtx layout.Context) layout.Dimensions {
		if r.Below == nil {
			return cells(gtx)
		}
		left := unit.Dp(0)
		if counts {
			left = countW + countGap
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(cells),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 6, Bottom: 2, Left: left}.Layout(gtx, r.Below)
			}))
	}))
}

const (
	countW   unit.Dp = 24
	countGap unit.Dp = 10
)

func counted(m *menus.Menus, r *Row, id string, words layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X, gtx.Constraints.Min.Y = gtx.Dp(countW), 0
				gtx.Constraints.Max.X = gtx.Dp(countW)
				l := m.Label(theme.Digits(theme.FontUIMedium), theme.TextSize, theme.Text, r.Count)
				l.Alignment, l.MaxLines = text.End, 1
				return m.Area(id+":count", l.Layout)(gtx)
			}),
			kit.Hspace(countGap),
			layout.Flexed(1, words),
		)
	}
}

func (s *Sheet) ownWell(m *menus.Menus, gtx layout.Context, a *Ask) layout.Dimensions {
	r := groupRadius(gtx)
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			if !a.OwnGroups {
				WellBackground(gtx, gtx.Constraints.Min)
			}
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
	if x := inPage(gtx); x >= 0 {
		w := x - gtx.Dp(pagePad) - gtx.Dp(rowPadX) - gtx.Dp(colGap)
		if HasTicks(rows) {
			w -= gtx.Dp(tickW) + gtx.Dp(tickGap)
		}
		return max(w, gtx.Dp(kindMin))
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
		if rows[i].Tick != nil || rows[i].TickGreyed != "" || rows[i].Check.Click != nil || rows[i].Radio.Click != nil || rows[i].Mark != MarkNone {
			return true
		}
	}
	return false
}

func Hair(gtx layout.Context, ticks bool) layout.Dimensions {
	left := gtx.Dp(rowPadX)
	if ticks {
		left += gtx.Dp(tickW) + gtx.Dp(tickGap)
	}
	h := max(gtx.Dp(1), 1)
	kit.FillRectAt(gtx, image.Rect(left, 0, gtx.Constraints.Max.X-gtx.Dp(rowPadX), h), hairFill())
	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, h)}
}

func WellBackground(gtx layout.Context, size image.Point) {
	kit.FillRoundRect(gtx, size, groupFill(), groupRadius(gtx))
}

func kindLabel(m *menus.Menus, r *Row) widgetLabel {
	f, size := theme.FontUI, theme.TextSizeNote
	if r.KindMono {
		f, size = theme.FontMono, theme.TextSizeNote
	}
	ink := theme.TextDim
	switch {
	case r.KindLost:
		ink = theme.Danger
	case r.KindAccent:
		ink = theme.Accent
	}
	l := m.Label(f, size, ink, r.Kind)
	l.MaxLines = 2
	return widgetLabel{l.Layout}
}

func para(m *menus.Menus, f font.Font, size unit.Sp, ink color.NRGBA, text string) layout.Widget {
	l := m.Label(f, size, ink, text)
	l.MaxLines, l.LineHeightScale = 0, theme.Leading
	return l.Layout
}

func sentences(m *menus.Menus, f font.Font, size unit.Sp, ink color.NRGBA, text string) layout.Widget {
	l := m.Label(f, size, ink, text)
	l.MaxLines, l.LineHeightScale = 0, theme.Leading
	return l.Layout
}

var fontMonoMedium = font.Font{Typeface: theme.FontMono.Typeface, Weight: font.Medium}

type widgetLabel struct{ Layout layout.Widget }

func DrawRow(m *menus.Menus, gtx layout.Context, prefix string, r *Row, ticks bool, kindW int) layout.Dimensions {
	unticked := r.Tick != nil && !r.Tick.Value || r.Check.Click != nil && !r.Check.On
	off := unticked && !r.Option && !r.Undecided || r.Faint
	id := prefix + ":row:" + r.ID
	if r.Radio.Click != nil {
		return m.RingedRow(gtx, r.Radio.Click, false, func(gtx layout.Context) layout.Dimensions {
			return r.Radio.Click.Layout(gtx, kit.Labelled(id+":radio", func(gtx layout.Context) layout.Dimensions {
				return drawRow(m, gtx, r, id, off, ticks, kindW)
			}))
		})
	}
	return drawRow(m, gtx, r, id, off, ticks, kindW)
}

func drawRow(m *menus.Menus, gtx layout.Context, r *Row, id string, off, ticks bool, kindW int) layout.Dimensions {
	return layout.Inset{Top: rowPadY, Bottom: rowPadY, Left: rowPadX, Right: rowPadX}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		children := make([]layout.FlexChild, 0, 5)
		if ticks {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(tickW), gtx.Dp(tickW)+gtx.Dp(3)))
				return layout.Inset{Top: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return rowTick(m, gtx, r, id)
				})
			}), kit.Hspace(tickGap))
		}
		children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if len(r.Facts) == 0 && r.Below == nil {
				return mainLine(m, gtx, r, id, off, ticks, kindW)
			}
			parts := make([]layout.FlexChild, 0, 2+len(r.Facts))
			parts = append(parts, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return mainLine(m, gtx, r, id, off, ticks, kindW) }))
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

func rowTick(m *menus.Menus, gtx layout.Context, r *Row, id string) layout.Dimensions {
	switch {
	case r.TickGreyed != "":
		return greyedTick(m, gtx, id+":tick", r.TickGreyed)
	case r.Tick != nil:
		return tickBox(m, gtx, r.Tick, id+":tick")
	case r.Check.Click != nil:
		return checkBox(m, gtx, &r.Check, id+":tick")
	case r.Radio.Click != nil:
		semanticTick(gtx, id+":radio", r.Radio.On)
		return m.RadioFaceOver(gtx, r.Radio.On, r.Radio.Click.Hovered(), false)
	case r.Mark != MarkNone:
		return markGlyph(m, gtx, r.Mark, id+":mark")
	}
	return layout.Dimensions{Size: gtx.Constraints.Min}
}

func mainLine(m *menus.Menus, gtx layout.Context, r *Row, id string, off, ticks bool, kindW int) layout.Dimensions {
	return m.Area(id+":title", func(gtx layout.Context) layout.Dimensions { return kindAndValue(m, gtx, r, id, off, ticks, kindW) })(gtx)
}

func kindAndValue(m *menus.Menus, gtx layout.Context, r *Row, id string, off, ticks bool, kindW int) layout.Dimensions {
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
			kind := m.Area(id+":kind", l.Layout)
			switch {
			case !ticks || r.TickGreyed != "":
			case r.Tick != nil:
				return r.Tick.Layout(gtx, kind)
			case r.Check.Click != nil:
				return kit.TickPress(r.Check.Click, kind)(gtx)
			}
			return kind(gtx)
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

const nameMost = 60

func value(m *menus.Menus, gtx layout.Context, r *Row, id string, off bool) layout.Dimensions {
	ink, dim := theme.Text, theme.TextDim
	if off {
		ink = theme.TextFaint
		if !r.Faint && r.TickGreyed == "" {
			dim = theme.TextFaint
		}
	}
	main := func(gtx layout.Context) layout.Dimensions {
		if r.Field != nil {
			return r.Field(gtx)
		}
		f, fp, size := theme.FontUIMedium, theme.FontUI, theme.TextSize
		switch {
		case r.Mono:
			f, fp, size = fontMonoMedium, theme.FontMono, theme.TextSizeMono
		case len(r.Value) > nameMost && r.Click == nil:
			f = theme.FontUI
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
			return m.RingedLine(gtx, r.Click, func(gtx layout.Context) layout.Dimensions {
				return r.Click.Layout(gtx, kit.Labelled(id+":value", func(gtx layout.Context) layout.Dimensions {
					pointer.CursorText.Add(gtx.Ops)
					return val(gtx)
				}))
			})
		}
		return m.Area(id+":value", val)(gtx)
	}
	line := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !r.Caution && !r.CautionRoom {
					return layout.Dimensions{}
				}
				mark := func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 2, Right: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return m.Caution(gtx, id, kit.CautionSizeSmall)
					})
				}
				if r.Caution {
					return mark(gtx)
				}
				rec := op.Record(gtx.Ops)
				d := mark(gtx)
				rec.Stop()
				return layout.Dimensions{Size: d.Size}
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				if r.Aside == "" {
					return main(gtx)
				}
				gtx.Constraints.Min.X = 0
				full := gtx.Constraints.Max.X
				gap := gtx.Dp(10)
				rec := op.Record(gtx.Ops)
				asideInk := dim
				if r.AsideRed && !off {
					asideInk = theme.Danger
				}
				if r.AsideAmber && !off {
					asideInk = theme.Batch
				}
				face := theme.FontUI
				if r.AsideRuns {
					face = theme.Digits(face)
				}
				ad := aside(m, gtx, face, r.Aside, r.AsideClick, id+":aside", asideInk)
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
	if r.Read != nil {
		if r.Value == "" && r.Field == nil && r.Aside == "" && !r.Caution {
			return r.Read(gtx)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(line),
			kit.Vspace(2),
			layout.Rigid(r.Read),
		)
	}
	if r.Sub == "" && r.SubField == nil {
		return line(gtx)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(line),
		kit.Vspace(1),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if r.SubField != nil {
				return r.SubField(gtx)
			}
			if r.SubCaution {
				return m.CautionBefore(gtx, id+":sub", func(gtx layout.Context) layout.Dimensions {
					return aside(m, gtx, theme.FontUI, r.Sub, r.SubClick, id+":sub", dim)
				})
			}
			return aside(m, gtx, theme.FontUI, r.Sub, r.SubClick, id+":sub", dim)
		}),
	)
}

func aside(m *menus.Menus, gtx layout.Context, face font.Font, text string, c *widget.Clickable, id string, dim color.NRGBA) layout.Dimensions {
	if c == nil {
		return m.Area(id, para(m, face, theme.TextSizeNote, dim, text))(gtx)
	}
	ink := kit.StateFill(theme.Accent, theme.Accent, theme.AccentPressed, c.Pressed(), c.Hovered())
	return m.Ringed(gtx, c, gtx.Dp(3), func(gtx layout.Context) layout.Dimensions {
		return c.Layout(gtx, kit.Labelled(id, func(gtx layout.Context) layout.Dimensions {
			kit.LinkCursor(gtx.Ops)
			return para(m, face, theme.TextSizeNote, ink, text)(gtx)
		}))
	})
}

func tickBox(m *menus.Menus, gtx layout.Context, b *widget.Bool, id string) layout.Dimensions {
	return m.Ringed(gtx, b, gtx.Dp(3), func(gtx layout.Context) layout.Dimensions {
		return b.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return tickFace(m, gtx, b.Value, b.Hovered(), id)
		})
	})
}

func TickLine(m *menus.Menus, gtx layout.Context, b *widget.Bool, id, label string, off bool) layout.Dimensions {
	ink := theme.Text
	if off {
		ink = theme.TextFaint
	}
	return m.Area(id, func(gtx layout.Context) layout.Dimensions {
		return tickLineFace(m, gtx, b, id, label, ink)
	})(gtx)
}

func tickLineFace(m *menus.Menus, gtx layout.Context, b *widget.Bool, id, label string, ink color.NRGBA) layout.Dimensions {
	return b.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return m.Ringed(gtx, b, gtx.Dp(3), func(gtx layout.Context) layout.Dimensions {
					return tickFace(m, gtx, b.Value, b.Hovered(), id+":tick")
				})
			}),
			kit.Hspace(8),
			layout.Rigid(m.Label(theme.FontUI, theme.TextSizeNote, ink, label).Layout),
		)
	})
}

func tickFace(m *menus.Menus, gtx layout.Context, on, hovered bool, id string) layout.Dimensions {
	semanticTick(gtx, id, on)
	return m.CheckFace(gtx, m.Icons().Tick, on, hovered, false)
}

func greyedTick(m *menus.Menus, gtx layout.Context, id, why string) layout.Dimensions {
	face := m.Area(id+":greyed", func(gtx layout.Context) layout.Dimensions {
		semanticTick(gtx, id, false)
		return m.CheckFace(gtx, m.Icons().Tick, false, false, true)
	})
	return m.Tipped(gtx, "tooltip:"+id+":greyed", why, func(gtx layout.Context) layout.Dimensions {
		return m.GreyedStop(gtx, id, face)
	})
}

func checkBox(m *menus.Menus, gtx layout.Context, c *Check, id string) layout.Dimensions {
	return m.Ringed(gtx, c.Click, gtx.Dp(3), func(gtx layout.Context) layout.Dimensions {
		return c.Click.Layout(gtx, kit.Labelled(id, func(gtx layout.Context) layout.Dimensions {
			return tickFace(m, gtx, c.On, c.Click.Hovered(), id)
		}))
	})
}

func semanticTick(gtx layout.Context, id string, on bool) {
	state := ":off"
	if on {
		state = ":on"
	}
	defer clip.Rect{Max: image.Pt(gtx.Dp(kit.MarkSize), gtx.Dp(kit.MarkSize))}.Push(gtx.Ops).Pop()
	kit.Labelled(id+state, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{} })(gtx)
}

func markGlyph(m *menus.Menus, gtx layout.Context, mk Mark, id string) layout.Dimensions {
	mark, name := kit.StepDone, "ran"
	var drawn layout.Widget
	switch mk {
	case MarkFailed:
		mark, name = kit.StepFailed, "failed"
	case MarkSkipped:
		mark, name = kit.StepSkipped, "skipped"
	case MarkWaits:
		mark, name = kit.StepToCome, "waits"
	case MarkRuns:
		name = "runs"
		drawn = m.Loader(theme.StatusColor(core.Working), kit.LoaderSize{Box: kit.StepMarkSize, Text: theme.TextSizeNote})
	case MarkWarn:
		name = "warn"
		drawn = kit.WaitsDot
	}
	if drawn == nil {
		drawn = func(gtx layout.Context) layout.Dimensions { return kit.DrawStepMark(gtx, mark, kit.StepMarkSize) }
	}
	w := gtx.Dp(tickW)
	gtx.Constraints.Min, gtx.Constraints.Max.X = image.Pt(w, 0), w
	return layout.N.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Point{}
		return kit.LabelledBox(id+":"+name, m.OnLine(theme.TextSizeNote, kit.StepMarkSize, drawn))(gtx)
	})
}

const footWordsTall unit.Dp = 38

func FootRow(gtx layout.Context, left, words layout.Widget, buttons ...layout.Widget) layout.Dimensions {
	pad := gtx.Dp(theme.Pad)
	type part struct {
		call op.CallOp
		size image.Point
	}
	loose := gtx
	loose.Constraints.Min = image.Point{}
	take := func(w layout.Widget) part {
		m := op.Record(gtx.Ops)
		dims := w(loose)
		return part{m.Stop(), dims.Size}
	}
	var first part
	used, tall := 0, 0
	if left != nil {
		first = take(left)
		used, tall = first.size.X+pad, first.size.Y
	}
	row := make([]part, 0, len(buttons))
	for _, b := range buttons {
		if b != nil {
			p := take(b)
			row = append(row, p)
			used, tall = used+pad+p.size.X, max(tall, p.size.Y)
		}
	}
	width := gtx.Constraints.Max.X
	var said part
	over := 0
	if words != nil {
		sayIn := func(room int) part {
			g := gtx
			g.Constraints.Min, g.Constraints.Max.X = image.Pt(max(room, 0), 0), max(room, 0)
			m := op.Record(gtx.Ops)
			dims := words(g)
			return part{m.Stop(), dims.Size}
		}
		if said = sayIn(width - used); said.size.Y > gtx.Dp(footWordsTall) {
			said = sayIn(width)
			over = said.size.Y + gtx.Dp(10)
		} else {
			tall = max(tall, said.size.Y)
		}
	}
	place := func(p part, x, y int) {
		st := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		p.call.Add(gtx.Ops)
		st.Pop()
	}
	mid := func(h int) int { return over + (tall-h)/2 }
	if left != nil {
		place(first, 0, mid(first.size.Y))
	}
	if words != nil {
		if over > 0 {
			place(said, 0, 0)
		} else {
			x := 0
			if left != nil {
				x = first.size.X + pad
			}
			place(said, x, mid(said.size.Y))
		}
	}
	x := width + pad
	for _, p := range row {
		x -= p.size.X + pad
	}
	for _, p := range row {
		place(p, x, mid(p.size.Y))
		x += p.size.X + pad
	}
	return layout.Dimensions{Size: image.Pt(width, over+tall)}
}

const captionGap unit.Dp = 12

func (s *Sheet) foot(m *menus.Menus, gtx layout.Context, a *Ask) layout.Dimensions {
	if a.News != NoNews {
		return s.newsFoot(m, gtx, a)
	}
	why := kit.CmpOr(a.Yes.Off, a.Other.Off)
	if a.Other.OffUnder {
		why = a.Yes.Off
	}
	if a.Caption != nil {
		plain := *a
		plain.Caption = nil
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(a.Caption),
			kit.Vspace(captionGap),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return s.foot(m, gtx, &plain) }))
	}
	fourth := a.Later.Label != "" && !a.LaterOnNo || a.Link.Label != ""
	if !fourth || why == "" {
		return s.footRow(m, gtx, a, true)
	}
	return layout.Flex{Axis: layout.Vertical, Alignment: layout.End}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = 0
			return layout.Inset{Bottom: 6}.Layout(gtx, m.Area(a.ID+":why", para(m, theme.FontUI, theme.TextSizeNote, theme.TextDim, why)))
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return s.footRow(m, gtx, a, false) }))
}

func (s *Sheet) footRow(m *menus.Menus, gtx layout.Context, a *Ask, sayWhy bool) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if len(a.Dots) == 0 {
				return layout.Dimensions{}
			}
			defer op.Offset(image.Pt(-gtx.Dp(8), 0)).Push(gtx.Ops).Pop()
			return s.dotsButton(m, gtx, a)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if a.FeedbackAbout == nil {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: 2}.Layout(gtx, a.FeedbackAbout)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !a.small() {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return s.button(m, gtx, &s.grow, a.ID+":show-all", Button{Label: "Show All"}, false)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if a.Link.Label == "" || a.LinkByOther {
				return layout.Dimensions{}
			}
			left := theme.Pad
			if len(a.Dots) > 0 && a.FeedbackAbout == nil && !a.small() {
				left = 0
			}
			return layout.Inset{Left: left, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return s.button(m, gtx, &s.link, kit.CmpOr(a.Link.ID, a.ID+":link"), a.Link, false)
			})
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			otherOff := a.Other.Off
			if a.Other.OffUnder {
				otherOff = ""
			}
			why, id, ink := kit.CmpOr(a.Yes.Off, otherOff), a.ID+":why", theme.TextDim
			if !sayWhy {
				why = ""
			}
			if why == "" {
				why, id, ink = a.Warn, a.ID+":warn", theme.Batch
			}
			if why == "" {
				why, id, ink = a.Waits, a.ID+":waits", theme.TextDim
			}
			if why == "" && a.FootKeys != "" {
				return layout.Inset{Left: theme.Pad}.Layout(gtx, m.FootRoom(a.FootKeys))
			}
			if why == "" {
				return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 0)}
			}
			return layout.Inset{Left: theme.Pad, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return m.Area(id, para(m, theme.FontUI, theme.TextSizeNote, ink, why))(gtx)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if a.Later.Label == "" || len(a.LaterItems) == 0 || a.LaterOnNo {
				return layout.Dimensions{}
			}
			return layout.Inset{Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return s.laterMenu.LayoutLazy(m, gtx, func(gtx layout.Context) layout.Dimensions {
					s.laterMenu.Area.Activation = pointer.ButtonPrimary
					return s.button(m, gtx, &s.later, kit.CmpOr(a.Later.ID, a.ID+":later"), a.Later, a.Lit == "later")
				}, func() []menus.MenuItem { return s.sheetItems(a.LaterItems, PressLater) })
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return s.answers(m, gtx, a)
		}),
	)
}

func (s *Sheet) dotsButton(m *menus.Menus, gtx layout.Context, a *Ask) layout.Dimensions {
	h := kit.ControlRegular.Height()
	s.dotsMenu.Corner = kit.ControlCornerDp(h)
	s.dotsMenu.Width = 0
	if slices.ContainsFunc(a.Dots, func(it Item) bool { return len(it.Line) > 90 }) {
		s.dotsMenu.Width = 320
	}
	return s.dotsMenu.LayoutLazy(m, gtx, func(gtx layout.Context) layout.Dimensions {
		s.dotsMenu.Area.Activation = pointer.ButtonPrimary
		id := a.ID + ":dots"
		px := gtx.Dp(h)
		dims := m.Ringed(gtx, &s.dots, kit.ControlCorner(gtx, px), func(gtx layout.Context) layout.Dimensions {
			return s.dots.Layout(gtx, kit.Labelled(id, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints = layout.Exact(image.Pt(px, px))
				open := s.dotsMenu.Area.Active()
				kit.ChipFace(gtx, gtx.Constraints.Max, false, s.dots.Hovered(), open || m.Held(&s.dots, id))
				ink := theme.TextDim
				if open {
					ink = theme.Text
				}
				return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					side := gtx.Dp(theme.IconToolbar)
					gtx.Constraints = layout.Exact(image.Pt(side, side))
					return kit.DrawIcon(gtx, m.Icons().More, ink)
				})
			}))
		})
		if a.Lit == "dots" {
			litRing(m, gtx, id, dims.Size, dims.Size)
		}
		return dims
	}, func() []menus.MenuItem { return s.sheetItems(a.Dots, PressDots) })
}

func (s *Sheet) newsFoot(m *menus.Menus, gtx layout.Context, a *Ask) layout.Dimensions {
	return layout.Inset{Left: markSide + markGap}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = 0
		var row []layout.FlexChild
		if a.No.Label != "" || a.Other.Label != "" || a.Yes.Label != "" {
			row = append(row, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return s.answers(m, gtx, a) }), kit.Hspace(theme.PadSmall))
		}
		if len(a.Dots) > 0 {
			row = append(row, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return s.dotsButton(m, gtx, a) }))
		}
		if a.FeedbackAbout != nil {
			row = append(row, layout.Rigid(a.FeedbackAbout))
		}
		if why := kit.CmpOr(a.Yes.Off, a.Waits); why != "" {
			row = append(row, kit.Hspace(theme.Pad), layout.Flexed(1, m.Area(a.ID+":why", para(m, theme.FontUI, theme.TextSizeNote, theme.TextDim, why))))
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, row...)
	})
}

type News uint8

const (
	NoNews News = iota
	NewsFailed
	NewsSaid
)

const (
	markSide unit.Dp = 32
	markGap  unit.Dp = 12
)

func (s *Sheet) answers(m *menus.Menus, gtx layout.Context, a *Ask) layout.Dimensions {
	no := func(gtx layout.Context) layout.Dimensions {
		c := &s.no
		if a.No.Click != nil {
			c = a.No.Click
		}
		m.PassOver(c)
		if a.LaterOnNo && len(a.LaterItems) > 0 && a.No.Off == "" {
			m.PassOver(&s.later)
			s.laterMenu.Area.Activation = pointer.ButtonPrimary
			return s.splitWith(m, gtx, c, kit.CmpOr(a.No.ID, a.ID+":no"), a.No, a.Lit == "no", &s.later, a.ID+":later", &s.laterMenu,
				func() []menus.MenuItem { return s.sheetItems(a.LaterItems, PressLater) })
		}
		return s.button(m, gtx, c, kit.CmpOr(a.No.ID, a.ID+":no"), a.No, a.Lit == "no")
	}
	other := func(gtx layout.Context) layout.Dimensions {
		return s.answer(m, gtx, a.ID, &s.other, kit.CmpOr(a.Other.ID, a.ID+":other"), a.Other, a.Lit == "other", a.More)
	}
	yes := func(gtx layout.Context) layout.Dimensions {
		more := a.More
		if a.Other.Label != "" {
			more = nil
		}
		return s.answer(m, gtx, a.ID, &s.yes, kit.CmpOr(a.Yes.ID, a.ID+":yes"), a.Yes, a.Lit == "yes", more)
	}
	type part struct {
		label string
		w     layout.Widget
	}
	link := func(gtx layout.Context) layout.Dimensions {
		return s.button(m, gtx, &s.link, kit.CmpOr(a.Link.ID, a.ID+":link"), a.Link, false)
	}
	byOther := ""
	if a.LinkByOther {
		byOther = a.Link.Label
	}
	parts := []part{{a.No.Label, no}, {byOther, link}, {a.Other.Label, other}, {a.Yes.Label, yes}}
	if a.Lead {
		parts[0], parts[3] = parts[3], parts[0]
	}
	children := make([]layout.FlexChild, 0, len(parts))
	for _, p := range parts {
		if p.label == "" {
			continue
		}
		var left unit.Dp
		if len(children) > 0 {
			left = theme.Pad
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: left}.Layout(gtx, p.w)
		}))
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
}

func (s *Sheet) answer(m *menus.Menus, gtx layout.Context, sheet string, own *widget.Clickable, id string, b Button, lit bool, more []Item) layout.Dimensions {
	c := own
	if b.Click != nil {
		c = b.Click
	}
	m.PassOver(c)
	m.PassOver(&s.arrow)
	if b.Count != "" && b.Off == "" {
		return s.counted(m, gtx, c, id, b, lit)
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
		out = append(out, menus.MenuItem{Id: id, Label: it.Label, Line: it.Line, Hint: it.Hint, Caution: it.Caution, Grants: it.Grants,
			Disabled: it.Off, Danger: it.Danger, Ticked: it.Ticked, Number: it.Number, Action: func() { pick(id) }})
	}
	return out
}

func (s *Sheet) button(m *menus.Menus, gtx layout.Context, c *widget.Clickable, id string, b Button, lit bool) layout.Dimensions {
	var dims layout.Dimensions
	switch {
	case b.Off != "":
		face := m.Area(id+":disabled", func(gtx layout.Context) layout.Dimensions {
			return layout.Background{}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					return kit.GreyedButtonFace(gtx)
				},
				func(gtx layout.Context) layout.Dimensions {
					return kit.ButtonInset(kit.ButtonRegular).Layout(gtx, m.Label(theme.FontUIMedium, theme.TextSize, theme.TextFaint, b.Label).Layout)
				})
		})
		dims = m.Tipped(gtx, "tooltip:"+id, b.Off, func(gtx layout.Context) layout.Dimensions { return m.GreyedStop(gtx, id, face) })
	default:
		label := chordLabel(m, b)
		if b.Menu {
			label = func(ink color.NRGBA) layout.Widget {
				return func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(chordLabel(m, b)(ink)), kit.Hspace(theme.PadSmall),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return kit.SmallIconColour(gtx, m.Icons().Dropdown, theme.IconInline, ink)
						}))
				}
			}
		}
		dims = m.ButtonWith(gtx, c, id, b.Kind, kit.ButtonRegular, label)
	}
	if lit {
		litRing(m, gtx, id, dims.Size, dims.Size)
	}
	return dims
}

const litOverKey = "asksheet.lit-over"

func litOver(gtx layout.Context, over bool) layout.Context {
	if !over {
		return gtx
	}
	return withValue(gtx, litOverKey, true)
}

func litRing(m *menus.Menus, gtx layout.Context, id string, size, whole image.Point) {
	r := kit.ButtonCorner(gtx, whole.Y)
	if over, _ := gtx.Values[litOverKey].(bool); over {
		m.Ring(gtx, id, image.Rectangle{Max: whole}, r)
	} else {
		m.RingHere(gtx, id, image.Rectangle{Max: whole}, r)
	}
	g := gtx
	g.Constraints = layout.Exact(size)
	kit.LabelledBox(id+":lit", func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: size} })(g)
}

func ChordLabel(m *menus.Menus, b Button) func(color.NRGBA) layout.Widget { return chordLabel(m, b) }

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
		if b.ChordFaint {
			chord = faintChord(b.Kind, ink)
		}
		return func(gtx layout.Context) layout.Dimensions {
			if b.ChordOff {
				gtx.Constraints.Min = image.Point{}
				rec := op.Record(gtx.Ops)
				tip := m.Label(theme.FontUI, theme.TextSizeSmall, chord, b.Chord).Layout(gtx)
				rec.Stop()
				rec = op.Record(gtx.Ops)
				word := m.Label(theme.FontUIMedium, theme.TextSize, ink, b.Label).Layout(gtx)
				call := rec.Stop()
				w := word.Size.X + gtx.Dp(7) + tip.Size.X
				st := op.Offset(image.Pt((w-word.Size.X)/2, 0)).Push(gtx.Ops)
				call.Add(gtx.Ops)
				st.Pop()
				return layout.Dimensions{Size: image.Pt(w, word.Size.Y), Baseline: word.Baseline}
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(m.Label(theme.FontUIMedium, theme.TextSize, ink, b.Label).Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					room := gtx.Constraints.Max.X
					gtx.Constraints.Max.X = gtx.Dp(400)
					rec := op.Record(gtx.Ops)
					d := layout.Inset{Left: 7}.Layout(gtx, m.Label(theme.FontUI, theme.TextSizeSmall, chord, b.Chord).Layout)
					call := rec.Stop()
					if d.Size.X > room {
						return layout.Dimensions{}
					}
					call.Add(gtx.Ops)
					return d
				}),
			)
		}
	}
}

func faintChord(kind kit.ButtonKind, ink color.NRGBA) color.NRGBA {
	if kind == kit.ButtonPlain {
		return theme.TextFaint
	}
	c := ink
	c.A = uint8(int(c.A) * 2 / 5)
	return c
}

func (s *Sheet) split(m *menus.Menus, gtx layout.Context, sheet string, btn *widget.Clickable, id string, b Button, lit bool, more []Item) layout.Dimensions {
	s.moreMenu.Area.Activation = pointer.ButtonPrimary
	return s.splitWith(m, gtx, btn, id, b, lit, &s.arrow, sheet+":more", &s.moreMenu, func() []menus.MenuItem { return s.sheetItems(more, PressMore) })
}

func (s *Sheet) splitWith(m *menus.Menus, gtx layout.Context, btn *widget.Clickable, id string, b Button, lit bool,
	arrow *widget.Clickable, arrowID string, menu *menus.Menu, items func() []menus.MenuItem) layout.Dimensions {
	ink := kit.ButtonInk(b.Kind)
	inset := kit.ButtonInset(kit.ButtonRegular)
	gtx.Constraints.Min = image.Point{}
	rec := op.Record(gtx.Ops)
	ld := inset.Layout(gtx, chordLabel(m, b)(ink))
	lcall := rec.Stop()
	h := ld.Size.Y
	aw := gtx.Dp(26)
	r := kit.ButtonCorner(gtx, h)
	plain := b.Kind == kit.ButtonPlain
	fill := func(c *widget.Clickable, cid string) color.NRGBA {
		held, over := m.Held(c, cid), c.Hovered()
		if plain {
			veil := theme.Text
			veil.A = 0x0e
			switch {
			case held:
				veil.A = 0x22
			case over:
				veil.A = 0x18
			}
			return veil
		}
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
	if b.Kind == kit.ButtonPrimary {
		m.PrimaryIDs = append(m.PrimaryIDs, id)
	}
	func() {
		defer op.Offset(image.Pt(ld.Size.X, 0)).Push(gtx.Ops).Pop()
		menu.Leftward = true
		menu.Width = 420
		menu.Lift = s.lift
		menu.LayoutLazy(m, gtx, func(gtx layout.Context) layout.Dimensions {
			return m.Ringed(gtx, arrow, r, func(gtx layout.Context) layout.Dimensions {
				return arrow.Layout(gtx, kit.Labelled(arrowID, func(gtx layout.Context) layout.Dimensions {
					rr := clip.RRect{Rect: image.Rect(0, 0, aw, h), NE: r, SE: r}
					f := fill(arrow, arrowID)
					if menu.Area.Active() && !plain {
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
		}, items)
	}()
	if lit {
		litRing(m, gtx, id, left.Size, image.Pt(left.Size.X+aw, left.Size.Y))
	}
	return layout.Dimensions{Size: image.Pt(ld.Size.X+aw, h), Baseline: ld.Baseline}
}

func (s *Sheet) counted(m *menus.Menus, gtx layout.Context, btn *widget.Clickable, id string, b Button, lit bool) layout.Dimensions {
	ink := kit.ButtonInk(b.Kind)
	inset := kit.ButtonInset(kit.ButtonRegular)
	gtx.Constraints.Min = image.Point{}
	rec := op.Record(gtx.Ops)
	ld := inset.Layout(gtx, chordLabel(m, b)(ink))
	lcall := rec.Stop()
	rec = op.Record(gtx.Ops)
	cd := m.Area(id+":count", func(gtx layout.Context) layout.Dimensions {
		return inset.Layout(gtx, m.Label(theme.FontUIMedium, theme.TextSize, ink, b.Count).Layout)
	})(gtx)
	ccall := rec.Stop()
	h := max(ld.Size.Y, cd.Size.Y)
	r := kit.ButtonCorner(gtx, h)
	size := image.Pt(ld.Size.X+cd.Size.X, h)
	if b.Kind == kit.ButtonPrimary {
		m.PrimaryIDs = append(m.PrimaryIDs, id)
	}
	dims := m.Ringed(gtx, btn, r, func(gtx layout.Context) layout.Dimensions {
		return btn.Layout(gtx, kit.Labelled(id, func(gtx layout.Context) layout.Dimensions {
			fgtx := gtx
			fgtx.Constraints.Min = size
			m.ButtonFace(fgtx, btn, id, b.Kind)
			lcall.Add(gtx.Ops)
			line := ink
			line.A = 70
			kit.FillRectAt(gtx, image.Rect(ld.Size.X, gtx.Dp(5), ld.Size.X+max(gtx.Dp(1), 1), h-gtx.Dp(5)), line)
			st := op.Offset(image.Pt(ld.Size.X, 0)).Push(gtx.Ops)
			ccall.Add(gtx.Ops)
			st.Pop()
			return layout.Dimensions{Size: size, Baseline: ld.Baseline}
		}))
	})
	if lit {
		litRing(m, gtx, id, dims.Size, dims.Size)
	}
	return dims
}

func anyPart(m *menus.Menus, f font.Font, size unit.Sp, words string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = 0
		macro := op.Record(gtx.Ops)
		dims := layout.Inset{Left: 6, Right: 6, Top: 1, Bottom: 2}.Layout(gtx, m.Label(f, size, theme.Caution, words).Layout)
		call := macro.Stop()
		kit.TagFace(gtx, dims.Size, theme.Caution)
		call.Add(gtx.Ops)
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

func (a *Ask) hasWell() bool { return a.Well != nil || len(a.Rows) > 0 }

func (a *Ask) small() bool { return a.Small && a.hasWell() }
