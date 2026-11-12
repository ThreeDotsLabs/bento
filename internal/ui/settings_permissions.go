package ui

import (
	"slices"
	"strings"
	"time"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type permsSettings struct {
	seeded               bool
	edits                []core.MCPToolRule
	rows                 map[string]*permRowW
	revoke               map[string]*widget.Clickable
	open                 map[core.ID]*widget.Clickable
	adding               bool
	add, addOK           widget.Clickable
	addServer, addTool   string
	addRule              core.MCPRule
	serverMenu, toolMenu menu
	serverBtn, toolBtn   widget.Clickable
	addW                 permRowW
}

func (s *permsSettings) seed() {
	if s.seeded {
		return
	}
	*s = permsSettings{seeded: true, rows: map[string]*permRowW{}, revoke: map[string]*widget.Clickable{}, open: map[core.ID]*widget.Clickable{}, addRule: core.MCPRuleRuns}
	for i, id := range permSegIDs {
		s.addW.segIDs[i] = "perms-rule:settings-add:" + id
		s.addW.stateIDs[i] = "perms-state:settings-add:" + id
	}
	s.addW.stateIDs[3] = "perms-state:settings-add:mixed"
	for _, m := range []*menu{&s.serverMenu, &s.toolMenu} {
		m.area.Activation = pointer.ButtonPrimary
		m.area.AbsolutePosition = true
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

func (u *UI) knownServers() (names []string, uses map[string]struct {
	space core.ID
	use   mcp.Use
}) {
	uses = map[string]struct {
		space core.ID
		use   mcp.Use
	}{}
	for _, sp := range u.state.Spaces {
		plan, ok := u.mcpPlan(sp.ID)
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

func (u *UI) toolMark(server, tool string) core.MCPMark {
	if u.mcpSrc == nil {
		return core.MarkUnknown
	}
	_, uses := u.knownServers()
	k, ok := uses[server]
	if !ok {
		return core.MarkUnknown
	}
	for _, r := range u.mcpSrc.MCPToolRows(k.space, k.use) {
		if r.Tool.Name == tool {
			return r.Call.Mark
		}
	}
	return core.MarkUnknown
}

func (u *UI) everywhereWarning(r core.MCPToolRule) string {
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
		for _, n := range u.state.MCP.Notes {
			if n.SpaceID == "" && n.Server == r.Server && n.Tool == r.Tool && strings.Contains(n.Where, "prompt") {
				return ""
			}
		}
		return "bento doesn't know that " + server + " marks " + r.Tool + " as only reading: every agent in every space calls it without asking."
	}
	return server + " doesn't mark " + r.Tool + " as only reading: every agent in every space calls it without asking, whatever it writes."
}

func (u *UI) openSettingsPermissions(c core.OpenPermissions) {
	u.openSettingsAt(pagePermissions)
	j := settingsJump{pending: true, page: pagePermissions, section: "permissions-everywhere"}
	switch {
	case c.Read != nil:
		j.section, j.entry = "permissions-standing", "settings:perm-read:"+githubGrantKey(*c.Read)
	case c.Server != "":
		place := core.MCPToolRule{Server: c.Server, Tool: c.Tool}
		if slices.ContainsFunc(u.state.Settings.Permissions.Tools, func(r core.MCPToolRule) bool { return placeKey(r) == placeKey(place) }) {
			j.entry = "settings:perm-rule:" + placeKey(place)
		}
	}
	u.settings.jump = j
}

func (u *UI) permissionsPage(gtx layout.Context) layout.Dimensions {
	s := &u.settings.perms
	s.seed()
	if u.mcpSrc != nil {
		for _, sp := range u.state.Spaces {
			if _, ok := u.mcpPlan(sp.ID); !ok {
				u.mcpSrc.RefreshMCPSpacePlan(sp.ID)
			}
		}
	}
	for _, r := range s.everywhereRows(u.state) {
		w := s.rows[r.id]
		if w == nil {
			continue
		}
		for i := range w.seg {
			if w.seg[i].Clicked(gtx) {
				r.rule.Rule = permRules[i]
				s.edit(r.rule)
			}
		}
		if w.act.Clicked(gtx) {
			r.rule.Rule = core.MCPRuleMark
			s.edit(r.rule)
		}
	}
	for _, g := range u.state.StandingEverywhere() {
		if c := s.revoke[standingKey(g)]; c != nil && c.Clicked(gtx) {
			u.sink.Push(core.RevokeGrant{Grant: g.Ref, At: time.Now()})
		}
	}
	for _, sp := range u.state.Spaces {
		if c := s.open[sp.ID]; c != nil && c.Clicked(gtx) {
			u.stackDialog(func() { u.openSpacePermissions(sp, permChosenAll) })
			return layout.Dimensions{}
		}
	}
	if s.add.Clicked(gtx) {
		s.adding = !s.adding
	}
	for i := range s.addW.seg {
		if s.addW.seg[i].Clicked(gtx) {
			s.addRule = permRules[i]
		}
	}
	s.serverBtn.Clicked(gtx)
	s.toolBtn.Clicked(gtx)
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
	b := u.newRows(pagePermissions)
	u.permissionsRows(b)
	return u.layoutRows(gtx, b)
}

func (u *UI) permissionsRows(b *pageRows) {
	s := &u.settings.perms
	s.seed()
	b.section("permissions-everywhere", "Every agent in every space")
	b.note("Rules here hold in every space. A space's own rule for a tool, or for its group on the server, wins over them (its own Tools and permissions page). A prompt's Allow Everywhere sets one only for a tool its server marks as only reading, and for a read; here any tool can be set, a write with its warning.")
	rows := s.everywhereRows(u.state)
	if len(rows) == 0 {
		b.note("No rule yet.")
	}
	for _, r := range rows {
		w := s.rows[r.id]
		if w == nil {
			w = &permRowW{}
			for i, id := range permSegIDs {
				w.segIDs[i] = "perms-rule:" + r.id + ":" + id
				w.stateIDs[i] = "perms-state:" + r.id + ":" + id
			}
			w.stateIDs[3] = "perms-state:" + r.id + ":mixed"
			s.rows[r.id] = w
		}
		b.widget(8, u.everywhereRuleRow(r, w))
		b.found(r.id, r.rule.Place(), "every space "+strings.ToLower(r.rule.Rule.Word()))
		if warn := u.everywhereWarning(r.rule); warn != "" {
			b.widget(2, u.area(r.id+":warning", u.noteColour(warn, sbAmber())))
		}
	}
	b.widget(10, func(gtx layout.Context) layout.Dimensions {
		label := "Add a Rule for Every Space…"
		if s.adding {
			label = "Hide"
		}
		return u.link(gtx, &s.add, "link:perms-add-everywhere", label)
	})
	b.entry("link:perms-add-everywhere", "Add a rule for every space")
	if s.adding {
		b.widget(6, u.everywhereAddRow)
		if warn := u.everywhereWarning(s.addingRule()); warn != "" {
			b.widget(2, u.area("settings:perm-add:warning", u.noteColour(warn, sbAmber())))
		}
	}

	standing := u.state.StandingEverywhere()
	pills := false
	b.section("permissions-standing", "Allowed in every space now")
	any := false
	for _, g := range standing {
		if g.Ref.Caller == core.CallerConcierge {
			continue
		}
		any, pills = true, true
		u.standingRow(b, g)
	}
	if !any {
		b.note("Nothing: Allow Everywhere on a prompt, for a read or a tool that only reads, is listed here with Revoke.")
	}
	b.section("permissions-concierge", "The Concierge, until you quit bento")
	any = false
	for _, g := range standing {
		if g.Ref.Caller != core.CallerConcierge {
			continue
		}
		any, pills = true, true
		u.standingRow(b, g)
	}
	if !any {
		b.note("Nothing: a read allowed to the Concierge until you quit bento, or a kind of its card it may do without one, is listed here with Revoke.")
	}
	if pills {
		b.widget(8, u.nowNote)
	}

	b.section("permissions-spaces", "Each space's own")
	b.note("What a space's agents may call and read, server by server, and its sessions' and tasks' answers, are on its own Tools and permissions page.")
	for _, sp := range u.state.Spaces {
		c := s.open[sp.ID]
		if c == nil {
			c = &widget.Clickable{}
			s.open[sp.ID] = c
		}
		b.widget(4, func(gtx layout.Context) layout.Dimensions {
			return u.link(gtx, c, "link:perms-space:"+sp.Name, core.PermissionsPage(sp.Name)+"…")
		})
		b.entry("link:perms-space:"+sp.Name, core.PermissionsPage(sp.Name))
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

func (u *UI) everywhereRuleRow(r everywhereRow, w *permRowW) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		var note *core.RuleNote
		for i := range u.state.MCP.Notes {
			n := &u.state.MCP.Notes[i]
			if n.SpaceID == "" && n.Server == r.saved.Server && n.Tool == r.saved.Tool && (r.saved.Tool != "" || n.Group == r.saved.Group) {
				note = n
			}
		}
		sub := "every space"
		switch {
		case r.rule.Rule != r.saved.Rule:
			sub += " · you, now"
		case note != nil:
			sub += " · set by you, " + note.Where + ", " + note.At.Format("2 Jan")
		}
		ps := core.PermSubject{Rule: r.rule.Rule, Server: r.rule.Server, Tool: r.rule.Tool, Group: r.rule.Group, Kept: core.KeptSettings}
		return u.area(r.id, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(u.label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, r.rule.Place()).Layout),
						layout.Rigid(u.noteColour(sub, theme.TextDim)),
					)
				}),
				hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.permSegs(gtx, w, segOf(r.rule.Rule), func(i int) string {
						ps.Rule = permRules[i]
						pw := core.PermissionWords(ps)
						return pw.Line() + " " + capitalise(pw.Not) + "."
					})
				}),
				hspace(theme.PadSmall),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.quietLink(gtx, &w.act, "btn:perms-remove:"+r.id, "Remove")
				}),
			)
		})(gtx)
	}
}

