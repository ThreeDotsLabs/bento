package settingsview

import (
	"slices"
	"strings"

	"gioui.org/layout"
	"gioui.org/unit"
	"github.com/ThreeDotsLabs/bento/internal/appsettings"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *SettingsView) permsAllElems(f *SpaceMCPForm, sp *core.Space, staged *core.StagedPermissions) {
	p := &f.Perms
	v := &p.View
	add := func(e uiview.PermElem) { v.Elems = append(v.Elems, e) }
	u.permsChangesAllElems(f, sp)
	add(uiview.PermElem{Kind: elemHeading, Id: "perms-title:defaults", Text: "A server without its own rule", Top: 14})
	for g := range core.MCPGroups {
		pp := staged.Permission(core.PermissionCall{SpaceID: sp.ID, Mark: groupMark(g)})
		st := uiview.PermState{On: segOf(pp.Rule), P: pp, Notes: permLevelNotes(pp, core.LevelSpaceGroup)}
		st.Tag, st.Tagged = ruleTag(pp, core.LevelSpaceGroup)
		add(uiview.PermElem{Kind: ElemDefault, Id: "perms-default:" + string(core.MCPGroups[g]), Text: core.MCPGroups[g].Label(), Group: g, State: st, Top: 4})
	}
	add(uiview.PermElem{Kind: elemNote, Id: "perms-note:defaults", Top: 4,
		Text: "A server's own group or tool, and a rule for every space, win over these."})
	add(uiview.PermElem{Kind: elemWho, Id: "perms-who", Top: 14})
	add(uiview.PermElem{Kind: elemGets, Id: "perms-gets", Top: 6})

	var runs, offs []uiview.PermElem
	nRuns, nOffs := 0, 0
	for _, s := range v.Servers {
		var on, off []string
		for _, t := range s.Tools {
			switch {
			case t.Row.NotListed:
			case t.P.Off():
				off = append(off, t.Row.Tool.Name)
			case t.P.Rule == core.MCPRuleRuns:
				on = append(on, t.Row.Tool.Name)
			}
		}
		nRuns, nOffs = nRuns+len(on), nOffs+len(off)
		if len(on) > 0 {
			runs = append(runs, uiview.PermElem{Kind: elemList, Id: "perms-runs:" + s.Key, Server: s.Key, Text: s.Name, Sub: toolNames(on), Top: 2})
		}
		if len(off) > 0 {
			offs = append(offs, uiview.PermElem{Kind: elemList, Id: "perms-offs:" + s.Key, Server: s.Key, Text: s.Name, Sub: toolNames(off), Top: 2})
		}
	}
	if len(runs) > 0 {
		add(uiview.PermElem{Kind: elemHeading, Id: "perms-title:runs", Text: "Allowed without asking: " + kit.Plural(nRuns, "tool", "tools"), Top: 16})
		v.Elems = append(v.Elems, runs...)
	}
	if len(offs) > 0 {
		add(uiview.PermElem{Kind: elemHeading, Id: "perms-title:offs", Text: "Off: " + kit.Plural(nOffs, "tool", "tools"), Top: 12})
		v.Elems = append(v.Elems, offs...)
	}

	standing := u.State().StandingIn(sp.ID)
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
		var rows []uiview.PermElem
		for _, g := range standing {
			if g.Ref.Scope != part.scope {
				continue
			}
			says, line := GrantWords(g, true)
			rows = append(rows, uiview.PermElem{Kind: elemGrant, Id: "perms-grant:" + StandingKey(g), Text: says, Sub: line, Grant: g, Top: 4})
		}
		if len(rows) == 0 {
			continue
		}
		any = true
		add(uiview.PermElem{Kind: elemHeading, Id: "perms-title:" + string(part.scope), Text: part.title + ": " + kit.Plural(len(rows), "permission", "permissions"), Top: 16})
		v.Elems = append(v.Elems, rows...)
	}
	if !any {
		add(uiview.PermElem{Kind: elemHeading, Id: "perms-title:standing", Text: "Standing permissions", Top: 16})
		add(uiview.PermElem{Kind: elemNote, Id: "perms-note:standing", Top: 2,
			Text: "None now: what a prompt allows for longer than one call is listed here, with Revoke."})
		u.permsServerLines(v)
		return
	}
	u.permsServerLines(v)
}

