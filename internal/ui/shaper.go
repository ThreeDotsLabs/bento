package ui

import "gioui.org/text"

func (u *UI) SetShaper(sh *text.Shaper) {
	u.Th.Shaper = sh
}
