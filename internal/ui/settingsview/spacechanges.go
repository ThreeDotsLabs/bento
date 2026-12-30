package settingsview

import (
	"image"
	"maps"
	"slices"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const PermChosenBento = "\x00bento"

const (
	PermBentoRow = "perms-changes:inbento"
	permToolRow  = "perms-changes:tool:"
)

func PermBentoToolRow(tool string) string { return permToolRow + tool }

func GitHubWriteCell(repo string, area core.GitHubArea) string {
	return "settings:github-write:" + repo + ":" + string(area)
}

type bentoTool struct {
	name  string
	kinds []core.ApprovalKind
}

var bentoTools = func() []bentoTool {
	order := []core.ApprovalKind{core.KindCreateWorktree, core.KindOpenTab, core.KindSendPrompt, core.KindRename, core.KindCloseTab,
		core.KindInterrupt, core.KindSetSetting, core.KindChangeSetting}
	var out []bentoTool
	for _, k := range order {
		name := core.ChangeTool(k)
		if i := slices.IndexFunc(out, func(t bentoTool) bool { return t.name == name }); i >= 0 {
			out[i].kinds = append(out[i].kinds, k)
			continue
		}
		out = append(out, bentoTool{name: name, kinds: []core.ApprovalKind{k}})
	}
	return out
}()

func BentoToolsForTest() map[string][]core.ApprovalKind {
	out := map[string][]core.ApprovalKind{}
	for _, t := range bentoTools {
		out[t.name] = t.kinds
	}
	return out
}

const bentoToolsFolded = 3

var changeAnswers = githubAnswers

func cloneChanges(c core.ChangeRules) core.ChangeRules {
	out := core.ChangeRules{InBento: c.InBento}
	if len(c.Tools) > 0 {
		out.Tools = maps.Clone(c.Tools)
	}
	return out
}

func sameChanges(a, b core.ChangeRules) bool {
	return a.InBento == b.InBento && maps.Equal(a.Tools, b.Tools)
}

func bentoToolLevel(c core.ChangeRules, t bentoTool) int {
	on := githubLevel(c.Answer(t.kinds[0]))
	for _, k := range t.kinds[1:] {
		if githubLevel(c.Answer(k)) != on {
			return -1
		}
	}
	return on
}

func bentoGroupLevel(c core.ChangeRules) int {
	for _, t := range bentoTools {
		for _, k := range t.kinds {
			if c.Answer(k) != c.InBento {
				return -1
			}
		}
	}
	return githubLevel(c.InBento)
}

func (f *SpaceMCPForm) stageBentoGroup(a core.GrantAnswer) {
	f.changes = core.ChangeRules{InBento: a}
	f.edited++
}

func (f *SpaceMCPForm) stageBentoTool(t bentoTool, a core.GrantAnswer) {
	for _, k := range t.kinds {
		if a == f.changes.InBento {
			delete(f.changes.Tools, k)
			continue
		}
		if f.changes.Tools == nil {
			f.changes.Tools = map[core.ApprovalKind]core.GrantAnswer{}
		}
		f.changes.Tools[k] = a
	}
	if len(f.changes.Tools) == 0 {
		f.changes.Tools = nil
	}
	f.edited++
}

func (f *SpaceMCPForm) track(id string) *githubCell {
	if f.tracks == nil {
		f.tracks = map[string]*githubCell{}
	}
	c := f.tracks[id]
	if c == nil {
		c = &githubCell{}
		for i, w := range LevelWords {
			c.ids[i] = id + ":" + strings.ToLower(w)
		}
		f.tracks[id] = c
	}
	return c
}

func (u *SettingsView) changesTrack(gtx layout.Context, c *githubCell, id string, on, greyed int, why string, press func(int)) layout.Dimensions {
	for i := range c.segs {
		if c.segs[i].Clicked(gtx) && i != greyed && i != on {
			press(i)
			on = i
		}
	}
	var whys []string
	if greyed >= 0 {
		whys = make([]string, len(c.segs))
		whys[greyed] = why
	}
	return u.levelTrackIn(gtx, c.segs[:], nil, c.ids[:], LevelWords[:], on, kit.ArrowMoves, id, nil, whys, nil)
}

func (u *SettingsView) changesTrackW(gtx layout.Context) int {
	look := levelTrackLook
	x := 2 * gtx.Dp(look.Inset)
	g := gtx
	g.Constraints = layout.Constraints{Max: image.Pt(1<<20, 1<<20)}
	for _, w := range LevelWords {
		m := op.Record(gtx.Ops)
		d := u.Label(theme.FontUIBold, look.Text, theme.Text, w).Layout(g)
		m.Stop()
		x += d.Size.X + 2*gtx.Dp(look.PadX)
	}
	return x
}

const changesGap unit.Dp = 14

const changesNarrowWord unit.Dp = 48

type changesRow struct {
	id          string
	indent      unit.Dp
	name        layout.Widget
	caution     string
	read, write layout.Widget
	readNote    layout.Widget
	note        layout.Widget
	lines       []layout.Widget
	head        bool
}

func (u *SettingsView) changesNarrow(gtx layout.Context, trackW int) bool {
	return gtx.Constraints.Max.X < gtx.Dp(permNameMin)+gtx.Dp(changesGap)+gtx.Dp(theme.PadSmall)+2*trackW
}

func (u *SettingsView) changesNameCol(gtx layout.Context, trackW int, indent unit.Dp) int {
	col := permNameCol(gtx)
	if room := gtx.Constraints.Max.X - 2*trackW - gtx.Dp(changesGap) - gtx.Dp(theme.PadSmall) - gtx.Dp(theme.Pad); room < col {
		col = max(room, gtx.Dp(permNameMin))
	}
	return max(col-gtx.Dp(indent), 0)
}

func (u *SettingsView) changesDash(gtx layout.Context, w int) layout.Dimensions {
	m := op.Record(gtx.Ops)
	g := gtx
	g.Constraints.Min = image.Point{}
	d := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "—").Layout(g)
	call := m.Stop()
	h := max(d.Size.Y, u.SegHeight(gtx, levelTrackLook)+2*gtx.Dp(levelTrackLook.Inset))
	st := op.Offset(image.Pt((w-d.Size.X)/2, (h-d.Size.Y)/2)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	st.Pop()
	return layout.Dimensions{Size: image.Pt(w, h), Baseline: (h-d.Size.Y)/2 + d.Baseline}
}

func (u *SettingsView) changesHead(gtx layout.Context, col, trackW int) layout.Dimensions {
	word := func(s string) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X, gtx.Constraints.Max.X = trackW, trackW
			return layout.Inset{Left: 4}.Layout(gtx, u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, s).Layout)
		}
	}
	return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: image.Pt(col, 0)} }),
		kit.Hspace(theme.PadSmall),
		layout.Rigid(u.Area("changes-head:read", word("Read"))),
		kit.Hspace(changesGap),
		layout.Rigid(u.Area("changes-head:write", word("Write"))),
	)
}

