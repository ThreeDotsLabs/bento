package storyboard

import (
	"image"
	"image/color"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"github.com/ThreeDotsLabs/bento/internal/ui"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const (
	TitleFor    = 3800 * time.Millisecond
	GreyCardFor = 5000 * time.Millisecond
	GreyFor     = 2800 * time.Millisecond
	ColourFor   = 1600 * time.Millisecond
	ColourFade  = 120 * time.Millisecond
	filmRest    = 100 * time.Millisecond
)

func filmFor(k Keyframe) time.Duration {
	d := GreyFor
	switch {
	case k.Opening:
		d = TitleFor
	case k.Grey != nil && k.Grey.For > 0:
		d = k.Grey.For
	case k.Problem > 0:
		d = GreyCardFor
	}
	return max(d, k.Least)
}

func (p *Player) enterFilm(k Keyframe) error {
	fo := p.o
	fo.Size = FilmSize
	f, err := newFilm(fo, k)
	if err != nil {
		return err
	}
	if k.Grey != nil {
		for _, sc := range f.screens {
			sc.clock = p.t
		}
		if err := f.settle(p.s.user); err != nil {
			f.close()
			return err
		}
	}
	from := p.fl
	p.fhFrom = nil
	if from != nil && from.k.Grey != nil && k.Grey != nil && p.fhPressAt > 0 {
		h := from.k.Grey.Hand
		p.fhFrom = &h
	}
	p.fhStill, p.fhGo, p.fhArrived, p.fhPressAt, p.fhDue = 0, 0, 0, 0, 0
	p.fz.target, p.fx.target, p.fy.target = float64(f.z), float64(f.off.X), float64(f.off.Y)
	p.fz.omega, p.fx.omega, p.fy.omega = camOmega, camOmega, camOmega
	if from == nil || from.k.Grey == nil || k.Grey == nil {
		p.fz.rest()
		p.fx.rest()
		p.fy.rest()
	}
	if from != nil {
		from.close()
	}
	p.fl = f
	p.fhPressed = false
	p.ph, p.phaseAt = phaseSettle, p.t
	p.colourAt, p.colourRest, p.colourSeen = 0, false, false
	return nil
}

func (p *Player) leaveFilm() {
	if p.fl != nil {
		p.fl.close()
		p.fl = nil
	}
}

func (p *Player) advanceFilm(k Keyframe) {
	switch p.ph {
	case phaseSettle:
		still := p.fz.near(0.0005) && p.fx.near(0.5) && p.fy.near(0.5)
		if !still && p.t-p.phaseAt < settleFor {
			return
		}
		p.fz.rest()
		p.fx.rest()
		p.fy.rest()
		p.restAt = p.t + filmRest
		p.stopEnd = max(p.phaseAt+filmFor(k), p.restAt+filmRest)
		p.ph, p.phaseAt = phaseHold, p.t
		if k.Spread > 0 {
			p.colourAt = p.t
			p.stopEnd = p.t + p.colourFor()
		}
		p.fhStill = p.t
		p.fhGo = p.t
		if p.fhFrom != nil {
			p.fhGo = p.t + AfterPress
		}
		p.fhDue = p.stopEnd - filmPressLead
	case phaseHold:
		if p.fhGo > 0 && p.t >= p.fhGo {
			p.fhGo = -1
			if p.fhFrom != nil && k.Grey != nil && k.Grey.Hand.Shown {
				p.noteStep("film-hand")
			}
		}
		if k.Grey != nil && k.Grey.Hand.presses(k.Grey.Front) && p.fhPressAt == 0 {
			if p.fhArrived == 0 && p.t-p.fhDue < settleFor {
				return
			}
			if p.fhArrived > 0 && p.t < max(p.fhDue, p.fhArrived+BeforePress) {
				return
			}
			p.fhPressAt = p.t
			p.stopEnd = p.t + filmPressLead
			p.notePressed(greyTarget(k.Grey.Hand))
		}
		if p.t >= p.stopEnd {
			p.next()
		}
	}
}

func (p *Player) filmHandGoes() bool { return p.fhFrom == nil || p.fhGo < 0 }

func (p *Player) colourFor() time.Duration {
	if p.still {
		return ColourFade
	}
	return ColourFor
}

func (p *Player) colourNow(k Keyframe) float32 {
	if k.Spread == 0 || p.ph != phaseHold {
		return 0
	}
	u := clamp01(float64(p.t-p.colourAt) / float64(p.colourFor()))
	return float32(smooth(u))
}

func (p *Player) layoutFilm(gtx layout.Context, user *ui.UI, k Keyframe) ui.DemoAction {
	f := p.fl
	s := p.s
	f.z, f.off, f.still = float32(p.fz.x), f32.Pt(float32(p.fx.x), float32(p.fy.x)), p.still
	spread := p.colourNow(k)
	p.colourRest = k.Spread > 0 && !p.colourSeen && spread >= k.Spread && !p.still
	p.colourSeen = p.colourSeen || p.colourRest || p.still && spread >= 1
	if p.colourRest {
		spread = k.Spread
	}
	p.routed.Reset()
	win := gtx.Constraints.Max
	fit := min(float32(win.X)/float32(f.px.X), float32(win.Y)/float32(f.px.Y))
	p.filmFit = fit
	at := f32.Pt((float32(win.X)-float32(f.px.X)*fit)/2, (float32(win.Y)-float32(f.px.Y)*fit)/2)
	place := f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(fit, fit)).Offset(at)
	wgtx := gtx
	var bento func(gtx layout.Context)
	if k.Spread > 0 {
		cam := camera{c: f32.Pt(float32(s.area.Dx())/2, float32(s.area.Dy())/2), z: 1, half: f32.Pt(float32(s.area.Dx())/2, float32(s.area.Dy())/2)}
		pl := s.placingOf(cam, 0)
		frame, _ := s.layer(k, pl)
		frame.Mode = p.Mode()
		bento = func(fgtx layout.Context) {
			back := op.Affine(place.Invert()).Push(fgtx.Ops)
			s.drawViewFrom(wgtx, s.router.Source(), pl, 0, &p.routed)
			user.LayoutDemoBar(wgtx, frame)
			drawBand(wgtx, user, s.band, captionOf(Scenes[0], 1, true))
			back.Pop()
		}
	}
	paint.FillShape(gtx.Ops, color.NRGBA{A: 255}, clip.Rect{Max: win}.Op())
	fgtx := gtx
	fgtx.Constraints = layout.Exact(f.px)
	scaled := op.Affine(place).Push(gtx.Ops)
	gtx = fgtx
	switch {
	case k.Opening:
		f.opening(gtx)
	case p.still && bento != nil && spread > 0:
		bento(gtx)
		o := paint.PushOpacity(gtx.Ops, 1-spread)
		f.draw(gtx, 0, nil)
		o.Pop()
	default:
		f.draw(gtx, spread, bento)
	}
	scaled.Pop()
	gtx.Constraints = layout.Exact(win)
	toWin := func(r image.Rectangle) image.Rectangle {
		return image.Rectangle{Min: place.Transform(f32.Pt(float32(r.Min.X), float32(r.Min.Y))).Round(), Max: place.Transform(f32.Pt(float32(r.Max.X), float32(r.Max.Y))).Round()}
	}
	whole := image.Rectangle{Max: win}
	frame := ui.DemoFrame{Mode: p.Mode()}
	p.handShown = false
	if k.Grey != nil && spread == 0 && (p.ph == phaseHold || p.fhOn) {
		if to, ok := f.handAt(); ok {
			own := p.filmHandGoes()
			if !own {
				if was, ok := f.handOf(*p.fhFrom); ok {
					to = was
				}
			}
			p.fhx.target, p.fhy.target = float64(to.X), float64(to.Y)
			if !p.fhOn {
				p.fhx.rest()
				p.fhy.rest()
				p.fhOn = true
			}
			p.fhx.step(p.dt.Seconds())
			p.fhy.step(p.dt.Seconds())
			if own && p.ph == phaseHold && p.fhArrived == 0 && p.fhx.near(1.5) && p.fhy.near(1.5) {
				p.fhArrived = p.t
			}
			at := place.Transform(f32.Pt(float32(p.fhx.x), float32(p.fhy.x)))
			h := &ui.DemoHand{At: at}
			if p.fhPressAt > 0 && p.t-p.fhPressAt < filmPressLead {
				h.Press = max(p.t-p.fhPressAt, time.Millisecond)
				if !p.fhPressed {
					p.fhPressed = true
					if p.onFilmPress != nil {
						p.onFilmPress(k, at, toWin(f.tabOf(k.Grey.Hand)))
					}
				}
			}
			frame.Hand = h
			p.handDrawn, p.handShown = at, true
		} else {
			p.fhOn = false
		}
	}
	act := user.LayoutDemoOverIn(gtx, frame, p.still, whole)
	if r, ok := f.layer["exit"]; ok {
		m := op.Record(gtx.Ops)
		if a := user.LayoutDemoGreyBar(gtx, toWin(r)); a != ui.DemoNone {
			act = a
		}
		op.Defer(gtx.Ops, m.Stop())
	}
	s.pad.Frame(&p.routed)
	s.apply()
	gtx.Execute(op.InvalidateCmd{})
	return act
}

var outlineInk = theme.Accent

func fillRect(gtx layout.Context, r image.Rectangle, c color.NRGBA) {
	paint.FillShape(gtx.Ops, c, clip.Rect(r).Op())
}

func drawBand(gtx layout.Context, user *ui.UI, band image.Rectangle, c ui.DemoCaption) {
	user.LayoutDemoBand(gtx, band, c, ui.DemoPlaying, false)
}
