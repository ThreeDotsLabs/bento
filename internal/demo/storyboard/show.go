package storyboard

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/demo/scene"
	"github.com/ThreeDotsLabs/bento/internal/ui"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type show struct {
	o          Options
	px         image.Point
	area, band image.Rectangle
	metric     unit.Metric
	user       *ui.UI
	view       *ui.UI
	state      *core.State
	stage      *Stage
	sink       *ui.Sink
	screens    map[core.ID]*screen
	byOf       map[string]*screen
	router     input.Router
	pad        *Pad
	now        time.Time
	k          Keyframe
	laid       placing
	ops        op.Ops
	loops      loopBuf
	units      []float32
	ringsOut   []image.Rectangle
	ringsOn    []float64
	marksOff   bool
	yoursOps   op.Ops
	yours      op.CallOp
	yoursAt    time.Time
}

const yoursEvery = 500 * time.Millisecond

func (s *show) recordYours(gtx layout.Context, always bool) {
	if !always && s.yours != (op.CallOp{}) && gtx.Now.Sub(s.yoursAt) < yoursEvery {
		return
	}
	s.yoursAt = gtx.Now
	s.yoursOps.Reset()
	ugtx := gtx
	ugtx.Ops = &s.yoursOps
	ugtx.Source = input.Source{}
	ugtx.Constraints = layout.Exact(gtx.Constraints.Max)
	ugtx = kit.InPicture(ugtx)
	m := op.Record(ugtx.Ops)
	s.user.Layout(ugtx)
	s.yours = m.Stop()
}

type placing struct {
	cam   camera
	at    f32.Point
	scale float32
}

func (s *show) handFits(q f32.Point) bool {
	v := s.laid.pointToView(q)
	m, b := handEdge*s.o.Scale, handBox.Mul(s.o.Scale)
	return v.X >= m && v.Y >= m && v.X+b.X <= float32(s.area.Dx())-m && v.Y+b.Y <= float32(s.area.Dy())-m
}

func (p placing) pointToView(q f32.Point) f32.Point {
	v := q.Sub(p.at).Mul(1 / p.scale)
	return v.Sub(p.cam.half).Mul(1 / p.cam.z).Add(p.cam.c)
}

func (p placing) toView(r image.Rectangle) image.Rectangle {
	back := func(q image.Point) image.Point {
		v := f32.Pt(float32(q.X), float32(q.Y)).Sub(p.at).Mul(1 / p.scale)
		v = v.Sub(p.cam.half).Mul(1 / p.cam.z).Add(p.cam.c)
		return v.Round()
	}
	return image.Rectangle{Min: back(r.Min), Max: back(r.Max)}
}

func (p placing) toWindow(r image.Rectangle) image.Rectangle {
	there := func(q image.Point) image.Point {
		return p.cam.at(f32.Pt(float32(q.X), float32(q.Y))).Mul(p.scale).Add(p.at).Round()
	}
	return image.Rectangle{Min: there(r.Min), Max: there(r.Max)}
}

func (p placing) pointToWindow(q f32.Point) f32.Point { return p.cam.at(q).Mul(p.scale).Add(p.at) }

func newShow(o Options, user *ui.UI) *show {
	s := &show{user: user, stage: newStage(Start), sink: &ui.Sink{}, screens: map[core.ID]*screen{}, byOf: map[string]*screen{}, now: Start}
	s.state = s.stage.State
	s.pad = &Pad{Router: &s.router}
	s.sized(o)
	s.view = s.newView()
	s.laid = placing{cam: camera{z: 1}, scale: 1}
	return s
}

func (s *show) sized(o Options) {
	s.o = o
	s.px = image.Pt(int(float32(o.Size.X)*o.Scale), int(float32(o.Size.Y)*o.Scale))
	s.metric = unit.Metric{PxPerDp: o.Scale, PxPerSp: o.Scale}
	bandTop := s.px.Y - int(math.Round(float64(float32(ui.DemoBandDp)*o.Scale)))
	s.area = image.Rect(0, int(math.Round(float64(float32(ui.DemoBarDp)*o.Scale))), s.px.X, bandTop)
	s.band = image.Rect(0, bandTop, s.px.X, s.px.Y)
	s.pad.Scale = o.Scale
}

