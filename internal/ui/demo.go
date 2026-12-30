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
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/soundout"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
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
	DemoNext
	DemoBack
	DemoGoOnMuted
	DemoSkip
	DemoSound
)

type DemoFrame struct {
	Mode                DemoMode
	Scene, Scenes       int
	YoursAsks           bool
	Yours               op.CallOp
	YoursSize           image.Point
	Hand                *DemoHand
	Keycap              string
	KeycapAge           time.Duration
	KeycapUnder         image.Rectangle
	KeycapAbove         bool
	Title               string
	SoundOff, SoundHint bool
}

type DemoHand struct {
	At    f32.Point
	Press time.Duration
	Plain bool
	Dim   float32
}

type demoLayer struct {
	exit, exitCard, goOn, takeOver widget.Clickable
	sound                          widget.Clickable
	back, next                     widget.Clickable
	see, skip, watch               widget.Clickable
	muted                          widget.Clickable
	catch                          int
	paused                         string
	band                           DemoBandDrawn
	first                          FirstWindowDrawn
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
	if u.demo.sound.Clicked(gtx) {
		act = DemoSound
	}
	words := ""
	switch f.Mode {
	case DemoPaused:
		words += " · paused"
	case DemoDriving:
		words += " · You're driving · " + keymap.KeyWord(key.NameReturn) + " plays on"
	}
	if f.Scenes > 0 && f.Mode != DemoDriving {
		words += fmt.Sprintf(" · scene %d of %d", f.Scene, f.Scenes)
	}
	if f.SoundHint && f.SoundOff {
		words += DemoSoundHint
	}
	asks := f.YoursAsks || u.state.WaitingCount() > 0
	left := theme.Pad + theme.PadSmall + unit.Dp(float32(u.titleInset)*100/float32(u.InterfaceZoom()))
	var wordsEnd, gapEnd int
	dims := kit.Hbar(gtx, demoBarHeight-1, theme.BetaFill, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: left, Right: demoBarRight}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = 0
					d := u.Area("demo-bar:words", func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(u.Label(theme.FontUIBold, theme.TextSizeNote, theme.BetaInk, "Demo").Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								l := u.Label(theme.FontUIBold, theme.TextSizeNote, theme.BetaInk, words)
								l.MaxLines = 1
								return l.Layout(gtx)
							}),
						)
					})(gtx)
					wordsEnd, gapEnd = d.Size.X, gtx.Constraints.Max.X
					return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, d.Size.Y)}
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.demoYours(gtx, f, asks)
				}),
				kit.Hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					mark := u.icons.SoundOn
					if f.SoundOff {
						mark = u.icons.SoundOff
					}
					return u.ButtonWith(gtx, &u.demo.sound, "btn:demo-sound", kit.ButtonPrimary, kit.ButtonRegular, u.iconLabel(mark, DemoSoundLabel(f.SoundOff), ""))
				}),
				kit.Hspace(theme.PadSmall),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Button(gtx, &u.demo.exit, "btn:exit-demo", "Exit Demo  Esc", true)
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
	demoThumbW  unit.Dp = 36
	demoThumbH  unit.Dp = 22
	demoDotOver unit.Dp = 3
)

func (u *UI) demoYours(gtx layout.Context, f DemoFrame, asks bool) layout.Dimensions {
	picture := f.Yours != (op.CallOp{}) && f.YoursSize.X > 0 && f.YoursSize.Y > 0 && len(u.state.Spaces) > 0
	return u.Area("demo:yours", func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !picture {
					return layout.Dimensions{}
				}
				w, h := gtx.Dp(demoThumbW), gtx.Dp(demoThumbH)
				o := gtx.Dp(demoDotOver)
				defer op.Offset(image.Pt(0, o)).Push(gtx.Ops).Pop()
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
				u.Strokes.Rrect(gtx, r, gtx.Dp(3), 1, theme.BetaEdge)
				if asks {
					d := gtx.Dp(8)
					kit.FillEllipse(gtx, image.Rect(w-d+o, -o, w+o, d-o), theme.StatusColor(core.Blocked))
				}
				return layout.Dimensions{Size: image.Pt(w+o, h+2*o)}
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !picture {
					return layout.Dimensions{}
				}
				return layout.Spacer{Width: theme.PadSmall + 2 - demoDotOver}.Layout(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				dims := u.Label(theme.FontUI, theme.TextSizeSmall, theme.BetaInk, "Your bento").Layout(gtx)
				if asks && !picture {
					d := gtx.Dp(7)
					dot := image.Rect(dims.Size.X, 0, dims.Size.X+d, d)
					kit.FillEllipse(gtx, dot, theme.StatusColor(core.Blocked))
					dims.Size.X += d
				}
				return dims
			}),
		)
	})(gtx)
}

