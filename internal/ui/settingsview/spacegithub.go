package settingsview

import (
	"slices"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/layout"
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
	segs [3]widget.Clickable
	ids  [3]string
}

var githubAnswers = [3]core.GrantAnswer{core.GrantNo, core.GrantAsk, core.GrantYes}

func (f *SpaceGitHubForm) load(sp core.Space) {
	f.rows, f.loaded = cloneGrantRows(sp.GitHub), cloneGrantRows(sp.GitHub)
	f.add.SingleLine, f.add.Submit = true, true
	f.check.SingleLine = true
	f.cells = map[string]*githubCell{}
	f.remove = map[string]*widget.Clickable{}
	f.revoke = map[string]*widget.Clickable{}
	f.list.Axis = layout.Vertical
}

func (f *SpaceGitHubForm) commands(space core.ID) []core.Command {
	if f.cells == nil || sameGrantRows(f.rows, f.loaded) {
		return nil
	}
	return []core.Command{core.SetGitHubGrants{SpaceID: space, Rows: cloneGrantRows(f.rows)}}
}

func (f *SpaceGitHubForm) Targets() []event.Tag { return []event.Tag{&f.add, &f.check} }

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

func (f *SpaceGitHubForm) shown() []core.GitHubGrantRow {
	rows := f.rows
	if !slices.ContainsFunc(rows, func(r core.GitHubGrantRow) bool { return r.Repo == core.EveryOtherRepo }) {
		rows = append(slices.Clone(rows), core.GitHubGrantRow{Repo: core.EveryOtherRepo})
	}
	return rows
}

func (f *SpaceGitHubForm) setCell(repo string, area core.GitHubArea, answer core.GrantAnswer) {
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
	b.Row(LookRow{ID: "space-github-reads-line", Label: "Reads on GitHub", Control: func(gtx layout.Context) layout.Dimensions {
		return u.moreLink(gtx, &f.reads, "link:space-github-reads", "Tools and Permissions › github")
	}, Line: "What agents in " + sp.Name + " may read there, with every other server's tools."}, "")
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
			return layout.Inset{Top: r.top}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return InWell(gtx, part, r.w) })
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *SettingsView) spaceGitHubReadRows(b *PageRows, f *SpaceGitHubForm, sp core.Space) {
	own := u.githubOwnRepo(sp)
	b.Widget(0, u.Area("perms-head:github", u.Label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, "github").Layout))
	b.Widget(2, u.NoteColour("bento's own: GitHub's hosted server, read-only, with your sign-in, which agents never see. Kept by bento on this Mac, not in the space's files.", theme.TextDim))
	if u.githubReplaced(sp) {
		b.Widget(4, u.Area("perms-github-replaced", u.NoteColour("Replaced by bento's github: your own github server gives way in bento's agents, the same GitHub, read-only, by these rows; writes go through cards.", theme.TextDim)))
	}
	b.Widget(10, u.NoteColour(githubReadsSentence(sp.Name, own), theme.Text))
	b.aside("The rows below decide before that.")
	b.Widget(6, u.LevelLegend("github-legend", githubLegend[:], ""))

	b.Section("github-matrix", "Every agent in "+sp.Name+", until you change it here")
	for i, row := range f.shown() {
		name, why := row.Repo, "added by you"
		switch {
		case row.Repo == core.EveryOtherRepo:
			name, why = "Every other repo", "public or private, any owner"
		case row.Repo == core.SearchesRow:
			name, why = "Searches across GitHub", "calls that name no repository, any words"
		case strings.HasSuffix(row.Repo, "/*"):
			name, why = strings.TrimSuffix(row.Repo, "*")+"…", "any other repo of this owner"
		case own != "" && strings.EqualFold(row.Repo, own):
			why = "this space's own repo"
		}
		var remove layout.Widget
		if row.Repo != core.EveryOtherRepo {
			c := clickable(f.remove, row.Repo)
			remove = func(gtx layout.Context) layout.Dimensions {
				return u.QuietLink(gtx, c, "btn:github-remove:"+row.Repo, "Remove")
			}
		}
		wide := !(own != "" && strings.EqualFold(row.Repo, own))
		b.Widget(6, func(gtx layout.Context) layout.Dimensions {
			return u.Area("settings:github-row:"+row.Repo, func(gtx layout.Context) layout.Dimensions {
				return u.githubBlock(gtx, f, sp, row, name, why, remove, i == 0, wide)
			})(gtx)
		})
		b.Entry("settings:github-row:"+row.Repo, name)
	}
	b.Widget(10, func(gtx layout.Context) layout.Dimensions {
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
	b.aside("A row's areas start as Ask. Rows are checked top to bottom: the first that names the repository decides, and Every other repo is last; a repository no row names follows the sentence above. Always Allow in " + sp.Name + " on an agent's prompt adds the repository's own row at the top.")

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
		b.Note("None. A read an agent's prompt allows for its task alone is listed here, until its worktree is removed.")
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
			return u.NoteColour("What an agent in "+sp.Name+" that reads it would meet, area by area.", theme.TextDim)(gtx)
		}
		return u.Area("github-check-answer", u.NoteColour(CheckRepo(f.shown(), repo), theme.Text))(gtx)
	})
	b.Widget(16, kit.Hline(theme.Border))
	b.aside("Anything not listed asks. None of these allows a write: comments, reviews, pushes and merges always ask on a card. Revoke holds from the agent's next read; its balloon has Undo for 10 seconds.")
}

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

