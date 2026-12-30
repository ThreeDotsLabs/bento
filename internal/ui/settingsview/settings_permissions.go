package settingsview

import (
	"image"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type permsSettings struct {
	seeded               bool
	edits                []core.MCPToolRule
	rows                 map[string]*uiview.PermRowW
	revoke               map[string]*widget.Clickable
	open                 map[core.ID]*widget.Clickable
	adding               bool
	add, addOK           widget.Clickable
	addServer, addTool   string
	addRule              core.MCPRule
	serverMenu, toolMenu menus.Menu
	addW                 uiview.PermRowW
}

func (s *permsSettings) seed() {
	if s.seeded {
		return
	}
	*s = permsSettings{seeded: true, rows: map[string]*uiview.PermRowW{}, revoke: map[string]*widget.Clickable{}, open: map[core.ID]*widget.Clickable{}, addRule: core.MCPRuleRuns}
	for i, id := range uiview.PermSegIDs {
		s.addW.SegIDs[i] = "perms-rule:settings-add:" + id
		s.addW.StateIDs[i] = "perms-state:settings-add:" + id
	}
	s.addW.StateIDs[3] = "perms-state:settings-add:mixed"
	for _, m := range []*menus.Menu{&s.serverMenu, &s.toolMenu} {
		m.Corner = lookFieldRadius
		m.Area.Activation = pointer.ButtonPrimary
		m.Area.AbsolutePosition = true
	}
}

func (s *permsSettings) restore(was, now []core.MCPToolRule) {
	s.seed()
	s.edits = nil
	at := map[string]core.MCPToolRule{}
	for _, r := range now {
		at[placeKey(r)] = r
	}
	listed := map[string]bool{}
	for _, r := range was {
		listed[placeKey(r)] = true
		if n, ok := at[placeKey(r)]; !ok || n.Rule != r.Rule {
			s.edits = append(s.edits, r)
		}
	}
	for _, r := range now {
		if !listed[placeKey(r)] {
			r.Rule = core.MCPRuleMark
			s.edits = append(s.edits, r)
		}
	}
}

type everywhereRow struct {
	rule  core.MCPToolRule
	id    string
	saved core.MCPToolRule
}

func placeKey(r core.MCPToolRule) string {
	if r.Tool != "" {
		return r.Server + ":" + r.Tool
	}
	return r.Server + ":group:" + string(r.Group)
}

func (s *permsSettings) everywhereRows(st *core.State) []everywhereRow {
	var out []everywhereRow
	seen := map[string]bool{}
	for _, r := range st.Settings.Permissions.Tools {
		k := placeKey(r)
		seen[k] = true
		row := everywhereRow{rule: r, saved: r, id: "settings:perm-rule:" + k}
		if i := slices.IndexFunc(s.edits, func(e core.MCPToolRule) bool { return placeKey(e) == k }); i >= 0 {
			row.rule.Rule = s.edits[i].Rule
		}
		out = append(out, row)
	}
	for _, e := range s.edits {
		if k := placeKey(e); !seen[k] && e.Rule != core.MCPRuleMark {
			out = append(out, everywhereRow{rule: e, saved: core.MCPToolRule{Server: e.Server, Tool: e.Tool, Group: e.Group}, id: "settings:perm-rule:" + k})
		}
	}
	slices.SortFunc(out, func(a, b everywhereRow) int { return strings.Compare(a.id, b.id) })
	return out
}

func (s *permsSettings) edit(r core.MCPToolRule) {
	r = core.MCPToolRule{Server: r.Server, Tool: r.Tool, Group: r.Group, Rule: r.Rule}
	s.edits = slices.DeleteFunc(s.edits, func(e core.MCPToolRule) bool { return placeKey(e) == placeKey(r) })
	s.edits = append(s.edits, r)
}

func (s *permsSettings) commands(st *core.State) []core.Command {
	if !s.seeded {
		return nil
	}
	var rules []core.MCPToolRule
	for _, e := range s.edits {
		saved := core.MCPRuleMark
		for _, r := range st.Settings.Permissions.Tools {
			if placeKey(r) == placeKey(e) {
				saved = r.Rule
			}
		}
		if saved != e.Rule {
			rules = append(rules, e)
		}
	}
	if len(rules) == 0 {
		return nil
	}
	slices.SortFunc(rules, func(a, b core.MCPToolRule) int { return strings.Compare(placeKey(a), placeKey(b)) })
	return []core.Command{core.SetEverywhereRules{Rules: rules, At: time.Now()}}
}

func (u *SettingsView) knownServers() (names []string, uses map[string]struct {
	space core.ID
	use   mcp.Use
}) {
	uses = map[string]struct {
		space core.ID
		use   mcp.Use
	}{}
	for _, sp := range u.State().Spaces {
		plan, ok := u.McpPlan(sp.ID)
		if !ok {
			continue
		}
		list, connectors, _ := u.permsServers(sp, plan)
		for _, c := range connectors {
			list = append(list, mcp.Use{Server: mcp.Server{Name: c, Source: mcp.FromUser}})
		}
		for _, x := range list {
			k := mcp.RuleName(x)
			if _, ok := uses[k]; !ok {
				uses[k] = struct {
					space core.ID
					use   mcp.Use
				}{sp.ID, x}
				names = append(names, k)
			}
		}
	}
	slices.Sort(names)
	return names, uses
}

func (u *SettingsView) toolMark(server, tool string) core.MCPMark {
	if u.McpSrc == nil {
		return core.MarkUnknown
	}
	_, uses := u.knownServers()
	k, ok := uses[server]
	if !ok {
		return core.MarkUnknown
	}
	for _, r := range u.McpSrc.MCPToolRows(k.space, k.use) {
		if r.Tool.Name == tool {
			return r.Call.Mark
		}
	}
	return core.MarkUnknown
}

func (u *SettingsView) everywhereWarning(r core.MCPToolRule) string {
	if r.Rule != core.MCPRuleRuns {
		return ""
	}
	server := core.MCPServerWords(r.Server)
	if r.Tool == "" {
		if r.Group == core.GroupReadOnly {
			return ""
		}
		return "Every agent in every space calls " + r.Place() + " without asking: they may write, and no prompt asks first."
	}
	switch u.toolMark(r.Server, r.Tool) {
	case core.MarkReadOnly:
		return ""
	case core.MarkUnknown:
		for _, n := range u.State().MCP.Notes {
			if n.SpaceID == "" && n.Server == r.Server && n.Tool == r.Tool && strings.Contains(n.Where, "prompt") {
				return ""
			}
		}
		return "bento doesn't know that " + server + " marks " + r.Tool + " as only reading: every agent in every space calls it without asking."
	}
	return server + " doesn't mark " + r.Tool + " as only reading: every agent in every space calls it without asking, whatever it writes."
}

func (u *SettingsView) OpenSettingsPermissions(c core.OpenPermissions) {
	u.OpenSettingsAt(uiview.PagePermissions)
	j := settingsJump{pending: true, page: uiview.PagePermissions, section: "permissions-everywhere"}
	switch {
	case c.Read != nil:
		j.section, j.entry = "permissions-standing", "settings:perm-read:"+githubGrantKey(*c.Read)
	case c.Server != "":
		place := core.MCPToolRule{Server: c.Server, Tool: c.Tool}
		if slices.ContainsFunc(u.State().Settings.Permissions.Tools, func(r core.MCPToolRule) bool { return placeKey(r) == placeKey(place) }) {
			j.entry = "settings:perm-rule:" + placeKey(place)
		}
	}
	u.Settings.jump = j
}

func (u *SettingsView) permissionsPage(gtx layout.Context) layout.Dimensions {
	s := &u.Settings.perms
	s.seed()
	if u.McpSrc != nil {
		for _, sp := range u.State().Spaces {
			if _, ok := u.McpPlan(sp.ID); !ok {
				u.McpSrc.RefreshMCPSpacePlan(sp.ID)
			}
		}
	}
	for _, r := range s.everywhereRows(u.State()) {
		w := s.rows[r.id]
		if w == nil {
			continue
		}
		for i := range w.Seg {
			if w.Seg[i].Clicked(gtx) {
				r.rule.Rule = permRules[i]
				s.edit(r.rule)
			}
		}
		if w.Act.Clicked(gtx) || s.revokeOf("rule:"+placeKey(r.rule)).Clicked(gtx) {
			r.rule.Rule = core.MCPRuleMark
			s.edit(r.rule)
		}
	}
	for _, g := range u.State().StandingEverywhere() {
		if c := s.revoke[StandingKey(g)]; c != nil && c.Clicked(gtx) {
			u.Sink().Push(core.RevokeGrant{Grant: g.Ref, At: time.Now()})
		}
	}
	for _, r := range u.folderReads() {
		if c := s.revoke[folderReadKey(r)]; c != nil && c.Clicked(gtx) {
			u.Sink().Push(core.RevokeFolderRead{Path: r.Path})
		}
	}
	for _, sp := range u.State().Spaces {
		if c := s.open[sp.ID]; c != nil && c.Clicked(gtx) {
			u.StackDialog(func() { u.OpenSpacePermissions(sp, PermChosenAll) })
			return layout.Dimensions{}
		}
	}
	if s.add.Clicked(gtx) {
		s.adding = !s.adding
	}
	for i := range s.addW.Seg {
		if s.addW.Seg[i].Clicked(gtx) {
			s.addRule = permRules[i]
		}
	}
	if s.addOK.Clicked(gtx) && s.addServer != "" && s.addTool != "" {
		r := core.MCPToolRule{Server: s.addServer, Rule: s.addRule}
		if g, ok := strings.CutPrefix(s.addTool, "group:"); ok {
			r.Group = core.MCPGroup(g)
		} else {
			r.Tool = s.addTool
		}
		s.edit(r)
		s.adding, s.addServer, s.addTool = false, "", ""
	}
	b := u.NewRows(uiview.PagePermissions)
	u.permissionsRows(b)
	return u.LayoutRows(gtx, b)
}

func (u *SettingsView) permissionsRows(b *PageRows) {
	s := &u.Settings.perms
	s.seed()
	b.Group("permissions-legend", "", nil)
	b.OnPage(0, u.LevelLegend("settings:perms-legend", [][2]string{{"Allow", "without asking"}, {"Ask", "a prompt each time"}, {"Off", "never"}}, "A change holds from each agent's next call."))
	add := func(gtx layout.Context) layout.Dimensions {
		label := "Add a Rule…"
		if s.adding {
			label = "Cancel"
		}
		return u.SmallButton(gtx, &s.add, "link:perms-add-everywhere", label, false)
	}
	b.GroupWithLead("permissions-everywhere", "MCP tools", "For every agent in every space. A space's own rule wins over one here.", add)
	b.Entries[len(b.Entries)-1].hint = "Every agent in every space. Rules here hold in every space. A space's own rule for a tool, or for its group on the server, wins over them (its own MCP and permissions page). A prompt's Always Allow Everywhere sets one only for a tool its server marks as only reading, and for a read; here any tool can be set, a write with its warning."
	b.Entry("link:perms-add-everywhere", "Add a rule for every space")
	if s.adding {
		b.InGroup(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 9, Bottom: 9, Left: lookRowPadX, Right: lookRowPadX}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				children := []layout.FlexChild{layout.Rigid(u.everywhereAddRow)}
				if warn := u.everywhereWarning(s.addingRule()); warn != "" {
					children = append(children, kit.Vspace(6), layout.Rigid(u.Area("settings:perm-add:warning", func(gtx layout.Context) layout.Dimensions {
						return u.CautionBefore(gtx, "settings:perm-add", u.NoteColour(warn, theme.TextDim))
					})))
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
			})
		})
	}
	rows := s.everywhereRows(u.State())
	if len(rows) == 0 && !s.adding {
		b.InGroup(u.permsQuiet("settings:perms-none", "No rule yet. Every tool asks as its server marks it."))
	}
	standing := u.State().StandingEverywhere()
	for _, r := range rows {
		w := s.rows[r.id]
		if w == nil {
			w = &uiview.PermRowW{}
			for i, id := range uiview.PermSegIDs {
				w.SegIDs[i] = "perms-rule:" + r.id + ":" + id
				w.StateIDs[i] = "perms-state:" + r.id + ":" + id
			}
			w.StateIDs[3] = "perms-state:" + r.id + ":mixed"
			s.rows[r.id] = w
		}
		var grant *core.Standing
		for i := range standing {
			if x := standing[i].Ref; x.Scope == core.ScopeEverywhere && x.Read == nil && x.Server == r.saved.Server && x.Tool == r.saved.Tool {
				grant = &standing[i]
			}
		}
		b.InGroup(u.everywhereRuleRow(r, w, grant))
		b.found(r.id, r.rule.Place(), "every space "+r.rule.Rule.Level())
	}

	var reads, concierge []core.Standing
	for _, g := range standing {
		switch {
		case g.Ref.Caller == core.CallerConcierge:
			concierge = append(concierge, g)
		case g.Ref.Read != nil:
			reads = append(reads, g)
		}
	}
	if len(reads) > 0 {
		b.GroupWithLead("permissions-standing", "Reads on GitHub", "Every agent in every space, without asking, until you revoke it.", nil)
		for _, g := range reads {
			u.standingRow(b, g)
		}
	}
	if len(concierge) > 0 {
		b.GroupWithLead("permissions-concierge", "The Concierge, without asking", "In every space it works in, until you quit bento.", nil)
		for _, g := range concierge {
			u.standingRow(b, g)
		}
	}
	if folders := u.folderReads(); len(folders) > 0 {
		b.GroupWithLead("permissions-folder-reads", "Folders the Concierge reads", core.FolderReadWhat+". "+core.FolderReadNot, nil)
		for _, r := range folders {
			u.folderReadRow(b, r)
		}
	}
	b.Group("permissions-spaces", "Each space's own", nil)
	for _, sp := range u.State().Spaces {
		c := s.open[sp.ID]
		if c == nil {
			c = &widget.Clickable{}
			s.open[sp.ID] = c
		}
		words := u.spaceToolWords(sp)
		b.InGroup(func(gtx layout.Context) layout.Dimensions {
			return u.spaceLinkRow(gtx, "settings:perms-space:"+sp.Name, "link:perms-space:"+sp.Name, sp.Name, words, "settings:perms-space:"+sp.Name+":words", "", c)
		})
		b.found("link:perms-space:"+sp.Name, core.PermissionsPage(sp.Name), words+". What its agents may call and read, server by server, and its sessions' and tasks' answers.")
	}
}

