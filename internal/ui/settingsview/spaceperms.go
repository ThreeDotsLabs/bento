package settingsview

import (
	"image"
	"slices"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const (
	PermChosenAll    = ""
	PermChosenGitHub = "\x00github"
)

type permSection int

const (
	permNeedYou permSection = iota
	permThrough
	permAsks
	permOffs
	permSections
)

var permSectionNames = [permSections]string{"Need you", "Through bento", "Claude asks", "Off"}

var (
	permChipWords = [uiview.PermChips]string{"All", "Allow", "Ask", "Off", "Own rule"}
	permChipSays  = [uiview.PermChips][2]string{
		{"tool of the server", "tools of the server"},
		{"tool runs without asking", "tools run without asking"},
		{"tool asks you before it runs", "tools ask you before they run"},
		{"tool is off: agents never see it", "tools are off: agents never see them"},
		{"tool has a rule of this space's own", "tools have a rule of this space's own"},
	}
	permChipIDs = [uiview.PermChips]string{"all", "runs", "asks", "off", "own"}
)

const permFilterFrom = 40

const permFoldFrom = 13

var (
	permRules    = [3]core.MCPRule{core.MCPRuleOff, core.MCPRuleAsks, core.MCPRuleRuns}
	permSegWords = LevelWords
)

var permLegend = [3][2]string{{"Allow", "without asking"}, {"Ask", "a read asks above the agent's terminal, a change goes on its card"}, {"Off", "never, and the agent is told"}}

func segOf(r core.MCPRule) int {
	switch r {
	case core.MCPRuleOff:
		return 0
	case core.MCPRuleRuns:
		return 2
	}
	return 1
}

func ruleTag(p core.Permission, own core.RuleLevel) (spacesettings.Source, bool) {
	switch {
	case p.Level == core.LevelEverywhere:
		return spacesettings.ThisMac, true
	case p.Level != own:
		return spacesettings.Default, false
	}
	switch p.By.Kept {
	case core.KeptProject:
		return spacesettings.Team, true
	case core.KeptMine:
		return spacesettings.You, true
	case core.KeptSettings, core.KeptBefore:
		return spacesettings.ThisMac, true
	}
	return spacesettings.Default, false
}

const (
	actNone uiview.PermAct = iota
	actRemove
	actOpenFile
)

var permActWords = map[uiview.PermAct]string{actRemove: "Remove", actOpenFile: "Open in Editor"}

const (
	elemTitle uiview.PermElemKind = iota
	elemHeading
	elemNote
	elemSummary
	ElemAll
	ElemGroup
	ElemTool
	ElemDefault
	elemWho
	elemGets
	elemList
	elemGrant
	elemNowNote
	elemPageHead
	elemLead
	elemChangesRow
	elemChangesMore
	elemToolsMore
	elemChangesLink
	elemAlwaysHead
	elemAlways
)

func grantsPrint(sp *core.Space) uint64 {
	h := uint64(1469598103934665603)
	mix := func(v uint64) { h = (h ^ v) * 1099511628211 }
	for i := range sp.Worktrees {
		wt := &sp.Worktrees[i]
		mix(uint64(len(wt.GitHubGrants)))
		for _, g := range wt.GitHubGrants {
			mix(uint64(g.At.UnixNano()))
		}
		for _, t := range wt.Tabs {
			for _, p := range t.Panes {
				mix(uint64(len(p.Grants)))
				for _, g := range p.Grants {
					mix(uint64(g.At.UnixNano()))
				}
			}
		}
	}
	return h
}

func waitingPrint(sp *core.Space) uint64 {
	h := uint64(1469598103934665603)
	for i := range sp.Worktrees {
		for _, t := range sp.Worktrees[i].Tabs {
			for _, p := range t.Panes {
				for _, x := range p.MCP {
					if mcp.Route(x.Route) == mcp.Off {
						h = mixString(mixString(mixString(h, string(sp.Worktrees[i].ID)), x.Name), x.Hash)
					}
				}
			}
		}
	}
	return h
}

func (u *SettingsView) permsNow(f *SpaceMCPForm, sp *core.Space, plan mcp.SpacePlan, project bool) uiview.PermsSeen {
	s := uiview.PermsSeen{Space: sp.ID, Rules: sp.MCP.Rules, Before: u.State().MCP.Rules, Everywhere: u.State().Settings.Permissions.Tools,
		Notes: u.State().MCP.Notes, Asked: u.State().MCP.Asked, Consents: u.State().MCP.Consents, Through: f.staged.Through, NoHold: f.staged.NoHold, Servers: f.staged.Servers,
		PlanRead: plan.Read, PlanN: len(plan.Uses), Edited: f.edited, Project: project, Chosen: f.Perms.Chosen,
		Filter: f.Perms.Filter.Text(), Chip: f.Perms.Chip, Grants: grantsPrint(sp), Waiting: waitingPrint(sp)}
	if u.McpSrc != nil {
		s.ToolsGen = u.McpSrc.MCPToolsGen()
	}
	return s
}

func (u *SettingsView) permsServers(sp core.Space, plan mcp.SpacePlan) (out []mcp.Use, connectors []string, github bool) {
	names := map[string]bool{}
	for _, x := range plan.Uses {
		switch {
		case x.Source == mcp.FromBento:
			github = true
			continue
		case x.Route == mcp.NotHere && x.Why == mcp.WhyReplaced:
			continue
		}
		out = append(out, x)
		names[mcp.RuleName(x)] = true
	}
	for _, s := range u.State().MCPAskedServers(sp.ID) {
		if !names[s] {
			connectors = append(connectors, s)
		}
	}
	return out, connectors, github
}

func (u *SettingsView) permsBuild(f *SpaceMCPForm, sp *core.Space, plan mcp.SpacePlan, project bool) *uiview.PermsView {
	p := &f.Perms
	v := &p.View
	now := u.permsNow(f, sp, plan, project)
	if v.Built && v.Seen.Same(now) {
		return v
	}
	v.Built, v.Seen, v.Gen = true, now.Keep(), v.Gen+1
	staged := u.State().Staged(sp.ID, f.edits, project)
	v.Waiting = 0
	for _, x := range plan.Uses {
		if decided, _ := u.State().MCPConsented(sp.ID, "", x.Name, x.Hash()); x.Route == mcp.Off && !decided && !mcp.Refused(x.Why) {
			v.Waiting++
		}
	}
	uses, connectors, _ := u.permsServers(*sp, plan)
	v.Github = true
	v.Servers = v.Servers[:0]
	waiting := u.SpaceWaiting(*sp)
	for _, x := range uses {
		row := u.permsServerRows(sp, x, false, staged)
		row.Waits = waitingBeside(waiting, row)
		v.Servers = append(v.Servers, row)
	}
	for _, w := range waitingOutsidePlan(waiting, plan) {
		row := u.permsServerRows(sp, PlanUseOf(w.Use), false, staged)
		row.Started, row.Worktree, row.Hash = w.Use, w.Worktree, w.Use.Hash
		row.Waits = waitingBeside(waiting, row)
		v.Servers = append(v.Servers, row)
	}
	for _, c := range connectors {
		x := mcp.Use{Server: mcp.Server{Name: c, Source: mcp.FromUser}}
		v.Servers = append(v.Servers, u.permsServerRows(sp, x, true, staged))
	}
	v.TotalRuns, v.TotalAsks, v.TotalOffs = 0, 0, 0
	for _, s := range v.Servers {
		v.TotalRuns, v.TotalAsks, v.TotalOffs = v.TotalRuns+s.Runs, v.TotalAsks+s.Asks, v.TotalOffs+s.Offs
	}
	v.TotalWords = kit.CmpOr(strings.ReplaceAll(mcp.CountWords(v.TotalRuns, v.TotalAsks, v.TotalOffs), " · ", ", "), "the space's defaults")
	v.Elems = v.Elems[:0]
	switch p.Chosen {
	case PermChosenAll:
		u.permsAllElems(f, sp, staged)
	case PermChosenGitHub:
	case PermChosenBento:
		u.permsBentoElems(f, sp)
	default:
		if s, ok := v.Server(p.Chosen); ok {
			u.permsToolElems(f, s)
		}
	}
	return v
}

func (u *SettingsView) permsServerRows(sp *core.Space, x mcp.Use, connector bool, staged *core.StagedPermissions) uiview.PermServer {
	key := mcp.RuleName(x)
	s := uiview.PermServer{Key: key, Name: x.Name, Id: "perms-server:" + key, Use: x, Connector: connector}
	if connector {
		s.Name = core.MCPServerWords(key)
	}
	var rows []mcp.ToolRow
	if u.McpSrc != nil {
		rows = u.McpSrc.MCPToolRows(sp.ID, x)
	}
	for _, r := range rows {
		t := uiview.PermTool{Row: r, P: staged.Permission(r.Call), Group: groupIndex(r.Call.Mark.Group()), Id: "perms-tool:" + key + ":" + r.Tool.Name}
		t.Notes = permToolNotes(r, t.P)
		if t.P.Level == core.LevelTool {
			s.Own++
		}
		switch {
		case r.NotListed:
		case t.P.Off():
			s.Offs++
		case t.P.Rule == core.MCPRuleRuns:
			s.Runs++
		default:
			s.Asks++
		}
		s.Tools = append(s.Tools, t)
	}
	for g := range core.MCPGroups {
		c := core.PermissionCall{SpaceID: sp.ID, Server: key, Mark: groupMark(g), Yours: x.Yours()}
		st := uiview.PermState{On: -2, P: staged.Permission(c)}
		for _, t := range s.Tools {
			if t.Group != g {
				continue
			}
			st.N++
			switch on := segOf(t.P.Rule); {
			case st.On == -2:
				st.On = on
			case st.On != on:
				st.On = -1
			}
		}
		if st.On == -2 {
			st.On = segOf(st.P.Rule)
		}
		st.Notes = permLevelNotes(st.P, core.LevelServerGroup)
		st.Tag, st.Tagged = ruleTag(st.P, core.LevelServerGroup)
		s.Groups[g] = st
	}
	s.All = uiview.PermState{On: -2}
	if len(s.Tools) == 0 {
		for _, g := range s.Groups {
			switch {
			case s.All.On == -2:
				s.All.On = g.On
			case s.All.On != g.On:
				s.All.On = -1
			}
		}
	} else {
		for _, t := range s.Tools {
			switch on := segOf(t.P.Rule); {
			case s.All.On == -2:
				s.All.On = on
			case s.All.On != on:
				s.All.On = -1
			}
		}
	}
	s.All.N = len(s.Tools)
	s.Counted = mcp.CountWords(s.Runs, s.Asks, s.Offs)
	n := [uiview.PermChips]int{uiview.ChipAll: len(s.Tools), uiview.ChipRuns: s.Runs, uiview.ChipAsks: s.Asks, uiview.ChipOff: s.Offs, uiview.ChipOwn: s.Own}
	for c := range uiview.PermChips {
		s.ChipLabels[c] = permChipWords[c]
		s.ChipTips[c] = permChipTip(c, n[c])
		if c != uiview.ChipAll {
			s.ChipLabels[c] += " · " + uiview.Itoa(n[c])
		}
	}
	if !connector {
		s.Started, s.Host, s.Local = useOf(x), x.Host(), mcpLocal(x.Source, x.URL)
		s.Worktree, s.Hash = mainWorktree(*sp).ID, s.Started.Hash
	}
	return s
}

func groupIndex(g core.MCPGroup) int {
	return max(0, slices.Index(core.MCPGroups, g))
}

func groupMark(g int) core.MCPMark {
	switch core.MCPGroups[g] {
	case core.GroupReadOnly:
		return core.MarkReadOnly
	case core.GroupDestructive:
		return core.MarkDestructive
	}
	return core.MarkNone
}

func permLevelNotes(p core.Permission, own core.RuleLevel) []uiview.PermNote {
	var out []uiview.PermNote
	switch {
	case p.By.Problem != "":
		word := "'" + p.By.Raw + "' isn't a rule (off, asks or runs)"
		if p.By.Raw == "" {
			word = p.By.Problem
		}
		out = append(out, uiview.PermNote{Text: p.By.Kept.File() + " line " + uiview.Itoa(p.By.Line) + ": " + word + ": it counts as Ask", Amber: true, Act: actOpenFile})
	case p.Counted:
		out = append(out, uiview.PermNote{Text: "project · Ask: your server"})
	case p.Level == core.LevelEverywhere:
		out = append(out, uiview.PermNote{Text: "from every space"})
	case p.Level == own && p.By.Hold:
		out = append(out, uiview.PermNote{Text: "hold-writes"})
	}
	return out
}

func permToolNotes(r mcp.ToolRow, p core.Permission) []uiview.PermNote {
	out := permLevelNotes(p, core.LevelTool)
	word := p.Rule.Level()
	switch {
	case r.NotListed:
		out = append(out, uiview.PermNote{Text: "not listed now", Act: actRemove})
	case r.Tightened && p.Level != core.LevelTool:
		out = append(out, uiview.PermNote{Text: "now marked as writing: " + word, Amber: true})
	case r.New && p.Level != core.LevelTool:
		out = append(out, uiview.PermNote{Text: "new · " + word})
	}
	return out
}

func (u *SettingsView) permsToolElems(f *SpaceMCPForm, s *uiview.PermServer) {
	p := &f.Perms
	v := &p.View
	add := func(e uiview.PermElem) { v.Elems = append(v.Elems, e) }
	if mcp.Refused(s.Use.Why) {
		return
	}
	sp, _ := u.State().Space(f.Loaded)
	who, _ := u.SpaceAgent(sp)
	held := s.Use.Route == mcp.ThroughBento || s.Use.Route == mcp.Off && s.Use.Remote()
	switch {
	case s.Connector:
		add(uiview.PermElem{Kind: elemNote, Id: "perms-note:" + s.Key + ":held", Text: "Claude Code reaches it itself, so bento can't hold its calls; it answers claude's asks by these rules. Off reaches claude at its next start (a deny rule), and is answered no until then."})
	case !held && s.Use.Route != mcp.Off && s.Use.Route != mcp.TurnedOff:
		add(uiview.PermElem{Kind: elemNote, Id: "perms-note:" + s.Key + ":held", Text: "bento can't hold its calls: " + who + " asks before each, and bento answers its asks by these rules. Off reaches " + who + " at its next start (a deny rule), and is answered no until then."})
	}
	n := len(s.Tools)
	if n == 0 {
		words := "Its tools aren't known yet. Until they are listed they follow these, and so does any tool it adds later:"
		if !held {
			words = "No tool asked about yet: a tool shows here after " + who + " first asks to call it. Until then they follow these:"
		}
		add(uiview.PermElem{Kind: elemNote, Id: "perms-note:" + s.Key + ":unknown", Text: words, Top: 6})
	} else {
		summary := kit.Plural(n, "tool", "tools")
		if !held {
			summary = kit.Plural(n, "tool", "tools") + " " + who + " asked about"
		}
		if s.Counted != "" {
			summary += ", " + strings.ReplaceAll(s.Counted, " · ", ", ")
		}
		gone := n - s.Runs - s.Asks - s.Offs
		if gone > 0 {
			summary += ", " + uiview.Itoa(gone) + " not listed now"
		}
		if n < permFoldFrom && (!held || gone > 0) {
			add(uiview.PermElem{Kind: elemSummary, Id: "perms-summary:" + s.Key, Text: summary, Top: 6})
		}
		add(uiview.PermElem{Kind: ElemAll, Id: "perms-all:" + s.Key, Text: "All " + kit.Plural(n, "tool", "tools"), State: s.All, Top: 4})
	}
	filtering := p.Filtering()
	group := func(g int) {
		st := s.Groups[g]
		shown := 0
		for _, t := range s.Tools {
			if t.Group == g && p.Matches(t) {
				shown++
			}
		}
		label := core.MCPGroups[g].Label()
		switch {
		case n == 0:
		case filtering:
			label += ": " + uiview.Itoa(shown) + " of " + kit.Plural(st.N, "tool", "tools")
		default:
			label += ": " + kit.Plural(st.N, "tool", "tools")
		}
		if n > 0 && st.N == 0 {
			label = core.MCPGroups[g].Label() + ": none yet"
		}
		add(uiview.PermElem{Kind: ElemGroup, Id: "perms-group:" + s.Key + ":" + string(core.MCPGroups[g]), Text: label, Group: g, State: st, Top: 6})
	}
	tool := func(i int) {
		t := s.Tools[i]
		st := uiview.PermState{On: segOf(t.P.Rule), P: t.P, Notes: t.Notes}
		st.Tag, st.Tagged = ruleTag(t.P, core.LevelTool)
		add(uiview.PermElem{Kind: ElemTool, Id: t.Id, Text: t.Row.Tool.Name, Tool: i, Group: t.Group, State: st})
	}
	note := func() {
		if filtering {
			add(uiview.PermElem{Kind: elemNote, Id: "perms-note:" + s.Key + ":filter", Text: "A group's control, and All, set only the tools that match.", Top: 6})
		}
	}
	if n < permFoldFrom {
		for g := range core.MCPGroups {
			group(g)
			for i, t := range s.Tools {
				if t.Group == g && p.Matches(t) {
					tool(i)
				}
			}
		}
		note()
		return
	}
	for g := range core.MCPGroups {
		group(g)
	}
	open := p.AllTools[s.Key]
	apart := func(t uiview.PermTool) bool {
		return t.P.Level == core.LevelTool || t.Row.NotListed || t.Row.Tightened || t.Row.New
	}
	alone := 0
	for i, t := range s.Tools {
		if !apart(t) {
			continue
		}
		if alone == 0 {
			add(uiview.PermElem{Kind: elemHeading, Id: "perms-title:apart:" + s.Key, Text: "Set apart"})
		}
		alone++
		if p.Matches(t) {
			tool(i)
		}
	}
	if rest := n - alone; rest > 0 {
		text := "The other " + kit.Plural(rest, "tool", "tools")
		if alone == 0 {
			text = "The " + kit.Plural(rest, "tool", "tools")
			add(uiview.PermElem{Kind: elemHeading, Id: "perms-title:apart:" + s.Key, Text: "Tool by tool"})
		}
		add(uiview.PermElem{Kind: elemToolsMore, Id: permsToolsMore(s.Key), Server: s.Key, Text: text, Sub: "They follow the rows above. Set one apart here."})
	}
	if !open {
		return
	}
	if n >= permFilterFrom {
		add(uiview.PermElem{Kind: elemSummary, Id: "perms-summary:" + s.Key, Text: "Every tool", Top: 6})
	}
	for g := range core.MCPGroups {
		first := true
		for i, t := range s.Tools {
			if t.Group != g || apart(t) || !p.Matches(t) {
				continue
			}
			if first {
				add(uiview.PermElem{Kind: elemHeading, Id: "perms-title:tools:" + s.Key + ":" + string(core.MCPGroups[g]), Text: core.MCPGroups[g].Label()})
				first = false
			}
			tool(i)
		}
	}
	note()
}

func permsToolsMore(server string) string { return "perms-tools-more:" + server }

func (f *SpaceMCPForm) permsFoldTools(server string) {
	p := &f.Perms
	if p.AllTools == nil {
		p.AllTools = map[string]bool{}
	}
	p.AllTools[server] = !p.AllTools[server]
	if !p.AllTools[server] {
		p.Filter.SetText("")
		p.Chip = uiview.ChipAll
	}
	f.edited++
}

func (u *SettingsView) permsToolsMore(gtx layout.Context, f *SpaceMCPForm, e *uiview.PermElem, part wellPart, cursor bool) layout.Dimensions {
	w := f.Perms.Widget(e.Id)
	if w.Act.Clicked(gtx) {
		f.permsFoldTools(e.Server)
		u.WakeAt(gtx.Now)
	}
	chevron := u.Icons().Collapsed
	if f.Perms.AllTools[e.Server] {
		chevron = u.Icons().Expanded
	}
	return u.permInWell(gtx, part, cursor, func(gtx layout.Context) layout.Dimensions {
		return w.Act.Layout(gtx, kit.LabelledBox("btn:"+e.Id, func(gtx layout.Context) layout.Dimensions {
			return permRowPad(gtx, 0, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return kit.SmallIconColour(gtx, chevron, 14, theme.TextDim)
					}),
					kit.Hspace(8),
					layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSize, theme.Text, e.Text).Layout),
					kit.Hspace(12),
					layout.Flexed(1, u.NoteColour(e.Sub, theme.TextDim)),
				)
			})
		}))
	})
}

