package settingsview

import (
	"maps"
	"slices"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/layout"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type SpaceGitHubForm struct {
	rows, loaded []core.GitHubGrantRow
	star         bool
	own          []string

	add           widget.Editor
	addBtn        widget.Clickable
	check         widget.Editor
	cells         map[string]*githubCell
	writes        map[string]*githubCell
	remove        map[string]*widget.Clickable
	revoke        map[string]*widget.Clickable
	fixes         map[string]*widget.Clickable
	checkAgain    widget.Clickable
	reads, signIn widget.Clickable
	asked         bool
	list          widget.List
}

type githubCell struct {
	segs [3]widget.Clickable
	ids  [3]string
}

var githubAnswers = [3]core.GrantAnswer{core.GrantNo, core.GrantAsk, core.GrantYes}

var githubAreasShown = []core.GitHubArea{core.AreaCode, core.AreaPullRequests, core.AreaIssues, core.AreaCI, core.AreaSecurity, core.AreaDiscussions, core.AreaMerges}

func (f *SpaceGitHubForm) load(sp core.Space) {
	f.star = slices.ContainsFunc(sp.GitHub, func(r core.GitHubGrantRow) bool { return r.Repo == core.EveryOtherRepo })
	f.rows, f.loaded = splitStar(sp.GitHub), splitStar(sp.GitHub)
	f.add.SingleLine, f.add.Submit = true, true
	f.check.SingleLine = true
	f.cells = map[string]*githubCell{}
	f.writes = map[string]*githubCell{}
	f.remove = map[string]*widget.Clickable{}
	f.revoke = map[string]*widget.Clickable{}
	f.list.Axis = layout.Vertical
}

func splitStar(rows []core.GitHubGrantRow) []core.GitHubGrantRow {
	out := cloneGrantRows(rows)
	i := slices.IndexFunc(out, func(r core.GitHubGrantRow) bool { return r.Repo == core.EveryOtherRepo })
	if i < 0 {
		return out
	}
	pub, priv := cloneGrantRows(out[i : i+1])[0], cloneGrantRows(out[i : i+1])[0]
	pub.Repo, priv.Repo = core.EveryOtherPublic, core.EveryOtherPrivate
	pub.Own, priv.Own = false, false
	out = slices.Delete(out, i, i+1)
	return orderRows(append(out, pub, priv))
}

func (f *SpaceGitHubForm) saved() {
	if !sameGrantRows(f.rows, f.loaded) {
		f.star = false
	}
	f.loaded = cloneGrantRows(f.rows)
}

func (f *SpaceGitHubForm) commands(space core.ID) []core.Command {
	if f.cells == nil {
		return nil
	}
	var out []core.Command
	writes := slices.ContainsFunc(f.rows, func(r core.GitHubGrantRow) bool {
		was, _ := grantRowOf(f.loaded, r.Repo)
		return !maps.Equal(r.Writes, was.Writes)
	}) || slices.ContainsFunc(f.loaded, func(r core.GitHubGrantRow) bool {
		_, kept := grantRowOf(f.rows, r.Repo)
		return !kept && len(r.Writes) > 0
	})
	reads := !sameGrantRows(f.rows, f.loaded) || writes && f.star
	if reads {
		rows := make([]core.GitHubGrantRow, len(f.rows))
		for i, r := range f.rows {
			rows[i] = core.GitHubGrantRow{Repo: r.Repo, Areas: maps.Clone(r.Areas)}
			if rows[i].Areas == nil {
				rows[i].Areas = map[core.GitHubArea]core.GrantAnswer{}
			}
		}
		out = append(out, core.SetGitHubGrants{SpaceID: space, Rows: rows})
	}
	carried := reads && f.star && slices.ContainsFunc(f.rows, func(r core.GitHubGrantRow) bool { return r.EveryOther() && len(r.Writes) > 0 })
	if !writes && !carried {
		return out
	}
	all := core.SetGitHubWritesAll{SpaceID: space, Own: slices.Clone(f.own)}
	for _, r := range f.rows {
		if len(r.Writes) > 0 {
			all.Rows = append(all.Rows, core.GitHubWritesRow{Repo: r.Repo, Writes: maps.Clone(r.Writes)})
		}
	}
	return append(out, all)
}

func grantRowOf(rows []core.GitHubGrantRow, repo string) (core.GitHubGrantRow, bool) {
	i := slices.IndexFunc(rows, func(r core.GitHubGrantRow) bool { return strings.EqualFold(r.Repo, repo) })
	if i < 0 {
		return core.GitHubGrantRow{}, false
	}
	return rows[i], true
}