func (u *SettingsView) changesRowView(gtx layout.Context, r changesRow, trackW int) layout.Dimensions {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	col := func(w, note layout.Widget) layout.Widget {
		track := w
		if note != nil {
			w = func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(track),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X, gtx.Constraints.Max.X = 0, trackW
						return layout.Inset{Left: 6, Top: 2}.Layout(gtx, note)
					}),
				)
			}
		}
		return func(gtx layout.Context) layout.Dimensions {
			if w == nil {
				return u.changesDash(gtx, trackW)
			}
			gtx.Constraints.Min.X, gtx.Constraints.Max.X = 0, max(trackW, gtx.Constraints.Max.X)
			d := w(gtx)
			d.Size.X = max(d.Size.X, trackW)
			return d
		}
	}
	name := func(gtx layout.Context) layout.Dimensions {
		if r.caution == "" {
			return r.name(gtx)
		}
		return u.CautionBefore(gtx, r.caution, r.name)
	}
	lines := func(gtx layout.Context) layout.Dimensions {
		children := make([]layout.FlexChild, 0, len(r.lines))
		for _, l := range r.lines {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 3}.Layout(gtx, l)
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
	body := func(gtx layout.Context) layout.Dimensions {
		if u.changesNarrow(gtx, trackW) {
			labelled := func(word string, w layout.Widget, note layout.Widget) layout.FlexChild {
				return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								c := gtx.Dp(changesNarrowWord)
								gtx.Constraints.Min.X, gtx.Constraints.Max.X = c, c
								return u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, word).Layout(gtx)
							}),
							layout.Rigid(col(w, nil)),
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								if note == nil {
									return layout.Dimensions{}
								}
								return layout.Inset{Left: 8}.Layout(gtx, note)
							}),
						)
					})
				})
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return layout.Inset{Top: 4}.Layout(gtx, name) }),
				labelled("Read", r.read, r.readNote),
				labelled("Write", r.write, r.note),
				layout.Rigid(lines),
			)
		}
		c := u.changesNameCol(gtx, trackW, r.indent)
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X, gtx.Constraints.Max.X = c, c
						return name(gtx)
					}),
					kit.Hspace(theme.PadSmall),
					layout.Rigid(col(r.read, r.readNote)),
					kit.Hspace(changesGap),
					layout.Rigid(col(r.write, r.note)),
				)
			}),
			layout.Rigid(lines),
		)
	}
	return u.Area(r.id, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: r.indent}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			if !r.head || u.changesNarrow(gtx, trackW) {
				return body(gtx)
			}
			c := u.changesNameCol(gtx, trackW, 0)
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.changesHead(gtx, c, trackW) })
				}),
				layout.Rigid(body),
			)
		})
	})(gtx)
}

