package ui

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type DemoMode int

const (
	DemoPlaying DemoMode = iota
	DemoPaused
	DemoDriving
)

type DemoAction int

const (
	DemoNone DemoAction = iota
	DemoExit
	DemoPause
	DemoGoOn
	DemoTakeOver
	DemoDismiss
	DemoNewSpace
	DemoStartWork
	DemoWatchAgain
)

type DemoFrame struct {
	Mode              DemoMode
	Chapter, Chapters int
	Step              string
	Elapsed, Length   time.Duration
	YoursAsks         bool
	Yours             op.CallOp
	YoursSize         image.Point
	Hand              *DemoHand
	Keycap            string
	KeycapAge         time.Duration
	Stop              *DemoStop
	Title             string
	Speed             int
	Clock             time.Time
	Setup             bool
}

type DemoHand struct {
	At    f32.Point
	Press time.Duration
}

type DemoStop struct {
	Head, Line string
	Anchor     image.Rectangle
	Watch      []image.Rectangle
	Age, Left  time.Duration
	At         image.Point
}

type demoLayer struct {
	exit, exitCard, goOn, takeOver widget.Clickable
	newSpace, startWork, again     widget.Clickable
	see, skip, watch               widget.Clickable
	catch                          int
	paused                         string
	stopPanel                      image.Rectangle
	stopDot, stopEnd               f32.Point
}

const demoBarHeight = theme.TitleBarHeight

const DemoBarDp = demoBarHeight

func (u *UI) DemoBarHeight(gtx layout.Context) int { return gtx.Dp(demoBarHeight) }

const demoBarRight = theme.Pad + theme.PadSmall

func (u *UI) LayoutDemoBar(gtx layout.Context, f DemoFrame) DemoAction {
	act := DemoNone
	if u.demo.exit.Clicked(gtx) {
		act = DemoExit
	}
	words := ""
	switch f.Mode {
	case DemoPaused:
		words += " · paused"
	case DemoDriving:
		words += " · You're driving · Return plays on"
	}
	dots := ""
	for i := 1; i <= f.Chapters; i++ {
		if i == f.Chapter {
			dots += "●"
		} else {
			dots += "○"
		}
	}
	if f.Chapters > 0 {
		words += fmt.Sprintf(" · %s %d of %d", dots, f.Chapter, f.Chapters)
	}
	if f.Step != "" && f.Mode != DemoDriving {
		words += " · " + f.Step
	}
	if f.Length > 0 {
		words += " · " + clockText(f.Elapsed) + " / " + clockText(f.Length)
	}
	asks := f.YoursAsks || u.state.WaitingCount() > 0
	left := theme.Pad + theme.PadSmall + unit.Dp(float32(u.titleInset)*100/float32(u.interfaceZoom()))
	var wordsEnd, gapEnd int
	dims := hbar(gtx, demoBarHeight-1, theme.BetaFill, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: left, Right: demoBarRight}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = 0
					d := u.area("demo-bar:words", func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(u.withBetaMark(core.BetaDemo, u.label(theme.FontUIBold, theme.TextSizeNote, theme.BetaInk, "Demo").Layout)),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								l := u.label(theme.FontUIBold, theme.TextSizeNote, theme.BetaInk, words)
								l.MaxLines = 1
								return l.Layout(gtx)
							}),
						)
					})(gtx)
					wordsEnd, gapEnd = d.Size.X, gtx.Constraints.Max.X
					return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, d.Size.Y)}
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if f.Speed <= 1 {
						return layout.Dimensions{}
					}
					return layout.Inset{Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.demoChip(gtx, fmt.Sprintf("×%d  %s", f.Speed, f.Clock.Local().Format("15:04:05")))
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.demoYours(gtx, f, asks)
				}),
				hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.button(gtx, &u.demo.exit, "btn:exit-demo", "Exit Demo  Esc", true)
				}),
			)
		})
	})
	paint.FillShape(gtx.Ops, theme.BetaEdge, clip.Rect{Min: image.Pt(0, dims.Size.Y), Max: image.Pt(gtx.Constraints.Max.X, gtx.Dp(demoBarHeight))}.Op())
	u.dragRegions = u.dragRegions[:0]
	if u.titleInset > 0 {
		h := gtx.Dp(demoBarHeight)
		start := gtx.Dp(left)
		u.titleDragArea(gtx, image.Rect(0, 0, start, h))
		u.titleDragArea(gtx, image.Rect(start+wordsEnd+gtx.Dp(theme.Pad), 0, start+gapEnd, h))
	}
	return act
}

