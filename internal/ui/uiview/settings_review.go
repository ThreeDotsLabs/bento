package uiview

import (
	"gioui.org/unit"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type SegLook struct {
	Track, Inset, PadX unit.Dp
	Text               unit.Sp
	TrackR, SegR       unit.Dp
}

var (
	SegRegular = SegLook{Inset: 3, PadX: 10, Text: theme.TextSizeNote, TrackR: 6, SegR: 4}
	SegSmall   = SegLook{Track: 22, Inset: 2, PadX: 8, Text: theme.TextSizeSmall, TrackR: 5, SegR: 3}
)

func SegLookOf(size kit.ButtonSize) SegLook {
	if size == kit.ButtonSmall {
		return SegSmall
	}
	return SegRegular
}