func (u *SettingsView) permsServerLines(v *uiview.PermsView) {
	add := func(e uiview.PermElem) { v.Elems = append(v.Elems, e) }
	if len(v.Servers) > 0 {
		add(uiview.PermElem{Kind: elemHeading, Id: "perms-title:servers", Text: "Servers", Top: 14})
		for _, s := range v.Servers {
			sub := kit.CmpOr(countedWords(s.Counted), "No tools listed yet")
			if s.Use.Route == mcp.ThroughBento {
				sub += ", through bento"
			}
			add(uiview.PermElem{Kind: elemList, Id: "perms-server-line:" + s.Key, Server: s.Key, Text: s.Name, Sub: sub, SubWords: true, Top: 2})
		}
	}
}

func toolNames(names []string) string {
	if len(names) <= 3 {
		return strings.Join(names, ", ")
	}
	return strings.Join(names[:3], ", ") + ", +" + uiview.Itoa(len(names)-3) + " more"
}

func GrantWords(g core.Standing, who bool) (says, line string) {
	w := g.Words
	switch r := g.Ref; {
	case r.Kind != "":
		says = strings.TrimSuffix(strings.TrimSuffix(w.What, " without a card"), " without asking") + " without asking"
	default:
		says = w.What
	}
	says = uiview.Capitalise(says)
	var parts []string
	if who && w.Who != "" {
		parts = append(parts, w.Who)
	}
	if w.Until != "" {
		parts = append(parts, w.Until)
	}
	if w.SetBy != "" {
		parts = append(parts, w.SetBy)
	}
	return says, strings.Join(parts, ", ")
}

func GrantWider(g core.Standing) bool {
	r := g.Ref
	return r.Scope == core.ScopeSpace || r.Scope == core.ScopeEverywhere || r.Caller == core.CallerConcierge
}

func sentenceStart(s string) string {
	if strings.HasPrefix(s, "every ") || strings.HasPrefix(s, "the ") {
		return uiview.Capitalise(s)
	}
	return s
}

func StandingKey(g core.Standing) string {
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
	case r.Show:
		k += ":show"
	case r.Kind != "":
		k += ":" + string(r.Kind)
	case r.Read != nil:
		k += ":" + githubGrantKey(*r.Read)
	default:
		k += ":" + r.Server + ":" + r.Tool
	}
	return k
}