func (u *SettingsView) permissionsLead() (string, kit.Colour) {
	s := &u.Settings.perms
	s.seed()
	tools, groups, reads, concierge := 0, 0, 0, 0
	for _, r := range s.everywhereRows(u.State()) {
		switch {
		case r.rule.Rule != core.MCPRuleRuns:
		case r.rule.Tool == "":
			groups++
		default:
			tools++
		}
	}
	for _, g := range u.State().StandingEverywhere() {
		switch {
		case g.Ref.Caller == core.CallerConcierge:
			concierge++
		case g.Ref.Read != nil:
			reads++
		}
	}
	var parts []string
	for _, p := range []struct {
		n         int
		one, many string
	}{
		{tools, "tool", "tools"}, {groups, "group of tools", "groups of tools"}, {reads, "GitHub read", "GitHub reads"},
		{concierge, "answer to the Concierge", "answers to the Concierge"}, {len(u.folderReads()), "folder", "folders"},
	} {
		if p.n > 0 {
			parts = append(parts, kit.Plural(p.n, p.one, p.many))
		}
	}
	switch n := len(parts); n {
	case 0:
		return "", theme.TextDim
	case 1:
		return parts[0] + " without asking.", theme.TextDim
	default:
		return strings.Join(parts[:n-1], ", ") + " and " + parts[n-1] + " without asking.", theme.TextDim
	}
}