func (f *SpaceGitHubForm) Targets() []event.Tag { return []event.Tag{&f.add, &f.check} }

func cloneGrantRows(rows []core.GitHubGrantRow) []core.GitHubGrantRow {
	out := make([]core.GitHubGrantRow, len(rows))
	for i, r := range rows {
		out[i] = core.GitHubGrantRow{Repo: r.Repo, Areas: map[core.GitHubArea]core.GrantAnswer{}, Own: r.Own}
		maps.Copy(out[i].Areas, r.Areas)
		if len(r.Writes) > 0 {
			out[i].Writes = maps.Clone(r.Writes)
		}
	}
	return out
}

func sameGrantRows(a, b []core.GitHubGrantRow) bool {
	return slices.EqualFunc(a, b, func(x, y core.GitHubGrantRow) bool {
		return x.Repo == y.Repo && maps.Equal(x.Areas, y.Areas)
	})
}

func orderRows(rows []core.GitHubGrantRow) []core.GitHubGrantRow {
	rank := func(r core.GitHubGrantRow) int {
		switch r.Repo {
		case core.EveryOtherPublic:
			return 1
		case core.EveryOtherPrivate, core.EveryOtherRepo:
			return 2
		}
		return 0
	}
	slices.SortStableFunc(rows, func(a, b core.GitHubGrantRow) int { return rank(a) - rank(b) })
	return rows
}

func (f *SpaceGitHubForm) shown() []core.GitHubGrantRow {
	rows := slices.Clone(f.rows)
	var own []core.GitHubGrantRow
	for _, o := range f.own {
		if _, ok := grantRowOf(rows, o); !ok && isRepo(o) {
			own = append(own, core.GitHubGrantRow{Repo: o})
		}
	}
	rows = append(own, rows...)
	for _, r := range []string{core.EveryOtherPublic, core.EveryOtherPrivate} {
		if _, ok := grantRowOf(rows, r); !ok {
			rows = append(rows, core.GitHubGrantRow{Repo: r})
		}
	}
	return orderRows(rows)
}

func isRepo(repo string) bool {
	owner, name, ok := strings.Cut(repo, "/")
	return ok && owner != "" && name != "" && name != "*" && !strings.Contains(name, "/")
}

func (f *SpaceGitHubForm) isOwn(repo string) bool {
	return isRepo(repo) && slices.ContainsFunc(f.own, func(o string) bool { return strings.EqualFold(o, repo) })
}

func (f *SpaceGitHubForm) readDefault(repo string) core.GrantAnswer {
	if repo == core.EveryOtherPublic || f.isOwn(repo) {
		return core.GrantYes
	}
	return core.GrantAsk
}

func (f *SpaceGitHubForm) readLevel(row core.GitHubGrantRow, area core.GitHubArea) int {
	if a, ok := row.Areas[area]; ok {
		return githubLevel(a)
	}
	return githubLevel(f.readDefault(row.Repo))
}

func (f *SpaceGitHubForm) rowAt(repo string) int {
	i := slices.IndexFunc(f.rows, func(r core.GitHubGrantRow) bool { return strings.EqualFold(r.Repo, repo) })
	if i >= 0 {
		return i
	}
	row := core.GitHubGrantRow{Repo: repo, Areas: map[core.GitHubArea]core.GrantAnswer{}}
	if isRepo(repo) {
		f.rows = slices.Insert(f.rows, 0, row)
	} else {
		f.rows = orderRows(append(f.rows, row))
	}
	return slices.IndexFunc(f.rows, func(r core.GitHubGrantRow) bool { return r.Repo == repo })
}

func (f *SpaceGitHubForm) setCell(repo string, area core.GitHubArea, answer core.GrantAnswer) {
	i := f.rowAt(repo)
	if f.rows[i].Areas == nil {
		f.rows[i].Areas = map[core.GitHubArea]core.GrantAnswer{}
	}
	if answer == f.readDefault(repo) {
		delete(f.rows[i].Areas, area)
	} else {
		f.rows[i].Areas[area] = answer
	}
}

