package settingsview

import (
	"slices"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/unit"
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
		for _, ch := range p.CodeHosts() {
			if codeHostUnread(ch) && u.Settings.Win.Sp.Click("btn:code-host-again:"+ch.Host).Clicked(gtx) {
				u.detectCodeHost(ch.Host)
			}
		}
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
	ins = slices.DeleteFunc(slices.Clone(ins), func(in forge.HostSignIn) bool {
		return listed[in.Host]
	})
	if len(ins) > 0 {
		b.Group("gitlab-account", "GitLab sign-ins on this Mac", nil)
	}
	for _, in := range ins {
		b.Thing(u.gitlabHostRow(s, in), "GitLab sign-in on "+in.Host, "bento reads merge requests, opens them and merges with this sign-in: glab's, taken by itself, or a token pasted here, kept in the Keychain (on Linux the desktop's keyring, else a file only you can read), and never seen by agents. Sign In with glab… runs glab's browser sign-in to gitlab.com. A push goes with git's own credentials.")
	}
	u.codeHostRows(b, s, hosts)
	row := Thing{ID: "btn:gitlab-add", Tile: u.IconMark("plus"), Name: "A company's GitLab",
		Line: "Its address and a token. A server glab is signed in to is listed by itself.",
		Actions: func(gtx layout.Context) layout.Dimensions {
			label := "Add a GitLab…"
			if s.tokenFor == gitlabAdd {
				label = "Hide"
			}
			return u.rowButton(gtx, &s.add, "btn:gitlab-add", label)
		}}
	switch {
	case added.Host == "":
	case added.Checking:
		row.LineW = u.Area("settings:gitlab-add-checking", u.NoteColour("Checking "+added.Host+"…", theme.TextDim))
	case added.Err != "" && s.tokenFor != gitlabAdd:
		row.Problem = added.Err
	}
	if s.tokenFor == gitlabAdd {
		row.More = func(gtx layout.Context) layout.Dimensions { return u.gitlabTokenFields(gtx, s, added.Err) }
	}
	b.Thing(row, "", "A company's GitLab: its address, then a personal access token of scope api, made on that GitLab's page, opened filled in. One glab is signed in to (glab auth login --hostname …) is listed and used without adding it.")
	viewedOK, why := view.Can(forge.CanViewed)
	if viewedOK {
		return
	}
	b.Group("gitlab-viewed", "Merge requests you review", nil)
	viewed := func(gtx layout.Context) layout.Dimensions {
		off := widget.Bool{}
		return u.Switch(gtx.Disabled(), "check:gitlab-viewed", &off)
	}
	b.Row(LookRow{ID: "check:gitlab-viewed", Label: "Tick Viewed with your ✓", Named: "Tick GitLab's Viewed box with your ✓", Control: viewed, Grey: gitlabViewedGrey(why)},
		"A ✓ (Reviewed) on a merge request's file keeps working in bento; GitLab has no Viewed box bento can tick.")
}

func (u *SettingsView) gitlabHostRow(s *gitlabSettings, in forge.HostSignIn) Thing {
	a, host := in.Auth, in.Host
	row := Thing{ID: "gitlab-host:" + host, Tile: u.Monogram(host), Name: host}
	state := func(id, words, under string, ink kit.Colour) {
		row.State = words
		row.StateW = u.Area(id+":"+host, func(gtx layout.Context) layout.Dimensions {
			return u.StateWords(gtx, row.ID+":words", words, under, ink)
		})
	}
	switch {
	case a.LoggedIn:
		who := kit.CmpOr(a.Login, "you")
		if a.Source != "" && a.Source != forge.SourceKeychain {
			who += ", from " + string(a.Source) + "'s token"
		}
		state("settings:gitlab-signed-in", "Signed in", who, StateFine())
		row.Actions = u.smallButton(gitlabClick(s.signOut, host), "btn:gitlab-sign-out:"+host, "Sign Out")
		row.Problem = a.Err
		return row
	case !a.Checked && !in.GlabRunning:
		state("settings:gitlab-checking", "Looking for a sign-in…", "", StateFine())
		return row
	case in.GlabRunning:
		waiting := func(gtx layout.Context) layout.Dimensions {
			return u.StateWords(gtx, "settings:gitlab-waiting:"+host, uiview.GlabWaiting, "", theme.Text)
		}
		row.State = uiview.GlabWaiting
		row.StateW = func(gtx layout.Context) layout.Dimensions {
			return u.UnderLoad(gtx, "settings:gitlab-wait:"+host, kit.Load{What: "glab is waiting for your sign-in to " + host + " in the browser"}, layout.Inset{}, waiting)
		}
	default:
		ink := StateFine()
		if u.gitlabNeedsYou(in) {
			ink = StateWaits()
		}
		state("settings:gitlab-signed-out", "Not signed in", "", ink)
	}
	row.Actions = u.gitlabWayIn(s, in)
	lines := []layout.Widget{u.Area("settings:gitlab-way:"+host, u.NoteColour(uiview.GitLabWayLine(in), theme.TextDim))}
	if a.Err != "" {
		lines = append([]layout.Widget{u.Area("settings:gitlab-why:"+host, u.NoteColour(a.Err, theme.Danger))}, lines...)
	}
	row.Line = uiview.GitLabWayLine(in)
	row.LineW = stacked(2, lines...)
	if s.tokenFor == host {
		row.More = func(gtx layout.Context) layout.Dimensions { return u.gitlabTokenFields(gtx, s, "") }
	}
	return row
}

