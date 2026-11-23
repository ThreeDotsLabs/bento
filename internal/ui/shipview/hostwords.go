package shipview

import (
	"gioui.org/layout"
	"gioui.org/text"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *ShipView) HostOf(wt core.ID) forge.HostView { return uiview.HostOf(u.Pulls(), wt) }

func (u *ShipView) WordsOf(wt core.ID) forge.Words { return u.HostOf(wt).Words }

func (u *ShipView) hostOfSpace(id core.ID) forge.HostView {
	if sp, ok := u.State().Space(id); ok && len(sp.Worktrees) > 0 {
		return u.HostOf(sp.Worktrees[0].ID)
	}
	return forge.GitHubView
}

func (u *ShipView) asWhomOn(space core.ID) string {
	h := u.hostOfSpace(space)
	if uiview.OnGitHub(h.Words) {
		return u.asWhomOnGitHub()
	}
	if sp, ok := u.State().Space(space); ok && len(sp.Worktrees) > 0 {
		if login := u.HostAuthOf(sp.Worktrees[0].ID).Login; login != "" {
			return login + " on " + h.Words.Site
		}
	}
	return "you on " + h.Words.Site
}

func (u *ShipView) HostAuthOf(wt core.ID) forge.AuthState {
	if u.Pulls() == nil {
		return forge.AuthState{}
	}
	if uiview.OnGitHub(u.WordsOf(wt)) {
		return u.Pulls().GitHubAuth()
	}
	return uiview.GitLabAuthOf(u.Pulls(), wt)
}

func (u *ShipView) signInLabel(wt core.ID) string {
	if uiview.OnGitHub(u.HostOf(wt).Words) {
		return core.GitHubSignInLabel
	}
	return uiview.GitLabTokenLabel
}

func (u *ShipView) StartSignIn(wt core.ID) {
	if uiview.OnGitHub(u.WordsOf(wt)) {
		u.StartLogin()
		return
	}
	u.OpenGitLabSignIn()
}

func signInToCreate(w forge.Words) string {
	if uiview.OnGitHub(w) {
		return signInToCreatePR
	}
	return "bento isn't signed in to " + w.Site + ": sign in first"
}

func signInWhyOn(w forge.Words, loggedIn bool) string {
	if loggedIn {
		return ""
	}
	return signInToCreate(w)
}

func openOnTitle(w forge.Words) string {
	if uiview.OnGitHub(w) {
		return ""
	}
	return uiview.OpenOn(w)
}

func (u *ShipView) hostAccountItems(wt core.ID, auth forge.AuthState) []menus.MenuItem {
	w := u.WordsOf(wt)
	if !auth.LoggedIn {
		return []menus.MenuItem{{Id: "gitlab-login", Label: u.signInLabel(wt), Action: func() { u.StartSignIn(wt) }}}
	}
	label := "Signed in to " + w.Site
	if auth.Login != "" {
		label = "Signed in to " + w.Site + " as " + auth.Login
	}
	return []menus.MenuItem{
		{Id: "gitlab-account", Label: label, Disabled: true},
		menus.Separator(),
		{Id: "gitlab-settings", Label: w.Site + " Settings…", Action: func() { u.OpenSettingsAt(uiview.PageGitLab) }},
	}
}

func (v *PullsView) layoutHostLogin(u *ShipView, gtx layout.Context, wt core.Worktree, auth forge.AuthState) layout.Dimensions {
	h := u.HostOf(wt.ID)
	if v.tokenBtn.Clicked(gtx) {
		u.OpenGitLabSignIn()
	}
	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(theme.Pad*2).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUIBold, theme.TextSize, theme.Text, uiview.UpperFirst(h.Words.PRs)+" need your "+h.Words.Site+" account")
					l.MaxLines, l.Alignment = 0, text.Middle
					return u.Area("pulls:signed-out", l.Layout)(gtx)
				}),
				kit.Vspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Button(gtx, &v.tokenBtn, "btn:gitlab-use-token", uiview.GitLabTokenLabel, true)
				}),
				kit.Vspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if auth.Err != "" {
						return u.Area("gitlab-login:error", u.Label(theme.FontUI, theme.TextSizeSmall, theme.Danger, auth.Err).Layout)(gtx)
					}
					l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, uiview.GitLabSignInWays)
					l.MaxLines, l.Alignment = 0, text.Middle
					return u.Area("gitlab-login:why", l.Layout)(gtx)
				}),
			)
		})
	})
}
