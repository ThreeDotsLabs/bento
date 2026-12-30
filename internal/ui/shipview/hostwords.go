package shipview

import (
	"slices"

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
	return uiview.HostOfSpace(u.Pulls(), u.State(), id)
}

func (u *ShipView) asWhomOnGitHub() string {
	if u.Pulls() != nil {
		if login := u.Pulls().GitHubAuth().Login; login != "" {
			return login + " on GitHub"
		}
	}
	return "you on GitHub"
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

func (u *ShipView) hostOfItem(it core.ApprovalItem) forge.HostView {
	return uiview.HostOfItem(u.Pulls(), u.State(), it)
}

func (u *ShipView) hostOfLink(link string) forge.HostView {
	return uiview.HostOfLink(u.Pulls(), link)
}

func (u *ShipView) itemAuth(it core.ApprovalItem) forge.AuthState {
	return uiview.ItemAuth(u.Pulls(), u.State(), it)
}

func (u *ShipView) postsAsOn(it core.ApprovalItem) string {
	site := u.hostOfItem(it).Words.Site
	if u.Pulls() == nil {
		return "as you on " + site
	}
	auth := u.itemAuth(it)
	switch {
	case auth.Login != "":
		return "as " + auth.Login + " on " + site
	case auth.LoggedIn:
		return "as you on " + site
	}
	return "as you on " + site + ", once you sign in"
}

func (u *ShipView) leavesAppTo(it core.ApprovalItem) string {
	s := it.Kind.LeavesApp()
	if s == "posts to code host" {
		return "posts to " + u.hostOfItem(it).Words.Site
	}
	return s
}

func (u *ShipView) cardSites(card core.ApprovalCard) string {
	var sites []string
	for _, it := range card.Items {
		if s := u.hostOfItem(it).Words.Site; !slices.Contains(sites, s) {
			sites = append(sites, s)
		}
	}
	return core.AndList(sites)
}

func (u *ShipView) HostAuthOf(wt core.ID) forge.AuthState {
	return uiview.HostAuthOf(u.Pulls(), wt)
}

func (u *ShipView) SignInLabelOf(wt core.ID) string {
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
	u.OpenGitLabSignIn(uiview.GitLabSignInOf(u.Pulls(), wt).Host)
}

func signInToCreate(w forge.Words) string {
	return "bento isn't signed in to " + w.Site + ": sign in first"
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
		return []menus.MenuItem{{Id: "gitlab-login", Label: u.SignInLabelOf(wt), Action: func() { u.StartSignIn(wt) }}}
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
	in := uiview.GitLabSignInOf(u.Pulls(), wt.ID)
	if v.tokenBtn.Clicked(gtx) {
		u.OpenGitLabSignIn(in.Host)
	}
	if v.glabBtn.Clicked(gtx) {
		u.Pulls().SignInWithGlab(in.Host)
	}
	if v.glabStop.Clicked(gtx) {
		u.Pulls().StopGlabSignIn(in.Host)
	}
	glab := uiview.GlabOffered(in)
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
					if !in.GlabRunning {
						return layout.Dimensions{}
					}
					return u.Area("gitlab-login:waiting", u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, uiview.GlabWaiting).Layout)(gtx)
				}),
				kit.Vspace(theme.PadSmall),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if in.GlabRunning {
						return u.Button(gtx, &v.glabStop, "btn:gitlab-glab-cancel:"+in.Host, "Cancel", false)
					}
					var children []layout.FlexChild
					if glab {
						children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if !in.GlabInstalled {
								return u.DisabledButton(gtx, "btn:gitlab-glab:"+in.Host, uiview.GlabSignInLabel, uiview.GlabMissingLine())
							}
							return u.Button(gtx, &v.glabBtn, "btn:gitlab-glab:"+in.Host, uiview.GlabLabel(in), true)
						}), kit.Hspace(theme.Pad))
					}
					children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Button(gtx, &v.tokenBtn, "btn:gitlab-use-token", uiview.GitLabTokenLabel, !glab || !in.GlabInstalled)
					}))
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
				}),
				kit.Vspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					line := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, uiview.GitLabWayLine(in))
					line.MaxLines, line.Alignment = 0, text.Middle
					if auth.Err == "" {
						return u.Area("gitlab-login:why", line.Layout)(gtx)
					}
					return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(u.Area("gitlab-login:error", u.Label(theme.FontUI, theme.TextSizeSmall, theme.Danger, auth.Err).Layout)),
						kit.Vspace(2),
						layout.Rigid(u.Area("gitlab-login:why", line.Layout)),
					)
				}),
			)
		})
	})
}