func (u *UI) everywhereAddRow(gtx layout.Context) layout.Dimensions {
	s := &u.settings.perms
	names, uses := u.knownServers()
	serverLabel := cmpOr(s.addServer, "Server")
	toolLabel := "Tool"
	switch g, ok := strings.CutPrefix(s.addTool, "group:"); {
	case ok:
		toolLabel = core.MCPGroup(g).Label()
	case s.addTool != "":
		toolLabel = s.addTool
	}
	return u.area("settings:perm-add", func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return s.serverMenu.layoutLazy(u, gtx, func(gtx layout.Context) layout.Dimensions {
					return u.dropButton(gtx, &s.serverBtn, "btn:perms-add-server", nil, core.MCPServerWords(serverLabel), s.serverMenu.area.Active())
				}, func() []menuItem { return u.everywhereServerItems(names) })
			}),
			hspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if s.addServer == "" {
					return u.disabledButton(gtx, "btn:perms-add-tool", toolLabel, "Choose a server first: its tools are listed here")
				}
				return s.toolMenu.layoutLazy(u, gtx, func(gtx layout.Context) layout.Dimensions {
					return u.dropButton(gtx, &s.toolBtn, "btn:perms-add-tool", nil, toolLabel, s.toolMenu.area.Active())
				}, func() []menuItem { return u.everywhereToolItems(uses[s.addServer].space, uses[s.addServer].use) })
			}),
			hspace(theme.Pad),
			layout.Flexed(1, layout.Spacer{}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.permSegs(gtx, &s.addW, segOf(s.addRule), nil)
			}),
			hspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if s.addServer == "" || s.addTool == "" {
					why := "Choose a tool first"
					if s.addServer == "" {
						why = "Choose a server and a tool first"
					}
					return u.disabledButton(gtx, "btn:perms-add", "Add", why)
				}
				return u.button(gtx, &s.addOK, "btn:perms-add", "Add", false)
			}),
		)
	})(gtx)
}

