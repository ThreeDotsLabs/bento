package ui

import (
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
)

func (u *UI) ComingWorktrees(sp *core.Space) int {
	n := 0
	for i := range u.state.Notices {
		if windowview.ComingOf(&u.state.Notices[i], sp) {
			n++
		}
	}
	return n
}

func (u *UI) ComingRows(rows []uiview.TreeRow, sp *core.Space, idx int) []uiview.TreeRow {
	for i := range u.state.Notices {
		if windowview.ComingOf(&u.state.Notices[i], sp) {
			rows = append(rows, uiview.TreeRow{Space: sp, Index: idx, Coming: true, N: int32(i)})
		}
	}
	return rows
}
