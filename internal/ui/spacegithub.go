package ui

import (
	"slices"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type spaceGitHubForm struct {
	rows, loaded []core.GitHubGrantRow

	add        widget.Editor
	addBtn     widget.Clickable
	check      widget.Editor
	cells      map[string]*githubCell
	remove     map[string]*widget.Clickable
	revoke     map[string]*widget.Clickable
	checkAgain widget.Clickable
	reads      widget.Clickable
	asked      bool
	list       widget.List
}

type githubCell struct {
	btn  widget.Clickable
	menu menu
}

func (f *spaceGitHubForm) load(sp core.Space) {
	f.rows, f.loaded = cloneGrantRows(sp.GitHub), cloneGrantRows(sp.GitHub)
	f.add.SingleLine, f.add.Submit = true, true
	f.check.SingleLine = true
	f.cells = map[string]*githubCell{}
	f.remove = map[string]*widget.Clickable{}
	f.revoke = map[string]*widget.Clickable{}
	f.list.Axis = layout.Vertical
}

func (f *spaceGitHubForm) commands(space core.ID) []core.Command {
	if f.cells == nil || sameGrantRows(f.rows, f.loaded) {
		return nil
	}
	return []core.Command{core.SetGitHubGrants{SpaceID: space, Rows: cloneGrantRows(f.rows)}}
}

func (f *spaceGitHubForm) targets() []event.Tag { return []event.Tag{&f.add, &f.check} }

func cloneGrantRows(rows []core.GitHubGrantRow) []core.GitHubGrantRow {
	out := make([]core.GitHubGrantRow, len(rows))
	for i, r := range rows {
		out[i] = core.GitHubGrantRow{Repo: r.Repo, Areas: map[core.GitHubArea]core.GrantAnswer{}}
		for k, v := range r.Areas {
			if v != core.GrantAsk {
				out[i].Areas[k] = v
			}
		}
	}
	return out
}

func sameGrantRows(a, b []core.GitHubGrantRow) bool {
	a, b = cloneGrantRows(a), cloneGrantRows(b)
	return slices.EqualFunc(a, b, func(x, y core.GitHubGrantRow) bool {
		if x.Repo != y.Repo || len(x.Areas) != len(y.Areas) {
			return false
		}
		for k, v := range x.Areas {
			if y.Areas[k] != v {
				return false
			}
		}
		return true
	})
}

func (f *spaceGitHubForm) shown() []core.GitHubGrantRow {
	rows := f.rows
	if !slices.ContainsFunc(rows, func(r core.GitHubGrantRow) bool { return r.Repo == core.EveryOtherRepo }) {
		rows = append(slices.Clone(rows), core.GitHubGrantRow{Repo: core.EveryOtherRepo})
	}
	return rows
}

func (f *spaceGitHubForm) setCell(repo string, area core.GitHubArea, answer core.GrantAnswer) {
	i := slices.IndexFunc(f.rows, func(r core.GitHubGrantRow) bool { return r.Repo == repo })
	if i < 0 {
		f.rows = append(f.rows, core.GitHubGrantRow{Repo: repo, Areas: map[core.GitHubArea]core.GrantAnswer{}})
		i = len(f.rows) - 1
	}
	if f.rows[i].Areas == nil {
		f.rows[i].Areas = map[core.GitHubArea]core.GrantAnswer{}
	}
	if answer == core.GrantAsk {
		delete(f.rows[i].Areas, area)
	} else {
		f.rows[i].Areas[area] = answer
	}
}

func (f *spaceGitHubForm) addRow(typed string) bool {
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
	if i := slices.IndexFunc(f.rows, func(r core.GitHubGrantRow) bool { return r.Repo == core.EveryOtherRepo }); i >= 0 {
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

func (u *UI) spaceGitHubTab(gtx layout.Context, d *dialogState) layout.Dimensions {
	sp, ok := u.state.Space(d.target)
	if !ok {
		return layout.Dimensions{}
	}
	f := &d.github
	if f.cells == nil {
		f.load(sp)
	}
	if f.reads.Clicked(gtx) {
		u.openSpaceSettingsOn(sp, spaceTabMCP)
		d.mcp.load(u.state, sp)
		d.mcp.perms.choose(permChosenGitHub)
		return layout.Dimensions{}
	}
	u.githubCheckClicks(gtx, f, sp)
	b := u.newRows(pageGitHub)
	b.widget(0, func(gtx layout.Context) layout.Dimensions {
		return u.linkedText(gtx, "space-github-reads-line", "What agents in "+sp.Name+" may read on GitHub is in Permissions › github, with every other server's tools.",
			"Permissions › github", &f.reads, "link:space-github-reads", theme.TextSizeNote, theme.TextDim)
	})
	u.githubCheckRows(b, f, sp, false)
	if u.ghChecker == nil {
		b.note("bento hasn't read what this space can do on GitHub.")
	}
	return u.scrolled(gtx, &f.list, b.flex)
}

func (u *UI) githubCheckClicks(gtx layout.Context, f *spaceGitHubForm, sp core.Space) {
	c := u.ghChecker
	if c == nil {
		return
	}
	if f.checkAgain.Clicked(gtx) {
		if !c.GitHubChecking(sp.ID) {
			c.CheckGitHub(sp.ID)
		}
	} else if _, _, ok := c.GitHubChecks(sp.ID); !ok && !f.asked {
		f.asked = true
		c.CheckGitHub(sp.ID)
	}
}

func (u *UI) spaceGitHubClicks(gtx layout.Context, f *spaceGitHubForm, sp core.Space) {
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
	if (f.addBtn.Clicked(gtx) || submitted) && f.addRow(f.add.Text()) {
		f.add.SetText("")
	}
	for _, r := range f.shown() {
		if c := f.remove[r.Repo]; c != nil && c.Clicked(gtx) {
			f.rows = slices.DeleteFunc(f.rows, func(x core.GitHubGrantRow) bool { return x.Repo == r.Repo })
		}
	}
	for _, wt := range sp.Worktrees {
		for _, g := range wt.GitHubGrants {
			if c := f.revoke[string(wt.ID)+"\x00"+githubGrantKey(g)]; c != nil && c.Clicked(gtx) {
				u.sink.Push(core.RevokeGitHubGrant{WorktreeID: wt.ID, Grant: g})
			}
		}
	}
	for {
		if _, ok := f.check.Update(gtx); !ok {
			break
		}
	}
}

func (b *pageRows) flex(gtx layout.Context) layout.Dimensions {
	children := make([]layout.FlexChild, 0, len(b.rows))
	for _, r := range b.rows {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: r.top}.Layout(gtx, r.w)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

const (
	githubRepoColumn unit.Dp = 170
	githubAreaColumn unit.Dp = 62
	githubPairMin    unit.Dp = 150
	githubPairGap    unit.Dp = 16
)

func (u *UI) spaceGitHubReadRows(b *pageRows, f *spaceGitHubForm, sp core.Space) {
	own := u.githubOwnRepo(sp)
	b.widget(0, u.area("perms-head:github", u.label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, "github").Layout))
	b.widget(2, u.noteColour("bento's own: GitHub's hosted server, read-only, with your sign-in, which agents never see. Kept by bento on this Mac, not in the space's files.", theme.TextDim))
	if u.githubReplaced(sp) {
		b.widget(4, u.area("perms-github-replaced", u.noteColour("Replaced by bento's github: your own github server gives way in bento's agents, the same GitHub, read-only, by these rows; writes go through cards.", theme.TextDim)))
	}
	b.widget(10, u.noteColour(githubReadsSentence(sp.Name, own), theme.Text))
	b.aside("The rows below decide before that: Yes reads at once, Ask shows a prompt above the agent's terminal, No refuses and tells the agent why.")

	b.section("github-matrix", "Every agent in "+sp.Name+", until you take it back here")
	b.widget(0, func(gtx layout.Context) layout.Dimensions {
		if u.githubBlocks(gtx) {
			return layout.Spacer{Height: theme.PadSmall}.Layout(gtx)
		}
		cells := []layout.Widget{u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "Repository").Layout}
		for _, a := range core.GitHubAreas {
			l := u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, a.Label())
			l.MaxLines, l.WrapPolicy = 2, text.WrapWords
			cells = append(cells, u.area("github-head:"+string(a), l.Layout))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			vspace(10),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.githubCells(gtx, cells, nil) }),
			vspace(2),
			layout.Rigid(hline(theme.Border)),
		)
	})
	for i, row := range f.shown() {
		name, why := row.Repo, "added by you"
		switch {
		case row.Repo == core.EveryOtherRepo:
			name, why = "Every other repo", "public or private, any owner"
		case strings.HasSuffix(row.Repo, "/*"):
			name, why = strings.TrimSuffix(row.Repo, "*")+"…", "any other repo of this owner"
		case own != "" && strings.EqualFold(row.Repo, own):
			why = "this space's own repo"
		}
		var remove layout.Widget
		if row.Repo != core.EveryOtherRepo {
			c := clickable(f.remove, row.Repo)
			remove = func(gtx layout.Context) layout.Dimensions {
				return u.quietLink(gtx, c, "btn:github-remove:"+row.Repo, "Remove")
			}
		}
		b.widget(6, func(gtx layout.Context) layout.Dimensions {
			if u.githubBlocks(gtx) {
				return u.area("settings:github-row:"+row.Repo, func(gtx layout.Context) layout.Dimensions {
					return u.githubBlock(gtx, f, row, name, why, remove, i == 0)
				})(gtx)
			}
			cells := []layout.Widget{func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						id, l := "github-repo:"+row.Repo, u.label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, name)
						if u.textWidth(gtx, theme.FontUIMedium, theme.TextSizeNote, name) <= gtx.Constraints.Max.X {
							return u.area(id, l.Layout)(gtx)
						}
						return u.tipWith(gtx, id, name, "", tipAbove, u.area(id, l.Layout))
					}),
					layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, why).Layout),
				)
			}}
			for _, a := range core.GitHubAreas {
				cells = append(cells, func(gtx layout.Context) layout.Dimensions {
					return u.githubCell(gtx, f, row, a)
				})
			}
			return u.area("settings:github-row:"+row.Repo, func(gtx layout.Context) layout.Dimensions {
				return u.githubCells(gtx, cells, remove)
			})(gtx)
		})
		b.entry("settings:github-row:"+row.Repo, name)
	}
	b.widget(10, func(gtx layout.Context) layout.Dimensions {
		field := func(gtx layout.Context) layout.Dimensions {
			return u.githubField(gtx, "field:github-add", &f.add, "owner/repo, or owner/ for every repo of an owner")
		}
		add := func(gtx layout.Context) layout.Dimensions {
			return u.button(gtx, &f.addBtn, "btn:github-add", "Add a Repo or Owner", false)
		}
		if u.githubBlocks(gtx) {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return field(gtx)
				}),
				vspace(theme.PadSmall),
				layout.Rigid(add),
			)
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = min(gtx.Dp(260), gtx.Constraints.Max.X)
				gtx.Constraints.Max.X = gtx.Constraints.Min.X
				return field(gtx)
			}),
			hspace(theme.PadSmall),
			layout.Rigid(add),
		)
	})
	b.aside("A row's areas start as Ask. Rows are checked top to bottom: the first that names the repository decides, and Every other repo is last; a repository no row names follows the sentence above. Allow for Every Agent on an agent's prompt adds the repository's own row at the top.")

	b.section("github-tasks", "One agent each, until its worktree is removed")
	any := false
	for _, wt := range sp.Worktrees {
		for _, g := range wt.GitHubGrants {
			any = true
			c := clickable(f.revoke, string(wt.ID)+"\x00"+githubGrantKey(g))
			b.widget(6, u.githubGrantRow(c, "btn:github-revoke:"+wt.DisplayName()+":"+githubGrantKey(g), taskWho(u.taskAgents(wt)), g))
		}
	}
	if !any {
		b.note("None. A read an agent's prompt allows for its task alone is listed here, until its worktree is removed.")
	} else {
		b.widget(6, u.nowNote)
	}

	b.section("github-check", "Check a repo")
	b.widget(8, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(320))
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return u.githubField(gtx, "field:github-check", &f.check, "owner/repo")
	})
	b.widget(4, func(gtx layout.Context) layout.Dimensions {
		repo := strings.TrimSpace(f.check.Text())
		if !strings.Contains(repo, "/") {
			return u.noteColour("What an agent in "+sp.Name+" that reads it would meet, area by area.", theme.TextDim)(gtx)
		}
		return u.area("github-check-answer", u.noteColour(checkRepo(f.shown(), repo), theme.Text))(gtx)
	})
	b.widget(16, hline(theme.Border))
	b.aside("Anything not listed asks. None of these allows a write: comments, reviews, pushes and merges always ask on a card. Revoke holds from the agent's next read; its balloon has Undo for 10 seconds.")
}