func (s *show) newView() *ui.UI {
	v := ui.New(s.o.Theme, s.state, s.sink, func(id core.ID) ui.Terminal {
		if sc, ok := s.screens[id]; ok {
			return sc.sess
		}
		return nil
	})
	v.SetPullSource(pulls{s.stage})
	v.SetChangesSource(changes{s.stage})
	v.SetBranchSource(branches{s.stage})
	v.SetConciergeSource(conciergeSource{s.stage})
	v.SetQuiet(true)
	v.SetWindowFocused(true)
	return v
}

func (s *show) freshView() {
	s.view = s.newView()
	s.router = input.Router{}
	s.pad.Forget()
	s.sink.Drain()
}

func (s *show) close() {
	for _, sc := range s.screens {
		sc.close()
	}
}

func (s *show) enter(k Keyframe) error {
	fresh := newStage(s.now)
	for _, seed := range k.Seeds {
		seed(fresh)
	}
	inSandbox(fresh)
	if fresh.err != nil {
		return fmt.Errorf("keyframe %s: its state: %w", k.Name, fresh.err)
	}
	*s.state = *fresh.State
	fresh.State = s.state
	*s.stage = *fresh
	s.k = k
	s.view.SetPresentation(k.Look)
	s.view.SetTerminalWords(outlineWords(k))
	s.view.ReopenToolWindows()
	for _, t := range k.Terms {
		pane, ok := s.stage.paneOf(t.Of)
		if !ok {
			return fmt.Errorf("keyframe %s: no terminal of %q in its state", k.Name, t.Of)
		}
		sc, ok := s.screens[pane]
		if !ok {
			var err error
			if sc, err = startScreen(t); err != nil {
				return err
			}
			s.screens[pane] = sc
			if was, ok := s.byOf[t.Of]; ok {
				sc.lines, sc.typed = len(was.t.Lines), len([]rune(was.t.Input))
			}
		}
		if sc.t.Of != t.Of || len(sc.t.Lines) != len(t.Lines) {
			sc.liveFrom = -1
		}
		sc.t = t
		s.byOf[t.Of] = sc
	}
	if k.Rest {
		s.settle(2)
		_, _ = core.ApplyAt(s.state, core.DoneWithAllFinished{}, s.now)
		s.settle(1)
	}
	return nil
}

func (s *show) write(at time.Duration) error {
	for _, sc := range s.screens {
		sc.clock = at
		if sc.held == nil {
			select {
			case sc.held = <-sc.tty:
			default:
				continue
			}
		}
		if err := sc.write(); err != nil {
			return err
		}
	}
	return nil
}

func (s *show) awaitGrids(d time.Duration) {
	until := time.After(d)
	for _, sc := range s.screens {
		if sc.held != nil {
			continue
		}
		select {
		case sc.held = <-sc.tty:
		case <-until:
			return
		}
	}
}

func (s *show) settle(n int) {
	for range n {
		s.ops.Reset()
		gtx := layout.Context{Ops: &s.ops, Constraints: layout.Exact(s.area.Size()), Metric: s.metric, Source: s.router.Source(), Now: s.now}
		s.view.Layout(gtx)
		s.pad.Frame(&s.ops)
		s.laid = placing{cam: camera{z: 1, c: f32.Pt(float32(s.area.Dx())/2, float32(s.area.Dy())/2), half: f32.Pt(float32(s.area.Dx())/2, float32(s.area.Dy())/2)}, scale: 1}
		s.apply()
		s.now = s.now.Add(16 * time.Millisecond)
	}
}

func (s *show) apply() {
	for _, c := range s.sink.Drain() {
		_, _ = core.ApplyAt(s.state, c, s.now)
	}
}

func (s *show) anchor(t scene.Target) (image.Rectangle, bool) {
	r, ok := s.pad.Anchor(t)
	if !ok {
		return image.Rectangle{}, false
	}
	return s.laid.toView(r), true
}

