package settingsview

import (
	"strconv"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/filepick"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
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
	star, openStar  widget.Clickable
	starAsk         widget.Bool
}

type GitHubChecker interface {
	GitHubChecks(space core.ID) (facts []core.RowFact, at time.Time, ok bool)
	CheckGitHub(space core.ID)
	GitHubChecking(space core.ID) (since time.Time, ok bool)
}

func (u *SettingsView) SetGitHubChecker(c GitHubChecker) { u.GhChecker = c }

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
	s.starAsk.Value = !st.Settings.StarAsk.Off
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
	if s.starAsk.Value == st.Settings.StarAsk.Off {
		cmds = append(cmds, core.SetStarAskOff{Off: !s.starAsk.Value})
	}
	return cmds
}

func (u *SettingsView) githubOwnRepo(sp core.Space) string {
	if u.Pulls() == nil {
		return ""
	}
	for _, wt := range sp.Worktrees {
		if list, ok := u.Pulls().PullRequests(wt.ID); ok && list.Repo.Name != "" {
			return list.Repo.String()
		}
	}
	return ""
}

func (u *SettingsView) githubPage(gtx layout.Context) layout.Dimensions {
	s := &u.Settings.github
	s.seed(u.State())
	for _, g := range u.State().MCP.Concierge {
		if c := s.revoke["concierge\x00"+githubGrantKey(g)]; c != nil && c.Clicked(gtx) {
			u.Sink().Push(core.RevokeGitHubGrant{Caller: core.CallerConcierge, Grant: g})
		}
	}
	if s.signIn.Clicked(gtx) {
		u.StartLogin()
	}
	if s.signOut.Clicked(gtx) {
		u.Sink().Push(core.GitHubLogout{})
	}
	if s.star.Clicked(gtx) {
		if u.starLogin() != "" {
			u.Sink().Push(core.StarBento{})
		} else {
			u.Sink().Push(core.OpenStarPage{})
		}
	}
	if s.openStar.Clicked(gtx) {
		u.Sink().Push(core.OpenStarPage{})
	}
	for i, n := range core.CloneNames {
		if s.clonePick[i].Clicked(gtx) {
			s.cloneName = n
		}
	}
	if s.reads.Clicked(gtx) {
		if sp, ok := u.State().Space(u.State().ActiveSpaceID); ok {
			u.StackDialog(func() { u.OpenSpacePermissions(sp, PermChosenGitHub) })
			return layout.Dimensions{}
		}
	}
	b := u.NewRows(uiview.PageGitHub)
	u.githubRows(b)
	return u.LayoutRows(gtx, b)
}

func (u *SettingsView) githubRows(b *PageRows) {
	s := &u.Settings.github
	s.seed(u.State())
	u.githubAccountRows(b)
	u.githubViewedRows(b)
	u.githubCloneRows(b, "")
	u.githubStarRows(b)
	b.Group("github-reads", "What agents may read", nil)
	sp, ok := u.State().Space(u.State().ActiveSpaceID)
	var link layout.Widget
	if ok {
		link = func(gtx layout.Context) layout.Dimensions {
			return u.dimLink(gtx, &s.reads, "link:github-space-reads", sp.Name+" › Tools and Permissions ›")
		}
	}
	b.Row(LookRow{ID: "link:github-space-reads", Label: "A space's agents", Control: link,
		LineW: u.Area("settings:github-reads-elsewhere", u.NoteColour("Read what their own space allows, under github.", theme.TextDim))},
		"What a space's agents may read on GitHub, and the reads granted to one task, are that space's: on its own Tools and permissions page, under github.")
	if len(u.State().MCP.Concierge) == 0 {
		return
	}
	b.Group("github-concierge", "The Concierge, until you quit bento", nil)
	for _, g := range u.State().MCP.Concierge {
		id := "btn:github-revoke:concierge:" + githubGrantKey(g)
		b.InGroup(u.githubGrantRow(clickable(s.revoke, "concierge\x00"+githubGrantKey(g)), id, "the Concierge, in every space it works in, until you quit bento", g, true))
		b.found(id, "The Concierge "+g.Words(), "None of these allows a write: comments, reviews, pushes and merges always ask on a card. Revoke holds from the next read, with Undo.")
	}
}

func taskWho(who string, _ bool) string {
	if strings.HasPrefix(who, "the ") {
		return uiview.Capitalise(who)
	}
	return who
}

