package shipview

import (
	"cmp"
	"slices"
	"strings"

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

func (u *ShipView) hostOfItem(it core.ApprovalItem) forge.HostView {
	if it.PRWords().SiteName() != forge.GitHubWords.Site && u.Pulls() != nil {
		return u.Pulls().GitLabView()
	}
	if it.Step != nil && it.Step.Worktree != "" {
		return u.HostOf(it.Step.Worktree)
	}
	if sp := core.ID(it.Param("space")); sp != "" {
		if _, ok := u.State().Space(sp); ok {
			return u.hostOfSpace(sp)
		}
	}
	return u.hostOfLink(cmp.Or(it.Param(core.CommentParamRepo), core.PostContextOf(it.Param).OnURL))
}

func (u *ShipView) hostOfLink(link string) forge.HostView {
	host := linkHost(link)
	if host == "" || host == "github.com" || u.Pulls() == nil {
		return forge.GitHubView
	}
	return u.Pulls().GitLabView()
}

func linkHost(link string) string {
	rest, ok := strings.CutPrefix(link, "https://")
	if !ok {
		return ""
	}
	host, _, _ := strings.Cut(rest, "/")
	return host
}

func (u *ShipView) itemAuth(it core.ApprovalItem) forge.AuthState {
	if u.Pulls() == nil {
		return forge.AuthState{}
	}
	if uiview.OnGitHub(u.hostOfItem(it).Words) {
		return u.Pulls().GitHubAuth()
	}
	if sp, ok := u.State().Space(core.ID(it.Param("space"))); ok && len(sp.Worktrees) > 0 {
		return u.HostAuthOf(sp.Worktrees[0].ID)
	}
	host := linkHost(cmp.Or(it.Param(core.CommentParamRepo), core.PostContextOf(it.Param).OnURL))
	for _, in := range u.Pulls().GitLabSignIns() {
		if in.Host == host {
			return in.Auth
		}
	}
	return forge.AuthState{}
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
	if rest, ok := strings.CutPrefix(s, "posts to "); ok && rest == forge.GitHubWords.Site {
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
	u.OpenGitLabSignIn(uiview.GitLabSignInOf(u.Pulls(), wt).Host)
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
