package ui

import (
	"image"
	"maps"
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
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const (
	permChosenAll    = ""
	permChosenGitHub = "\x00github"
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

type permChip int

const (
	chipAll permChip = iota
	chipRuns
	chipAsks
	chipOff
	chipOwn
	permChips
)

var (
	permChipWords = [permChips]string{"All", "Runs", "Asks", "Off", "Own rule"}
	permChipSays  = [permChips][2]string{
		{"tool of the server", "tools of the server"},
		{"tool runs without asking", "tools run without asking"},
		{"tool asks you before it runs", "tools ask you before they run"},
		{"tool is off: agents never see it", "tools are off: agents never see them"},
		{"tool has a rule of this space's own", "tools have a rule of this space's own"},
	}
	permChipIDs = [permChips]string{"all", "runs", "asks", "off", "own"}
)

const permFilterFrom = 40

var (
	permRules    = [3]core.MCPRule{core.MCPRuleOff, core.MCPRuleAsks, core.MCPRuleRuns}
	permSegWords = [3]string{"Off", "Asks", "Runs"}
	permSegIDs   = [3]string{"off", "asks", "runs"}
)

func segOf(r core.MCPRule) int {
	switch r {
	case core.MCPRuleOff:
		return 0
	case core.MCPRuleRuns:
		return 2
	}
	return 1
}

type permsPage struct {
	chosen             string
	picked             bool
	view               permsView
	list, pane         widget.List
	servers            map[string]*widget.Clickable
	widgets            map[string]*permRowW
	filter             widget.Editor
	chip               permChip
	chips              [permChips]widget.Clickable
	who                widget.Enum
	touched            string
	land               permLanding
	listKeys, paneKeys int
	cursor             int
	paneFocused        bool
	signIns            widget.Clickable
	sentence           permSentence
	task               core.ID
}

func (p *permsPage) reset() {
	*p = permsPage{cursor: -1}
	p.list.Axis, p.pane.Axis = layout.Vertical, layout.Vertical
	p.filter.SingleLine = true
}

type permRowW struct {
	seg      [3]widget.Clickable
	tip      [3]tooltip
	row      widget.Clickable
	act      widget.Clickable
	segIDs   [3]string
	stateIDs [4]string
}

func (p *permsPage) widget(id string) *permRowW {
	if p.widgets == nil {
		p.widgets = map[string]*permRowW{}
	}
	w := p.widgets[id]
	if w == nil {
		w = &permRowW{}
		for i, s := range permSegIDs {
			w.segIDs[i] = "perms-rule:" + id + ":" + s
			w.stateIDs[i] = "perms-state:" + id + ":" + s
		}
		w.stateIDs[3] = "perms-state:" + id + ":mixed"
		p.widgets[id] = w
	}
	return w
}

func (p *permsPage) serverClick(key string) *widget.Clickable {
	if p.servers == nil {
		p.servers = map[string]*widget.Clickable{}
	}
	c := p.servers[key]
	if c == nil {
		c = &widget.Clickable{}
		p.servers[key] = c
	}
	return c
}

type permLanding struct {
	pending bool
	server  string
	tool    string
	read    *core.GitHubGrant
	row     string
	mark    liveRow
}

type permSentence struct {
	id          string
	gen         int
	title, body string
}

type permServer struct {
	key, name, id    string
	use              mcp.Use
	connector        bool
	tools            []permTool
	groups           [3]permState
	all              permState
	runs, asks, offs int
	counted          string
	chipLabels       [permChips]string
	chipTips         [permChips]string
	own              int
	started          core.MCPServerUse
	host             string
	local            bool
	worktree         core.ID
	hash             string
	waits            []waitingUse
}

type permTool struct {
	row   mcp.ToolRow
	p     core.Permission
	group int
	id    string
	notes []permNote
}

type permState struct {
	on     int
	n      int
	p      core.Permission
	notes  []permNote
	tag    spacesettings.Source
	tagged bool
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

type permNote struct {
	text  string
	amber bool
	act   permAct
}

type permAct uint8

const (
	actNone permAct = iota
	actRemove
	actOpenFile
)

var permActWords = map[permAct]string{actRemove: "Remove", actOpenFile: "Open in Editor"}

type permElemKind uint8

const (
	elemTitle permElemKind = iota
	elemHeading
	elemNote
	elemSummary
	elemAll
	elemGroup
	elemTool
	elemDefault
	elemWho
	elemGets
	elemList
	elemGrant
	elemNowNote
)

type permElem struct {
	kind   permElemKind
	id     string
	text   string
	sub    string
	group  int
	tool   int
	server string
	grant  core.Standing
	state  permState
	top    unit.Dp
	amber  bool
}

type permsSeen struct {
	space                     core.ID
	rules, before, everywhere []core.MCPToolRule
	notes                     []core.RuleNote
	asked                     []core.MCPAskedTool
	consents                  []core.MCPConsent
	through                   core.MCPThrough
	noHold                    bool
	servers                   map[string]core.MCPServerSetting
	planRead                  time.Time
	planN                     int
	toolsGen                  uint64
	edited                    int
	project                   bool
	chosen, filter            string
	chip                      permChip
	grants                    uint64
	waiting                   uint64
}

type permsView struct {
	built                           bool
	seen                            permsSeen
	gen                             int
	servers                         []permServer
	github                          bool
	elems                           []permElem
	totalRuns, totalAsks, totalOffs int
	totalWords                      string
	waiting                         int
	statuses                        []mcpStatus
	left                            []permLeft
}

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

func (u *UI) permsNow(f *spaceMCPForm, sp *core.Space, plan mcp.SpacePlan, project bool) permsSeen {
	s := permsSeen{space: sp.ID, rules: sp.MCP.Rules, before: u.state.MCP.Rules, everywhere: u.state.Settings.Permissions.Tools,
		notes: u.state.MCP.Notes, asked: u.state.MCP.Asked, consents: u.state.MCP.Consents, through: f.staged.Through, noHold: f.staged.NoHold, servers: f.staged.Servers,
		planRead: plan.Read, planN: len(plan.Uses), edited: f.edited, project: project, chosen: f.perms.chosen,
		filter: f.perms.filter.Text(), chip: f.perms.chip, grants: grantsPrint(sp), waiting: waitingPrint(sp)}
	if u.mcpSrc != nil {
		s.toolsGen = u.mcpSrc.MCPToolsGen()
	}
	return s
}

func (s permsSeen) same(now permsSeen) bool {
	return s.space == now.space && slices.Equal(s.rules, now.rules) && slices.Equal(s.before, now.before) && slices.Equal(s.everywhere, now.everywhere) &&
		slices.Equal(s.notes, now.notes) && slices.Equal(s.asked, now.asked) && slices.Equal(s.consents, now.consents) && s.through == now.through && s.noHold == now.noHold &&
		maps.Equal(s.servers, now.servers) && s.planRead.Equal(now.planRead) && s.planN == now.planN && s.toolsGen == now.toolsGen &&
		s.edited == now.edited && s.project == now.project && s.chosen == now.chosen && s.filter == now.filter && s.chip == now.chip && s.grants == now.grants &&
		s.waiting == now.waiting
}

func (s permsSeen) keep() permsSeen {
	s.rules, s.before, s.everywhere = slices.Clone(s.rules), slices.Clone(s.before), slices.Clone(s.everywhere)
	s.notes, s.asked, s.servers, s.consents = slices.Clone(s.notes), slices.Clone(s.asked), maps.Clone(s.servers), slices.Clone(s.consents)
	return s
}

func (v *permsView) server(key string) (*permServer, bool) {
	for i := range v.servers {
		if v.servers[i].key == key {
			return &v.servers[i], true
		}
	}
	return nil, false
}

func (u *UI) permsServers(sp core.Space, plan mcp.SpacePlan) (out []mcp.Use, connectors []string, github bool) {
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
	for _, s := range u.state.MCPAskedServers(sp.ID) {
		if !names[s] {
			connectors = append(connectors, s)
		}
	}
	return out, connectors, github
}

func (u *UI) permsBuild(f *spaceMCPForm, sp *core.Space, plan mcp.SpacePlan, project bool) *permsView {
	p := &f.perms
	v := &p.view
	now := u.permsNow(f, sp, plan, project)
	if v.built && v.seen.same(now) {
		return v
	}
	v.built, v.seen, v.gen = true, now.keep(), v.gen+1
	staged := u.state.Staged(sp.ID, f.edits, project)
	v.waiting = 0
	for _, x := range plan.Uses {
		if decided, _ := u.state.MCPConsented(sp.ID, "", x.Name, x.Hash()); x.Route == mcp.Off && !decided {
			v.waiting++
		}
	}
	uses, connectors, _ := u.permsServers(*sp, plan)
	v.github = true
	v.servers = v.servers[:0]
	waiting := u.spaceWaiting(*sp)
	for _, x := range uses {
		row := u.permsServerRows(sp, x, false, staged)
		row.waits = waitingBeside(waiting, row)
		v.servers = append(v.servers, row)
	}
	for _, w := range waitingOutsidePlan(waiting, plan) {
		row := u.permsServerRows(sp, planUseOf(w.use), false, staged)
		row.started, row.worktree, row.hash = w.use, w.worktree, w.use.Hash
		row.waits = waitingBeside(waiting, row)
		v.servers = append(v.servers, row)
	}
	for _, c := range connectors {
		x := mcp.Use{Server: mcp.Server{Name: c, Source: mcp.FromUser}}
		v.servers = append(v.servers, u.permsServerRows(sp, x, true, staged))
	}
	v.totalRuns, v.totalAsks, v.totalOffs = 0, 0, 0
	for _, s := range v.servers {
		v.totalRuns, v.totalAsks, v.totalOffs = v.totalRuns+s.runs, v.totalAsks+s.asks, v.totalOffs+s.offs
	}
	v.totalWords = cmpOr(mcp.CountWords(v.totalRuns, v.totalAsks, v.totalOffs), "the space's defaults")
	v.elems = v.elems[:0]
	switch p.chosen {
	case permChosenAll:
		u.permsAllElems(f, sp, staged)
	case permChosenGitHub:
	default:
		if s, ok := v.server(p.chosen); ok {
			u.permsToolElems(f, s)
		}
	}
	return v
}

func (u *UI) permsServerRows(sp *core.Space, x mcp.Use, connector bool, staged *core.StagedPermissions) permServer {
	key := mcp.RuleName(x)
	s := permServer{key: key, name: x.Name, id: "perms-server:" + key, use: x, connector: connector}
	if connector {
		s.name = core.MCPServerWords(key)
	}
	var rows []mcp.ToolRow
	if u.mcpSrc != nil {
		rows = u.mcpSrc.MCPToolRows(sp.ID, x)
	}
	for _, r := range rows {
		t := permTool{row: r, p: staged.Permission(r.Call), group: groupIndex(r.Call.Mark.Group()), id: "perms-tool:" + key + ":" + r.Tool.Name}
		t.notes = permToolNotes(r, t.p)
		if t.p.Level == core.LevelTool {
			s.own++
		}
		switch {
		case r.NotListed:
		case t.p.Off():
			s.offs++
		case t.p.Rule == core.MCPRuleRuns:
			s.runs++
		default:
			s.asks++
		}
		s.tools = append(s.tools, t)
	}
	for g := range core.MCPGroups {
		c := core.PermissionCall{SpaceID: sp.ID, Server: key, Mark: groupMark(g), Yours: x.Yours()}
		st := permState{on: -2, p: staged.Permission(c)}
		for _, t := range s.tools {
			if t.group != g {
				continue
			}
			st.n++
			switch on := segOf(t.p.Rule); {
			case st.on == -2:
				st.on = on
			case st.on != on:
				st.on = -1
			}
		}
		if st.on == -2 {
			st.on = segOf(st.p.Rule)
		}
		st.notes = permLevelNotes(st.p, core.LevelServerGroup)
		st.tag, st.tagged = ruleTag(st.p, core.LevelServerGroup)
		s.groups[g] = st
	}
	s.all = permState{on: -2}
	if len(s.tools) == 0 {
		for _, g := range s.groups {
			switch {
			case s.all.on == -2:
				s.all.on = g.on
			case s.all.on != g.on:
				s.all.on = -1
			}
		}
	} else {
		for _, t := range s.tools {
			switch on := segOf(t.p.Rule); {
			case s.all.on == -2:
				s.all.on = on
			case s.all.on != on:
				s.all.on = -1
			}
		}
	}
	s.all.n = len(s.tools)
	s.counted = mcp.CountWords(s.runs, s.asks, s.offs)
	n := [permChips]int{chipAll: len(s.tools), chipRuns: s.runs, chipAsks: s.asks, chipOff: s.offs, chipOwn: s.own}
	for c := range permChips {
		s.chipLabels[c] = permChipWords[c]
		s.chipTips[c] = permChipTip(c, n[c])
		if c != chipAll {
			s.chipLabels[c] += " · " + itoa(n[c])
		}
	}
	if !connector {
		s.started, s.host, s.local = useOf(x), x.Host(), mcpLocal(x.URL)
		s.worktree, s.hash = mainWorktree(*sp).ID, s.started.Hash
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

func permLevelNotes(p core.Permission, own core.RuleLevel) []permNote {
	var out []permNote
	switch {
	case p.By.Problem != "":
		word := "'" + p.By.Raw + "' isn't a rule (Off, Asks, Runs)"
		if p.By.Raw == "" {
			word = p.By.Problem
		}
		out = append(out, permNote{text: p.By.Kept.File() + " line " + itoa(p.By.Line) + ": " + word + ": it counts as Asks", amber: true, act: actOpenFile})
	case p.Counted:
		out = append(out, permNote{text: "project · asks: your server"})
	case p.Level == core.LevelEverywhere:
		out = append(out, permNote{text: "from every space"})
	case p.Level == own && p.By.Hold:
		out = append(out, permNote{text: "hold-writes"})
	}
	return out
}

func permToolNotes(r mcp.ToolRow, p core.Permission) []permNote {
	out := permLevelNotes(p, core.LevelTool)
	word := strings.ToLower(p.Rule.Word())
	switch {
	case r.NotListed:
		out = append(out, permNote{text: "not listed now", act: actRemove})
	case r.Tightened && p.Level != core.LevelTool:
		out = append(out, permNote{text: "now marked as writing: " + word, amber: true})
	case r.New && p.Level != core.LevelTool:
		out = append(out, permNote{text: "new · " + word})
	}
	return out
}

func (p *permsPage) matches(t permTool) bool {
	if q := strings.TrimSpace(strings.ToLower(p.filter.Text())); q != "" && !strings.Contains(strings.ToLower(t.row.Tool.Name), q) {
		return false
	}
	switch p.chip {
	case chipRuns:
		return t.p.Rule == core.MCPRuleRuns
	case chipAsks:
		return t.p.Rule == core.MCPRuleAsks
	case chipOff:
		return t.p.Off()
	case chipOwn:
		return t.p.Level == core.LevelTool
	}
	return true
}

func (p *permsPage) filtering() bool {
	return strings.TrimSpace(p.filter.Text()) != "" || p.chip != chipAll
}

func (u *UI) permsToolElems(f *spaceMCPForm, s *permServer) {
	p := &f.perms
	v := &p.view
	add := func(e permElem) { v.elems = append(v.elems, e) }
	sp, _ := u.state.Space(f.loaded)
	who, _ := u.spaceAgent(sp)
	held := s.use.Route == mcp.ThroughBento || s.use.Route == mcp.Off && s.use.Remote()
	switch {
	case s.connector:
		add(permElem{kind: elemNote, id: "perms-note:" + s.key + ":held", text: "Claude Code reaches it itself, so bento can't hold its calls; it answers claude's asks by these rules. Off reaches claude at its next start (a deny rule), and is answered no until then."})
	case !held && s.use.Route != mcp.Off && s.use.Route != mcp.TurnedOff:
		add(permElem{kind: elemNote, id: "perms-note:" + s.key + ":held", text: "bento can't hold its calls: " + who + " asks before each, and bento answers its asks by these rules. Off reaches " + who + " at its next start (a deny rule), and is answered no until then."})
	}
	n := len(s.tools)
	if n == 0 {
		words := "Its tools aren't known yet. Until they are listed they follow these, and so does any tool it adds later:"
		if !held {
			words = "No tool asked about yet: a tool shows here after " + who + " first asks to call it. Until then they follow these:"
		}
		add(permElem{kind: elemNote, id: "perms-note:" + s.key + ":unknown", text: words, top: 6})
	} else {
		summary := plural(n, "tool", "tools")
		if !held {
			summary = plural(n, "tool", "tools") + " " + who + " asked about"
		}
		if s.counted != "" {
			summary += " · " + s.counted
		}
		if gone := n - s.runs - s.asks - s.offs; gone > 0 {
			summary += " · " + itoa(gone) + " not listed now"
		}
		add(permElem{kind: elemSummary, id: "perms-summary:" + s.key, text: summary, top: 6})
		add(permElem{kind: elemAll, id: "perms-all:" + s.key, text: "All " + plural(n, "tool", "tools"), state: s.all, top: 4})
	}
	filtering := p.filtering()
	for g := range core.MCPGroups {
		st := s.groups[g]
		shown := 0
		for _, t := range s.tools {
			if t.group == g && p.matches(t) {
				shown++
			}
		}
		label := core.MCPGroups[g].Label()
		switch {
		case n == 0:
		case filtering:
			label += " · " + itoa(shown) + " of " + plural(st.n, "tool", "tools")
		default:
			label += " · " + plural(st.n, "tool", "tools")
		}
		if n > 0 && st.n == 0 {
			label = core.MCPGroups[g].Label() + " · none yet"
		}
		add(permElem{kind: elemGroup, id: "perms-group:" + s.key + ":" + string(core.MCPGroups[g]), text: label, group: g, state: st, top: 6})
		for i, t := range s.tools {
			if t.group != g || !p.matches(t) {
				continue
			}
			st := permState{on: segOf(t.p.Rule), p: t.p, notes: t.notes}
			st.tag, st.tagged = ruleTag(t.p, core.LevelTool)
			add(permElem{kind: elemTool, id: t.id, text: t.row.Tool.Name, tool: i, group: g, state: st})
		}
	}
	if filtering {
		add(permElem{kind: elemNote, id: "perms-note:" + s.key + ":filter", text: "A group's control, and All, set only the tools that match.", top: 6})
	}
}

type permTarget struct {
	server   string
	tool     string
	group    int
	all      bool
	defaults bool
}

func (u *UI) permSet(f *spaceMCPForm, sp core.Space, project bool, t permTarget, rule core.MCPRule) {
	p := &f.perms
	s, _ := p.view.server(t.server)
	resolve := func(c core.PermissionCall) core.Permission {
		return u.state.Staged(sp.ID, f.edits, project).Permission(c)
	}
	setAt := func(place core.MCPToolRule, c core.PermissionCall) {
		place.Rule = core.MCPRuleMark
		f.edit(place)
		if resolve(c).Rule != rule {
			place.Rule = rule
			f.edit(place)
		}
	}
	tool := func(tt permTool) {
		c := tt.row.Call
		setAt(core.MCPToolRule{Server: t.server, Tool: tt.row.Tool.Name}, c)
		if resolve(c).Rule != rule {
			f.edit(core.MCPToolRule{Server: t.server, Tool: tt.row.Tool.Name, Rule: rule})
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
		for _, tt := range s.tools {
			if tt.row.Tool.Name == t.tool {
				tool(tt)
			}
		}
		return
	}
	in := func(tt permTool) bool { return t.all || tt.group == t.group }
	if p.filtering() {
		for _, tt := range s.tools {
			if in(tt) && p.matches(tt) {
				tool(tt)
			}
		}
		return
	}
	for g := range core.MCPGroups {
		if !t.all && g != t.group {
			continue
		}
		setAt(core.MCPToolRule{Server: t.server, Group: core.MCPGroups[g]}, core.PermissionCall{SpaceID: sp.ID, Server: t.server, Mark: groupMark(g), Yours: s.use.Yours()})
	}
	for _, tt := range s.tools {
		if !in(tt) {
			continue
		}
		if resolve(tt.row.Call).Level == core.LevelTool {
			f.edit(core.MCPToolRule{Server: t.server, Tool: tt.row.Tool.Name})
		}
		if resolve(tt.row.Call).Rule != rule {
			tool(tt)
		}
	}
}

func (u *UI) spaceMCPTab(gtx layout.Context, d *dialogState) layout.Dimensions {
	sp, ok := u.state.Space(d.target)
	if !ok {
		return layout.Dimensions{}
	}
	f := &d.mcp
	f.load(u.state, sp)
	var plan mcp.SpacePlan
	planned := false
	if u.beta(core.BetaMCP) && u.mcpSrc != nil {
		if plan, planned = u.mcpPlan(sp.ID); !planned {
			u.mcpSrc.RefreshMCPSpacePlan(sp.ID)
		}
	}
	if !u.beta(core.BetaMCP) {
		f.perms.chosen, f.perms.picked = permChosenGitHub, true
	}
	if f.beta.Clicked(gtx) {
		u.stackDialog(func() { u.openSettingsAt(pageBeta) })
		return layout.Dimensions{}
	}
	if f.perms.signIns.Clicked(gtx) {
		entry := ""
		for _, x := range plan.Uses {
			if mcp.RuleName(x) == f.perms.chosen && x.URL != "" {
				entry = "settings:mcp-kept:" + hostOf(x.URL)
			}
		}
		u.stackDialog(func() {
			u.openSettingsAt(pageMCP)
			u.settings.jump = settingsJump{pending: true, page: pageMCP, section: "mcp-sign-ins", entry: entry}
		})
		return layout.Dimensions{}
	}
	sptr := &sp
	v := u.permsBuild(f, sptr, plan, d.saveFor.project)
	statuses := u.permsStatuses(f, sp, v)
	u.permsPick(f, sp, plan, v, statuses)
	u.permsLand(gtx, f, v)
	u.permsClicks(gtx, d, f, sp, plan, v, statuses)
	if u.dialog != d || d.spaceTab != spaceTabMCP {
		return layout.Dimensions{}
	}
	v = u.permsBuild(f, sptr, plan, d.saveFor.project)
	statuses = u.permsStatuses(f, sp, v)
	u.permsKeys(gtx, d, f, sp, v, statuses)
	children := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return u.permsIntro(gtx, f, sp, plan, planned)
	}), vspace(theme.PadSmall), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		h := min(gtx.Dp(560), max(gtx.Constraints.Max.Y, gtx.Dp(240)))
		gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, h))
		return u.permsPanes(gtx, d, f, sp, plan, v, statuses)
	})}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *UI) permsStatuses(f *spaceMCPForm, sp core.Space, v *permsView) []mcpStatus {
	out := v.statuses[:0]
	for range v.servers {
		out = append(out, mcpStatus{})
	}
	v.statuses = out
	for i := range v.servers {
		s := &v.servers[i]
		if s.connector {
			out[i] = mcpStatus{group: mcpGroupNotHeld, words: "A claude.ai connector · claude asks before each call", ink: theme.TextDim}
			continue
		}
		x := s.use
		if x.Route == mcp.ThroughBento && !f.checked[x.URL] && u.mcpSrc != nil {
			f.checked[x.URL] = true
			u.mcpSrc.CheckMCPServer(x.URL)
		}
		out[i] = u.mcpRowStatus(sp, s.started)
	}
	return out
}