func githubGrantKey(g core.GitHubGrant) string {
	k := g.Repo + ":" + string(g.Area)
	if g.Number > 0 {
		k += ":" + uiview.Itoa(g.Number)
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

func (u *SettingsView) taskAgents(wt core.Worktree) (who string, many bool) {
	var names []string
	for _, ag := range u.State().Agents {
		if ag.WorktreeID == wt.ID {
			names = append(names, ag.Name)
		}
	}
	switch len(names) {
	case 0:
		return "the agents in " + wt.DisplayName(), true
	case 1:
		return kit.CmpOr(names[0], "the agent") + " in " + wt.DisplayName(), false
	}
	return "the " + uiview.Itoa(len(names)) + " agents in " + wt.DisplayName(), true
}

func (u *SettingsView) githubField(gtx layout.Context, id string, ed *widget.Editor, hint string) layout.Dimensions {
	border := theme.BorderLight
	if gtx.Source.Focused(ed) {
		border = theme.Accent
	}
	u.TextField(ed, uiview.AreaPane)
	return u.InputBox(gtx, border, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		es := material.Editor(u.Th.Theme, ed, hint)
		es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontUI, theme.TextSizeNote, theme.Text, theme.TextFaint, theme.TextSelection
		return u.Area(id, es.Layout)(gtx)
	})
}

func (u *SettingsView) githubAccountRows(b *PageRows) {
	s := &u.Settings.github
	b.Group("github-account", "Your GitHub", nil)
	var auth forge.AuthState
	if u.Pulls() != nil {
		auth = u.Pulls().GitHubAuth()
	}
	control := besides(u.plainWords("github-signed-out", "Not signed in", true), u.smallButton(&s.signIn, "btn:github-sign-in", core.GitHubSignInLabel))
	if auth.LoggedIn {
		who := auth.Login
		if auth.Source != "" {
			who += ", from " + string(auth.Source) + "'s sign-in"
		}
		control = besides(u.plainWords("github-signed-in", who, false), u.smallButton(&s.signOut, "btn:github-sign-out", "Sign Out"))
	}
	b.Row(LookRow{ID: "btn:github-sign-in", Label: "Account", Named: core.GitHubSignInLabel, Control: control, Line: "Agents never see it; a push goes with git's own credentials."},
		"bento reads issues and pull requests, opens them and merges with this sign-in. Not signed in, agents still work and commit, and a start card says what waits for a sign-in. A push goes with git's own credentials: over HTTPS, run gh auth setup-git once, so git uses your GitHub sign-in; over SSH, your key does. Each space's GitHub page tries a push without sending anything.")
}

func (u *SettingsView) githubCloneRows(b *PageRows, own string) {
	s := &u.Settings.github
	b.Group("github-clones", "Where new clones go", nil)
	folderField := func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(360))
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		u.TextField(&s.cloneFolder, uiview.AreaPane)
		return u.PathAround("field:github-clone-folder", &s.cloneFolder, uiview.PathOpts{Kind: filepick.Folder, Title: "Where new clones go", Button: "Choose Folder", Row: true}, func(gtx layout.Context) layout.Dimensions {
			return u.lookEditor(gtx, "field:github-clone-folder", &s.cloneFolder, core.DefaultCloneFolder, true)
		})(gtx)
	}
	b.Row(u.macRow("github.clone_folder", LookRow{ID: "field:github-clone-folder", Label: "Folder", Named: "Where new clones go", Control: folderField}),
		"When the Concierge clones a repository for a link you paste. The card shows the folder before anything is cloned, and you can change it there.")
	owner, name, ok := strings.Cut(own, "/")
	if !ok {
		owner, name = "actualbudget", "actual"
	}
	folder := core.CloneSettings{Folder: strings.TrimSpace(s.cloneFolder.Text())}
	ids := make([]string, len(core.CloneNames))
	for i, n := range core.CloneNames {
		ids[i] = n.Label()
	}
	track := func(gtx layout.Context) layout.Dimensions {
		on := -1
		for i, n := range core.CloneNames {
			if s.cloneName == n {
				on = i
			}
		}
		return u.LookTrack(gtx, "btn:github-clone-name", ids, ids, on, kit.ArrowChooses, func(i int) { s.cloneName = core.CloneNames[i] })
	}
	b.Row(u.macRow("github.clone_name", LookRow{ID: "btn:github-clone-name", Label: "Name", Control: track,
		Line: folder.PathFor(s.cloneName, owner, name) + ", for " + owner + "/" + name}),
		"If that folder is already taken by another repository, the card proposes Owner-repo instead.")
}

