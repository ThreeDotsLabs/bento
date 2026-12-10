package shipview

import (
	"gioui.org/layout"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *ShipView) shipFollowConversation(gtx layout.Context, c *ShipCtx) layout.Dimensions {
	n := c.Card.ShipPR()
	if n == 0 {
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
	st := c.St
	if st.conv == nil {
		st.conv = &PrTabView{}
		st.conv.List.Axis = layout.Vertical
	}
	st.conv.sendWords, st.conv.sendDo = "", nil
	if c.Tab == "" {
		st.conv.sendWords, st.conv.sendDo, _ = u.ShipOverviewPRHead()
	}
	st.conv.noLines = c.Tab == ""
	return u.Area("ship:follow:conversation", func(gtx layout.Context) layout.Dimensions {
		return st.conv.Layout(u, gtx, c.Wt, n)
	})(gtx)
}

func (u *ShipView) shipFollowBox(gtx layout.Context, c *ShipCtx) layout.Dimensions {
	n := c.Card.ShipPR()
	if u.Pulls() == nil || n == 0 {
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
	d, ok := u.Pulls().PRDetail(c.Wt.ID, n)
	if !ok || d.PR.Number != n {
		if err := u.Pulls().PRDetailError(c.Wt.ID, n); err != "" {
			return u.EmptyHint(gtx, err)
		}
		return u.LoadingHint(gtx, "Reading "+u.WordsOf(c.Wt.ID).Ref(n)+"…", kit.Load{What: u.WordsOf(c.Wt.ID).Site + " is reading " + u.WordsOf(c.Wt.ID).Ref(n), Op: "load/pr"})
	}
	list, _ := u.Pulls().PullRequests(c.Wt.ID)
	st := c.St
	st.followList.Axis = layout.Vertical
	return u.Area("ship:follow:box", func(gtx layout.Context) layout.Dimensions {
		return u.MaterialList(gtx, &st.followList, 2, func(gtx layout.Context, i int) layout.Dimensions {
			return layout.Inset{Left: 28, Right: 28, Top: 18, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(prColumn))
				if i == 0 {
					return st.followBox.standingBox(u, gtx, c.Wt, d, list.Info)
				}
				return u.shipFollowAge(gtx, c, n)
			})
		})
	})(gtx)
}

func (u *ShipView) shipFollowAge(gtx layout.Context, c *ShipCtx, n int) layout.Dimensions {
	read := u.Pulls().PRDetailRead(c.Wt.ID, n)
	text, warn := ReadAgeText(gtx.Now, read)
	if text == "" {
		return layout.Dimensions{}
	}
	ink := theme.TextDim
	if warn {
		ink = theme.CheckPending
	}
	l := u.Label(theme.FontUI, theme.TextSizeSmall, ink, "read "+text+" · live while this tab is in front")
	l.MaxLines = 1
	return u.Area("ship:follow:read", l.Layout)(gtx)
}

func (u *ShipView) shipCheckFailed(c *ShipCtx) bool {
	p := u.shipPROf(c)
	if !p.read || p.merged || p.closed {
		return false
	}
	for _, ch := range forge.Latest(p.detail.Checks) {
		if ch.Required && forge.CheckOutcome(ch) == "FAILURE" {
			return true
		}
	}
	return false
}

func (u *ShipView) shipRefusedPush(gtx layout.Context, c *ShipCtx, it core.ApprovalItem, id string) (right, under layout.Widget) {
	oid := it.Out["refused_commit"]
	undo := c.St.followBox.link("refused:undo")
	send := c.St.followBox.link("refused:send")
	facts := "bento's push of " + c.Wt.Branch + " was refused by " + u.WordsOf(c.Wt.ID).Site + ": " + it.Error
	agent := u.CallerOf(c.Card)
	if undo.Clicked(gtx) {
		u.Sink().Push(core.UndoCommit{WorktreeID: c.Wt.ID, OID: oid})
	}
	if send.Clicked(gtx) {
		u.OpenPRSend(c.Wt.ID, "", uiview.PrSendFrom{Text: facts, One: true, By: agent})
	}
	right = func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.ButtonWith(gtx, undo, id+":undo-commit", kit.ButtonPlain, kit.ButtonSmall, u.ButtonLabel(kit.ButtonSmall, "Undo Commit"))
			}),
			kit.Hspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.ButtonWith(gtx, send, id+":send", kit.ButtonPlain, kit.ButtonSmall, u.ButtonLabel(kit.ButtonSmall, "Send to Agent…"))
			}),
		)
	}
	ps, ok := u.PrSends()[c.Wt.ID]
	if ok && ps.Open && ps.From.Text == facts {
		w := c.Wt
		under = func(gtx layout.Context) layout.Dimensions { return u.PrSendBody(gtx, w, ps, true) }
	}
	return right, under
}
