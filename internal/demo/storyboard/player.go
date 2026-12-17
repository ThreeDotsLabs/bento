package storyboard

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/demo/scene"
	"github.com/ThreeDotsLabs/bento/internal/demo/sound"
	"github.com/ThreeDotsLabs/bento/internal/ui"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const (
	LineEvery   = 110 * time.Millisecond
	HoldInScene = 1200 * time.Millisecond
	RestAfter   = 600 * time.Millisecond
	SceneSeen   = 900 * time.Millisecond
	TitleHold   = 200 * time.Millisecond
	TitleBlack  = 500 * time.Millisecond
	HintAfter   = 4 * time.Second
	EndOutBy    = 8 * time.Second
	StallAfter  = 30 * time.Second
	DimFor      = 200 * time.Millisecond
	camOmega    = 11.0
	handOmega   = 13.0
	pullOmega   = 8.2
	crashOmega  = 22.0
	landIn      = 350 * time.Millisecond
	landStay    = 100 * time.Millisecond
	landOut     = 1000 * time.Millisecond
	landOmega   = 7.0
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
	landUntil                                  time.Duration
	o                                          Options
	ks                                         []Keyframe
	s                                          *show
	i                                          int
	ph                                         phase
	t, phaseAt, restAt                         time.Duration
	marksOf                                    int
	marksAt                                    time.Duration
	ringAt                                     []ringOn
	ringDrawn                                  []float64
	step, typed, began                         int
	stepFrom                                   time.Duration
	after                                      beat
	doneAt, pressAt, movedAt, sigAt            time.Duration
	sig                                        uint64
	pressed                                    bool
	restPt                                     f32.Point
	restFrom                                   time.Duration
	pressNote, keyNote, stepNote               string
	onKey                                      func(chord string)
	onStep                                     func(what string)
	cam                                        struct{ cx, cy, z spring }
	camSet                                     bool
	glide                                      glide
	glideFor                                   time.Duration
	target                                     camera
	rasterZ                                    float64
	hand                                       struct{ x, y spring }
	handOn                                     bool
	pull                                       spring
	stopEnd                                    time.Duration
	keycap                                     string
	keycapAt                                   time.Duration
	keycapOn                                   scene.Target
	keycapShown                                scene.Target
	keycapDrawn                                string
	answered                                   core.ID
	enteredAt, sceneAt                         time.Duration
	calmAt                                     time.Duration
	spans                                      []span
	waitAt                                     time.Duration
	goOn, nexted                               bool
	wentOn                                     time.Duration
	paused, driving, leaving, drove            bool
	out                                        time.Duration
	demoScale                                  float32
	leaveAt                                    time.Duration
	pressing                                   bool
	revealed                                   int
	dt                                         time.Duration
	fhx, fhy                                   spring
	fhOn, fhPressed                            bool
	fhFrom                                     *GreyHand
	fhStill, fhGo, fhArrived, fhPressAt, fhDue time.Duration
	onFilmPress                                func(k Keyframe, tip f32.Point, tab image.Rectangle)
	aimed, reframe                             bool
	pullRest, pullSeen                         bool
	last                                       time.Time
	pace                                       refreshPace
	routed                                     op.Ops
	onPress                                    func(t scene.Target, at, left, right image.Rectangle, tip f32.Point)
	err                                        error
	shots                                      []int
	decided                                    int
	shotZ                                      float32
	handSet, going                             bool
	handDrawn                                  f32.Point
	handShown                                  bool
	faults                                     []Fault
	fl                                         *film
	fz, fx, fy                                 spring
	colourAt                                   time.Duration
	colourRest, colourSeen                     bool
	fheld                                      struct{ z, x, y, hx, hy float64 }
	fheldAt                                    int
	flight                                     struct {
		x, y float64
		set  bool
	}
	fdrift           time.Duration
	firis            bool
	still            bool
	drawn            marksDrawn
	filmFit          float32
	snd              *sound.Scheduler
	st               time.Duration
	entry            sound.Entry
	restHeard        bool
	held             bool
	muted            bool
	opened           bool
	takeOver, relaid bool
	outAt            time.Duration
}

type span struct {
	from, to int
	sc       Scene
	n        int
}

func spansOf(ks []Keyframe) []span {
	var out []span
	for i := 0; i < len(ks); {
		sc, n, _ := SceneOf(ks[i].Name)
		j := i
		for n > 0 && j+1 < len(ks) {
			if _, m, _ := SceneOf(ks[j+1].Name); m != n {
				break
			}
			j++
		}
		out = append(out, span{from: i, to: j, sc: sc, n: n})
		i = j + 1
	}
	return out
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
	o.Size = image.Pt(max(o.Size.X, MinSize.X), max(o.Size.Y, MinSize.Y))
	drawPictures()
	var dev sound.Device = sound.Silent{}
	if !o.Muted {
		dev = o.device()
	}
	p := &Player{o: o, ks: ks, s: newShow(o, user), i: 1, shots: shotsOf(ks), spans: spansOf(ks), decided: -1, marksOf: -1, snd: sound.NewScheduler(dev), muted: o.Muted}
	p.pull = spring{omega: pullOmega, target: 1}
	p.cam.cx.omega, p.cam.cy.omega, p.cam.z.omega = camOmega, camOmega, camOmega
	p.hand.x.omega, p.hand.y.omega = handOmega, handOmega
	p.fhx.omega, p.fhy.omega = handOmega, handOmega
	if err := p.enter(); err != nil {
		p.s.close()
		p.snd.Close()
		return nil, err
	}
	return p, nil
}

func (p *Player) Close() {
	p.leaveFilm()
	p.s.close()
	p.snd.Close()
}

func (p *Player) SetMuted(on bool) {
	p.muted = on
	if !on && p.o.Muted && !p.opened {
		p.opened = true
		p.snd.Resume(p.o.device())
		if p.paused {
			p.snd.Hold(true)
		}
		return
	}
	p.snd.Mute(on)
}

