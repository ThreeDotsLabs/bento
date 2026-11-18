package kit

import (
	"image"
	"time"

	"gioui.org/f32"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type Kit struct {
	Quiet           bool
	Th              *theme.Theme
	Strokes         Strokes
	HintOf          func(keymap.Action) string
	ModalOf         func() string
	Tags            map[string]*int
	TipWarmUntil    time.Time
	StickyTip       *Tooltip
	PressedIDs      []string
	PrimaryIDs      []string
	Tinted          []TintedButton
	Wake, WakeGiven time.Time
	Tips            map[string]*Tooltip
	WinSize         image.Point
	PointerAt       f32.Point
	TipProbe        TipProbe
}