func (u *SettingsView) permsQuiet(id, text string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 9, Bottom: 9, Left: lookRowPadX, Right: lookRowPadX}.Layout(gtx, u.Area(id, u.NoteColour(text, theme.TextDim)))
	}
}

func (s *permsSettings) addingRule() core.MCPToolRule {
	r := core.MCPToolRule{Server: s.addServer, Rule: s.addRule}
	if g, ok := strings.CutPrefix(s.addTool, "group:"); ok {
		r.Group = core.MCPGroup(g)
	} else {
		r.Tool = s.addTool
	}
	if r.Server == "" || s.addTool == "" {
		return core.MCPToolRule{}
	}
	return r
}

func (u *SettingsView) everywhereState(r core.MCPToolRule) (string, kit.Colour) {
	if r.Rule != core.MCPRuleRuns {
		return "", StateFine()
	}
	mark := u.toolMark(r.Server, r.Tool)
	if r.Tool == "" {
		mark = core.MarkNone
		if r.Group == core.GroupReadOnly {
			mark = core.MarkReadOnly
		}
	}
	switch {
	case mark == core.MarkReadOnly || u.everywhereWarning(r) == "":
		return "Reads", StateFine()
	case mark == core.MarkUnknown:
		return "May write", StateWaits()
	}
	return "Can write", StateWaits()
}