type permTarget struct {
	server   string
	tool     string
	group    int
	all      bool
	defaults bool
}

func (u *SettingsView) permSet(f *SpaceMCPForm, sp core.Space, project bool, t permTarget, rule core.MCPRule) {
	p := &f.Perms
	s, _ := p.View.Server(t.server)
	resolve := func(c core.PermissionCall) core.Permission {
		return u.State().Staged(sp.ID, f.edits, project).Permission(c)
	}
	setAt := func(place core.MCPToolRule, c core.PermissionCall) {
		place.Rule = core.MCPRuleMark
		f.edit(place)
		if resolve(c).Rule != rule {
			place.Rule = rule
			f.edit(place)
		}
	}
	tool := func(tt uiview.PermTool) {
		c := tt.Row.Call
		setAt(core.MCPToolRule{Server: t.server, Tool: tt.Row.Tool.Name}, c)
		if resolve(c).Rule != rule {
			f.edit(core.MCPToolRule{Server: t.server, Tool: tt.Row.Tool.Name, Rule: rule})
		}
	}
	if t.defaults {
		setAt(core.MCPToolRule{Group: core.MCPGroups[t.group]}, core.PermissionCall{SpaceID: sp.ID, Mark: groupMark(t.group)})
		return
	}
	if s == nil {
		return
	}
	if t.tool != "" {
		for _, tt := range s.Tools {
			if tt.Row.Tool.Name == t.tool {
				tool(tt)
			}
		}
		return
	}
	in := func(tt uiview.PermTool) bool { return t.all || tt.Group == t.group }
	if p.Filtering() {
		for _, tt := range s.Tools {
			if in(tt) && p.Matches(tt) {
				tool(tt)
			}
		}
		return
	}
	for g := range core.MCPGroups {
		if !t.all && g != t.group {
			continue
		}
		setAt(core.MCPToolRule{Server: t.server, Group: core.MCPGroups[g]}, core.PermissionCall{SpaceID: sp.ID, Server: t.server, Mark: groupMark(g), Yours: s.Use.Yours()})
	}
	for _, tt := range s.Tools {
		if !in(tt) {
			continue
		}
		if resolve(tt.Row.Call).Level == core.LevelTool {
			f.edit(core.MCPToolRule{Server: t.server, Tool: tt.Row.Tool.Name})
		}
		if resolve(tt.Row.Call).Rule != rule {
			tool(tt)
		}
	}
}

