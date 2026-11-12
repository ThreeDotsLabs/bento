package ui

import (
	"image"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const (
	ovLookSide unit.Dp = 150
	ovLookTop  unit.Dp = 28
)

type ovLook struct {
	pane core.ID
}

func (l *ovLook) open() bool { return l.pane != "" }
func (l *ovLook) close()     { l.pane = "" }

func (l *ovLook) toggle(u *UI, v *overviewView, id core.ID) {
	if l.open() || id == "" || id == core.CallerConcierge {
		l.close()
		return
	}
	if _, ok := v.shownOf(id); !ok {
		return
	}
	l.pane = id
}

func (l *ovLook) openCard(u *UI, v *overviewView) {
	id := l.pane
	l.close()
	v.open(u, id)
}

func (l *ovLook) key(u *UI, v *overviewView, e key.Event) bool {
	if e.Modifiers != 0 {
		return false
	}
	switch e.Name {
	case key.NameSpace:
		l.close()
	case key.NameReturn, key.NameEnter:
		l.openCard(u, v)
	case key.NameUpArrow, key.NameDownArrow, key.NameLeftArrow, key.NameRightArrow:
		v.board.key(u, v, e)
		l.pane = u.state.Overview.Selected
	}
	return true
}

func (l *ovLook) layout(u *UI, gtx layout.Context, v *overviewView, area image.Rectangle) {
	if !l.open() || u.overviewInside() {
		return
	}
	s, ok := v.shownOf(l.pane)
	if !ok {
		l.close()
		return
	}
	func() {
		defer clip.Rect(area).Push(gtx.Ops).Pop()
		fillRectAt(gtx, area, theme.Mix(theme.Bg, colour{A: 0xff}, 0.5))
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
	sc := theme.TerminalOf(u.terminalMode())
	u.surface(gtx, rad, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: size} })
	fillRoundRectAt(gtx, image.Rectangle{Max: size}, sc.BG, rad)
	headH := gtx.Dp(42)
	fillRoundRectAt(gtx, image.Rect(0, 0, size.X, headH), theme.Surface, rad)
	fillRectAt(gtx, image.Rect(0, headH-rad, size.X, headH), theme.Surface)
	fillRectAt(gtx, image.Rect(0, headH, size.X, headH+1), theme.Border)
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

func (l *ovLook) headRow(u *UI, gtx layout.Context, v *overviewView, s *ovShown) layout.Dimensions {
	{
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.chipFace(gtx, u.label(theme.FontUIBold, theme.TextSizeSmall, theme.TextDim, "Quick look").Layout)
			}),
			hspace(10),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.board.dot(u, gtx, s) }),
			hspace(10),
			layout.Rigid(u.area("overview-look:"+string(l.pane), u.label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, s.title).Layout)),
			hspace(10),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				lb := u.label(theme.FontMono, theme.TextSizeNote, theme.TextFaint, whereOf(s))
				lb.MaxLines = 1
				return lb.Layout(gtx)
			}),
			layout.Rigid(u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Read only · nothing you type reaches it").Layout),
		)
	}
}

func (l *ovLook) body(u *UI, gtx layout.Context, s *ovShown, size image.Point, headH int, sc theme.TerminalScheme) {
	t := u.shells(l.pane)
	if t == nil {
		return
	}
	body := image.Rect(gtx.Dp(22), headH+1+gtx.Dp(16), size.X-gtx.Dp(22), size.Y-gtx.Dp(16))
	tp := &u.term
	tp.sc = sc
	tp.measure(u, gtx)
	u.termWatch.drew(t)
	if tp.cellH <= 0 || body.Dy() <= 0 {
		return
	}
	snap := t.Snapshot()
	from, n := tileRows(snap, s.agent != nil, body.Dy()/tp.cellH)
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
	defer op.Offset(image.Pt(body.Min.X, body.Max.Y-n*tp.cellH)).Push(gtx.Ops).Pop()
	tp.drawRows(u, gtx, sub, &u.term.state(l.pane).drawn, nil, nil, false)
}
