package settingsview

import (
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type gitlabSettings struct {
	seeded              bool
	token, send, create widget.Clickable
	signOut             map[string]*widget.Clickable
	tokenOpen           bool
	focus               bool
	address, value      widget.Editor
}

const gitlabDefaultAddress = "https://gitlab.com"

func (s *gitlabSettings) seed() {
	if s.seeded {
		return
	}
	s.seeded = true
	s.signOut = map[string]*widget.Clickable{}
	s.address.SingleLine, s.address.Submit = true, true
	s.value.SingleLine, s.value.Submit, s.value.Mask = true, true, '•'
}

func gitlabAddress(s *gitlabSettings) string {
	if a := strings.TrimSpace(s.address.Text()); a != "" {
		return a
	}
	return gitlabDefaultAddress
}

func (u *SettingsView) OpenGitLabSignIn() {
	u.OpenSettingsAt(uiview.PageGitLab)
	s := &u.Settings.gitlab
	s.seed()
	s.tokenOpen, s.focus = true, true
}

func (u *SettingsView) gitlabPage(gtx layout.Context) layout.Dimensions {
	s := &u.Settings.gitlab
	s.seed()
	if s.token.Clicked(gtx) {
		s.tokenOpen = !s.tokenOpen
		s.focus = s.tokenOpen
	}
	if s.create.Clicked(gtx) && u.Pulls() != nil {
		u.Pulls().OpenURL(gitlabTokenPage(gitlabAddress(s)))
	}
	submitted := false
	for _, ed := range []*widget.Editor{&s.address, &s.value} {
		for {
			ev, ok := ed.Update(gtx)
			if !ok {
				break
			}
			if _, ok := ev.(widget.SubmitEvent); ok {
				submitted = true
			}
		}
	}
	if (s.send.Clicked(gtx) || submitted) && s.tokenOpen && u.Pulls() != nil && gitlabTokenWhy(s) == "" {
		u.Pulls().SignInWithToken(gitlabAddress(s), strings.TrimSpace(s.value.Text()))
		s.value.SetText("")
		s.tokenOpen = false
	}
	if u.Pulls() != nil {
		for host, c := range s.signOut {
			if c.Clicked(gtx) {
				u.Pulls().SignOutHost(host)
			}
		}
	}
	if s.focus && s.tokenOpen {
		s.focus = false
		gtx.Execute(key.FocusCmd{Tag: &s.value})
	}
	b := u.NewRows(uiview.PageGitLab)
	u.gitlabRows(b)
	return u.LayoutRows(gtx, b)
}

func gitlabTokenPage(address string) string {
	base := strings.TrimRight(strings.TrimSpace(address), "/")
	if !strings.Contains(base, "://") {
		base = "https://" + base
	}
	return base + "/-/user_settings/personal_access_tokens?name=bento&scopes=api"
}

func gitlabTokenWhy(s *gitlabSettings) string {
	if strings.TrimSpace(s.value.Text()) == "" {
		return "Paste a token first"
	}
	return ""
}

func (u *SettingsView) gitlabRows(b *PageRows) {
	s := &u.Settings.gitlab
	s.seed()
	view := forge.HostView{Words: forge.Words{Site: "GitLab"}}
	var ins []forge.HostSignIn
	if u.Pulls() != nil {
		view = u.Pulls().GitLabView()
		ins = u.Pulls().GitLabSignIns()
	}
	b.Group("gitlab-account", "GitLab sign-ins on this Mac", nil)
	for _, in := range ins {
		b.Row(u.gitlabHostRow(s, in), "bento reads merge requests, opens them and merges with this sign-in. A push goes with git's own credentials.")
	}
	b.Row(u.gitlabSignInRow(s),
		"bento uses glab's sign-in to each GitLab by itself (glab auth login), on gitlab.com and a company's GitLab alike. Without glab: a personal access token of scope api, made on that GitLab's page, opened filled in. The token goes to the Keychain, never to a file, and agents never see it.")
	viewedOK, why := view.Can(forge.CanViewed)
	if viewedOK {
		return
	}
	b.Group("gitlab-viewed", "Merge requests you review", nil)
	viewed := func(gtx layout.Context) layout.Dimensions {
		off := widget.Bool{}
		return u.Switch(gtx.Disabled(), "check:gitlab-viewed", &off)
	}
	b.Row(LookRow{ID: "check:gitlab-viewed", Label: "Tick GitLab's Viewed box with your ✓", Control: viewed, Grey: gitlabViewedGrey(why)},
		"A ✓ (Reviewed) on a merge request's file keeps working in bento; GitLab has no Viewed box bento can tick.")
}

func gitlabViewedGrey(why string) string {
	if why == "" {
		return ""
	}
	return uiview.WhySaid(why) + ": a ✓ stays bento's own."
}

func (u *SettingsView) gitlabHostRow(s *gitlabSettings, in forge.HostSignIn) LookRow {
	id := "gitlab-host:" + in.Host
	a := in.Auth
	row := LookRow{ID: id, Label: in.Host, Mono: true, Named: "GitLab sign-in on " + in.Host}
	switch {
	case a.LoggedIn:
		who := "Signed in as " + kit.CmpOr(a.Login, "you")
		if a.Source != "" && a.Source != forge.SourceKeychain {
			who += ", from " + string(a.Source) + "'s token"
		}
		c := s.signOut[in.Host]
		if c == nil {
			c = &widget.Clickable{}
			s.signOut[in.Host] = c
		}
		row.Control = besides(u.plainWords("settings:gitlab-signed-in:"+in.Host, who, false), u.smallButton(c, "btn:gitlab-sign-out:"+in.Host, "Sign Out"))
		if a.Err != "" {
			row.Problem = a.Err
		}
	case !a.Checked:
		row.Control = u.plainWords("settings:gitlab-checking:"+in.Host, "Looking for a sign-in…", true)
	default:
		row.Control = u.plainWords("settings:gitlab-signed-out:"+in.Host, "Not signed in", true)
		row.Problem = a.Err
	}
	return row
}

func (u *SettingsView) gitlabSignInRow(s *gitlabSettings) LookRow {
	token := func(gtx layout.Context) layout.Dimensions {
		label := uiview.GitLabTokenLabel
		if s.tokenOpen {
			label = "Hide Token"
		}
		return u.rowButton(gtx, &s.token, "btn:gitlab-use-token", label)
	}
	row := LookRow{ID: "btn:gitlab-sign-in", Label: "Sign in", Named: uiview.GitLabTokenLabel, Control: token,
		LineW: u.Area("settings:gitlab-sign-in-why", u.NoteColour(uiview.GitLabSignInWays, theme.TextDim))}
	if s.tokenOpen {
		row.More = func(gtx layout.Context) layout.Dimensions { return u.gitlabTokenFields(gtx, s) }
	}
	return row
}

func (u *SettingsView) gitlabTokenFields(gtx layout.Context, s *gitlabSettings) layout.Dimensions {
	gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(520))
	caption := func(text string) layout.FlexChild {
		return layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, text).Layout)
	}
	why := gitlabTokenWhy(s)
	return u.Area("settings:gitlab-token", func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			caption("Address"),
			kit.Vspace(2),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return u.githubField(gtx, "field:gitlab-address", &s.address, gitlabDefaultAddress)
					}),
				)
			}),
			kit.Vspace(6),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.dimLink(gtx, &s.create, "btn:gitlab-create-token", "Create a Token on GitLab…")
			}),
			kit.Vspace(2),
			layout.Rigid(u.NoteColour("Opens this GitLab's token page with bento's name and scope api filled in: press Create there, then paste the token below.", theme.TextDim)),
			kit.Vspace(6),
			caption("Token"),
			kit.Vspace(2),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return u.githubField(gtx, "field:gitlab-token", &s.value, "A personal access token, scope api")
					}),
					kit.Hspace(theme.PadSmall),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if why != "" {
							return u.DisabledButton(gtx, "btn:gitlab-token-sign-in", "Sign In", why)
						}
						return u.SmallButton(gtx, &s.send, "btn:gitlab-token-sign-in", "Sign In", true)
					}),
				)
			}),
			kit.Vspace(2),
			layout.Rigid(u.NoteColour("It goes to the Keychain, never to a file; it expires within a year.", theme.TextDim)),
		)
	})(gtx)
}
