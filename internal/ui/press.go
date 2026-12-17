package ui

import (
	"slices"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"
)

func (u *UI) PressedNow(gtx layout.Context, c *widget.Clickable) (key.Modifiers, bool) {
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

const doubleClickDefault = 500 * time.Millisecond

func (u *UI) SetDoubleClickInterval(d time.Duration) { u.doubleClick = d }

func (u *UI) SetPinch(take func() float32) { u.pinch = take }

func (u *UI) PressCount(gtx layout.Context, key string) int {
	interval := u.doubleClick
	if interval <= 0 {
		interval = doubleClickDefault
	}
	return u.pressCountWithin(gtx, key, interval)
}

const folderDoubleClick = 250 * time.Millisecond

func (u *UI) FolderPressCount(gtx layout.Context, key string) int {
	interval := u.doubleClick
	if interval <= 0 || interval > folderDoubleClick {
		interval = folderDoubleClick
	}
	return u.pressCountWithin(gtx, key, interval)
}

func (u *UI) pressCountWithin(gtx layout.Context, key string, interval time.Duration) int {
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

func (u *UI) ClickCount(gtx layout.Context, key string) int {
	if key == u.lastPressKey && u.lastPressAt.Equal(gtx.Now) {
		u.lastPressN++
		return u.lastPressN
	}
	return u.PressCount(gtx, key)
}