func (u *SettingsView) spaceMCPTab(gtx layout.Context, d SettingsDialog) layout.Dimensions {
	sp, ok := u.State().Space(d.Target())
	if !ok {
		return layout.Dimensions{}
	}
	f := d.MCP()
	f.Load(u.State(), sp)
	var plan mcp.SpacePlan
	planned := false
	if u.McpSrc != nil {
		if plan, planned = u.McpPlan(sp.ID); !planned {
			u.McpSrc.RefreshMCPSpacePlan(sp.ID)
		}
	}
	sptr := &sp
	v := u.permsBuild(f, sptr, plan, d.SaveFor().Project)
	statuses := u.permsStatuses(f, sp, v)
	u.permsPick(f, sp, plan, v, statuses)
	u.permsLand(gtx, f, v)
	u.permsClicks(gtx, d, f, sp, plan, v, statuses)
	if u.ShownDialog() != d || d.SpaceTab() != uiview.SpaceTabMCP {
		return layout.Dimensions{}
	}
	v = u.permsBuild(f, sptr, plan, d.SaveFor().Project)
	statuses = u.permsStatuses(f, sp, v)
	u.permsKeys(gtx, d, f, sp, v, statuses)
	children := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return u.permsIntro(gtx, sp, plan, planned)
	}), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		h := min(gtx.Dp(560), max(gtx.Constraints.Max.Y, gtx.Dp(240)))
		gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, h))
		return u.permsPanes(gtx, d, f, sp, plan, v, statuses)
	})}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *SettingsView) permsStatuses(f *SpaceMCPForm, sp core.Space, v *uiview.PermsView) []uiview.McpStatus {
	out := v.Statuses[:0]
	for range v.Servers {
		out = append(out, uiview.McpStatus{})
	}
	v.Statuses = out
	for i := range v.Servers {
		s := &v.Servers[i]
		if s.Connector {
			out[i] = uiview.McpStatus{Group: McpGroupNotHeld, Words: "A claude.ai connector · claude asks before each call", Ink: theme.TextDim}
			continue
		}
		x := s.Use
		if x.Route == mcp.ThroughBento && !f.checked[x.URL] && u.McpSrc != nil {
			f.checked[x.URL] = true
			u.McpSrc.CheckMCPServer(x.URL)
		}
		out[i] = u.McpRowStatus(sp, s.Started)
	}
	return out
}

func permSectionOf(s uiview.PermServer, st uiview.McpStatus) permSection {
	switch {
	case st.Group == McpGroupNeedsYou, len(s.Waits) > 0:
		return permNeedYou
	case s.Connector:
		return permAsks
	case st.Group == McpGroupOff, s.Use.Route == mcp.NotHere, s.Use.Route == mcp.TurnedOff:
		return permOffs
	case s.Use.Route == mcp.ThroughBento, s.Use.Route == mcp.Off:
		return permThrough
	}
	return permAsks
}

func (u *SettingsView) permsPick(f *SpaceMCPForm, sp core.Space, plan mcp.SpacePlan, v *uiview.PermsView, statuses []uiview.McpStatus) {
	p := &f.Perms
	if u.McpSrc == nil {
		return
	}
	if p.Picked && !p.Land.Pending && v.Built && len(v.Servers) > 0 && p.Chosen != PermChosenAll && p.Chosen != PermChosenGitHub && p.Chosen != PermChosenBento &&
		!slices.ContainsFunc(v.Servers, func(s uiview.PermServer) bool { return s.Key == p.Chosen }) {
		p.Picked = false
	} else if _, ok := u.McpPlan(sp.ID); p.Picked || !ok {
		return
	}
	p.Picked = true
	for i, st := range statuses {
		if permSectionOf(v.Servers[i], st) == permNeedYou {
			p.Chosen = v.Servers[i].Key
			return
		}
	}
	p.Chosen = PermChosenAll
}

