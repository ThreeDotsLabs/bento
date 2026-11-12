package storyboard

import (
	"fmt"
	"image"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/demo/scene"
	"github.com/ThreeDotsLabs/bento/internal/ui"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type Options struct {
	Size  image.Point
	Scale float32
	Theme *theme.Theme
	Icon  paint.ImageOp
}

type Picture struct {
	Image            *image.RGBA
	Area, View       image.Rectangle
	Context, Subject image.Rectangle
	Zoom             float32
	Anchors          []Anchor
	Panel, Stop      image.Rectangle
	Watch            []image.Rectangle
	Dot, End         f32.Point
	Bare             *image.RGBA
	Geom             Geom
	Screens          map[string]string
}

type Anchor struct {
	Label  string
	Bounds image.Rectangle
}

func (p *Picture) Find(t scene.Target) (image.Rectangle, bool) {
	seen := 0
	for _, a := range p.Anchors {
		if matches(t, a.Label) {
			if seen < t.Nth {
				seen++
				continue
			}
			return a.Bounds, true
		}
	}
	return image.Rectangle{}, false
}

func matches(t scene.Target, l string) bool {
	if t.Label != "" {
		return l == t.Label
	}
	return l != "" && strings.HasPrefix(l, t.Prefix) && strings.HasSuffix(l, t.Suffix)
}

var Start = time.Date(2026, 11, 4, 9, 2, 0, 0, time.Local)

func Render(k Keyframe, r *Renderer, o Options) (*Picture, error) {
	user := ui.New(o.Theme, core.NewState(), &ui.Sink{}, nil)
	s := newShow(o, user)
	defer s.close()
	var ops op.Ops
	whole := func(now time.Time) layout.Context {
		ops.Reset()
		return layout.Context{Ops: &ops, Constraints: layout.Exact(s.px), Metric: s.metric, Now: now}
	}
	if k.First {
		var router input.Router
		gtx := whole(Start)
		gtx.Source = router.Source()
		user.LayoutFirstWindow(gtx, o.Icon, -1, false)
		router.Frame(&ops)
		img, err := r.Picture(&ops)
		if err != nil {
			return nil, err
		}
		return &Picture{Image: img, Bare: img, Area: image.Rectangle{Max: s.px}, View: image.Rectangle{Max: s.px}, Anchors: anchors(router.AppendSemantics(nil), nil), Screens: map[string]string{}}, nil
	}
	if err := s.enter(k); err != nil {
		return nil, err
	}
	if err := s.rest(k); err != nil {
		return nil, err
	}

	var geom Geom
	cam, fit, err := placeCamera(k.Camera, k.Spec.Read, s.anchor, s.area.Size(), o.Scale)
	if err != nil {
		return nil, fmt.Errorf("keyframe %s: %w", k.Name, err)
	}
	pull := float64(k.Pull)
	p := s.placingOf(cam, pull)
	f, err := s.layer(k, p, Geom{})
	if err != nil {
		return nil, err
	}
	pic := &Picture{Area: s.area, Screens: map[string]string{}}
	var raw image.Rectangle
	if f.Stop != nil {
		raw = f.Stop.Anchor
		pic.Stop, pic.Watch = f.Stop.Anchor, f.Stop.Watch
	}
	snap := k.Stop != nil && (k.Stop.At != ([2]f32.Point{}) || k.Stop.Ink)

	window := func() error {
		gtx := whole(s.now)
		gtx.Source = s.router.Source()
		s.recordYours(gtx, true)
		f.Yours, f.YoursSize = s.yours, gtx.Constraints.Max
		s.drawView(gtx, p, pull, nil)
		user.LayoutDemoBar(gtx, f)
		bare, err := r.Picture(&ops)
		if err != nil {
			return err
		}
		pic.Bare = bare
		if snap {
			f.Stop.Anchor = grow(InkBounds(bare, raw), int(10*o.Scale), int(7*o.Scale))
			pic.Stop = f.Stop.Anchor
			geom.Stop = partOf(f.Stop.Anchor, raw)
		}
		if pull == 0 || pull >= 1 {
			user.LayoutDemoOverIn(gtx, f, false, s.area)
		}
		s.router.Frame(&ops)
		pic.Panel = user.DemoStopPanel()
		pic.Dot, pic.End = user.DemoStopLeader()
		return nil
	}
	for i := range 2 {
		if err := window(); err != nil {
			return nil, err
		}
		s.now = s.now.Add(16 * time.Millisecond)
		if i == 0 && f.Stop != nil && !pic.Panel.Empty() && GlyphsUnder(pic.Bare, pic.Panel) > GlyphNoise {
			frame := p.toWindow(image.Rectangle{Max: s.area.Size()}).Intersect(s.area).Inset(int(16 * o.Scale))
			limit := k.Spec.Leader
			if limit == 0 {
				limit = 160
			}
			m := newGlyphMask(pic.Bare, frame)
			at, ok := clearPlace(m, pic.Panel.Size(), f.Stop.Anchor, pic.Panel, f.Stop.Watch, frame, int(limit*o.Scale), int(4*o.Scale), int(12*o.Scale))
			if ok {
				f.Stop.At = at
				geom.Panel = panelFrom(at, f.Stop.Anchor, s.area, o.Scale)
			}
		}
	}
	pic.View = p.toWindow(image.Rectangle{Max: s.area.Size()})
	if !fit.Empty() {
		pic.Context = p.toWindow(fit.Intersect(image.Rectangle{Max: s.area.Size()}))
	}
	pic.Zoom = cam.z
	for _, t := range k.Camera.Subject {
		a, ok := s.anchor(t)
		if !ok {
			return nil, fmt.Errorf("keyframe %s: the camera's subject %s is not on screen", k.Name, t)
		}
		pic.Subject = pic.Subject.Union(p.toWindow(a))
	}
	pic.Anchors = anchors(s.router.AppendSemantics(nil), nil)
	img, err := r.Picture(&ops)
	if err != nil {
		return nil, err
	}
	pic.Image, pic.Geom = img, geom
	for _, t := range k.Terms {
		pane, _ := s.stage.paneOf(t.Of)
		sc := s.screens[pane]
		text := sc.sess.Text(false)
		for wait := time.Now().Add(2 * time.Second); sc.wrote != "" && strings.TrimSpace(text) == "" && time.Now().Before(wait); {
			time.Sleep(5 * time.Millisecond)
			text = sc.sess.Text(false)
		}
		pic.Screens[t.Of] = text
	}
	return pic, nil
}

func (s *show) rest(k Keyframe) error {
	for _, sc := range s.screens {
		sc.lines, sc.typed = -1, -1
	}
	s.settle(3)
	s.awaitGrids(2 * time.Second)
	if err := s.write(); err != nil {
		return err
	}
	s.settle(2)
	for _, step := range k.UI {
		if w, ok := step.(scene.Wait); ok {
			s.now = s.now.Add(w.For)
			s.settle(3)
			continue
		}
		if err := act(s.pad, step, s.laid); err != nil {
			return fmt.Errorf("keyframe %s: %w; on screen: %v", k.Name, err, s.pad.Labels())
		}
		s.settle(3)
	}
	s.now = s.now.Add(2 * time.Second)
	s.settle(3)
	s.now = s.now.Add(2 * time.Second)
	s.settle(2)
	return nil
}

func act(pad *Pad, s scene.Step, laid placing) error {
	_ = laid
	switch s := s.(type) {
	case scene.Click:
		a, ok := pad.Anchor(s.Target)
		if !ok {
			return fmt.Errorf("%s is not on screen to click", s.Target)
		}
		b := pointer.ButtonPrimary
		if s.Right {
			b = pointer.ButtonSecondary
		}
		mods, err := modsOf(s.Mods)
		if err != nil {
			return err
		}
		pad.Click(At(a, s.X), b, mods)
	case scene.Hover:
		a, ok := pad.Anchor(s.Target)
		if !ok {
			return fmt.Errorf("%s is not on screen to hover", s.Target)
		}
		pad.Move(Centre(a))
	case scene.Key:
		c, err := ParseChord(s.Chord)
		if err != nil {
			return err
		}
		pad.Press(c)
	case scene.Type:
		pad.Type(s.Text)
	case scene.Paste:
		pad.Type(s.Text)
	default:
		return fmt.Errorf("a keyframe's view takes clicks, hovers, keys and text, not %T", s)
	}
	return nil
}

func modsOf(s string) (key.Modifiers, error) {
	if s == "" {
		return 0, nil
	}
	c, err := ParseChord(s + "A")
	return c.Mods, err
}

func grow(r image.Rectangle, dx, dy int) image.Rectangle {
	return image.Rect(r.Min.X-dx, r.Min.Y-dy, r.Max.X+dx, r.Max.Y+dy)
}

func anchors(nodes []input.SemanticNode, out []Anchor) []Anchor {
	for _, n := range nodes {
		if n.Desc.Label != "" {
			out = append(out, Anchor{Label: n.Desc.Label, Bounds: n.Desc.Bounds})
		}
		out = anchors(n.Children, out)
	}
	return out
}