func (f *SpaceGitHubForm) setWrite(repo string, area core.GitHubArea, answer core.GrantAnswer) {
	if answer == core.GrantYes && !f.isOwn(repo) {
		return
	}
	i := f.rowAt(repo)
	if answer == core.GrantAsk {
		delete(f.rows[i].Writes, area)
		if len(f.rows[i].Writes) == 0 {
			f.rows[i].Writes = nil
		}
		return
	}
	if f.rows[i].Writes == nil {
		f.rows[i].Writes = map[core.GitHubArea]core.GrantAnswer{}
	}
	f.rows[i].Writes[area] = answer
}

func (f *SpaceGitHubForm) allLevels() (read, write int) {
	read, write = -2, -2
	agree := func(at *int, on int) {
		switch {
		case *at == -2:
			*at = on
		case *at != on:
			*at = -1
		}
	}
	for _, r := range f.shown() {
		for _, a := range core.GitHubAreas {
			agree(&read, f.readLevel(r, a))
		}
		for _, a := range core.GitHubWriteAreas {
			agree(&write, githubLevel(r.Writes[a]))
		}
	}
	return max(read, -1), max(write, -1)
}

func (f *SpaceGitHubForm) setAllReads(answer core.GrantAnswer) {
	for _, r := range f.shown() {
		for _, a := range core.GitHubAreas {
			f.setCell(r.Repo, a, answer)
		}
	}
}

func (f *SpaceGitHubForm) setAllWrites(answer core.GrantAnswer) {
	for _, r := range f.shown() {
		if answer == core.GrantYes && !f.isOwn(r.Repo) {
			continue
		}
		for _, a := range core.GitHubWriteAreas {
			f.setWrite(r.Repo, a, answer)
		}
	}
}

func (f *SpaceGitHubForm) addRow(typed string) bool {
	repo := strings.TrimSpace(typed)
	if strings.HasSuffix(repo, "/") {
		repo += "*"
	}
	owner, name, ok := strings.Cut(repo, "/")
	if !ok || owner == "" || name == "" || strings.Contains(name, "/") {
		return false
	}
	if slices.ContainsFunc(f.rows, func(r core.GitHubGrantRow) bool { return strings.EqualFold(r.Repo, repo) }) {
		return false
	}
	at := len(f.rows)
	if i := slices.IndexFunc(f.rows, func(r core.GitHubGrantRow) bool { return r.EveryOther() }); i >= 0 {
		at = i
	}
	f.rows = slices.Insert(f.rows, at, core.GitHubGrantRow{Repo: repo, Areas: map[core.GitHubArea]core.GrantAnswer{}})
	return true
}

func clickable(m map[string]*widget.Clickable, key string) *widget.Clickable {
	c := m[key]
	if c == nil {
		c = &widget.Clickable{}
		m[key] = c
	}
	return c
}

func (u *SettingsView) spaceGitHubTab(gtx layout.Context, d SettingsDialog) layout.Dimensions {
	sp, ok := u.State().Space(d.Target())
	if !ok {
		return layout.Dimensions{}
	}
	f := d.GitHub()
	if f.cells == nil {
		f.load(sp)
	}
	if f.reads.Clicked(gtx) {
		u.OpenSpaceSettingsOn(sp, uiview.SpaceTabMCP)
		d.MCP().Load(u.State(), sp)
		d.MCP().Perms.Choose(PermChosenGitHub)
		return layout.Dimensions{}
	}
	u.githubCheckClicks(gtx, f, sp)
	b := u.NewRows(uiview.PageGitHub)
	u.githubCheckRows(b, f, sp)
	b.Group("github-reads", "", nil)
	b.Row(LookRow{ID: "space-github-reads-line", Label: "What agents may do there", Control: func(gtx layout.Context) layout.Dimensions {
		return u.moreLink(gtx, &f.reads, "link:space-github-reads", uiview.SpaceTabName(uiview.SpaceTabMCP)+" › github")
	}, Line: "What agents in " + sp.Name + " read and change on GitHub is set there, repository by repository."}, "")
	return u.Scrolled(gtx, &f.list, b.flex)
}

func (u *SettingsView) githubCheckClicks(gtx layout.Context, f *SpaceGitHubForm, sp core.Space) {
	c := u.GhChecker
	if c == nil {
		return
	}
	if f.checkAgain.Clicked(gtx) {
		if _, checking := c.GitHubChecking(sp.ID); !checking {
			c.CheckGitHub(sp.ID)
		}
	} else if _, _, ok := c.GitHubChecks(sp.ID); !ok && !f.asked {
		f.asked = true
		c.CheckGitHub(sp.ID)
	}
}