func (u *SettingsView) permsLand(gtx layout.Context, f *SpaceMCPForm, v *uiview.PermsView) {
	p := &f.Perms
	l := &p.Land
	if !l.Pending {
		return
	}
	if l.Read != nil {
		l.Pending = false
		p.Choose(PermChosenGitHub)
		l.Row, l.Mark = "settings:github-row:"+u.githubRowFor(f, l.Read.Repo), uiview.LiveRow{Lit: true}
		return
	}
	switch l.Server {
	case "github":
		l.Pending = false
		p.Choose(PermChosenGitHub)
		return
	case core.BentoServer:
		p.Choose(PermChosenBento)
		if p.View.Seen.Chosen != PermChosenBento {
			u.WakeAt(gtx.Now)
			return
		}
		if l.Tool != "" && !f.changesAll {
			f.changesAll = true
			f.edited++
			u.WakeAt(gtx.Now)
			return
		}
		l.Pending = false
		id := PermBentoRow
		if l.Tool != "" {
			id = PermBentoToolRow(l.Tool)
		}
		l.Row, l.Mark = id, uiview.LiveRow{Lit: true}
		for i, e := range v.Elems {
			if e.Id == id {
				p.Pane.Position = layout.Position{First: max(0, i-3)}
			}
		}
		return
	}
	if _, ok := v.Server(l.Server); !ok {
		if v.Built && len(v.Servers) > 0 {
			l.Pending = false
			p.Choose(PermChosenAll)
		}
		return
	}
	p.Choose(l.Server)
	if s, _ := v.Server(l.Server); l.Tool != "" && len(s.Tools) >= permFoldFrom && !p.AllTools[l.Server] {
		f.permsFoldTools(l.Server)
	}
	if p.View.Seen.Chosen != l.Server || p.View.Seen.Edited != f.edited {
		u.WakeAt(gtx.Now)
		return
	}
	l.Pending = false
	if s, _ := v.Server(l.Server); l.Tool == "" && (WaitsForWord(s.Use) || len(s.Waits) > 0) {
		return
	}
	id := "perms-all:" + l.Server
	if l.Tool != "" {
		id = "perms-tool:" + l.Server + ":" + l.Tool
	}
	l.Row, l.Mark = id, uiview.LiveRow{Lit: true}
	p.Touched = id
	for i, e := range v.Elems {
		if e.Id == id {
			p.Pane.Position = layout.Position{First: max(0, permsHeadRows+i-3)}
		}
	}
}

const permsListWidth = 210

const (
	permsPaneMin     = 300
	permsListStacked = 4 * 42
)

const permNameMin unit.Dp = 72

const permsHeadRows = 2

func (u *SettingsView) permsIntro(gtx layout.Context, sp core.Space, plan mcp.SpacePlan, planned bool) layout.Dimensions {
	if !planned || plan.Sandboxed {
		return layout.Dimensions{}
	}
	kind := core.AgentKindOf(kit.CmpOr(u.SpaceConfigOf(sp, u.Now()).Agent.Command, string(core.AgentClaude)))
	if plan.Codex {
		kind = core.AgentCodex
	}
	reach := core.RulesReach(kind, plan.Sandboxed) + "."
	return layout.Inset{Bottom: 10}.Layout(gtx, u.Area("perms-reach", u.NoteColour(reach, theme.TextDim)))
}

func (u *SettingsView) permsLegend(gtx layout.Context) layout.Dimensions {
	return layout.Inset{Bottom: 12}.Layout(gtx, u.LevelLegend("perms-legend", permLegend[:], "A change holds from each agent's next call."))
}

func permsHasLevels(elems []uiview.PermElem) bool {
	return slices.ContainsFunc(elems, func(e uiview.PermElem) bool {
		switch e.Kind {
		case ElemDefault, ElemAll, ElemGroup, ElemTool, elemChangesRow:
			return true
		}
		return false
	})
}

func (u *SettingsView) permsPanes(gtx layout.Context, d SettingsDialog, f *SpaceMCPForm, sp core.Space, plan mcp.SpacePlan, v *uiview.PermsView, statuses []uiview.McpStatus) layout.Dimensions {
	size := gtx.Constraints.Max
	pane := func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = gtx.Constraints.Max
		if f.Perms.Chosen == PermChosenGitHub {
			return u.permsGitHubPane(gtx, d, sp)
		}
		return u.Area("perms-pane", func(gtx layout.Context) layout.Dimensions {
			return u.permsPane(gtx, f, sp, plan, v, statuses)
		})(gtx)
	}
	if size.X >= gtx.Dp(permsListWidth+permsPaneMin) {
		return u.permsPanesGrouped(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.permsList(gtx, f, sp, v, statuses)
		}, pane)
	}
	h := min(gtx.Dp(permsListStacked), size.Y/3)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.permsListWell(gtx, image.Pt(size.X, h), func(gtx layout.Context) layout.Dimensions {
				return u.permsList(gtx, f, sp, v, statuses)
			})
		}),
		kit.Vspace(permsPaneGap),
		layout.Flexed(1, u.permsPaneInMargin(pane)),
	)
}

func (u *SettingsView) permsLeft(v *uiview.PermsView, statuses []uiview.McpStatus) []uiview.PermLeft {
	out := v.Left[:0]
	defer func() { v.Left = out }()
	for sec := range permSections {
		if sec == permNeedYou+1 {
			out = append(out, uiview.PermLeft{Title: "Every server", Server: -2}, uiview.PermLeft{Server: -1})
		}
		var rows []uiview.PermLeft
		if sec == permThrough {
			rows = append(rows, uiview.PermLeft{Server: -4})
		}
		if sec == permThrough && v.Github {
			rows = append(rows, uiview.PermLeft{Server: -3})
		}
		for i := range v.Servers {
			if permSectionOf(v.Servers[i], statuses[i]) == sec {
				rows = append(rows, uiview.PermLeft{Server: i})
			}
		}
		if len(rows) == 0 {
			continue
		}
		out = append(out, uiview.PermLeft{Title: permSectionNames[sec], Server: -2})
		out = append(out, rows...)
	}
	return out
}

func (u *SettingsView) permsList(gtx layout.Context, f *SpaceMCPForm, sp core.Space, v *uiview.PermsView, statuses []uiview.McpStatus) layout.Dimensions {
	p := &f.Perms
	rows := u.permsLeft(v, statuses)
	focused := gtx.Source.Focused(&p.ListKeys)
	defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &p.ListKeys)
	lit := false
	defer func() {
		if focused && !lit {
			u.RingInside(gtx, &p.ListKeys, image.Rectangle{Max: gtx.Constraints.Max}, gtx.Dp(theme.Radius))
		}
	}()
	return u.OverlayList(gtx, &p.List, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
		r := rows[i]
		if r.Server == -2 {
			left := unit.Dp(12) + unit.Dp(float32(kit.RowContentInset(gtx))/gtx.Metric.PxPerDp)
			top := unit.Dp(12)
			if i == 0 {
				top = 8
			}
			return layout.Inset{Left: left, Top: top, Bottom: 4}.Layout(gtx, u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, r.Title).Layout)
		}
		key, id, name, line, ink := PermChosenAll, "perms-server-all", "All servers", "", StateFine()
		switch r.Server {
		case -1:
			line = v.TotalWords
		case -3:
			key, id, name, line = PermChosenGitHub, "perms-server:github", "github", "Reads and changes on GitHub"
		case -4:
			key, id, name, line = PermChosenBento, "perms-server:bento", "bento", "Changes made through bento"
		default:
			s, st := v.Servers[r.Server], statuses[r.Server]
			key, id, name = s.Key, s.Id, s.Name
			line, ink = permServerLine(s, st)
		}
		on := p.Chosen == key
		dims := u.ClickRow(gtx, p.ServerClick(key), id, on, 42, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 12, Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontUIMedium, theme.TextSize, theme.Text, name)
						return l.Layout(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontUI, theme.TextSizeNote, ink, line)
						l.MaxLines = 1
						return u.Area(id+":line", l.Layout)(gtx)
					}),
				)
			})
		})
		lit = lit || on
		if on && focused {
			u.RowFilled()
		}
		return dims
	})
}

func permServerLine(s uiview.PermServer, st uiview.McpStatus) (string, kit.Colour) {
	if len(s.Waits) > 0 && st.Group != McpGroupNeedsYou {
		line, _ := BesideWords(s)
		return uiview.UpperFirst(line), StateWaits()
	}
	if st.Group == McpGroupNeedsYou {
		w := st.Words
		switch {
		case strings.HasPrefix(w, "Off · new in .mcp.json"):
			w = "New in .mcp.json"
		case strings.HasPrefix(w, "Not answering"):
			w = "Not answering"
		case strings.Contains(w, "refused the key"):
			w = "Its key was refused"
		case strings.HasPrefix(w, "Waiting for the browser"), strings.HasPrefix(w, "Finding "):
			w = "Signing in"
		}
		return uiview.UpperFirst(w), st.Ink
	}
	switch {
	case st.Group == McpGroupOff && strings.HasPrefix(st.Words, "Off · you said Never"):
		return "Off, you said Never", StateFine()
	case s.Counted != "":
		return countedWords(s.Counted), StateFine()
	case s.Use.Route == mcp.ThroughBento:
		return "Its tools aren't known yet", StateFine()
	}
	return "No tool asked about yet", StateFine()
}

func countedWords(counted string) string {
	return uiview.UpperFirst(strings.ReplaceAll(counted, " · ", ", "))
}

func (u *SettingsView) permsLead(d SettingsDialog, sp core.Space) (string, kit.Colour) {
	f := d.MCP()
	f.Load(u.State(), sp)
	var plan mcp.SpacePlan
	if u.McpSrc != nil {
		plan, _ = u.McpPlan(sp.ID)
	}
	v := u.permsBuild(f, &sp, plan, d.SaveFor().Project)
	statuses := u.permsStatuses(f, sp, v)
	need, ink := 0, StateWaits()
	for i := range v.Servers {
		if permSectionOf(v.Servers[i], statuses[i]) != permNeedYou {
			continue
		}
		need++
		if _, c := permServerLine(v.Servers[i], statuses[i]); c == StateBad() {
			ink = c
		}
	}
	switch need {
	case 0:
		return "", StateFine()
	case 1:
		return "1 server needs you.", ink
	}
	return uiview.Itoa(need) + " servers need you.", ink
}