func (u *SettingsView) permsWho(gtx layout.Context, f *SpaceMCPForm, sp core.Space) layout.Dimensions {
	p := &f.Perms
	who, _ := u.SpaceAgent(sp)
	ids := []string{string(core.ThroughBento), string(core.ThroughAgent), ""}
	on := slices.Index(ids, p.Who.Value)
	if on < 0 {
		on = 2
	}
	mac := u.State().Settings.MCP.Through == core.ThroughAgent
	var line string
	switch on {
	case 0:
		line = "No key enters the sandbox; from each agent's next start."
	case 1:
		line = "Each connects with /mcp, signs in itself and calls the servers directly, and " + who + " asks before each call; from its next start."
	default:
		line = "As This Mac's MCP servers switch says: " + appsettings.MCPThroughBento + "."
		if mac {
			line = "As This Mac's MCP servers switch says: " + appsettings.MCPOnTheirOwn + "."
		}
	}
	wider := on == 1 || on == 2 && mac
	col := func(gtx layout.Context) int {
		c := min(permNameCol(gtx), gtx.Constraints.Max.X/2)
		if room := gtx.Constraints.Max.X - gtx.Dp(theme.PadSmall) - p.WhoW; p.WhoW > 0 && room < c {
			c = max(room, gtx.Dp(permNameMin))
		}
		return c
	}
	name := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !wider {
					return layout.Dimensions{}
				}
				return layout.Inset{Right: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.Caution(gtx, "perms-who:caution", kit.CautionSizeSmall)
				})
			}),
			layout.Flexed(1, u.Label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, appsettings.MCPServersLabel).Layout),
		)
	}
	track := func(gtx layout.Context) layout.Dimensions {
		d := u.LookTrack(gtx, "perms-who", ids, []string{appsettings.MCPThroughBento, appsettings.MCPOnTheirOwn, appsettings.MCPAsOnThisMac}, on, kit.ArrowChooses, func(i int) {
			p.Who.Value, f.staged.Through = ids[i], core.MCPThrough(ids[i])
		})
		p.WhoW = d.Size.X
		return d
	}
	return u.Area("perms-who-row", func(gtx layout.Context) layout.Dimensions {
		if p.WhoW > 0 && gtx.Constraints.Max.X-gtx.Dp(permNameMin)-gtx.Dp(theme.PadSmall) < p.WhoW {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(name),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return layout.Inset{Top: 4}.Layout(gtx, track) }),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 3}.Layout(gtx, u.Area("perms-who:line", u.NoteColour(line, theme.TextDim)))
				}),
			)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						c := col(gtx)
						gtx.Constraints.Min.X, gtx.Constraints.Max.X = c, c
						return name(gtx)
					}),
					kit.Hspace(theme.PadSmall),
					layout.Rigid(track),
				)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				left := col(gtx) + gtx.Dp(theme.PadSmall)
				return layout.Inset{Left: unit.Dp(float32(left) / gtx.Metric.PxPerDp), Top: 3}.Layout(gtx, u.Area("perms-who:line", u.NoteColour(line, theme.TextDim)))
			}),
		)
	})(gtx)
}

func (u *SettingsView) permsGets(gtx layout.Context, f *SpaceMCPForm, sp core.Space) layout.Dimensions {
	var staged core.CommandInputs
	if f.staged.Through != sp.MCP.Through || len(f.edits) > 0 {
		m := cloneMCP(f.staged)
		m.Rules = u.State().Staged(sp.ID, f.edits, u.ShownDialog().SaveFor().Project).Rules()
		staged.MCP = &m
	}
	word, _ := u.SpaceAgent(sp)
	kind := core.AgentKindOf(word)
	return u.AgentGets(sp.ID, kind, core.CommandFromMCP, staged, mcpValueFrom(sp, "through", sp.MCP.Through != ""), nil)(gtx)
}

func (u *SettingsView) permsListLine(gtx layout.Context, f *SpaceMCPForm, e *uiview.PermElem) layout.Dimensions {
	w := f.Perms.Widget(e.Id)
	h, in := unit.Dp(26), unit.Dp(4)
	h, in = 40, lookRowPadX-4
	face, size := theme.FontMono, theme.TextSizeSmall
	if e.SubWords {
		face, size = theme.FontUI, theme.TextSizeNote
	}
	return u.ClickRow(gtx, &w.Row, e.Id, false, h, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: in, Right: in}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, e.Text).Layout),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, " · ").Layout),
				layout.Flexed(1, u.Label(face, size, theme.TextDim, e.Sub).Layout),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "›").Layout),
			)
		})
	})
}

func (u *SettingsView) permsGrantRow(gtx layout.Context, f *SpaceMCPForm, e *uiview.PermElem) layout.Dimensions {
	w := f.Perms.Widget(e.Id)
	return u.GrantRowView(gtx, kit.GrantRow{Id: e.Id, RevokeID: "btn:perms-revoke:" + StandingKey(e.Grant), Says: e.Text, Line: e.Sub, Wider: GrantWider(e.Grant), Revoke: &w.Act})
}

func mcpUseOf(v *uiview.PermsView, key string) (mcp.Use, bool) {
	s, ok := v.Server(key)
	if !ok {
		return mcp.Use{}, false
	}
	return s.Use, true
}