func (u *UI) githubReplaced(sp core.Space) bool {
	plan, ok := u.mcpPlan(sp.ID)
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

func (u *UI) githubGrantRow(c *widget.Clickable, id, who string, g core.GitHubGrant) layout.Widget {
	what := "code, issues, pull requests, CI runs and logs, security alerts, discussions"
	if g.Area != "" {
		what = g.Area.What()
	}
	if !g.At.IsZero() {
		what += " · allowed " + allowedWhen(g.At, u.now)
	}
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(u.label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, who+" · read "+g.Words()).Layout),
					layout.Rigid(u.noteColour(what, theme.TextDim)),
				)
			}),
			hspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.nowButton(gtx, c, id, "Revoke")
			}),
		)
	}
}

func allowedWhen(at, now time.Time) string {
	at, now = at.Local(), now.Local()
	if at.Format(time.DateOnly) == now.Format(time.DateOnly) {
		return "today " + at.Format("15:04")
	}
	return at.Format("Jan 2")
}

func (u *UI) githubCell(gtx layout.Context, f *spaceGitHubForm, row core.GitHubGrantRow, area core.GitHubArea) layout.Dimensions {
	key := row.Repo + "\x00" + string(area)
	c := f.cells[key]
	if c == nil {
		c = &githubCell{}
		c.menu.area.Activation = pointer.ButtonPrimary
		c.menu.area.AbsolutePosition = true
		f.cells[key] = c
	}
	ans := row.Areas[area]
	id := "settings:github-cell:" + row.Repo + ":" + string(area)
	return c.menu.layoutLazy(u, gtx, func(gtx layout.Context) layout.Dimensions {
		return u.dropButton(gtx, &c.btn, id, nil, answerWord(ans), c.menu.area.Active())
	}, func() []menuItem {
		var out []menuItem
		for _, a := range []core.GrantAnswer{core.GrantYes, core.GrantAsk, core.GrantNo} {
			out = append(out, menuItem{id: "github-answer:" + answerWord(a), label: answerWord(a), action: func() { f.setCell(row.Repo, area, a) }})
		}
		return out
	})
}

