package ui

import (
	"strings"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *UI) permsAllElems(f *spaceMCPForm, sp *core.Space, staged *core.StagedPermissions) {
	p := &f.perms
	v := &p.view
	add := func(e permElem) { v.elems = append(v.elems, e) }
	add(permElem{kind: elemTitle, id: "perms-all-servers", text: "All servers in " + sp.Name, top: 12,
		sub: "What each server's tools do unless the server says otherwise, then every answer that stands here."})
	add(permElem{kind: elemHeading, id: "perms-title:defaults", text: "Every server's tools", top: 14})
	for g := range core.MCPGroups {
		pp := staged.Permission(core.PermissionCall{SpaceID: sp.ID, Mark: groupMark(g)})
		st := permState{on: segOf(pp.Rule), p: pp, notes: permLevelNotes(pp, core.LevelSpaceGroup)}
		st.tag, st.tagged = ruleTag(pp, core.LevelSpaceGroup)
		if pp.Level == core.LevelDefault {
			st.notes = []permNote{{text: "bento's default"}}
		}
		add(permElem{kind: elemDefault, id: "perms-default:" + string(core.MCPGroups[g]), text: core.MCPGroups[g].Label(), group: g, state: st, top: 4})
	}
	add(permElem{kind: elemNote, id: "perms-note:defaults", top: 4,
		text: "A server's own group or a tool's own word wins over these, and so does a rule for every space (Settings › Permissions). hold-writes in a file is the old word for the two that write."})
	add(permElem{kind: elemHeading, id: "perms-title:who", text: "Who signs in to a server", top: 16})
	add(permElem{kind: elemWho, id: "perms-who", top: 2})
	add(permElem{kind: elemGets, id: "perms-gets", top: 6})

	var runs, offs []permElem
	nRuns, nOffs := 0, 0
	for _, s := range v.servers {
		var on, off []string
		for _, t := range s.tools {
			switch {
			case t.row.NotListed:
			case t.p.Off():
				off = append(off, t.row.Tool.Name)
			case t.p.Rule == core.MCPRuleRuns:
				on = append(on, t.row.Tool.Name)
			}
		}
		nRuns, nOffs = nRuns+len(on), nOffs+len(off)
		if len(on) > 0 {
			runs = append(runs, permElem{kind: elemList, id: "perms-runs:" + s.key, server: s.key, text: s.name, sub: toolNames(on), top: 2})
		}
		if len(off) > 0 {
			offs = append(offs, permElem{kind: elemList, id: "perms-offs:" + s.key, server: s.key, text: s.name, sub: toolNames(off), top: 2})
		}
	}
	if len(runs) > 0 {
		add(permElem{kind: elemHeading, id: "perms-title:runs", text: "Runs without asking · " + plural(nRuns, "tool", "tools"), top: 16})
		v.elems = append(v.elems, runs...)
	}
	if len(offs) > 0 {
		add(permElem{kind: elemHeading, id: "perms-title:offs", text: "Off · " + plural(nOffs, "tool", "tools"), top: 12})
		v.elems = append(v.elems, offs...)
	}

	standing := u.state.StandingIn(sp.ID)
	parts := []struct {
		scope core.GrantScope
		title string
	}{
		{core.ScopeSession, "For one agent's session"},
		{core.ScopeTask, "For one worktree's agents"},
		{core.ScopeSpace, "For every agent in " + sp.Name + ", from a prompt"},
	}
	any := false
	for _, part := range parts {
		var rows []permElem
		for _, g := range standing {
			if g.Ref.Scope != part.scope {
				continue
			}
			title, sub := standingWords(g)
			rows = append(rows, permElem{kind: elemGrant, id: "perms-grant:" + standingKey(g), text: title, sub: sub, grant: g, top: 4})
		}
		if len(rows) == 0 {
			continue
		}
		any = true
		add(permElem{kind: elemHeading, id: "perms-title:" + string(part.scope), text: "Standing permissions, " + strings.ToLower(part.title[:1]) + part.title[1:] + " · " + plural(len(rows), "permission", "permissions") + " · kept by This Mac", top: 16})
		v.elems = append(v.elems, rows...)
	}
	if !any {
		add(permElem{kind: elemHeading, id: "perms-title:standing", text: "Standing permissions · none", top: 16})
		add(permElem{kind: elemNote, id: "perms-note:standing", top: 2,
			text: "Nothing stands now. Allow for This Session is listed here until its tab closes, a read allowed for a task until its worktree is removed, Allow in " + sp.Name + " until you revoke it."})
		u.permsServerLines(v)
		return
	}
	add(permElem{kind: elemNowNote, id: "perms-now-note", top: 8})
	u.permsServerLines(v)
}