func (u *SettingsView) everywhereRuleRow(r everywhereRow, w *uiview.PermRowW, grant *core.Standing) layout.Widget {
	s := &u.Settings.perms
	var note *core.RuleNote
	for i := range u.State().MCP.Notes {
		n := &u.State().MCP.Notes[i]
		if n.SpaceID == "" && n.Server == r.saved.Server && n.Tool == r.saved.Tool && (r.saved.Tool != "" || n.Group == r.saved.Group) {
			note = n
		}
	}
	head := "A rule of yours, for every space"
	switch {
	case r.rule.Rule != r.saved.Rule:
		head = "Changed, not saved yet"
	case note != nil:
		head = "Set by you, " + note.Where + ", " + note.At.Format("2 Jan")
	}
	ps := core.PermSubject{Rule: r.rule.Rule, Server: r.rule.Server, Tool: r.rule.Tool, Group: r.rule.Group, Kept: core.KeptSettings}
	track := func(gtx layout.Context) layout.Dimensions {
		return u.permSegs(gtx, w, segOf(r.rule.Rule), func(i int) string {
			ps.Rule = permRules[i]
			pw := core.PermissionWords(ps)
			return pw.Line() + " " + uiview.Capitalise(pw.Not) + "."
		})
	}
	mark := func(gtx layout.Context) layout.Dimensions {
		return u.sourceWord(gtx, "word:"+r.id, "perms-tag:"+r.id+":you", "", func() []menus.MenuItem {
			rule := r.rule
			return []menus.MenuItem{
				menuHead("perms-word-head:"+r.id, head),
				{Id: "btn:perms-remove:" + r.id, Label: "Remove Rule", Line: "back to " + core.MCPServerWords(r.rule.Server) + "'s mark", Action: func() {
					rule.Rule = core.MCPRuleMark
					s.edit(rule)
				}},
			}
		})
	}
	revoke := func(gtx layout.Context) layout.Dimensions {
		k := "rule:" + placeKey(r.rule)
		if grant != nil {
			k = StandingKey(*grant)
		}
		if r.rule.Rule == core.MCPRuleRuns {
			return u.RevokeButton(gtx, s.revokeOf(k), "btn:perms-revoke:"+k)
		}
		m := op.Record(gtx.Ops)
		d := u.ButtonLabel(kit.ButtonSmall, kit.RevokeWord)(theme.Text)(gtx.Disabled())
		m.Stop()
		in := kit.ButtonInset(kit.ButtonSmall)
		return layout.Dimensions{Size: image.Pt(d.Size.X+gtx.Dp(in.Left)+gtx.Dp(in.Right), d.Size.Y)}
	}
	server := core.MCPServerWords(r.rule.Server)
	t := Thing{ID: r.id, Tile: u.Monogram(server), Name: r.rule.Tool, Beside: server, Actions: controls(mark, track, revoke)}
	if r.rule.Tool == "" {
		t.Name = r.rule.Place()
	}
	if note != nil && r.rule.Rule == r.saved.Rule {
		t.Beside += ", set by you " + note.Where + " on " + note.At.Format("2 Jan")
	}
	t.State, t.Ink = u.everywhereState(r.rule)
	t.Caution = r.rule.Rule == core.MCPRuleRuns
	if warn := u.everywhereWarning(r.rule); warn != "" {
		t.LineW = u.Area(r.id+":warning", u.NoteColour(warn, theme.TextDim))
	}
	return u.Area(r.id, func(gtx layout.Context) layout.Dimensions { return u.ThingView(gtx, t) })
}

