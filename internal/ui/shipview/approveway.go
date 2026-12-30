package shipview

import (
	"cmp"
	"image"
	"image/color"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type approveWay struct {
	stands bool
	left   time.Time
	width  int
	label  string
	height int
}

func (w *approveWay) justLeft(label string, now time.Time) bool {
	if label != w.label {
		return false
	}
	held, _ := uiview.JustCameForPress(w.left, now)
	return w.stands || held
}

func (u *ShipView) shipWay(c *ShipCtx) bool {
	return c.Card.Open() && !c.Behind && c.Batch == 0 && u.State().ShipBlocked(c.Card) == "" && u.ShipSignInWaits(c.Card) != ""
}

func (u *ShipView) shipSignInPress(c *ShipCtx) {
	it, ok := u.signInStep(c.Card)
	if !ok || u.CardDeaf(c.Card, c.Now) {
		return
	}
	if in := u.CardSignIn(RowWorktree(c.Card, it)); !in.Running {
		in.Do()
	}
}

func (u *ShipView) shipWayButton(gtx layout.Context, c *ShipCtx, approve, label, hint string) layout.FlexChild {
	st := c.St
	it, _ := u.signInStep(c.Card)
	in := u.CardSignIn(cmp.Or(RowWorktree(c.Card, it), c.Wt.ID))
	if st.signIn.Clicked(gtx) {
		in.Do()
	}
	kind, key := kit.ButtonPrimary, u.shipKey(c, keymap.ShipApprove)
	if u.ShipNoting(c) {
		kind = kit.ButtonPlain
	}
	if in.Running {
		kind, key = kit.ButtonPlain, ""
	}
	width := max(u.shipFootButtonW(gtx, label, hint), u.shipFootButtonW(gtx, in.Label, key))
	st.way = approveWay{stands: true, label: approve, height: st.way.height, width: width}
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.shipWideButton(gtx, &st.signIn, "ship:sign-in", in.Label, key, kind, width)
		})
	})
}

func (u *ShipView) shipFootButtonW(gtx layout.Context, label, hint string) int {
	w := u.TextWidth(gtx, theme.FontUIMedium, theme.TextSize, label) + gtx.Dp(2*kit.ButtonPadX)
	if hint != "" {
		w += gtx.Dp(uiview.ButtonHintGap) + u.TextWidth(gtx, theme.FontUI, theme.TextSize, hint)
	}
	return w
}

func (u *ShipView) shipWideButton(gtx layout.Context, c *widget.Clickable, id, label, hint string, kind kit.ButtonKind, width int) layout.Dimensions {
	spare := width - u.shipFootButtonW(gtx, label, hint)
	if spare <= 0 {
		return u.ShipButton(gtx, c, id, label, hint, kind)
	}
	if kind == kit.ButtonDanger {
		u.AddDangerID(id)
	}
	if hint != "" {
		return u.ButtonWith(gtx, c, id, kind, kit.ButtonRegular, u.wideChordContent(label, hint, kind, kit.ButtonRegular, spare))
	}
	content := u.ButtonLabel(kit.ButtonRegular, label)
	return u.ButtonWith(gtx, c, id, kind, kit.ButtonRegular, func(ink color.NRGBA) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{}.Layout(gtx, spareRoom(spare/2), layout.Rigid(content(ink)), spareRoom(spare-spare/2))
		}
	})
}

func spareRoom(px int) layout.FlexChild {
	return layout.Rigid(func(layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: image.Pt(px, 0)}
	})
}
