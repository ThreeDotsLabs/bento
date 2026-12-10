package uiview

import (
	"time"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
)

const IsolationSwapGuard = 400 * time.Millisecond

type IsolationButton struct {
	Verify, Stop widget.Clickable
	running      bool
	swapped      time.Time
}

func (b *IsolationButton) Pressed(gtx layout.Context, running bool) (verify, stop bool) {
	if running != b.running {
		b.running, b.swapped = running, gtx.Now
	}
	v, s := b.Verify.Clicked(gtx), b.Stop.Clicked(gtx)
	if gtx.Now.Sub(b.swapped) < IsolationSwapGuard {
		return false, false
	}
	return v && !running, s && running
}

func (b *IsolationButton) Layout(u *kit.Kit, gtx layout.Context, id, label string, primary, running bool) layout.Dimensions {
	if running {
		return u.Button(gtx, &b.Stop, id+"-stop", "Stop", false)
	}
	return u.Button(gtx, &b.Verify, id, label, primary)
}

func (b *IsolationButton) LayoutSmall(u *kit.Kit, gtx layout.Context, id, label string, running bool) layout.Dimensions {
	if running {
		return u.ButtonWith(gtx, &b.Stop, id+"-stop", kit.ButtonPlain, kit.ButtonSmall, u.ButtonLabel(kit.ButtonSmall, "Stop"))
	}
	return u.ButtonWith(gtx, &b.Verify, id, kit.ButtonPlain, kit.ButtonSmall, u.ButtonLabel(kit.ButtonSmall, label))
}