func (u *SettingsView) changesName(name, sub string, mono bool) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		font := theme.FontUIMedium
		if mono {
			font = theme.FontMono
		}
		n := u.Label(font, theme.TextSize, theme.Text, name)
		if mono {
			n.TextSize = theme.TextSizeMono
		}
		n.MaxLines, n.WrapPolicy = 0, text.WrapWords
		if sub == "" {
			return n.Layout(gtx)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(n.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.NoteColour(sub, theme.TextDim)(gtx)
			}),
		)
	}
}

func (u *SettingsView) changesLine(id, words string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return kit.LabelledBox(id, u.NoteColour(words, theme.TextDim))(gtx)
	}
}

func (u *SettingsView) changesNote(id, words string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return u.Area(id, u.NoteColour(words, theme.TextDim))(gtx)
	}
}

func inBentoWider(space string) string {
	return "Every agent in " + space + " " + core.InBentoWhat + " without asking, until you change it here."
}

func bentoToolWider(space, tool string) string {
	return "Every agent in " + space + " calls " + tool + " without asking, until you change it here."
}

func serverWriteWider(space, server string) string {
	return "Every agent in " + space + " calls " + server + "'s tools that write without asking, until you change it here."
}

func githubWriteWider(space, repo string, area core.GitHubArea, sb core.Sandbox) string {
	r := core.RepoWords(repo)
	who := "Every agent in " + space + " "
	const until = ", until you change it here."
	const unread = " You haven't read what they post."
	switch area {
	case core.AreaCode:
		return who + "pushes its branch to " + r + " as you without asking" + until + gitConfigTheirsLine(sb)
	case core.AreaPullRequests:
		return who + "opens draft pull requests in " + r + " and comments on them as you without asking" + until + unread
	case core.AreaIssues:
		return who + "opens, edits and comments on issues in " + r + " as you without asking" + until + unread
	case core.AreaCI:
		return who + "runs and cancels CI in " + r + " as you without asking" + until
	case core.AreaMerges:
		return who + "merges pull requests in " + r + " without asking, when the base's rules let them through" + until
	}
	return who + "changes " + kit.LowerFirst(area.Label()) + " in " + r + " without asking" + until
}

func gitConfigTheirsLine(sb core.Sandbox) string {
	switch {
	case !sb.On():
		return " Agents with this config run without a sandbox, so a push could go to any repository you can push to."
	case sb.AgentsWriteGitConfig():
		return " Agents with this config can point git at another repository (Sandbox › Git: Read and write), so a push could go to any repository you can push to."
	}
	return ""
}

