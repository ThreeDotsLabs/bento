package ui

import (
	"image/color"
	"slices"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"
)

func (u *UI) held(c *widget.Clickable, id string) bool {
	if !c.Pressed() || !c.Hovered() {
		return false
	}
	u.pressedIDs = append(u.pressedIDs, id)
	return true
}

func stateFill(rest, hover, pressed color.NRGBA, held, over bool) color.NRGBA {
	switch {
	case held:
		return pressed
	case over:
		return hover
	}
	return rest
}

func (u *UI) pressedNow(gtx layout.Context, c *widget.Clickable) (key.Modifiers, bool) {
	h := c.History()
	if len(h) == 0 {
		return 0, false
	}
	p := h[len(h)-1]
	if p.Cancelled || !p.Start.Equal(gtx.Now) || slices.Contains(u.pressTaken, c) {
		return 0, false
	}
	u.pressTaken = append(u.pressTaken, c)
	if u.pressAt.Equal(gtx.Now) {
		return u.pressMods, true
	}
	return 0, true
}

func endedPress(gtx layout.Context, c *widget.Clickable) bool {
	h := c.History()
	return len(h) > 0 && h[len(h)-1].End.Equal(gtx.Now)
}

const doubleClickDefault = 500 * time.Millisecond

func (u *UI) SetDoubleClickInterval(d time.Duration) { u.doubleClick = d }

func (u *UI) SetPinch(take func() float32) { u.pinch = take }

func (u *UI) pressCount(gtx layout.Context, key string) int {
	interval := u.doubleClick
	if interval <= 0 {
		interval = doubleClickDefault
	}
	switch {
	case key == u.lastPressKey && u.lastPressAt.Equal(gtx.Now):
		return u.lastPressN
	case key == u.lastPressKey && gtx.Now.Sub(u.lastPressAt) <= interval:
		u.lastPressN++
	default:
		u.lastPressN = 1
	}
	u.lastPressKey, u.lastPressAt = key, gtx.Now
	return u.lastPressN
}

func (u *UI) clickCount(gtx layout.Context, key string) int {
	if key == u.lastPressKey && u.lastPressAt.Equal(gtx.Now) {
		u.lastPressN++
		return u.lastPressN
	}
	return u.pressCount(gtx, key)
}