func (p *Player) ringed(k Keyframe) []scene.Target {
	out := append([]scene.Target(nil), k.Rings...)
	for _, t := range k.Terms {
		if len(t.Reads) == 0 {
			continue
		}
		pane, ok := p.s.stage.paneOf(t.Of)
		if !ok {
			continue
		}
		sc := p.s.screens[pane]
		if sc == nil {
			continue
		}
		for _, r := range t.Reads {
			at := slices.IndexFunc(t.Lines, func(l string) bool { return strings.Contains(unstyled(l), r.Call) })
			if at >= 0 && sc.lines > at && sc.lines <= at+3 {
				out = append(out, r.Read...)
			}
		}
	}
	return out
}

func (p *Player) markSeed() uint32 { return 0 }

func (p *Player) markTime() markTime {
	if p.still {
		return markTime{words: 1, rings: 1}
	}
	if p.marksOf != p.i {
		p.marksOf, p.marksAt = p.i, p.t
	}
	mt := markTime{seed: p.markSeed(), words: drawnBy(p.t, p.marksAt)}
	if p.restAt > 0 {
		mt.rings = drawnBy(p.t, p.restAt)
	}
	return mt
}

func (p *Player) ringsOn(ts []scene.Target) []float64 {
	kept := p.ringAt[:0]
	for _, r := range p.ringAt {
		if slices.Contains(ts, r.t) {
			kept = append(kept, r)
		}
	}
	p.ringAt = kept
	p.ringDrawn = p.ringDrawn[:0]
	for _, t := range ts {
		at := slices.IndexFunc(p.ringAt, func(r ringOn) bool { return r.t == t })
		if at < 0 {
			p.ringAt = append(p.ringAt, ringOn{t: t, at: p.t})
			at = len(p.ringAt) - 1
		}
		on := 1.0
		if !p.still {
			on = drawnBy(p.t, p.ringAt[at].at)
		}
		p.ringDrawn = append(p.ringDrawn, on)
	}
	return p.ringDrawn
}

type ringOn struct {
	t  scene.Target
	at time.Duration
}

func (p *Player) soundHint() bool {
	return p.o.Muted && p.muted && !p.opened && p.st < SoundHintFor
}

const SoundHintFor = 12 * time.Second

func (o Options) device() sound.Device {
	switch {
	case o.Sound != nil:
		return o.Sound
	case o.OpenSound != nil:
		if d := o.OpenSound(); d != nil {
			return d
		}
	}
	return sound.Silent{}
}

func (p *Player) Muted() bool { return p.muted }

func (p *Player) SoundCalls() []string { return p.snd.TakeCalls() }

func (p *Player) hold(on bool) {
	if p.held != on {
		p.held = on
		p.snd.Hold(on)
	}
}

func (p *Player) span() (span, int) {
	for n, sp := range p.spans {
		if p.i >= sp.from && p.i <= sp.to {
			return sp, n
		}
	}
	return span{from: p.i, to: p.i}, -1
}

func (p *Player) Scene() (Scene, int) {
	sp, _ := p.span()
	return sp.sc, sp.n
}

func (p *Player) Waiting() bool {
	if p.ks[p.i].End {
		return false
	}
	sp, _ := p.span()
	return sp.n > 0 && p.i == sp.to && p.ph == phaseHold && p.restAt > 0 && p.t >= p.restAt && !p.leaving && !p.goOn
}

func (p *Player) RingsDrawn() []image.Rectangle { return p.drawn.played }

func (p *Player) MarksDrawn() ([]image.Rectangle, image.Rectangle) {
	return p.drawn.marks, p.drawn.subject
}

func (p *Player) FilmFit() float32 { return p.filmFit }

func (p *Player) Steps() int { return len(p.ks) }

func (p *Player) Keyframe() (int, Keyframe) { return p.i, p.ks[p.i] }

func (p *Player) Err() error { return p.err }

func (p *Player) Done() bool { return p.i == len(p.ks)-1 && p.ph == phaseHold }

func (p *Player) AtRest() bool {
	if p.i == 1 {
		return p.pullRest
	}
	if k := p.ks[p.i]; k.Out {
		return p.colourRest
	}
	if p.ks[p.i].End {
		return p.ph == phaseHold && !p.leaving
	}
	if p.ph == phaseTitle {
		return p.restAt > 0 && p.t >= p.restAt
	}
	if p.Waiting() && !p.still {
		return p.restAt > 0 && p.t >= p.restAt+DimFor
	}
	return p.ph == phaseHold && p.restAt > 0 && p.t >= p.restAt
}

func (p *Player) Leave() {
	if !p.leaving {
		p.leaving, p.out = true, 0
		p.snd.Leave()
	}
}

const (
	LeaveFor   = 450 * time.Millisecond
	LeaveStill = 120 * time.Millisecond
)

func (p *Player) leaveFor() time.Duration {
	if p.still {
		return LeaveStill
	}
	return LeaveFor
}

func (p *Player) Gone() bool { return p.leaving && p.out >= p.leaveFor() }

func (p *Player) DemoScale() float32 { return p.demoScale }

func (p *Player) Pause() {
	p.paused = true
	p.hold(true)
}

func (p *Player) GoOn() {
	if p.driving {
		p.driving, p.drove = false, true
		_ = p.s.enter(p.ks[p.i])
	}
	p.paused = false
	p.hold(false)
}

func (p *Player) TakeOver() { p.takeOver = true }

func (p *Player) takeOverNow() {
	if p.ph == phaseTitle {
		p.next()
	}
	if p.ks[p.i].Film() {
		j := p.i
		for j < len(p.ks)-1 && p.ks[j].Film() {
			j++
		}
		p.i = j
		p.entry = sound.Cut
		if err := p.enter(); err != nil {
			p.err = err
		}
	}
	p.driving, p.paused = true, true
	p.hold(false)
}

