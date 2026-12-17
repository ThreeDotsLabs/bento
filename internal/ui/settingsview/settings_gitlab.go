package settingsview

import (
	"image/color"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const gitlabAdd = "+"

type gitlabSettings struct {
	seeded                         bool
	tokenFor                       string
	send, create, add              widget.Clickable
	glab, glabStop, token, signOut map[string]*widget.Clickable
	more                           map[string]*widget.Clickable
	adding                         string
	reopened                       bool
	focus                          bool
	address, value                 widget.Editor
}

func (s *gitlabSettings) seed() {
	if s.seeded {
		return
	}
	s.seeded = true
	s.glab, s.glabStop, s.token, s.signOut = map[string]*widget.Clickable{}, map[string]*widget.Clickable{}, map[string]*widget.Clickable{}, map[string]*widget.Clickable{}
	s.more = map[string]*widget.Clickable{}
	s.address.SingleLine, s.address.Submit = true, true
	s.value.SingleLine, s.value.Submit, s.value.Mask = true, true, '•'
}

func gitlabClick(m map[string]*widget.Clickable, host string) *widget.Clickable {
	c := m[host]
	if c == nil {
		c = &widget.Clickable{}
		m[host] = c
	}
	return c
}

func (s *gitlabSettings) openToken(key string) {
	if s.tokenFor == key {
		s.tokenFor = ""
		return
	}
	s.tokenFor, s.focus = key, true
	s.value.SetText("")
}

func gitlabAddress(s *gitlabSettings) string {
	if s.tokenFor != gitlabAdd {
		return "https://" + s.tokenFor
	}
	return strings.TrimSpace(s.address.Text())
}

func (u *SettingsView) OpenGitLabSignIn(host string) {
	u.OpenSettingsAt(uiview.PageGitLab)
	s := &u.Settings.gitlab
	s.seed()
	s.tokenFor = ""
	s.openToken(host)
}

func (u *SettingsView) gitlabPage(gtx layout.Context) layout.Dimensions {
	s := &u.Settings.gitlab
	s.seed()
	p := u.Pulls()
	for host, c := range s.token {
		if c.Clicked(gtx) {
			s.openToken(host)
		}
	}
	if s.add.Clicked(gtx) {
		s.openToken(gitlabAdd)
	}
	if s.create.Clicked(gtx) && p != nil && gitlabAddress(s) != "" {
		p.OpenURL(gitlabTokenPage(gitlabAddress(s)))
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
	if (s.send.Clicked(gtx) || submitted) && s.tokenFor != "" && p != nil && gitlabTokenWhy(s) == "" {
		if s.tokenFor == gitlabAdd {
			s.adding, s.reopened = core.GitLabHostOf(gitlabAddress(s)), false
		}
		p.SignInWithToken(gitlabAddress(s), strings.TrimSpace(s.value.Text()))
		s.value.SetText("")
		s.tokenFor = ""
	}
	if p != nil {
		u.gitlabAddWatch(s, p.GitLabAdd(), p.CodeHosts())
	}
	if p != nil {
		for host, c := range s.glab {
			if c.Clicked(gtx) {
				p.SignInWithGlab(host)
			}
		}
		for host, c := range s.glabStop {
			if c.Clicked(gtx) {
				p.StopGlabSignIn(host)
			}
		}
		for host, c := range s.signOut {
			if c.Clicked(gtx) {
				p.SignOutHost(host)
			}
		}
	}
	if s.focus && s.tokenFor != "" {
		s.focus = false
		first := &s.value
		if s.tokenFor == gitlabAdd {
			first = &s.address
		}
		gtx.Execute(key.FocusCmd{Tag: first})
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
	if s.tokenFor == gitlabAdd && strings.TrimSpace(s.address.Text()) == "" {
		return "Type the GitLab's address first"
	}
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
	var hosts []forge.CodeHost
	var added forge.GitLabAdd
	if u.Pulls() != nil {
		view = u.Pulls().GitLabView()
		ins = u.Pulls().GitLabSignIns()
		hosts = u.Pulls().CodeHosts()
		added = u.Pulls().GitLabAdd()
	}
	listed := codeHostsShown(hosts)
	b.Group("gitlab-account", "GitLab sign-ins on this Mac", nil)
	for _, in := range ins {
		if listed[in.Host] {
			continue
		}
		b.Row(u.gitlabHostRow(s, in), "bento reads merge requests, opens them and merges with this sign-in: glab's, taken by itself, or a token pasted here, kept in the Keychain (on Linux the desktop's keyring, else a file only you can read), and never seen by agents. Sign In with glab… runs glab's browser sign-in to gitlab.com. A push goes with git's own credentials.")
	}
	u.codeHostRows(b, s, hosts)
	add := func(gtx layout.Context) layout.Dimensions {
		label := "Add a GitLab…"
		if s.tokenFor == gitlabAdd {
			label = "Hide"
		}
		return u.rowButton(gtx, &s.add, "btn:gitlab-add", label)
	}
	row := LookRow{ID: "btn:gitlab-add", Label: "A company's GitLab", Control: add,
		Line: "Host address and token. Any GitLab already signed into via glab appears above automatically."}
	if s.tokenFor == gitlabAdd {
		row.More = func(gtx layout.Context) layout.Dimensions { return u.gitlabTokenFields(gtx, s) }
	}
	u.gitlabAddLine(&row, added)
	b.Row(row, "A company's GitLab: its address, then a personal access token of scope api, made on that GitLab's page, opened filled in. One glab is signed in to (glab auth login --hostname …) is listed and used without adding it.")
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
		row.Control = besides(u.plainWords("settings:gitlab-signed-in:"+in.Host, who, false), u.smallButton(gitlabClick(s.signOut, in.Host), "btn:gitlab-sign-out:"+in.Host, "Sign Out"))
		row.Problem = a.Err
		return row
	case !a.Checked && !in.GlabRunning:
		row.Control = u.plainWords("settings:gitlab-checking:"+in.Host, "Looking for a sign-in…", true)
		return row
	}
	status := u.plainWords("settings:gitlab-signed-out:"+in.Host, "Not signed in", true)
	if in.GlabRunning {
		waiting := u.plainWords("settings:gitlab-waiting:"+in.Host, uiview.GlabWaiting, false)
		host := in.Host
		status = func(gtx layout.Context) layout.Dimensions {
			return u.UnderLoad(gtx, "settings:gitlab-wait:"+host, kit.Load{What: "glab is waiting for your sign-in to " + host + " in the browser"}, layout.Inset{}, waiting)
		}
	}
	row.Control = func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(status),
			kit.Vspace(6),
			layout.Rigid(u.gitlabWayIn(s, in)),
		)
	}
	way := u.Area("settings:gitlab-way:"+in.Host, u.NoteColour(uiview.GitLabWayLine(in), theme.TextDim))
	row.LineW = way
	if a.Err != "" {
		why := u.Area("settings:gitlab-why:"+in.Host, u.NoteColour(a.Err, theme.Danger))
		row.LineW = func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(why), kit.Vspace(2), layout.Rigid(way))
		}
	}
	if s.tokenFor == in.Host {
		row.More = func(gtx layout.Context) layout.Dimensions { return u.gitlabTokenFields(gtx, s) }
	}
	return row
}