func (u *UI) githubCells(gtx layout.Context, cells []layout.Widget, remove layout.Widget) layout.Dimensions {
	children := make([]layout.FlexChild, 0, 2*len(cells)+2)
	for i, cell := range cells {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			px := min(u.githubColumn(gtx, i), gtx.Constraints.Max.X)
			gtx.Constraints.Min.X, gtx.Constraints.Max.X = 0, px
			dims := cell(gtx)
			dims.Size.X = px
			return dims
		}), hspace(theme.PadSmall))
	}
	if remove != nil {
		children = append(children, layout.Rigid(remove))
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
}

type githubColumns struct {
	pxPerDp      float32
	areas        []int
	table, label int
}

func (u *UI) githubBlocks(gtx layout.Context) bool {
	return gtx.Constraints.Max.X < u.measureGitHubColumns(gtx).table
}

func (u *UI) githubBlock(gtx layout.Context, f *spaceGitHubForm, row core.GitHubGrantRow, name, why string, remove layout.Widget, first bool) layout.Dimensions {
	cols := u.measureGitHubColumns(gtx)
	pair := max(gtx.Dp(githubPairMin), cols.label+gtx.Dp(theme.Pad)+gtx.Dp(githubAreaColumn))
	perLine := 1
	if gtx.Constraints.Max.X >= 2*pair+gtx.Dp(githubPairGap) {
		perLine = 2
	}
	children := make([]layout.FlexChild, 0, 4+len(core.GitHubAreas))
	if !first {
		children = append(children, layout.Rigid(hline(theme.Border)), vspace(theme.Pad))
	}
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := u.label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, name)
						l.MaxLines = 0
						return u.area("github-repo:"+row.Repo, l.Layout)(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, why)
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
	for i := 0; i < len(core.GitHubAreas); i += perLine {
		line := make([]layout.FlexChild, 0, 2*perLine)
		for j, a := range core.GitHubAreas[i:min(i+perLine, len(core.GitHubAreas))] {
			if j > 0 {
				line = append(line, hspace(githubPairGap))
			}
			line = append(line, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return u.githubPair(gtx, f, row, a)
			}))
		}
		children = append(children, vspace(theme.PadSmall), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, line...)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *UI) githubPair(gtx layout.Context, f *spaceGitHubForm, row core.GitHubGrantRow, a core.GitHubArea) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, a.Label())
			l.MaxLines, l.WrapPolicy = 0, text.WrapWords
			return u.area("github-head:"+string(a), l.Layout)(gtx)
		}),
		hspace(theme.Pad),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			px := min(gtx.Dp(githubAreaColumn), gtx.Constraints.Max.X)
			gtx.Constraints.Min.X, gtx.Constraints.Max.X = 0, px
			dims := u.githubCell(gtx, f, row, a)
			dims.Size.X = px
			return dims
		}),
	)
}