func (p *Player) Next() {
	if p.leaving || p.err != nil {
		return
	}
	if p.paused {
		p.GoOn()
		return
	}
	if p.ks[p.i].End {
		p.nexted = true
		p.Leave()
		return
	}
	sp, _ := p.span()
	switch {
	case p.i <= 1:
	case sp.n == 0:
		if p.i+1 < len(p.ks) {
			p.jump(p.i + 1)
		}
	case p.goOn:
	case p.Waiting():
		p.nexted = true
		if p.i == len(p.ks)-1 {
			p.Leave()
			return
		}
		p.goOn, p.wentOn = true, p.t
	default:
		p.nexted = true
		p.toRest(sp.to)
	}
}

func (p *Player) Back() {
	if p.leaving || p.err != nil || p.i <= 1 {
		return
	}
	p.paused = false
	p.hold(false)
	if p.ks[p.i].End {
		p.entry = sound.Back
		p.toRest(p.i - 1)
		return
	}
	sp, n := p.span()
	if sp.n == 0 {
		j := p.i - 1
		if !p.ks[j].Film() {
			j = p.i
		}
		p.entry = sound.Cut
		p.jump(j)
		return
	}
	if n <= 0 {
		return
	}
	prev := p.spans[n-1]
	p.entry = sound.Back
	if prev.n == 0 {
		if prev.to <= 1 {
			p.toRest(sp.to)
			return
		}
		p.entry = sound.Cut
		p.jump(prev.to)
		return
	}
	p.toRest(prev.to)
}

func (p *Player) jump(j int) {
	p.i, p.leaveAt, p.goOn, p.pressing = j, 0, false, false
	p.s.freshView()
	if err := p.enter(); err != nil {
		p.err = err
	}
}

