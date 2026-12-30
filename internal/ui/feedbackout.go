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
		layout.Rigid(kit.LabelledBox(feedbackID+":signed-out", func(gtx layout.Context) layout.Dimensions {
			var closes layout.Widget
			if u.feedbackBare() {
				closes = u.feedbackClose
			}
			return u.TabHeadView(gtx, kit.TabHead{ID: feedbackID, Title: "Share feedback on GitHub", Lead: "Reports are public issues on " + core.FeedbackRepo + ". You need a GitHub account.", Actions: closes})
		})),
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
	children = append(children, kit.Vspace(kit.TabSectionGap), layout.Rigid(u.feedbackRows))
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