func githubWriteOff(space string, area core.GitHubArea) string {
	what := map[core.GitHubArea]string{
		core.AreaCode:         "pushes",
		core.AreaPullRequests: "pull requests",
		core.AreaIssues:       "issue changes",
		core.AreaCI:           "CI runs",
		core.AreaMerges:       "merges",
	}[area]
	return "Agents in " + space + " are told not to propose " + what + "."
}

func githubOutside(space string) string {
	return "A change to a repository that isn't " + uiview.PossessiveOf(space) + " own always asks."
}

const githubWriteFoot = "A write to Code is a push of the agent's branch. Pull requests are opened as drafts. Issues and pull requests include comments."

func changesAlways(space string) [3][2]string {
	return [3][2]string{
		{"Force Push, removing a worktree or an agent", "Can't be put back"},
		{"Another space, a repository that isn't " + space + "'s", "Outside " + space},
		{oswords.Say("Permissions, settings that loosen, commands on this Mac"), "Gives the agent more"},
	}
}

func (u *SettingsView) permsBentoElems(f *SpaceMCPForm, sp *core.Space) {
	v := &f.Perms.View
	add := func(e uiview.PermElem) { v.Elems = append(v.Elems, e) }
	add(uiview.PermElem{Kind: elemPageHead, Id: "perms-head:bento", Text: "bento", Sub: "bento's own tools"})
	add(uiview.PermElem{Kind: elemLead, Id: "perms-lead:bento", Text: "What agents in " + sp.Name + " change in bento itself: worktrees, agents, tabs.", Top: 2})
	add(uiview.PermElem{Kind: elemChangesRow, Id: PermBentoRow, Server: PermChosenBento, Text: "In bento: worktrees, agents, tabs", Head: true, Tool: -1})
	group := bentoGroupLevel(f.changes)
	hidden := 0
	for i, t := range bentoTools {
		apart := group < 0 && bentoToolLevel(f.changes, t) != githubLevel(f.changes.InBento)
		if i >= bentoToolsFolded && !f.changesAll && !apart {
			hidden++
			continue
		}
		add(uiview.PermElem{Kind: elemChangesRow, Id: PermBentoToolRow(t.name), Server: PermChosenBento, Text: t.name, Kinds: t.kinds, Tool: i})
	}
	if hidden > 0 {
		add(uiview.PermElem{Kind: elemChangesMore, Id: "perms-changes:more", Text: "+ " + kit.Plural(hidden, "more tool", "more tools")})
	}
	add(uiview.PermElem{Kind: elemChangesLink, Id: "perms-changes:to-github", Text: "Pushes, pull requests, comments and merges: per repository, on ", Sub: "github", Server: PermChosenGitHub, Top: 12})
	add(uiview.PermElem{Kind: elemChangesLink, Id: "perms-changes:to-sandbox", Text: "Commits and landing on main: set by Git, in ", Sub: "Sandbox", Server: "sandbox", Top: 4})
	add(uiview.PermElem{Kind: elemAlwaysHead, Id: "perms-changes:always", Text: "Always asks"})
	for i, a := range changesAlways(sp.Name) {
		add(uiview.PermElem{Kind: elemAlways, Id: "perms-changes:always:" + uiview.Itoa(i), Text: a[0], Sub: a[1]})
	}
}

func (u *SettingsView) permsChangesAllElems(f *SpaceMCPForm, sp *core.Space) {
	v := &f.Perms.View
	add := func(e uiview.PermElem) { v.Elems = append(v.Elems, e) }
	add(uiview.PermElem{Kind: elemPageHead, Id: "perms-all-servers", Text: "All servers"})
	add(uiview.PermElem{Kind: elemLead, Id: "perms-lead:all", Text: "What agents in " + sp.Name + " may do through each server, until you change it here.", Top: 2})
	add(uiview.PermElem{Kind: elemChangesRow, Id: "perms-changes:server:bento", Server: PermChosenBento, Text: "bento", Head: true})
	add(uiview.PermElem{Kind: elemChangesRow, Id: "perms-changes:server:github", Server: PermChosenGitHub, Text: "github"})
	for _, s := range v.Servers {
		add(uiview.PermElem{Kind: elemChangesRow, Id: "perms-changes:server:" + s.Key, Server: s.Key, Text: s.Name})
	}
	add(uiview.PermElem{Kind: elemNote, Id: "perms-note:one-tool-apart", Text: "To set one tool apart, open its server in the list."})
}