func (u *SettingsView) permsPane(gtx layout.Context, f *SpaceMCPForm, sp core.Space, plan mcp.SpacePlan, v *uiview.PermsView, statuses []uiview.McpStatus) layout.Dimensions {
	p := &f.Perms
	focused := gtx.Source.Focused(&p.PaneKeys)
	p.PaneFocused = focused
	var s *uiview.PermServer
	var st uiview.McpStatus
	head := 0
	if p.Chosen != PermChosenAll && p.Chosen != PermChosenBento {
		for i := range v.Servers {
			if v.Servers[i].Key == p.Chosen {
				s, st = &v.Servers[i], statuses[i]
			}
		}
		if s == nil {
			return layout.Dimensions{Size: gtx.Constraints.Max}
		}
		head = permsHeadRows
	}
	defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &p.PaneKeys)
	rings := u.Strokes.Rings + u.Strokes.RowFills
	defer func() {
		if focused && u.Strokes.Rings+u.Strokes.RowFills == rings {
			u.RingInside(gtx, &p.PaneKeys, image.Rectangle{Max: gtx.Constraints.Max}, gtx.Dp(theme.Radius))
		}
	}()
	wells := permWells(v.Elems)
	return u.OverlayPageList(gtx, &p.Pane, head+len(v.Elems), func(gtx layout.Context, i int) layout.Dimensions {
		gtx.Constraints.Max.X -= gtx.Dp(permsPaneGutter)
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		switch {
		case s != nil && i == 0:
			return inWell(gtx, wellFirst, false, func(gtx layout.Context) layout.Dimensions { return u.permsServerHead(gtx, f, sp, s, st) })
		case s != nil && i == 1 && WaitsForWord(s.Use):
			return u.permsReviewPane(gtx, f, sp, s)
		case s != nil && i == 1:
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return inWell(gtx, wellLast, false, func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: lookRowPadX + thingTile + thingGap, Right: lookRowPadX, Bottom: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.permsServerState(gtx, f, sp, plan, s, st)
						})
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.permsBeside(gtx, f, sp, s) }),
			)
		}
		k := i - head
		e := &v.Elems[k]
		top := permTop(v.Elems, wells, k)
		if k == 0 && head > 0 {
			top = 12
			if WaitsForWord(s.Use) || len(s.Waits) > 0 {
				top = 26
			}
		}
		row := func(gtx layout.Context) layout.Dimensions {
			part := wellOf(wells, k)
			switch e.Kind {
			case elemChangesRow:
				return u.permsChangesRow(gtx, f, sp, v, statuses, e, part)
			case elemAlwaysHead, elemAlways:
				return u.permsAlwaysRow(gtx, e, part)
			case elemChangesMore:
				return u.permsChangesMore(gtx, f, e, part, focused && p.Cursor == k)
			case elemToolsMore:
				return u.permsToolsMore(gtx, f, e, part, focused && p.Cursor == k)
			}
			return u.permsElemIn(gtx, f, sp, v, s, e, focused && p.Cursor == k, part)
		}
		return layout.Inset{Top: top}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			if k > 0 || !permsHasLevels(v.Elems) {
				return row(gtx)
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(u.permsLegend), layout.Rigid(row))
		})
	})
}

func (u *SettingsView) permsServerHead(gtx layout.Context, f *SpaceMCPForm, sp core.Space, s *uiview.PermServer, st uiview.McpStatus) layout.Dimensions {
	x := s.Use
	where := s.Host
	switch {
	case s.Connector:
		where = "A claude.ai connector"
	case x.Name == mcp.FileRow && x.Malformed() == mcp.WhyFileUnread:
		where = "The whole file"
	case !x.Remote():
		where = "Runs " + x.CommandLine()
	}
	from := ""
	switch x.Source {
	case mcp.FromProject:
		from = "the repository's .mcp.json"
		if shown, above := mcpFileShown(u.Home(), x.File, sp.Path); above || shown != ".mcp.json" {
			from = shown
		}
	case mcp.FromUser:
		from = "your Claude config"
	case mcp.FromLocal:
		from = "your Claude config for this folder"
	}
	if s.Connector {
		from = ""
	}
	r := f.row(x.Name)
	if from != "" {
		where += ", from " + from
	}
	if WaitsForWord(x) {
		file, _ := mcpFileShown(u.Home(), x.File, sp.Path)
		where = reviewLine(st, file)
	}
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return layout.Inset{Left: lookRowPadX, Right: lookRowPadX - 4, Top: 14, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.permsServerHeadRow(gtx, f, sp, s, r, where)
	})
}

func (u *SettingsView) permsServerHeadRow(gtx layout.Context, f *SpaceMCPForm, sp core.Space, s *uiview.PermServer, r *spaceMCPRow, where string) layout.Dimensions {
	x := s.Use
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(thingTile), gtx.Dp(thingTile)))
			return u.Monogram(s.Name)(gtx)
		}),
		kit.Hspace(thingGap),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(u.Area("perms-head:"+s.Key, u.Label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, s.Name).Layout)),
				kit.Vspace(1),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if WaitsForWord(x) {
						return u.Area("space-mcp:"+x.Name+":status", u.NoteColour(where, theme.TextDim))(gtx)
					}
					return u.middleCut(gtx, "perms-where:"+s.Key, theme.FontUI, theme.TextSizeNote, theme.TextDim, where)
				}),
			)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if s.Connector || u.McpSrc == nil {
				return layout.Dimensions{}
			}
			if !spaceMCPHasItems(x) {
				return layout.Dimensions{}
			}
			r.menu.Leftward = true
			return r.menu.LayoutLazy(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
				var dims layout.Dimensions
				kit.LabelledBox("perms-server-dots:"+x.Name+":more", func(gtx layout.Context) layout.Dimensions {
					dims = u.IconButton(gtx, &r.more, "btn:space-mcp-more:"+x.Name, u.Icons().More, r.menu.Area.Active(), 22)
					return dims
				})(gtx)
				if p := &f.Perms; p.PaneFocused && p.Cursor == permCursorHead {
					u.RingInside(gtx, &r.more, image.Rectangle{Max: dims.Size}, gtx.Dp(theme.Radius))
					kit.SemanticArea(gtx, "perms-cursor:more")
				}
				return dims
			}, func() []menus.MenuItem { return u.spaceMCPItems(f, sp, x, r) })
		}),
	)
}

func (u *SettingsView) permsServerState(gtx layout.Context, f *SpaceMCPForm, sp core.Space, plan mcp.SpacePlan, s *uiview.PermServer, st uiview.McpStatus) layout.Dimensions {
	x := s.Use
	r := f.row(x.Name)
	id := "space-mcp:" + x.Name
	children := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				if run := st.SignIn; run != nil && run.Over() {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.SignInState(gtx, id+":status", *run) }),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.SignInLinks(gtx, u.SignInControlsOf("space:"+x.URL), "space-mcp-", x.Name, *run, false)
						}),
					)
				}
				lines := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					ink := theme.Text
					if st.Group == McpGroupNeedsYou {
						ink = st.Ink
					}
					l := u.Label(theme.FontUIMedium, theme.TextSize, ink, st.Words)
					l.MaxLines, l.LineHeightScale = 0, theme.Leading
					return u.Area(id+":status", l.Layout)(gtx)
				})}
				if st.Detail != "" {
					lines = append(lines, layout.Rigid(u.NoteColour(st.Detail, theme.TextDim)))
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
			}),
			kit.Hspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				action := st.Action
				switch {
				case action == "" && strings.Contains(st.Words, "refused the key"):
					label := "Change Key…"
					if r.pasting {
						label = "Cancel"
					}
					return u.rowButton(gtx, &r.action, "btn:space-mcp-action:"+x.Name, label)
				case action == "":
					return layout.Dimensions{}
				case st.SignIn != nil:
					return u.SignInMain(gtx, &r.action, u.SignInControlsOf("space:"+x.URL), "btn:space-mcp-action:"+x.Name, *st.SignIn, uiview.SignInSmall)
				case st.Checking:
					return u.SmallBusyButton(gtx, &r.action, "btn:space-mcp-action:"+x.Name, action)
				}
				return u.rowButton(gtx, &r.action, "btn:space-mcp-action:"+x.Name, action)
			}),
		)
	})}
	if r.pasting {
		children = append(children, kit.Vspace(6), layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.spaceMCPKeyField(gtx, x, r) }))
	}
	if mcp.Route(x.Route) == mcp.ThroughBento && x.Remote() {
		if ask := u.appAsk(x.URL); ask.Needed {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.OwnAppBlock(gtx, ownAppSpaceKey, x.URL, x.Name, ask)
			}))
		}
	}
	if st.How != "" {
		children = append(children, kit.Vspace(4), layout.Rigid(u.Area(id+":how", u.NoteColour(st.How, theme.TextDim))))
	}
	switch {
	case x.Route == mcp.ThroughBento && x.Remote() && len(s.Tools) == 0 && st.SignIn != nil:
		children = append(children, kit.Vspace(6), layout.Rigid(u.Area("perms-note:"+s.Key+":after-sign-in", u.NoteColour("After the sign-in, bento can list its tools.", theme.TextDim))))
	case x.Route == mcp.ThroughBento && x.Remote() && len(s.Tools) == 0 && u.McpSrc != nil:
		children = append(children, kit.Vspace(6), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if u.McpSrc.MCPListing(x.URL) {
				return u.UnderLoad(gtx, "space-mcp-listing-wait:"+x.Name, kit.Load{What: x.Name + " is listing its tools", Op: "mcp/list-tools", Since: u.McpSrc.MCPListingSince(x.URL)}, layout.Inset{}, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(u.Loader(theme.TextDim, uiview.LoaderSmall)),
						kit.Hspace(8),
						layout.Rigid(u.Area("space-mcp-listing:"+x.Name, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Listing its tools…").Layout)),
					)
				})
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "bento learns its tools when it lists them.").Layout),
				kit.Hspace(theme.Pad),
				layout.Rigid(u.smallButton(&r.list, "btn:space-mcp-list-tools:"+x.Name, "List Its Tools")),
			)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *SettingsView) permsElem(gtx layout.Context, f *SpaceMCPForm, sp core.Space, v *uiview.PermsView, s *uiview.PermServer, e *uiview.PermElem, cursor bool) layout.Dimensions {
	return u.permsElemIn(gtx, f, sp, v, s, e, cursor, notInWell)
}