func (u *SettingsView) gitlabWayIn(s *gitlabSettings, in forge.HostSignIn) layout.Widget {
	if in.GlabRunning {
		return u.smallButton(gitlabClick(s.glabStop, in.Host), "btn:gitlab-glab-cancel:"+in.Host, "Cancel")
	}
	var buttons []layout.Widget
	glab := uiview.GlabOffered(in)
	if glab {
		if in.GlabInstalled {
			c := gitlabClick(s.glab, in.Host)
			buttons = append(buttons, func(gtx layout.Context) layout.Dimensions {
				return u.kindButton(gtx, c, "btn:gitlab-glab:"+in.Host, kit.ButtonPrimary, uiview.GlabLabel(in))
			})
		} else {
			buttons = append(buttons, func(gtx layout.Context) layout.Dimensions {
				return u.disabledRowButton(gtx, "btn:gitlab-glab:"+in.Host, uiview.GlabSignInLabel)
			})
		}
	}
	tokenKind := kit.ButtonPlain
	if !glab || !in.GlabInstalled {
		tokenKind = kit.ButtonPrimary
	}
	label := uiview.GitLabTokenLabel
	if s.tokenFor == in.Host {
		label = "Hide Token"
	}
	tc := gitlabClick(s.token, in.Host)
	buttons = append(buttons, func(gtx layout.Context) layout.Dimensions {
		return u.kindButton(gtx, tc, "btn:gitlab-use-token:"+in.Host, tokenKind, label)
	})
	return func(gtx layout.Context) layout.Dimensions {
		var children []layout.FlexChild
		for i, w := range buttons {
			if i > 0 {
				children = append(children, kit.Hspace(theme.PadSmall))
			}
			children = append(children, layout.Rigid(w))
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	}
}

func (u *SettingsView) secretsKept(sentence string) string {
	return uiview.SecretsKept(u.gitlabTokenStore(), sentence)
}

func (u *SettingsView) gitlabTokenStore() string {
	if u.Pulls() == nil {
		return "Keychain"
	}
	return u.Pulls().GitLabTokenStore()
}

func (u *SettingsView) kindButton(gtx layout.Context, c *widget.Clickable, id string, kind kit.ButtonKind, label string) layout.Dimensions {
	return u.ButtonWith(gtx, c, id, kind, kit.ButtonSmall, func(ink color.NRGBA) layout.Widget {
		return rowButtonWord(u.ButtonLabel(kit.ButtonSmall, label)(ink))
	})
}

func (u *SettingsView) gitlabTokenFields(gtx layout.Context, s *gitlabSettings) layout.Dimensions {
	gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(520))
	caption := func(text string) layout.FlexChild {
		return layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, text).Layout)
	}
	why := gitlabTokenWhy(s)
	where := "this GitLab"
	if s.tokenFor != gitlabAdd {
		where = s.tokenFor
	}
	var children []layout.FlexChild
	if s.tokenFor == gitlabAdd {
		children = append(children,
			caption("Address"),
			kit.Vspace(2),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return u.githubField(gtx, "field:gitlab-address", &s.address, "git.example.com")
					}),
				)
			}),
			kit.Vspace(6),
		)
	}
	children = append(children,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.dimLink(gtx, &s.create, "btn:gitlab-create-token", "Create a Token on "+where+"…")
		}),
		kit.Vspace(2),
		layout.Rigid(u.NoteColour("Opens the token page there with bento's name and scope api filled in: press Create, then paste the token below.", theme.TextDim)),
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
		layout.Rigid(u.NoteColour(uiview.GitLabTokenKept(u.gitlabTokenStore()), theme.TextDim)),
	)
	return u.Area("settings:gitlab-token", func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})(gtx)
}

func gitlabViewedGrey(why string) string {
	if why == "" {
		return ""
	}
	return uiview.WhySaid(why) + ": a ✓ stays bento's own."
}
