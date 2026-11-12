package ui

import (
	"strings"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func prNotifyOf(st core.Settings) core.SetPRNotify {
	return core.SetPRNotify{On: !st.PRNotifyOff, Comments: !st.PRCommentsOff, Bots: st.PRBots, Reviews: !st.PRReviewsOff, Checks: !st.PRChecksOff,
		WeakChecks: st.PRWeakChecks, AfterMerge: !st.PRAfterMergeOff, ChecksPass: !st.PRChecksPassOff, AfterMergePass: !st.PRAfterMergePassOff, AfterPush: !st.PRAfterPushOff, ReviewRequests: !st.PRReviewAskOff, SoundPath: st.SoundPR}
}

func (s *settingsState) loadPRNotify(st core.Settings) {
	c := prNotifyOf(st)
	s.prOn.Value, s.prComments.Value, s.prBots.Value, s.prReviews.Value = c.On, c.Comments, c.Bots, c.Reviews
	s.prChecks.Value, s.prWeak.Value, s.prAfter.Value, s.prAfterPass.Value = c.Checks, c.WeakChecks, c.AfterMerge, c.AfterMergePass
	s.prAsk.Value, s.prAfterPush.Value = c.ReviewRequests, c.AfterPush
	s.prPass.Value = c.ChecksPass
}

func (s *settingsState) prNotify() core.SetPRNotify {
	return core.SetPRNotify{On: s.prOn.Value, Comments: s.prComments.Value, Bots: s.prBots.Value, Reviews: s.prReviews.Value, Checks: s.prChecks.Value,
		WeakChecks: s.prWeak.Value, AfterMerge: s.prAfter.Value, ChecksPass: s.prPass.Value, AfterMergePass: s.prAfterPass.Value, AfterPush: s.prAfterPush.Value, ReviewRequests: s.prAsk.Value, SoundPath: strings.TrimSpace(s.prSound.Text())}
}

func (u *UI) pullsPage(gtx layout.Context) layout.Dimensions {
	b := u.newRows(pagePulls)
	u.pullsRows(b)
	return u.layoutRows(gtx, b)
}

func (u *UI) pullsRows(b *pageRows) {
	s := &u.settings
	f := &s.fresh
	loggedIn := u.pulls == nil || u.pulls.GitHubAuth().LoggedIn
	b.section("news", "News about pull requests")
	b.note("The pull requests you opened or a bot opened for your issue, and the ones you are asked to review, in every space. Read every 2 minutes, also while bento is in the background. Never about your own comments, or the pull request you are looking at.")
	if !loggedIn {
		b.widget(8, func(gtx layout.Context) layout.Dimensions {
			if s.prLogin.Clicked(gtx) {
				u.leaveSettings(func() { u.showToolWindow(twPulls) })
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, u.area("settings:pr-login-hint", u.label(theme.FontUI, theme.TextSizeNote, theme.Text, "bento reads pull requests after you sign in to GitHub.").Layout)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.button(gtx, &s.prLogin, "settings:pr-login", "Open Pull Requests…", false)
				}),
			)
		})
		b.entry("settings:pr-login", "Open Pull Requests…")
	}
	sw := func(id string, v *widget.Bool, indent unit.Dp, label, hint string, live bool) {
		b.widget(4, func(gtx layout.Context) layout.Dimensions {
			if !live {
				gtx = gtx.Disabled()
			}
			return layout.Inset{Left: indent}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				children := []layout.FlexChild{layout.Rigid(u.checkbox(id, v, label))}
				if hint != "" {
					children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: underLabel}.Layout(gtx, u.noteColour(hint, theme.TextDim))
					}))
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
			})
		})
		b.found(id, label, hint)
	}
	on := loggedIn && s.prOn.Value
	sw("settings:pr-notify", &s.prOn, 0, "Notify me about my pull requests", "", loggedIn)
	sw("settings:pr-comments", &s.prComments, 22, "Comments", "On a line, in the conversation, or a review with text.", on)
	sw("settings:pr-bots", &s.prBots, 44, "Also from bots", "Codecov, Vercel, Copilot and other accounts GitHub marks as bots.", on && s.prComments.Value)
	sw("settings:pr-reviews", &s.prReviews, 22, "Reviews", "Approved or changes requested, with what is still needed to merge; merged or closed by someone else.", on)
	sw("settings:pr-checks", &s.prChecks, 22, "Checks failed on the branch", "The first failed check that blocks the merge, once per push.", on)
	sw("settings:pr-weak", &s.prWeak, 44, "Also checks that do not block the merge", "", on && s.prChecks.Value)
	sw("settings:pr-checks-pass", &s.prPass, 22, "Checks passed on the branch", "Once per push, when every check has finished and none that blocks the merge failed.", on)
	sw("settings:pr-after-merge", &s.prAfter, 22, "Checks failed after the merge", "Follows the base branch for 60 minutes after a pull request you opened or merged lands.", on)
	sw("settings:pr-after-merge-pass", &s.prAfterPass, 44, "Also when they all pass", "", on && s.prAfter.Value)
	sw("settings:pr-after-push", &s.prAfterPush, 22, "Checks after a push to the default branch", "Follows the commit you push straight onto main (or whatever GitHub names the default branch) for 60 minutes: failed, and all passed.", on)
	sw("settings:pr-review-requests", &s.prAsk, 22, "Review requested from you", "On someone else's pull request, when you are named as a reviewer.", on)
	b.aside("How the news arrives (sound, notice, system notification) and its sound are on the Notifications page.")

	b.section("badge", "Pull request badge")
	b.note("What a worktree's row in the Spaces tree says about its pull request.")
	b.radio("settings:pr-badge:numbers", &f.prBadge, "numbers", "Icon, number and every mark")
	b.radio("settings:pr-badge:slim", &f.prBadge, "slim", "Icon and the most urgent mark")
	b.aside("A click on the badge opens the pull request's tab. The hover card always has the number, the checks and the review.")

	b.section("suggest", "Suggest a pull request after a push")
	b.radio("settings:pr-suggest:balloon", &f.prSuggest, "balloon", "Balloon and mark")
	b.hint("One balloon per branch once the push is over (an agent's when its turn ends), and a mark on the row until the PR exists.")
	b.radio("settings:pr-suggest:mark", &f.prSuggest, "mark", "Mark only")
	b.hint("The row's mark and the Pull Requests window's banner; no balloon.")
	b.radio("settings:pr-suggest:off", &f.prSuggest, "off", "Off")
	b.hint("Create Pull Request… stays in the menus and the Pull Requests window.")
	b.widget(0, func(gtx layout.Context) layout.Dimensions { return u.silencedBranches(gtx, f) })
	b.entry("settings:pr-suggest-clear", "Branches you silenced with Don't Suggest a PR for This Branch")

	b.widget(12, layout.Spacer{}.Layout)
}