const (
	demoThumbW unit.Dp = 36
	demoThumbH unit.Dp = 22
)

func (u *UI) demoYours(gtx layout.Context, f DemoFrame, asks bool) layout.Dimensions {
	picture := f.Yours != (op.CallOp{}) && f.YoursSize.X > 0 && f.YoursSize.Y > 0 && len(u.state.Spaces) > 0
	return u.area("demo:yours", func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !picture {
					return layout.Dimensions{}
				}
				w, h := gtx.Dp(demoThumbW), gtx.Dp(demoThumbH)
				r := image.Rect(0, 0, w, h)
				s := min(float32(w)/float32(f.YoursSize.X), float32(h)/float32(f.YoursSize.Y))
				m := op.Record(gtx.Ops)
				f.Yours.Add(gtx.Ops)
				call := m.Stop()
				cl := clip.UniformRRect(r, gtx.Dp(3)).Push(gtx.Ops)
				paint.FillShape(gtx.Ops, theme.Bg, clip.Rect(r).Op())
				t := op.Affine(f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(s, s))).Push(gtx.Ops)
				call.Add(gtx.Ops)
				t.Pop()
				cl.Pop()
				u.strokes.rrect(gtx, r, gtx.Dp(3), 1, theme.BetaEdge)
				if asks {
					d := gtx.Dp(8)
					fillEllipse(gtx, image.Rect(w-d+gtx.Dp(3), -gtx.Dp(3), w+gtx.Dp(3), d-gtx.Dp(3)), theme.StatusColor(core.Blocked))
				}
				return layout.Dimensions{Size: image.Pt(w, h)}
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !picture {
					return layout.Dimensions{}
				}
				return layout.Spacer{Width: theme.PadSmall + 2}.Layout(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				dims := u.label(theme.FontUI, theme.TextSizeSmall, theme.BetaInk, "Your bento").Layout(gtx)
				if asks && !picture {
					d := gtx.Dp(7)
					dot := image.Rect(dims.Size.X, 0, dims.Size.X+d, d)
					fillEllipse(gtx, dot, theme.StatusColor(core.Blocked))
					dims.Size.X += d
				}
				return dims
			}),
		)
	})(gtx)
}

func (u *UI) LayoutDemoOver(gtx layout.Context, f DemoFrame, reduce bool) DemoAction {
	return u.layoutDemoOver(gtx, f, reduce, image.Rectangle{Max: gtx.Constraints.Max})
}

