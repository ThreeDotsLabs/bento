package shipview

import (
	"cmp"
	"slices"
	"strings"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *ShipView) signInStep(card core.ApprovalCard) (core.ApprovalItem, bool) {
	if !card.Open() || u.Pulls() == nil {
		return core.ApprovalItem{}, false
	}
	for _, it := range card.Items {
		if u.lacksSignIn(it) {
			return it, true
		}
	}
	return core.ApprovalItem{}, false
}

func (u *ShipView) lacksSignIn(it core.ApprovalItem) bool {
	if it.Kind != core.KindOpenPR || it.Off || it.Result == core.ResultDone {
		return false
	}
	auth := u.rowAuth(it)
	return auth.Checked && !auth.LoggedIn
}

func (u *ShipView) rowAuth(it core.ApprovalItem) forge.AuthState {
	if it.Step != nil && it.Step.Worktree != "" {
		return u.HostAuthOf(it.Step.Worktree)
	}
	return u.itemAuth(it)
}

func (u *ShipView) ShipRowSignIn(card core.ApprovalCard, it core.ApprovalItem) string {
	if !card.Open() || u.Pulls() == nil || !u.lacksSignIn(it) {
		return ""
	}
	return u.signInTag(it)
}

func (u *ShipView) signInTag(it core.ApprovalItem) string {
	return "needs a " + u.hostOfItem(it).Words.Site + " sign-in"
}

func (u *ShipView) signInWhy(it core.ApprovalItem) string {
	w := u.hostOfItem(it).Words
	return "The " + w.PR + " needs a " + w.Site + " sign-in"
}

func (u *ShipView) leaveOut(card core.ApprovalCard) (label string, it core.ApprovalItem, ok bool) {
	if it, ok = u.signInStep(card); !ok {
		return "", it, false
	}
	if !slices.ContainsFunc(card.Items, func(i core.ApprovalItem) bool {
		return (i.Kind == core.KindCommit || i.Kind == core.KindPush) && !i.Off && i.Result != core.ResultDone
	}) {
		return "", it, false
	}
	if uiview.OnGitHub(u.hostOfItem(it).Words) {
		return "Leave the Pull Request Out", it, true
	}
	return "Leave the Merge Request Out", it, true
}

func (u *ShipView) ShipSignInWaits(card core.ApprovalCard) string {
	it, ok := u.signInStep(card)
	if !ok {
		return ""
	}
	in := u.CardSignIn(RowWorktree(card, it))
	if in.Running {
		return in.Line
	}
	return strings.TrimSpace(u.signInWhy(it) + ". " + in.Line)
}

func (u *ShipView) shipSignInGoes(card core.ApprovalCard) string {
	it, ok := u.signInStep(card)
	if !ok {
		return ""
	}
	wt := RowWorktree(card, it)
	if in := u.CardSignIn(wt); in.Running {
		return in.Line
	}
	if uiview.OnGitHub(u.WordsOf(wt)) {
		return ""
	}
	return uiview.GitLabSignInOf(u.Pulls(), wt).Auth.Err
}

func (u *ShipView) CardSignIn(wt core.ID) uiview.CardSignIn {
	if uiview.OnGitHub(u.WordsOf(wt)) {
		return uiview.CardSignIn{Label: core.GitHubSignInLabel, Do: u.StartLogin}
	}
	in := uiview.GitLabSignInOf(u.Pulls(), wt)
	switch {
	case in.GlabRunning:
		return uiview.CardSignIn{Label: "Cancel", Line: uiview.GlabWaiting, Running: true, Do: func() { u.Pulls().StopGlabSignIn(in.Host) }}
	case uiview.GlabOffered(in) && in.GlabInstalled:
		return uiview.CardSignIn{Label: core.GitLabSignInLabel, Line: in.Auth.Err, Do: func() { u.Pulls().SignInWithGlab(in.Host) }}
	}
	return uiview.CardSignIn{Label: uiview.GitLabTokenLabel, Line: uiview.GitLabWayLine(in), Do: func() {
		u.OpenGitLabSignIn(in.Host)
		u.BackOnceSignedIn(wt)
	}}
}

func (u *ShipView) ShipSignInButton(card core.ApprovalCard) (uiview.FootButton, bool) {
	it, ok := u.signInStep(card)
	if !ok {
		return uiview.FootButton{}, false
	}
	wt := RowWorktree(card, it)
	in := u.CardSignIn(wt)
	return uiview.FootButton{Name: uiview.ShipSignInName, Label: in.Label, Do: in.Do}, true
}

func RowWorktree(card core.ApprovalCard, it core.ApprovalItem) core.ID {
	if it.Step != nil && it.Step.Worktree != "" {
		return it.Step.Worktree
	}
	return cmp.Or(core.ID(it.Param("worktree")), card.ShipFor())
}

func (u *ShipView) saySignInWaits(card core.ApprovalCard, it core.ApprovalItem) {
	n := core.Notice{Title: u.signInWhy(it), Info: true, Open: core.GitHubLogin{}, OpenLabel: core.GitHubSignInLabel}
	if !uiview.OnGitHub(u.hostOfItem(it).Words) {
		n.Open, n.OpenLabel = core.OpenGitLabSettings{}, core.GitLabSignInLabel
	}
	u.Sink().Push(core.AddNotice{Notice: n})
}

func (u *ShipView) shipSignInFoot(gtx layout.Context, c *ShipCtx, why string) layout.Dimensions {
	it, _ := u.signInStep(c.Card)
	wt := cmp.Or(RowWorktree(c.Card, it), c.Wt.ID)
	in := u.CardSignIn(wt)
	if c.Batch == 0 {
		sentence := func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.Pad, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeNote, theme.Batch, why)
				l.MaxLines = 3
				return u.Area("ship:sign-in-waits", l.Layout)(gtx)
			})
		}
		label, it, ok := u.leaveOut(c.Card)
		if !ok {
			return sentence(gtx)
		}
		if c.St.leaveOut.Clicked(gtx) {
			u.Sink().Push(core.ToggleApprovalItem{CardID: c.Card.ID, ItemID: it.ID, Off: true})
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, sentence),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.ShipButton(gtx, &c.St.leaveOut, "ship:leave-out", label, "", kit.ButtonPlain)
			}),
		)
	}
	if c.St.signIn.Clicked(gtx) {
		in.Do()
	}
	return layout.Inset{Left: theme.Pad, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeNote, theme.Batch, why)
				l.MaxLines = 3
				return u.Area("ship:sign-in-waits", l.Layout)(gtx)
			}),
			kit.Hspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.SmallButton(gtx, &c.St.signIn, "ship:sign-in", in.Label, false)
			}),
		)
	})
}
