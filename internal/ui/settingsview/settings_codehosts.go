package settingsview

import (
	"time"

	"gioui.org/io/pointer"
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/appsettings"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const codeHostCheckingAfter = 100 * time.Millisecond

func codeHostKindWords(ch forge.CodeHost, now time.Time) string {
	if ch.Probing && !now.Before(ch.ProbingSince.Add(codeHostCheckingAfter)) {
		return "Checking…"
	}
	switch ch.Kind {
	case forge.KindGitLab:
		return "GitLab"
	case forge.KindGitHubEnterprise:
		return "GitHub Enterprise"
	case forge.KindOther:
		return "Not GitLab or GitHub"
	}
	return "Not known yet"
}

func codeHostsShown(hosts []forge.CodeHost) map[string]bool {
	out := map[string]bool{}
	for _, ch := range hosts {
		out[ch.Host] = true
	}
	return out
}

func (u *SettingsView) codeHostRows(b *PageRows, s *gitlabSettings, hosts []forge.CodeHost) {
	b.Group("code-hosts", "Self-hosted servers", nil)
	for _, ch := range hosts {
		row := u.codeHostRow(s, ch)
		if ch.Kind == forge.KindGitLab {
			b.Row(row, "A self-hosted server Bento reads as a GitLab: its kind, where Bento learned it, and the sign-in Bento reads its merge requests with, kept in the Keychain and never seen by agents.")
			continue
		}
		b.Row(row, "A self-hosted server: its kind (GitLab, GitHub Enterprise, or not GitLab or GitHub) and where Bento learned it, from glab's or gh's config or by asking the server. Its ⋯ sets the kind, asks the server again or removes it.")
	}
}

func (u *SettingsView) codeHostRow(s *gitlabSettings, ch forge.CodeHost) LookRow {
	host := ch.Host
	var row LookRow
	if ch.Kind == forge.KindGitLab {
		in := ch.SignIn
		if in.Host == "" {
			in.Host = host
		}
		row = u.gitlabHostRow(s, in)
	} else {
		row = LookRow{ID: "code-host:" + host, Label: host, Mono: true, Named: host + ", a self-hosted server"}
	}
	row.Sub = codeHostKindWords(ch, u.Now())
	if ch.Probing {
		u.WakeAt(ch.ProbingSince.Add(codeHostCheckingAfter))
	}
	if ch.Kind == forge.KindUnknown && !ch.Probing && ch.ProbeErr != "" {
		row.LineW = u.Area("settings:code-host-why:"+host, u.NoteColour(ch.ProbeErr, theme.TextDim))
	}
	if ch.Kind == forge.KindGitLab && ch.Source == forge.HostSourceUser {
		lets := u.Area("setting-line:code-host-lets:"+host, u.NoteColour(uiview.GitLabLets(host), theme.TextDim))
		row.Caution = true
		if way := row.LineW; way != nil {
			row.LineW = func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(lets), kit.Vspace(2), layout.Rigid(way))
			}
		} else {
			row.LineW = lets
		}
	}
	row.Word = func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.codeHostSource(gtx, ch) }),
			kit.Hspace(4),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.codeHostMore(gtx, s, ch) }),
		)
	}
	return row
}

func (u *SettingsView) codeHostSource(gtx layout.Context, ch forge.CodeHost) layout.Dimensions {
	host := ch.Host
	key := appsettings.CodeHostKindKey(host)
	switch ch.Source {
	case forge.HostSourceUser:
		return u.sourceWord(gtx, "word:"+key, "setting-tag:"+key+":you", "", func() []menus.MenuItem {
			head := menuHead("word-head:"+key, "Set by you")
			last, known := u.lastChange("", "", key)
			if known {
				head.Line = HistoryNoteWords(last, u.Now())
			}
			items := []menus.MenuItem{head,
				{Id: "btn:reset-default:" + key, Label: "Reset to Default", Line: "bento's: Detected by Bento", Action: func() { u.setCodeHostKind(host, core.ForgeUnknown) }},
			}
			if known {
				items = append(items, menus.Separator(), menus.MenuItem{Id: "btn:history-note:" + key, Label: "Show in History", Action: func() { u.OpenSettingsHistory("mac", last.ID) }})
			}
			return items
		})
	case forge.HostSourceDetected:
		return u.sourceWord(gtx, "word:"+key, "setting-tag:"+key+":detected", "Detected", func() []menus.MenuItem {
			return []menus.MenuItem{
				menuHead("word-head:"+key, "Bento asked "+host+" what it is"),
				{Id: "code-host-detect-word:" + host, Label: "Detect Again", Action: func() { u.detectCodeHost(host) }},
			}
		})
	case forge.HostSourceCLI:
		if ch.CLI == "" {
			return layout.Dimensions{}
		}
		return u.sourceWord(gtx, "word:"+key, "setting-tag:"+key+":"+ch.CLI, ch.CLI, func() []menus.MenuItem {
			head := menuHead("word-head:"+key, ch.CLI+"'s config names it")
			head.Line = cliForgets(ch.CLI, host)
			return []menus.MenuItem{head}
		})
	}
	return layout.Dimensions{}
}