func (p *Player) toRest(j int) {
	p.i, p.leaveAt, p.goOn, p.pressing = j, 0, false, false
	k := p.ks[j]
	p.s.freshView()
	if err := p.enter(); err != nil {
		p.err = err
		return
	}
	if k.Film() {
		return
	}
	if err := p.s.rest(k); err != nil {
		p.err = err
		return
	}
	p.camSet, p.decided = false, -1
	p.cam.cx.omega, p.cam.cy.omega, p.cam.z.omega = camOmega, camOmega, camOmega
	if cam, _, err := placeCamera(k.Camera.withAlso(p.s.anchor), k.Spec.Read, p.s.anchor, p.s.area.Size(), p.o.Scale); err == nil {
		if need, ok := p.restRoom(k); ok {
			cam = withRoom(cam, need, p.s.area.Size())
		}
		p.setTarget(cam)
		p.decided, p.shotZ = p.shots[j], cam.z
	} else {
		p.aim(k)
	}
	p.reframe = true
	p.handOn = false
	if k.Hand.Shown {
		if at, err := p.s.handOf(k); err == nil {
			p.hand.x.x, p.hand.y.x, p.hand.x.target, p.hand.y.target = float64(at.X), float64(at.Y), float64(at.X), float64(at.Y)
			p.hand.x.v, p.hand.y.v = 0, 0
			p.handOn = true
		}
	}
	p.ph, p.phaseAt, p.restAt = phaseHold, p.t, p.t
	p.stopEnd = p.t + HoldInScene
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

func (p *Player) rasterZoom() float32 {
	z := p.cam.z
	want := max(z.x, z.target)
	if p.glide.on || abs64(z.x-z.target) > 1e-3 || abs64(z.v) > 1e-3 {
		p.rasterZ = max(p.rasterZ, want)
	} else {
		p.rasterZ = want
	}
	return float32(p.rasterZ)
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
		switch {
		case sc.lines < 0:
			sc.lines = on
		case sc.lines > len(t.Lines):
			sc.lines = len(t.Lines)
		}
		sc.lines = max(sc.lines, on)
		if sc.typed < 0 || sc.typed > len([]rune(t.Input)) {
			sc.typed = 0
		}
		sc.lineAt = p.t
	}
	p.ph, p.phaseAt, p.restAt, p.enteredAt, p.calmAt = phaseEnter, p.t, 0, p.t, p.t
	if sp, _ := p.span(); p.i == sp.from {
		p.sceneAt = p.t
	}
	p.step, p.typed, p.pressed, p.going, p.handSet, p.reframe = 0, 0, false, false, false, false
	p.landUntil, p.waitAt, p.goOn = 0, 0, false
	p.glide.on = false
	p.stopEnd, p.outAt = 0, 0
	p.after, p.began = beatNone, -1
	p.snd.Enter(k.Sound, p.entry)
	p.entry, p.restHeard = sound.Played, false
	if k.Title != "" {
		p.ph = phaseTitle
	}
	if k.Film() {
		return p.enterFilm(k)
	}
	p.leaveFilm()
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
				to, _ := p.s.pad.PressPoint(h.Target, 0, p.s.pad.inset(), p.s.handFits)
				if !p.pressing {
					p.pressing, p.going = true, false
				}
				if d := p.s.laid.pointToWindow(p.handPoint()).Sub(to); !p.handOn || d.X*d.X+d.Y*d.Y > 4 {
					if !p.handTo(k, p.s.laid.pointToView(to)) {
						return
					}
				}
				if !p.rested() || p.goOn && p.t-p.wentOn < BeforePress {
					return
				}
				p.pressing = false
				p.notePress(h.Target, a)
				p.s.pad.Click(p.s.laid.pointToWindow(p.handPoint()), pointer.ButtonPrimary, 0)
				p.s.pad.Leave()
				p.handOn = false
				p.leaveAt = p.t
				p.clicked()
				return
			}
		}
	}
	if k.Bar.Keycap != "" && p.i+1 < len(p.ks) && p.ks[p.i+1].Title == "" && p.leaveAt == 0 {
		if c, err := ParseChord(k.Bar.Keycap); err == nil {
			p.s.pad.Press(c)
			p.noteKeyed(k.Bar.Keycap)
			p.keycap, p.keycapAt, p.keycapOn = k.Bar.Keycap, p.t, k.Bar.KeycapUnder
			p.leaveAt = p.t
			p.keyed()
			p.answered = ""
			if _, _, rest := SceneOf(p.ks[p.i+1].Name); rest {
				if card, ok := p.s.state.CardOf(p.s.state.InFront()); ok && card.IsShip() {
					p.answered = p.s.state.InFront()
				}
			}
			return
		}
	}
	if p.leaveAt > 0 {
		if !p.beatOver() {
			return
		}
		p.noteStep("leave")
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
	if p.err != nil || p.paused || p.leaving {
		return
	}
	p.t += dt
	k := p.ks[p.i]
	if p.Waiting() {
		p.calmAt = p.t
	} else if p.t-p.calmAt > StallAfter {
		p.err = fmt.Errorf("keyframe %s stood %v without coming to rest", k.Name, StallAfter)
		return
	}
	if k.Film() {
		p.advanceFilm(k)
		return
	}
	if p.relaid {
		return
	}
	p.noteRest()
	if p.landUntil > 0 && p.t >= p.landUntil {
		p.landUntil = 0
		p.cam.cx.omega, p.cam.cy.omega, p.cam.z.omega = landOmega, landOmega, landOmega
		p.glideFor = landOut
		p.aim(k)
		p.glideFor = 0
	}
	switch p.ph {
	case phaseEnter:
		if p.t-p.phaseAt >= 32*time.Millisecond {
			if len(k.Camera.Land) > 0 {
				p.landUntil = p.t + landIn + landStay
			}
			p.aim(k)
			p.ph, p.phaseAt = phaseReveal, p.t
		}
	case phaseReveal:
		if p.reveal(k) {
			p.ph, p.phaseAt = phaseSteps, p.t
			p.after, p.stepFrom, p.began = beatNone, p.t, -1
		}
	case phaseSteps:
		if p.doSteps(k) {
			p.aim(k)
			p.ph, p.phaseAt, p.aimed = phaseSettle, p.t, false
			p.noteStep("settle")
		}
	case phaseSettle:
		if p.settled(k) && p.t-p.phaseAt >= 300*time.Millisecond {
			p.ph, p.phaseAt = phaseHold, p.t
			p.restAt = p.t + RestAfter
			if sp, _ := p.span(); sp.n > 0 && p.i == sp.to {
				p.restAt = max(p.restAt, p.sceneAt+max(SceneSeen, k.Seen))
			}
			if k.Bar.Keycap != "" {
				p.keycap, p.keycapAt, p.keycapOn = k.Bar.Keycap, p.restAt-200*time.Millisecond, k.Bar.KeycapUnder
			}
			p.stopEnd = max(p.t+max(HoldInScene, RestAfter), p.enteredAt+k.Least)
			if p.i == 1 {
				p.stopEnd = p.t
			}
		}
	case phaseHold:
		if p.pressing {
			p.next()
			return
		}
		if p.leaveAt > 0 {
			p.next()
			return
		}
		if p.reframe && p.t-p.enteredAt >= shotLaid {
			p.reframe, p.camSet, p.decided = false, false, -1
			p.aim(k)
		}
		if k.End {
			p.endOut()
			return
		}
		if sp, _ := p.span(); sp.n > 0 && p.i == sp.to {
			if p.waitAt == 0 && p.t >= p.restAt {
				p.waitAt = p.t
			}
			if p.goOn {
				p.next()
			}
			return
		}
		if p.i > 1 && p.t >= p.stopEnd {
			p.next()
		}
	case phaseTitle:
		if p.restAt == 0 {
			p.restAt = p.phaseAt + TitleHold + TitleBlack/2
		}
		if p.t >= p.phaseAt+TitleHold && p.cam.z.x != 1 {
			p.cam.cx.x, p.cam.cy.x, p.cam.z.x = float64(p.s.area.Dx())/2, float64(p.s.area.Dy())/2, 1
			p.cam.cx.v, p.cam.cy.v, p.cam.z.v = 0, 0, 0
			p.cam.cx.target, p.cam.cy.target, p.cam.z.target = p.cam.cx.x, p.cam.cy.x, 1
		}
		if p.t >= p.phaseAt+max(TitleHold+TitleBlack, k.Least) {
			p.next()
			p.cam.cx.x, p.cam.cy.x, p.cam.z.x = float64(p.s.area.Dx())/2, float64(p.s.area.Dy())/2, 1
			p.cam.cx.v, p.cam.cy.v, p.cam.z.v = 0, 0, 0
			p.handOn = false
			p.cam.cx.omega, p.cam.cy.omega, p.cam.z.omega = crashOmega, crashOmega, crashOmega
		}
	}
}

func (p *Player) EndOut() bool { return p.ks[p.i].End && p.outAt > 0 }

func (p *Player) endOut() {
	if p.outAt > 0 || p.leaving {
		return
	}
	at, ok := p.snd.EndingHeard()
	if ok && p.st >= at || p.t-p.enteredAt >= EndOutBy {
		p.outAt = p.t
		p.leaving, p.out = true, 0
		p.snd.LeaveWithEnding()
	}
}