func (u *UI) githubColumn(gtx layout.Context, i int) int {
	if i == 0 {
		return gtx.Dp(githubRepoColumn)
	}
	if c := u.measureGitHubColumns(gtx); i-1 < len(c.areas) {
		return c.areas[i-1]
	}
	return gtx.Dp(githubAreaColumn)
}

func (u *UI) measureGitHubColumns(gtx layout.Context) *githubColumns {
	c := &u.githubCols
	if c.pxPerDp == gtx.Metric.PxPerDp && len(c.areas) == len(core.GitHubAreas) {
		return c
	}
	c.pxPerDp, c.areas, c.label = gtx.Metric.PxPerDp, make([]int, len(core.GitHubAreas)), 0
	gap := gtx.Dp(theme.PadSmall)
	c.table = gtx.Dp(githubRepoColumn) + gap
	for j, a := range core.GitHubAreas {
		c.areas[j] = gtx.Dp(githubAreaColumn)
		for _, word := range strings.Fields(a.Label()) {
			c.areas[j] = max(c.areas[j], u.textWidth(gtx, theme.FontUIMedium, theme.TextSizeSmall, word))
		}
		c.table += c.areas[j] + gap
		c.label = max(c.label, u.textWidth(gtx, theme.FontUIMedium, theme.TextSizeSmall, a.Label()))
	}
	c.table += u.textWidth(gtx, theme.FontUI, theme.TextSizeSmall, "Remove")
	return c
}

