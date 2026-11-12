package ui

import (
	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

func layoutList(gtx layout.Context, l *layout.List, n int, row layout.ListElement) layout.Dimensions {
	done := false
	defer func() {
		if !done {
			restartList(l)
		}
	}()
	dims := l.Layout(gtx, n, row)
	done = true
	return dims
}

func (u *UI) materialList(gtx layout.Context, l *widget.List, n int, row layout.ListElement) layout.Dimensions {
	done := false
	defer func() {
		if !done {
			restartList(&l.List)
		}
	}()
	dims := material.List(u.th.Theme, l).Layout(gtx, n, row)
	done = true
	return dims
}

func restartList(l *layout.List) {
	*l = layout.List{
		Axis:          l.Axis,
		ScrollToEnd:   l.ScrollToEnd,
		Alignment:     l.Alignment,
		ScrollAnyAxis: l.ScrollAnyAxis,
		Gap:           l.Gap,
		Position:      l.Position,
	}
}
