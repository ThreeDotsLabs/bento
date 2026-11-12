package storyboard

import (
	"fmt"
	"image"
	"math"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"

	"github.com/ThreeDotsLabs/bento/internal/demo/scene"
	"github.com/ThreeDotsLabs/bento/internal/ui"
)

const (
	LineEvery  = 110 * time.Millisecond
	PasteOver  = 40
	HoldBare   = 1400 * time.Millisecond
	RestAfter  = 900 * time.Millisecond
	AfterPress = 350 * time.Millisecond
	StopMotion = 800 * time.Millisecond
	TitleHold  = 300 * time.Millisecond
	TitleBlack = 800 * time.Millisecond
	camOmega   = 8.5
	handOmega  = 10.0
	pullOmega  = 4.3
	crashOmega = 22.0
	landOmega  = 4.0
	landHold   = 400 * time.Millisecond
)

type phase int

const (
	phaseEnter phase = iota
	phaseReveal
	phaseSteps
	phaseSettle
	phaseHold
	phaseTitle
)

type Player struct {
	landUntil                       time.Duration
	o                               Options
	ks                              []Keyframe
	s                               *show
	i                               int
	ph                              phase
	t, phaseAt, restAt              time.Duration
	step, typed                     int
	stepAt                          time.Duration
	pressAt                         time.Duration
	pressed                         bool
	lineAt                          time.Duration
	cam                             struct{ cx, cy, z spring }
	camSet                          bool
	target                          camera
	hand                            struct{ x, y spring }
	handOn                          bool
	pull                            spring
	stopAt, stopEnd                 time.Duration
	keycap                          string
	keycapAt                        time.Duration
	paused, driving, leaving, drove bool
	leaveAt                         time.Duration
	aimed                           bool
	pullRest, pullSeen              bool
	last                            time.Time
	routed                          op.Ops
	err                             error
	shots                           []int
	decided                         int
	shotZ                           float32
	handSet, going                  bool
	handDrawn                       f32.Point
	handShown                       bool
	stopDrawn                       *ui.DemoStop
	faults                          []Fault
}

type spring struct{ x, v, target, omega float64 }

func (s *spring) step(dt float64) {
	dt = min(dt, 0.1)
	for dt > 0 {
		h := min(dt, 0.008)
		a := -2*s.omega*s.v - s.omega*s.omega*(s.x-s.target)
		s.v += a * h
		s.x += s.v * h
		dt -= h
	}
}

func (s *spring) near(eps float64) bool {
	return math.Abs(s.x-s.target) < eps && math.Abs(s.v) < eps*10
}

func (s *spring) rest() { s.x, s.v = s.target, 0 }

func NewPlayer(o Options, user *ui.UI, ks []Keyframe) (*Player, error) {
	p := &Player{o: o, ks: ks, s: newShow(o, user), i: 1, shots: shotsOf(ks), decided: -1}
	p.pull = spring{omega: pullOmega, target: 1}
	p.cam.cx.omega, p.cam.cy.omega, p.cam.z.omega = camOmega, camOmega, camOmega
	p.hand.x.omega, p.hand.y.omega = handOmega, handOmega
	if err := p.enter(); err != nil {
		p.s.close()
		return nil, err
	}
	return p, nil
}

func (p *Player) Close() { p.s.close() }

func (p *Player) Keyframe() (int, Keyframe) { return p.i, p.ks[p.i] }

func (p *Player) Err() error { return p.err }

func (p *Player) Done() bool { return p.i == len(p.ks)-1 && p.ph == phaseHold }

func (p *Player) AtRest() bool {
	if p.i == 1 {
		return p.pullRest
	}
	return p.ph == phaseHold && p.restAt > 0 && p.t >= p.restAt
}

func (p *Player) Leave() { p.leaving, p.pull.target = true, 0 }

func (p *Player) Gone() bool { return p.leaving && p.pull.x < 0.005 && math.Abs(p.pull.v) < 0.05 }

func (p *Player) Pause() { p.paused = true }

