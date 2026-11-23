package storyboard

import (
	"fmt"
	"image"
	"image/color"
	"math"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const (
	OpeningTitle = "Not so long ago, on somebody else's laptop…"
	OpeningLine  = "A short film · staged · nothing runs on your Mac"
)

func restFilm(k Keyframe, o Options) (*film, *ui.UI, error) {
	user := ui.New(o.Theme, core.NewState(), &ui.Sink{}, nil)
	f, err := newFilm(o, k)
	if err != nil {
		return nil, nil, err
	}
	if k.Grey != nil {
		for _, sc := range f.screens {
			sc.clock, sc.liveFrom = restLive, 0
		}
		if err := f.settle(user); err != nil {
			f.close()
			return nil, nil, err
		}
		f.light = f.lightAt(f.handAt())
	}
	if k.Out {
		f.run = goingOut(outDark, false)
	}
	return f, user, nil
}

func renderFilm(k Keyframe, r *Renderer, o Options) (*Picture, error) {
	f, user, err := restFilm(k, o)
	if err != nil {
		return nil, err
	}
	defer f.close()
	var ops op.Ops
	gtx := layout.Context{Ops: &ops, Constraints: layout.Exact(f.px), Metric: f.metric, Now: Start}
	if k.Opening {
		f.opening(gtx)
	} else {
		f.draw(gtx, nil)
	}
	if k.Grey != nil {
		if hand, shown := f.handAt(); shown {
			user.LayoutDemoOverIn(gtx, ui.DemoFrame{Hand: &ui.DemoHand{At: hand}}, false, image.Rectangle{Max: f.px})
		}
	}
	img, err := r.Picture(&ops)
	if err != nil {
		return nil, err
	}
	whole := image.Rectangle{Max: f.px}
	pic := &Picture{Image: img, Bare: img, Area: whole, View: whole, Zoom: f.z, Screens: map[string]string{}, Layer: f.layer}
	for i, sc := range f.screens {
		pic.Screens[fmt.Sprintf("grey:%d", i)] = sc.sess.Text(false)
	}
	return pic, nil
}

const framesApart = 26

func (f *film) opening(gtx layout.Context) {
	paint.FillShape(gtx.Ops, color.NRGBA{A: 255}, clip.Rect{Max: f.px}.Op())
	gate := f.gate()
	picture := op.Record(gtx.Ops)
	func() {
		defer clip.UniformRRect(gate, f.dp(gateRound)).Push(gtx.Ops).Pop()
		defer op.Affine(f32.Affine2D{}.Offset(f.sway().Mul(f.o.Scale))).Push(gtx.Ops).Pop()
		pitch := gate.Dy() + f.dp(framesApart)
		low := int(math.Round(f.run.low * float64(pitch)))
		if low != 0 {
			t := op.Offset(image.Pt(0, low-pitch)).Push(gtx.Ops)
			f.titleFrame(gtx, 0, false)
			t.Pop()
		}
		t := op.Offset(image.Pt(0, low)).Push(gtx.Ops)
		f.titleFrame(gtx, low, true)
		t.Pop()
		f.leakOver(gtx)
		f.flickerOver(gtx)
		f.mottle(gtx)
		f.grain(gtx)
		f.dust(gtx)
		f.lampOver(gtx)
	}()
	f.lampOn(gtx, picture.Stop())
	f.gateEdge(gtx)
	f.demoBar(gtx)
	f.keysLine(gtx, f.px.Y-f.dp(filmBar), f.dp(filmBar), 1)
}

var titlePicture = picture(func() *image.NRGBA {
	a, b := rgb(0x22201c), rgb(0x0d0c0b)
	return radial(160, 104, func(x, y float64) color.NRGBA {
		t := min(math.Hypot((x-0.5)/0.66, (y-0.46)/0.58)/0.76, 1)
		mix := func(p, q uint8) uint8 { return uint8(math.Round(float64(p) + (float64(q)-float64(p))*t)) }
		return color.NRGBA{R: mix(a.R, b.R), G: mix(a.G, b.G), B: mix(a.B, b.B), A: 255}
	})
})

var haloPicture = picture(func() *image.NRGBA {
	return radial(96, 96, func(x, y float64) color.NRGBA {
		c := glow
		d := clamp01(1 - math.Hypot(x-0.5, y-0.5)*2)
		c.A = uint8(math.Round(255 * d * d))
		return c
	})
})

var (
	titleEdge  = rgb(0x252320)
	titleRule  = rgb(0x3f3c36)
	titleRule2 = rgb(0x2c2a26)
)

func (f *film) titleFrame(gtx layout.Context, low int, own bool) {
	gate := f.gate()
	func() {
		defer clip.UniformRRect(gate, f.dp(gateRound)).Push(gtx.Ops).Pop()
		stretchAt(gtx, titlePicture(), gate)
	}()
	hair := float32(max(f.dp(1)/2, 1))
	paint.FillShape(gtx.Ops, titleEdge, clip.Stroke{Path: clip.UniformRRect(gate, f.dp(gateRound)).Path(gtx.Ops), Width: hair * 2}.Op())
	rule := image.Rect(f.dp(74), f.dp(124), f.px.X-f.dp(74), f.px.Y-f.dp(124))
	paint.FillShape(gtx.Ops, titleRule, clip.Stroke{Path: clip.UniformRRect(rule, f.dp(3)).Path(gtx.Ops), Width: hair}.Op())
	paint.FillShape(gtx.Ops, titleRule2, clip.Stroke{Path: clip.UniformRRect(rule.Inset(f.dp(6)), f.dp(2)).Path(gtx.Ops), Width: hair}.Op())

	l := f.look
	w := f.measure(gtx, theme.FontUIMedium, 46, OpeningTitle)
	h := f.dp(60)
	top := f.px.Y/2 - h
	at := image.Pt((f.px.X-w)/2, top)
	o := paint.PushOpacity(gtx.Ops, float32(lit(0.1, 0.11)))
	stretchAt(gtx, haloPicture(), image.Rect(at.X-f.dp(70), top-f.dp(36), at.X+w+f.dp(70), top+h+f.dp(36)))
	o.Pop()
	for i := range 8 {
		a := float64(i) / 8 * 2 * math.Pi
		by := image.Pt(int(math.Round(math.Cos(a)*1.5*float64(f.o.Scale))), int(math.Round(math.Sin(a)*1.5*float64(f.o.Scale))))
		f.textAt(gtx, at.Add(by), h, theme.FontUIMedium, 46, alpha(glow, 0.035), OpeningTitle)
	}
	f.textAt(gtx, at, h, theme.FontUIMedium, 46, l.plateInk, OpeningTitle)
	if own {
		f.layer["title"] = image.Rectangle{Min: at, Max: at.Add(image.Pt(w, h))}.Add(image.Pt(0, low))
	}
	var probe op.Ops
	pg := gtx
	pg.Ops = &probe
	lw := writeTracked(pg, f.o.Theme, image.Point{}, f.dp(20), theme.FontUIMedium, 14, l.words, OpeningLine).X
	at = image.Pt((f.px.X-lw)/2, top+h+f.dp(26))
	d := f.tracked(gtx, at, f.dp(20), theme.FontUIMedium, 14, l.words, OpeningLine)
	if own {
		f.layer["opening-line"] = image.Rectangle{Min: at, Max: at.Add(d)}.Add(image.Pt(0, low))
	}
}

var leakPicture = picture(func() *image.NRGBA {
	return radial(96, 96, func(x, y float64) color.NRGBA {
		d := math.Hypot(x-0.5, y-0.5) * 2
		a := 0.0
		switch {
		case d < 0.45:
			a = 1 - d/0.45*2/3
		case d < 1:
			a = (1 - (d-0.45)/0.55) / 3
		}
		c := glow
		c.A = uint8(math.Round(255 * a))
		return c
	})
})

func (f *film) leakOver(gtx layout.Context) {
	if f.run.leak <= 0 || f.still {
		return
	}
	n := float64(f.frame())
	w, h := float64(f.px.X), float64(f.px.Y)
	s := float64(f.o.Scale)
	for _, l := range []struct{ x, y, r, share float64 }{
		{w + 58*s, 0.305*h + 40*s*math.Sin(n*1.3), 0.5 * w, 1},
		{w + 88*s, 0.774*h + 30*s*math.Cos(n*0.9), 0.37 * w, 0.6},
	} {
		o := paint.PushOpacity(gtx.Ops, float32(lit(0.08, min(0.9, f.run.leak*l.share*1.5))))
		stretchAt(gtx, leakPicture(), image.Rect(int(l.x-l.r), int(l.y-l.r), int(l.x+l.r), int(l.y+l.r)))
		o.Pop()
	}
}

func (f *film) flickerOver(gtx layout.Context) {
	head := f.run.head
	if head <= 0 || f.run.steady || f.still {
		return
	}
	v := (roll(uint32(f.frame())*3+29).next() - 0.5) * 1.6 * (0.016 + 0.085*min(f.wear(), 1)) * head
	wash := alpha(color.NRGBA{}, shade(-v*1.35))
	if v > 0 {
		wash = alpha(glow, lit(0.08, v))
	}
	paint.FillShape(gtx.Ops, wash, clip.Rect(f.over()).Op())
}