func (u *UI) layoutDemoOver(gtx layout.Context, f DemoFrame, reduce bool, box image.Rectangle) DemoAction {
	act := DemoNone
	tag := &u.demo.catch
	for {
		ev, ok := gtx.Event(key.Filter{Name: key.NameEscape}, key.Filter{Name: key.NameReturn}, key.Filter{Name: key.NameEnter}, key.Filter{Name: "", Optional: key.ModShift | key.ModCommand | key.ModAlt | key.ModCtrl})
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press || modifierKey(e.Name) {
			continue
		}
		switch {
		case e.Name == key.NameEscape:
			act = DemoExit
		case e.Name == key.NameReturn || e.Name == key.NameEnter:
			switch {
			case f.Stop != nil && f.Mode == DemoPlaying:
				act = DemoDismiss
			case f.Mode != DemoPlaying:
				act = DemoGoOn
			}
		case f.Mode == DemoPlaying:
			act = DemoPause
			u.demo.paused = fmt.Sprintf("key %q %v", e.Name, e.Modifiers)
		}
	}
	if f.Mode != DemoDriving {
		for {
			ev, ok := gtx.Event(pointer.Filter{Target: tag, Kinds: pointer.Press | pointer.Release | pointer.Cancel})
			if !ok {
				break
			}
			if e, ok := ev.(pointer.Event); ok && e.Kind == pointer.Press && act == DemoNone {
				if f.Stop != nil && f.Mode == DemoPlaying {
					act = DemoDismiss
				} else if f.Mode == DemoPlaying {
					act = DemoPause
					u.demo.paused = fmt.Sprintf("press at %.0f,%.0f buttons %v source %v", e.Position.X, e.Position.Y, e.Buttons, e.Source)
				}
			}
		}
		area := clip.Rect(box).Push(gtx.Ops)
		event.Op(gtx.Ops, tag)
		area.Pop()
	}
	drawn := op.Record(gtx.Ops)
	defer func() { op.Defer(gtx.Ops, drawn.Stop()) }()
	inBox := op.Offset(box.Min).Push(gtx.Ops)
	size := box.Size()
	boxed := gtx
	boxed.Constraints = layout.Exact(size)
	if u.demo.goOn.Clicked(gtx) {
		act = DemoGoOn
	}
	if u.demo.exitCard.Clicked(gtx) {
		act = DemoExit
	}
	if u.demo.takeOver.Clicked(gtx) {
		act = DemoTakeOver
	}
	if u.demo.newSpace.Clicked(gtx) {
		act = DemoNewSpace
	}
	if u.demo.startWork.Clicked(gtx) {
		act = DemoStartWork
	}
	if u.demo.again.Clicked(gtx) {
		act = DemoWatchAgain
	}

	if f.Keycap != "" {
		u.demoKeycap(boxed, size, f.Keycap, f.KeycapAge, reduce)
	}
	inBox.Pop()
	u.demo.stopPanel = image.Rectangle{}
	if f.Stop != nil {
		u.demoStop(gtx, gtx.Constraints.Max, box, *f.Stop, reduce)
	}
	if f.Hand != nil && f.Mode != DemoDriving {
		demoHand(gtx, *f.Hand, reduce)
	}
	if f.Title != "" {
		whole := gtx
		whole.Constraints = layout.Exact(gtx.Constraints.Max)
		paint.FillShape(gtx.Ops, color.NRGBA{A: 255}, clip.Rect{Max: gtx.Constraints.Max}.Op())
		layout.Center.Layout(whole, u.label(theme.FontUIBold, theme.TextSizeCut, color.NRGBA{R: 255, G: 255, B: 255, A: 255}, f.Title).Layout)
	}
	inBox = op.Offset(box.Min).Push(gtx.Ops)
	defer inBox.Pop()
	if f.Mode == DemoPaused {
		u.demoCard(boxed, size, "Paused", []demoChoice{
			{&u.demo.goOn, "btn:demo-go-on", "Go On  Return", true, ""},
			{&u.demo.takeOver, "btn:demo-take-over", "Take Over", false, ""},
			{&u.demo.exitCard, "btn:demo-exit", "Exit Demo  Esc", false, ""},
		}, "Take Over to click around the sample.")
	}
	if f.Setup {
		u.demoCard(boxed, size, "Now on your own code", []demoChoice{
			{&u.demo.newSpace, "btn:demo-new-space", "New Space…", true, "A folder on your Mac."},
			{&u.demo.startWork, "btn:demo-start-work", "Start Work from a Link…", false, "An issue or pull request link: bento clones it and starts."},
			{&u.demo.again, "btn:demo-watch-again", "Watch Again", false, "The run from the start."},
		}, "Your bento is one press away, as you left it.")
	}
	return act
}

type demoChoice struct {
	c       *widget.Clickable
	id      string
	label   string
	primary bool
	line    string
}

