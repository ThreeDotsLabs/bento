package ui

import (
	"strconv"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/github"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type githubSettings struct {
	seeded bool
	revoke map[string]*widget.Clickable

	signIn, signOut widget.Clickable
	cloneFolder     widget.Editor
	cloneName       core.CloneName
	clonePick       [3]widget.Clickable
	reads           widget.Clickable
	viewed          widget.Bool
}

type GitHubChecker interface {
	GitHubChecks(space core.ID) (facts []core.RowFact, at time.Time, ok bool)
	CheckGitHub(space core.ID)
	GitHubChecking(space core.ID) bool
}

func (u *UI) SetGitHubChecker(c GitHubChecker) { u.ghChecker = c }

func (s *githubSettings) seed(st *core.State) {
	if s.seeded {
		return
	}
	s.seeded = true
	s.revoke = map[string]*widget.Clickable{}
	s.cloneFolder.SingleLine = true
	s.cloneFolder.SetText(st.Settings.Clone.FolderOrDefault())
	s.cloneName = st.Settings.Clone.Name
	s.viewed.Value = st.Settings.ViewedSyncOn()
}

func (s *githubSettings) cloneSettings() core.CloneSettings {
	folder := strings.TrimSpace(s.cloneFolder.Text())
	if folder == core.DefaultCloneFolder {
		folder = ""
	}
	return core.CloneSettings{Folder: folder, Name: s.cloneName}
}

func (s *githubSettings) commands(st *core.State) []core.Command {
	if !s.seeded {
		return nil
	}
	var cmds []core.Command
	if c := s.cloneSettings(); c != st.Settings.Clone {
		cmds = append(cmds, core.SetCloneSettings{Settings: c})
	}
	if s.viewed.Value != st.Settings.ViewedSyncOn() {
		cmds = append(cmds, core.SetViewedSync{On: s.viewed.Value})
	}
	return cmds
}

func (u *UI) githubOwnRepo(sp core.Space) string {
	if u.pulls == nil {
		return ""
	}
	for _, wt := range sp.Worktrees {
		if list, ok := u.pulls.PullRequests(wt.ID); ok && list.Repo.Name != "" {
			return list.Repo.String()
		}
	}
	return ""
}

func (u *UI) githubPage(gtx layout.Context) layout.Dimensions {
	s := &u.settings.github
	s.seed(u.state)
	for _, g := range u.state.MCP.Concierge {
		if c := s.revoke["concierge\x00"+githubGrantKey(g)]; c != nil && c.Clicked(gtx) {
			u.sink.Push(core.RevokeGitHubGrant{Caller: core.CallerConcierge, Grant: g})
		}
	}
	if s.signIn.Clicked(gtx) {
		u.startLogin()
	}
	if s.signOut.Clicked(gtx) {
		u.sink.Push(core.GitHubLogout{})
	}
	for i, n := range core.CloneNames {
		if s.clonePick[i].Clicked(gtx) {
			s.cloneName = n
		}
	}
	if s.reads.Clicked(gtx) {
		if sp, ok := u.state.Space(u.state.ActiveSpaceID); ok {
			u.stackDialog(func() { u.openSpacePermissions(sp, permChosenGitHub) })
			return layout.Dimensions{}
		}
	}
	b := u.newRows(pageGitHub)
	u.githubRows(b)
	return u.layoutRows(gtx, b)
}

func (u *UI) githubRows(b *pageRows) {
	s := &u.settings.github
	s.seed(u.state)
	u.githubAccountRows(b)
	u.githubViewedRows(b)
	u.githubCloneRows(b, "")
	b.section("github-reads", "What agents may read")
	b.widget(4, func(gtx layout.Context) layout.Dimensions {
		words := "What a space's agents may read, and the reads granted to one task, are that space's: on its own Tools and permissions page, under github."
		sp, ok := u.state.Space(u.state.ActiveSpaceID)
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Flexed(1, u.area("settings:github-reads-elsewhere", u.noteColour(words, theme.TextDim))),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !ok {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.link(gtx, &s.reads, "link:github-space-reads", spaceSettingsName(sp)+" › Permissions…")
				})
			}),
		)
	})
	b.entry("link:github-space-reads", "What agents of a space may read on GitHub")
	if len(u.state.MCP.Concierge) == 0 {
		return
	}
	b.section("github-concierge", "The Concierge, until you quit bento")
	for _, g := range u.state.MCP.Concierge {
		id := "btn:github-revoke:concierge:" + githubGrantKey(g)
		b.widget(6, u.githubGrantRow(clickable(s.revoke, "concierge\x00"+githubGrantKey(g)), id, "The Concierge", g))
		b.entry(id, "The Concierge "+g.Words())
	}
	b.aside("None of these allows a write: comments, reviews, pushes and merges always ask on a card. Revoke holds from the next read; its balloon has Undo for 10 seconds.")
}

func taskWho(who string, _ bool) string {
	if strings.HasPrefix(who, "the ") {
		return capitalise(who)
	}
	return who
}

func githubGrantKey(g core.GitHubGrant) string {
	k := g.Repo + ":" + string(g.Area)
	if g.Number > 0 {
		k += ":" + itoa(g.Number)
	}
	return k
}

func githubReadsSentence(space, own string) string {
	where := "this space's own repositories"
	if own != "" {
		where = own + " and this space's other remotes"
	}
	return "Every agent in " + space + " can read " + where + " and any public repository without asking: code, issues, pull requests, CI runs and job logs, checks, releases, security alerts and discussions, until you change it here. Another private repository asks first. Agents can't comment, push, approve or merge through it: those wait on a card."
}