func (u *SettingsView) spaceGitHubClicks(gtx layout.Context, f *SpaceGitHubForm, sp core.Space) {
	submitted := false
	for {
		ev, ok := f.add.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); ok {
			submitted = true
		}
	}
	if f.signIn.Clicked(gtx) {
		u.GoToAppPage(uiview.PageGitHub)
	}
	if (f.addBtn.Clicked(gtx) || submitted) && f.addRow(f.add.Text()) {
		typed := strings.TrimSpace(f.add.Text())
		if strings.HasSuffix(typed, "/") {
			typed += "*"
		}
		u.saysPerm(sp, false, " added", "github", githubRowWords(typed))
		f.add.SetText("")
	}
	for _, r := range f.shown() {
		if c := f.remove[r.Repo]; c != nil && c.Clicked(gtx) {
			u.saysPerm(sp, false, " removed", "github", githubRowWords(r.Repo))
			f.rows = slices.DeleteFunc(f.rows, func(x core.GitHubGrantRow) bool { return x.Repo == r.Repo })
		}
	}
	for _, wt := range sp.Worktrees {
		for _, g := range wt.GitHubGrants {
			if c := f.revoke[string(wt.ID)+"\x00"+githubGrantKey(g)]; c != nil && c.Clicked(gtx) {
				u.Sink().Push(core.RevokeGitHubGrant{WorktreeID: wt.ID, Grant: g})
			}
		}
	}
	for {
		if _, ok := f.check.Update(gtx); !ok {
			break
		}
	}
}