func (u *UI) demoCard(gtx layout.Context, size image.Point, title string, choices []demoChoice, note string) {
	paint.FillShape(gtx.Ops, theme.Overlay, clip.Rect{Max: size}.Op())
	m := op.Record(gtx.Ops)
	gc := gtx
	gc.Constraints = layout.Constraints{Max: image.Pt(gtx.Dp(420), size.Y)}
	dims := u.surface(gc, gtx.Dp(theme.Radius), func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(theme.Pad*2).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			kids := []layout.FlexChild{
				layout.Rigid(u.label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, title).Layout),
				vspace(theme.Pad),
			}
			for _, ch := range choices {
				ch := ch
				kids = append(kids, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.button(gtx, ch.c, ch.id, ch.label, ch.primary)
				}))
				if ch.line != "" {
					kids = append(kids, vspace(2), layout.Rigid(u.dim(ch.line).Layout))
				}
				kids = append(kids, vspace(theme.PadSmall))
			}
			kids = append(kids, vspace(theme.PadSmall), layout.Rigid(u.dim(note).Layout))
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
		})
	})
	call := m.Stop()
	at := image.Pt((size.X-dims.Size.X)/2, (size.Y-dims.Size.Y)/2)
	t := op.Offset(at).Push(gtx.Ops)
	call.Add(gtx.Ops)
	t.Pop()
}

func (u *UI) demoChip(gtx layout.Context, text string) layout.Dimensions {
	gtx.Constraints.Min = image.Point{}
	m := op.Record(gtx.Ops)
	l := u.label(theme.FontUIBold, theme.TextSizeNote, theme.Text, text)
	dims := layout.Inset{Left: theme.Pad, Right: theme.Pad, Top: 2, Bottom: 2}.Layout(gtx, l.Layout)
	call := m.Stop()
	return u.area("demo-chip", func(gtx layout.Context) layout.Dimensions {
		fillRoundRectAt(gtx, image.Rectangle{Max: dims.Size}, theme.Popup, dims.Size.Y/2)
		u.strokes.rrect(gtx, image.Rectangle{Max: dims.Size}, dims.Size.Y/2, 1, theme.BorderLight)
		call.Add(gtx.Ops)
		return dims
	})(gtx)
}

func (u *UI) demoKeycap(gtx layout.Context, size image.Point, text string, age time.Duration, reduce bool) {
	alpha := 1 - clamp01(float32((age-450*time.Millisecond).Seconds()/0.15))
	if alpha <= 0 {
		return
	}
	gtx.Constraints.Min = image.Point{}
	m := op.Record(gtx.Ops)
	dims := layout.Inset{Left: theme.Pad, Right: theme.Pad, Top: theme.PadSmall, Bottom: theme.PadSmall + 2}.Layout(gtx,
		u.label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, text).Layout)
	call := m.Stop()
	lift := 0
	if !reduce {
		lift = int(float32(gtx.Dp(6)) * (1 - clamp01(float32(age.Seconds()/0.1))))
	}
	at := image.Pt((size.X-dims.Size.X)/2, size.Y-dims.Size.Y-gtx.Dp(48)+lift)
	t := op.Offset(at).Push(gtx.Ops)
	defer paint.PushOpacity(gtx.Ops, alpha).Pop()
	r := image.Rectangle{Max: dims.Size}
	fillRoundRectAt(gtx, r.Add(image.Pt(0, gtx.Dp(2))), theme.BorderLight, gtx.Dp(7))
	fillRoundRectAt(gtx, r, theme.Popup, gtx.Dp(7))
	u.strokes.rrect(gtx, r, gtx.Dp(7), 1, theme.BorderLight)
	call.Add(gtx.Ops)
	t.Pop()
}

