package kit

import (
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
)

type keyboardCame struct {
	state   string
	left    int
	nowhere bool
	frame   uint64
}

const keyboardLooks = 4

func (u *Kit) KeyboardComes(gtx layout.Context, place, state string, tag event.Tag) {
	if u.came == nil {
		u.came = map[string]*keyboardCame{}
	}
	c, ok := u.came[place]
	if !ok {
		c = &keyboardCame{}
		u.came[place] = c
	}
	if c.state != state || c.frame+1 < u.Strokes.Frame {
		c.state, c.left, c.nowhere = state, keyboardLooks, false
	}
	c.frame = u.Strokes.Frame
	if c.left == 0 {
		return
	}
	c.left--
	was := c.nowhere
	c.nowhere = u.KeyboardNowhere(gtx)
	if was && c.nowhere {
		c.left = 0
		u.comesLater = tag
	}
	gtx.Execute(op.InvalidateCmd{})
}

func (u *Kit) giveKeyboard(gtx layout.Context, tag event.Tag, windows bool) bool {
	if tag == nil || windows || !u.KeyboardNowhere(gtx) {
		return false
	}
	gtx.Execute(key.FocusCmd{Tag: tag})
	u.lastFocus = tag
	return true
}
