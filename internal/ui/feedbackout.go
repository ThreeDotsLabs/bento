package ui

import (
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *UI) feedbackSignedOut(gtx layout.Context) layout.Dimensions {
	v := &u.fb
	if u.pulls != nil && !u.pulls.GitHubAuth().Checked {
		return kit.LabelledBox(feedbackID+":checking", u.Label(theme.FontUI, theme.TextSize, theme.TextDim, "Reading your GitHub sign-in…").Layout)(gtx)
	}
	words := func(id, s string, ink bool) layout.FlexChild {
		c := theme.TextDim
		if ink {
			c = theme.Text
		}
		l := u.Label(theme.FontUI, theme.TextSize, c, s)
		l.MaxLines = 0
		return layout.Rigid(u.Area(feedbackID+":"+id, l.Layout))
	}
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, kit.LabelledBox(feedbackID+":title", u.Label(theme.FontUIBold, theme.TextSizeStopLine, theme.Text, "Share feedback on GitHub").Layout)),
				layout.Rigid(u.feedbackClose),
			)
		}),
		kit.Vspace(6),
		words("signed-out", "Reports are public issues on "+core.FeedbackRepo+". You need a GitHub account.", true),
		kit.Vspace(16),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Button(gtx, &v.btn.openIssue, feedbackID+":open-issue", "Open a New Issue on GitHub ↗", true)
				}),
				kit.Hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Button(gtx, &v.btn.signIn, feedbackID+":sign-in", core.GitHubSignInLabel, false)
				}),
			)
		}),
		kit.Vspace(10),
	}
	if u.feedbackNowWaits() {
		children = append(children, words("draft-kept", "The draft is kept. Sign in to go on.", true))
	} else {
		children = append(children, words("sign-in-why", "Sign in to write and post it here, with screenshots.", false))
	}
	if v.clipboarded {
		children = append(children, kit.Vspace(8), layout.Rigid(u.feedbackClipboard))
	}
	children = append(children, kit.Vspace(18), layout.Rigid(u.feedbackRows))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *UI) openFeedbackIssue() {
	draft := u.feedbackNow()
	draft.Title, draft.Text = "", ""
	_, body := core.FeedbackIssue(&draft, u.fb.facts.Release)
	if body != "" {
		body = "\n\n" + body
	}
	u.openFeedbackLink("", body)
}