func (u *UI) LayoutDemoOver(gtx layout.Context, f DemoFrame, reduce bool) DemoAction {
	return u.layoutDemoOverIn(gtx, f, reduce, image.Rectangle{Max: gtx.Constraints.Max})
}

func (u *UI) layoutDemoOverIn(gtx layout.Context, f DemoFrame, reduce bool, box image.Rectangle) DemoAction {
	act := DemoNone
	tag := &u.demo.catch
	filters := []event.Filter{key.Filter{Name: key.NameEscape}, key.Filter{Name: key.NameReturn}, key.Filter{Name: key.NameEnter},
		key.Filter{Name: "", Optional: key.ModShift | key.ModCommand | key.ModAlt | key.ModCtrl}}
	if f.Mode != DemoDriving {
		filters = append(filters, key.Filter{Name: key.NameRightArrow}, key.Filter{Name: key.NameLeftArrow}, key.Filter{Name: key.NameSpace},
			key.Filter{Name: key.NameTab, Optional: key.ModShift})
	}
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press || windowview.ModifierKey(e.Name) {
			continue
		}
		if a := demoKey(e.Name, f.Mode); a != DemoNone {
			act = a
			if a == DemoPause {
				u.demo.paused = fmt.Sprintf("key %q %v", e.Name, e.Modifiers)
			}
		}
	}
	if f.Mode != DemoDriving {
		for {
			ev, ok := gtx.Event(pointer.Filter{Target: tag, Kinds: pointer.Press | pointer.Release | pointer.Cancel})
			if !ok {
				break
			}
			if e, ok := ev.(pointer.Event); ok && e.Kind == pointer.Press && act == DemoNone {
				act = demoPress(f.Mode)
			}
		}
		m := op.Record(gtx.Ops)
		area := clip.Rect(box).Push(gtx.Ops)
		event.Op(gtx.Ops, tag)
		area.Pop()
		op.Defer(gtx.Ops, m.Stop())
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

	if f.Keycap != "" {
		u.demoKeycap(boxed, size, f.Keycap, f.KeycapAge, reduce, f.KeycapUnder.Sub(box.Min), f.KeycapAbove)
	}
	inBox.Pop()
	if f.Hand != nil && f.Mode != DemoDriving {
		demoHand(gtx, *f.Hand, reduce)
	}
	if f.Title != "" {
		whole := gtx
		whole.Constraints = layout.Exact(gtx.Constraints.Max)
		paint.FillShape(gtx.Ops, color.NRGBA{A: 255}, clip.Rect{Max: gtx.Constraints.Max}.Op())
		layout.Center.Layout(whole, u.Label(theme.FontUIBold, theme.TextSizeCut, color.NRGBA{R: 255, G: 255, B: 255, A: 255}, f.Title).Layout)
	}
	inBox = op.Offset(box.Min).Push(gtx.Ops)
	defer inBox.Pop()
	if f.Mode == DemoPaused {
		u.demoCard(boxed, size, theme.Overlay, "Paused", []demoChoice{
			{&u.demo.goOn, "btn:demo-go-on", "Go On  " + keymap.KeyWord(key.NameReturn), true, ""},
			{&u.demo.takeOver, "btn:demo-take-over", "Take Over", false, ""},
			{&u.demo.exitCard, "btn:demo-exit", "Exit Demo  Esc", false, ""},
		}, "Take Over to click around the sample.")
	}
	return act
}

const DemoSoundHint = " · Narrated: M turns the sound on"

func DemoSoundLabel(off bool) string {
	if off {
		return "Sound Off  M"
	}
	return "Sound On  M"
}

func demoKey(name key.Name, mode DemoMode) DemoAction {
	if name == key.NameEscape {
		return DemoExit
	}
	if name == "M" && mode != DemoDriving {
		return DemoSound
	}
	switch mode {
	case DemoDriving:
		if name == key.NameReturn || name == key.NameEnter {
			return DemoGoOn
		}
	case DemoPaused:
		switch name {
		case key.NameReturn, key.NameEnter, key.NameRightArrow, key.NameSpace:
			return DemoGoOn
		case key.NameLeftArrow:
			return DemoBack
		}
	default:
		switch name {
		case key.NameReturn, key.NameEnter, key.NameRightArrow:
			return DemoNext
		case key.NameLeftArrow:
			return DemoBack
		case key.NameSpace:
			return DemoPause
		}
	}
	return DemoNone
}