func (p *Player) GoOn() {
	if p.driving {
		p.driving, p.drove = false, true
		_ = p.s.enter(p.ks[p.i])
	}
	p.paused = false
}

func (p *Player) TakeOver() { p.driving, p.paused = true, true }

func (p *Player) Dismiss() {
	if p.ph == phaseHold && p.stopEnd > p.t {
		p.stopEnd = p.t + 200*time.Millisecond
	}
}

func (p *Player) Mode() ui.DemoMode {
	switch {
	case p.driving:
		return ui.DemoDriving
	case p.paused:
		return ui.DemoPaused
	}
	return ui.DemoPlaying
}

func (p *Player) Pull() float64 { return p.pull.x }

func (p *Player) Camera() (f32.Point, float32) {
	return f32.Pt(float32(p.cam.cx.x), float32(p.cam.cy.x)), float32(p.cam.z.x)
}

func (p *Player) enter() error {
	k := p.ks[p.i]
	if err := p.s.enter(k); err != nil {
		return err
	}
	for _, t := range k.Terms {
		pane, _ := p.s.stage.paneOf(t.Of)
		sc := p.s.screens[pane]
		on := max(len(t.Lines)-t.New, 0)
		if sc.lines < 0 || sc.lines > len(t.Lines) {
			sc.lines = on
		}
		sc.lines = max(sc.lines, on)
		if sc.typed < 0 || sc.typed > len([]rune(t.Input)) {
			sc.typed = 0
		}
	}
	p.ph, p.phaseAt, p.restAt = phaseEnter, p.t, 0
	p.step, p.typed, p.pressed, p.going, p.handSet = 0, 0, false, false, false
	p.landUntil = 0
	p.stopAt, p.stopEnd = 0, 0
	if k.Title != "" {
		p.ph = phaseTitle
	}
	return nil
}

func (p *Player) next() {
	if p.i == len(p.ks)-1 {
		return
	}
	k := p.ks[p.i]
	if n := len(k.UI); n > 0 && p.i+1 < len(p.ks) && p.ks[p.i+1].Title == "" && p.leaveAt == 0 {
		if h, ok := k.UI[n-1].(scene.Hover); ok {
			if a, ok := p.s.pad.Anchor(h.Target); ok {
				p.s.pad.Click(Centre(a), pointer.ButtonPrimary, 0)
				p.pressAt, p.pressed = p.t, true
				p.leaveAt = p.t + AfterPress
				return
			}
		}
	}
	if p.leaveAt > p.t {
		return
	}
	p.leaveAt = 0
	if p.i+1 < len(p.ks) && p.ks[p.i+1].Title != "" {
		p.s.pad.Press(Chord{Name: key.NameEscape})
	}
	p.i++
	if err := p.enter(); err != nil {
		p.err = err
	}
}

func (p *Player) advance(dt time.Duration) {
	if p.err != nil || p.paused {
		return
	}
	p.t += dt
	k := p.ks[p.i]
	if p.landUntil > 0 && p.t >= p.landUntil {
		p.landUntil = 0
		p.cam.cx.omega, p.cam.cy.omega, p.cam.z.omega = landOmega, landOmega, landOmega
		p.aim(k)
	}
	switch p.ph {
	case phaseEnter:
		if p.t-p.phaseAt >= 32*time.Millisecond {
			if len(k.Camera.Land) > 0 {
				p.landUntil = p.t + landHold
			}
			p.aim(k)
			p.ph, p.phaseAt = phaseReveal, p.t
		}
	case phaseReveal:
		if p.reveal(k) {
			p.ph, p.phaseAt, p.stepAt = phaseSteps, p.t, p.t
		}
	case phaseSteps:
		if p.doSteps(k) {
			p.aim(k)
			p.ph, p.phaseAt, p.aimed = phaseSettle, p.t, false
		}
	case phaseSettle:
		if p.settled(k) && p.t-p.phaseAt >= 300*time.Millisecond {
			p.ph, p.phaseAt = phaseHold, p.t
			p.restAt = p.t + RestAfter
			if k.Bar.Keycap != "" {
				p.keycap, p.keycapAt = k.Bar.Keycap, p.restAt-200*time.Millisecond
			}
			hold := HoldBare
			if k.Stop != nil {
				p.stopAt = p.t
				hold = StopMotion + scene.ReadingTime(k.Stop.Head, k.Stop.Line)
			}
			p.stopEnd = p.t + max(hold, RestAfter+300*time.Millisecond)
		}
	case phaseHold:
		if k.Setup {
			return
		}
		if p.t >= p.stopEnd || p.leaveAt > 0 {
			p.next()
		}
	case phaseTitle:
		if p.restAt == 0 {
			p.restAt = p.phaseAt + TitleHold + TitleBlack/2
		}
		if p.t >= p.phaseAt+TitleHold+TitleBlack {
			p.next()
			p.cam.cx.x, p.cam.cy.x, p.cam.z.x = float64(p.s.area.Dx())/2, float64(p.s.area.Dy())/2, 1
			p.cam.cx.v, p.cam.cy.v, p.cam.z.v = 0, 0, 0
			p.handOn = false
			p.cam.cx.omega, p.cam.cy.omega, p.cam.z.omega = crashOmega, crashOmega, crashOmega
		}
	}
}