func permSectionOf(s permServer, st mcpStatus) permSection {
	switch {
	case st.group == mcpGroupNeedsYou, len(s.waits) > 0:
		return permNeedYou
	case s.connector:
		return permAsks
	case st.group == mcpGroupOff, s.use.Route == mcp.NotHere, s.use.Route == mcp.TurnedOff:
		return permOffs
	case s.use.Route == mcp.ThroughBento, s.use.Route == mcp.Off:
		return permThrough
	}
	return permAsks
}

func (u *UI) permsPick(f *spaceMCPForm, sp core.Space, plan mcp.SpacePlan, v *permsView, statuses []mcpStatus) {
	p := &f.perms
	if p.picked || u.mcpSrc == nil && u.beta(core.BetaMCP) {
		return
	}
	if _, ok := u.mcpPlan(sp.ID); !ok && u.beta(core.BetaMCP) {
		return
	}
	p.picked = true
	for i, st := range statuses {
		if permSectionOf(v.servers[i], st) == permNeedYou {
			p.chosen = v.servers[i].key
			return
		}
	}
	p.chosen = permChosenAll
}

func (p *permsPage) choose(key string) {
	if p.chosen == key && p.picked {
		return
	}
	p.chosen, p.picked, p.cursor = key, true, -1
	p.pane.Position = layout.Position{}
	p.filter.SetText("")
	p.chip = chipAll
}