func demoPress(mode DemoMode) DemoAction {
	switch mode {
	case DemoPlaying:
		return DemoNext
	case DemoPaused:
		return DemoGoOn
	}
	return DemoNone
}

type demoChoice struct {
	c       *widget.Clickable
	id      string
	label   string
	primary bool
	line    string
}

func (u *UI) demoCard(gtx layout.Context, size image.Point, scrim color.NRGBA, title string, choices []demoChoice, note string) {
	paint.FillShape(gtx.Ops, scrim, clip.Rect{Max: size}.Op())
	m := op.Record(gtx.Ops)
	gc := gtx
	gc.Constraints = layout.Constraints{Max: image.Pt(gtx.Dp(420), size.Y)}
	dims := u.Surface(gc, gtx.Dp(theme.Radius), func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(theme.Pad*2).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			kids := []layout.FlexChild{
				layout.Rigid(u.Label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, title).Layout),
				kit.Vspace(theme.Pad),
			}
			for _, ch := range choices {
				ch := ch
				kids = append(kids, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Button(gtx, ch.c, ch.id, ch.label, ch.primary)
				}))
				if ch.line != "" {
					kids = append(kids, kit.Vspace(2), layout.Rigid(u.Dim(ch.line).Layout))
				}
				kids = append(kids, kit.Vspace(theme.PadSmall))
			}
			if note != "" {
				kids = append(kids, kit.Vspace(theme.PadSmall), layout.Rigid(u.Dim(note).Layout))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
		})
	})
	call := m.Stop()
	at := image.Pt((size.X-dims.Size.X)/2, (size.Y-dims.Size.Y)/2)
	t := op.Offset(at).Push(gtx.Ops)
	call.Add(gtx.Ops)
	t.Pop()
}

func (u *UI) demoKeycap(gtx layout.Context, size image.Point, text string, age time.Duration, reduce bool, under image.Rectangle, above bool) {
	alpha := 1 - clamp01(float32((age-450*time.Millisecond).Seconds()/0.15))
	if alpha <= 0 {
		return
	}
	gtx.Constraints.Min = image.Point{}
	m := op.Record(gtx.Ops)
	dims := layout.Inset{Left: theme.Pad, Right: theme.Pad, Top: theme.PadSmall, Bottom: theme.PadSmall + 2}.Layout(gtx,
		u.Label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, text).Layout)
	call := m.Stop()
	lift := 0
	if !reduce {
		lift = int(float32(gtx.Dp(6)) * (1 - clamp01(float32(age.Seconds()/0.1))))
	}
	at := image.Pt((size.X-dims.Size.X)/2, size.Y-dims.Size.Y-gtx.Dp(48)+lift)
	if !under.Empty() {
		y := under.Max.Y + gtx.Dp(12)
		if above {
			y = under.Min.Y - gtx.Dp(22) - dims.Size.Y
		}
		at = image.Pt((under.Min.X+under.Max.X-dims.Size.X)/2, y+lift)
		at.X = max(0, min(at.X, size.X-dims.Size.X))
		at.Y = max(0, min(at.Y, size.Y-dims.Size.Y))
	}
	t := op.Offset(at).Push(gtx.Ops)
	defer paint.PushOpacity(gtx.Ops, alpha).Pop()
	r := image.Rectangle{Max: dims.Size}
	kit.FillRoundRectAt(gtx, r.Add(image.Pt(0, gtx.Dp(2))), theme.BorderLight, gtx.Dp(7))
	kit.FillRoundRectAt(gtx, r, theme.Popup, gtx.Dp(7))
	u.Strokes.Rrect(gtx, r, gtx.Dp(7), 1, theme.BorderLight)
	call.Add(gtx.Ops)
	t.Pop()
}

