//go:build !darwin

package titlebar

import (
	"image/color"

	"gioui.org/io/event"
	"gioui.org/unit"
)

const Supported = false

func Unify(uintptr, color.NRGBA, bool, unit.Dp) {}

func ViewOf(event.Event) (uintptr, bool) { return 0, false }
