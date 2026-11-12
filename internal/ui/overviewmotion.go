package ui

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
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const (
	ovArriveFor   = 360 * time.Millisecond
	ovDimFor      = 200 * time.Millisecond
	ovLeaveFor    = 260 * time.Millisecond
	ovNextFor     = 300 * time.Millisecond
	ovNextAfter   = 40 * time.Millisecond
	ovStepFor     = 200 * time.Millisecond
	ovReducedFade = 120 * time.Millisecond
	ovFrameCap    = 32 * time.Millisecond
)

type ovSpring struct {
	x, v float64
}

const springSettles = 10.2

func (s *ovSpring) step(target float64, dt, settle time.Duration) bool {
	if settle <= 0 || dt <= 0 {
		if dt > 0 || settle <= 0 {
			s.x, s.v = target, 0
		}
		return s.x != target
	}
	w := springSettles / settle.Seconds()
	t := dt.Seconds()
	d := s.x - target
	e := math.Exp(-w * t)
	nd := (d + (s.v+w*d)*t) * e
	nv := (s.v - w*(s.v+w*d)*t) * e
	s.x, s.v = target+nd, nv
	if math.Abs(nd) < 0.5 && math.Abs(nv) < 20 {
		s.x, s.v = target, 0
		return false
	}
	return true
}

type ovRectSpring struct {
	sides [4]ovSpring
}

func (r *ovRectSpring) set(to image.Rectangle) {
	r.sides = [4]ovSpring{{x: float64(to.Min.X)}, {x: float64(to.Min.Y)}, {x: float64(to.Max.X)}, {x: float64(to.Max.Y)}}
}

func (r *ovRectSpring) rect() image.Rectangle {
	s := &r.sides
	return image.Rect(int(math.Round(s[0].x)), int(math.Round(s[1].x)), int(math.Round(s[2].x)), int(math.Round(s[3].x)))
}

func (r *ovRectSpring) step(target image.Rectangle, dt, settle time.Duration) bool {
	moving := false
	for i, t := range [4]int{target.Min.X, target.Min.Y, target.Max.X, target.Max.Y} {
		if r.sides[i].step(float64(t), dt, settle) {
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
	dim        ovSpring
	flyers     []*ovFlyer
}

type ovFlyer struct {
	pane      core.ID
	r         ovRectSpring
	to        image.Rectangle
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

func (m *ovMotion) comeFrom(r image.Rectangle, settle, after time.Duration) {
	m.from, m.fromSet, m.fromSettle, m.fromAfter = r, !r.Empty(), settle, after
}

func (m *ovMotion) met(u *UI, id core.ID, now time.Time) {
	m.cardFor, m.on = id, false
	if id == "" || !m.fromSet || stillFrames {
		m.fromSet = false
		return
	}
	m.card.set(m.from)
	m.settle, m.at, m.on = m.fromSettle, now.Add(m.fromAfter), true
	m.fadeAt = now
	m.fromSet = false
	m.last = now
}

func (m *ovMotion) cardAt(u *UI, id core.ID, target image.Rectangle, now time.Time, dt time.Duration) (image.Rectangle, float32) {
	if !m.on || id != m.cardFor {
		return target, 1
	}
	if u.reduceMotion {
		t := now.Sub(m.fadeAt)
		if t >= ovReducedFade {
			m.on = false
			return target, 1
		}
		u.wakeAt(now)
		return target, float32(t) / float32(ovReducedFade)
	}
	if now.Before(m.at) {
		u.wakeAt(now)
		return m.card.rect(), 0
	}
	if !m.card.step(target, dt, m.settle) {
		m.on = false
		return target, 1
	}
	u.wakeAt(now)
	return m.card.rect(), 1
}

func (m *ovMotion) dimAt(u *UI, up bool, now time.Time, dt time.Duration) float32 {
	target := 0.0
	if up {
		target = 1
	}
	settle := ovDimFor
	if u.reduceMotion {
		settle = ovReducedFade
	}
	if stillFrames {
		settle = 0
	}
	if m.dim.step(target*100, dt, settle) {
		u.wakeAt(now)
	}
	return float32(m.dim.x / 100)
}

func (m *ovMotion) left() {
	m.flyers = m.flyers[:0]
	m.on, m.fromSet = false, false
}

func (m *ovMotion) land(pane core.ID) {
	m.flyers = slices.DeleteFunc(m.flyers, func(f *ovFlyer) bool { return f.pane == pane })
}

func (m *ovMotion) fly(pane core.ID, from, to image.Rectangle, settle time.Duration, toBalloon bool, now time.Time) {
	if stillFrames || from.Empty() || (to.Empty() && !toBalloon) {
		return
	}
	f := &ovFlyer{pane: pane, to: to, toBalloon: toBalloon, settle: settle, from: from, fadeAt: now}
	f.r.set(from)
	m.flyers = append(m.flyers, f)
	m.last = now
}

func (m *ovMotion) flyersLayout(u *UI, gtx layout.Context, v *overviewView, dt time.Duration) {
	kept := m.flyers[:0]
	for _, f := range m.flyers {
		to := f.to
		if f.toBalloon {
			if r, ok := v.balloons.rectOf(f.pane); ok {
				to = r
			}
		}
		var r image.Rectangle
		alpha := float32(1)
		if u.reduceMotion {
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
		u.wakeAt(gtx.Now)
		v.drawFlyer(u, gtx, f.pane, r, alpha)
		kept = append(kept, f)
	}
	m.flyers = kept
}

func distance(a, b image.Rectangle) float64 {
	d := func(p, q image.Point) float64 { return math.Hypot(float64(p.X-q.X), float64(p.Y-q.Y)) }
	return d(a.Min, b.Min) + d(a.Max, b.Max)
}

func (v *overviewView) drawFlyer(u *UI, gtx layout.Context, pane core.ID, r image.Rectangle, alpha float32) {
	s, ok := v.shownOf(pane)
	if !ok || r.Dx() < 8 || r.Dy() < 8 {
		return
	}
	defer op.Offset(r.Min).Push(gtx.Ops).Pop()
	if alpha < 1 {
		defer paint.PushOpacity(gtx.Ops, max(alpha, 0)).Pop()
	}
	size := r.Size()
	rad := min(gtx.Dp(14), size.Y/2)
	fillRoundRectAt(gtx, image.Rectangle{Max: size}, theme.SurfaceRaised, rad)
	u.strokes.rrect(gtx, image.Rectangle{Max: size}, rad, 1, theme.BorderLight)
	defer clip.UniformRRect(image.Rectangle{Max: size}, rad).Push(gtx.Ops).Pop()
	headH := min(gtx.Dp(ovTileHead)*2/3, size.Y)
	func() {
		gtx := gtx
		gtx.Constraints = layout.Exact(image.Pt(size.X, headH))
		layout.Inset{Left: 10, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return ovMid(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.board.dot(u, gtx, s) }),
					hspace(8),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := u.label(theme.FontUIBold, theme.TextSize, theme.Text, s.title)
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
		fillRectAt(gtx, image.Rectangle{Max: gtx.Constraints.Max}, theme.TerminalOf(u.terminalMode()).BG)
		v.board.miniature(u, gtx, s)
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