func demoHand(gtx layout.Context, h DemoHand, reduce bool) {
	if h.Dim > 0 {
		defer paint.PushOpacity(gtx.Ops, clamp01(1-h.Dim)).Pop()
	}
	if h.Press > 0 && h.Press < 400*time.Millisecond {
		u := float32(h.Press.Seconds() / 0.4)
		r := float32(gtx.Dp(6)) + float32(gtx.Dp(14))*u
		if reduce {
			r, u = float32(gtx.Dp(12)), 0
		}
		ring := ringPath(gtx.Ops, h.At, r)
		if h.Plain {
			paint.FillShape(gtx.Ops, color.NRGBA{R: 255, G: 255, B: 255, A: uint8(150 * (1 - u))}, clip.Stroke{Path: ring, Width: float32(gtx.Dp(4))}.Op())
			paint.FillShape(gtx.Ops, color.NRGBA{A: uint8(220 * (1 - u))}, clip.Stroke{Path: ring, Width: float32(gtx.Dp(2))}.Op())
		} else {
			paint.FillShape(gtx.Ops, withAlpha(theme.Accent, uint8(200*(1-u))), clip.Stroke{Path: ring, Width: float32(gtx.Dp(2))}.Op())
		}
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

const (
	FirstWindowOut = 1850 * time.Millisecond
	IconAlone      = 400 * time.Millisecond
	firstPlainAt   = 1250 * time.Millisecond
	firstPlainFor  = 550 * time.Millisecond
)

var firstDetails = [6]struct{ At, For time.Duration }{
	{0, 280 * time.Millisecond},
	{180 * time.Millisecond, 300 * time.Millisecond},
	{360 * time.Millisecond, 300 * time.Millisecond},
	{540 * time.Millisecond, 300 * time.Millisecond},
	{740 * time.Millisecond, 280 * time.Millisecond},
	{920 * time.Millisecond, 280 * time.Millisecond},
}

func easeGone(out, at, d time.Duration) float32 {
	x := clamp01(float32((out - at).Seconds() / d.Seconds()))
	return x * x * (3 - 2*x)
}

type FirstWindowDrawn struct {
	Details      [6]float32
	Scale, Alpha float32
}

func (u *UI) FirstWindowDrawn() FirstWindowDrawn { return u.demo.first }

func (u *UI) LayoutFirstWindow(gtx layout.Context, plain paint.ImageOp, out time.Duration, reduce, alone bool) DemoAction {
	act := DemoNone
	o := u.SoundOutput()
	leaving := out >= 0
	if u.demo.see.Clicked(gtx) && !o.None && !leaving {
		act = DemoGoOn
	}
	if u.demo.muted.Clicked(gtx) && !leaving {
		act = DemoGoOnMuted
	}
	if u.demo.skip.Clicked(gtx) && !leaving {
		act = DemoSkip
	}
	for {
		ev, ok := gtx.Event(key.Filter{Name: key.NameReturn}, key.Filter{Name: key.NameEnter}, key.Filter{Name: key.NameEscape})
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press || leaving && e.Name != key.NameEscape {
			continue
		}
		act = DemoGoOn
		if o.None {
			act = DemoGoOnMuted
		}
		if e.Name == key.NameEscape {
			act = DemoSkip
			if alone {
				act = DemoExit
			}
		}
	}
	kit.Fill(gtx, theme.Bg)
	left := [6]float32{1, 1, 1, 1, 1, 1}
	rest := float32(0)
	if out >= 0 {
		if reduce {
			rest = clamp01(float32(out.Seconds() / 0.12))
			for i := range left {
				left[i] = 1 - rest
			}
		} else {
			for i, d := range firstDetails {
				left[i] = 1 - easeGone(out, d.At, d.For)
			}
			rest = easeGone(out, firstPlainAt, firstPlainFor)
		}
	}
	scale := float32(1)
	if !reduce {
		scale = 1 - 0.15*rest
	}
	u.demo.first = FirstWindowDrawn{Details: left, Scale: scale, Alpha: 1 - rest}
	defer paint.PushOpacity(gtx.Ops, 1-rest).Pop()
	icon := u.Area("first:icon", func(gtx layout.Context) layout.Dimensions {
		side := gtx.Dp(128)
		c := float32(side) / 2
		t := op.Affine(f32.Affine2D{}.Scale(f32.Pt(c, c), f32.Pt(scale, scale))).Push(gtx.Ops)
		iconShadow(gtx, float32(side))
		if sz := plain.Size(); sz.X > 0 {
			sc := float32(side) / float32(sz.X)
			it := op.Affine(f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(sc, sc))).Push(gtx.Ops)
			plain.Add(gtx.Ops)
			paint.PaintOp{}.Add(gtx.Ops)
			it.Pop()
		}
		iconDetails(gtx, float32(side), left)
		t.Pop()
		return layout.Dimensions{Size: image.Pt(side, side)}
	})
	if alone {
		layout.Center.Layout(gtx, icon)
		return act
	}
	layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(icon),
			kit.Vspace(theme.Pad*2),
			layout.Rigid(u.Area("first:sentence", u.Label(theme.FontUIBold, theme.TextSizeDisplay, theme.Text, FirstSentence).Layout)),
			kit.Vspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(firstLineWidth))
				l := u.Label(theme.FontUI, theme.TextSize, theme.TextDim, FirstLine)
				l.MaxLines, l.Alignment = 0, text.Middle
				return u.Area("first:line", l.Layout)(gtx)
			}),
			kit.Vspace(theme.Pad),
			layout.Rigid(u.Area("first:film", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, FirstFilmLine).Layout)),
			kit.Vspace(theme.Pad*2),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.firstDoors(gtx, o) }),
			kit.Vspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.firstOutputLine(gtx, o) }),
		)
	})
	return act
}