func (u *SettingsView) permsChangesRow(gtx layout.Context, f *SpaceMCPForm, sp core.Space, v *uiview.PermsView, statuses []uiview.McpStatus, e *uiview.PermElem, part wellPart) layout.Dimensions {
	trackW := u.changesTrackW(gtx)
	r := changesRow{id: e.Id, head: e.Head}
	switch {
	case e.Server == PermChosenBento && f.Perms.Chosen == PermChosenBento:
		r = u.bentoRow(f, sp, e, r)
	case e.Server == PermChosenBento:
		r.name = u.changesName("bento", "Worktrees, agents, tabs", false)
		r = u.bentoGroupCols(f, sp, e.Id, r)
	case e.Server == PermChosenGitHub:
		r = u.githubAllRow(f, sp, e, r)
	default:
		s, ok := v.Server(e.Server)
		if !ok {
			return layout.Dimensions{}
		}
		line := s.Counted
		for i := range v.Servers {
			if v.Servers[i].Key == s.Key && i < len(statuses) {
				line, _ = permServerLine(*s, statuses[i])
			}
		}
		r.name = u.changesName(s.Name, line, false)
		r = u.serverAllRow(f, sp, s, e.Id, r)
	}
	p := &f.Perms
	marked := p.Land.Row == e.Id && (p.Land.Mark.Lit || p.Land.Mark.Bar)
	return InWell(gtx, part, func(gtx layout.Context) layout.Dimensions {
		m := op.Record(gtx.Ops)
		dims := permRowPad(gtx, 0, func(gtx layout.Context) layout.Dimensions { return u.changesRowView(gtx, r, trackW) })
		call := m.Stop()
		if marked {
			a := u.AgeLit(gtx, &p.Land.Mark, true, uiview.CardLiveMode(u.ReduceMotion()))
			if p.Land.Mark.Lit {
				uiview.PaintLit(gtx, dims.Size.X, dims.Size.Y, a)
			}
			if p.Land.Mark.Bar {
				uiview.PaintLiveBar(gtx, dims.Size.Y)
			}
			kit.SemanticArea(gtx, "perms-landed:"+e.Id)
		}
		call.Add(gtx.Ops)
		return dims
	})
}

func (u *SettingsView) bentoGroupCols(f *SpaceMCPForm, sp core.Space, id string, r changesRow) changesRow {
	on := bentoGroupLevel(f.changes)
	c := f.track(id + ":write")
	r.write = func(gtx layout.Context) layout.Dimensions {
		return u.changesTrack(gtx, c, id+":write", on, -1, "", func(i int) {
			row := []string{"bento", "In bento", "Write"}
			if f.Perms.Chosen != PermChosenBento {
				row = []string{"All servers", "bento", "Write"}
			}
			u.saysLevel(sp, false, levelWord(on), LevelWords[i], row...)
			f.stageBentoGroup(changeAnswers[i])
		})
	}
	if on < 0 {
		r.note = u.changesNote("perms-mixed:"+id, "Mixed")
	}
	if on == 2 {
		r.caution = id
		r.lines = append(r.lines, u.changesLine(id+":wider", inBentoWider(sp.Name)))
	}
	return r
}

func (u *SettingsView) bentoRow(f *SpaceMCPForm, sp core.Space, e *uiview.PermElem, r changesRow) changesRow {
	if e.Tool < 0 {
		r.name = u.changesName(e.Text, "", false)
		return u.bentoGroupCols(f, sp, e.Id, r)
	}
	t := bentoTools[e.Tool]
	on := bentoToolLevel(f.changes, t)
	r.indent = theme.Indent
	r.name = u.changesName(t.name, "", true)
	c := f.track(e.Id + ":write")
	r.write = func(gtx layout.Context) layout.Dimensions {
		return u.changesTrack(gtx, c, e.Id+":write", on, -1, "", func(i int) {
			u.saysLevel(sp, false, levelWord(on), LevelWords[i], "bento", t.name, "Write")
			f.stageBentoTool(t, changeAnswers[i])
		})
	}
	if on < 0 {
		r.note = u.changesNote("perms-mixed:"+e.Id, "Mixed")
	}
	if on == 2 && f.changes.InBento != core.GrantYes {
		r.caution = e.Id
		r.lines = append(r.lines, u.changesLine(e.Id+":wider", bentoToolWider(sp.Name, t.name)))
	}
	return r
}

