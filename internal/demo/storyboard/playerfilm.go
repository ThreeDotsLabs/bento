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
	ColourFor   = BentoFrom + BentoIn
	ColourFade  = 120 * time.Millisecond
	filmRest    = 100 * time.Millisecond
	IrisFor     = 800 * time.Millisecond
	driftBy     = 0.02
	driftFor    = 7 * time.Second
	lightChase  = 0.2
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
	moves := from != nil && from.k.Grey != nil && k.Grey != nil
	if moves {
		if d := p.drift(from.k); d > 1 {
			c := f32.Pt(float32(from.px.X)/2, float32(from.px.Y)/2)
			p.fz.x *= d
			p.fx.x = float64(c.X) - (float64(c.X)-p.fx.x)*d
			p.fy.x = float64(c.Y) - (float64(c.Y)-p.fy.x)*d
			p.fheldAt = -1
		}
	}
	p.fdrift = 0
	p.fz.target, p.fx.target, p.fy.target = float64(f.z), float64(f.off.X), float64(f.off.Y)
	p.fz.omega, p.fx.omega, p.fy.omega = camOmega, camOmega, camOmega
	if !moves {
		p.fz.rest()
		p.fx.rest()
		p.fy.rest()
		p.flight.set = false
		p.fheldAt = -1
	}
	p.firis = k.Grey != nil && from != nil && from.k.Opening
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
		switch {
		case p.still:
		case k.Opening:
			p.restAt = max(p.restAt, p.enteredAt+StartFor+filmRest)
		case p.firis:
			p.restAt = max(p.restAt, p.enteredAt+IrisFor+filmRest)
		}
		p.stopEnd = max(p.phaseAt+filmFor(k), p.restAt+filmRest)
		p.ph, p.phaseAt = phaseHold, p.t
		p.fdrift = p.restAt
		if k.Out {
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

func (p *Player) drift(k Keyframe) float64 {
	if p.still || p.fdrift == 0 || p.t < p.fdrift || k.Grey == nil || k.Grey.Close == nil || k.Grey.Close.Strip {
		return 1
	}
	since := (p.t - p.fdrift) / filmFrame * filmFrame
	return 1 + driftBy*clamp01(float64(since)/float64(driftFor))
}

func (p *Player) projectorNow(k Keyframe) projector {
	since := p.t - p.enteredAt
	switch {
	case k.Opening:
		return starting(since, p.still)
	case k.Out && p.ph == phaseHold:
		return goingOut(p.t-p.colourAt, p.still)
	case p.firis && !p.still:
		r := running
		r.iris = clamp01(float64(since) / float64(IrisFor))
		return r
	}
	return running
}

func (p *Player) layoutFilm(gtx layout.Context, user *ui.UI, k Keyframe) ui.DemoAction {
	f := p.fl
	s := p.s
	f.still = p.still
	frame := int(p.t / filmFrame)
	stepped := frame != p.fheldAt || p.still
	if stepped {
		p.fheldAt = frame
		p.fheld.z, p.fheld.x, p.fheld.y = p.fz.x, p.fx.x, p.fy.x
		p.fheld.hx, p.fheld.hy = p.fhx.x, p.fhy.x
	}
	f.z, f.off = float32(p.fheld.z), f32.Pt(float32(p.fheld.x), float32(p.fheld.y))
	if d := float32(p.drift(k)); d > 1 {
		c := f32.Pt(float32(f.px.X)/2, float32(f.px.Y)/2)
		f.z, f.off = f.z*d, c.Sub(c.Sub(f.off).Mul(d))
	}
	f.run = p.projectorNow(k)
	p.colourRest = k.Out && !p.colourSeen && !p.still && p.ph == phaseHold && p.t-p.colourAt >= outDark
	p.colourSeen = p.colourSeen || p.colourRest || p.still && f.run.bento >= 1
	if p.colourRest {
		f.run = goingOut(outDark, false)
	}
	hand, shown := f32.Pt(float32(p.fheld.hx), float32(p.fheld.hy)), p.fhOn
	if !shown && k.Grey != nil && !k.Out {
		hand, shown = f.handAt()
	}
	rest := f.lightAt(hand, shown)
	switch {
	case !p.flight.set || p.still:
		p.flight.x, p.flight.y, p.flight.set = float64(rest.X), float64(rest.Y), true
	case stepped:
		p.flight.x += (float64(rest.X) - p.flight.x) * lightChase
		p.flight.y += (float64(rest.Y) - p.flight.y) * lightChase
	}
	f.light = f32.Pt(float32(p.flight.x), float32(p.flight.y))
	p.routed.Reset()
	win := gtx.Constraints.Max
	fit := min(float32(win.X)/float32(f.px.X), float32(win.Y)/float32(f.px.Y))
	p.filmFit = fit
	at := f32.Pt((float32(win.X)-float32(f.px.X)*fit)/2, (float32(win.Y)-float32(f.px.Y)*fit)/2)
	place := f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(fit, fit)).Offset(at)
	wgtx := gtx
	var bento func(gtx layout.Context)
	if k.Out {
		cam := camera{c: f32.Pt(float32(s.area.Dx())/2, float32(s.area.Dy())/2), z: 1, half: f32.Pt(float32(s.area.Dx())/2, float32(s.area.Dy())/2)}
		pl := s.placingOf(cam, 0)
		bar, _ := s.layer(k, pl)
		bar.Mode, bar.SoundOff, bar.SoundHint = p.Mode(), p.muted, p.soundHint()
		bento = func(fgtx layout.Context) {
			back := op.Affine(place.Invert()).Push(fgtx.Ops)
			s.drawViewFrom(wgtx, s.router.Source(), pl, 0, &p.routed)
			user.LayoutDemoBar(wgtx, bar)
			drawBand(wgtx, user, s.band, captionOf(Scenes[0], 1, true))
			back.Pop()
		}
	}
	paint.FillShape(gtx.Ops, color.NRGBA{A: 255}, clip.Rect{Max: win}.Op())
	fgtx := gtx
	fgtx.Constraints = layout.Exact(f.px)
	scaled := op.Affine(place).Push(gtx.Ops)
	gtx = fgtx
	if k.Opening {
		f.opening(gtx)
	} else {
		f.draw(gtx, bento)
	}
	scaled.Pop()
	gtx.Constraints = layout.Exact(win)
	toWin := func(r image.Rectangle) image.Rectangle {
		return image.Rectangle{Min: place.Transform(f32.Pt(float32(r.Min.X), float32(r.Min.Y))).Round(), Max: place.Transform(f32.Pt(float32(r.Max.X), float32(r.Max.Y))).Round()}
	}
	whole := image.Rectangle{Max: win}
	layer := ui.DemoFrame{Mode: p.Mode(), SoundOff: p.muted, SoundHint: p.soundHint()}
	p.handShown = false
	if k.Grey != nil && !k.Out && (p.ph == phaseHold || p.fhOn) {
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
				p.fheld.hx, p.fheld.hy = p.fhx.x, p.fhy.x
				p.fhOn = true
			}
			p.fhx.step(p.dt.Seconds())
			p.fhy.step(p.dt.Seconds())
			if own && p.ph == phaseHold && p.fhArrived == 0 && p.fhx.near(1.5) && p.fhy.near(1.5) {
				p.fhArrived = p.t
			}
			at := place.Transform(f32.Pt(float32(p.fheld.hx), float32(p.fheld.hy)))
			h := &ui.DemoHand{At: at, Plain: true}
			if p.fhPressAt > 0 && p.t-p.fhPressAt < filmPressLead {
				at = place.Transform(f32.Pt(float32(p.fhx.x), float32(p.fhy.x)))
				h.At = at
				h.Press = max(p.t-p.fhPressAt, time.Millisecond)
				if !p.fhPressed {
					p.fhPressed = true
					if p.onFilmPress != nil {
						p.onFilmPress(k, at, toWin(f.tabOf(k.Grey.Hand)))
					}
				}
			}
			layer.Hand = h
			p.handDrawn, p.handShown = at, true
		} else {
			p.fhOn = false
		}
	}
	if k.Out && p.fhOn && !p.still && f.run.lamp > 0 {
		at := place.Transform(f32.Pt(float32(p.fheld.hx), float32(p.fheld.hy)))
		layer.Hand = &ui.DemoHand{At: at, Plain: true, Dim: float32(shade(1 - f.run.lamp))}
		p.handDrawn, p.handShown = at, true
	}
	act := user.LayoutDemoOverIn(gtx, layer, p.still, whole)
	if r, ok := f.layer["exit"]; ok {
		m := op.Record(gtx.Ops)
		if a := user.LayoutDemoGreyBar(gtx, toWin(r), toWin(f.layer["sound"])); a != ui.DemoNone {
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