func (p *Player) aim(k Keyframe) {
	size := p.s.area.Size()
	if len(k.Camera.Land) > 0 && p.t < p.landUntil {
		if cam, err := landCamera(p.present(k.Camera.Land), p.s.anchor, size, p.o.Scale); err == nil {
			p.setTarget(cam)
		}
		return
	}
	c := k.Camera
	if len(c.Context) > 0 {
		if c.Context = p.present(c.Context); len(c.Context) == 0 {
			return
		}
	}
	cam, fit, err := placeCamera(c, k.Spec.Read, p.s.anchor, size, p.o.Scale)
	if err != nil {
		return
	}
	if shot := p.shots[p.i]; p.decided != shot {
		p.decided = shot
		if p.camSet && p.target.near(cam) {
			cam = p.target
		}
		p.shotZ = cam.z
	} else if !fit.Empty() {
		cam = cameraOn(fit.Inset(-int(16*p.o.Scale)), p.shotZ, size)
		if !fit.Intersect(image.Rectangle{Max: size}).In(cam.seen().Inset(-2)) {
			p.fault(RuleContextCut, "at ×%.2f the frame shows %v of the view, the context is %v", p.shotZ, cam.seen(), fit)
		}
	}
	if p.handOn {
		if held, ok := cam.holding(p.handRoom(p.handAt(), p.handAt()), size); ok {
			cam = held
		} else {
			p.handOn = false
		}
	}
	p.setTarget(cam)
}

func (p *Player) present(ts []scene.Target) []scene.Target {
	var on []scene.Target
	for _, t := range ts {
		if _, ok := p.s.anchor(t); ok {
			on = append(on, t)
		}
	}
	return on
}

func (p *Player) contextOf(k Keyframe) image.Rectangle {
	var u image.Rectangle
	for _, t := range p.present(k.Camera.Context) {
		a, _ := p.s.anchor(t)
		u = u.Union(a)
	}
	return u
}

func (p *Player) setTarget(cam camera) {
	p.target = cam
	p.cam.cx.target, p.cam.cy.target, p.cam.z.target = float64(cam.c.X), float64(cam.c.Y), float64(cam.z)
	if !p.camSet {
		p.camSet = true
		p.cam.cx.rest()
		p.cam.cy.rest()
		p.cam.z.rest()
	}
}

func (p *Player) camStill() bool {
	return p.cam.cx.near(0.5) && p.cam.cy.near(0.5) && p.cam.z.near(0.0005)
}

func (p *Player) handAt() f32.Point { return f32.Pt(float32(p.hand.x.x), float32(p.hand.y.x)) }

func (p *Player) handRoom(a, b f32.Point) image.Rectangle {
	m := int(handMargin * p.o.Scale)
	pa, pb := a.Round(), b.Round()
	r := image.Rect(pa.X, pa.Y, pa.X+1, pa.Y+1).Union(image.Rect(pb.X, pb.Y, pb.X+1, pb.Y+1))
	return r.Inset(-m).Intersect(image.Rectangle{Max: p.s.area.Size()})
}