func (s *permsSettings) revokeOf(k string) *widget.Clickable {
	c := s.revoke[k]
	if c == nil {
		c = &widget.Clickable{}
		s.revoke[k] = c
	}
	return c
}

func (u *SettingsView) everywhereAddRow(gtx layout.Context) layout.Dimensions {
	s := &u.Settings.perms
	names, uses := u.knownServers()
	serverLabel := kit.CmpOr(s.addServer, "Server")
	toolLabel := "Tool"
	switch g, ok := strings.CutPrefix(s.addTool, "group:"); {
	case ok:
		toolLabel = core.MCPGroup(g).Label()
	case s.addTool != "":
		toolLabel = s.addTool
	}
	return u.Area("settings:perm-add", func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return s.serverMenu.LayoutLazy(u.MenusOf(), gtx, u.addRulePopUp("btn:perms-add-server", core.MCPServerWords(serverLabel)), func() []menus.MenuItem { return u.everywhereServerItems(names) })
			}),
			kit.Hspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if s.addServer == "" {
					return u.DisabledButton(gtx, "btn:perms-add-tool", toolLabel, "Choose a server first: its tools are listed here")
				}
				return s.toolMenu.LayoutLazy(u.MenusOf(), gtx, u.addRulePopUp("btn:perms-add-tool", toolLabel), func() []menus.MenuItem { return u.everywhereToolItems(uses[s.addServer].space, uses[s.addServer].use) })
			}),
			kit.Hspace(theme.Pad),
			layout.Flexed(1, layout.Spacer{}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.permSegs(gtx, &s.addW, segOf(s.addRule), nil)
			}),
			kit.Hspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if s.addServer == "" || s.addTool == "" {
					why := "Choose a tool first"
					if s.addServer == "" {
						why = "Choose a server and a tool first"
					}
					return u.DisabledButton(gtx, "btn:perms-add", "Add", why)
				}
				return u.Button(gtx, &s.addOK, "btn:perms-add", "Add", false)
			}),
		)
	})(gtx)
}