func demoHand(gtx layout.Context, h DemoHand, reduce bool) {
	if h.Press > 0 && h.Press < 400*time.Millisecond {
		u := float32(h.Press.Seconds() / 0.4)
		r := float32(gtx.Dp(6)) + float32(gtx.Dp(14))*u
		if reduce {
			r, u = float32(gtx.Dp(12)), 0
		}
		ring := clip.Stroke{Path: ringPath(gtx.Ops, h.At, r), Width: float32(gtx.Dp(2))}.Op()
		paint.FillShape(gtx.Ops, withAlpha(theme.Accent, uint8(200*(1-u))), ring)
	}
	s := float32(gtx.Dp(1))
	pts := []f32.Point{f32.Pt(0, 0), f32.Pt(0, 17), f32.Pt(4.2, 13.2), f32.Pt(7, 19.5), f32.Pt(9.6, 18.4), f32.Pt(6.9, 12.2), f32.Pt(12.4, 12.2)}
	var p clip.Path
	p.Begin(gtx.Ops)
	for i, q := range pts {
		q = h.At.Add(q.Mul(s))
		if i == 0 {
			p.MoveTo(q)
		} else {
			p.LineTo(q)
		}
	}
	p.Close()
	spec := p.End()
	shadow := op.Offset(image.Pt(0, gtx.Dp(1))).Push(gtx.Ops)
	paint.FillShape(gtx.Ops, color.NRGBA{A: 70}, clip.Outline{Path: spec}.Op())
	shadow.Pop()
	paint.FillShape(gtx.Ops, color.NRGBA{A: 255}, clip.Outline{Path: spec}.Op())
	inner := clip.Stroke{Path: spec, Width: 1.4 * s}.Op()
	paint.FillShape(gtx.Ops, color.NRGBA{R: 255, G: 255, B: 255, A: 255}, inner)
}

func ringPath(ops *op.Ops, c f32.Point, r float32) clip.PathSpec {
	var p clip.Path
	p.Begin(ops)
	p.MoveTo(c.Add(f32.Pt(r, 0)))
	const n = 32
	for i := 1; i <= n; i++ {
		a := float64(i) / n * 2 * math.Pi
		p.LineTo(c.Add(f32.Pt(r*float32(math.Cos(a)), r*float32(math.Sin(a)))))
	}
	p.Close()
	return p.End()
}

func (u *UI) demoStop(gtx layout.Context, size image.Point, box image.Rectangle, s DemoStop, reduce bool) {
	age := float32(s.Age.Seconds())
	leave := clamp01(float32(s.Left.Seconds() / 0.2))
	dotIn := clamp01(age / 0.12)
	lineIn := clamp01((age - 0.12) / 0.18)
	panelIn := clamp01((age - 0.3) / 0.3)
	if reduce {
		dotIn, lineIn, panelIn = clamp01(age/0.12), 1, clamp01(age/0.12)
	}
	m := op.Record(gtx.Ops)
	gc := gtx
	gc.Constraints = layout.Constraints{Max: image.Pt(gtx.Dp(460), size.Y)}
	dims := layout.Inset{Left: theme.Pad * 2, Right: theme.Pad * 2, Top: theme.Pad + theme.PadSmall, Bottom: theme.Pad + theme.PadSmall}.Layout(gc, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(u.label(theme.FontUIBold, theme.TextSizeStop, theme.Text, s.Head).Layout),
			vspace(theme.PadSmall),
			layout.Rigid(u.label(theme.FontUI, theme.TextSizeStopLine, withAlpha(theme.Text, 178), s.Line).Layout),
		)
	})
	call := m.Stop()
	pw, ph := dims.Size.X, dims.Size.Y
	margin := gtx.Dp(16)
	var at image.Point
	if s.Anchor.Empty() {
		at = titlePlace(image.Pt(pw, ph), box)
		if s.At != (image.Point{}) {
			at = s.At
		}
		dim := theme.Overlay
		dim.A = uint8(float32(dim.A) * min(panelIn, leave))
		paint.FillShape(gtx.Ops, dim, clip.Rect(box).Op())
	} else if s.At != (image.Point{}) {
		at = s.At
	} else {
		at = placeStop(s.Anchor, s.Watch, image.Pt(pw, ph), size, margin, gtx.Dp(44))
	}
	panel := image.Rectangle{Min: at, Max: at.Add(image.Pt(pw, ph))}
	u.demo.stopPanel = panel
	u.demo.stopDot, u.demo.stopEnd = f32.Point{}, f32.Point{}
	alpha := min(panelIn, leave)
	if !s.Anchor.Empty() {
		pc := f32.Pt(float32(panel.Min.X+pw/2), float32(panel.Min.Y+ph/2))
		a := s.Anchor
		d0 := f32.Pt(clampf(pc.X, float32(a.Min.X+6), float32(a.Max.X-6)), clampf(pc.Y, float32(a.Min.Y+4), float32(a.Max.Y-4)))
		d1 := f32.Pt(clampf(d0.X, float32(panel.Min.X), float32(panel.Max.X)), clampf(d0.Y, float32(panel.Min.Y), float32(panel.Max.Y)))
		u.demo.stopDot, u.demo.stopEnd = d0, d1
		if lineIn > 0 {
			end := d0.Add(d1.Sub(d0).Mul(lineIn))
			var p clip.Path
			p.Begin(gtx.Ops)
			p.MoveTo(d0)
			p.LineTo(end)
			paint.FillShape(gtx.Ops, withAlpha(theme.Accent, uint8(230*leave)), clip.Stroke{Path: p.End(), Width: float32(gtx.Dp(1.5))}.Op())
		}
		r := float32(gtx.Dp(3.5)) * (0.6 + 0.4*dotIn)
		paint.FillShape(gtx.Ops, withAlpha(theme.Accent, uint8(255*min(dotIn, leave))), clip.Outline{Path: ringPath(gtx.Ops, d0, r)}.Op())
	}
	if alpha <= 0 {
		return
	}
	lift := 0
	if !reduce {
		lift = int(float32(gtx.Dp(8)) * (1 - panelIn))
	}
	t := op.Offset(at.Add(image.Pt(0, lift))).Push(gtx.Ops)
	defer t.Pop()
	defer paint.PushOpacity(gtx.Ops, alpha).Pop()
	r := image.Rectangle{Max: dims.Size}
	radius := gtx.Dp(14)
	for i := 1; i <= 3; i++ {
		fillRoundRectAt(gtx, r.Add(image.Pt(0, 3*i)).Inset(-i), theme.Shadow, radius+i)
	}
	fill := uint8(229)
	if theme.Current() == theme.Dark {
		fill = 224
	}
	fillRoundRectAt(gtx, r, withAlpha(theme.Popup, fill), radius)
	u.strokes.rrect(gtx, r, radius, 1, theme.BorderLight)
	paint.FillShape(gtx.Ops, withAlpha(color.NRGBA{R: 255, G: 255, B: 255, A: 255}, 60), clip.Rect{Min: image.Pt(radius, 0), Max: image.Pt(r.Max.X-radius, 1)}.Op())
	call.Add(gtx.Ops)
}

