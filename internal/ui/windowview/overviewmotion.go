package windowview

import (
	"image"
	"math"
	"slices"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const (
	OvArriveFor   = 360 * time.Millisecond
	ovDimFor      = 200 * time.Millisecond
	OvLeaveFor    = 260 * time.Millisecond
	ovNextFor     = 300 * time.Millisecond
	ovNextAfter   = 40 * time.Millisecond
	OvStepFor     = 200 * time.Millisecond
	ovReducedFade = 120 * time.Millisecond
	ovFrameCap    = 32 * time.Millisecond
)

type OvSpring struct {
	X, V float64
}

const springSettles = 10.2

func (s *OvSpring) Step(target float64, dt, settle time.Duration) bool {
	if settle <= 0 || dt <= 0 {
		if dt > 0 || settle <= 0 {
			s.X, s.V = target, 0
		}
		return s.X != target
	}
	w := springSettles / settle.Seconds()
	t := dt.Seconds()
	d := s.X - target
	e := math.Exp(-w * t)
	nd := (d + (s.V+w*d)*t) * e
	nv := (s.V - w*(s.V+w*d)*t) * e
	s.X, s.V = target+nd, nv
	if math.Abs(nd) < 0.5 && math.Abs(nv) < 20 {
		s.X, s.V = target, 0
		return false
	}
	return true
}

type ovRectSpring struct {
	sides [4]OvSpring
}

func (r *ovRectSpring) set(to image.Rectangle) {
	r.sides = [4]OvSpring{{X: float64(to.Min.X)}, {X: float64(to.Min.Y)}, {X: float64(to.Max.X)}, {X: float64(to.Max.Y)}}
}

func (r *ovRectSpring) rect() image.Rectangle {
	s := &r.sides
	return image.Rect(int(math.Round(s[0].X)), int(math.Round(s[1].X)), int(math.Round(s[2].X)), int(math.Round(s[3].X)))
}

func (r *ovRectSpring) step(target image.Rectangle, dt, settle time.Duration) bool {
	moving := false
	for i, t := range [4]int{target.Min.X, target.Min.Y, target.Max.X, target.Max.Y} {
		if r.sides[i].Step(float64(t), dt, settle) {
			moving = true
		}
	}
	return moving
}

type ovMotion struct {
	last       time.Time
	card       ovRectSpring
	cardFor    core.ID
	settle     time.Duration
	at         time.Time
	on         bool
	fadeAt     time.Time
	from       image.Rectangle
	fromSet    bool
	fromSettle time.Duration
	fromAfter  time.Duration
	dim        OvSpring
	Flyers     []*ovFlyer
}

type ovFlyer struct {
	Pane      core.ID
	r         ovRectSpring
	To        image.Rectangle
	toBalloon bool
	settle    time.Duration
	from      image.Rectangle
	fadeAt    time.Time
}

func (m *ovMotion) tick(now time.Time) time.Duration {
	dt := now.Sub(m.last)
	m.last = now
	if dt > ovFrameCap || dt < 0 {
		dt = ovFrameCap
	}
	return dt
}

func (m *ovMotion) ComeFrom(r image.Rectangle, settle, after time.Duration) {
	m.from, m.fromSet, m.fromSettle, m.fromAfter = r, !r.Empty(), settle, after
}

func (m *ovMotion) Met(u *WindowView, id core.ID, now time.Time) {
	m.cardFor, m.on = id, false
	if id == "" || !m.fromSet || uiview.StillFrames {
		m.fromSet = false
		return
	}
	m.card.set(m.from)
	m.settle, m.at, m.on = m.fromSettle, now.Add(m.fromAfter), true
	m.fadeAt = now
	m.fromSet = false
	m.last = now
}

func (m *ovMotion) cardAt(u *WindowView, id core.ID, target image.Rectangle, now time.Time, dt time.Duration) (image.Rectangle, float32) {
	if !m.on || id != m.cardFor {
		return target, 1
	}
	if u.ReduceMotion() {
		t := now.Sub(m.fadeAt)
		if t >= ovReducedFade {
			m.on = false
			return target, 1
		}
		u.WakeAt(now)
		return target, float32(t) / float32(ovReducedFade)
	}
	if now.Before(m.at) {
		u.WakeAt(now)
		return m.card.rect(), 0
	}
	if !m.card.step(target, dt, m.settle) {
		m.on = false
		return target, 1
	}
	u.WakeAt(now)
	return m.card.rect(), 1
}

func (m *ovMotion) dimAt(u *WindowView, up bool, now time.Time, dt time.Duration) float32 {
	target := 0.0
	if up {
		target = 1
	}
	settle := ovDimFor
	if u.ReduceMotion() {
		settle = ovReducedFade
	}
	if uiview.StillFrames {
		settle = 0
	}
	if m.dim.Step(target*100, dt, settle) {
		u.WakeAt(now)
	}
	return float32(m.dim.X / 100)
}

func (m *ovMotion) left() {
	m.Flyers = m.Flyers[:0]
	m.on, m.fromSet = false, false
}

func (m *ovMotion) land(pane core.ID) {
	m.Flyers = slices.DeleteFunc(m.Flyers, func(f *ovFlyer) bool { return f.Pane == pane })
}

func (m *ovMotion) fly(pane core.ID, from, to image.Rectangle, settle time.Duration, toBalloon bool, now time.Time) {
	if uiview.StillFrames || from.Empty() || (to.Empty() && !toBalloon) {
		return
	}
	f := &ovFlyer{Pane: pane, To: to, toBalloon: toBalloon, settle: settle, from: from, fadeAt: now}
	f.r.set(from)
	m.Flyers = append(m.Flyers, f)
	m.last = now
}

func (m *ovMotion) flyersLayout(u *WindowView, gtx layout.Context, v *OverviewView, dt time.Duration) {
	kept := m.Flyers[:0]
	for _, f := range m.Flyers {
		to := f.To
		if f.toBalloon {
			if r, ok := v.Balloons.rectOf(f.Pane); ok {
				to = r
			}
		}
		var r image.Rectangle
		alpha := float32(1)
		if u.ReduceMotion() {
			t := gtx.Now.Sub(f.fadeAt)
			if t >= ovReducedFade {
				continue
			}
			r, alpha = f.from, 1-float32(t)/float32(ovReducedFade)
		} else {
			if !f.r.step(to, dt, f.settle) {
				continue
			}
			r = f.r.rect()
			left := distance(r, to) / max(distance(f.from, to), 1)
			alpha = float32(min(1, left*2.5))
		}
		u.WakeAt(gtx.Now)
		v.drawFlyer(u, gtx, f.Pane, r, alpha)
		kept = append(kept, f)
	}
	m.Flyers = kept
}

func distance(a, b image.Rectangle) float64 {
	d := func(p, q image.Point) float64 { return math.Hypot(float64(p.X-q.X), float64(p.Y-q.Y)) }
	return d(a.Min, b.Min) + d(a.Max, b.Max)
}

func (v *OverviewView) drawFlyer(u *WindowView, gtx layout.Context, pane core.ID, r image.Rectangle, alpha float32) {
	s, ok := v.ShownOf(pane)
	if !ok || r.Dx() < 8 || r.Dy() < 8 {
		return
	}
	defer op.Offset(r.Min).Push(gtx.Ops).Pop()
	if alpha < 1 {
		defer paint.PushOpacity(gtx.Ops, max(alpha, 0)).Pop()
	}
	size := r.Size()
	rad := min(gtx.Dp(14), size.Y/2)
	kit.FillRoundRectAt(gtx, image.Rectangle{Max: size}, theme.SurfaceRaised, rad)
	u.Strokes.Rrect(gtx, image.Rectangle{Max: size}, rad, 1, theme.BorderLight)
	defer clip.UniformRRect(image.Rectangle{Max: size}, rad).Push(gtx.Ops).Pop()
	headH := min(gtx.Dp(ovTileHead)*2/3, size.Y)
	func() {
		gtx := gtx
		gtx.Constraints = layout.Exact(image.Pt(size.X, headH))
		layout.Inset{Left: 10, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return ovMid(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.Board.dot(u, gtx, s) }),
					kit.Hspace(8),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontUIBold, theme.TextSize, theme.Text, s.Title)
						l.MaxLines = 1
						return l.Layout(gtx)
					}),
				)
			})
		})
	}()
	if body := size.Y - headH; body > gtx.Dp(12) {
		defer op.Offset(image.Pt(0, headH)).Push(gtx.Ops).Pop()
		gtx := gtx
		gtx.Constraints = layout.Exact(image.Pt(size.X, body))
		kit.FillRectAt(gtx, image.Rectangle{Max: gtx.Constraints.Max}, theme.TerminalOf(u.TerminalModeNow()).BG)
		v.Board.miniature(u, gtx, s)
	}
}

func transformTo(gtx layout.Context, target, r image.Rectangle) op.TransformStack {
	s := float32(1)
	if target.Dx() > 0 {
		s = float32(r.Dx()) / float32(target.Dx())
	}
	a := f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(s, s)).Offset(f32.Pt(float32(r.Min.X), float32(r.Min.Y)))
	return op.Affine(a).Push(gtx.Ops)
}
