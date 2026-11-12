package storyboard

import (
	"fmt"
	"image"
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
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type show struct {
	o        Options
	px       image.Point
	area     image.Rectangle
	metric   unit.Metric
	user     *ui.UI
	view     *ui.UI
	state    *core.State
	stage    *Stage
	sink     *ui.Sink
	screens  map[core.ID]*screen
	byOf     map[string]*screen
	router   input.Router
	pad      *Pad
	now      time.Time
	k        Keyframe
	laid     placing
	ops      op.Ops
	yoursOps op.Ops
	yours    op.CallOp
	yoursAt  time.Time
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
	m := op.Record(ugtx.Ops)
	s.user.Layout(ugtx)
	s.yours = m.Stop()
}

type placing struct {
	cam   camera
	at    f32.Point
	scale float32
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
	px := image.Pt(int(float32(o.Size.X)*o.Scale), int(float32(o.Size.Y)*o.Scale))
	s := &show{o: o, px: px, metric: unit.Metric{PxPerDp: o.Scale, PxPerSp: o.Scale}, user: user,
		stage: newStage(Start), sink: &ui.Sink{}, screens: map[core.ID]*screen{}, byOf: map[string]*screen{}, now: Start}
	s.state = s.stage.State
	s.area = image.Rect(0, int(math.Round(float64(float32(ui.DemoBarDp)*o.Scale))), px.X, px.Y)
	s.pad = &Pad{Router: &s.router}
	s.view = ui.New(o.Theme, s.state, s.sink, func(id core.ID) ui.Terminal {
		if sc, ok := s.screens[id]; ok {
			return sc.sess
		}
		return nil
	})
	s.view.SetPullSource(pulls{s.stage})
	s.view.SetChangesSource(changes{s.stage})
	s.view.SetBranchSource(branches{s.stage})
	s.view.SetConciergeSource(conciergeSource{s.stage})
	s.view.SetQuiet(true)
	s.laid = placing{cam: camera{z: 1}, scale: 1}
	return s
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
	inMacSandbox(fresh)
	if fresh.err != nil {
		return fmt.Errorf("keyframe %s: its state: %w", k.Name, fresh.err)
	}
	*s.state = *fresh.State
	fresh.State = s.state
	*s.stage = *fresh
	s.k = k
	s.view.SetPresentation(k.Look)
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
		sc.t = t
		s.byOf[t.Of] = sc
	}
	return nil
}

func (s *show) write() error {
	for _, sc := range s.screens {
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
		s.router.Frame(&s.ops)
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

func (s *show) layer(k Keyframe, p placing, geom Geom) (ui.DemoFrame, error) {
	f := ui.DemoFrame{Mode: ui.DemoPlaying, Chapter: k.Bar.Chapter, Chapters: k.Bar.Chapters, Step: k.Bar.Step,
		Elapsed: k.Bar.Elapsed, Length: k.Bar.Length, Speed: k.Bar.Speed, Clock: k.Bar.Clock, Setup: k.Setup, Title: k.Title}
	if k.Bar.Keycap != "" {
		f.Keycap, f.KeycapAge = k.Bar.Keycap, 200*time.Millisecond
	}
	if k.Stop != nil {
		st, err := s.stopOf(k, p, geom)
		if err != nil {
			return f, err
		}
		f.Stop = st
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

func (s *show) stopOf(k Keyframe, p placing, geom Geom) (*ui.DemoStop, error) {
	st := &ui.DemoStop{Head: k.Stop.Head, Line: k.Stop.Line, Age: 3 * time.Second, Left: 10 * time.Second}
	if k.Stop.Anchor != (scene.Target{}) {
		a, ok := s.anchor(k.Stop.Anchor)
		if !ok {
			return nil, fmt.Errorf("keyframe %s: the stop's anchor %s is not on screen; on screen: %v", k.Name, k.Stop.Anchor, s.pad.Labels())
		}
		if k.Stop.At != ([2]f32.Point{}) {
			lo, hi := k.Stop.At[0].Mul(s.o.Scale), k.Stop.At[1].Mul(s.o.Scale)
			top := a.Min.Y
			if k.Stop.FromFoot {
				top = a.Max.Y
			}
			a = image.Rect(a.Min.X+int(lo.X), top+int(lo.Y), a.Min.X+int(hi.X), top+int(hi.Y))
		}
		st.Anchor = p.toWindow(a)
		if geom.Stop != (Part{}) {
			st.Anchor = geom.Stop.of(st.Anchor)
		}
	}
	for _, w := range k.Stop.Watch {
		a, ok := s.anchor(w)
		if !ok {
			return nil, fmt.Errorf("keyframe %s: the stop's watch %s is not on screen", k.Name, w)
		}
		st.Watch = append(st.Watch, p.toWindow(a))
	}
	if geom.Panel != (f32.Point{}) {
		st.At = panelAt(geom.Panel, st.Anchor, s.area, s.o.Scale)
	}
	if k.Stop.Panel != (f32.Point{}) {
		a, _ := s.anchor(k.Stop.Anchor)
		at := f32.Pt(float32(a.Min.X), float32(a.Min.Y)).Add(k.Stop.Panel.Mul(s.o.Scale))
		st.At = p.pointToWindow(at).Round()
	}
	return st, nil
}

func (s *show) handOf(k Keyframe) (f32.Point, error) {
	at := k.Hand.At.Mul(s.o.Scale)
	if k.Hand.On != (scene.Target{}) {
		a, ok := s.anchor(k.Hand.On)
		if !ok {
			return at, fmt.Errorf("keyframe %s: the hand's anchor %s is not on screen", k.Name, k.Hand.On)
		}
		at = Centre(a).Add(k.Hand.Off.Mul(s.o.Scale))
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
		drawYours(gtx, s.user, s.yours, pull)
	}
	m := op.Record(gtx.Ops)
	vgtx := gtx
	vgtx.Constraints = layout.Exact(s.area.Size())
	vgtx.Source = src
	vgtx.Now = s.now
	if z := p.cam.z * p.scale; z > 1 {
		vgtx = ui.WithRasterScale(vgtx, float32(math.Ceil(float64(z)*8)/8))
	}
	cs := op.Affine(p.cam.affine()).Push(vgtx.Ops)
	cl := clip.Rect{Max: s.area.Size()}.Push(vgtx.Ops)
	s.view.Layout(vgtx)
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