func (u *UI) everywhereServerItems(names []string) []menuItem {
	s := &u.settings.perms
	out := make([]menuItem, 0, len(names))
	for _, n := range names {
		out = append(out, menuItem{id: "perms-add-server:" + n, label: core.MCPServerWords(n), ticked: s.addServer == n, tickSlot: true,
			action: func() { s.addServer, s.addTool = n, "" }})
	}
	if len(out) == 0 {
		out = append(out, menuItem{id: "perms-add-server:none", label: "No server known yet: a space lists its servers", disabled: true})
	}
	return out
}

func (u *UI) everywhereToolItems(space core.ID, x mcp.Use) []menuItem {
	s := &u.settings.perms
	var out []menuItem
	for _, g := range core.MCPGroups {
		out = append(out, menuItem{id: "perms-add-tool:group:" + string(g), label: g.Label(), ticked: s.addTool == "group:"+string(g), tickSlot: true,
			action: func() { s.addTool = "group:" + string(g) }})
	}
	if u.mcpSrc != nil {
		out = append(out, separator())
		for _, r := range u.mcpSrc.MCPToolRows(space, x) {
			name := r.Tool.Name
			out = append(out, menuItem{id: "perms-add-tool:" + name, label: name, ticked: s.addTool == name, tickSlot: true, action: func() { s.addTool = name }})
		}
	}
	return out
}

func (u *UI) standingRow(b *pageRows, g core.Standing) {
	s := &u.settings.perms
	k := standingKey(g)
	c := s.revoke[k]
	if c == nil {
		c = &widget.Clickable{}
		s.revoke[k] = c
	}
	title, sub := standingWords(g)
	id := "settings:perm-standing:" + k
	if g.Ref.Read != nil {
		id = "settings:perm-read:" + githubGrantKey(*g.Ref.Read)
	}
	b.widget(6, func(gtx layout.Context) layout.Dimensions {
		return u.area(id, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							l := u.label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, sentenceStart(title))
							l.MaxLines = 2
							return l.Layout(gtx)
						}),
						layout.Rigid(u.noteColour(sub, theme.TextDim)),
					)
				}),
				hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.nowButton(gtx, c, "btn:perms-revoke:"+k, "Revoke")
				}),
			)
		})(gtx)
	})
	b.found(id, title, sub)
}