func (p *Player) appear(to f32.Point) {
	off := f32.Pt(36, 28).Mul(p.o.Scale)
	mid := f32.Pt(float32(p.s.area.Dx())/2, float32(p.s.area.Dy())/2)
	if to.X > mid.X {
		off.X = -off.X
	}
	if to.Y > mid.Y {
		off.Y = -off.Y
	}
	at := p.inView(to.Add(off))
	p.hand.x.x, p.hand.y.x, p.hand.x.v, p.hand.y.v = float64(at.X), float64(at.Y), 0, 0
	p.hand.x.target, p.hand.y.target = float64(at.X), float64(at.Y)
}

var (
	handBox  = f32.Pt(13, 20)
	handEdge = float32(8)
)

func (p *Player) inView(q f32.Point) f32.Point {
	m, b := handEdge*p.o.Scale, handBox.Mul(p.o.Scale)
	return f32.Pt(clampf(q.X, m, float32(p.s.area.Dx())-m-b.X), clampf(q.Y, m, float32(p.s.area.Dy())-m-b.Y))
}

func (p *Player) frameHand(to f32.Point) bool {
	size := p.s.area.Size()
	need := p.handRoom(p.handAt(), to)
	if !need.In(p.target.seen()) {
		cam, ok := p.target.holding(need, size)
		if !ok {
			z := clampf(fitZoom(need, size), 1, p.target.z)
			cam = cameraOn(need, z, size)
			p.fault(RuleZoomInsideShot, "the hand's way %v needs ×%.2f, the shot is at ×%.2f", need, z, p.target.z)
			p.shotZ = z
		}
		p.setTarget(cam)
	}
	return p.camStill()
}

func (p *Player) handTo(k Keyframe, to f32.Point) bool {
	if !p.going {
		if !p.handOn {
			p.appear(to)
		}
		if !p.frameHand(to) {
			return false
		}
		if len(k.Camera.Context) > 0 && !to.Round().In(p.contextOf(k).Inset(-2)) {
			p.fault(RuleTargetOutsideContext, "the hand goes to %v, the context is %v", to, p.contextOf(k))
		}
		if p.inView(to) != to {
			p.fault(RuleHandAtEdge, "the hand at %v is drawn past the view's edge (%v)", to, p.s.area.Size())
		}
		p.going, p.handOn = true, true
		p.hand.x.target, p.hand.y.target = float64(to.X), float64(to.Y)
	}
	if !p.hand.x.near(1.5) || !p.hand.y.near(1.5) {
		return false
	}
	p.going = false
	return true
}

func (p *Player) reveal(k Keyframe) bool {
	done := true
	due := p.t-p.lineAt >= LineEvery
	for _, t := range k.Terms {
		pane, _ := p.s.stage.paneOf(t.Of)
		sc := p.s.screens[pane]
		if sc.lines < len(t.Lines) {
			done = false
			if due {
				sc.lines++
				p.lineAt = p.t
			}
			continue
		}
		in := []rune(t.Input)
		if sc.typed < len(in) {
			if len(in)-sc.typed > PasteOver {
				sc.typed = len(in)
				if k.Bar.Keycap == "" {
					p.keycap, p.keycapAt = "⌘V", p.t
				}
				continue
			}
			done = false
			sc.typed = min(len(in), sc.typed+int(math.Ceil((p.t-p.phaseAt).Seconds()*scene.TypeRate))-sc.typed)
			if sc.typed < 1 {
				sc.typed = 1
			}
		}
	}
	return done
}

