package kit

import (
	"gioui.org/io/event"
	"gioui.org/layout"
)

func (u *Kit) NoteKeyRow() { u.keyRows++ }

func (u *Kit) BeginKeyCatch() (rows, rung int) {
	u.catching++
	return u.keyRows, len(u.rung)
}

func (u *Kit) EndKeyCatch(gtx layout.Context, rows, rung int) (has bool, tag event.Tag) {
	u.catching--
	has = u.keyRows > rows
	for _, t := range u.rung[rung:] {
		if gtx.Source.Focused(t) {
			has, tag = true, t
		}
	}
	clear(u.rung[rung:])
	u.rung = u.rung[:rung]
	return has, tag
}