func (b *PageRows) flex(gtx layout.Context) layout.Dimensions {
	wells := make([]int, len(b.rows))
	for i, r := range b.rows {
		wells[i] = r.well
	}
	children := make([]layout.FlexChild, 0, len(b.rows))
	for i, r := range b.rows {
		part := wellOf(wells, i)
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			first, last := part == wellFirst || part == wellAlone, part == wellLast || part == wellAlone
			w := closeRow(r.close, first, last, r.w)
			haired := first || i == 0 || hairOver(b.rows[i-1].close, r.close)
			return layout.Inset{Top: r.top}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return inWell(gtx, part, haired, w) })
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *SettingsView) spaceGitHubReadRows(b *PageRows, f *SpaceGitHubForm, sp core.Space) {
	f.own = u.githubOwnAll(sp, f)
	b.Widget(0, u.Area("perms-head:github", u.Label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, "github").Layout))
	b.Widget(2, u.Area("perms-lead:github", u.NoteColour(githubLead, theme.Text)))
	b.Widget(2, u.Area("github-outside", u.NoteColour(githubOutside(sp.Name), theme.TextDim)))
	if u.githubReplaced(sp) {
		b.Widget(4, u.Area("perms-github-replaced", u.NoteColour("Replaced by bento's built-in github server: bento's agents use it under the rules below.", theme.TextDim)))
	}

	signedOut := false
	if u.Pulls() != nil {
		a := u.Pulls().GitHubAuth()
		signedOut = a.Checked && !a.LoggedIn
	}
	if signedOut {
		b.Widget(8, u.Area("perms-github-signed-out", func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, "Sign in to GitHub in ").Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.moreLink(gtx, &f.signIn, "link:perms-github-sign-in", "Settings › GitHub")
				}),
			)
		}))
	}
	b.Group("github-matrix", "", nil)
	b.Gap(10)
	trackW := 0
	for i, row := range f.shown() {
		name, why := githubRowWords(row.Repo), "added by you"
		switch {
		case row.Repo == core.EveryOtherPublic:
			why = "any owner"
		case row.Repo == core.EveryOtherPrivate:
			why = "any owner, and a repository whose visibility bento hasn't read"
		case row.Repo == core.SearchesRow:
			why = "calls that name no repository, any words"
		case strings.HasSuffix(row.Repo, "/*"):
			why = "any other repo of this owner"
		case f.isOwn(row.Repo):
			why = sp.Name + "'s own repo"
		}
		amber := false
		if w, newRemote := GitHubNewRemoteWhy(sp, row); newRemote && f.isOwn(row.Repo) {
			why, amber = w, slices.Contains(slices.Collect(maps.Values(row.Writes)), core.GrantYes)
		}
		var remove layout.Widget
		if _, stored := grantRowOf(f.rows, row.Repo); stored && !row.EveryOther() {
			c := clickable(f.remove, row.Repo)
			remove = func(gtx layout.Context) layout.Dimensions {
				return u.QuietLink(gtx, c, "btn:github-remove:"+row.Repo, "Remove")
			}
		}
		first := i == 0
		b.InGroup(func(gtx layout.Context) layout.Dimensions {
			if signedOut {
				gtx = gtx.Disabled()
				defer paint.PushOpacity(gtx.Ops, 0.5).Pop()
			}
			if trackW == 0 {
				trackW = u.changesTrackW(gtx)
			}
			return layout.Inset{Left: lookRowPadX, Right: lookRowPadX, Top: 10, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return u.Area("settings:github-row:"+row.Repo, func(gtx layout.Context) layout.Dimensions {
					return u.githubBlock(gtx, f, sp, row, name, why, amber, remove, first, trackW)
				})(gtx)
			})
		})
		b.Entry("settings:github-row:"+row.Repo, name)
	}
	b.OnPage(6, u.Area("github-write-foot", func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: lookRowPadX}.Layout(gtx, u.NoteColour(githubWriteFoot, theme.TextDim))
	}))
	b.Widget(12, func(gtx layout.Context) layout.Dimensions {
		field := func(gtx layout.Context) layout.Dimensions {
			return u.githubField(gtx, "field:github-add", &f.add, "owner/repo, or owner/ for every repo of an owner")
		}
		add := func(gtx layout.Context) layout.Dimensions {
			return u.Button(gtx, &f.addBtn, "btn:github-add", "Add a Repo or Owner", false)
		}
		if gtx.Constraints.Max.X < gtx.Dp(githubAddRow) {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return field(gtx)
				}),
				kit.Vspace(theme.PadSmall),
				layout.Rigid(add),
			)
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = min(gtx.Dp(260), gtx.Constraints.Max.X)
				gtx.Constraints.Max.X = gtx.Constraints.Min.X
				return field(gtx)
			}),
			kit.Hspace(theme.PadSmall),
			layout.Rigid(add),
		)
	})
	b.aside("Rows are read from the top: an area a row doesn't set follows the rows under it, then bento's default, with every other public and private repo last. Always Allow in " + sp.Name + " from an agent prompt adds a row for that repository at the top.")

	b.Section("github-tasks", "One agent each, until its worktree is removed")
	any := false
	for _, wt := range sp.Worktrees {
		for _, g := range wt.GitHubGrants {
			any = true
			c := clickable(f.revoke, string(wt.ID)+"\x00"+githubGrantKey(g))
			b.Widget(6, u.githubGrantRow(c, "btn:github-revoke:"+wt.DisplayName()+":"+githubGrantKey(g), taskWho(u.taskAgents(wt)), g, false))
		}
	}
	if !any {
		b.Note("None. Task-only read permissions granted from an agent prompt appear here until the worktree is removed.")
	}

	b.Section("github-check", "Check a repo")
	b.Widget(8, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(320))
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return u.githubField(gtx, "field:github-check", &f.check, "owner/repo")
	})
	b.Widget(4, func(gtx layout.Context) layout.Dimensions {
		repo := strings.TrimSpace(f.check.Text())
		if !strings.Contains(repo, "/") {
			return u.NoteColour("What an agent in "+sp.Name+" can access when reading this repository, by area.", theme.TextDim)(gtx)
		}
		return u.Area("github-check-answer", u.NoteColour(CheckRepo(f.shown(), repo), theme.Text))(gtx)
	})
	b.Widget(16, kit.Hline(theme.Border))
	b.aside("Anything unlisted asks. Revoking takes effect on the agent's next read, with 10 seconds to undo.")
}

const githubLead = "Agents read and change GitHub through bento with your sign-in, hidden from them."

func (u *SettingsView) githubReplaced(sp core.Space) bool {
	plan, ok := u.McpPlan(sp.ID)
	if !ok {
		return false
	}
	for _, x := range plan.Uses {
		if x.Route == mcp.NotHere && x.Why == mcp.WhyReplaced {
			return true
		}
	}
	return false
}

func (u *SettingsView) githubGrantRow(c *widget.Clickable, id, who string, g core.GitHubGrant, wider bool) layout.Widget {
	what := "code, issues, pull requests, CI runs and logs, security alerts, discussions"
	if g.Area != "" {
		what = g.Area.What()
	}
	line := who + " · " + what
	if !g.At.IsZero() {
		line += " · allowed " + allowedWhen(g.At, u.Now())
	}
	says := uiview.UpperFirst(g.Doing()) + " without asking"
	return func(gtx layout.Context) layout.Dimensions {
		return u.GrantRowView(gtx, kit.GrantRow{Id: strings.Replace(id, "btn:", "row:", 1), RevokeID: id, Says: says, Line: line, Wider: wider, Revoke: c})
	}
}