func (u *UI) permsLand(gtx layout.Context, f *spaceMCPForm, v *permsView) {
	p := &f.perms
	l := &p.land
	if !l.pending {
		return
	}
	if l.read != nil {
		l.pending = false
		p.choose(permChosenGitHub)
		l.row, l.mark = "settings:github-row:"+u.githubRowFor(f, l.read.Repo), liveRow{lit: true}
		return
	}
	if _, ok := v.server(l.server); !ok {
		if v.built && len(v.servers) > 0 {
			l.pending = false
			p.choose(permChosenAll)
		}
		return
	}
	p.choose(l.server)
	if p.view.seen.chosen != l.server {
		u.wakeAt(gtx.Now)
		return
	}
	l.pending = false
	if s, _ := v.server(l.server); l.tool == "" && (waitsForWord(s.use) || len(s.waits) > 0) {
		return
	}
	id := "perms-all:" + l.server
	if l.tool != "" {
		id = "perms-tool:" + l.server + ":" + l.tool
	}
	l.row, l.mark = id, liveRow{lit: true}
	p.touched = id
	for i, e := range v.elems {
		if e.id == id {
			p.pane.Position = layout.Position{First: max(0, permsHeadRows+i-3)}
		}
	}
}

const permsListWidth = 210

const permsHeadRows = 2

