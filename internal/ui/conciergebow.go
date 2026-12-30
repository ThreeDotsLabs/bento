package ui

import (
	"image"
	"math"
	"sync"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type markPose struct {
	hatX, hatY, hatTurn, hatHeight float64
	moustacheY                     float64
}

var restPose = markPose{hatHeight: 1}

type hatKey struct{ at, x, y, turn, height float64 }

type moustacheKey struct{ at, y float64 }

const (
	bowLifts = 430 * time.Millisecond
	bowLands = 560 * time.Millisecond
	bowEnds  = 900 * time.Millisecond
)

var (
	bowHat = []hatKey{
		{at: 0, height: 1},
		{at: 100, y: 12, height: .93},
		{at: 330, x: -36, y: -126, turn: -20, height: 1.05},
		{at: 430, x: -46, y: -116, turn: -30, height: 1},
		{at: 560, x: -46, y: -114, turn: -30, height: 1},
		{at: 770, y: 9, turn: 3, height: .93},
		{at: 900, height: 1},
	}
	bowMoustache = []moustacheKey{{at: 0}, {at: 140, y: -7}, {at: 440, y: 48}, {at: 600, y: 46}, {at: 810, y: -8}, {at: 900}}
)

var (
	liftHat, landHat             = bowHat[:4], bowHat[4:]
	liftMoustache, landMoustache = bowMoustache[:3], bowMoustache[3:]
)

var liftedPose = liftPose(restPose, bowLifts)

const (
	bowInk  = 120 * time.Millisecond
	bowLate = 150 * time.Millisecond
	hatHalf = 170
)

var hatMiddle = f32.Pt(242.6, 169.9)

func liftPose(from markPose, t time.Duration) markPose {
	return keyedPose(liftHat, liftMoustache, from, min(t, bowLifts))
}

func landPose(from markPose, t time.Duration) markPose {
	if t >= bowEnds-bowLands {
		return restPose
	}
	return keyedPose(landHat, landMoustache, from, bowLands+t)
}

func keyedPose(hat []hatKey, moustache []moustacheKey, from markPose, t time.Duration) markPose {
	ms := float64(t) / float64(time.Millisecond)
	p := from
	for i := 1; i < len(hat); i++ {
		a, b := hat[i-1], hat[i]
		if i == 1 {
			a = hatKey{at: a.at, x: from.hatX, y: from.hatY, turn: from.hatTurn, height: from.hatHeight}
		}
		if ms >= a.at && ms <= b.at {
			mix := bowMix(a.at, b.at, ms)
			p.hatX, p.hatY, p.hatTurn, p.hatHeight = mix(a.x, b.x), mix(a.y, b.y), mix(a.turn, b.turn), mix(a.height, b.height)
		}
	}
	for i := 1; i < len(moustache); i++ {
		a, b := moustache[i-1], moustache[i]
		if i == 1 {
			a.y = from.moustacheY
		}
		if ms >= a.at && ms <= b.at {
			p.moustacheY = bowMix(a.at, b.at, ms)(a.y, b.y)
		}
	}
	return p
}

func bowMix(from, to, ms float64) func(a, b float64) float64 {
	k := kit.CubicBezier(.45, 0, .3, 1, (ms-from)/(to-from))
	return func(a, b float64) float64 { return a + (b-a)*k }
}

var markShapes = sync.OnceValue(func() [2]vectorGlyph {
	return [2]vectorGlyph{conciergeHat(), conciergeMoustache()}
})

func (p markPose) hat() f32.Affine2D {
	brim := f32.Pt(0, hatHalf)
	return f32.Affine2D{}.
		Offset(f32.Point{}.Sub(hatMiddle).Sub(brim)).
		Scale(f32.Point{}, f32.Pt(1, float32(p.hatHeight))).
		Offset(brim).
		Rotate(f32.Point{}, float32(p.hatTurn*math.Pi/180)).
		Offset(hatMiddle.Add(f32.Pt(float32(p.hatX), float32(p.hatY))))
}

func drawMarkPose(gtx layout.Context, p markPose, size int, c kit.Colour) layout.Dimensions {
	if p == restPose {
		return kit.ConciergeMark(gtx, size, c)
	}
	shapes := markShapes()
	shapes[0].transformed(p.hat(), conciergeMarkBox).layout(gtx, size, c)
	shapes[1].transformed(f32.Affine2D{}.Offset(f32.Pt(0, float32(p.moustacheY))), conciergeMarkBox).layout(gtx, size, c)
	return layout.Dimensions{Size: image.Pt(size, size)}
}

type conciergeBow struct {
	notice       core.ID
	moving       bool
	start, last  time.Time
	from, pose   markPose
	fromInk, ink float32
	frame        uint64
}

func (u *UI) suggestionUp() (core.Notice, bool) {
	for _, n := range u.state.Notices {
		if n.Kind == core.SuggestionKind && !n.Hidden {
			return n, true
		}
	}
	return core.Notice{}, false
}

const bubbleCue = 400 * time.Millisecond

func (u *UI) bubbleWaits(n core.Notice, now time.Time) bool {
	b := &u.bow
	if n.Kind != core.SuggestionKind || b.notice != n.ID || !b.moving {
		return false
	}
	if cue := b.start.Add(bubbleCue); now.Before(cue) {
		u.WakeAt(cue)
		return true
	}
	return false
}

func (u *UI) conciergePose(now time.Time) (p markPose, accent float32) {
	n, up := u.suggestionUp()
	b := &u.bow
	away := b.frame+1 < u.frameN
	b.frame = u.frameN
	if up != (b.notice != "") {
		*b = conciergeBow{moving: true, start: now, last: now, from: b.pose, fromInk: b.ink, frame: b.frame}
		if b.from == (markPose{}) {
			b.from = restPose
		}
		if up && !u.noticeButtons(n.ID).Arr.At.IsZero() || !up && away {
			b.moving, b.start = false, time.Time{}
		}
	}
	b.notice = n.ID
	t, length := now.Sub(b.start), bowLifts
	if !up {
		length = bowEnds - bowLands
	}
	if t >= length || now.Sub(b.last) > bowLate || u.HandsAt().After(b.start) {
		b.moving = false
	}
	b.last = now
	switch {
	case u.reduceMotion || uiview.StillFrames:
		b.moving, b.pose, b.ink = false, restPose, 0
		if up {
			b.ink = 1
		}
		return b.pose, b.ink
	case up:
		b.pose = liftedPose
		if b.moving {
			b.pose = liftPose(b.from, t)
		}
		b.ink = b.fromInk + (1-b.fromInk)*min(float32(t)/float32(bowInk), 1)
	default:
		b.pose, b.ink = restPose, 0
		if b.moving {
			b.pose = landPose(b.from, t)
			b.ink = b.fromInk * min(float32(length-t)/float32(bowInk), 1)
		}
	}
	if b.moving || up && b.ink < 1 {
		u.WakeAt(now)
	}
	return b.pose, b.ink
}

func (u *UI) ConciergeHatUp() bool { return u.bow.pose == liftedPose }

func (u *UI) conciergeRailGlyph(_ *kit.IconSet, gtx layout.Context, c kit.Colour) layout.Dimensions {
	p, accent := u.conciergePose(gtx.Now)
	return drawMarkPose(gtx, p, gtx.Constraints.Max.X, theme.Mix(c, theme.Accent, accent))
}

func (u *UI) conciergeGlyph(_ *kit.IconSet, gtx layout.Context, c kit.Colour) layout.Dimensions {
	if _, up := u.suggestionUp(); up {
		c = theme.Accent
	}
	return drawMarkPose(gtx, restPose, gtx.Constraints.Max.X, c)
}