func (p *Player) aim(k Keyframe) {
	size := p.s.area.Size()
	if len(k.Camera.Land) > 0 && p.t < p.landUntil {
		if cam, err := landCamera(p.present(k.Camera.Land), p.s.anchor, size, p.o.Scale); err == nil {
			if !p.glide.on || !p.glide.to(cam) {
				p.glideFor = landIn
				p.setTarget(cam)
				p.glideFor = 0
			}
		}
		return
	}
	c := k.Camera
	whole := true
	if len(c.Also) > 0 {
		n := len(c.Context)
		c = c.withAlso(p.s.anchor)
		if n == 0 && len(c.Context) == 0 {
			return
		}
	}
	if len(c.Context) > 0 {
		n := len(c.Context)
		if c.Context = p.present(c.Context); len(c.Context) == 0 {
			return
		}
		whole = len(c.Context) == n
	}
	cam, fit, err := placeCamera(c, k.Spec.Read, p.s.anchor, size, p.o.Scale)
	if err != nil {
		return
	}
	if shot := p.shots[p.i]; p.decided != shot && p.t-p.enteredAt < shotLaid {
		return
	} else if p.decided != shot && !whole {
	} else if p.decided != shot {
		p.decided = shot
		if p.camSet && p.target.near(cam) {
			cam = p.target
		}
		p.shotZ = cam.z
	} else if !fit.Empty() {
		cam = leftEdge(cameraOn(fit.Inset(-int(16*p.o.Scale)), p.shotZ, size), c.Left, p.s.anchor, size)
		if !fit.Intersect(image.Rectangle{Max: size}).In(cam.seen().Inset(-2)) {
			p.fault(RuleContextCut, "at ×%.2f the frame shows %v of the view, the context is %v", p.shotZ, cam.seen(), fit)
		}
	}
	if p.handOn && !k.Hand.Shown && len(k.UI) == 0 {
		p.handOn = false
	}
	if p.handOn {
		if held, ok := cam.holding(p.handRoom(p.handAt(), p.handAt()), size); ok {
			cam = held
		} else {
			p.handOn = false
		}
	}
	if need, ok := p.restRoom(k); ok {
		cam = withRoom(cam, need, size)
	}
	p.setTarget(cam)
}

func (p *Player) restRoom(k Keyframe) (image.Rectangle, bool) {
	if !outlinedRest(k) {
		return image.Rectangle{}, false
	}
	return p.s.roomOf(k)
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
	for _, t := range p.present(append(append([]scene.Target{}, k.Camera.Context...), k.Camera.Also...)) {
		a, _ := p.s.anchor(t)
		u = u.Union(a)
	}
	return u
}

func (p *Player) setTarget(cam camera) {
	p.target = cam
	p.cam.cx.target, p.cam.cy.target, p.cam.z.target = float64(cam.c.X), float64(cam.c.Y), float64(cam.z)
	p.glide.on = false
	if p.glideFor > 0 && p.camSet {
		p.glide = glideFrom(&p.cam.cx, &p.cam.cy, &p.cam.z, p.t, p.glideFor)
	}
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
	}
	p.hand.x.target, p.hand.y.target = float64(to.X), float64(to.Y)
	if !p.hand.x.near(1.5) || !p.hand.y.near(1.5) {
		return false
	}
	p.going = false
	return true
}

func (p *Player) reveal(k Keyframe) bool {
	done := true
	for _, t := range k.Terms {
		pane, _ := p.s.stage.paneOf(t.Of)
		sc := p.s.screens[pane]
		if sc.lines < len(t.Lines) {
			done = false
			every := LineEvery
			if t.Every > 0 {
				every = t.Every
			}
			if p.t-sc.lineAt >= every {
				sc.lines++
				if t.Every > 0 {
					for sc.lines < len(t.Lines) && strings.TrimSpace(unstyled(t.Lines[sc.lines])) == "" {
						sc.lines++
					}
				}
				sc.lineAt = p.t
			}
			continue
		}
		in := []rune(t.Input)
		if sc.typed < len(in) {
			done = false
			sc.typed = max(1, min(len(in), int(math.Ceil((p.t-p.phaseAt).Seconds()*scene.TypeRate))))
		}
	}
	return done
}

func (p *Player) doSteps(k Keyframe) bool {
	for p.step < len(k.UI) {
		if !p.beatOver() {
			return false
		}
		if p.began != p.step {
			p.began, p.stepFrom = p.step, p.t
			p.noteStep(itoa(p.step))
		}
		st := k.UI[p.step]
		switch st := st.(type) {
		case scene.Wait:
			if p.t-p.stepFrom < st.For {
				return false
			}
			p.stepped()
		case scene.Reveal:
			if p.revealed < revealNotches && p.s.pad.reveal(st) {
				p.revealed++
				return false
			}
			p.revealed = 0
			p.stepped()
		case scene.Click, scene.Hover:
			var t scene.Target
			x := float32(0)
			if c, ok := st.(scene.Click); ok {
				t, x = c.Target, c.X
			} else {
				t = st.(scene.Hover).Target
			}
			at, ok := p.s.pad.PressPoint(t, x, p.s.pad.inset(), p.s.handFits)
			if !ok {
				if p.t-p.stepFrom > 2*time.Second {
					p.err = fmt.Errorf("keyframe %s: %s never came on screen; on screen: %v", k.Name, t, p.s.pad.Labels())
				}
				return false
			}
			if !p.handTo(k, p.s.laid.pointToView(at)) {
				return false
			}
			c, click := st.(scene.Click)
			if !click {
				p.stepped()
				break
			}
			if !p.rested() {
				return false
			}
			if a, ok := p.s.pad.Anchor(c.Target); ok {
				p.notePress(c.Target, a)
			}
			if err := act(p.s.pad, st, p.s.laid); err != nil {
				p.err = err
				return false
			}
			p.pressed = true
			p.clicked()
		case scene.Type:
			text := []rune(st.Text)
			n := min(len(text), int((p.t-p.stepFrom).Seconds()*scene.TypeRate))
			if p.typed < n {
				p.s.pad.Type(string(text[p.typed:n]))
				p.typed = n
			}
			if p.typed < len([]rune(st.Text)) {
				return false
			}
			p.stepped()
		case scene.Key:
			if err := act(p.s.pad, st, p.s.laid); err != nil {
				p.err = err
				return false
			}
			c, _ := chordOf(st)
			p.noteKeyed(c.String())
			p.keycap, p.keycapAt, p.keycapOn = c.String(), p.t, scene.Target{}
			p.keyed()
		default:
			if err := act(p.s.pad, st, p.s.laid); err != nil {
				p.err = err
				return false
			}
			p.stepped()
		}
		p.step++
		p.typed = 0
		return false
	}
	return p.beatOver()
}