func (u *UI) permsIntro(gtx layout.Context, f *spaceMCPForm, sp core.Space, plan mcp.SpacePlan, planned bool) layout.Dimensions {
	if !u.beta(core.BetaMCP) {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(u.area("space-mcp:off", u.noteColour("MCP through bento is off: agents in "+sp.Name+" get their MCP servers as Claude Code has them and sign in with /mcp. What they may read on GitHub through bento's github is here. It is a Beta:", theme.TextDim))),
			vspace(2),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.link(gtx, &f.beta, "link:space-mcp-beta", "Settings › Beta…")
			}),
		)
	}
	words := "What every agent in " + sp.Name + " may call through MCP and read on GitHub, by server and by tool. A change holds from each agent's next call. " +
		"bento's tools (bento's own server) are how an agent asks bento for what you'd do by hand: list agents and worktrees, read changes and pull requests, stage a commit, a push or a pull request on a card for you; their reach is on Sandbox › bento's tools."
	lines := []layout.FlexChild{layout.Rigid(u.area("perms-intro", u.noteColour(words, theme.TextDim)))}
	if planned {
		kind := core.AgentKindOf(cmpOr(u.spaceConfigOf(sp, u.now).Agent.Command, string(core.AgentClaude)))
		if !plan.Sandboxed {
			reach := core.RulesReach(kind, plan.Sandboxed)
			if plan.Codex {
				reach = core.RulesReach(core.AgentCodex, plan.Sandboxed)
			}
			lines = append(lines, layout.Rigid(u.area("perms-reach", u.noteColour(reach+".", sbAmber()))))
		}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
}

func (u *UI) permsPanes(gtx layout.Context, d *dialogState, f *spaceMCPForm, sp core.Space, plan mcp.SpacePlan, v *permsView, statuses []mcpStatus) layout.Dimensions {
	size := gtx.Constraints.Max
	u.strokeRoundRect(gtx, size, theme.BorderLight, gtx.Dp(theme.Radius))
	return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			w := gtx.Dp(permsListWidth)
			gtx.Constraints = layout.Exact(image.Pt(w, size.Y))
			return u.permsList(gtx, f, sp, v, statuses)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.vlineFull(gtx, size.Y)
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = gtx.Constraints.Max
			if f.perms.chosen == permChosenGitHub {
				return u.permsGitHubPane(gtx, d, sp)
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return u.permsPane(gtx, f, sp, plan, v, statuses)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.permsSentenceLine(gtx, f, sp, v)
				}),
			)
		}),
	)
}

func (u *UI) vlineFull(gtx layout.Context, h int) layout.Dimensions {
	fillRectAt(gtx, image.Rect(0, 0, gtx.Dp(1), h), theme.BorderLight)
	return layout.Dimensions{Size: image.Pt(gtx.Dp(1), h)}
}

type permLeft struct {
	title  string
	server int
}

func (u *UI) permsLeft(v *permsView, statuses []mcpStatus) []permLeft {
	out := v.left[:0]
	defer func() { v.left = out }()
	if u.beta(core.BetaMCP) {
		out = append(out, permLeft{server: -1})
	}
	for sec := range permSections {
		var rows []permLeft
		if sec == permThrough && v.github {
			rows = append(rows, permLeft{server: -3})
		}
		for i := range v.servers {
			if permSectionOf(v.servers[i], statuses[i]) == sec {
				rows = append(rows, permLeft{server: i})
			}
		}
		if !u.beta(core.BetaMCP) && sec == permThrough {
			rows = []permLeft{{server: -3}}
		}
		if len(rows) == 0 {
			continue
		}
		out = append(out, permLeft{title: permSectionNames[sec] + " · " + plural(len(rows), "server", "servers"), server: -2})
		out = append(out, rows...)
	}
	return out
}

func (u *UI) permsList(gtx layout.Context, f *spaceMCPForm, sp core.Space, v *permsView, statuses []mcpStatus) layout.Dimensions {
	p := &f.perms
	rows := u.permsLeft(v, statuses)
	focused := gtx.Source.Focused(&p.listKeys)
	defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &p.listKeys)
	return u.materialList(gtx, &p.list, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
		r := rows[i]
		if r.server == -2 {
			return layout.Inset{Left: 12, Top: 10, Bottom: 2}.Layout(gtx, u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, r.title).Layout)
		}
		key, id, name, line, amber := permChosenAll, "perms-server-all", "All servers", "", false
		switch r.server {
		case -1:
			line = v.totalWords
		case -3:
			key, id, name, line = permChosenGitHub, "perms-server:github", "github", "bento's own · reads on GitHub"
		default:
			s, st := v.servers[r.server], statuses[r.server]
			key, id, name = s.key, s.id, s.name
			line, amber = permServerLine(s, st)
		}
		on := p.chosen == key
		ink := theme.TextDim
		if amber {
			ink = sbAmber()
		}
		dims := u.clickRow(gtx, p.serverClick(key), id, on, 42, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 12, Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := u.label(theme.FontUIMedium, theme.TextSize, theme.Text, name)
						return l.Layout(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := u.label(theme.FontUI, theme.TextSizeSmall, ink, line)
						return u.area(id+":line", l.Layout)(gtx)
					}),
				)
			})
		})
		if on && focused {
			u.strokes.rrect(gtx, image.Rectangle{Max: dims.Size}.Inset(gtx.Dp(1)), gtx.Dp(theme.Radius), 2, theme.Accent)
		}
		return dims
	})
}