func (p *Player) doSteps(k Keyframe) bool {
	for p.step < len(k.UI) {
		st := k.UI[p.step]
		switch st := st.(type) {
		case scene.Wait:
			if p.t-p.stepAt < st.For {
				return false
			}
		case scene.Click, scene.Hover:
			var t scene.Target
			x := float32(0)
			if c, ok := st.(scene.Click); ok {
				t, x = c.Target, c.X
			} else {
				t = st.(scene.Hover).Target
			}
			a, ok := p.s.anchor(t)
			if !ok {
				if p.t-p.stepAt > 2*time.Second {
					p.err = fmt.Errorf("keyframe %s: %s never came on screen; on screen: %v", k.Name, t, p.s.pad.Labels())
				}
				return false
			}
			if !p.handTo(k, At(a, x)) {
				return false
			}
			if err := act(p.s.pad, st, p.s.laid); err != nil {
				p.err = err
				return false
			}
			if _, ok := st.(scene.Click); ok {
				p.pressAt, p.pressed = p.t, true
			}
		case scene.Type:
			n := min(len([]rune(st.Text)), int((p.t-p.stepAt).Seconds()*scene.TypeRate))
			if n > p.typed {
				p.s.pad.Type(string([]rune(st.Text)[p.typed:n]))
				p.typed = n
			}
			if p.typed < len([]rune(st.Text)) {
				return false
			}
		case scene.Key:
			if err := act(p.s.pad, st, p.s.laid); err != nil {
				p.err = err
				return false
			}
			p.keycap, p.keycapAt = st.Chord, p.t
		default:
			if err := act(p.s.pad, st, p.s.laid); err != nil {
				p.err = err
				return false
			}
		}
		p.step++
		p.typed = 0
		p.stepAt = p.t + AfterPress
		return false
	}
	return p.t >= p.stepAt
}

func (p *Player) settled(k Keyframe) bool {
	if p.landUntil > 0 {
		return false
	}
	for _, t := range []scene.Target{stopAnchor(k), k.Hand.On} {
		if _, ok := p.s.anchor(t); t != (scene.Target{}) && !ok {
			if p.t-p.phaseAt > 5*time.Second {
				p.err = fmt.Errorf("keyframe %s: %s never came on screen; on screen: %v", k.Name, t, p.s.pad.Labels())
			}
			return false
		}
	}
	if !p.aimed {
		p.aimed = true
		p.aim(k)
	}
	c := &p.cam
	late := p.t-p.phaseAt >= settleFor
	if !p.handSet {
		if !p.camStill() && !late {
			return false
		}
		if !k.Hand.Shown {
			p.handOn, p.handSet = false, true
		} else if at, err := p.s.handOf(k); err != nil {
			p.handSet = true
		} else if p.handTo(k, at) || late {
			p.handSet = true
		} else {
			return false
		}
	}
	moving := !p.camStill() || p.handOn && (!p.hand.x.near(0.5) || !p.hand.y.near(0.5))
	if moving && !late {
		return false
	}
	c.cx.rest()
	c.cy.rest()
	c.z.rest()
	p.hand.x.rest()
	p.hand.y.rest()
	c.cx.omega, c.cy.omega, c.z.omega = camOmega, camOmega, camOmega
	p.going = false
	return true
}

const settleFor = 4 * time.Second

func (p *Player) Layout(gtx layout.Context, user *ui.UI) ui.DemoAction {
	dt := time.Duration(0)
	if !p.last.IsZero() {
		dt = gtx.Now.Sub(p.last)
	}
	p.last = gtx.Now
	p.advance(dt)
	s := p.s
	s.now = s.now.Add(dt)
	d := dt.Seconds()
	p.pull.step(d)
	if p.ph != phaseEnter {
		p.cam.cx.step(d)
		p.cam.cy.step(d)
		p.cam.z.step(d)
		p.hand.x.step(d)
		p.hand.y.step(d)
	}
	p.pullRest = p.i == 1 && !p.leaving && !p.pullSeen && p.pull.x >= 0.4
	p.pullSeen = p.pullSeen || p.pullRest
	if p.i == 1 && p.pull.near(0.005) && p.ph == phaseHold && p.t >= p.stopEnd {
		p.next()
	}
	_ = s.write()
	k := p.ks[p.i]
	pull := p.pull.x
	if p.pullRest {
		pull = float64(k.Pull)
	}
	cam := camera{c: f32.Pt(float32(p.cam.cx.x), float32(p.cam.cy.x)), z: float32(p.cam.z.x), half: f32.Pt(float32(s.area.Dx())/2, float32(s.area.Dy())/2)}
	if cam.z == 0 {
		cam = camera{c: cam.half, z: 1, half: cam.half}
	}
	pl := s.placingOf(cam, pull)
	s.recordYours(gtx, pull > 0 && pull < 1)
	f := p.frame(k, pl)
	f.Yours, f.YoursSize = s.yours, gtx.Constraints.Max
	vgtx := gtx
	if !p.driving {
		vgtx.Source = s.router.Source()
	}
	p.routed.Reset()
	if f.Title == "" {
		s.drawViewFrom(gtx, vgtx.Source, pl, pull, &p.routed)
	}
	act := user.LayoutDemoBar(gtx, f)
	if pull > 0.98 {
		if a := user.LayoutDemoOverIn(gtx, f, false, s.area); act == ui.DemoNone {
			act = a
		}
	} else if a := user.LayoutDemoCatch(gtx, s.area); a == ui.DemoExit {
		act = a
	}
	s.router.Frame(&p.routed)
	s.apply()
	gtx.Execute(op.InvalidateCmd{})
	return act
}