const (
	FirstSentence   = "You do the thinking. Stop copying text between tools."
	FirstLine       = "bento runs coding agents in your project, each on its own branch. The one that needs you comes to you."
	FirstFilmLine   = "A 3-minute film, narrated, with music."
	FirstStartLabel = "Start in My Project"
	firstLineWidth  = 460
)

func (u *UI) firstDoors(gtx layout.Context, o soundout.Output) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.firstSoundChoice(gtx, o) }),
		kit.Hspace(theme.Pad),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.Button(gtx, &u.demo.skip, "btn:start-in-my-project", FirstStartLabel, false)
		}),
	)
}

func (u *UI) firstSoundChoice(gtx layout.Context, o soundout.Output) layout.Dimensions {
	withSound := func(gtx layout.Context) layout.Dimensions {
		if o.None {
			return u.DisabledButton(gtx, "btn:watch-with-sound", "Watch with Sound", noOutputWhy)
		}
		return u.ButtonWith(gtx, &u.demo.see, "btn:watch-with-sound", kit.ButtonPrimary, kit.ButtonRegular, u.iconLabel(u.icons.SoundOn, "Watch with Sound", keymap.Spell("↩")))
	}
	muted := func(gtx layout.Context) layout.Dimensions {
		kind, chord := kit.ButtonPlain, ""
		if o.None {
			kind, chord = kit.ButtonPrimary, keymap.Spell("↩")
		}
		return u.ButtonWith(gtx, &u.demo.muted, "btn:watch-muted", kind, kit.ButtonRegular, u.iconLabel(u.icons.SoundOff, "Watch Muted", chord))
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(withSound), kit.Hspace(theme.Pad), layout.Rigid(muted))
}

const noOutputWhy = "This Mac has no sound output."

func (u *UI) firstOutputLine(gtx layout.Context, o soundout.Output) layout.Dimensions {
	ic, ink, words := u.icons.Headphones, theme.TextDim, "Best with headphones"
	switch {
	case o.None:
		ic, words = u.icons.SoundOff, noOutputWhy
	case o.Muted:
		ic, ink, words = u.icons.SoundOff, theme.Caution, "This Mac's sound is off. Turn it up with the volume keys, or watch muted."
	case o.Name != "":
		words = "Plays on " + o.Name + " · best with headphones"
	}
	return u.Area("first:output", func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return kit.SmallIconColour(gtx, ic, theme.IconInline, ink)
			}),
			kit.Hspace(theme.PadSmall),
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, ink, words).Layout),
		)
	})(gtx)
}

func (u *UI) iconLabel(ic *widget.Icon, label, chord string) func(color.NRGBA) layout.Widget {
	return func(ink color.NRGBA) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return kit.SmallIconColour(gtx, ic, theme.IconInline, ink)
				}),
				kit.Hspace(theme.PadSmall),
				layout.Rigid(chordContent(u, label, chord, kit.ButtonPrimary)(ink)),
			)
		}
	}
}

func (u *UI) SetSoundOutput(now func() soundout.Output) { u.soundOut = now }

func (u *UI) SoundOutput() soundout.Output {
	if u.soundOut == nil {
		return soundout.Output{}
	}
	return u.soundOut()
}

func iconUnit(side float32) float32 { return side / 124.27 }