func permServerLine(s permServer, st mcpStatus) (string, bool) {
	if len(s.waits) > 0 && st.group != mcpGroupNeedsYou {
		line, _ := besideWords(s)
		return line, true
	}
	if st.group == mcpGroupNeedsYou {
		w := st.words
		switch {
		case strings.HasPrefix(w, "Off · new in .mcp.json"):
			w = "new in .mcp.json"
		case strings.HasPrefix(w, "Not answering"):
			w = "not answering"
		case strings.Contains(w, "refused the key"):
			w = "its key was refused"
		case strings.HasPrefix(w, "Waiting for the browser"), strings.HasPrefix(w, "Finding "):
			w = "signing in"
		}
		return lowerFirst(w), true
	}
	if st.group == mcpGroupOff && strings.HasPrefix(st.words, "Off · you said Never") {
		return "off · you said Never", false
	}
	if s.counted != "" {
		return s.counted, false
	}
	if s.use.Route == mcp.ThroughBento {
		return "its tools aren't known yet", false
	}
	return "no tool asked about yet", false
}

func (u *UI) permsPane(gtx layout.Context, f *spaceMCPForm, sp core.Space, plan mcp.SpacePlan, v *permsView, statuses []mcpStatus) layout.Dimensions {
	p := &f.perms
	focused := gtx.Source.Focused(&p.paneKeys)
	p.paneFocused = focused
	var s *permServer
	var st mcpStatus
	head := 0
	if p.chosen != permChosenAll {
		for i := range v.servers {
			if v.servers[i].key == p.chosen {
				s, st = &v.servers[i], statuses[i]
			}
		}
		if s == nil {
			return layout.Dimensions{Size: gtx.Constraints.Max}
		}
		head = permsHeadRows
	}
	defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &p.paneKeys)
	return u.materialList(gtx, &p.pane, head+len(v.elems), func(gtx layout.Context, i int) layout.Dimensions {
		return layout.Inset{Left: 14, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			switch {
			case s != nil && i == 0:
				return layout.Inset{Top: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.permsServerHead(gtx, f, sp, s, st) })
			case s != nil && i == 1:
				return layout.Inset{Top: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.permsServerState(gtx, f, sp, plan, s, st) })
			}
			e := &v.elems[i-head]
			return layout.Inset{Top: e.top}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.permsElem(gtx, f, sp, v, s, e, focused && p.cursor == i-head)
			})
		})
	})
}

func (u *UI) permsServerHead(gtx layout.Context, f *spaceMCPForm, sp core.Space, s *permServer, st mcpStatus) layout.Dimensions {
	x := s.use
	where := s.host
	switch {
	case s.connector:
		where = "a claude.ai connector"
	case !x.Remote():
		where = "stdio · " + x.CommandLine()
	}
	from := ""
	switch x.Source {
	case mcp.FromProject:
		from = "the repository's .mcp.json"
	case mcp.FromUser:
		from = "your Claude config"
	case mcp.FromLocal:
		from = "your Claude config for this folder"
	}
	if s.connector {
		from = ""
	}
	r := f.row(x.Name)
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(u.area("perms-head:"+s.key, u.label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, s.name).Layout)),
				hspace(theme.Pad),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					words := where
					if from != "" {
						words += " · " + from
					}
					l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, words)
					return l.Layout(gtx)
				}),
			)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if s.connector || u.mcpSrc == nil {
				return layout.Dimensions{}
			}
			if !spaceMCPHasItems(x) {
				return layout.Dimensions{}
			}
			r.menu.leftward = true
			return r.menu.layoutLazy(u, gtx, func(gtx layout.Context) layout.Dimensions {
				dims := u.iconButton(gtx, &r.more, "btn:space-mcp-more:"+x.Name, u.icons.more, r.menu.area.Active(), 22)
				if p := &f.perms; p.paneFocused && p.cursor == permCursorHead {
					u.strokes.rrect(gtx, image.Rectangle{Max: dims.Size}, gtx.Dp(theme.Radius), 2, theme.Accent)
					semanticArea(gtx, "perms-cursor:more")
				}
				return dims
			}, func() []menuItem { return u.spaceMCPItems(f, sp, x, r) })
		}),
	)
}

func (u *UI) permsServerState(gtx layout.Context, f *spaceMCPForm, sp core.Space, plan mcp.SpacePlan, s *permServer, st mcpStatus) layout.Dimensions {
	x := s.use
	r := f.row(x.Name)
	id := "space-mcp:" + x.Name
	children := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				if run := st.signIn; run != nil && run.over() {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.signInState(gtx, id+":status", *run) }),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.signInLinks(gtx, u.signInControlsOf("space:"+x.URL), "space-mcp-", x.Name, *run, false)
						}),
					)
				}
				words := st.words
				if words == "Off · new in .mcp.json" {
					words = "New in .mcp.json: no agent uses it until you say so"
				}
				lines := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					l := u.label(theme.FontUIMedium, theme.TextSizeNote, st.ink, words)
					l.MaxLines = 2
					return u.area(id+":status", l.Layout)(gtx)
				})}
				if st.detail != "" {
					lines = append(lines, layout.Rigid(u.noteColour(st.detail, theme.TextDim)))
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
			}),
			hspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				action := st.action
				switch {
				case action == "" && strings.Contains(st.words, "refused the key"):
					label := "Change Key…"
					if r.pasting {
						label = "Hide Key"
					}
					return u.quietLink(gtx, &r.action, "btn:space-mcp-action:"+x.Name, label)
				case action == "" || action == "Review…" && waitsForWord(x):
					return layout.Dimensions{}
				case st.signIn != nil:
					return u.signInMain(gtx, &r.action, u.signInControlsOf("space:"+x.URL), "btn:space-mcp-action:"+x.Name, *st.signIn, signInPill)
				case st.checking:
					return u.smallBusyButton(gtx, &r.action, "btn:space-mcp-action:"+x.Name, action)
				}
				return u.smallButton(gtx, &r.action, "btn:space-mcp-action:"+x.Name, action, false)
			}),
		)
	})}
	if r.pasting {
		children = append(children, vspace(6), layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.spaceMCPKeyField(gtx, x, r) }))
	}
	if st.how != "" && !waitsForWord(x) {
		children = append(children, vspace(4), layout.Rigid(u.area(id+":how", u.noteColour(st.how, theme.TextDim))))
	}
	if waitsForWord(x) {
		sp := sp
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.permsReviewBlock(gtx, f, sp, s, "perms-review:"+s.key)
		}))
	}
	if x.Route == mcp.ThroughBento && x.Remote() && !s.local {
		children = append(children, vspace(4), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Its "+u.mcpKeptWord(x.URL)+" is kept once for every space that uses "+s.host+": ").Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.link(gtx, &f.perms.signIns, "link:perms-sign-ins:"+x.Name, "Settings › MCP Sign-ins…")
				}),
			)
		}))
	}
	switch {
	case x.Route == mcp.ThroughBento && x.Remote() && len(s.tools) == 0 && st.signIn != nil:
		children = append(children, vspace(6), layout.Rigid(u.area("perms-note:"+s.key+":after-sign-in", u.noteColour("After the sign-in, bento can list its tools.", theme.TextDim))))
	case x.Route == mcp.ThroughBento && x.Remote() && len(s.tools) == 0 && u.mcpSrc != nil:
		children = append(children, vspace(6), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if u.mcpSrc.MCPListing(x.URL) {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(u.loader(theme.TextDim, loaderSmall)),
					hspace(8),
					layout.Rigid(u.area("space-mcp-listing:"+x.Name, u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Listing its tools…").Layout)),
				)
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "bento learns its tools when it lists them.").Layout),
				hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.nowButton(gtx, &r.list, "btn:space-mcp-list-tools:"+x.Name, "List Its Tools")
				}),
			)
		}))
	}
	if st.signIn != nil || x.Route == mcp.ThroughBento && len(s.tools) == 0 && x.Remote() || r.pasting {
		children = append(children, vspace(6), layout.Rigid(u.nowNote))
	}
	if len(s.waits) > 0 {
		sp := sp
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.permsBesideBlocks(gtx, f, sp, s) }))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *UI) permsElem(gtx layout.Context, f *spaceMCPForm, sp core.Space, v *permsView, s *permServer, e *permElem, cursor bool) layout.Dimensions {
	p := &f.perms
	switch e.kind {
	case elemTitle:
		if e.sub == "" {
			return u.area(e.id, u.label(theme.FontUIBold, theme.TextSize, theme.Text, e.text).Layout)(gtx)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(u.area(e.id, u.label(theme.FontUIBold, theme.TextSize, theme.Text, e.text).Layout)),
			layout.Rigid(u.noteColour(e.sub, theme.TextDim)),
		)
	case elemHeading:
		return u.area(e.id, u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, e.text).Layout)(gtx)
	case elemNote:
		ink := theme.TextDim
		if e.amber {
			ink = sbAmber()
		}
		return u.area(e.id, u.noteColour(e.text, ink))(gtx)
	case elemNowNote:
		return u.nowNote(gtx)
	case elemSummary:
		return u.permsSummary(gtx, f, s, e)
	case elemWho:
		return u.permsWho(gtx, f, sp)
	case elemGets:
		return u.permsGets(gtx, f, sp)
	case elemList, elemGrant:
		var dims layout.Dimensions
		if e.kind == elemList {
			dims = u.permsListLine(gtx, f, e)
		} else {
			dims = u.permsGrantRow(gtx, f, e)
		}
		if cursor {
			u.strokes.rrect(gtx, image.Rectangle{Max: dims.Size}, gtx.Dp(theme.Radius), 2, theme.Accent)
		}
		return dims
	}
	w := p.widget(e.id)
	marked := p.land.row == e.id && (p.land.mark.lit || p.land.mark.bar)
	selected := p.touched == e.id
	indent := unit.Dp(0)
	if e.kind == elemTool {
		indent = theme.Indent
	}
	font, ink := theme.FontUIMedium, theme.Text
	if e.kind == elemTool {
		font = theme.FontMono
	}
	below := e.state.on == -1 && len(e.state.notes) > 0
	for _, n := range e.state.notes {
		if n.act != actNone || len(n.text) > 34 {
			below = true
		}
	}
	m := op.Record(gtx.Ops)
	dims := w.row.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.area(e.id, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 3, Bottom: 3, Left: indent}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				line := layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(230))
						l := u.label(font, theme.TextSizeNote, ink, e.text)
						return l.Layout(gtx)
					}),
					hspace(theme.PadSmall),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						if below {
							return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 0)}
						}
						return u.permsNotes(gtx, w, e)
					}),
					hspace(theme.PadSmall),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.permControl(gtx, f, sp, w, e)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Dp(76)
						if !e.state.tagged {
							return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
						}
						return layout.E.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.sourceTag(gtx, "perms-tag:"+e.id, e.state.tag)
						})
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
				return layout.Dimensions{Size: image.Pt(line.Size.X, line.Size.Y+notes.Size.Y), Baseline: line.Baseline}
			})
		})(gtx)
	})
	call := m.Stop()
	switch {
	case marked:
		a := u.ageLit(gtx, &p.land.mark, true, cardLiveMode(u))
		if p.land.mark.lit {
			paintLit(gtx, dims.Size.X, dims.Size.Y, a)
			semanticArea(gtx, "perms-landed:"+e.id)
		}
		if p.land.mark.bar {
			paintLiveBar(gtx, dims.Size.Y)
			semanticArea(gtx, "perms-landed:"+e.id)
		}
	case selected:
		fillRoundRectAt(gtx, image.Rectangle{Max: dims.Size}, theme.SelectedInactive, gtx.Dp(theme.Radius))
	case u.held(&w.row, e.id) || w.row.Hovered():
		fillRoundRectAt(gtx, image.Rectangle{Max: dims.Size}, theme.Hover, gtx.Dp(theme.Radius))
	}
	call.Add(gtx.Ops)
	if cursor {
		u.strokes.rrect(gtx, image.Rectangle{Max: dims.Size}, gtx.Dp(theme.Radius), 2, theme.Accent)
	}
	return dims
}