func (p *Player) frame(k Keyframe, pl placing) ui.DemoFrame {
	s := p.s
	f, err := s.layer(k, pl, Geometry[k.Name])
	switch {
	case err == nil:
		p.drove = false
	case p.driving || p.drove:
	case p.ph == phaseHold && p.leaveAt == 0:
		p.err = err
	}
	f.Mode = p.Mode()
	if p.restAt > 0 {
		lag := p.restAt - p.t
		f.Elapsed = barElapsed(k.Bar, lag)
		if k.Bar.Speed > 1 {
			f.Clock = k.Bar.Clock.Add(-lag * time.Duration(k.Bar.Speed))
		}
	}
	f.Keycap, f.KeycapAge = "", 0
	if p.keycap != "" && p.t >= p.keycapAt && p.t-p.keycapAt < 600*time.Millisecond {
		f.Keycap, f.KeycapAge = p.keycap, p.t-p.keycapAt
	}
	if f.Stop != nil {
		if p.ph != phaseHold || p.t < p.stopAt {
			f.Stop = nil
		} else {
			f.Stop.Age, f.Stop.Left = p.t-p.stopAt, p.stopEnd-p.t
		}
	}
	f.Hand = nil
	p.handShown = false
	if p.handOn && !(k.Title != "" && p.t >= p.phaseAt+TitleHold) {
		h := &ui.DemoHand{At: pl.pointToWindow(f32.Pt(float32(p.hand.x.x), float32(p.hand.y.x)))}
		p.handDrawn, p.handShown = h.At, true
		if p.pressed && p.t-p.pressAt < 400*time.Millisecond {
			h.Press = max(p.t-p.pressAt, time.Millisecond)
		}
		f.Hand = h
	}
	if k.Title != "" {
		f.Title = ""
		if p.t >= p.phaseAt+TitleHold {
			f.Title = k.Title
		}
	}
	f.Setup = k.Setup && p.ph == phaseHold
	p.stopDrawn = f.Stop
	return f
}

func stopAnchor(k Keyframe) scene.Target {
	if k.Stop == nil {
		return scene.Target{}
	}
	return k.Stop.Anchor
}

func (p *Player) Hand() (f32.Point, bool) { return p.handDrawn, p.handShown }

func (p *Player) Area() image.Rectangle { return p.s.area }

func (p *Player) Time() time.Duration { return p.t }

func (p *Player) Leaving() bool { return p.leaving }

func (p *Player) StopShown() (head, line string, ok bool) {
	k := p.ks[p.i]
	if k.Stop == nil || p.ph != phaseHold || p.t < p.stopAt {
		return "", "", false
	}
	return k.Stop.Head, k.Stop.Line, true
}

func barElapsed(b Bar, lag time.Duration) time.Duration {
	e := max(0, b.Elapsed-lag)
	if b.Length > 0 {
		e = min(e, b.Length)
	}
	return e
}