func (u *SettingsView) addRulePopUp(id, words string) layout.Widget {
	return u.Area(id, func(gtx layout.Context) layout.Dimensions {
		w := min(gtx.Constraints.Max.X, gtx.Dp(180))
		gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
		return u.widePopUpFace(gtx, theme.BorderLight, words)
	})
}

func (u *SettingsView) everywhereServerItems(names []string) []menus.MenuItem {
	s := &u.Settings.perms
	out := make([]menus.MenuItem, 0, len(names))
	for _, n := range names {
		out = append(out, menus.MenuItem{Id: "perms-add-server:" + n, Label: core.MCPServerWords(n), Radio: true, Ticked: s.addServer == n, TickSlot: true,
			Action: func() { s.addServer, s.addTool = n, "" }})
	}
	if len(out) == 0 {
		out = append(out, menus.MenuItem{Id: "perms-add-server:none", Label: "No server known yet: a space lists its servers", Disabled: true})
	}
	return out
}

func (u *SettingsView) everywhereToolItems(space core.ID, x mcp.Use) []menus.MenuItem {
	s := &u.Settings.perms
	var out []menus.MenuItem
	for _, g := range core.MCPGroups {
		out = append(out, menus.MenuItem{Id: "perms-add-tool:group:" + string(g), Label: g.Label(), Radio: true, Ticked: s.addTool == "group:"+string(g), TickSlot: true,
			Action: func() { s.addTool = "group:" + string(g) }})
	}
	if u.McpSrc != nil {
		out = append(out, menus.Separator())
		for _, r := range u.McpSrc.MCPToolRows(space, x) {
			name := r.Tool.Name
			out = append(out, menus.MenuItem{Id: "perms-add-tool:" + name, Label: name, Radio: true, Ticked: s.addTool == name, TickSlot: true, Action: func() { s.addTool = name }})
		}
	}
	return out
}