func allowedWhen(at, now time.Time) string {
	at, now = at.Local(), now.Local()
	if at.Format(time.DateOnly) == now.Format(time.DateOnly) {
		return "today " + at.Format("15:04")
	}
	return at.Format("Jan 2")
}

func (u *SettingsView) githubCell(gtx layout.Context, f *SpaceGitHubForm, sp core.Space, row core.GitHubGrantRow, area core.GitHubArea) layout.Dimensions {
	id := "settings:github-cell:" + row.Repo + ":" + string(area)
	c := githubCellOf(f.cells, row.Repo+"\x00"+string(area), id)
	return u.changesTrack(gtx, c, id, f.readLevel(row, area), -1, "", func(i int) {
		u.saysLevel(sp, false, levelWord(f.readLevel(row, area)), LevelWords[i], "github", githubRowWords(row.Repo), area.Label(), "Read")
		f.setCell(row.Repo, area, githubAnswers[i])
	})
}

func (u *SettingsView) githubWriteCell(gtx layout.Context, f *SpaceGitHubForm, sp core.Space, row core.GitHubGrantRow, area core.GitHubArea) layout.Dimensions {
	id := GitHubWriteCell(row.Repo, area)
	c := githubCellOf(f.writes, row.Repo+"\x00"+string(area), id)
	greyed, why := -1, ""
	if !f.isOwn(row.Repo) {
		greyed, why = 2, githubOutside(sp.Name)
	}
	return u.changesTrack(gtx, c, id, githubLevel(row.Writes[area]), greyed, why, func(i int) {
		u.saysLevel(sp, false, levelWord(githubLevel(row.Writes[area])), LevelWords[i], "github", githubRowWords(row.Repo), area.Label(), "Write")
		f.setWrite(row.Repo, area, githubAnswers[i])
	})
}

func githubCellOf(m map[string]*githubCell, key, id string) *githubCell {
	c := m[key]
	if c == nil {
		c = &githubCell{}
		for i, w := range LevelWords {
			c.ids[i] = id + ":" + strings.ToLower(w)
		}
		m[key] = c
	}
	return c
}

func githubLevel(a core.GrantAnswer) int {
	switch a {
	case core.GrantYes:
		return 2
	case core.GrantNo:
		return 0
	}
	return 1
}

func (u *SettingsView) githubBlock(gtx layout.Context, f *SpaceGitHubForm, sp core.Space, row core.GitHubGrantRow, name, why string, whyAmber bool, remove layout.Widget, first bool, trackW int) layout.Dimensions {
	wide := !f.isOwn(row.Repo) && row.Repo != core.EveryOtherPublic
	children := make([]layout.FlexChild, 0, 4+2*len(githubAreasShown))
	if first && !u.changesNarrow(gtx, trackW) {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.changesHead(gtx, u.changesNameCol(gtx, trackW, 0), trackW)
			})
		}))
	}
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, name)
						l.MaxLines = 0
						return u.Area("github-repo:"+row.Repo, l.Layout)(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						c := theme.TextDim
						if whyAmber {
							c = theme.Caution
						}
						l := u.Label(theme.FontUI, theme.TextSizeSmall, c, why)
						l.MaxLines = 0
						return l.Layout(gtx)
					}),
				)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if remove == nil {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: theme.Pad}.Layout(gtx, remove)
			}),
		)
	}))
	var allowed []string
	for _, a := range core.GitHubAreas {
		if wide && f.readLevel(row, a) == 2 {
			allowed = append(allowed, areaWords(a))
		}
	}
	if len(allowed) > 0 {
		words := "Every agent in " + sp.Name + " reads " + uiview.AndWords(allowed) + " without asking, a private repository's too, until you change it here."
		children = append(children, kit.Vspace(2), layout.Rigid(kit.LabelledBox("settings:github-row:"+row.Repo+":wider", u.NoteColour(words, theme.TextDim))))
	}
	for _, a := range githubAreasShown {
		children = append(children, kit.Vspace(theme.PadSmall), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.githubAreaRow(gtx, f, sp, row, a, wide, trackW)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *SettingsView) githubAreaRow(gtx layout.Context, f *SpaceGitHubForm, sp core.Space, row core.GitHubGrantRow, a core.GitHubArea, wide bool, trackW int) layout.Dimensions {
	r := changesRow{id: "github-area:" + row.Repo + ":" + string(a), indent: theme.Indent}
	r.name = func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, a.Label())
		l.MaxLines, l.WrapPolicy = 0, text.WrapWords
		return u.Area("github-head:"+string(a), l.Layout)(gtx)
	}
	readable := slices.Contains(core.GitHubAreas, a)
	writable := slices.Contains(core.GitHubWriteAreas, a)
	if readable {
		r.read = func(gtx layout.Context) layout.Dimensions { return u.githubCell(gtx, f, sp, row, a) }
		if wide && f.readLevel(row, a) == 2 {
			r.caution = "settings:github-cell:" + row.Repo + ":" + string(a)
		}
	}
	if writable {
		r.write = func(gtx layout.Context) layout.Dimensions { return u.githubWriteCell(gtx, f, sp, row, a) }
		switch row.Writes[a] {
		case core.GrantYes:
			if r.caution == "" {
				r.caution = GitHubWriteCell(row.Repo, a)
			}
			r.lines = append(r.lines, u.changesLine(GitHubWriteCell(row.Repo, a)+":wider", githubWriteWider(sp.Name, row.Repo, a, sp.Sandbox)))
		case core.GrantNo:
			if !row.EveryOther() {
				r.lines = append(r.lines, u.changesLine(GitHubWriteCell(row.Repo, a)+":off-line", githubWriteOff(sp.Name, a)))
			}
		}
	}
	return u.changesRowView(gtx, r, trackW)
}