func cliForgets(cli, host string) string {
	return cli + "'s config names it: " + cli + " auth logout --hostname " + host + " forgets it there"
}

func (u *SettingsView) codeHostMore(gtx layout.Context, s *gitlabSettings, ch forge.CodeHost) layout.Dimensions {
	host := ch.Host
	m := u.Settings.Win.Sp.Menu("code-host-more:" + host)
	m.Width = 320
	m.Area.Activation = pointer.ButtonPrimary
	c := gitlabClick(s.more, host)
	items := func() []menus.MenuItem {
		gitlab := menus.MenuItem{Id: "code-host-kind-gitlab:" + host, Label: "GitLab", Radio: true, Ticked: ch.Kind == forge.KindGitLab,
			Action: func() { u.setCodeHostKind(host, core.ForgeGitLab) }}
		if u.State().Settings.HostKinds[host] != core.ForgeGitLab {
			gitlab.Caution, gitlab.Line = true, uiview.GitLabLets(host)
		}
		remove := menus.MenuItem{Id: "code-host-remove:" + host, Label: "Remove", Action: func() { u.removeCodeHost(host) }}
		if ch.Source == forge.HostSourceCLI && ch.CLI != "" {
			remove.Disabled, remove.Action, remove.Line = true, nil, cliForgets(ch.CLI, host)
		}
		return []menus.MenuItem{
			gitlab,
			{Id: "code-host-kind-other:" + host, Label: "Not GitLab or GitHub", Radio: true, Ticked: ch.Kind == forge.KindOther,
				Action: func() { u.setCodeHostKind(host, core.ForgeOther) }},
			{Id: "code-host-detect:" + host, Label: "Detect Again", Action: func() { u.detectCodeHost(host) }},
			menus.Separator(),
			remove,
		}
	}
	return m.LayoutLazy(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
		return kit.LabelledBox("code-host-more:"+host+":more", func(gtx layout.Context) layout.Dimensions {
			return u.IconButton(gtx, c, "btn:code-host-more:"+host, u.Icons().More, m.Area.Active(), 22)
		})(gtx)
	}, items)
}

func (u *SettingsView) setCodeHostKind(host string, kind core.ForgeKind) {
	was := u.State().Settings.HostKinds[host]
	if was == kind {
		return
	}
	u.Sink().Push(core.SetHostKind{Host: host, Kind: kind})
	u.keepCodeHostStep(uiview.HostKindSaid(host, kind)+".", []core.Command{core.SetHostKind{Host: host, Kind: was}}, nil)
}

func (u *SettingsView) detectCodeHost(host string) {
	u.setCodeHostKind(host, core.ForgeUnknown)
	if u.Pulls() != nil {
		u.Pulls().RetryHostProbe(host)
	}
}

func (u *SettingsView) removeCodeHost(host string) {
	was, set := u.State().Settings.HostKinds[host]
	if set {
		u.Sink().Push(core.SetHostKind{Host: host, Kind: core.ForgeUnknown})
	}
	p := u.Pulls()
	if p != nil {
		p.ForgetCodeHost(host)
	}
	var undo []core.Command
	var then func()
	if set {
		undo = []core.Command{core.SetHostKind{Host: host, Kind: was}}
	} else if p != nil {
		then = func() { p.RetryHostProbe(host) }
	}
	u.keepCodeHostStep(host+" removed.", undo, then)
}

func (u *SettingsView) keepCodeHostStep(what string, undo []core.Command, then func()) {
	w := &u.Settings.Win
	st := settingsStep{what: what, told: true, undone: "Undone: " + what, page: uiview.PageGitLab, at: u.Now(), kinds: []string{"code-host"}, undo: undo, then: then}
	w.Steps = append(w.Steps, st)
	w.Balloon = uiview.SettingsBalloon{Text: what, Until: u.Now().Add(balloonFor)}
}

func (u *SettingsView) gitlabAddWatch(s *gitlabSettings, add forge.GitLabAdd, hosts []forge.CodeHost) {
	if s.adding == "" {
		return
	}
	for _, ch := range hosts {
		if ch.Host == s.adding && ch.Kind == forge.KindGitLab {
			s.adding, s.reopened = "", false
			if s.tokenFor != gitlabAdd {
				s.address.SetText("")
			}
			return
		}
	}
	if add.Host == s.adding && add.Err != "" && !s.reopened {
		s.reopened = true
		if s.tokenFor == "" {
			s.tokenFor, s.focus = gitlabAdd, true
		}
	}
}

func (u *SettingsView) gitlabAddLine(row *LookRow, add forge.GitLabAdd) {
	switch {
	case add.Host == "":
	case add.Checking:
		row.LineW = u.Area("settings:gitlab-add-checking", u.NoteColour("Checking "+add.Host+"…", theme.TextDim))
	case add.Err != "":
		row.Problem = add.Err
	}
}
