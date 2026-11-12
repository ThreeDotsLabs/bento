package ui

import (
	"maps"
	"slices"
	"strings"
	"time"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type spaceMCPForm struct {
	loaded  core.ID
	staged  core.MCPSettings
	edits   []core.MCPToolRule
	edited  int
	reviews map[string]*permsReview
	beta    widget.Clickable
	checked map[string]bool
	rows    map[string]*spaceMCPRow
	perms   permsPage
}

type spaceMCPRow struct {
	action, more, keep, list widget.Clickable
	menu                     menu
	pasting                  bool
	key                      widget.Editor
}

func (f *spaceMCPForm) load(st *core.State, sp core.Space) {
	if f.loaded == sp.ID {
		return
	}
	*f = spaceMCPForm{loaded: sp.ID, staged: cloneMCP(sp.MCP), rows: map[string]*spaceMCPRow{}, checked: map[string]bool{}}
	f.perms.reset()
	f.perms.who.Value = string(core.ThroughBento)
	if f.staged.Through == core.ThroughAgent {
		f.perms.who.Value = string(core.ThroughAgent)
	}
}

func (f *spaceMCPForm) reseed(sp core.Space) {
	f.staged, f.edits, f.reviews = cloneMCP(sp.MCP), nil, nil
	f.edited++
	f.perms.who.Value = string(core.ThroughBento)
	if f.staged.Through == core.ThroughAgent {
		f.perms.who.Value = string(core.ThroughAgent)
	}
}

func (f *spaceMCPForm) row(name string) *spaceMCPRow {
	r := f.rows[name]
	if r == nil {
		r = &spaceMCPRow{}
		r.key.SingleLine, r.key.Mask = true, '•'
		r.menu.area.Activation = pointer.ButtonPrimary
		r.menu.area.AbsolutePosition = true
		f.rows[name] = r
	}
	return r
}

func (f *spaceMCPForm) edit(r core.MCPToolRule) {
	r = core.MCPToolRule{Server: r.Server, Tool: r.Tool, Group: r.Group, Rule: r.Rule}
	if r.Tool != "" {
		r.Group = ""
	}
	f.edits = slices.DeleteFunc(f.edits, func(x core.MCPToolRule) bool {
		return x.Server == r.Server && x.Tool == r.Tool && (r.Tool != "" || x.Group == r.Group)
	})
	f.edits = append(f.edits, r)
	f.edited++
}

func (f *spaceMCPForm) saved() {
	if len(f.edits) > 0 {
		f.edits = nil
		f.edited++
	}
	f.reviews = nil
}

func (f *spaceMCPForm) commands(st *core.State, sp core.Space, project bool) []core.Command {
	if f.loaded != sp.ID {
		return nil
	}
	var out []core.Command
	var keys []string
	if f.staged.Through != sp.MCP.Through {
		keys = append(keys, "through")
	}
	if f.staged.NoHold != sp.MCP.NoHold {
		keys = append(keys, "hold-writes")
	}
	if !maps.Equal(f.staged.Servers, sp.MCP.Servers) {
		keys = append(keys, "servers")
	}
	if len(keys) > 0 {
		m := cloneMCP(f.staged)
		m.Rules = sp.MCP.Rules
		out = append(out, core.SaveSpaceMCP{SpaceID: sp.ID, MCP: m, Keys: keys, Project: project})
	}
	var rules []core.MCPToolRule
	for _, e := range f.edits {
		if own := st.RuleAt(sp.ID, e); own.Rule != e.Rule || own.Problem != "" && e.Rule != core.MCPRuleMark {
			rules = append(rules, e)
		}
	}
	if len(rules) > 0 {
		slices.SortFunc(rules, func(a, b core.MCPToolRule) int {
			return strings.Compare(a.Server+"\x00"+string(a.Group)+"\x00"+a.Tool, b.Server+"\x00"+string(b.Group)+"\x00"+b.Tool)
		})
		out = append(out, core.SaveSpaceRules{SpaceID: sp.ID, Rules: rules, Project: project, At: time.Now()})
	}
	return append(out, f.reviewCommands(sp)...)
}

func mainWorktree(sp core.Space) core.Worktree {
	for _, wt := range sp.Worktrees {
		if wt.Path == sp.Path {
			return wt
		}
	}
	if len(sp.Worktrees) > 0 {
		return sp.Worktrees[0]
	}
	return core.Worktree{}
}

const (
	mcpGroupNeedsYou = iota
	mcpGroupOn
	mcpGroupOff
	mcpGroupNotHeld
	mcpGroups
)

var mcpGroupNames = [mcpGroups]string{"Need you", "On", "Off", "Not held"}

type mcpStatus struct {
	group         int
	words, detail string
	ink           colour
	action        string
	how           string
	signIn        *signInView
	checking      bool
}

func (u *UI) mcpRowStatus(sp core.Space, x core.MCPServerUse) mcpStatus {
	who, _ := u.spaceAgent(sp)
	switch mcp.Route(x.Route) {
	case mcp.Off:
		decided, on := u.state.MCPConsented(sp.ID, "", x.Name, x.Hash)
		var tasks []string
		for _, c := range u.state.MCP.Consents {
			if c.SpaceID == sp.ID && c.Name == x.Name && c.Hash == x.Hash && c.WorktreeID != "" && c.Use {
				if wt, ok := u.state.Worktree(c.WorktreeID); ok {
					tasks = append(tasks, wt.DisplayName())
				}
			}
		}
		switch {
		case decided && on:
			return mcpStatus{group: mcpGroupOn, words: "Off at its start · on since", ink: theme.TextDim,
				how: "You allowed it after this agent started: it gets it when it restarts."}
		case decided && !on:
			return mcpStatus{group: mcpGroupOff, words: "Off · you said Never", ink: theme.TextDim, action: "Review…",
				how: "Nothing asks about it again; Review… takes Never back."}
		case len(tasks) > 0:
			return mcpStatus{group: mcpGroupOn, words: "On for " + strings.Join(tasks, ", ") + " only", ink: theme.Text, action: "Review…",
				how: "Used by the agents of " + strings.Join(tasks, ", ") + " until the worktree goes; Review… widens it to the space."}
		}
		s := mcpStatus{group: mcpGroupNeedsYou, words: "Off · new in .mcp.json", ink: sbAmber(), action: "Review…",
			detail: who + " can ask for it; you decide.", how: "From the repository's .mcp.json. Until you say so, no agent of " + sp.Name + " talks to it."}
		if u.state.MCPPutAside(sp.ID, x.Name, x.Hash) {
			s.detail = "You said Not Now; " + who + " can still ask for it."
		}
		return s
	case mcp.TurnedOff:
		return mcpStatus{group: mcpGroupOff, words: "Off in " + sp.Name, ink: theme.TextDim,
			how: "Every tool of it is off here: agents in " + sp.Name + " don't get " + x.Name + ". What bento keeps for it stays for other spaces."}
	case mcp.NotHere:
		if x.Why == mcp.WhyReplaced {
			return mcpStatus{group: mcpGroupNotHeld, words: "Replaced by bento's github", ink: theme.TextDim,
				detail: "Your own github server gives way in bento's agents: the same GitHub, read-only, by your grants; writes go through cards."}
		}
		return mcpStatus{group: mcpGroupNotHeld, words: "Not in this sandbox", detail: x.Why, ink: theme.TextDim}
	case mcp.Beside:
		return mcpStatus{group: mcpGroupNotHeld, words: "Not held · stdio, runs beside the agent", ink: theme.TextDim,
			how: "It runs " + x.Command + " beside the agent, as you; bento can't hold its calls, so " + who + " asks before each."}
	case mcp.AsTheAgentHasIt:
		switch x.Why {
		case mcp.WhyAgentsChoice:
			return mcpStatus{group: mcpGroupOn, words: "On · signs in itself", ink: theme.Text,
				how: "The agent connects and signs in with /mcp; " + who + " asks before each call, and bento's bar answers."}
		case mcp.WhyNoSandbox:
			return mcpStatus{group: mcpGroupNotHeld, words: "As Claude Code has it · no sandbox", ink: theme.TextDim,
				how: "No sandbox: the agent can reach everything on your Mac anyway, so its servers go as Claude has them, with Claude's own prompts."}
		}
		return mcpStatus{group: mcpGroupNotHeld, words: "As Claude Code has it", detail: x.Why, ink: theme.TextDim}
	}
	how := "Through bento's proxy at " + x.Host + ": "
	if r, ok := u.mcpReach(x.URL); ok && !r.Answers {
		return mcpStatus{group: mcpGroupNeedsYou, words: "Not answering · nothing listens at " + r.Addr + " · checked " + r.At.Format("15:04"), ink: sbAmber(),
			action: "Check Again", how: how + "bento checks the address when this page opens and on Check Again.", checking: u.mcpChecking(x.URL)}
	}
	on := ""
	if mcp.Source(x.Source) == mcp.FromProject {
		on = "on in this space"
	}
	ready := func(words string) mcpStatus {
		return mcpStatus{group: mcpGroupOn, words: "Ready · " + words, detail: on, ink: theme.Text, how: how + "no key enters the sandbox; " + mcpHoldWords(sp, x)}
	}
	switch {
	case mcpLocal(x.URL):
		return ready("its own sign-in")
	case x.Sends != "":
		return ready("sends " + x.Sends)
	}
	again := false
	if u.mcpSrc != nil {
		if k, ok := u.mcpSrc.MCPKeyRefused(x.URL); ok {
			return mcpStatus{group: mcpGroupNeedsYou, words: k.Error(), ink: sbAmber(),
				how: how + "bento keeps a key for it, which the server refused at " + k.At.Format("15:04") + ": calls fail until you change it."}
		}
		if c, ok := u.mcpSrc.MCPCredential(x.URL); ok {
			again = c.Again
			switch {
			case c.Again:
			case c.Unread != "":
				return mcpStatus{group: mcpGroupNeedsYou, words: keychainUnreadWords, ink: sbAmber(),
					how: how + "bento keeps its sign-in or key in the Keychain, which didn't answer: " + c.Unread}
			case c.Kind == mcp.KeptSignIn && c.Account != "":
				return ready("signed in as " + c.Account)
			case c.Kind == mcp.KeptSignIn:
				return ready("signed in")
			case c.Kind == mcp.KeptKey:
				return ready("key in Keychain")
			}
		}
	}
	if u.state.Settings.MCP.KeyCommands[x.URL] != "" {
		return ready("key from a command")
	}
	run := u.signInViewOf(x.URL, x.Name, u.now)
	if run.done() {
		return ready("signed in")
	}
	s := mcpStatus{group: mcpGroupNeedsYou, words: "Needs a sign-in", detail: on, ink: sbAmber(), action: run.main, signIn: &run,
		how: how + "bento keeps the sign-in in the Keychain and adds it to each call; " + mcpHoldWords(sp, x)}
	if again {
		s.words, s.how = mcpSignInAgainWords, how+"the sign-in bento kept couldn't be renewed, or "+x.Name+" refused it: a call waits for a new one; "+mcpHoldWords(sp, x)
	}
	if run.over() {
		s.words, s.ink, s.detail = run.words, run.ink, run.detail
	}
	return s
}

func (u *UI) mcpKeptWord(url string) string {
	if u.state.Settings.MCP.KeyCommands[url] != "" {
		return "key"
	}
	if u.mcpSrc != nil {
		if _, ok := u.mcpSrc.MCPKeyRefused(url); ok {
			return "key"
		}
		if c, ok := u.mcpSrc.MCPCredential(url); ok && c.Kind == mcp.KeptKey {
			return "key"
		}
	}
	return "sign-in"
}

const mcpSignInAgainWords = "Needs a sign-in again"

func (u *UI) mcpChecking(url string) bool {
	return u.mcpSrc != nil && url != "" && u.mcpSrc.MCPChecking(url)
}

func (u *UI) mcpRowAct(s mcpStatus, ctl *signInControls, url string, now time.Time, review func()) {
	switch {
	case s.signIn != nil:
		u.signInPress(ctl, *s.signIn, now)
	case s.action == "Review…":
		review()
	case s.action == "Check Again" && !s.checking && u.mcpSrc != nil:
		u.mcpSrc.CheckMCPServer(url)
	}
}

func mcpHoldWords(sp core.Space, x core.MCPServerUse) string {
	yours := mcp.Source(x.Source) == mcp.FromUser || mcp.Source(x.Source) == mcp.FromLocal
	if sp.MCP.HoldsWrites(x.Name, yours) {
		return "a write waits on a card."
	}
	return "its writes go through."
}

func (u *UI) mcpReach(url string) (mcp.Reach, bool) {
	if u.mcpSrc == nil || url == "" {
		return mcp.Reach{}, false
	}
	return u.mcpSrc.MCPReach(url)
}

func (u *UI) openSpaceMCP(sp core.Space, server ...string) {
	if len(server) > 0 {
		u.openPermissions(core.OpenPermissions{SpaceID: sp.ID, Server: server[0]})
		return
	}
	u.openSpaceSettingsOn(sp, spaceTabMCP)
	u.dialog.mcp.load(u.state, sp)
}

func (u *UI) openSpacePermissions(sp core.Space, server string) {
	u.openSpaceSettingsOn(sp, spaceTabMCP)
	f := &u.dialog.mcp
	f.load(u.state, sp)
	f.perms.choose(server)
}

func (u *UI) showPaneOf(sp core.Space, key string) {
	if key != "mac.github-reads" || u.dialog.kind != dialogSpaceSettings || u.dialog.spaceTab != spaceTabMCP {
		return
	}
	f := &u.dialog.mcp
	f.load(u.state, sp)
	f.perms.choose(permChosenGitHub)
}

func (u *UI) spaceMCPSearch() []searchItem {
	if !u.beta(core.BetaMCP) || u.mcpSrc == nil {
		return nil
	}
	var out []searchItem
	for _, sp := range u.state.Spaces {
		sp := sp
		out = append(out, searchItem{kind: searchAction, id: "action:space-mcp:" + string(sp.ID), title: sp.Name + " Tools and permissions", detail: core.PermissionsPage(sp.Name) + ": what its agents may call and read, server by server",
			about: "mcp servers permissions tools off asks runs sign in keys github reads " + sp.Name, runs: []func(){func() { u.openSpaceMCP(sp) }}})
		plan, ok := u.mcpPlan(sp.ID)
		if !ok {
			u.mcpSrc.RefreshMCPSpacePlan(sp.ID)
			continue
		}
		for _, x := range plan.Uses {
			if x.Source == mcp.FromBento {
				continue
			}
			st := u.mcpRowStatus(sp, useOf(x))
			if st.group != mcpGroupNeedsYou {
				continue
			}
			name := x.Name
			run := func() { u.openSpaceMCP(sp, name) }
			out = append(out, searchItem{kind: searchAction, id: "action:space-mcp-server:" + string(sp.ID) + ":" + name, title: name + " · MCP server of " + sp.Name,
				detail: st.words + " · " + st.action, about: "mcp server " + sp.Name, runs: []func(){run}})
		}
	}
	return append(out, u.permsToolSearch()...)
}

type permSearchCache struct {
	key   uint64
	built bool
	items []searchItem
}

func mixString(h uint64, s string) uint64 {
	for i := 0; i < len(s); i++ {
		h = (h ^ uint64(s[i])) * 1099511628211
	}
	return (h ^ 0xff) * 1099511628211
}

func mixRules(h uint64, rules []core.MCPToolRule) uint64 {
	for _, r := range rules {
		h = mixString(mixString(mixString(mixString(mixString(h, string(r.SpaceID)), r.Server), r.Tool), string(r.Group)), string(r.Rule))
	}
	return h
}

func (u *UI) permsWorldKey() uint64 {
	h := mixRules(mixRules(uint64(1469598103934665603), u.state.MCP.Rules), u.state.Settings.Permissions.Tools)
	if u.mcpSrc != nil {
		h ^= u.mcpSrc.MCPToolsGen()
	}
	for _, sp := range u.state.Spaces {
		h = mixRules(mixString(h, string(sp.ID)), sp.MCP.Rules)
		if plan, ok := u.mcpPlan(sp.ID); ok {
			h = (h ^ uint64(plan.Read.UnixNano()) ^ uint64(len(plan.Uses))) * 1099511628211
		}
	}
	return h
}

func (u *UI) permsToolSearch() []searchItem {
	c := &u.permSearch
	h := u.permsWorldKey()
	if c.built && c.key == h {
		return c.items
	}
	c.built, c.key, c.items = true, h, nil
	for _, sp := range u.state.Spaces {
		plan, ok := u.mcpPlan(sp.ID)
		if !ok {
			continue
		}
		uses, connectors, _ := u.permsServers(sp, plan)
		for _, cn := range connectors {
			uses = append(uses, mcp.Use{Server: mcp.Server{Name: cn, Source: mcp.FromUser}})
		}
		for _, x := range uses {
			server := mcp.RuleName(x)
			name := core.MCPServerWords(server)
			for _, r := range u.mcpSrc.MCPToolRows(sp.ID, x) {
				open := core.OpenPermissions{SpaceID: sp.ID, Server: server, Tool: r.Tool.Name}
				c.items = append(c.items, searchItem{kind: searchAction, id: "action:perms-tool:" + string(sp.ID) + ":" + server + ":" + r.Tool.Name,
					title:  r.Tool.Name + " · " + name + " · " + r.Permission.Rule.Word() + " in " + sp.Name,
					detail: core.PermissionsPage(sp.Name), about: "tool mcp permission " + name,
					runs: []func(){func() { u.openPermissions(open) }}})
			}
		}
	}
	return c.items
}

func mcpHoldsAny(plan mcp.SpacePlan) bool {
	for _, x := range plan.Uses {
		if x.Source != mcp.FromBento && mcp.Route(x.Route) == mcp.ThroughBento {
			return true
		}
	}
	return false
}

func mcpCountBento(plan mcp.SpacePlan) int {
	n := 0
	for _, x := range plan.Uses {
		if x.Source == mcp.FromBento {
			n++
		}
	}
	return n
}

func spaceMCPHasItems(x mcp.Use) bool {
	return mcp.Route(x.Route) == mcp.ThroughBento || x.Remote() && mcp.Route(x.Route) != mcp.Off && mcp.Route(x.Route) != mcp.NotHere
}

func (u *UI) spaceMCPItems(f *spaceMCPForm, sp core.Space, x mcp.Use, r *spaceMCPRow) []menuItem {
	var out []menuItem
	if mcp.Route(x.Route) == mcp.ThroughBento {
		kept := mcp.KeptNothing
		if c, ok := u.mcpSrc.MCPCredential(x.URL); ok {
			kept = c.Kind
		}
		switch kept {
		case mcp.KeptSignIn:
			out = append(out, menuItem{id: "space-mcp-sign-out:" + x.Name, label: "Sign Out", action: func() { u.mcpSrc.SignOutMCPServer(x.URL) }})
		case mcp.KeptKey:
			out = append(out, menuItem{id: "space-mcp-key:" + x.Name, label: "Change Key…", action: func() { r.pasting = true }},
				menuItem{id: "space-mcp-sign-out:" + x.Name, label: "Remove Key", action: func() { u.mcpSrc.SignOutMCPServer(x.URL) }})
		default:
			if mcpLocal(x.URL) {
				break
			}
			run := u.signInViewOf(x.URL, x.Name, u.now)
			switch run.run.Step {
			case mcp.SignInWaiting:
				if run.link != "" {
					out = append(out, menuItem{id: "space-mcp-copy-link:" + x.Name, label: copyLinkLabel, action: func() { u.pendingCopy = run.link }})
				}
				out = append(out, menuItem{id: "space-mcp-open-again:" + x.Name, label: openAgainLabel, action: func() { u.mcpSrc.SignInMCP(x.URL) }},
					menuItem{id: "space-mcp-cancel-sign-in:" + x.Name, label: cancelSignInLabel, action: func() { u.mcpSrc.CancelMCPSignIn(x.URL) }})
			case mcp.SignInFinding:
				out = append(out, menuItem{id: "space-mcp-cancel-sign-in:" + x.Name, label: cancelSignInLabel, action: func() { u.mcpSrc.CancelMCPSignIn(x.URL) }})
			default:
				out = append(out, menuItem{id: "space-mcp-sign-in:" + x.Name, label: signInLabel, action: func() { u.mcpSrc.SignInMCP(x.URL) }},
					menuItem{id: "space-mcp-key:" + x.Name, label: "Paste a Key…", action: func() { r.pasting = true }})
			}
		}
		out = append(out, menuItem{id: "space-mcp-check:" + x.Name, label: "Check Again", disabled: u.mcpChecking(x.URL), action: func() { u.mcpSrc.CheckMCPServer(x.URL) }})
	}
	if x.Source == mcp.FromProject && mcp.Route(x.Route) == mcp.ThroughBento {
		hash := x.Hash()
		out = append(out, menuItem{id: "space-mcp-turn-off:" + x.Name, label: "Turn Off Here", action: func() {
			u.sink.Push(core.DecideMCPServer{SpaceID: sp.ID, Name: x.Name, Hash: hash, Scope: core.MCPNever, At: time.Now()})
		}})
	}
	if x.Remote() && mcp.Route(x.Route) != mcp.Off && mcp.Route(x.Route) != mcp.NotHere {
		set := func(fn func(*core.MCPServerSetting)) func() {
			return func() {
				m := cloneMCP(f.staged)
				if m.Servers == nil {
					m.Servers = map[string]core.MCPServerSetting{}
				}
				v := m.Servers[x.Name]
				fn(&v)
				if v == (core.MCPServerSetting{}) {
					delete(m.Servers, x.Name)
				} else {
					m.Servers[x.Name] = v
				}
				f.staged = m
			}
		}
		cur := f.staged.Servers[x.Name]
		out = append(out,
			menuItem{id: "space-mcp-agent:" + x.Name, label: "The Agent Signs In Itself", ticked: cur.Through == core.ThroughAgent, tickSlot: true,
				line: "from each agent's next start: it connects with /mcp, and claude asks before each call", action: set(func(v *core.MCPServerSetting) { v.Through = core.ThroughAgent })},
			menuItem{id: "space-mcp-default:" + x.Name, label: "As the Space Says", ticked: cur.Through == "", tickSlot: true,
				line: "who signs in is All servers' choice", action: set(func(v *core.MCPServerSetting) { v.Through = "" })},
		)
	}
	return out
}

func (u *UI) spaceMCPKeyField(gtx layout.Context, x mcp.Use, r *spaceMCPRow) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			border := theme.BorderLight
			if gtx.Source.Focused(&r.key) {
				border = theme.Accent
			}
			u.textField(&r.key, areaPane)
			return u.inputBox(gtx, border, theme.Bg, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				es := material.Editor(u.th.Theme, &r.key, "Paste "+x.Name+"'s key: it goes to the Keychain, never to a file")
				es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontUI, theme.TextSizeNote, theme.Text, theme.TextDim, theme.TextSelection
				return u.area("field:space-mcp-key:"+x.Name, es.Layout)(gtx)
			})
		}),
		hspace(theme.PadSmall),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.nowButton(gtx, &r.keep, "btn:space-mcp-keep-key:"+x.Name, "Keep Key")
		}),
	)
}