func titlePlace(panel image.Point, box image.Rectangle) image.Point {
	return image.Pt(box.Min.X+(box.Dx()-panel.X)/2, box.Min.Y+(box.Dy()-panel.Y)/2)
}

func placeStop(anchor image.Rectangle, watch []image.Rectangle, panel, area image.Point, margin, gap int) image.Point {
	cy := clampi(anchor.Min.Y+anchor.Dy()/2-panel.Y/2, margin, area.Y-margin-panel.Y)
	cx := clampi(anchor.Min.X+anchor.Dx()/2-panel.X/2, margin, area.X-margin-panel.X)
	tries := []image.Point{
		{anchor.Max.X + gap, cy}, {anchor.Min.X - gap - panel.X, cy},
		{cx, anchor.Max.Y + gap}, {cx, anchor.Min.Y - gap - panel.Y},
		{anchor.Max.X + 2*gap, cy}, {anchor.Min.X - 2*gap - panel.X, cy},
		{margin * 3, area.Y - margin*3 - panel.Y}, {area.X - margin*3 - panel.X, area.Y - margin*3 - panel.Y},
		{margin * 3, margin * 3}, {area.X - margin*3 - panel.X, margin * 3},
	}
	in := func(p image.Point) bool {
		return p.X >= margin && p.Y >= margin && p.X+panel.X <= area.X-margin && p.Y+panel.Y <= area.Y-margin
	}
	free := func(p image.Point) bool {
		r := image.Rectangle{Min: p, Max: p.Add(panel)}.Inset(-6)
		if r.Overlaps(anchor) {
			return false
		}
		for _, w := range watch {
			if r.Overlaps(w) {
				return false
			}
		}
		return true
	}
	for _, p := range tries {
		if in(p) && free(p) {
			return p
		}
	}
	for _, p := range tries {
		if in(p) {
			return p
		}
	}
	return image.Pt(margin, area.Y-margin-panel.Y)
}