func areaWords(a core.GitHubArea) string {
	l := a.Label()
	if len(l) > 1 && strings.ToUpper(l[:2]) == l[:2] {
		return l
	}
	return kit.LowerFirst(l)
}

const githubAddRow unit.Dp = 440

func (u *SettingsView) githubCheckRows(b *PageRows, f *SpaceGitHubForm, sp core.Space) {
	site := uiview.HostOfSpace(u.Pulls(), u.State(), sp.ID).Words.Site
	title := "What " + sp.Name + " can do on " + site
	if u.GhChecker == nil {
		b.Group("github-checks", title, nil)
		b.Row(LookRow{ID: "github-checks:none", Label: "Not read yet", Control: u.PlainValue("bento hasn't read what this space can do on "+site+".", true)}, "")
		return
	}
	facts, at, ok := u.GhChecker.GitHubChecks(sp.ID)
	b.Group("github-checks", title, func(gtx layout.Context) layout.Dimensions {
		since, checking := u.GhChecker.GitHubChecking(sp.ID)
		var load kit.Load
		if checking {
			load = kit.Load{What: "git and " + site + " are checking what " + sp.Name + " can do", Op: "github/checks", Since: since}
		}
		said := u.ShortLoad(gtx, "github-checks-wait", load)
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				switch {
				case said != "":
					return layout.Inset{Right: 8}.Layout(gtx, kit.LabelledBox("github-checks-wait:"+said, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, said).Layout))
				case !ok:
					return layout.Dimensions{}
				}
				return layout.Inset{Right: 8}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Read at "+at.Format("15:04")).Layout)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if checking {
					return u.SmallBusyButton(gtx, &f.checkAgain, "btn:github-check-again", "Check Again")
				}
				return u.SmallButton(gtx, &f.checkAgain, "btn:github-check-again", "Check Again", false)
			}),
		)
	})
	if !ok {
		b.Row(LookRow{ID: "github-checks:reading", Label: "Checking…", Control: u.PlainValue("The sign-in, your permission, a push to each remote without sending anything, auto-merge and the base's rules.", true)}, "")
		return
	}
	for i, fact := range facts {
		b.InGroup(func(gtx layout.Context) layout.Dimensions { return u.githubFactRow(gtx, f, i, fact) })
		b.Entry("github-fact:"+uiview.Itoa(i), factLabel(fact.Kind))
	}
}

const gitSignInCommand = "gh auth setup-git"

func githubFix(text string) (says, command string) {
	says, _, ok := strings.Cut(text, " Run "+gitSignInCommand)
	if !ok {
		return text, ""
	}
	return says, gitSignInCommand
}