func (u *SettingsView) githubCheck(gtx layout.Context, i int, f core.RowFact) layout.Dimensions {
	ic, c, ink := u.Icons().CheckOK, theme.PROpen, theme.Text
	switch {
	case f.Warn:
		ic, c = u.Icons().CheckFail, theme.Batch
	case f.No:
		ic, c, ink = nil, theme.TextFaint, theme.TextDim
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Dp(16)
			if ic == nil {
				return u.Label(theme.FontUI, theme.TextSizeNote, c, "–").Layout(gtx)
			}
			return layout.Inset{Top: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return kit.SmallIconColour(gtx, ic, 14, c) })
		}),
		kit.Hspace(6),
		layout.Flexed(1, u.Area("github-check:"+string(f.Kind)+":"+strconv.Itoa(i), u.Label(theme.FontUI, theme.TextSizeNote, ink, f.Text).Layout)),
	)
}

func (u *SettingsView) githubViewedRows(b *PageRows) {
	s := &u.Settings.github
	b.Group("github-viewed", "Pull requests you review", nil)
	b.Row(u.macRow("github.viewed_sync", LookRow{ID: "check:github-viewed", Label: "Tick GitHub's Viewed box with your ✓", Control: u.boolSwitch("check:github-viewed", &s.viewed), Line: viewedSyncLine}),
		viewedSyncWords)
}

const viewedSyncLine = "Your ✓ ticks the Viewed box on github.com and back; nothing else is posted, until you turn this off."

const viewedSyncWords = "Your ✓ (Reviewed) on a file of a pull request bento shows you ticks that file's Viewed box on github.com, " +
	"and a box you tick or untick there does the same to your ✓ here; GitHub's \"changed since viewed\" brings the file's dot back. " +
	"Only your ✓ goes there, never what you only read. The box is your own on github.com: nobody else sees it, " +
	"and bento never comments, reviews or changes anything others see through it. Until you turn this off."

func (u *SettingsView) starLogin() string {
	if u.Pulls() == nil {
		return ""
	}
	if auth := u.Pulls().GitHubAuth(); auth.LoggedIn {
		return auth.Login
	}
	return ""
}

var starAnswerWords = map[core.StarAnswer]string{
	core.StarAnswerStarred: "Star",
	core.StarAnswerOpened:  "Open on GitHub",
	core.StarAnswerAlready: "Already Starred",
	core.StarAnswerLater:   "Not Now",
	core.StarAnswerNo:      "No Thanks",
}

func (u *SettingsView) githubStarRows(b *PageRows) {
	s := &u.Settings.github
	b.Group("github-star", "bento on GitHub", nil)
	login := u.starLogin()
	label, line := "★ Star on GitHub ↗", "Opens github.com/"+core.StarRepo+" in your browser. Stars are public."
	if login != "" {
		label = "★ Star as @" + login
		line = "Stars " + core.StarRepo + " from @" + login + " at once, with Undo. Stars are public."
	}
	control := besides(u.smallButton(&s.star, "btn:github-star", label), u.smallButton(&s.openStar, "btn:github-star-open", "Open on GitHub ↗"))
	if login == "" {
		control = u.smallButton(&s.star, "btn:github-star", label)
	}
	b.Row(LookRow{ID: "btn:github-star", Label: "bento's repository", Named: "Star bento on GitHub", Control: control, Line: line},
		"A star on ThreeDotsLabs/bento helps other people find bento. bento never reads whether you starred it.")
	ask := u.State().Settings.StarAsk
	askLine := "Once you've used bento for two weeks, after work lands; at most twice."
	if w, ok := starAnswerWords[ask.Answer]; ok {
		askLine = "You answered " + w + " on " + ask.AnsweredAt.Format("Jan 2") + "."
	}
	b.Row(u.macRow("github.star_ask", LookRow{ID: "check:github-star-ask", Label: "Ask about a star", Control: u.boolSwitch("check:github-star-ask", &s.starAsk), Line: askLine}),
		"Off, bento never asks by itself; on again, a No Thanks is forgotten. Help › Star bento on GitHub… stays either way.")
}