var githubLegend = [3][2]string{{"Allow", "reads without asking"}, {"Ask", "a prompt above the agent's terminal"}, {"Off", "refused, and the agent told why"}}

func (u *SettingsView) githubCell(gtx layout.Context, f *SpaceGitHubForm, row core.GitHubGrantRow, area core.GitHubArea) layout.Dimensions {
	key := row.Repo + "\x00" + string(area)
	c := f.cells[key]
	id := "settings:github-cell:" + row.Repo + ":" + string(area)
	if c == nil {
		c = &githubCell{}
		for i, w := range LevelWords {
			c.ids[i] = id + ":" + strings.ToLower(w)
		}
		f.cells[key] = c
	}
	for i := range c.segs {
		if c.segs[i].Clicked(gtx) {
			f.setCell(row.Repo, area, githubAnswers[i])
		}
	}
	return u.LevelTrack(gtx, c.segs[:], nil, c.ids[:], LevelWords[:], githubLevel(row.Areas[area]), kit.ArrowMoves, id, nil)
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

func (u *SettingsView) githubBlock(gtx layout.Context, f *SpaceGitHubForm, sp core.Space, row core.GitHubGrantRow, name, why string, remove layout.Widget, first, wide bool) layout.Dimensions {
	children := make([]layout.FlexChild, 0, 4+2*len(core.GitHubAreas))
	if !first {
		children = append(children, layout.Rigid(kit.Hline(theme.Border)), kit.Vspace(theme.Pad))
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
						l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, why)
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
		if wide && row.Areas[a] == core.GrantYes {
			allowed = append(allowed, areaWords(a))
		}
	}
	if len(allowed) > 0 {
		words := "Every agent in " + sp.Name + " reads " + uiview.AndWords(allowed) + " without asking, a private repository's too."
		children = append(children, kit.Vspace(2), layout.Rigid(kit.LabelledBox("settings:github-row:"+row.Repo+":wider", u.NoteColour(words, theme.TextDim))))
	}
	for _, a := range core.GitHubAreas {
		wider := wide && row.Areas[a] == core.GrantYes
		children = append(children, kit.Vspace(theme.PadSmall), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.githubAreaRow(gtx, f, row, a, wider)
		}))
	}
	children = append(children, kit.Vspace(theme.PadSmall))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *SettingsView) githubAreaRow(gtx layout.Context, f *SpaceGitHubForm, row core.GitHubGrantRow, a core.GitHubArea, wider bool) layout.Dimensions {
	head := "github-head:" + string(a)
	name := func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, a.Label())
		l.MaxLines, l.WrapPolicy = 0, text.WrapWords
		return u.Area(head, l.Layout)(gtx)
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			col := min(gtx.Dp(githubAreaColumn), gtx.Constraints.Max.X/2)
			gtx.Constraints.Min.X, gtx.Constraints.Max.X = col, col
			if !wider {
				return name(gtx)
			}
			return u.CautionBefore(gtx, "settings:github-cell:"+row.Repo+":"+string(a), name)
		}),
		kit.Hspace(theme.Pad),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.githubCell(gtx, f, row, a) }),
	)
}

func areaWords(a core.GitHubArea) string {
	l := a.Label()
	if len(l) > 1 && strings.ToUpper(l[:2]) == l[:2] {
		return l
	}
	return kit.LowerFirst(l)
}

const githubAreaColumn unit.Dp = 150

const githubAddRow unit.Dp = 440

func (u *SettingsView) githubCheckRows(b *PageRows, f *SpaceGitHubForm, sp core.Space) {
	title := "What " + sp.Name + " can do on GitHub"
	if u.GhChecker == nil {
		b.Group("github-checks", title, nil)
		b.Row(LookRow{ID: "github-checks:none", Label: "Not read", Control: u.PlainValue("bento hasn't read what this space can do on GitHub", true)}, "")
		return
	}
	facts, at, ok := u.GhChecker.GitHubChecks(sp.ID)
	b.Group("github-checks", title, func(gtx layout.Context) layout.Dimensions {
		since, checking := u.GhChecker.GitHubChecking(sp.ID)
		var load kit.Load
		if checking {
			load = kit.Load{What: "git and GitHub are checking what " + sp.Name + " can do", Op: "github/checks", Since: since}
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
				return layout.Inset{Right: 8}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "read "+at.Format("15:04")).Layout)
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
		b.Row(LookRow{ID: "github-checks:reading", Label: "Checking", Control: u.PlainValue("the sign-in, your permission, a push to each remote without sending anything, auto-merge and the base's rules…", true)}, "")
		return
	}
	for i, fact := range facts {
		b.Row(LookRow{ID: "github-fact:" + uiview.Itoa(i), Label: factLabel(fact.Kind), Control: func(gtx layout.Context) layout.Dimensions {
			return u.githubFact(gtx, i, fact)
		}}, fact.Text)
	}
}

func (u *SettingsView) githubFact(gtx layout.Context, i int, f core.RowFact) layout.Dimensions {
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
	return LevelWords[githubLevel(a)]
}
