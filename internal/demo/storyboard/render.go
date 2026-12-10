package storyboard

import (
	"fmt"
	"image"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/demo/sound"

	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/demo/scene"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type Options struct {
	Size      image.Point
	Scale     float32
	Theme     *theme.Theme
	Icon      paint.ImageOp
	AppIcon   paint.ImageOp
	Sound     sound.Device
	Muted     bool
	OpenSound func() sound.Device
}

type Picture struct {
	Image            *image.RGBA
	Area, View       image.Rectangle
	Context, Subject image.Rectangle
	Zoom             float32
	Anchors          []Anchor
	Bare             *image.RGBA
	Screens          map[string]string
	Layer            map[string]image.Rectangle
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
	if k.Film() {
		return renderFilm(k, r, o)
	}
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
		user.LayoutFirstWindow(gtx, o.Icon, -1, false, false)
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
	s.settle(restFrames)

	cam, fit, err := placeCamera(k.Camera.withAlso(s.anchor), k.Spec.Read, s.anchor, s.area.Size(), o.Scale)
	if err != nil {
		return nil, fmt.Errorf("keyframe %s: %w", k.Name, err)
	}
	if need, ok := s.roomOf(k); ok && outlinedRest(k) {
		cam = withRoom(cam, need, s.area.Size())
	}
	pull := float64(k.Pull)
	p := s.placingOf(cam, pull)
	f, err := s.layer(k, p)
	if err != nil {
		return nil, err
	}
	pic := &Picture{Area: s.area, Screens: map[string]string{}, Layer: map[string]image.Rectangle{}}
	sc, n, rest := SceneOf(k.Name)
	if k.End {
		sc, n, rest = Scenes[len(Scenes)-1], len(Scenes), false
	}
	if rest {
		look := k.Look
		look.Focus = true
		s.view.SetPresentation(look)
	}

	window := func() error {
		if f.Hand != nil {
			s.pad.Move(f.Hand.At)
		}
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
		over := pull == 0 || pull >= 1
		late := over && k.Hand.Shown
		if over && !late {
			user.LayoutDemoOverIn(gtx, f, false, s.area)
		}
		s.pad.Frame(&ops)
		if over && k.Title == "" {
			dim := float32(0)
			if rest {
				dim = 1
			}
			d := s.drawMarks(gtx, k, p, dim, markTime{words: 1, rings: 1})
			for i, m := range d.marks {
				pic.Layer[fmt.Sprintf("mark:%d", i)] = m
			}
			if !d.subject.Empty() {
				pic.Layer["subject"] = d.subject
			}
			if n > 0 {
				drawBand(gtx, user, s.band, captionOf(sc, n, !rest))
				b := user.DemoBand()
				pic.Layer["band"], pic.Layer["next"], pic.Layer["back"] = b.Band, b.Next, b.Back
			}
		}
		if late {
			user.LayoutDemoOverIn(gtx, f, false, s.area)
		}
		if k.Title != "" && k.GreyBar {
			m := op.Record(gtx.Ops)
			pic.Layer["exit"], pic.Layer["sound"] = greyDemoBar(gtx, o.Theme, s.px, false, false)
			op.Defer(gtx.Ops, m.Stop())
		}
		return nil
	}
	for range 2 {
		if err := window(); err != nil {
			return nil, err
		}
		s.now = s.now.Add(16 * time.Millisecond)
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
	pic.Anchors = anchors(s.pad.Semantics(), nil)
	img, err := r.Picture(&ops)
	if err != nil {
		return nil, err
	}
	pic.Image = img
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
		sc.lines, sc.typed, sc.liveFrom = -1, -1, 0
	}
	s.settle(3)
	s.awaitGrids(2 * time.Second)
	if err := s.write(restLive); err != nil {
		return err
	}
	s.settle(2)
	for _, step := range k.UI {
		if w, ok := step.(scene.Wait); ok {
			s.now = s.now.Add(w.For)
			s.settle(3)
			continue
		}
		if r, ok := step.(scene.Reveal); ok {
			for range revealNotches {
				if !s.pad.reveal(r) {
					break
				}
				s.settle(3)
			}
			continue
		}
		for waited := time.Duration(0); !s.pad.has(step) && waited < 2*time.Second; waited += 100 * time.Millisecond {
			s.now = s.now.Add(100 * time.Millisecond)
			s.settle(1)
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

const restFrames = 60

const revealNotches = 20

func (p *Pad) reveal(r scene.Reveal) bool {
	a, ok := p.Anchor(r.Target)
	if !ok {
		return false
	}
	above, ok := p.Anchor(r.Above)
	if !ok || a.Max.Y+p.inset() <= above.Min.Y {
		return false
	}
	in, ok := p.Anchor(r.In)
	if !ok {
		return false
	}
	p.ScrollAt(Centre(in), 40*max(p.Scale, 1))
	return true
}

func (p *Pad) has(s scene.Step) bool {
	switch s := s.(type) {
	case scene.Click:
		_, ok := p.PressPoint(s.Target, s.X, p.inset(), nil)
		return ok
	case scene.Hover:
		_, ok := p.PressPoint(s.Target, 0, p.inset(), nil)
		return ok
	}
	return true
}

func act(pad *Pad, s scene.Step, laid placing) error {
	_ = laid
	switch s := s.(type) {
	case scene.Click:
		at, ok := pad.PressPoint(s.Target, s.X, pad.inset(), nil)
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
		pad.Click(at, b, mods)
	case scene.Hover:
		at, ok := pad.PressPoint(s.Target, 0, pad.inset(), nil)
		if !ok {
			return fmt.Errorf("%s is not on screen to hover", s.Target)
		}
		pad.Move(at)
	case scene.Key:
		c, err := chordOf(s)
		if err != nil {
			return err
		}
		pad.Press(Chord{Name: c.Name, Mods: c.Mods})
	case scene.Type:
		pad.Type(s.Text)
	case scene.Paste:
		pad.Type(s.Text)
	default:
		return fmt.Errorf("a keyframe's view takes clicks, hovers, keys and text, not %T", s)
	}
	return nil
}

func chordOf(k scene.Key) (keymap.Chord, error) {
	c := keymap.Resolve(keymap.DefaultPreset, nil).Chord(k.Action)
	if c.IsZero() || c.Prefix {
		return keymap.Chord{}, fmt.Errorf("%s has no single key in bento's default keymap", k.Action)
	}
	return c, nil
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
