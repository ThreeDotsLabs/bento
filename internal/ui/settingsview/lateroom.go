package settingsview

import (
	"time"

	"gioui.org/layout"
	"gioui.org/unit"
)

type lateRoom struct {
	since time.Time
	tall  int
	kept  bool
}

const lateRoomAfter = 500 * time.Millisecond

func (r *lateRoom) layout(gtx layout.Context, looking bool, least unit.Dp, w layout.Widget) layout.Dimensions {
	dims := w(gtx)
	if looking {
		if r.since.IsZero() {
			r.since = gtx.Now
		}
		r.tall = max(dims.Size.Y, gtx.Dp(least))
		r.kept = gtx.Now.Sub(r.since) >= lateRoomAfter
	} else {
		r.since = time.Time{}
	}
	if looking || r.kept {
		dims.Size.Y = max(dims.Size.Y, r.tall)
	}
	return dims
}