func (u *UI) permsNotes(gtx layout.Context, w *permRowW, e *permElem) layout.Dimensions {
	notes := e.state.notes
	children := make([]layout.FlexChild, 0, 2*len(notes)+2)
	if e.state.on == -1 {
		children = append(children, layout.Rigid(u.area("perms-mixed:"+e.id, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "mixed").Layout)))
	}
	for i, n := range notes {
		if len(children) > 0 {
			children = append(children, layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, " · ").Layout))
		}
		ink := theme.TextDim
		if n.amber {
			ink = sbAmber()
		}
		text := n.text
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontUI, theme.TextSizeSmall, ink, text)
			return u.area("perms-note:"+e.id+":"+itoa(i), l.Layout)(gtx)
		}))
		if n.act != actNone {
			act := n.act
			children = append(children, layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, " · ").Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.quietLink(gtx, &w.act, "btn:perms-"+permActIDs[act]+":"+e.id, permActWords[act])
				}))
		}
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, children...)
}

var permActIDs = map[permAct]string{actRemove: "remove", actOpenFile: "open-file"}

func (u *UI) permControl(gtx layout.Context, f *spaceMCPForm, sp core.Space, w *permRowW, e *permElem) layout.Dimensions {
	return u.permSegs(gtx, w, e.state.on, func(i int) string { return u.permSegWords(f, sp, e, i) })
}

func (u *UI) permSegs(gtx layout.Context, w *permRowW, on int, words func(int) string) layout.Dimensions {
	state := w.stateIDs[3]
	if on >= 0 {
		state = w.stateIDs[on]
	}
	return labelledBox(state, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.permSeg(gtx, w, on, 0, words) }),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.permSeg(gtx, w, on, 1, words) }),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.permSeg(gtx, w, on, 2, words) }),
		)
	})(gtx)
}

func (u *UI) permSeg(gtx layout.Context, w *permRowW, on, i int, words func(int) string) layout.Dimensions {
	c := &w.seg[i]
	id := w.segIDs[i]
	lit := on == i
	dims := u.hoverArea(gtx, &w.tip[i], func(gtx layout.Context) layout.Dimensions {
		return c.Layout(gtx, labelledBox(id, func(gtx layout.Context) layout.Dimensions {
			return layout.Background{}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					size := gtx.Constraints.Min
					switch held, over := u.held(c, id), c.Hovered(); {
					case lit:
						fillRoundRect(gtx, size, theme.Accent, gtx.Dp(3))
					case held || over:
						fillRoundRect(gtx, size, stateFill(theme.Hover, theme.Hover, theme.Pressed, held, over), gtx.Dp(3))
					default:
						u.strokeRoundRect(gtx, size, theme.BorderLight, gtx.Dp(3))
					}
					return layout.Dimensions{Size: size}
				},
				func(gtx layout.Context) layout.Dimensions {
					ink, font := theme.TextDim, theme.FontUI
					if lit {
						ink, font = theme.Bg, theme.FontUIBold
					}
					return layout.Inset{Left: 9, Right: 9, Top: 3, Bottom: 3}.Layout(gtx, u.label(font, theme.TextSizeSmall, ink, permSegWords[i]).Layout)
				},
			)
		}))
	})
	if w.tip[i].showing(gtx.Now) && words != nil {
		u.tooltipBox(gtx, "tooltip:"+id, dims.Size, tipAbove, 320, u.label(theme.FontUI, theme.TextSizeSmall, theme.Text, words(i)).Layout)
	}
	return dims
}

func (u *UI) permSegWords(f *spaceMCPForm, sp core.Space, e *permElem, i int) string {
	ps := core.PermSubject{Rule: permRules[i], Space: sp.Name, Kept: core.KeptMine}
	if f.perms.chosen != permChosenAll {
		ps.Server = f.perms.chosen
	}
	switch e.kind {
	case elemTool:
		ps.Tool = e.text
	case elemGroup, elemDefault:
		ps.Group = core.MCPGroups[e.group]
	case elemAll:
		w := core.PermissionWords(core.PermSubject{Rule: permRules[i], Space: sp.Name, Server: ps.Server, Group: core.GroupNotMarked, Kept: core.KeptMine})
		return "Every tool of " + core.MCPServerWords(ps.Server) + ": " + w.Who + " " + strings.Replace(w.What, core.GroupNotMarked.Label(), "", 1) + ", " + w.Until + "."
	}
	w := core.PermissionWords(ps)
	return w.Line() + " " + capitalise(w.Not) + "."
}