func (u *UI) taskAgents(wt core.Worktree) (who string, many bool) {
	var names []string
	for _, ag := range u.state.Agents {
		if ag.WorktreeID == wt.ID {
			names = append(names, ag.Name)
		}
	}
	switch len(names) {
	case 0:
		return "the agents in " + wt.DisplayName(), true
	case 1:
		return cmpOr(names[0], "the agent") + " in " + wt.DisplayName(), false
	}
	return "the " + itoa(len(names)) + " agents in " + wt.DisplayName(), true
}

func (u *UI) githubField(gtx layout.Context, id string, ed *widget.Editor, hint string) layout.Dimensions {
	border := theme.BorderLight
	if gtx.Source.Focused(ed) {
		border = theme.Accent
	}
	u.textField(ed, areaPane)
	return u.inputBox(gtx, border, theme.Bg, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		es := material.Editor(u.th.Theme, ed, hint)
		es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontUI, theme.TextSizeNote, theme.Text, theme.TextFaint, theme.TextSelection
		return u.area(id, es.Layout)(gtx)
	})
}

func (u *UI) githubAccountRows(b *pageRows) {
	s := &u.settings.github
	b.section("github-account", "Your GitHub")
	var auth github.AuthState
	if u.pulls != nil {
		auth = u.pulls.GitHubAuth()
	}
	b.widget(6, func(gtx layout.Context) layout.Dimensions {
		if !auth.LoggedIn {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.area("github-signed-out", u.label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, "Not signed in").Layout)),
				hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.nowButton(gtx, &s.signIn, "btn:github-sign-in", core.GitHubSignInLabel)
				}),
			)
		}
		who := "Signed in as " + auth.Login
		if auth.Source != "" {
			who += ", from " + string(auth.Source) + "'s sign-in"
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return smallIconColour(gtx, u.icons.checkOK, 14, theme.PROpen)
			}),
			hspace(6),
			layout.Rigid(u.area("github-signed-in", u.label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, who).Layout)),
			hspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.nowButton(gtx, &s.signOut, "btn:github-sign-out", "Sign Out")
			}),
		)
	})
	b.entry("btn:github-sign-in", core.GitHubSignInLabel)
	b.note("bento reads issues and pull requests, opens them and merges with this sign-in; agents never see it. Not signed in, agents still work and commit, and a start card says what waits for a sign-in.")
	b.widget(4, u.nowNote)
	b.aside("A push goes with git's own credentials. Over HTTPS, run gh auth setup-git once, so git uses your GitHub sign-in; over SSH, your key does. Each space's settings › GitHub try a push without sending anything.")
}

func (u *UI) githubCloneRows(b *pageRows, own string) {
	s := &u.settings.github
	b.section("github-clones", "Where new clones go")
	b.note("When the Concierge clones a repository for a link you paste. The card shows the folder before anything is cloned, and you can change it there.")
	b.widget(8, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Dp(70)
				return u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Folder").Layout(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = min(gtx.Dp(320), gtx.Constraints.Max.X)
				gtx.Constraints.Max.X = gtx.Constraints.Min.X
				return u.githubField(gtx, "field:github-clone-folder", &s.cloneFolder, core.DefaultCloneFolder)
			}),
		)
	})
	b.entry("field:github-clone-folder", "Where new clones go")
	owner, name, ok := strings.Cut(own, "/")
	if !ok {
		owner, name = "actualbudget", "actual"
	}
	folder := core.CloneSettings{Folder: strings.TrimSpace(s.cloneFolder.Text())}
	b.widget(6, func(gtx layout.Context) layout.Dimensions {
		return u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "Name, for "+owner+"/"+name).Layout(gtx)
	})
	for i, n := range core.CloneNames {
		i, n := i, n
		b.widget(4, func(gtx layout.Context) layout.Dimensions {
			return u.radioButton(gtx, &s.clonePick[i], "btn:github-clone-name:"+n.Label(), n.Label(), folder.PathFor(n, owner, name), s.cloneName == n)
		})
	}
	b.aside("If that folder is already taken by another repository, the card proposes Owner-repo instead.")
}

func (u *UI) githubCheck(gtx layout.Context, i int, f core.RowFact) layout.Dimensions {
	ic, c, ink := u.icons.checkOK, theme.PROpen, theme.Text
	switch {
	case f.Warn:
		ic, c = u.icons.checkFail, theme.Batch
	case f.No:
		ic, c, ink = nil, theme.TextFaint, theme.TextDim
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Dp(16)
			if ic == nil {
				return u.label(theme.FontUI, theme.TextSizeNote, c, "–").Layout(gtx)
			}
			return layout.Inset{Top: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return smallIconColour(gtx, ic, 14, c) })
		}),
		hspace(6),
		layout.Flexed(1, u.area("github-check:"+string(f.Kind)+":"+strconv.Itoa(i), u.label(theme.FontUI, theme.TextSizeNote, ink, f.Text).Layout)),
	)
}

func (u *UI) githubViewedRows(b *pageRows) {
	s := &u.settings.github
	b.section("github-viewed", "Pull requests you review")
	b.check("check:github-viewed", &s.viewed, "Tick GitHub's Viewed box with your ✓")
	b.hint(viewedSyncWords)
}

const viewedSyncWords = "Your ✓ (Reviewed) on a file of a pull request bento shows you ticks that file's Viewed box on github.com, " +
	"and a box you tick or untick there does the same to your ✓ here; GitHub's \"changed since viewed\" brings the file's dot back. " +
	"Only your ✓ goes there, never what you only read. The box is your own on github.com: nobody else sees it, " +
	"and bento never comments, reviews or changes anything others see through it. Until you turn this off."
