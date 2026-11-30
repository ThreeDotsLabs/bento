package kit

import (
	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

func (u *Kit) MaterialList(gtx layout.Context, l *widget.List, n int, row layout.ListElement) layout.Dimensions {
	done := false
	defer func() {
		if !done {
			RestartList(&l.List)
		}
	}()
	dims := material.List(u.Th.Theme, l).Layout(gtx, n, row)
	done = true
	return dims
}

func (u *Kit) OverlayList(gtx layout.Context, l *widget.List, n int, row layout.ListElement) layout.Dimensions {
	done := false
	defer func() {
		if !done {
			RestartList(&l.List)
		}
	}()
	ls := material.List(u.Th.Theme, l)
	ls.AnchorStrategy = material.Overlay
	dims := ls.Layout(gtx, n, row)
	done = true
	return dims
}

func RestartList(l *layout.List) {
	*l = layout.List{
		Axis:          l.Axis,
		ScrollToEnd:   l.ScrollToEnd,
		Alignment:     l.Alignment,
		ScrollAnyAxis: l.ScrollAnyAxis,
		Gap:           l.Gap,
		Position:      l.Position,
	}
}

func LayoutList(gtx layout.Context, l *layout.List, n int, row layout.ListElement) layout.Dimensions {
	done := false
	defer func() {
		if !done {
			RestartList(l)
		}
	}()
	dims := l.Layout(gtx, n, row)
	done = true
	return dims
}