func (u *SettingsView) serverAllRow(f *SpaceMCPForm, sp core.Space, s *uiview.PermServer, id string, r changesRow) changesRow {
	ro := groupIndex(core.GroupReadOnly)
	read := s.Groups[ro].On
	write := -2
	for g := range core.MCPGroups {
		if g == ro {
			continue
		}
		switch on := s.Groups[g].On; {
		case write == -2:
			write = on
		case write != on:
			write = -1
		}
	}
	project := u.ShownDialog().SaveFor().Project
	key := s.Key
	set := func(groups []int, i int) {
		for _, g := range groups {
			u.permSet(f, sp, project, permTarget{server: key, group: g}, permRules[i])
		}
	}
	var writes []int
	for g := range core.MCPGroups {
		if g != ro {
			writes = append(writes, g)
		}
	}
	rc, wc := f.track(id+":read"), f.track(id+":write")
	r.read = func(gtx layout.Context) layout.Dimensions {
		return u.changesTrack(gtx, rc, id+":read", read, -1, "", func(i int) {
			u.saysLevel(sp, project, levelWord(read), LevelWords[i], "All servers", s.Name, "Read")
			set([]int{ro}, i)
		})
	}
	r.write = func(gtx layout.Context) layout.Dimensions {
		return u.changesTrack(gtx, wc, id+":write", write, -1, "", func(i int) {
			u.saysLevel(sp, project, levelWord(write), LevelWords[i], "All servers", s.Name, "Write")
			set(writes, i)
		})
	}
	if read < 0 {
		r.readNote = u.changesNote("perms-mixed:"+id+":read", "Mixed")
	}
	if write < 0 {
		r.note = u.changesNote("perms-mixed:"+id, "Mixed")
	}
	if write == 2 {
		r.caution = id
		r.lines = append(r.lines, u.changesLine(id+":wider", serverWriteWider(sp.Name, s.Name)))
	}
	return r
}

func (u *SettingsView) githubAllRow(f *SpaceMCPForm, sp core.Space, e *uiview.PermElem, r changesRow) changesRow {
	g := u.ShownDialog().GitHub()
	if g.cells == nil {
		g.load(sp)
	}
	g.own = u.githubOwnAll(sp, g)
	link := &f.Perms.Widget(e.Id).Act
	r.name = func(gtx layout.Context) layout.Dimensions {
		if link.Clicked(gtx) {
			f.Perms.Choose(PermChosenGitHub)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSize, theme.Text, "github").Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Per repository, on ").Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.LinkWith(gtx, link, "link:perms-github-page", "its page ›", theme.TextSizeNote, theme.TextDim, theme.Text, theme.Text)
					}),
				)
			}),
		)
	}
	read, write := g.allLevels()
	rc, wc := f.track(e.Id+":read"), f.track(e.Id+":write")
	r.read = func(gtx layout.Context) layout.Dimensions {
		return u.changesTrack(gtx, rc, e.Id+":read", read, -1, "", func(i int) {
			u.saysLevel(sp, false, levelWord(read), LevelWords[i], "All servers", "github", "Read")
			g.setAllReads(githubAnswers[i])
		})
	}
	r.write = func(gtx layout.Context) layout.Dimensions {
		return u.changesTrack(gtx, wc, e.Id+":write", write, -1, "", func(i int) {
			now := LevelWords[i]
			if githubAnswers[i] == core.GrantYes {
				now += " in " + sp.Name + "'s own repos"
			}
			u.saysLevel(sp, false, levelWord(write), now, "All servers", "github", "Write")
			g.setAllWrites(githubAnswers[i])
		})
	}
	if read < 0 {
		r.readNote = u.changesNote("perms-mixed:"+e.Id+":read", "Mixed")
	}
	if write < 0 {
		r.note = u.changesNote("perms-mixed:"+e.Id, "Mixed")
	}
	return r
}

