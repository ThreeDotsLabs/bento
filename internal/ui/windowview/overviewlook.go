package windowview

import (
	"image"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const (
	ovLookSide unit.Dp = 150
	ovLookTop  unit.Dp = 28
)

type ovLook struct {
	Pane core.ID
}

func (l *ovLook) open() bool { return l.Pane != "" }

func (l *ovLook) close() { l.Pane = "" }

func (l *ovLook) toggle(u *WindowView, v *OverviewView, id core.ID) {
	if l.open() || id == "" || id == core.CallerConcierge {
		l.close()
		return
	}
	if _, ok := v.ShownOf(id); !ok {
		return
	}
	l.Pane = id
}

func (l *ovLook) openCard(u *WindowView, v *OverviewView) {
	id := l.Pane
	l.close()
	v.Open(u, id)
}

func (l *ovLook) key(u *WindowView, v *OverviewView, e key.Event) bool {
	if e.Modifiers != 0 {
		return false
	}
	switch e.Name {
	case key.NameSpace:
		l.close()
	case key.NameReturn, key.NameEnter:
		l.openCard(u, v)
	case key.NameUpArrow, key.NameDownArrow, key.NameLeftArrow, key.NameRightArrow:
		v.Board.key(u, v, e)
		l.Pane = u.State().Overview.Selected
	}
	return true
}

func (l *ovLook) layout(u *WindowView, gtx layout.Context, v *OverviewView, area image.Rectangle) {
	if !l.open() || u.OverviewInside() {
		return
	}
	s, ok := v.ShownOf(l.Pane)
	if !ok {
		l.close()
		return
	}
	func() {
		defer clip.Rect(area).Push(gtx.Ops).Pop()
		kit.FillRectAt(gtx, area, theme.Mix(theme.Bg, kit.Colour{A: 0xff}, 0.5))
	}()
	side := min(gtx.Dp(ovLookSide), area.Dx()/8)
	r := image.Rect(area.Min.X+side, area.Min.Y+gtx.Dp(ovLookTop), area.Max.X-side, area.Max.Y-gtx.Dp(ovLookTop))
	if r.Dx() <= 0 || r.Dy() <= gtx.Dp(42) {
		return
	}
	defer op.Offset(r.Min).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(r.Size())
	rad := gtx.Dp(14)
	size := r.Size()
	sc := theme.TerminalOf(u.TerminalModeNow())
	u.Surface(gtx, rad, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: size} })
	kit.FillRoundRectAt(gtx, image.Rectangle{Max: size}, sc.BG, rad)
	headH := gtx.Dp(42)
	kit.FillRoundRectAt(gtx, image.Rect(0, 0, size.X, headH), theme.Surface, rad)
	kit.FillRectAt(gtx, image.Rect(0, headH-rad, size.X, headH), theme.Surface)
	kit.FillRectAt(gtx, image.Rect(0, headH, size.X, headH+1), theme.Border)
	func() {
		gtx := gtx
		gtx.Constraints = layout.Exact(image.Pt(size.X, headH))
		layout.Inset{Left: 16, Right: 16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return ovMid(gtx, func(gtx layout.Context) layout.Dimensions {
				return l.headRow(u, gtx, v, s)
			})
		})
	}()
	l.body(u, gtx, s, size, headH, sc)
}

func (l *ovLook) headRow(u *WindowView, gtx layout.Context, v *OverviewView, s *OvShown) layout.Dimensions {
	{
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.chipFace(gtx, u.Label(theme.FontUIBold, theme.TextSizeSmall, theme.TextDim, "Quick look").Layout)
			}),
			kit.Hspace(10),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.Board.dot(u, gtx, s) }),
			kit.Hspace(10),
			layout.Rigid(u.Area("overview-look:"+string(l.Pane), u.Label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, s.Title).Layout)),
			kit.Hspace(10),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				lb := u.Label(theme.FontMono, theme.TextSizeNote, theme.TextFaint, whereOf(s))
				lb.MaxLines = 1
				return lb.Layout(gtx)
			}),
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Read only · nothing you type reaches it").Layout),
		)
	}
}

func (l *ovLook) body(u *WindowView, gtx layout.Context, s *OvShown, size image.Point, headH int, sc theme.TerminalScheme) {
	t := u.Shells()(l.Pane)
	if t == nil {
		return
	}
	body := image.Rect(gtx.Dp(22), headH+1+gtx.Dp(16), size.X-gtx.Dp(22), size.Y-gtx.Dp(16))
	tp := &u.Term
	tp.sc = sc
	tp.Measure(u, gtx)
	u.TermWatch.Drew(t)
	if tp.CellH <= 0 || body.Dy() <= 0 {
		return
	}
	snap := t.Snapshot()
	from, n := TileRows(snap, s.Agent != nil, body.Dy()/tp.CellH)
	if n <= 0 {
		return
	}
	sub := snap
	sub.Rows = n
	sub.Cells = snap.Cells[from*snap.Cols : (from+n)*snap.Cols]
	sub.Wrapped = nil
	if len(snap.RowHash) >= from+n {
		sub.RowHash = snap.RowHash[from : from+n]
	} else {
		sub.RowHash = nil
	}
	defer clip.Rect(body).Push(gtx.Ops).Pop()
	defer op.Offset(image.Pt(body.Min.X, body.Max.Y-n*tp.CellH)).Push(gtx.Ops).Pop()
	tp.drawRows(u, gtx, sub, &u.Term.State(l.Pane).Drawn, nil, nil, false)
}
