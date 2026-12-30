package shipview

import (
	"hash/maphash"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type footArrival struct {
	at      time.Time
	pointer f32.Point
	frame   uint64
	sum     uint64
}

var footSeed = maphash.MakeSeed()

func (u *ShipView) footCame(c *ShipCtx) {
	f := &c.St.foot
	var h maphash.Hash
	h.SetSeed(footSeed)
	h.WriteString(string(c.Card.State))
	h.WriteString(u.ShipSignInWaits(c.Card))
	for i := range c.Card.Items {
		if c.Card.Items[i].Off {
			h.WriteByte(1)
		} else {
			h.WriteByte(0)
		}
	}
	h.WriteByte(byte(min(c.Batch, 255)))
	sum := h.Sum64()
	if sum != f.sum || f.frame+1 < u.Strokes.Frame {
		f.at, f.pointer, f.sum = c.Now, u.PointerAt, sum
	}
	f.frame = u.Strokes.Frame
}

func (u *ShipView) footHoldsPresses(gtx layout.Context, c *ShipCtx) {
	f := &c.St.foot
	held, _ := uiview.JustCameForPress(f.at, c.Now)
	if !held || u.PointerAt != f.pointer {
		return
	}
	st, w := c.St, u.CardWidgets(c.Card.ID)
	for _, b := range [...]*widget.Clickable{&st.Reject, &st.AsIs, &st.SSO, &st.LookAgain, &st.leaveOut, &st.signIn, &st.closeTab, &st.pullUndo,
		&w.Approve, &w.Send, &w.SendBack, &w.Cont, &w.Dismiss, &w.Skip, &w.Retry, &w.StopWay, &w.CancelRow, &w.Moments.Undo} {
		if b.Clicked(gtx) && !b.Hovered() {
			b.Click()
		}
	}
}