func (s *show) layer(k Keyframe, p placing) (ui.DemoFrame, error) {
	f := ui.DemoFrame{Mode: ui.DemoPlaying, Title: k.Title}
	if _, n, _ := SceneOf(k.Name); n > 0 {
		f.Scene, f.Scenes = n, len(Scenes)
	}
	if k.End {
		f.Scene, f.Scenes = len(Scenes), len(Scenes)
	}
	if k.Bar.Keycap != "" {
		f.Keycap, f.KeycapAge = k.Bar.Keycap, 200*time.Millisecond
		if k.Bar.KeycapUnder != (scene.Target{}) {
			a, ok := s.anchor(k.Bar.KeycapUnder)
			if !ok {
				return f, fmt.Errorf("keyframe %s: the keycap's %s is not on screen", k.Name, k.Bar.KeycapUnder)
			}
			f.KeycapUnder, f.KeycapAbove = p.toWindow(a), k.Bar.Above
		}
	}
	if k.Hand.Shown {
		at, err := s.handOf(k)
		if err != nil {
			return f, err
		}
		f.Hand = &ui.DemoHand{At: p.pointToWindow(at)}
		if k.Hand.Pressed {
			f.Hand.Press = 120 * time.Millisecond
		}
	}
	return f, nil
}

func (s *show) handOf(k Keyframe) (f32.Point, error) {
	at := k.Hand.At.Mul(s.o.Scale)
	if k.Hand.On != (scene.Target{}) {
		a, ok := s.anchor(k.Hand.On)
		if !ok {
			return at, fmt.Errorf("keyframe %s: the hand's anchor %s is not on screen", k.Name, k.Hand.On)
		}
		at = At(a, k.Hand.X).Add(k.Hand.Off.Mul(s.o.Scale))
		if k.Hand.X == 0 && k.Hand.Off == (f32.Point{}) {
			pt, _ := s.pad.PressPoint(k.Hand.On, 0, s.pad.inset(), s.handFits)
			at = s.laid.pointToView(pt)
		}
	}
	return at, nil
}

func (s *show) placingOf(cam camera, pull float64) placing {
	p := placing{cam: cam, at: f32.Pt(0, float32(s.area.Min.Y)), scale: 1}
	if pull > 0 && pull < 1 {
		p.scale, p.at = place(pull, s.area)
	}
	return p
}

func (s *show) drawView(gtx layout.Context, p placing, pull float64, routed *op.Ops) {
	s.drawViewFrom(gtx, gtx.Source, p, pull, routed)
}

func (s *show) drawViewFrom(gtx layout.Context, src input.Source, p placing, pull float64, routed *op.Ops) {
	paint.FillShape(gtx.Ops, theme.Surface, clip.Rect{Max: gtx.Constraints.Max}.Op())
	if pull > 0 && pull < 1 {
		drawYours(gtx, s.user, s.yours, pull, int(p.at.Y+float32(s.area.Dy())*p.scale))
	}
	m := op.Record(gtx.Ops)
	vgtx := gtx
	vgtx.Constraints = layout.Exact(s.area.Size())
	vgtx.Source = src
	vgtx.Now = s.now
	if z := max(p.cam.z, p.cam.raster) * p.scale; z > 1 {
		vgtx = ui.WithRasterScale(vgtx, float32(math.Ceil(float64(z)*8)/8))
	}
	cs := op.Affine(p.cam.affine()).Push(vgtx.Ops)
	cl := clip.Rect{Max: s.area.Size()}.Push(vgtx.Ops)
	if s.k.Opening {
		paint.FillShape(vgtx.Ops, color.NRGBA{A: 255}, clip.Rect{Max: s.area.Size()}.Op())
	} else {
		s.view.Layout(vgtx)
	}
	cl.Pop()
	cs.Pop()
	call := m.Stop()
	placed := f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(p.scale, p.scale)).Offset(p.at)
	for _, o := range []*op.Ops{gtx.Ops, routed} {
		if o == nil {
			continue
		}
		tr := op.Affine(placed).Push(o)
		vc := clip.Rect{Max: s.area.Size()}.Push(o)
		call.Add(o)
		vc.Pop()
		tr.Pop()
	}
	s.laid = p
}