func (u *SettingsView) permsChangesMore(gtx layout.Context, f *SpaceMCPForm, e *uiview.PermElem, part wellPart, cursor bool) layout.Dimensions {
	w := f.Perms.Widget(e.Id)
	if w.Act.Clicked(gtx) {
		f.changesAll = true
		f.edited++
	}
	return u.permInWell(gtx, part, cursor, func(gtx layout.Context) layout.Dimensions {
		return permRowPad(gtx, theme.Indent, func(gtx layout.Context) layout.Dimensions {
			return u.QuietLink(gtx, &w.Act, "btn:"+e.Id, e.Text)
		})
	})
}

func (u *SettingsView) permsChangesLink(gtx layout.Context, f *SpaceMCPForm, sp core.Space, e *uiview.PermElem) layout.Dimensions {
	w := f.Perms.Widget(e.Id)
	if w.Act.Clicked(gtx) {
		u.permsGoTo(f, sp, e.Server)
	}
	return layout.Inset{Left: lookRowPadX}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(u.Area(e.Id, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, e.Text).Layout)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.moreLink(gtx, &w.Act, "link:"+e.Id, e.Sub)
			}),
		)
	})
}

func (u *SettingsView) permsGoTo(f *SpaceMCPForm, sp core.Space, to string) {
	switch to {
	case PermChosenGitHub:
		f.Perms.Choose(PermChosenGitHub)
	case "sandbox":
		u.ShowSpacePage(sp, uiview.SpaceTabSandbox)
		u.Settings.Win.Jump = uiview.SpaceJump{Pending: true, Space: sp.ID, Tab: uiview.SpaceTabSandbox, Key: "sandbox.git"}
	}
}

func (u *SettingsView) permsAlwaysRow(gtx layout.Context, e *uiview.PermElem, part wellPart) layout.Dimensions {
	trackW := u.changesTrackW(gtx)
	return InWell(gtx, part, func(gtx layout.Context) layout.Dimensions {
		return permRowPad(gtx, 0, func(gtx layout.Context) layout.Dimensions {
			if e.Kind == elemAlwaysHead {
				return u.Area(e.Id, u.Label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, e.Text).Layout)(gtx)
			}
			why := u.changesNote(e.Id+":why", e.Sub)
			if u.changesNarrow(gtx, trackW) {
				return u.Area(e.Id, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(u.changesNameDim(e.Text)),
						layout.Rigid(why),
					)
				})(gtx)
			}
			c := u.changesNameCol(gtx, trackW, theme.Indent)
			return u.Area(e.Id, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: theme.Indent}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							w := c + gtx.Dp(theme.PadSmall) + trackW + gtx.Dp(changesGap)
							gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
							return u.changesNameDim(e.Text)(gtx)
						}),
						layout.Flexed(1, why),
					)
				})
			})(gtx)
		})
	})
}

func (u *SettingsView) changesNameDim(name string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, name)
		l.MaxLines = 0
		return l.Layout(gtx)
	}
}

func (u *SettingsView) permsPageHead(gtx layout.Context, e *uiview.PermElem) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
		layout.Rigid(u.Area(e.Id, u.Label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, e.Text).Layout)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if e.Sub == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: theme.Pad}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, e.Sub).Layout)
		}),
	)
}

func (u *SettingsView) githubOwnRepos(sp core.Space) []string {
	if u.Pulls() == nil {
		return nil
	}
	var out []string
	for i := range sp.Worktrees {
		if list, ok := u.Pulls().PullRequests(sp.Worktrees[i].ID); ok && list.Repo.Name != "" {
			r := list.Repo.String()
			if !slices.ContainsFunc(out, func(o string) bool { return strings.EqualFold(o, r) }) {
				out = append(out, r)
			}
		}
	}
	return out
}

func (u *SettingsView) githubOwnAll(sp core.Space, f *SpaceGitHubForm) []string {
	out := u.githubOwnRepos(sp)
	for _, r := range sp.GitHub {
		if r.Own && !slices.ContainsFunc(out, func(o string) bool { return strings.EqualFold(o, r.Repo) }) {
			out = append(out, r.Repo)
		}
	}
	return out
}