func (u *SettingsView) permsElemIn(gtx layout.Context, f *SpaceMCPForm, sp core.Space, v *uiview.PermsView, s *uiview.PermServer, e *uiview.PermElem, cursor bool, part wellPart) layout.Dimensions {
	p := &f.Perms
	if part != notInWell {
		switch e.Kind {
		case elemWho:
			return InWell(gtx, part, func(gtx layout.Context) layout.Dimensions {
				return permRowPad(gtx, 0, func(gtx layout.Context) layout.Dimensions { return u.permsWho(gtx, f, sp) })
			})
		case elemList:
			return u.permInWell(gtx, part, cursor, func(gtx layout.Context) layout.Dimensions { return u.permsListLine(gtx, f, e) })
		case elemGrant:
			return u.permInWell(gtx, part, cursor, func(gtx layout.Context) layout.Dimensions {
				return permRowPad(gtx, 0, func(gtx layout.Context) layout.Dimensions { return u.permsGrantRow(gtx, f, e) })
			})
		}
	}
	switch e.Kind {
	case elemTitle:
		if e.Sub == "" {
			return u.Area(e.Id, u.Label(theme.FontUIBold, theme.TextSize, theme.Text, e.Text).Layout)(gtx)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(u.Area(e.Id, u.Label(theme.FontUIBold, theme.TextSize, theme.Text, e.Text).Layout)),
			layout.Rigid(u.NoteColour(e.Sub, theme.TextDim)),
		)
	case elemHeading:
		return u.Area(e.Id, u.Label(theme.FontUIBold, theme.TextSize, theme.Text, e.Text).Layout)(gtx)
	case elemNote:
		ink := theme.TextDim
		if e.Amber {
			ink = theme.Text
		}
		return u.Area(e.Id, u.NoteColour(e.Text, ink))(gtx)
	case elemNowNote:
		return layout.Dimensions{}
	case elemPageHead:
		return u.permsPageHead(gtx, e)
	case elemLead:
		return u.Area(e.Id, u.NoteColour(e.Text, theme.Text))(gtx)
	case elemChangesLink:
		return u.KeyedRow(gtx, cursor, gtx.Dp(theme.Radius), func(gtx layout.Context) layout.Dimensions {
			return u.permsChangesLink(gtx, f, sp, e)
		})
	case elemSummary:
		return u.permsSummary(gtx, f, s, e)
	case elemWho:
		return u.permsWho(gtx, f, sp)
	case elemGets:
		return u.permsGets(gtx, f, sp)
	case elemList, elemGrant:
		return u.KeyedRow(gtx, cursor, gtx.Dp(theme.Radius), func(gtx layout.Context) layout.Dimensions {
			if e.Kind == elemList {
				return u.permsListLine(gtx, f, e)
			}
			return u.permsGrantRow(gtx, f, e)
		})
	}
	w := p.Widget(e.Id)
	marked := p.Land.Row == e.Id && (p.Land.Mark.Lit || p.Land.Mark.Bar)
	selected := p.Touched == e.Id
	indent := unit.Dp(0)
	if e.Kind == ElemTool {
		indent = theme.Indent
	}
	font, ink := theme.FontUIMedium, theme.Text
	if e.Kind == ElemTool {
		font = theme.FontMono
	}
	below := e.State.On == -1 && len(e.State.Notes) > 0
	for _, n := range e.State.Notes {
		if n.Act != actNone || len(n.Text) > 34 {
			below = true
		}
	}
	wider := permWider(sp, s, e)
	if wider != "" {
		below = true
	}
	m := op.Record(gtx.Ops)
	dims := w.Row.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.Area(e.Id, func(gtx layout.Context) layout.Dimensions {
			pad := layout.Inset{Top: 3, Bottom: 3, Left: indent}
			if part != notInWell {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				pad = layout.Inset{Top: permRowPadY(e.Kind), Bottom: permRowPadY(e.Kind), Left: lookRowPadX + indent, Right: lookRowPadX}
			}
			return pad.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				line := layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						col := max(permNameCol(gtx)-gtx.Dp(indent), 0)
						col = min(col, gtx.Constraints.Max.X/2)
						gtx.Constraints.Min.X, gtx.Constraints.Max.X = col, col
						l := u.Label(font, theme.TextSizeNote, ink, e.Text)
						if wider == "" {
							return l.Layout(gtx)
						}
						return u.CautionBefore(gtx, e.Id, l.Layout)
					}),
					kit.Hspace(theme.PadSmall),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.permControl(gtx, f, sp, w, e)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !e.State.Tagged {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.permWord(gtx, f, sp, w, e)
						})
					}),
					kit.Hspace(theme.Pad),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						if below {
							return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 0)}
						}
						return u.permsNotes(gtx, w, e)
					}),
				)
				if !below {
					return line
				}
				at := op.Offset(image.Pt(0, line.Size.Y)).Push(gtx.Ops)
				ngtx := gtx
				ngtx.Constraints.Min = image.Point{}
				notes := u.permsNotes(ngtx, w, e)
				at.Pop()
				h := line.Size.Y + notes.Size.Y
				if wider != "" {
					at := op.Offset(image.Pt(0, h)).Push(gtx.Ops)
					l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, wider)
					l.MaxLines = 2
					dims := kit.LabelledBox(e.Id+":wider", l.Layout)(ngtx)
					at.Pop()
					h += dims.Size.Y
				}
				return layout.Dimensions{Size: image.Pt(line.Size.X, h), Baseline: line.Baseline}
			})
		})(gtx)
	})
	call := m.Stop()
	keyed := cursor || gtx.Source.Focused(&w.Row)
	face := image.Rectangle{Max: dims.Size}
	held := u.Held(&w.Row, e.Id)
	keyedFill, chosenFill, overFill := kit.ChosenFill(theme.Bg, true), kit.ChosenFill(theme.Bg, false), theme.Hover
	if part != notInWell {
		face = kit.GroupRowRect(gtx, dims.Size)
		keyedFill, chosenFill, overFill = kit.GroupChosenFill(true), kit.GroupChosenFill(false), kit.GroupRowOver(held)
	}
	draw := func(gtx layout.Context) layout.Dimensions {
		if keyed {
			kit.FillRoundRectAt(gtx, face, keyedFill, gtx.Dp(theme.Radius))
			u.RowFilled()
		}
		switch {
		case marked:
			a := u.AgeLit(gtx, &p.Land.Mark, true, uiview.CardLiveMode(u.ReduceMotion()))
			if p.Land.Mark.Lit {
				uiview.PaintLit(gtx, dims.Size.X, dims.Size.Y, a)
				kit.SemanticArea(gtx, "perms-landed:"+e.Id)
			}
			if p.Land.Mark.Bar {
				uiview.PaintLiveBar(gtx, dims.Size.Y)
				kit.SemanticArea(gtx, "perms-landed:"+e.Id)
			}
		case keyed:
		case selected:
			kit.FillRoundRectAt(gtx, face, chosenFill, gtx.Dp(theme.Radius))
		case held || w.Row.Hovered():
			kit.FillRoundRectAt(gtx, face, overFill, gtx.Dp(theme.Radius))
		}
		call.Add(gtx.Ops)
		return dims
	}
	if part != notInWell {
		return InWell(gtx, part, draw)
	}
	return draw(gtx)
}

func permWider(sp core.Space, s *uiview.PermServer, e *uiview.PermElem) string {
	if e.State.On != 2 || e.State.P.Level == core.LevelDefault {
		return ""
	}
	mark := core.MarkNone
	switch e.Kind {
	case ElemTool:
		if s == nil || e.Tool >= len(s.Tools) {
			return ""
		}
		mark = s.Tools[e.Tool].Row.Call.Mark
	case ElemGroup, ElemDefault:
		mark = groupMark(e.Group)
	default:
		return ""
	}
	if mark == core.MarkReadOnly {
		return ""
	}
	return "Every agent in " + sp.Name + " calls it without asking, though it may write: no prompt asks first."
}