func (u *UI) permsServerLines(v *permsView) {
	add := func(e permElem) { v.elems = append(v.elems, e) }
	if len(v.servers) > 0 {
		add(permElem{kind: elemHeading, id: "perms-title:servers", text: "Servers · " + plural(len(v.servers), "server", "servers"), top: 14})
		for _, s := range v.servers {
			sub := cmpOr(s.counted, "no tools listed yet")
			if s.use.Route == mcp.ThroughBento {
				sub += " · through bento"
			}
			add(permElem{kind: elemList, id: "perms-server-line:" + s.key, server: s.key, text: s.name, sub: sub, top: 2})
		}
	}
}

func toolNames(names []string) string {
	if len(names) <= 3 {
		return strings.Join(names, ", ")
	}
	return strings.Join(names[:3], ", ") + ", +" + itoa(len(names)-3) + " more"
}

func standingWords(g core.Standing) (title, sub string) {
	w := g.Words
	who := w.Who
	switch r := g.Ref; {
	case r.Kind != "":
		title = "the Concierge · " + strings.TrimSuffix(w.What, " without a card") + " without a card"
	case r.Read != nil:
		title = who + " · reads " + r.Read.Words()
	default:
		title = who + " · " + core.MCPServerWords(r.Server) + " · " + r.Tool
	}
	sub = w.Until
	if w.SetBy != "" {
		sub += " · set by " + w.SetBy
	}
	return sentenceStart(title), sub
}

func sentenceStart(s string) string {
	if strings.HasPrefix(s, "every ") || strings.HasPrefix(s, "the ") {
		return capitalise(s)
	}
	return s
}

func standingKey(g core.Standing) string {
	r := g.Ref
	k := string(r.Scope) + ":"
	switch {
	case r.Caller != "":
		k += string(r.Caller)
	case r.WorktreeID != "":
		k += string(r.WorktreeID)
	default:
		k += string(r.SpaceID)
	}
	switch {
	case r.Kind != "":
		k += ":" + string(r.Kind)
	case r.Read != nil:
		k += ":" + githubGrantKey(*r.Read)
	default:
		k += ":" + r.Server + ":" + r.Tool
	}
	return k
}

func (u *UI) permsWho(gtx layout.Context, f *spaceMCPForm, sp core.Space) layout.Dimensions {
	p := &f.perms
	who, _ := u.spaceAgent(sp)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(u.radio("perms-who:bento", &p.who, string(core.ThroughBento), "bento, on this Mac: no key enters the sandbox")),
		layout.Rigid(u.radio("perms-who:agent", &p.who, string(core.ThroughAgent), "each agent itself, with /mcp: "+who+" asks before each call")),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: underLabel}.Layout(gtx, u.noteColour("From each agent's next start: an agent running now keeps how it started until it restarts. A server's ⋯ can say otherwise for it. "+u.whoFrom(sp)+".", theme.TextDim))
		}),
	)
}

func (u *UI) whoFrom(sp core.Space) string {
	if v := mcpValueFrom(sp, "through", sp.MCP.Through != ""); v != "the default" {
		return "This space's " + v + " says it"
	}
	return "bento's default"
}

func (u *UI) permsGets(gtx layout.Context, f *spaceMCPForm, sp core.Space) layout.Dimensions {
	var staged core.CommandInputs
	if f.staged.Through != sp.MCP.Through || len(f.edits) > 0 {
		m := cloneMCP(f.staged)
		m.Rules = u.state.Staged(sp.ID, f.edits, u.dialog.saveFor.project).Rules()
		staged.MCP = &m
	}
	word, _ := u.spaceAgent(sp)
	kind := core.AgentKindOf(word)
	return u.agentGets(sp.ID, kind, core.CommandFromMCP, staged, mcpValueFrom(sp, "through", sp.MCP.Through != ""), nil)(gtx)
}

func (u *UI) permsListLine(gtx layout.Context, f *spaceMCPForm, e *permElem) layout.Dimensions {
	w := f.perms.widget(e.id)
	return u.clickRow(gtx, &w.row, e.id, false, 26, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 4, Right: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(u.label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, e.text).Layout),
				layout.Rigid(u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, " · ").Layout),
				layout.Flexed(1, u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, e.sub).Layout),
				layout.Rigid(u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "›").Layout),
			)
		})
	})
}

func (u *UI) permsGrantRow(gtx layout.Context, f *spaceMCPForm, e *permElem) layout.Dimensions {
	w := f.perms.widget(e.id)
	return u.area(e.id, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := u.label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, e.text)
						l.MaxLines = 2
						return l.Layout(gtx)
					}),
					layout.Rigid(u.noteColour(e.sub, theme.TextDim)),
				)
			}),
			hspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.nowButton(gtx, &w.act, "btn:perms-revoke:"+standingKey(e.grant), "Revoke")
			}),
		)
	})(gtx)
}

func mcpUseOf(v *permsView, key string) (mcp.Use, bool) {
	s, ok := v.server(key)
	if !ok {
		return mcp.Use{}, false
	}
	return s.use, true
}
