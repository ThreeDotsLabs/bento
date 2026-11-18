package settingsview

import (
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func PrNotifyOf(st core.Settings) core.SetPRNotify {
	return core.SetPRNotify{On: !st.PRNotifyOff, Comments: !st.PRCommentsOff, Bots: st.PRBots, Reviews: !st.PRReviewsOff, Checks: !st.PRChecksOff,
		WeakChecks: st.PRWeakChecks, AfterMerge: !st.PRAfterMergeOff, ChecksPass: !st.PRChecksPassOff, AfterMergePass: !st.PRAfterMergePassOff, AfterPush: !st.PRAfterPushOff, ReviewRequests: !st.PRReviewAskOff, SoundPath: st.SoundPR}
}

func (s *SettingsState) loadPRNotify(st core.Settings) {
	c := PrNotifyOf(st)
	s.prOn.Value, s.prComments.Value, s.prBots.Value, s.prReviews.Value = c.On, c.Comments, c.Bots, c.Reviews
	s.prChecks.Value, s.prWeak.Value, s.prAfter.Value, s.prAfterPass.Value = c.Checks, c.WeakChecks, c.AfterMerge, c.AfterMergePass
	s.prAsk.Value, s.prAfterPush.Value = c.ReviewRequests, c.AfterPush
	s.prPass.Value = c.ChecksPass
}

func (s *SettingsState) prNotify() core.SetPRNotify {
	return core.SetPRNotify{On: s.prOn.Value, Comments: s.prComments.Value, Bots: s.prBots.Value, Reviews: s.prReviews.Value, Checks: s.prChecks.Value,
		WeakChecks: s.prWeak.Value, AfterMerge: s.prAfter.Value, ChecksPass: s.prPass.Value, AfterMergePass: s.prAfterPass.Value, AfterPush: s.prAfterPush.Value, ReviewRequests: s.prAsk.Value, SoundPath: strings.TrimSpace(s.prSound.Text())}
}

func (u *SettingsView) pullsPage(gtx layout.Context) layout.Dimensions {
	b := u.NewRows(uiview.PagePulls)
	u.pullsRows(b)
	return u.LayoutRows(gtx, b)
}

func (u *SettingsView) pullsRows(b *PageRows) {
	s := &u.Settings
	f := &s.fresh
	loggedIn := u.Pulls() == nil || u.Pulls().GitHubAuth().LoggedIn
	b.Group("news", "News about pull requests", nil)
	if !loggedIn {
		b.Row(LookRow{ID: "settings:pr-login", Label: "GitHub", Named: "Open Pull Requests…", Line: "bento reads pull requests after you sign in to GitHub.",
			Control: func(gtx layout.Context) layout.Dimensions {
				if s.prLogin.Clicked(gtx) {
					u.leaveSettings(func() { u.ShowToolWindow(uiview.TwPulls) })
				}
				return controls(u.PlainValue("Not signed in", true), u.smallButton(&s.prLogin, "settings:pr-login", "Open Pull Requests…"))(gtx)
			}}, "")
	}
	sw := func(key, id string, v *widget.Bool, indent bool, label, line, help string, parent string) {
		r := LookRow{ID: id, Label: label, Indent: indent, Line: line, Control: u.boolSwitch(id, v)}
		switch {
		case !loggedIn:
			r.Grey = "Read once you sign in to GitHub."
		case parent != "":
			r.Grey = "Off while " + parent + " is off."
		}
		if r.Grey != "" {
			r.Control = disabled(r.Control)
		}
		b.Row(u.macRow(key, r), help)
	}
	on := s.prOn.Value
	parentOf := func(ok bool, name string) string {
		if ok {
			return ""
		}
		return name
	}
	const news = "The pull requests you opened or a bot opened for your issue, and the ones you are asked to review, in every space. Read every 2 minutes, also while bento is in the background. Never about your own comments, or the pull request you are looking at. How the news arrives (sound, notice, system notification) and its sound are on the Notifications page."
	sw("notifications.pull_requests", "settings:pr-notify", &s.prOn, false, "Notify me about my pull requests", "", news, "")
	sw("notifications.pull_requests.comments", "settings:pr-comments", &s.prComments, true, "Comments", "On a line, in the conversation, or a review with text.", "", parentOf(on, "Notify me"))
	sw("notifications.pull_requests.bots", "settings:pr-bots", &s.prBots, true, "Also from bots", "", "Codecov, Vercel, Copilot and other accounts GitHub marks as bots.", parentOf(on && s.prComments.Value, kitIf(on, "Comments", "Notify me")))
	sw("notifications.pull_requests.reviews", "settings:pr-reviews", &s.prReviews, true, "Reviews", "Approved or changes requested; merged or closed by someone else.", "With what is still needed to merge.", parentOf(on, "Notify me"))
	sw("notifications.pull_requests.review_requests", "settings:pr-review-requests", &s.prAsk, true, "Review requested from you", "", "On someone else's pull request, when you are named as a reviewer.", parentOf(on, "Notify me"))

	b.Group("checks", "Checks", nil)
	sw("notifications.pull_requests.checks", "settings:pr-checks", &s.prChecks, false, "Checks failed on the branch", "The first failed check that blocks the merge, once per push.", "", parentOf(on, "Notify me"))
	sw("notifications.pull_requests.weak_checks", "settings:pr-weak", &s.prWeak, true, "Also checks that do not block the merge", "", "", parentOf(on && s.prChecks.Value, kitIf(on, "Checks failed on the branch", "Notify me")))
	sw("notifications.pull_requests.checks_pass", "settings:pr-checks-pass", &s.prPass, false, "Checks passed on the branch", "Once per push, when none that blocks the merge failed.", "When every check has finished.", parentOf(on, "Notify me"))
	sw("notifications.pull_requests.after_merge", "settings:pr-after-merge", &s.prAfter, false, "Checks failed after the merge", "For 60 minutes after a pull request you opened or merged lands.", "Follows the base branch.", parentOf(on, "Notify me"))
	sw("notifications.pull_requests.after_merge_pass", "settings:pr-after-merge-pass", &s.prAfterPass, true, "Also when they all pass", "", "", parentOf(on && s.prAfter.Value, kitIf(on, "Checks failed after the merge", "Notify me")))
	sw("notifications.pull_requests.after_push", "settings:pr-after-push", &s.prAfterPush, false, "Checks after a push to the default branch", "For 60 minutes after you push straight onto it: failed, and all passed.", "main, or whatever GitHub names the default branch.", parentOf(on, "Notify me"))

	b.Group("badge", "In the Spaces tree", nil)
	badgeLine := map[string]string{"numbers": "Icon, number and every mark.", "slim": "Icon and the most urgent mark."}[f.prBadge.Value]
	b.Row(u.macRow("pull_requests.badge", LookRow{ID: "settings:pr-badge", Label: "Pull request badge",
		Control: u.enumTrack("settings:pr-badge", &f.prBadge, []string{"numbers", "slim"}, []string{"Every mark", "Most urgent"}), Line: badgeLine}),
		"What a worktree's row in the Spaces tree says about its pull request. A click on the badge opens the pull request's tab. The hover card always has the number, the checks and the review.")
	suggestLine := map[string]string{
		"balloon": "One balloon per branch once the push is over, and a mark on the row until the PR exists.",
		"mark":    "The row's mark and the Pull Requests window's banner; no balloon.",
		"off":     "Create Pull Request… stays in the menus and the Pull Requests window.",
	}[f.prSuggest.Value]
	b.Row(u.macRow("pull_requests.suggest", LookRow{ID: "settings:pr-suggest", Label: "Suggest a pull request after a push",
		Control: u.enumTrack("settings:pr-suggest", &f.prSuggest, []string{"balloon", "mark", "off"}, []string{"Balloon and mark", "Mark only", "Off"}), Line: suggestLine}),
		"An agent's balloon comes when its turn ends.")
	if n := silencedCount(u.State()); n > 0 {
		b.Row(LookRow{ID: "settings:pr-suggest-silenced", Label: "Branches you silenced", Named: "Branches you silenced with Don't Suggest a PR for This Branch",
			Line: "With Don't Suggest a PR for This Branch, from their own menus.",
			Control: func(gtx layout.Context) layout.Dimensions {
				if f.clearSilenced.Clicked(gtx) {
					u.Sink().Push(core.ClearPRSuggestOff{})
				}
				return controls(u.Area("settings:pr-suggest-silenced:count", u.PlainValue(kit.Plural(n, "branch", "branches"), false)), u.smallButton(&f.clearSilenced, "settings:pr-suggest-clear", "Clear"))(gtx)
			}}, "")
		b.Entry("settings:pr-suggest-clear", "Branches you silenced with Don't Suggest a PR for This Branch")
	}
}

func kitIf(ok bool, a, b string) string {
	if ok {
		return a
	}
	return b
}

func disabled(w layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions { return w(gtx.Disabled()) }
}