func (u *SettingsView) permsNotes(gtx layout.Context, w *uiview.PermRowW, e *uiview.PermElem) layout.Dimensions {
	notes := e.State.Notes
	children := make([]layout.FlexChild, 0, 2*len(notes)+2)
	if e.State.On == -1 {
		children = append(children, layout.Rigid(u.Area("perms-mixed:"+e.Id, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "mixed").Layout)))
	}
	for i, n := range notes {
		if len(children) > 0 {
			children = append(children, layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, " · ").Layout))
		}
		ink := theme.TextDim
		if n.Amber {
			ink = theme.Text
		}
		text := n.Text
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeSmall, ink, text)
			return u.Area("perms-note:"+e.Id+":"+uiview.Itoa(i), l.Layout)(gtx)
		}))
		if n.Act != actNone {
			act := n.Act
			children = append(children, layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, " · ").Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.QuietLink(gtx, &w.Act, "btn:perms-"+permActIDs[act]+":"+e.Id, permActWords[act])
				}))
		}
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, children...)
}

var permActIDs = map[uiview.PermAct]string{actRemove: "remove", actOpenFile: "open-file"}

func (u *SettingsView) permControl(gtx layout.Context, f *SpaceMCPForm, sp core.Space, w *uiview.PermRowW, e *uiview.PermElem) layout.Dimensions {
	return u.permSegs(gtx, w, e.State.On, func(i int) string { return u.permSegWords(f, sp, e, i) })
}

func (u *SettingsView) permSegs(gtx layout.Context, w *uiview.PermRowW, on int, words func(int) string) layout.Dimensions {
	state := w.StateIDs[3]
	if on >= 0 {
		state = w.StateIDs[on]
	}
	return u.LevelTrack(gtx, w.Seg[:], w.Tip[:], w.SegIDs[:], permSegWords[:], on, kit.ArrowMoves, state, words)
}

func (u *SettingsView) permSegWords(f *SpaceMCPForm, sp core.Space, e *uiview.PermElem, i int) string {
	ps := core.PermSubject{Rule: permRules[i], Space: sp.Name, Kept: core.KeptMine}
	if f.Perms.Chosen != PermChosenAll {
		ps.Server = f.Perms.Chosen
	}
	switch e.Kind {
	case ElemTool:
		ps.Tool = e.Text
	case ElemGroup, ElemDefault:
		ps.Group = core.MCPGroups[e.Group]
	case ElemAll:
		w := core.PermissionWords(core.PermSubject{Rule: permRules[i], Space: sp.Name, Server: ps.Server, Group: core.GroupNotMarked, Kept: core.KeptMine})
		return "Every tool of " + core.MCPServerWords(ps.Server) + ": " + w.Who + " " + strings.Replace(w.What, core.GroupNotMarked.Label(), "", 1) + ", " + w.Until + "."
	}
	w := core.PermissionWords(ps)
	return w.Line() + " " + uiview.Capitalise(w.Not) + "."
}

func (u *SettingsView) permsSummary(gtx layout.Context, f *SpaceMCPForm, s *uiview.PermServer, e *uiview.PermElem) layout.Dimensions {
	p := &f.Perms
	count := u.Area(e.Id, u.Label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, e.Text).Layout)
	if s == nil || len(s.Tools) < permFilterFrom {
		return count(gtx)
	}
	chips := make([]layout.FlexChild, 0, 2*int(uiview.PermChips))
	for c := range uiview.PermChips {
		label, tip := s.ChipLabels[c], s.ChipTips[c]
		chips = append(chips, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.TextTip(gtx, "perms-chip:"+permChipIDs[c], tip, func(gtx layout.Context) layout.Dimensions {
				return u.Chip(gtx, &p.Chips[c], "perms-chip:"+permChipIDs[c], label, p.Chip == c)
			})
		}), kit.Hspace(4))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, count),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = min(gtx.Dp(200), gtx.Constraints.Max.X)
					gtx.Constraints.Max.X = gtx.Constraints.Min.X
					return u.githubField(gtx, "field:perms-filter", &p.Filter, "Filter "+kit.Plural(len(s.Tools), "tool", "tools")+"…")
				}),
			)
		}),
		kit.Vspace(6),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, chips...)
		}),
	)
}

func (u *SettingsView) permsClicks(gtx layout.Context, d SettingsDialog, f *SpaceMCPForm, sp core.Space, plan mcp.SpacePlan, v *uiview.PermsView, statuses []uiview.McpStatus) {
	p := &f.Perms
	defer func(chosen string, edited int, touched string) {
		if p.Chosen != chosen || f.edited != edited || p.Touched != touched {
			u.WakeAt(gtx.Now)
		}
	}(p.Chosen, f.edited, p.Touched)
	for key, c := range p.Servers {
		if _, pressed := u.PressedNow(gtx, c); pressed || c.Clicked(gtx) {
			p.Choose(key)
		}
	}
	for c := range uiview.PermChips {
		if p.Chips[c].Clicked(gtx) {
			p.Chip = c
		}
	}
	for {
		if _, ok := p.Filter.Update(gtx); !ok {
			break
		}
	}
	if p.Who.Update(gtx) {
		f.staged.Through = ""
		if p.Who.Value == string(core.ThroughAgent) {
			f.staged.Through = core.ThroughAgent
		}
	}
	project := d.SaveFor().Project
	for i := range v.Elems {
		e := &v.Elems[i]
		w := p.Widgets[e.Id]
		if w == nil {
			continue
		}
		switch e.Kind {
		case elemChangesRow, elemChangesMore, elemChangesLink, elemAlwaysHead, elemAlways, elemToolsMore:
			continue
		case elemList:
			if w.Row.Clicked(gtx) {
				p.Choose(e.Server)
			}
			continue
		case elemGrant:
			if w.Act.Clicked(gtx) {
				u.Sink().Push(core.RevokeGrant{Grant: e.Grant.Ref, At: time.Now()})
			}
			continue
		}
		if _, pressed := u.PressedNow(gtx, &w.Row); pressed {
			p.Touched, p.Cursor = e.Id, i
		}
		w.Row.Clicked(gtx)
		for k := range w.Seg {
			if !w.Seg[k].Clicked(gtx) {
				continue
			}
			p.Touched, p.Cursor = e.Id, i
			t := permTarget{server: p.Chosen, group: e.Group}
			switch e.Kind {
			case ElemTool:
				t.tool = e.Text
			case ElemAll:
				t.all = true
			case ElemDefault:
				t.defaults, t.server = true, ""
			}
			u.saysLevel(sp, project, levelWord(e.State.On), LevelWords[k], permPlace(p, e)...)
			u.permSet(f, sp, project, t, permRules[k])
		}
		if w.Act.Clicked(gtx) {
			u.permsAct(f, sp, e)
		}
	}
	for i := range v.Servers {
		s := &v.Servers[i]
		r := f.rows[s.Use.Name]
		if r == nil || s.Connector {
			continue
		}
		x, st := s.Use, statuses[i]
		if r.list.Clicked(gtx) && u.McpSrc != nil {
			u.McpSrc.ListMCPTools(sp.ID, x.Name)
		}
		if r.keep.Clicked(gtx) && strings.TrimSpace(r.key.Text()) != "" && u.McpSrc != nil {
			u.McpSrc.PasteMCPKey(x.URL, r.key.Text())
			r.key.SetText("")
			r.pasting = false
		}
		ctl := u.SignInControlsOf("space:" + x.URL)
		if r.action.Clicked(gtx) {
			switch {
			case st.Action == "" && strings.Contains(st.Words, "refused the key"):
				r.pasting = !r.pasting
			case st.SignIn != nil && u.appAsk(x.URL).Needed:
				u.signInWithApp(ctl, *st.SignIn, x.URL, u.ownAppOf(ownAppSpaceKey+x.URL, u.appAsk(x.URL)))
			default:
				u.McpRowAct(st, ctl, x.URL, gtx.Now, func() {})
			}
		}
		if st.SignIn != nil {
			u.SignInExtras(gtx, ctl, *st.SignIn)
		}
	}
}

func (u *SettingsView) permsAct(f *SpaceMCPForm, sp core.Space, e *uiview.PermElem) {
	for _, n := range e.State.Notes {
		switch n.Act {
		case actRemove:
			u.saysPerm(sp, u.ShownDialog().SaveFor().Project, "'s own rule removed", permPlace(&f.Perms, e)...)
			f.edit(core.MCPToolRule{Server: f.Perms.Chosen, Tool: e.Text})
		case actOpenFile:
			file := core.KeptMine
			if e.State.P.By.Kept == core.KeptProject {
				file = core.KeptProject
			}
			u.OpenInBento(spaceFilePath(sp, file), ruleLine(sp, f.Perms.Chosen, e.Text, file))
		}
	}
}

func ruleLine(sp core.Space, server, tool string, k core.RuleKept) int {
	for _, r := range sp.MCP.Rules {
		if r.Server == server && r.Tool == tool && r.Kept == k {
			return r.Line
		}
	}
	return 0
}

