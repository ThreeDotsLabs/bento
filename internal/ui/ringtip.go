package ui

import (
	"gioui.org/io/key"
	"gioui.org/layout"
)

func (u *UI) readRingTipKeys(gtx layout.Context) {
	u.EndTipFrame(gtx)
	live := u.RingTipLive
	u.RingTipLive = false
	if !live {
		return
	}
	const any = key.ModCtrl | key.ModAlt | key.ModShift | key.ModCommand | key.ModSuper
	for {
		if _, ok := gtx.Event(key.Filter{Optional: any}); !ok {
			break
		}
	}
}