func stacked(gap unit.Dp, ws ...layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		children := make([]layout.FlexChild, 0, 2*len(ws))
		first := 0
		for _, w := range ws {
			if w == nil {
				continue
			}
			if len(children) > 0 {
				children = append(children, layout.Rigid(layout.Spacer{Height: gap}.Layout), layout.Rigid(w))
				continue
			}
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				d := w(gtx)
				first = d.Size.Y - d.Baseline
				return d
			}))
		}
		d := layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		d.Baseline = d.Size.Y - first
		return d
	}
}

func (u *SettingsView) gitlabNeedsYou(in forge.HostSignIn) bool {
	if in.Auth.LoggedIn || !in.Auth.Checked || in.GlabRunning {
		return false
	}
	return slices.ContainsFunc(u.State().Spaces, func(sp core.Space) bool {
		return uiview.HostOfSpace(u.Pulls(), u.State(), sp.ID).Host == in.Host
	})
}

func (u *SettingsView) gitlabLead() (string, kit.Colour) {
	if u.Pulls() == nil {
		return "", theme.TextDim
	}
	bad, waits, n := 0, 0, 0
	count := func(in forge.HostSignIn) {
		switch {
		case in.Auth.Err != "":
			bad++
		case u.gitlabNeedsYou(in):
			waits++
		}
	}
	hosts := u.Pulls().CodeHosts()
	listed := codeHostsShown(hosts)
	for _, in := range u.Pulls().GitLabSignIns() {
		if !listed[in.Host] {
			n++
			count(in)
		}
	}
	for _, ch := range hosts {
		n++
		switch {
		case codeHostUnread(ch):
			bad++
		case ch.Kind == forge.KindGitLab:
			in := ch.SignIn
			in.Host = ch.Host
			count(in)
		}
	}
	return NeedYouLead(bad, waits, n, "server", "servers")
}

func (u *SettingsView) gitlabWayIn(s *gitlabSettings, in forge.HostSignIn) layout.Widget {
	if in.GlabRunning {
		return u.smallButton(gitlabClick(s.glabStop, in.Host), "btn:gitlab-glab-cancel:"+in.Host, "Cancel")
	}
	label := uiview.GitLabTokenLabel
	if s.tokenFor == in.Host {
		label = "Hide Token"
	}
	token := u.smallButton(gitlabClick(s.token, in.Host), "btn:gitlab-use-token:"+in.Host, label)
	switch {
	case !uiview.GlabOffered(in):
		return token
	case !in.GlabInstalled:
		return Actions(token, func(gtx layout.Context) layout.Dimensions {
			return u.DisabledRowButton(gtx, "btn:gitlab-glab:"+in.Host, uiview.GlabSignInLabel, uiview.GlabMissingLine())
		})
	}
	return Actions(token, u.smallButton(gitlabClick(s.glab, in.Host), "btn:gitlab-glab:"+in.Host, uiview.GlabLabel(in)))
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

func (u *SettingsView) gitlabTokenFields(gtx layout.Context, s *gitlabSettings, failed string) layout.Dimensions {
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
	if failed != "" {
		children = append(children, kit.Vspace(4), layout.Rigid(u.Area("settings-problem:btn:gitlab-add", u.NoteColour(failed, theme.Danger))))
	}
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
