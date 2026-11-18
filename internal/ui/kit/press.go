package kit

import (
	"image/color"

	"gioui.org/widget"
)

func (u *Kit) Held(c *widget.Clickable, id string) bool {
	if !c.Pressed() || !c.Hovered() {
		return false
	}
	u.PressedIDs = append(u.PressedIDs, id)
	return true
}

func StateFill(rest, hover, pressed color.NRGBA, held, over bool) color.NRGBA {
	switch {
	case held:
		return pressed
	case over:
		return hover
	}
	return rest
}