func (u *UI) githubCheckRows(b *pageRows, f *spaceGitHubForm, sp core.Space, noted bool) {
	if u.ghChecker == nil {
		return
	}
	facts, at, ok := u.ghChecker.GitHubChecks(sp.ID)
	b.section("github-checks", "What "+sp.Name+" can do on GitHub")
	if !ok {
		b.note("Checking: the sign-in, your permission, a push to each remote without sending anything, auto-merge and the base's rules…")
		return
	}
	for i, fact := range facts {
		b.widget(3, func(gtx layout.Context) layout.Dimensions {
			return u.githubCheck(gtx, i, fact)
		})
	}
	b.widget(8, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Checked "+at.Format("15:04")).Layout),
			hspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if u.ghChecker.GitHubChecking(sp.ID) {
					return u.nowButtonBusy(gtx, &f.checkAgain, "btn:github-check-again", "Check Again")
				}
				return u.nowButton(gtx, &f.checkAgain, "btn:github-check-again", "Check Again")
			}),
		)
	})
	if !noted {
		b.widget(6, u.nowNote)
	}
}

func checkRepo(rows []core.GitHubGrantRow, repo string) string {
	for _, r := range rows {
		if !r.Matches(repo) {
			continue
		}
		by := r.Repo
		if by == core.EveryOtherRepo {
			by = "Every other repo"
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
		return strings.Join(parts, " · ") + " · by " + by
	}
	return "No row names it: read without asking when it is public or this space's own, else Ask"
}

func answerWord(a core.GrantAnswer) string {
	switch a {
	case core.GrantYes:
		return "Yes"
	case core.GrantNo:
		return "No"
	}
	return "Ask"
}