func spaceFilePath(sp core.Space, k core.RuleKept) string {
	name := "space.local.yml"
	if k == core.KeptProject {
		name = "space.yml"
	}
	return strings.TrimSuffix(sp.Path, "/") + "/.bento/" + name
}

func (u *SettingsView) permsKeys(gtx layout.Context, d SettingsDialog, f *SpaceMCPForm, sp core.Space, v *uiview.PermsView, statuses []uiview.McpStatus) {
	p := &f.Perms
	for {
		ev, ok := gtx.Event(key.FocusFilter{Target: &p.ListKeys},
			key.Filter{Focus: &p.ListKeys, Name: key.NameUpArrow}, key.Filter{Focus: &p.ListKeys, Name: key.NameDownArrow})
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		var keys []string
		for _, r := range u.permsLeft(v, statuses) {
			switch r.Server {
			case -1:
				keys = append(keys, PermChosenAll)
			case -3:
				keys = append(keys, PermChosenGitHub)
			case -4:
				keys = append(keys, PermChosenBento)
			case -2:
			default:
				keys = append(keys, v.Servers[r.Server].Key)
			}
		}
		i := slices.Index(keys, p.Chosen)
		if e.Name == key.NameUpArrow {
			i--
		} else {
			i++
		}
		if i >= 0 && i < len(keys) {
			p.Choose(keys[i])
			u.WakeAt(gtx.Now)
		}
	}
	var menuOf *spaceMCPRow
	if s, ok := v.Server(p.Chosen); ok && !s.Connector && u.McpSrc != nil && spaceMCPHasItems(s.Use) {
		menuOf = f.row(s.Use.Name)
	}
	for {
		ev, ok := gtx.Event(key.FocusFilter{Target: &p.PaneKeys},
			key.Filter{Focus: &p.PaneKeys, Name: key.NameUpArrow}, key.Filter{Focus: &p.PaneKeys, Name: key.NameDownArrow},
			key.Filter{Focus: &p.PaneKeys, Name: key.NameLeftArrow}, key.Filter{Focus: &p.PaneKeys, Name: key.NameRightArrow},
			key.Filter{Focus: &p.PaneKeys, Name: key.NameReturn}, key.Filter{Focus: &p.PaneKeys, Name: key.NameSpace})
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		controls := func(i int) bool {
			if i < 0 || i >= len(v.Elems) {
				return false
			}
			switch v.Elems[i].Kind {
			case ElemAll, ElemGroup, ElemTool, ElemDefault:
				return true
			}
			return false
		}
		stops := func(i int) bool {
			if i < 0 || i >= len(v.Elems) {
				return false
			}
			switch v.Elems[i].Kind {
			case elemGrant, elemList, elemChangesMore, elemChangesLink, elemToolsMore:
				return true
			}
			return controls(i)
		}
		switch e.Name {
		case key.NameUpArrow, key.NameDownArrow:
			step := 1
			if e.Name == key.NameUpArrow {
				step = -1
			}
			from := p.Cursor
			if from == permCursorHead {
				if step < 0 {
					continue
				}
				from = -1
			}
			moved := false
			for i := from + step; i >= 0 && i < len(v.Elems); i += step {
				if stops(i) {
					p.Cursor, p.Touched, moved = i, v.Elems[i].Id, true
					head := 0
					if p.Chosen != PermChosenAll && p.Chosen != PermChosenBento {
						head = permsHeadRows
					}
					if pos := &p.Pane.Position; head+i < pos.First || head+i >= pos.First+pos.Count {
						pos.First, pos.Offset = max(0, head+i-2), 0
					}
					break
				}
			}
			if !moved && step < 0 && menuOf != nil {
				p.Cursor = permCursorHead
				p.Pane.Position.First, p.Pane.Position.Offset = 0, 0
			}
		case key.NameReturn, key.NameSpace:
			switch {
			case p.Cursor == permCursorHead && menuOf != nil:
				menuOf.menu.OpenByKey(gtx, u.MenusOf(), &p.PaneKeys)
			case stops(p.Cursor):
				el := &v.Elems[p.Cursor]
				switch el.Kind {
				case elemGrant:
					u.Sink().Push(core.RevokeGrant{Grant: el.Grant.Ref, At: time.Now()})
				case elemList:
					p.Choose(el.Server)
				case elemChangesMore:
					f.changesAll = true
					f.edited++
				case elemChangesLink:
					u.permsGoTo(f, sp, el.Server)
				case elemToolsMore:
					f.permsFoldTools(el.Server)
				default:
					u.permsAct(f, sp, el)
				}
			}
		case key.NameLeftArrow, key.NameRightArrow:
			if !controls(p.Cursor) {
				continue
			}
			el := v.Elems[p.Cursor]
			on := el.State.On
			if on < 0 {
				on = 1
			}
			if e.Name == key.NameLeftArrow {
				on--
			} else {
				on++
			}
			if on < 0 || on > 2 {
				continue
			}
			t := permTarget{server: p.Chosen, group: el.Group}
			switch el.Kind {
			case ElemTool:
				t.tool = el.Text
			case ElemAll:
				t.all = true
			case ElemDefault:
				t.defaults, t.server = true, ""
			}
			u.saysLevel(sp, d.SaveFor().Project, levelWord(el.State.On), LevelWords[on], permPlace(p, &el)...)
			u.permSet(f, sp, d.SaveFor().Project, t, permRules[on])
		}
		u.WakeAt(gtx.Now)
	}
}

const permCursorHead = -2

func (f *SpaceMCPForm) PermsKeyTargets() []event.Tag {
	out := []event.Tag{&f.Perms.ListKeys, &f.Perms.PaneKeys}
	if v := f.Perms.View; f.Perms.Chosen != PermChosenAll && f.Perms.Chosen != PermChosenGitHub && f.Perms.Chosen != PermChosenBento {
		if s, ok := v.Server(f.Perms.Chosen); ok && len(s.Tools) >= permFilterFrom {
			out = append(out, &f.Perms.Filter)
		}
	}
	return out
}

func (u *SettingsView) permsGitHubPane(gtx layout.Context, d SettingsDialog, sp core.Space) layout.Dimensions {
	f := d.GitHub()
	if f.cells == nil {
		f.load(sp)
	}
	u.spaceGitHubClicks(gtx, f, sp)
	b := u.NewRows(uiview.PageGitHub)
	u.spaceGitHubReadRows(b, f, sp)
	p := &d.MCP().Perms
	marked := -1
	if l := &p.Land; l.Row != "" && (l.Mark.Lit || l.Mark.Bar) {
		for _, e := range b.Entries {
			if e.id == l.Row {
				marked = e.Row
			}
		}
	}
	wells := make([]int, len(b.rows))
	for i, r := range b.rows {
		wells[i] = r.well
	}
	pane := func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.OverlayPageList(gtx, &p.Pane, len(b.rows), func(gtx layout.Context, i int) layout.Dimensions {
				r := b.rows[i]
				gtx.Constraints.Max.X -= gtx.Dp(permsPaneGutter)
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				w := func(gtx layout.Context) layout.Dimensions { return InWell(gtx, wellOf(wells, i), r.w) }
				if i == 0 {
					in := w
					w = func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(u.permsLegend), layout.Rigid(in))
					}
				}
				return layout.Inset{Top: r.top}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					if i != marked {
						return w(gtx)
					}
					m := op.Record(gtx.Ops)
					dims := w(gtx)
					call := m.Stop()
					a := u.AgeLit(gtx, &p.Land.Mark, true, uiview.CardLiveMode(u.ReduceMotion()))
					if p.Land.Mark.Lit {
						uiview.PaintLit(gtx, dims.Size.X, dims.Size.Y, a)
					}
					if p.Land.Mark.Bar {
						uiview.PaintLiveBar(gtx, dims.Size.Y)
					}
					kit.SemanticArea(gtx, "perms-landed:"+p.Land.Row)
					call.Add(gtx.Ops)
					return dims
				})
			})
		})
	}
	return u.Area("perms-pane:github", pane)(gtx)
}

func (u *SettingsView) githubRowFor(f *SpaceMCPForm, repo string) string {
	sp, _ := u.State().Space(f.Loaded)
	for _, r := range sp.GitHub {
		if !r.EveryOther() && r.Matches(repo) {
			return r.Repo
		}
	}
	return core.EveryOtherPrivate
}

const (
	permsFoot        = "Tools hold from each agent's next call."
	permsProjectFoot = "space.yml changes for everyone: commit it to share; Only me keeps it to you."
)

func (u *SettingsView) permsForProject(d SettingsDialog) bool {
	sp, ok := u.State().Space(d.Target())
	return ok && d.SaveFor().Project && len(d.MCP().commands(u.State(), sp, true)) > 0
}

func (u *SettingsView) textEditor(ed *widget.Editor, hint string) material.EditorStyle {
	es := material.Editor(u.Th.Theme, ed, hint)
	es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontUI, theme.TextSizeNote, theme.Text, theme.TextFaint, theme.TextSelection
	return es
}

func permChipTip(c uiview.PermChip, n int) string {
	return kit.Plural(n, permChipSays[c][0], permChipSays[c][1])
}