func (u *SettingsView) githubLeadWords(f *SpaceGitHubForm, sp core.Space) (string, kit.Colour) {
	if u.GhChecker == nil {
		return "", StateFine()
	}
	facts, _, ok := u.GhChecker.GitHubChecks(sp.ID)
	if !ok {
		return "", StateFine()
	}
	n, push := 0, true
	for _, fact := range facts {
		if fact.Warn {
			n++
			push = push && fact.Kind == core.FactPush
		}
	}
	if n == 0 {
		return "", StateFine()
	}
	words := kit.Plural(n, "thing", "things") + " to fix"
	if push {
		words += " before every push from here works"
	}
	return words + ".", StateBad()
}

func (u *SettingsView) githubFactRow(gtx layout.Context, f *SpaceGitHubForm, i int, fact core.RowFact) layout.Dimensions {
	says, command := githubFix(fact.Text)
	fact.Text = says
	id := "github-fact:" + uiview.Itoa(i)
	return u.Area("setting-row:"+id, inGroupRow(func(gtx layout.Context) layout.Dimensions {
		if command == "" {
			return u.githubFact(gtx, i, fact)
		}
		if f.fixes == nil {
			f.fixes = map[string]*widget.Clickable{}
		}
		c := clickable(f.fixes, id)
		if c.Clicked(gtx) {
			u.SetPendingCopy(command)
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.githubFact(gtx, i, fact) }),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: githubFactIn, Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
								layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "In a terminal:").Layout),
								kit.Hspace(6),
								layout.Rigid(u.Area(id+":command", u.Label(theme.FontMono, theme.TextSizeMono, theme.Text, command).Layout)),
							)
						})
					}),
				)
			}),
			kit.Hspace(12),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.rowButton(gtx, c, "btn:"+id+":copy", "Copy the Command")
			}),
		)
	}))(gtx)
}

const githubFactIn unit.Dp = 22

func (u *SettingsView) githubFact(gtx layout.Context, i int, f core.RowFact) layout.Dimensions {
	ic, c, ink := u.Icons().CheckOK, theme.PROpen, theme.Text
	switch {
	case f.Warn:
		ic, c = u.Icons().CheckFail, theme.Danger
	case f.No:
		ic, ink = nil, theme.TextDim
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Dp(16)
			if ic == nil {
				return u.StepMarkOn(theme.TextSizeNote, kit.StepSkipped)(gtx)
			}
			return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return kit.SmallIconColour(gtx, ic, 14, c) })
		}),
		kit.Hspace(6),
		layout.Flexed(1, u.Area("github-check:"+string(f.Kind)+":"+uiview.Itoa(i), func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSize, ink, f.Text)
			l.MaxLines = 0
			return layout.Inset{Top: 2}.Layout(gtx, l.Layout)
		})),
	)
}

func factLabel(k core.FactKind) string {
	switch k {
	case core.FactSignIn:
		return "Sign-in"
	case core.FactPush:
		return "Push"
	case core.FactPermission:
		return "Your permission"
	case core.FactMergeRules:
		return "The base's rules"
	}
	return uiview.UpperFirst(strings.ReplaceAll(string(k), "_", " "))
}

func CheckRepo(rows []core.GitHubGrantRow, repo string) string {
	for _, r := range rows {
		if !r.Matches(repo) {
			continue
		}
		by := r.Repo
		switch by {
		case core.EveryOtherRepo:
			by = "Every other repo"
		case core.EveryOtherPublic:
			by = "Every other public repo"
		case core.EveryOtherPrivate:
			by = "Every other private repo"
		}
		groups := map[core.GrantAnswer][]string{}
		for _, a := range core.GitHubAreas {
			groups[r.Areas[a]] = append(groups[r.Areas[a]], a.Label())
		}
		var parts []string
		for _, ans := range []core.GrantAnswer{core.GrantYes, core.GrantAsk, core.GrantNo} {
			if len(groups[ans]) > 0 {
				parts = append(parts, strings.Join(groups[ans], ", ")+": "+answerWord(ans))
			}
		}
		return strings.Join(parts, ". ") + ". Decided by " + by + "."
	}
	return "No row names it: read without asking when it is public or this space's own, else Ask."
}

func answerWord(a core.GrantAnswer) string {
	return LevelWords[githubLevel(a)]
}

func GitHubNewRemoteWhy(sp core.Space, row core.GitHubGrantRow) (string, bool) {
	if !sp.KnownReposRead || row.EveryOther() || sp.KnowsRepo(row.Repo) {
		return "", false
	}
	return "a remote of " + sp.Name + "'s checkout bento hadn't seen when it first opened this space", true
}
