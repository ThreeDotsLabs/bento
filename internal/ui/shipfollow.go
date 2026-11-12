package ui

import (
	"fmt"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/github"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *UI) shipFollowConversation(gtx layout.Context, c *shipCtx) layout.Dimensions {
	n := c.card.ShipPR()
	if n == 0 {
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
	st := c.st
	if st.conv == nil {
		st.conv = &prTabView{}
		st.conv.list.Axis = layout.Vertical
	}
	return u.area("ship:follow:conversation", func(gtx layout.Context) layout.Dimensions {
		return st.conv.layout(u, gtx, c.wt, n)
	})(gtx)
}

func (u *UI) shipFollowBox(gtx layout.Context, c *shipCtx) layout.Dimensions {
	n := c.card.ShipPR()
	if u.pulls == nil || n == 0 {
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
	d, ok := u.pulls.PRDetail(c.wt.ID, n)
	if !ok || d.PR.Number != n {
		if err := u.pulls.PRDetailError(c.wt.ID, n); err != "" {
			return u.emptyHint(gtx, fmt.Sprintf("GitHub didn't answer for #%d: %s", n, err))
		}
		return u.loadingHint(gtx, fmt.Sprintf("Reading #%d…", n))
	}
	list, _ := u.pulls.PullRequests(c.wt.ID)
	st := c.st
	st.followList.Axis = layout.Vertical
	return u.area("ship:follow:box", func(gtx layout.Context) layout.Dimensions {
		return u.materialList(gtx, &st.followList, 2, func(gtx layout.Context, i int) layout.Dimensions {
			return layout.Inset{Left: 28, Right: 28, Top: 18, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(prColumn))
				if i == 0 {
					return st.followBox.standingBox(u, gtx, c.wt, d, list.Info)
				}
				return u.shipFollowAge(gtx, c, n)
			})
		})
	})(gtx)
}

func (u *UI) shipFollowAge(gtx layout.Context, c *shipCtx, n int) layout.Dimensions {
	read := u.pulls.PRDetailRead(c.wt.ID, n)
	text, warn := readAgeText(gtx.Now, read)
	if text == "" {
		return layout.Dimensions{}
	}
	ink := theme.TextDim
	if warn {
		ink = theme.CheckPending
	}
	l := u.label(theme.FontUI, theme.TextSizeSmall, ink, "read "+text+" · live while this tab is in front")
	l.MaxLines = 1
	return u.area("ship:follow:read", l.Layout)(gtx)
}

func (u *UI) shipCheckFailed(c *shipCtx) bool {
	p := u.shipPROf(c)
	if !p.read || p.merged || p.closed {
		return false
	}
	for _, ch := range github.Latest(p.detail.Checks) {
		if ch.Required && github.CheckOutcome(ch) == "FAILURE" {
			return true
		}
	}
	return false
}

func (u *UI) shipRefusedPush(gtx layout.Context, c *shipCtx, it core.ApprovalItem, id string) (right, under layout.Widget) {
	oid := it.Out["refused_commit"]
	undo := c.st.followBox.link("refused:undo")
	send := c.st.followBox.link("refused:send")
	facts := "bento's push of " + c.wt.Branch + " was refused by GitHub: " + it.Error
	agent := u.callerOf(c.card)
	if undo.Clicked(gtx) {
		u.sink.Push(core.UndoCommit{WorktreeID: c.wt.ID, OID: oid})
	}
	if send.Clicked(gtx) {
		u.openPRSend(c.wt.ID, agent, prSendFrom{text: facts, one: true})
	}
	right = func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.buttonWith(gtx, undo, id+":undo-commit", buttonPlain, buttonSmall, u.buttonLabel(buttonSmall, "Undo Commit"))
			}),
			hspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.buttonWith(gtx, send, id+":send", buttonPlain, buttonSmall, u.buttonLabel(buttonSmall, "Send to Agent…"))
			}),
		)
	}
	ps, ok := u.prSends[c.wt.ID]
	if ok && ps.open && ps.from.text == facts {
		w := c.wt
		under = func(gtx layout.Context) layout.Dimensions { return u.prSendBody(gtx, w, ps, true) }
	}
	return right, under
}