func (u *SettingsView) standingRow(b *PageRows, g core.Standing) {
	s := &u.Settings.perms
	k := StandingKey(g)
	says, line := GrantWords(g, false)
	t := Thing{ID: "settings:perm-standing:" + k, Tile: u.IconMark("robot"), Name: strings.TrimSuffix(says, " without asking"), Line: uiview.Sentence(g.Words.SetBy),
		Caution: GrantWider(g),
		Actions: func(gtx layout.Context) layout.Dimensions {
			return u.RevokeButton(gtx, s.revokeOf(k), "btn:perms-revoke:"+k)
		}}
	if g.Ref.Read != nil {
		t.ID, t.Tile = "settings:perm-read:"+githubGrantKey(*g.Ref.Read), u.IconMark("github-logo")
	}
	for _, x := range askKinds {
		if g.Ref.Kind != "" && x.kind == g.Ref.Kind {
			t.Name, t.Tile = x.says, u.IconMark(x.icon)
		}
	}
	b.InGroup(u.Area(t.ID, func(gtx layout.Context) layout.Dimensions { return u.ThingView(gtx, t) }))
	b.found(t.ID, says, line)
}

func (u *SettingsView) folderReads() []core.FolderRead {
	return u.State().FolderReadsStanding(func(p string) string { return uiview.ExpandHomeUI(u.Home(), p) })
}

func folderReadKey(r core.FolderRead) string { return "folder:" + r.Path }

func (u *SettingsView) folderReadRow(b *PageRows, r core.FolderRead) {
	s := &u.Settings.perms
	k := folderReadKey(r)
	shown := kit.CmpOr(r.Shown, r.Path)
	id := "settings:perm-folder-read:" + r.Path
	t := Thing{ID: id, Tile: u.IconMark("folder"), Name: shown,
		Line:    "Until " + core.FolderReadUntil(shown, filepath.Base(r.Path)) + ". With the folders inside it, but not through a symlink that points outside.",
		Caution: true,
		Actions: func(gtx layout.Context) layout.Dimensions {
			return u.RevokeButton(gtx, s.revokeOf(k), "btn:perms-revoke:"+k)
		}}
	b.InGroup(u.Area(id, func(gtx layout.Context) layout.Dimensions { return u.ThingView(gtx, t) }))
	b.found(id, "The Concierge ("+u.State().ConciergeKind().Display()+") reads "+shown, core.FolderReadWhat+". "+t.Line+" "+core.FolderReadNot)
}