func (p *Player) settled(k Keyframe) bool {
	if p.landUntil > 0 {
		return false
	}
	for _, t := range []scene.Target{k.Hand.On, k.Bar.KeycapUnder} {
		if _, ok := p.s.anchor(t); t != (scene.Target{}) && !ok {
			if p.t-p.phaseAt > 5*time.Second {
				p.err = fmt.Errorf("keyframe %s: %s never came on screen; on screen: %v", k.Name, t, p.s.pad.Labels())
			}
			return false
		}
	}
	if !p.aimed && p.t-p.enteredAt < shotLaid {
		return false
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

var MinSize = image.Pt(1280, 800)

func (p *Player) Layout(gtx layout.Context, user *ui.UI) ui.DemoAction {
	p.pressNote, p.keyNote, p.stepNote = "", "", ""
	need := image.Pt(int(float32(p.o.Size.X)*gtx.Metric.PxPerDp), int(float32(p.o.Size.Y)*gtx.Metric.PxPerDp))
	if p.leaving {
		p.layoutLeaving(gtx, user, need)
		return ui.DemoNone
	}
	p.demoScale = 1
	win := gtx.Constraints.Max
	if abs(win.X-need.X) <= 2 && abs(win.Y-need.Y) <= 2 && gtx.Metric.PxPerDp == p.o.Scale {
		return p.layoutAt(gtx, user)
	}
	scale := gtx.Metric.PxPerDp
	size := image.Pt(max(int(float32(win.X)/scale), MinSize.X), max(int(float32(win.Y)/scale), MinSize.Y))
	if size != p.o.Size || scale != p.o.Scale {
		p.resize(size, scale)
		need = image.Pt(int(float32(size.X)*scale), int(float32(size.Y)*scale))
		if abs(win.X-need.X) <= 2 && abs(win.Y-need.Y) <= 2 {
			return p.layoutAt(gtx, user)
		}
	}
	paint.FillShape(gtx.Ops, color.NRGBA{A: 255}, clip.Rect{Max: win}.Op())
	fit := min(float32(win.X)/float32(need.X), float32(win.Y)/float32(need.Y))
	at := f32.Pt((float32(win.X)-float32(need.X)*fit)/2, (float32(win.Y)-float32(need.Y)*fit)/2)
	defer op.Affine(f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(fit, fit)).Offset(at)).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(need)
	return p.layoutAt(gtx, user)
}

func (p *Player) resize(size image.Point, scale float32) {
	was := p.s.area.Size()
	p.o.Size, p.o.Scale = size, scale
	p.s.sized(p.o)
	now := p.s.area.Size()
	rx, ry := 1.0, 1.0
	if was.X > 0 && was.Y > 0 {
		rx, ry = float64(now.X)/float64(was.X), float64(now.Y)/float64(was.Y)
	}
	p.hand.x.x, p.hand.x.target, p.hand.x.v = p.hand.x.x*rx, p.hand.x.target*rx, p.hand.x.v*rx
	p.hand.y.x, p.hand.y.target, p.hand.y.v = p.hand.y.x*ry, p.hand.y.target*ry, p.hand.y.v*ry
	in := p.inView(f32.Pt(float32(p.hand.x.x), float32(p.hand.y.x)))
	p.hand.x.x, p.hand.y.x = float64(in.X), float64(in.Y)
	p.going, p.relaid = false, true
	half := f32.Pt(float32(p.s.area.Dx())/2, float32(p.s.area.Dy())/2)
	p.decided, p.shotZ = -1, 1
	p.target = camera{c: half, z: 1, half: half}
	p.camSet = false
	p.cam.cx.x, p.cam.cy.x, p.cam.z.x = float64(half.X), float64(half.Y), 1
	p.cam.cx.v, p.cam.cy.v, p.cam.z.v = 0, 0, 0
	p.cam.cx.target, p.cam.cy.target, p.cam.z.target = p.cam.cx.x, p.cam.cy.x, 1
}

func (p *Player) layoutAt(gtx layout.Context, user *ui.UI) ui.DemoAction {
	dt := time.Duration(0)
	if !p.last.IsZero() {
		dt = p.pace.step(gtx.Now.Sub(p.last))
	}
	p.last = gtx.Now
	p.dt = dt
	p.still = user.ReduceMotion()
	if p.takeOver {
		p.takeOver = false
		p.takeOverNow()
	}
	p.soundOn(dt)
	p.s.view.SetWindowFocused(true)
	p.advance(dt)
	p.heard()
	s := p.s
	s.now = s.now.Add(dt)
	d := dt.Seconds()
	p.pull.step(d)
	if p.pull.target == 1 && p.pull.near(0.005) {
		p.pull.rest()
	}
	if p.fl != nil && !p.leaving {
		p.fz.step(d)
		p.fx.step(d)
		p.fy.step(d)
		_ = s.write(p.t)
		for _, sc := range p.fl.screens {
			sc.clock = p.t
			_ = sc.write()
		}
		p.fl.at, p.fl.clock = p.t-p.phaseAt, p.t
		p.fl.soundOff, p.fl.soundHint = p.muted, p.soundHint()
		return p.layoutFilm(gtx, user, p.ks[p.i])
	}
	if p.ph != phaseEnter {
		if p.glide.on {
			p.glide.at(p.t, &p.cam.cx, &p.cam.cy, &p.cam.z)
		} else {
			p.cam.cx.step(d)
			p.cam.cy.step(d)
			p.cam.z.step(d)
		}
		p.hand.x.step(d)
		p.hand.y.step(d)
	}
	p.pullRest = p.i == 1 && !p.leaving && !p.pullSeen && p.pull.x >= 0.4
	p.pullSeen = p.pullSeen || p.pullRest
	if p.i == 1 && p.pull.near(0.005) && p.ph == phaseHold && p.t >= p.stopEnd {
		p.next()
	}
	_ = s.write(p.t)
	k := p.ks[p.i]
	pull := p.pull.x
	if p.pullRest {
		pull = float64(k.Pull)
	}
	cam := camera{c: f32.Pt(float32(p.cam.cx.x), float32(p.cam.cy.x)), z: float32(p.cam.z.x), half: f32.Pt(float32(s.area.Dx())/2, float32(s.area.Dy())/2)}
	if cam.z == 0 {
		cam = camera{c: cam.half, z: 1, half: cam.half}
	}
	cam.raster = p.rasterZoom()
	pl := s.placingOf(cam, pull)
	s.recordYours(gtx, pull > 0 && pull < 1)
	look := k.Look
	look.Focus = p.dim() > 0
	s.view.SetPresentation(look)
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
	p.relaid = false
	s.pad.Frame(&p.routed)
	if p.keycapShown != (scene.Target{}) {
		if a, ok := s.anchor(p.keycapShown); ok {
			f.KeycapUnder = pl.toWindow(a)
		} else {
			f.Keycap, p.keycapShown = "", scene.Target{}
		}
	}
	p.keycapDrawn = f.Keycap
	barAt := op.Record(gtx.Ops)
	act := user.LayoutDemoBar(gtx, f)
	bar := barAt.Stop()
	p.drawn = marksDrawn{}
	if f.Title == "" && p.ph == phaseHold && pull > 0.98 {
		p.drawn = s.drawMarks(gtx, k, pl, p.dim(), p.markTime())
	} else {
		p.marksOf = -1
	}
	if f.Title == "" && pull > 0.98 {
		ts := p.ringed(k)
		p.drawn.played = s.drawRings(gtx, pl, ts, p.ringsOn(ts), p.markSeed())
	} else {
		p.ringAt = p.ringAt[:0]
	}
	if pull > 0.98 {
		if c, ok := p.caption(); ok && f.Title == "" {
			if a := user.LayoutDemoBand(gtx, s.band, c, f.Mode, p.still); a != ui.DemoNone {
				act = a
			}
		}
		if a := user.LayoutDemoOverIn(gtx, f, p.still, s.area); act == ui.DemoNone {
			act = a
		}
		op.Defer(gtx.Ops, bar)
		if f.Title != "" && k.GreyBar {
			m := op.Record(gtx.Ops)
			exit, snd := greyDemoBar(gtx, p.o.Theme, gtx.Constraints.Max, p.muted, p.soundHint())
			op.Defer(gtx.Ops, m.Stop())
			m = op.Record(gtx.Ops)
			if a := user.LayoutDemoGreyBar(gtx, exit, snd); a != ui.DemoNone {
				act = a
			}
			op.Defer(gtx.Ops, m.Stop())
		}
	} else {
		bar.Add(gtx.Ops)
		if a := user.LayoutDemoCatch(gtx, s.area); a == ui.DemoExit {
			act = a
		}
	}
	if p.handShown {
		s.pad.Move(p.handDrawn)
	}
	s.apply()
	gtx.Execute(op.InvalidateCmd{})
	return act
}

func (p *Player) soundOn(dt time.Duration) {
	if !p.paused || p.driving {
		p.st += dt
	}
	p.snd.Advance(p.st)
}

func (p *Player) heard() {
	if !p.restHeard && p.ph == phaseHold && p.restAt > 0 && p.t >= p.restAt {
		p.restHeard = true
		p.snd.Rest()
	}
}

func (p *Player) frame(k Keyframe, pl placing) ui.DemoFrame {
	s := p.s
	f, err := s.layer(k, pl)
	switch {
	case err == nil:
		p.drove = false
	case p.driving || p.drove:
	case p.ph == phaseHold && p.leaveAt == 0:
		p.err = err
	}
	f.Mode = p.Mode()
	f.SoundOff, f.SoundHint = p.muted, p.soundHint()
	f.Keycap, f.KeycapAge, f.KeycapUnder = "", 0, image.Rectangle{}
	p.keycapShown = scene.Target{}
	if p.keycap != "" && p.t >= p.keycapAt && p.t-p.keycapAt < 600*time.Millisecond {
		f.Keycap, f.KeycapAge = p.keycap, p.t-p.keycapAt
		if p.keycapOn != (scene.Target{}) {
			if a, ok := s.anchor(p.keycapOn); ok {
				f.KeycapUnder, f.KeycapAbove, p.keycapShown = pl.toWindow(a), k.Bar.Above, p.keycapOn
			} else {
				f.Keycap = ""
			}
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
	return f
}

func (p *Player) caption() (ui.DemoCaption, bool) {
	if p.ks[p.i].End {
		return captionOf(Scenes[len(Scenes)-1], len(Scenes), true), true
	}
	sp, _ := p.span()
	if sp.n == 0 {
		return ui.DemoCaption{}, false
	}
	c := captionOf(sp.sc, sp.n, !p.Waiting())
	c.NextIn = p.dim()
	if p.Waiting() && !p.nexted && p.waitAt > 0 && p.t-p.waitAt >= HintAfter {
		c.Hint, c.HintAge = true, p.t-p.waitAt-HintAfter
	}
	return c, true
}

func captionOf(sc Scene, n int, playing bool) ui.DemoCaption {
	c := ui.DemoCaption{N: n, Of: len(Scenes), Head: sc.Head, Line: sc.Line, Playing: playing}
	if !playing {
		c.NextIn = 1
	}
	return c
}

func (p *Player) dim() float32 {
	sp, _ := p.span()
	if sp.n == 0 || p.i != sp.to || p.ph != phaseHold || p.leaving || p.restAt == 0 || p.t < p.restAt {
		return 0
	}
	if p.still {
		if p.goOn {
			return 0
		}
		return 1
	}
	in := smooth(clamp01(float64(p.t-p.restAt) / float64(DimFor)))
	if p.goOn {
		in *= 1 - smooth(clamp01(float64(p.t-p.wentOn)/float64(DimFor)))
	}
	return float32(in)
}

func (p *Player) Hint() bool {
	c, ok := p.caption()
	return ok && c.Hint
}

const shotLaid = 150 * time.Millisecond

const pressInset = 4

func (p *Player) handPoint() f32.Point {
	return f32.Pt(float32(p.hand.x.x), float32(p.hand.y.x))
}

func (p *Player) notePress(t scene.Target, a image.Rectangle) {
	p.notePressed(t.String())
	if p.onPress == nil {
		return
	}
	left, right := p.s.pad.Blanks(t, p.s.pad.inset())
	p.onPress(t, a, left, right, p.s.laid.pointToWindow(p.handPoint()))
}

func (p *Player) Hand() (f32.Point, bool) { return p.handDrawn, p.handShown }

func (p *Player) Area() image.Rectangle { return p.s.area }

func (p *Player) Time() time.Duration { return p.t }

func (p *Player) Leaving() bool { return p.leaving }

func (p *Player) Band() image.Rectangle { return p.s.band }

func (p *Player) layoutLeaving(gtx layout.Context, user *ui.UI, need image.Point) {
	dt := time.Duration(0)
	if !p.last.IsZero() {
		dt = p.pace.step(gtx.Now.Sub(p.last))
	}
	p.last = gtx.Now
	p.dt = dt
	p.still = user.ReduceMotion()
	p.out += dt
	u := clamp01(float64(p.out) / float64(p.leaveFor()))
	e := smooth(u)
	win := gtx.Constraints.Max
	s := p.s
	paint.FillShape(gtx.Ops, theme.Bg, clip.Rect{Max: win}.Op())
	s.recordYours(gtx, true)
	ys, yat := 1.0, f32.Point{}
	if !p.still {
		ys = leaveSmall + (1-leaveSmall)*e
		yat = f32.Pt(float32(float64(win.X)*0.04*(1-e)), float32((float64(win.Y)-float64(win.Y)*ys)/2))
	}
	t := op.Affine(f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(float32(ys), float32(ys))).Offset(yat)).Push(gtx.Ops)
	s.yours.Add(gtx.Ops)
	t.Pop()
	m := op.Record(gtx.Ops)
	dgtx := gtx
	dgtx.Constraints = layout.Exact(need)
	p.drawStanding(dgtx, user)
	demo := m.Stop()
	fit := min(float32(win.X)/float32(need.X), float32(win.Y)/float32(need.Y))
	ds := float32(1)
	if !p.still {
		ds = float32(1 - (1-leaveSmall)*e)
	}
	w, h := float32(need.X)*fit*ds, float32(need.Y)*fit*ds
	x := (float32(win.X)-float32(need.X)*fit)/2 + (float32(win.X)*0.54-(float32(win.X)-float32(need.X)*fit)/2)*float32(1-ds)/float32(1-leaveSmall)
	y := (float32(win.Y) - h) / 2
	if p.still {
		x = (float32(win.X) - w) / 2
	}
	p.demoScale = ds
	tr := op.Affine(f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(fit*ds, fit*ds)).Offset(f32.Pt(x, y))).Push(gtx.Ops)
	o := paint.PushOpacity(gtx.Ops, float32(1-e))
	demo.Add(gtx.Ops)
	o.Pop()
	tr.Pop()
	gtx.Execute(op.InvalidateCmd{})
}

const leaveSmall = 0.42

func (p *Player) drawStanding(gtx layout.Context, user *ui.UI) {
	k := p.ks[p.i]
	if f := p.fl; f != nil && k.Film() {
		win := gtx.Constraints.Max
		paint.FillShape(gtx.Ops, color.NRGBA{A: 255}, clip.Rect{Max: win}.Op())
		fit := min(float32(win.X)/float32(f.px.X), float32(win.Y)/float32(f.px.Y))
		at := f32.Pt((float32(win.X)-float32(f.px.X)*fit)/2, (float32(win.Y)-float32(f.px.Y)*fit)/2)
		defer op.Affine(f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(fit, fit)).Offset(at)).Push(gtx.Ops).Pop()
		fgtx := gtx
		fgtx.Constraints = layout.Exact(f.px)
		if k.Opening {
			f.opening(fgtx)
		} else {
			f.draw(fgtx, nil)
		}
		return
	}
	s := p.s
	cam := camera{c: f32.Pt(float32(p.cam.cx.x), float32(p.cam.cy.x)), z: float32(p.cam.z.x), half: f32.Pt(float32(s.area.Dx())/2, float32(s.area.Dy())/2)}
	if cam.z == 0 {
		cam = camera{c: cam.half, z: 1, half: cam.half}
	}
	pull := 0.0
	if p.i == 1 {
		pull = p.pull.x
	}
	s.drawViewFrom(gtx, input.Source{}, s.placingOf(cam, pull), pull, nil)
	f, _ := s.layer(k, s.placingOf(cam, pull))
	f.Hand, f.Keycap, f.SoundOff, f.SoundHint = nil, "", p.muted, p.soundHint()
	user.LayoutDemoBar(gtx, f)
}

func (p *Player) Screens() map[string]string {
	out := map[string]string{}
	if p.fl != nil && p.ks[p.i].Film() {
		for i, sc := range p.fl.screens {
			out[fmt.Sprintf("grey:%d", i)] = sc.sess.Text(false)
		}
		return out
	}
	for of, sc := range p.s.byOf {
		out[of] = sc.sess.Text(false)
	}
	return out
}