func (u *UI) permsSummary(gtx layout.Context, f *spaceMCPForm, s *permServer, e *permElem) layout.Dimensions {
	p := &f.perms
	count := u.area(e.id, u.label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, e.text).Layout)
	if s == nil || len(s.tools) < permFilterFrom {
		return count(gtx)
	}
	chips := make([]layout.FlexChild, 0, 2*int(permChips))
	for c := range permChips {
		label, tip := s.chipLabels[c], s.chipTips[c]
		chips = append(chips, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.textTip(gtx, "perms-chip:"+permChipIDs[c], tip, func(gtx layout.Context) layout.Dimensions {
				return u.chip(gtx, &p.chips[c], "perms-chip:"+permChipIDs[c], label, p.chip == c)
			})
		}), hspace(4))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, count),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = min(gtx.Dp(200), gtx.Constraints.Max.X)
					gtx.Constraints.Max.X = gtx.Constraints.Min.X
					return u.githubField(gtx, "field:perms-filter", &p.filter, "Filter "+plural(len(s.tools), "tool", "tools")+"…")
				}),
			)
		}),
		vspace(6),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, chips...)
		}),
	)
}

func (u *UI) permsSentenceLine(gtx layout.Context, f *spaceMCPForm, sp core.Space, v *permsView) layout.Dimensions {
	p := &f.perms
	title, body := u.permsSentence(f, sp, v)
	if title == "" {
		body = "Choose a row, or one of its Off, Asks and Runs, to read here what it allows, where it is saved and who set it."
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			fillRectAt(gtx, image.Rect(0, 0, gtx.Constraints.Max.X, gtx.Dp(1)), theme.BorderLight)
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, gtx.Dp(1))}
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 14, Right: 14, Top: 8, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				children := []layout.FlexChild{}
				if title != "" {
					children = append(children, layout.Rigid(u.area("perms-sentence:title", u.label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, title).Layout)), vspace(2))
				}
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					l := u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, body)
					l.MaxLines = 4
					return u.area("perms-sentence", l.Layout)(gtx)
				}))
				_ = p
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
			})
		}),
	)
}

func (u *UI) permsSentence(f *spaceMCPForm, sp core.Space, v *permsView) (string, string) {
	p := &f.perms
	c := &p.sentence
	if p.touched == "" {
		return "", ""
	}
	if c.id == p.touched && c.gen == v.gen {
		return c.title, c.body
	}
	c.id, c.gen, c.title, c.body = p.touched, v.gen, "", ""
	i := slices.IndexFunc(v.elems, func(e permElem) bool { return e.id == p.touched })
	if i < 0 {
		return "", ""
	}
	e := v.elems[i]
	st := e.state
	ps := core.PermSubject{Rule: st.p.Rule, Space: sp.Name, Kept: st.p.By.Kept, Note: st.p.Note}
	if p.chosen != permChosenAll {
		ps.Server = p.chosen
	}
	name := e.text
	switch e.kind {
	case elemTool:
		ps.Tool = e.text
	case elemGroup, elemDefault:
		ps.Group = core.MCPGroups[e.group]
		name = core.MCPGroups[e.group].Label()
		if p.chosen != permChosenAll {
			name = core.MCPServerWords(p.chosen) + " · " + name
		}
	case elemAll:
		ps.Group = ""
	default:
		return "", ""
	}
	if e.kind == elemTool {
		name = core.MCPServerWords(p.chosen) + " · " + e.text
	}
	if st.on < 0 {
		c.title = name + " · mixed"
		c.body = "Its tools differ: the rows under it say each. A click on its Off, Asks or Runs sets every one of them."
		return c.title, c.body
	}
	c.title = name + " · " + st.p.Rule.Word()
	if e.kind == elemAll {
		c.body = "Every tool of " + core.MCPServerWords(p.chosen) + " " + strings.ToLower(st.p.Rule.Word()) + " for every agent in " + sp.Name + ". " + st.p.Why + "."
		return c.title, c.body
	}
	w := core.PermissionWords(ps)
	if st.p.Level == core.LevelDefault || st.p.Counted || st.p.By.Problem != "" {
		w.SetBy = ""
	}
	if staged := slices.ContainsFunc(f.edits, func(x core.MCPToolRule) bool {
		return x.Server == ps.Server && x.Tool == ps.Tool && (ps.Tool != "" || x.Group == ps.Group)
	}); staged {
		w.SetBy = "you, now: saved into " + st.p.By.Kept.File() + " with OK"
	}
	body := w.String()
	if st.p.Level == core.LevelDefault || st.p.Counted || st.p.By.Problem != "" || st.p.Level == core.LevelEverywhere {
		body += " " + sentenceStart(st.p.Why) + "."
	}
	c.body = body
	return c.title, c.body
}

func (u *UI) permsClicks(gtx layout.Context, d *dialogState, f *spaceMCPForm, sp core.Space, plan mcp.SpacePlan, v *permsView, statuses []mcpStatus) {
	p := &f.perms
	defer func(chosen string, edited int, touched string) {
		if p.chosen != chosen || f.edited != edited || p.touched != touched {
			u.wakeAt(gtx.Now)
		}
	}(p.chosen, f.edited, p.touched)
	for key, c := range p.servers {
		if _, pressed := u.pressedNow(gtx, c); pressed || c.Clicked(gtx) {
			p.choose(key)
		}
	}
	for c := range permChips {
		if p.chips[c].Clicked(gtx) {
			p.chip = c
		}
	}
	for {
		if _, ok := p.filter.Update(gtx); !ok {
			break
		}
	}
	if p.who.Update(gtx) {
		f.staged.Through = ""
		if p.who.Value == string(core.ThroughAgent) {
			f.staged.Through = core.ThroughAgent
		}
	}
	project := d.saveFor.project
	for i := range v.elems {
		e := &v.elems[i]
		w := p.widgets[e.id]
		if w == nil {
			continue
		}
		switch e.kind {
		case elemList:
			if w.row.Clicked(gtx) {
				p.choose(e.server)
			}
			continue
		case elemGrant:
			if w.act.Clicked(gtx) {
				u.sink.Push(core.RevokeGrant{Grant: e.grant.Ref, At: time.Now()})
			}
			continue
		}
		if _, pressed := u.pressedNow(gtx, &w.row); pressed {
			p.touched, p.cursor = e.id, i
		}
		w.row.Clicked(gtx)
		for k := range w.seg {
			if !w.seg[k].Clicked(gtx) {
				continue
			}
			p.touched, p.cursor = e.id, i
			t := permTarget{server: p.chosen, group: e.group}
			switch e.kind {
			case elemTool:
				t.tool = e.text
			case elemAll:
				t.all = true
			case elemDefault:
				t.defaults, t.server = true, ""
			}
			u.permSet(f, sp, project, t, permRules[k])
		}
		if w.act.Clicked(gtx) {
			u.permsAct(f, sp, e)
		}
	}
	for i := range v.servers {
		s := &v.servers[i]
		r := f.rows[s.use.Name]
		if r == nil || s.connector {
			continue
		}
		x, st := s.use, statuses[i]
		if r.list.Clicked(gtx) && u.mcpSrc != nil {
			u.mcpSrc.ListMCPTools(sp.ID, x.Name)
		}
		if r.keep.Clicked(gtx) && strings.TrimSpace(r.key.Text()) != "" && u.mcpSrc != nil {
			u.mcpSrc.PasteMCPKey(x.URL, r.key.Text())
			r.key.SetText("")
			r.pasting = false
		}
		ctl := u.signInControlsOf("space:" + x.URL)
		if r.action.Clicked(gtx) {
			switch {
			case st.action == "" && strings.Contains(st.words, "refused the key"):
				r.pasting = !r.pasting
			default:
				u.mcpRowAct(st, ctl, x.URL, gtx.Now, func() {})
			}
		}
		if st.signIn != nil {
			u.signInExtras(gtx, ctl, *st.signIn)
		}
	}
}

