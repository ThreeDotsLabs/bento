package storyboard

import (
	"fmt"
	"image"
	"image/color"
	"math"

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

func renderFilm(k Keyframe, r *Renderer, o Options) (*Picture, error) {
	user := ui.New(o.Theme, core.NewState(), &ui.Sink{}, nil)
	f, err := newFilm(o, k)
	if err != nil {
		return nil, err
	}
	defer f.close()
	if k.Grey != nil {
		for _, sc := range f.screens {
			sc.clock, sc.liveFrom = restLive, 0
		}
		if err := f.settle(user); err != nil {
			return nil, err
		}
	}
	var bento func(gtx layout.Context)
	if k.Spread > 0 {
		s := newShow(o, user)
		defer s.close()
		if err := s.enter(k); err != nil {
			return nil, err
		}
		if err := s.rest(k); err != nil {
			return nil, err
		}
		cam, _, err := placeCamera(k.Camera, k.Spec.Read, s.anchor, s.area.Size(), o.Scale)
		if err != nil {
			return nil, fmt.Errorf("keyframe %s: %w", k.Name, err)
		}
		p := s.placingOf(cam, 0)
		frame, err := s.layer(k, p)
		if err != nil {
			return nil, err
		}
		bento = func(gtx layout.Context) {
			s.drawView(gtx, p, 0, nil)
			user.LayoutDemoBar(gtx, frame)
			drawBand(gtx, user, s.band, captionOf(Scenes[0], 1, true))
		}
	}
	var ops op.Ops
	gtx := layout.Context{Ops: &ops, Constraints: layout.Exact(f.px), Metric: f.metric, Now: Start}
	if k.Opening {
		f.opening(gtx)
	} else {
		f.draw(gtx, k.Spread, bento)
	}
	if k.Grey != nil {
		if at, ok := f.handAt(); ok {
			user.LayoutDemoOverIn(gtx, ui.DemoFrame{Hand: &ui.DemoHand{At: at}}, false, image.Rectangle{Max: f.px})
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

func (f *film) opening(gtx layout.Context) {
	paint.FillShape(gtx.Ops, color.NRGBA{A: 255}, clip.Rect{Max: f.px}.Op())
	img := radial(160, 104, func(x, y float64) color.NRGBA {
		d := math.Hypot((x-0.5)/0.7, (y-0.45)/0.6)
		v := uint8(0x16 * (1 - min(d, 1)))
		return color.NRGBA{R: v, G: v, B: v, A: 255}
	})
	stretch(gtx, img, f.px)
	w := f.measure(gtx, theme.FontUIMedium, 46, OpeningTitle)
	h := f.dp(60)
	top := f.px.Y/2 - h
	at := image.Pt((f.px.X-w)/2, top)
	f.textAt(gtx, at, h, theme.FontUIMedium, 46, g7, OpeningTitle)
	f.layer["title"] = image.Rectangle{Min: at, Max: at.Add(image.Pt(w, h))}
	var probe op.Ops
	pg := gtx
	pg.Ops = &probe
	lw := writeTracked(pg, f.o.Theme, image.Point{}, f.dp(20), theme.FontUIMedium, 14, g5, OpeningLine).X
	at = image.Pt((f.px.X-lw)/2, top+h+f.dp(26))
	d := f.tracked(gtx, at, f.dp(20), theme.FontUIMedium, 14, g5, OpeningLine)
	f.layer["opening-line"] = image.Rectangle{Min: at, Max: at.Add(d)}
	f.grain(gtx)
	f.corners(gtx)
	f.demoBar(gtx)
	f.keysLine(gtx, f.px.Y-f.dp(filmBar), f.dp(filmBar))
}
