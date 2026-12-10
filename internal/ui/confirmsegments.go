package ui

import (
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (d *dialogState) segsOf(row string, n int) []widget.Clickable {
	if d.segs == nil {
		d.segs = map[string][]widget.Clickable{}
	}
	if len(d.segs[row]) != n {
		d.segs[row] = make([]widget.Clickable, n)
	}
	return d.segs[row]
}

func (u *UI) confirmSegments(d *dialogState, id string, r uiview.ConfirmRow) layout.Widget {
	segs := d.segsOf(r.Id, len(r.Segments))
	btns := make([]*widget.Clickable, len(segs))
	for i := range segs {
		btns[i] = &segs[i]
	}
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.Area(id+":value", u.Label(theme.FontUIMedium, theme.TextSize, theme.Text, r.Name).Layout)(gtx)
			}),
			kit.Hspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.Segmented(gtx, id, btns, r.Segments, r.SegmentIDs, r.Segment)
			}),
		)
	}
}

func (u *UI) updateConfirmSegments(gtx layout.Context, d *dialogState) {
	if d.confirm.OnSegment == nil {
		return
	}
	for _, r := range d.confirm.Rows {
		if len(r.Segments) == 0 {
			continue
		}
		segs := d.segsOf(r.Id, len(r.Segments))
		for i := range segs {
			if segs[i].Clicked(gtx) && i != r.Segment && i < len(r.SegmentIDs) {
				d.confirm.OnSegment(r.Id, r.SegmentIDs[i])
				return
			}
		}
	}
}