const (
	firstDetailsOut = 400 * time.Millisecond
	firstPlainOut   = 250 * time.Millisecond
	FirstWindowOut  = firstDetailsOut + firstPlainOut
)

func (u *UI) LayoutFirstWindow(gtx layout.Context, plain paint.ImageOp, out time.Duration, reduce bool) DemoAction {
	act := DemoNone
	if u.demo.see.Clicked(gtx) {
		act = DemoGoOn
	}
	if u.demo.skip.Clicked(gtx) {
		act = DemoNewSpace
	}
	for {
		ev, ok := gtx.Event(key.Filter{Name: key.NameReturn}, key.Filter{Name: key.NameEnter})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			act = DemoGoOn
		}
	}
	fill(gtx, theme.Bg)
	details, rest := float32(0), float32(0)
	if out >= 0 {
		if reduce {
			rest = clamp01(float32(out.Seconds() / 0.12))
			details = rest
		} else {
			details = clamp01(float32(out.Seconds() / firstDetailsOut.Seconds()))
			rest = clamp01(float32((out - firstDetailsOut).Seconds() / firstPlainOut.Seconds()))
		}
	}
	defer paint.PushOpacity(gtx.Ops, 1-rest).Pop()
	layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.area("first:icon", func(gtx layout.Context) layout.Dimensions {
				side := gtx.Dp(128)
				scale := float32(1)
				if !reduce {
					scale = 1 - 0.15*rest
				}
				c := float32(side) / 2
				t := op.Affine(f32.Affine2D{}.Scale(f32.Pt(c, c), f32.Pt(scale, scale))).Push(gtx.Ops)
				if sz := plain.Size(); sz.X > 0 {
					sc := float32(side) / float32(sz.X)
					it := op.Affine(f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(sc, sc))).Push(gtx.Ops)
					plain.Add(gtx.Ops)
					paint.PaintOp{}.Add(gtx.Ops)
					it.Pop()
				}
				iconDetails(gtx, float32(side), details)
				t.Pop()
				return layout.Dimensions{Size: image.Pt(side, side)}
			})),
			vspace(theme.Pad*2),
			layout.Rigid(u.label(theme.FontUIBold, theme.TextSizeDisplay, theme.Text, "bento runs many coding agents for you.").Layout),
			vspace(theme.Pad*2),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Dimensions{Size: image.Pt(gtx.Dp(betaMarkGap)+u.betaMarkWidth(gtx), 0)}
					}),
					layout.Rigid(u.withBetaMark(core.BetaDemo, func(gtx layout.Context) layout.Dimensions {
						return u.button(gtx, &u.demo.see, "btn:see-how-it-works", "See How It Works  Return", true)
					})),
				)
			}),
			vspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.quietLink(gtx, &u.demo.skip, "btn:skip-to-own-folder", "Skip to My Own Folder")
			}),
		)
	})
	return act
}

