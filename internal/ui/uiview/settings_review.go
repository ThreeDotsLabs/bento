package uiview

import (
	"gioui.org/unit"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
)

type SegLook struct {
	Track, Inset, PadX unit.Dp
	Text               unit.Sp
	TrackR, SegR       unit.Dp
	Caution            bool
}

var (
	SegRegular = SegLook{Track: kit.ControlRegular.Height(), Inset: kit.ControlInset, PadX: 11, Text: kit.ControlRegular.Words(), TrackR: kit.ControlCornerDp(kit.ControlRegular.Height()), SegR: kit.ControlPartCornerDp(kit.ControlRegular.Height())}
	SegSmall   = SegLook{Track: kit.ControlSmall.Height(), Inset: kit.ControlInset, PadX: 9, Text: kit.ControlSmall.Words(), TrackR: kit.ControlCornerDp(kit.ControlSmall.Height()), SegR: kit.ControlPartCornerDp(kit.ControlSmall.Height())}
	SegBar     = SegLook{Track: kit.ControlBar.Height(), Inset: kit.ControlInset, PadX: 8, Text: kit.ControlBar.Words(), TrackR: kit.ControlCornerDp(kit.ControlBar.Height()), SegR: kit.ControlPartCornerDp(kit.ControlBar.Height())}
)

func SegLookOf(size kit.ButtonSize) SegLook {
	if size == kit.ButtonSmall {
		return SegSmall
	}
	return SegRegular
}
