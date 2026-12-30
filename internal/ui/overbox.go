package ui

import (
	"image/color"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
)

func (u *UI) layoutBox(gtx layout.Context, b asksheet.Box, s *asksheet.Sheet, a *asksheet.Ask) layout.Dimensions {
	return b.Layout(&u.Kit, u.MenusOf(), gtx, s, a)
}

func (u *UI) boxAnswer(b asksheet.Button) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if b.Busy {
			return u.BusyButton(gtx, b.Click, b.ID, b.Label, b.Kind == kit.ButtonPrimary, true)
		}
		if b.Kind == kit.ButtonDanger && b.Off == "" {
			u.AddDangerID(b.ID)
		}
		return asksheet.FootButton(u.MenusOf(), b)(gtx)
	}
}

func chordContent(u *UI, label, chord string, kind kit.ButtonKind) func(color.NRGBA) layout.Widget {
	return asksheet.ButtonWords(u.MenusOf(), asksheet.Button{Label: label, Chord: chord, Kind: kind})
}