func iconShadow(gtx layout.Context, side float32) {
	const layers = 12
	k := iconUnit(side)
	x0, y0, x1, y1 := 12.136*k, (12.136+5)*k, 112.136*k, (112.136+5)*k
	sigma := 5.8 * k
	a := uint8(math.Round(255 * (1 - math.Pow(0.75, 1.0/layers))))
	for i := range layers {
		g := sigma * (float32(i)/(layers-1)*4 - 2)
		r := image.Rect(int(x0-g), int(y0-g), int(x1+g), int(y1+g))
		kit.FillRoundRectAt(gtx, r, color.NRGBA{A: a}, int(max(0, 26*k+g)))
	}
}

func iconDetails(gtx layout.Context, side float32, left [6]float32) {
	k := iconUnit(side)
	pt := func(x, y float32) f32.Point {
		return f32.Pt((x*1.04167-2.083+12.136)*k, (y*1.04167-2.083+12.136)*k)
	}
	w := func(sw float32) float32 { return sw * 1.04167 * k }
	line := func(c color.NRGBA, width float32, a, b f32.Point) {
		var p clip.Path
		p.Begin(gtx.Ops)
		p.MoveTo(a)
		p.LineTo(b)
		paint.FillShape(gtx.Ops, c, clip.Stroke{Path: p.End(), Width: width}.Op())
	}
	faded := func(c color.NRGBA, k float32) color.NRGBA {
		c.A = uint8(float32(c.A) * k)
		return c
	}
	peach := color.NRGBA{R: 0xff, G: 0xd9, B: 0xc6, A: 178}
	cream := color.NRGBA{R: 0xff, G: 0xf0, B: 0xb8, A: 178}
	mint := color.NRGBA{R: 0x8f, G: 0xe0, B: 0xa8, A: 178}
	if k := left[0]; k > 0 {
		var p clip.Path
		p.Begin(gtx.Ops)
		p.MoveTo(pt(59.2, 71.4))
		p.LineTo(pt(63.8, 75.5))
		p.LineTo(pt(59.2, 79.6))
		paint.FillShape(gtx.Ops, faded(peach, k), clip.Stroke{Path: p.End(), Width: w(2)}.Op())
	}
	codes := [3][3]float32{{57, 72, 44.5}, {61, 78, 50}, {57, 63, 55.5}}
	for i, l := range codes {
		n := l[1] - l[0]
		if shown := n - (n+0.01)*(1-left[1+i]); shown > 0 {
			line(cream, w(1.8), pt(l[0], l[2]), pt(l[0]+shown, l[2]))
		}
	}
	if k := left[4]; k > 0 {
		c := faded(mint, k)
		line(c, w(1.3), pt(57.1, 21), pt(59.5, 21))
		line(c, w(2.3), pt(63.65, 21), pt(74.35, 21))
	}
	if k := left[5]; k > 0 {
		c := faded(mint, k)
		line(c, w(1.3), pt(57.1, 28), pt(59.5, 28))
		line(c, w(1.3), pt(58.3, 26.8), pt(58.3, 29.2))
		line(c, w(2.3), pt(63.65, 28), pt(79.35, 28))
	}
}

func (u *UI) SetWatchDemo(watch func()) { u.watchDemo = watch }

func (u *UI) demoOffered() bool { return u.watchDemo != nil }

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

func (u *UI) WindowOut() bool { return u.Term.WindowOut }

func (u *UI) LayoutDemoOverIn(gtx layout.Context, f DemoFrame, reduce bool, area image.Rectangle) DemoAction {
	return u.layoutDemoOverIn(gtx, f, reduce, area)
}

func (u *UI) LayoutDemoGreyBar(gtx layout.Context, exit, sound image.Rectangle) DemoAction {
	act := DemoNone
	if u.demo.exit.Clicked(gtx) {
		act = DemoExit
	}
	if u.demo.sound.Clicked(gtx) {
		act = DemoSound
	}
	greyButton(gtx, &u.demo.exit, "btn:exit-demo", exit)
	if !sound.Empty() {
		greyButton(gtx, &u.demo.sound, "btn:demo-sound", sound)
	}
	return act
}

func greyButton(gtx layout.Context, c *widget.Clickable, label string, r image.Rectangle) {
	defer op.Offset(r.Min).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(r.Size())
	c.Layout(gtx, kit.LabelledBox(label, func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: gtx.Constraints.Min}
	}))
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
	u.Label(theme.FontUIMedium, theme.TextSizeTitle, theme.TextDim, words).Layout(gtx)
	o.Pop()
	t.Pop()
}

func (u *UI) DemoPausedBy() string { return u.demo.paused }
