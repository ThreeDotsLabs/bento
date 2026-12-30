package ui

import (
	"image"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
)

type pictureState uint8

const (
	pictureWorks pictureState = iota
	pictureAsks
	pictureCard
)

var pictureStates = [...]string{"overview-picture:works", "overview-picture:asks", "overview-picture:card"}

const (
	pictureWorksFor = 1200 * time.Millisecond
	pictureAsksFor  = 1000 * time.Millisecond
	pictureCardFor  = 2400 * time.Millisecond
	pictureCycle    = pictureWorksFor + pictureAsksFor + pictureCardFor
)

func pictureAt(t time.Duration) (state pictureState, left time.Duration) {
	t %= pictureCycle
	switch {
	case t < pictureWorksFor:
		return pictureWorks, pictureWorksFor - t
	case t < pictureWorksFor+pictureAsksFor:
		return pictureAsks, pictureWorksFor + pictureAsksFor - t
	}
	return pictureCard, pictureCycle - t
}

type overviewPicture struct {
	start time.Time
	at    time.Duration
	frame uint64
}

func (u *UI) overviewPictureNow(now time.Time) pictureState {
	if u.reduceMotion || uiview.StillFrames {
		return pictureCard
	}
	p := &u.overviewPicture
	switch {
	case p.start.IsZero() || p.frame+1 < u.frameN:
		p.start = now
	case u.state.WindowAway:
		p.start = now.Add(-p.at)
	}
	p.at, p.frame = now.Sub(p.start), u.frameN
	state, left := pictureAt(p.at)
	if !u.state.WindowAway {
		u.WakeAt(now.Add(left))
	}
	return state
}

const (
	pictureHeight  unit.Dp = 104
	picturePad     unit.Dp = 8
	pictureGap     unit.Dp = 6
	pictureCardPad unit.Dp = 10
)

const (
	pictureTask     = "fix the login redirect"
	pictureQuestion = "Which redirect should win after SSO?"
)

func (u *UI) drawOverviewPicture(gtx layout.Context) layout.Dimensions {
	state := u.overviewPictureNow(gtx.Now)
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(pictureHeight))
	return kit.LabelledBox(pictureStates[state], func(gtx layout.Context) layout.Dimensions {
		kit.FillRoundRect(gtx, size, windowview.OvGround(), gtx.Dp(theme.Radius))
		u.pictureBoard(gtx, size, state)
		if state == pictureCard {
			u.pictureFront(gtx, size)
		}
		return layout.Dimensions{Size: size}
	})(gtx)
}

func (u *UI) pictureBoard(gtx layout.Context, size image.Point, state pictureState) {
	pad, gap, rad := gtx.Dp(picturePad), gtx.Dp(pictureGap), gtx.Dp(theme.Radius)
	tile := image.Pt((size.X-2*pad-gap)/2, (size.Y-2*pad-gap)/2)
	dot, bar := gtx.Dp(theme.Dot), gtx.Dp(4)
	ground := theme.TerminalOf(u.TerminalModeNow()).BG
	for i, titled := range [...]int{58, 44, 36, 52} {
		at := image.Pt(pad+i%2*(tile.X+gap), pad+i/2*(tile.Y+gap))
		r := image.Rectangle{Min: at, Max: at.Add(tile)}
		kit.FillRoundRectAt(gtx, r, theme.Border, rad)
		kit.FillRoundRectAt(gtx, r.Inset(gtx.Dp(1)), ground, rad-gtx.Dp(1))
		status := core.Working
		if i == 0 && state != pictureWorks {
			status = core.Blocked
		}
		mark := at.Add(image.Pt(pad, pad))
		func() {
			defer op.Offset(mark).Push(gtx.Ops).Pop()
			u.Dot(gtx, status, false)
		}()
		x, y := mark.X+dot+gtx.Dp(6), mark.Y+(dot-bar)/2
		kit.FillRoundRectAt(gtx, image.Rect(x, y, x+tile.X*titled/100, y+bar), theme.TextFaint, bar/2)
		if state == pictureCard {
			kit.FillRoundRectAt(gtx, r, windowview.OvVeil(), rad)
		}
	}
}

func (u *UI) pictureFront(gtx layout.Context, size image.Point) {
	in, pad := gtx.Dp(22), gtx.Dp(pictureCardPad)
	waits := theme.StatusColor(core.Blocked)
	small := func(words string, c kit.Colour) layout.Widget {
		l := u.Label(theme.FontUI, theme.TextSizeSmall, c, words)
		l.MaxLines = 1
		return l.Layout
	}
	m := op.Record(gtx.Ops)
	cgtx := gtx
	cgtx.Constraints = layout.Constraints{Min: image.Pt(size.X-2*in-2*pad, 0), Max: image.Pt(size.X-2*in-2*pad, size.Y)}
	dims := layout.Flex{Axis: layout.Vertical}.Layout(cgtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.Dot(gtx, core.Blocked, false) }),
				layout.Rigid(layout.Spacer{Width: 6}.Layout),
				layout.Flexed(1, small(pictureTask, theme.Text)),
				layout.Rigid(small("1 of 1", theme.TextDim)),
			)
		}),
		kit.Vspace(5),
		layout.Rigid(small("a question", waits)),
		kit.Vspace(2),
		layout.Rigid(small(pictureQuestion, theme.Text)),
	)
	words := m.Stop()
	h := dims.Size.Y + 2*pad
	card := image.Rect(in, (size.Y-h)/2, size.X-in, (size.Y-h)/2+h)
	rad, line := gtx.Dp(theme.Radius), gtx.Dp(1)
	kit.FillRoundRectAt(gtx, card, kit.SurfaceEdge(), rad)
	kit.FillRoundRectAt(gtx, card.Inset(line), theme.BlockedTint, rad-line)
	defer op.Offset(card.Min.Add(image.Pt(pad, pad))).Push(gtx.Ops).Pop()
	words.Add(gtx.Ops)
}