func (u *UI) permsAct(f *spaceMCPForm, sp core.Space, e *permElem) {
	for _, n := range e.state.notes {
		switch n.act {
		case actRemove:
			f.edit(core.MCPToolRule{Server: f.perms.chosen, Tool: e.text})
		case actOpenFile:
			file := core.KeptMine
			if e.state.p.By.Kept == core.KeptProject {
				file = core.KeptProject
			}
			u.openInBento(spaceFilePath(sp, file), ruleLine(sp, f.perms.chosen, e.text, file))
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

func (u *UI) permsKeys(gtx layout.Context, d *dialogState, f *spaceMCPForm, sp core.Space, v *permsView, statuses []mcpStatus) {
	p := &f.perms
	for {
		ev, ok := gtx.Event(key.FocusFilter{Target: &p.listKeys},
			key.Filter{Focus: &p.listKeys, Name: key.NameUpArrow}, key.Filter{Focus: &p.listKeys, Name: key.NameDownArrow})
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		var keys []string
		for _, r := range u.permsLeft(v, statuses) {
			switch r.server {
			case -1:
				keys = append(keys, permChosenAll)
			case -3:
				keys = append(keys, permChosenGitHub)
			case -2:
			default:
				keys = append(keys, v.servers[r.server].key)
			}
		}
		i := slices.Index(keys, p.chosen)
		if e.Name == key.NameUpArrow {
			i--
		} else {
			i++
		}
		if i >= 0 && i < len(keys) {
			p.choose(keys[i])
			u.wakeAt(gtx.Now)
		}
	}
	var menuOf *spaceMCPRow
	if s, ok := v.server(p.chosen); ok && !s.connector && u.mcpSrc != nil && spaceMCPHasItems(s.use) {
		menuOf = f.row(s.use.Name)
	}
	for {
		ev, ok := gtx.Event(key.FocusFilter{Target: &p.paneKeys},
			key.Filter{Focus: &p.paneKeys, Name: key.NameUpArrow}, key.Filter{Focus: &p.paneKeys, Name: key.NameDownArrow},
			key.Filter{Focus: &p.paneKeys, Name: key.NameLeftArrow}, key.Filter{Focus: &p.paneKeys, Name: key.NameRightArrow},
			key.Filter{Focus: &p.paneKeys, Name: key.NameReturn}, key.Filter{Focus: &p.paneKeys, Name: key.NameSpace})
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		controls := func(i int) bool {
			if i < 0 || i >= len(v.elems) {
				return false
			}
			switch v.elems[i].kind {
			case elemAll, elemGroup, elemTool, elemDefault:
				return true
			}
			return false
		}
		stops := func(i int) bool {
			return controls(i) || i >= 0 && i < len(v.elems) && (v.elems[i].kind == elemGrant || v.elems[i].kind == elemList)
		}
		switch e.Name {
		case key.NameUpArrow, key.NameDownArrow:
			step := 1
			if e.Name == key.NameUpArrow {
				step = -1
			}
			from := p.cursor
			if from == permCursorHead {
				if step < 0 {
					continue
				}
				from = -1
			}
			moved := false
			for i := from + step; i >= 0 && i < len(v.elems); i += step {
				if stops(i) {
					p.cursor, p.touched, moved = i, v.elems[i].id, true
					head := 0
					if p.chosen != permChosenAll {
						head = permsHeadRows
					}
					if pos := &p.pane.Position; head+i < pos.First || head+i >= pos.First+pos.Count {
						pos.First, pos.Offset = max(0, head+i-2), 0
					}
					break
				}
			}
			if !moved && step < 0 && menuOf != nil {
				p.cursor = permCursorHead
				p.pane.Position.First, p.pane.Position.Offset = 0, 0
			}
		case key.NameReturn, key.NameSpace:
			switch {
			case p.cursor == permCursorHead && menuOf != nil:
				menuOf.menu.openByKey(gtx, u, &p.paneKeys)
			case stops(p.cursor):
				el := &v.elems[p.cursor]
				switch el.kind {
				case elemGrant:
					u.sink.Push(core.RevokeGrant{Grant: el.grant.Ref, At: time.Now()})
				case elemList:
					p.choose(el.server)
				default:
					u.permsAct(f, sp, el)
				}
			}
		case key.NameLeftArrow, key.NameRightArrow:
			if !controls(p.cursor) {
				continue
			}
			el := v.elems[p.cursor]
			on := el.state.on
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
			t := permTarget{server: p.chosen, group: el.group}
			switch el.kind {
			case elemTool:
				t.tool = el.text
			case elemAll:
				t.all = true
			case elemDefault:
				t.defaults, t.server = true, ""
			}
			u.permSet(f, sp, d.saveFor.project, t, permRules[on])
		}
		u.wakeAt(gtx.Now)
	}
}

const permCursorHead = -2

func (f *spaceMCPForm) permsKeyTargets() []event.Tag {
	out := []event.Tag{&f.perms.listKeys, &f.perms.paneKeys}
	if v := f.perms.view; f.perms.chosen != permChosenAll && f.perms.chosen != permChosenGitHub {
		if s, ok := v.server(f.perms.chosen); ok && len(s.tools) >= permFilterFrom {
			out = append(out, &f.perms.filter)
		}
	}
	return out
}

func (u *UI) permsGitHubPane(gtx layout.Context, d *dialogState, sp core.Space) layout.Dimensions {
	f := &d.github
	if f.cells == nil {
		f.load(sp)
	}
	u.spaceGitHubClicks(gtx, f, sp)
	b := u.newRows(pageGitHub)
	u.spaceGitHubReadRows(b, f, sp)
	p := &d.mcp.perms
	marked := -1
	if l := &p.land; l.row != "" && (l.mark.lit || l.mark.bar) {
		for _, e := range b.entries {
			if e.id == l.row {
				marked = e.row
			}
		}
	}
	pane := func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 14, Right: 4, Top: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.materialList(gtx, &p.pane, len(b.rows), func(gtx layout.Context, i int) layout.Dimensions {
				r := b.rows[i]
				return layout.Inset{Top: r.top, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					if i != marked {
						return r.w(gtx)
					}
					m := op.Record(gtx.Ops)
					dims := r.w(gtx)
					call := m.Stop()
					a := u.ageLit(gtx, &p.land.mark, true, cardLiveMode(u))
					if p.land.mark.lit {
						paintLit(gtx, dims.Size.X, dims.Size.Y, a)
					}
					if p.land.mark.bar {
						paintLiveBar(gtx, dims.Size.Y)
					}
					semanticArea(gtx, "perms-landed:"+p.land.row)
					call.Add(gtx.Ops)
					return dims
				})
			})
		})
	}
	return u.area("perms-pane:github", pane)(gtx)
}

func (u *UI) githubRowFor(f *spaceMCPForm, repo string) string {
	sp, _ := u.state.Space(f.loaded)
	for _, r := range sp.GitHub {
		if r.Matches(repo) {
			return r.Repo
		}
	}
	return core.EveryOtherRepo
}

const (
	permsFoot        = "Tools hold from each agent's next call."
	permsProjectFoot = "space.yml changes for everyone: commit it to share; Only me keeps it to you."
)

func (u *UI) permsForProject(d *dialogState) bool {
	sp, ok := u.state.Space(d.target)
	return ok && d.saveFor.project && len(d.mcp.commands(u.state, sp, true)) > 0
}

func (u *UI) textEditor(ed *widget.Editor, hint string) material.EditorStyle {
	es := material.Editor(u.th.Theme, ed, hint)
	es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontUI, theme.TextSizeNote, theme.Text, theme.TextFaint, theme.TextSelection
	return es
}

func permChipTip(c permChip, n int) string {
	return plural(n, permChipSays[c][0], permChipSays[c][1])
}
