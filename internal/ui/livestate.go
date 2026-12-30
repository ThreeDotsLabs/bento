package ui

import (
	"image"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/codeview"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) SetWindowFocused(on bool) {
	if on && !u.windowFocused {
		u.focused++
	}
	u.windowFocused, u.Term.WindowOut, u.Kit.Away = on, !on, !on
	if !on {
		u.held = heldKeys{}
	}
}

func (u *UI) SetReduceMotion(on bool) { u.reduceMotion, u.Kit.RingStill = on, on }

func (u *UI) LiveMode() string {
	switch m := u.state.Settings.LiveChanges; {
	case m != "":
		return m
	case u.reduceMotion:
		return core.LiveStatic
	}
	return core.LiveAnimated
}

func (u *UI) AgeLit(gtx layout.Context, st *uiview.LiveRow, seeing bool, mode string) float32 {
	alpha := float32(1)
	if seeing && st.Start.IsZero() {
		st.Start = gtx.Now.Add(codeview.LiveHold)
	}
	switch {
	case st.Start.IsZero():
	case mode == core.LiveStatic:
		if !gtx.Now.Before(st.Start) {
			st.Lit, st.Bar = false, true
		} else {
			u.WakeAt(st.Start)
		}
	case gtx.Now.After(st.Start):
		t := float32(gtx.Now.Sub(st.Start)) / float32(codeview.LiveFade)
		if t >= 1 {
			st.Lit, st.Bar = false, true
		} else {
			alpha = 1 - t
			u.WakeAt(gtx.Now)
		}
	default:
		u.WakeAt(st.Start)
	}
	if st.Quiet {
		alpha *= 0.35
	}
	return alpha
}

func (u *UI) UnseenDot(id string) layout.Widget {
	return kit.LabelledBox(id, func(gtx layout.Context) layout.Dimensions {
		px := gtx.Dp(6)
		kit.FillRoundRect(gtx, image.Pt(px, px), theme.Accent, px/2)
		return layout.Dimensions{Size: image.Pt(px, px)}
	})
}