func iconDetails(gtx layout.Context, side, gone float32) {
	pt := func(x, y float32) f32.Point {
		k := side / 124.27
		return f32.Pt((x*1.04167-2.083+12.136)*k, (y*1.04167-2.083+12.136)*k)
	}
	w := func(sw float32) float32 { return sw * 1.04167 * side / 124.27 }
	line := func(c color.NRGBA, width float32, a, b f32.Point) {
		var p clip.Path
		p.Begin(gtx.Ops)
		p.MoveTo(a)
		p.LineTo(b)
		paint.FillShape(gtx.Ops, c, clip.Stroke{Path: p.End(), Width: width}.Op())
	}
	part := func(from, to float32) float32 { return 1 - clamp01((gone-from)/(to-from)) }
	peach := color.NRGBA{R: 0xff, G: 0xd9, B: 0xc6, A: 178}
	cream := color.NRGBA{R: 0xff, G: 0xf0, B: 0xb8, A: 178}
	mint := color.NRGBA{R: 0x8f, G: 0xe0, B: 0xa8, A: 178}
	if k := part(0, 0.2); k > 0 {
		c := peach
		c.A = uint8(float32(c.A) * k)
		var p clip.Path
		p.Begin(gtx.Ops)
		p.MoveTo(pt(59.2, 71.4))
		p.LineTo(pt(63.8, 75.5))
		p.LineTo(pt(59.2, 79.6))
		paint.FillShape(gtx.Ops, c, clip.Stroke{Path: p.End(), Width: w(2)}.Op())
	}
	codes := []struct{ x1, x2, y, from, to float32 }{
		{57, 72, 44.5, 0.55, 0.7},
		{61, 78, 50, 0.35, 0.55},
		{57, 63, 55.5, 0.2, 0.35},
	}
	for _, l := range codes {
		if k := part(l.from, l.to); k > 0 {
			line(cream, w(1.8), pt(l.x1, l.y), pt(l.x1+(l.x2-l.x1)*k, l.y))
		}
	}
	bar := func(x1, x2, y, k float32) {
		if k <= 0 {
			return
		}
		a, b := pt(x1, y), pt(x1+(x2-x1)*k, y)
		line(mint, w(2.3), a, b)
	}
	if k := part(0.7, 0.85); k > 0 {
		line(mint, w(1.3), pt(57.1, 21), pt(57.1+2.4*k, 21))
		bar(63.65, 74.35, 21, k)
	}
	if k := part(0.85, 1); k > 0 {
		line(mint, w(1.3), pt(57.1, 28), pt(57.1+2.4*k, 28))
		line(mint, w(1.3), pt(58.3, 28-1.2*k), pt(58.3, 28+1.2*k))
		bar(63.65, 79.35, 28, k)
	}
}

func (u *UI) SetWatchDemo(watch func()) { u.watchDemo = watch }

func (u *UI) demoOffered() bool { return u.watchDemo != nil && u.beta(core.BetaDemo) }

func (u *UI) ShowConcierge() { u.showConcierge() }

func (u *UI) OpenStartWork() { u.openStartAsk() }

func clamp01(x float32) float32 { return max(0, min(1, x)) }

func clampf(x, lo, hi float32) float32 {
	if hi < lo {
		return lo
	}
	return max(lo, min(hi, x))
}

func clampi(x, lo, hi int) int {
	if hi < lo {
		return lo
	}
	return max(lo, min(hi, x))
}

func withAlpha(c color.NRGBA, a uint8) color.NRGBA {
	c.A = uint8(int(c.A) * int(a) / 255)
	return c
}

func (u *UI) ReduceMotion() bool { return u.reduceMotion }

func (u *UI) LayoutDemoOverIn(gtx layout.Context, f DemoFrame, reduce bool, area image.Rectangle) DemoAction {
	return u.layoutDemoOver(gtx, f, reduce, area)
}

func (u *UI) LayoutDemoCatch(gtx layout.Context, area image.Rectangle) DemoAction {
	act := DemoNone
	for {
		ev, ok := gtx.Event(key.Filter{Name: key.NameEscape})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			act = DemoExit
		}
	}
	tag := &u.demo.catch
	for {
		if _, ok := gtx.Event(pointer.Filter{Target: tag, Kinds: pointer.Press | pointer.Release | pointer.Cancel}); !ok {
			break
		}
	}
	cl := clip.Rect(image.Rectangle{Max: gtx.Constraints.Max}).Push(gtx.Ops)
	event.Op(gtx.Ops, tag)
	cl.Pop()
	return act
}

func (u *UI) LayoutDemoCaption(gtx layout.Context, at image.Point, words string, alpha float32) {
	t := op.Offset(at).Push(gtx.Ops)
	o := paint.PushOpacity(gtx.Ops, clamp01(alpha))
	u.label(theme.FontUIMedium, theme.TextSizeTitle, theme.TextDim, words).Layout(gtx)
	o.Pop()
	t.Pop()
}

func (u *UI) DemoStopPanel() image.Rectangle { return u.demo.stopPanel }

func (u *UI) DemoStopLeader() (dot, end f32.Point) { return u.demo.stopDot, u.demo.stopEnd }

func (u *UI) DemoPausedBy() string { return u.demo.paused }
