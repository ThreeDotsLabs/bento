package settingsview

import (
	"maps"
	"slices"
	"strings"
	"time"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/search"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type SpaceMCPForm struct {
	Loaded     core.ID
	staged     core.MCPSettings
	edits      []core.MCPToolRule
	edited     int
	reviews    map[string]*PermsReview
	checked    map[string]bool
	rows       map[string]*spaceMCPRow
	Perms      uiview.PermsPage
	changes    core.ChangeRules
	tracks     map[string]*githubCell
	changesAll bool
}

type spaceMCPRow struct {
	action, more, keep, list widget.Clickable
	keySignIn                widget.Clickable
	menu                     menus.Menu
	pasting                  bool
	key                      widget.Editor
}

func (f *SpaceMCPForm) Load(st *core.State, sp core.Space) {
	if f.Loaded == sp.ID {
		return
	}
	*f = SpaceMCPForm{Loaded: sp.ID, staged: cloneMCP(sp.MCP), rows: map[string]*spaceMCPRow{}, checked: map[string]bool{}, changes: cloneChanges(sp.Changes)}
	f.Perms.Reset()
	f.Perms.Who.Value = string(f.staged.Through)
}

func (f *SpaceMCPForm) Reseed(sp core.Space) {
	f.staged, f.edits, f.reviews = cloneMCP(sp.MCP), nil, nil
	f.changes = cloneChanges(sp.Changes)
	f.edited++
	f.Perms.Who.Value = string(f.staged.Through)
}

func (f *SpaceMCPForm) row(name string) *spaceMCPRow {
	r := f.rows[name]
	if r == nil {
		r = &spaceMCPRow{}
		r.key.SingleLine, r.key.Mask = true, '•'
		r.menu.Area.Activation = pointer.ButtonPrimary
		r.menu.Area.AbsolutePosition = true
		f.rows[name] = r
	}
	return r
}

func (f *SpaceMCPForm) edit(r core.MCPToolRule) {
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

func (f *SpaceMCPForm) saved() {
	if len(f.edits) > 0 {
		f.edits = nil
		f.edited++
	}
	f.reviews = nil
}

func (f *SpaceMCPForm) commands(st *core.State, sp core.Space, project bool) []core.Command {
	if f.Loaded != sp.ID {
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
	if !sameChanges(f.changes, sp.Changes) {
		out = append(out, core.SetSpaceChanges{SpaceID: sp.ID, Changes: cloneChanges(f.changes)})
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
	McpGroupNeedsYou = iota
	McpGroupOn
	McpGroupOff
	McpGroupNotHeld
	McpGroups
)

var mcpGroupNames = [McpGroups]string{"Need you", "On", "Off", "Not held"}

func (u *SettingsView) McpRowStatus(sp core.Space, x core.MCPServerUse) uiview.McpStatus {
	who, _ := u.SpaceAgent(sp)
	switch mcp.Route(x.Route) {
	case mcp.Off:
		if mcp.Refused(x.Why) {
			return uiview.McpStatus{Group: McpGroupOff, Words: "Off", Detail: x.Why, Ink: theme.TextDim}
		}
		decided, on := u.State().MCPConsented(sp.ID, "", x.Name, x.Hash)
		var tasks []string
		for _, c := range u.State().MCP.Consents {
			if c.SpaceID == sp.ID && c.Name == x.Name && c.Hash == x.Hash && c.WorktreeID != "" && c.Use {
				if wt, ok := u.State().Worktree(c.WorktreeID); ok {
					tasks = append(tasks, wt.DisplayName())
				}
			}
		}
		switch {
		case decided && on:
			return uiview.McpStatus{Group: McpGroupOn, Words: "Off at its start · on since", Ink: theme.TextDim,
				How: "You allowed it after this agent started: it gets it when it restarts."}
		case decided && !on:
			return uiview.McpStatus{Group: McpGroupOff, Words: "Off · you said Never", Ink: theme.TextDim, Action: "Review…",
				How: "Nothing asks about it again; Review… takes Never back."}
		case len(tasks) > 0:
			return uiview.McpStatus{Group: McpGroupOn, Words: "On for " + strings.Join(tasks, ", ") + " only", Ink: theme.Text, Action: "Review…",
				How: "Used by the agents of " + strings.Join(tasks, ", ") + " until the worktree goes; Review… widens it to the space."}
		}
		s := uiview.McpStatus{Group: McpGroupNeedsYou, Words: "Off · new in .mcp.json", Ink: uiview.SbAmber(), Action: "Review…",
			Detail: who + " can ask for it; you decide.", How: "From the repository's .mcp.json. Until you say so, no agent of " + sp.Name + " talks to it."}
		if u.State().MCPPutAside(sp.ID, x.Name, x.Hash) {
			s.Detail = "You said Not Now; " + who + " can still ask for it."
		}
		return s
	case mcp.TurnedOff:
		return uiview.McpStatus{Group: McpGroupOff, Words: "Off in " + sp.Name, Ink: theme.TextDim,
			How: "Every tool of it is off here: agents in " + sp.Name + " don't get " + x.Name + ". What bento keeps for it stays for other spaces."}
	case mcp.NotHere:
		if x.Why == mcp.WhyReplaced {
			return uiview.McpStatus{Group: McpGroupNotHeld, Words: "Replaced by bento's github", Ink: theme.TextDim,
				Detail: "Your own github server gives way in bento's agents: the same GitHub, read-only, by your grants; writes go through cards."}
		}
		return uiview.McpStatus{Group: McpGroupNotHeld, Words: "Not in this sandbox", Detail: x.Why, Ink: theme.TextDim}
	case mcp.Beside:
		return uiview.McpStatus{Group: McpGroupNotHeld, Words: "Not held · stdio, runs beside the agent", Ink: theme.TextDim, Detail: inSandboxListed(sp),
			How: "It runs " + x.Command + " beside the agent, as you; bento can't hold its calls, so " + who + " asks before each."}
	case mcp.AsTheAgentHasIt:
		switch x.Why {
		case mcp.WhyAgentsChoice:
			return uiview.McpStatus{Group: McpGroupOn, Words: "On · signs in itself", Ink: theme.Text, Detail: inSandboxListed(sp),
				How: "The agent connects and signs in with /mcp; " + who + " asks before each call, and bento's bar answers."}
		case mcp.WhyNoSandbox:
			return uiview.McpStatus{Group: McpGroupNotHeld, Words: "As Claude Code has it · no sandbox", Ink: theme.TextDim,
				How: "No sandbox: the agent can reach everything on your Mac anyway, so its servers go as Claude has them, with Claude's own prompts."}
		}
		return uiview.McpStatus{Group: McpGroupNotHeld, Words: "As Claude Code has it", Detail: x.Why, Ink: theme.TextDim}
	}
	how := "Through bento's proxy at " + x.Host + ": "
	if r, ok := u.mcpReach(x.URL); ok && !r.Answers {
		return uiview.McpStatus{Group: McpGroupNeedsYou, Words: "Not answering · nothing listens at " + r.Addr + " · checked " + r.At.Format("15:04"), Ink: StateBad(),
			Action: "Check Again", How: how + "bento checks the address when this page opens and on Check Again.", Checking: u.mcpChecking(x.URL)}
	}
	on := ""
	if mcp.Source(x.Source) == mcp.FromProject {
		on = "on in this space"
	}
	ready := func(words string) uiview.McpStatus {
		return uiview.McpStatus{Group: McpGroupOn, Words: "Ready · " + words, Detail: on, Ink: theme.Text, How: how + "no key enters the sandbox; " + mcpHoldWords(sp, x)}
	}
	switch {
	case mcpLocal(x.Source, x.URL):
		return ready("its own sign-in")
	case x.Sends != "":
		return ready("sends " + x.Sends)
	}
	again := false
	if u.McpSrc != nil {
		if k, ok := u.McpSrc.MCPKeyRefused(x.URL); ok {
			return uiview.McpStatus{Group: McpGroupNeedsYou, Words: k.Error(), Ink: StateBad(),
				How: how + "bento keeps a key for it, which the server refused at " + k.At.Format("15:04") + ": calls fail until you change it."}
		}
		if c, ok := u.McpSrc.MCPCredential(x.URL); ok {
			again = c.Again
			switch {
			case c.Again:
			case c.Unread != "":
				return uiview.McpStatus{Group: McpGroupNeedsYou, Words: keychainUnreadWords, Ink: StateBad(),
					How: how + "bento keeps its sign-in or key in the Keychain, which didn't answer: " + c.Unread}
			case c.Kind == mcp.KeptSignIn && c.Account != "":
				return ready("signed in as " + c.Account)
			case c.Kind == mcp.KeptSignIn:
				return ready("signed in")
			case c.Kind == mcp.KeptKey:
				return ready("key in Keychain")
			}
		}
	}
	if u.State().Settings.MCP.KeyCommands[x.URL] != "" {
		return ready("key from a command")
	}
	run := u.SignInViewOf(x.URL, x.Name, u.Now())
	if run.Done() {
		return ready("signed in")
	}
	s := uiview.McpStatus{Group: McpGroupNeedsYou, Words: "Needs a sign-in", Detail: on, Ink: uiview.SbAmber(), Action: run.Main, SignIn: &run,
		How: how + "bento keeps the sign-in in the Keychain and adds it to each call; " + mcpHoldWords(sp, x)}
	if again {
		s.Words, s.How = mcpSignInAgainWords, how+"the sign-in bento kept couldn't be renewed, or "+x.Name+" refused it: a call waits for a new one; "+mcpHoldWords(sp, x)
	}
	if run.Over() {
		s.Words, s.Ink, s.Detail = run.Words, run.Ink, run.Detail
	}
	return s
}

func (u *SettingsView) mcpKeptWord(url string) string {
	if u.State().Settings.MCP.KeyCommands[url] != "" {
		return "key"
	}
	if u.McpSrc != nil {
		if _, ok := u.McpSrc.MCPKeyRefused(url); ok {
			return "key"
		}
		if c, ok := u.McpSrc.MCPCredential(url); ok && c.Kind == mcp.KeptKey {
			return "key"
		}
	}
	return "sign-in"
}

const mcpSignInAgainWords = "Needs a sign-in again"

func (u *SettingsView) mcpChecking(url string) bool {
	return u.McpSrc != nil && url != "" && u.McpSrc.MCPChecking(url)
}

func (u *SettingsView) McpRowAct(s uiview.McpStatus, ctl *uiview.SignInControls, url string, now time.Time, review func()) {
	switch {
	case s.SignIn != nil:
		u.SignInPress(ctl, *s.SignIn, now)
	case s.Action == "Review…":
		review()
	case s.Action == "Check Again" && !s.Checking && u.McpSrc != nil:
		u.McpSrc.CheckMCPServer(url)
	}
}

func mcpHoldWords(sp core.Space, x core.MCPServerUse) string {
	yours := mcp.Source(x.Source) == mcp.FromUser || mcp.Source(x.Source) == mcp.FromLocal
	if sp.MCP.HoldsWrites(x.Name, yours) {
		return "a write waits on a card."
	}
	return "its writes go through."
}

func (u *SettingsView) mcpReach(url string) (mcp.Reach, bool) {
	if u.McpSrc == nil || url == "" {
		return mcp.Reach{}, false
	}
	return u.McpSrc.MCPReach(url)
}

func (u *SettingsView) OpenSpaceMCP(sp core.Space, server ...string) {
	if len(server) > 0 {
		u.OpenPermissions(core.OpenPermissions{SpaceID: sp.ID, Server: server[0]})
		return
	}
	u.OpenSpaceSettingsOn(sp, uiview.SpaceTabMCP)
	u.ShownDialog().MCP().Load(u.State(), sp)
}

func (u *SettingsView) OpenSpacePermissions(sp core.Space, server string) {
	u.OpenSpaceSettingsOn(sp, uiview.SpaceTabMCP)
	f := u.ShownDialog().MCP()
	f.Load(u.State(), sp)
	f.Perms.Choose(server)
}

func (u *SettingsView) ShowPaneOf(sp core.Space, key string) {
	if u.ShownDialog().Kind() != uiview.DialogSpaceSettings || u.ShownDialog().SpaceTab() != uiview.SpaceTabMCP {
		return
	}
	f := u.ShownDialog().MCP()
	switch key {
	case "mac.github-reads", "mac.github-writes":
		f.Load(u.State(), sp)
		f.Perms.Choose(PermChosenGitHub)
	case "mac.changes":
		f.Load(u.State(), sp)
		f.Perms.Land = uiview.PermLanding{Pending: true, Server: core.BentoServer}
		f.Perms.Picked = true
	}
}

func (u *SettingsView) spaceMCPSearch() []search.SearchItem {
	if u.McpSrc == nil {
		return nil
	}
	var out []search.SearchItem
	for _, sp := range u.State().Spaces {
		sp := sp
		out = append(out, search.SearchItem{Kind: search.SearchAction, Id: "action:space-mcp:" + string(sp.ID), Title: sp.Name + " MCP and permissions", Detail: core.PermissionsPage(sp.Name) + ": what its agents may call and read, server by server",
			About: "mcp servers permissions tools off asks runs sign in keys github reads " + sp.Name, Runs: []func(){func() { u.OpenSpaceMCP(sp) }}})
		plan, ok := u.McpPlan(sp.ID)
		if !ok {
			u.McpSrc.RefreshMCPSpacePlan(sp.ID)
			continue
		}
		for _, x := range plan.Uses {
			if x.Source == mcp.FromBento {
				continue
			}
			st := u.McpRowStatus(sp, useOf(x))
			if st.Group != McpGroupNeedsYou {
				continue
			}
			name := x.Name
			run := func() { u.OpenSpaceMCP(sp, name) }
			out = append(out, search.SearchItem{Kind: search.SearchAction, Id: "action:space-mcp-server:" + string(sp.ID) + ":" + name, Title: name + " · MCP server of " + sp.Name,
				Detail: st.Words + " · " + st.Action, About: "mcp server " + sp.Name, Runs: []func(){run}})
		}
	}
	return append(out, u.permsToolSearch()...)
}

type PermSearchCache struct {
	key   uint64
	built bool
	items []search.SearchItem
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

func (u *SettingsView) PermsWorldKey() uint64 {
	h := mixRules(mixRules(uint64(1469598103934665603), u.State().MCP.Rules), u.State().Settings.Permissions.Tools)
	if u.McpSrc != nil {
		h ^= u.McpSrc.MCPToolsGen()
	}
	for _, sp := range u.State().Spaces {
		h = mixRules(mixString(h, string(sp.ID)), sp.MCP.Rules)
		if plan, ok := u.McpPlan(sp.ID); ok {
			h = (h ^ uint64(plan.Read.UnixNano()) ^ uint64(len(plan.Uses))) * 1099511628211
		}
	}
	return h
}

func (u *SettingsView) permsToolSearch() []search.SearchItem {
	c := &u.PermSearch
	h := u.PermsWorldKey()
	if c.built && c.key == h {
		return c.items
	}
	c.built, c.key, c.items = true, h, nil
	for _, sp := range u.State().Spaces {
		plan, ok := u.McpPlan(sp.ID)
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
			for _, r := range u.McpSrc.MCPToolRows(sp.ID, x) {
				open := core.OpenPermissions{SpaceID: sp.ID, Server: server, Tool: r.Tool.Name}
				c.items = append(c.items, search.SearchItem{Kind: search.SearchAction, Id: "action:perms-tool:" + string(sp.ID) + ":" + server + ":" + r.Tool.Name,
					Title:  r.Tool.Name + " · " + name + " · " + r.Permission.Rule.Level() + " in " + sp.Name,
					Detail: core.PermissionsPage(sp.Name), About: "tool mcp permission " + name,
					Runs: []func(){func() { u.OpenPermissions(open) }}})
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

func (u *SettingsView) spaceMCPItems(f *SpaceMCPForm, sp core.Space, x mcp.Use, r *spaceMCPRow) []menus.MenuItem {
	var out []menus.MenuItem
	if mcp.Route(x.Route) == mcp.ThroughBento {
		kept := mcp.KeptNothing
		if c, ok := u.McpSrc.MCPCredential(x.URL); ok {
			kept = c.Kind
		}
		switch kept {
		case mcp.KeptSignIn:
			out = append(out, menus.MenuItem{Id: "space-mcp-sign-out:" + x.Name, Label: "Sign Out", Action: func() { u.McpSrc.SignOutMCPServer(x.URL) }})
		case mcp.KeptKey:
			out = append(out, menus.MenuItem{Id: "space-mcp-key:" + x.Name, Label: "Change Key…", Action: func() { r.pasting = true }},
				menus.MenuItem{Id: "space-mcp-sign-out:" + x.Name, Label: "Remove Key", Action: func() { u.McpSrc.SignOutMCPServer(x.URL) }})
		default:
			if mcpLocal(x.Source, x.URL) {
				break
			}
			run := u.SignInViewOf(x.URL, x.Name, u.Now())
			switch run.Run.Step {
			case mcp.SignInWaiting:
				if run.Link != "" {
					out = append(out, menus.MenuItem{Id: "space-mcp-copy-link:" + x.Name, Label: uiview.CopyLinkLabel, Action: func() { u.SetPendingCopy(run.Link) }})
				}
				out = append(out, menus.MenuItem{Id: "space-mcp-open-again:" + x.Name, Label: uiview.OpenAgainLabel, Action: func() { u.McpSrc.SignInMCP(x.URL) }},
					menus.MenuItem{Id: "space-mcp-cancel-sign-in:" + x.Name, Label: uiview.CancelSignInLabel, Action: func() { u.McpSrc.CancelMCPSignIn(x.URL) }})
			case mcp.SignInFinding:
				out = append(out, menus.MenuItem{Id: "space-mcp-cancel-sign-in:" + x.Name, Label: uiview.CancelSignInLabel, Action: func() { u.McpSrc.CancelMCPSignIn(x.URL) }})
			default:
				if ask := u.appAsk(x.URL); ask.Needed {
					out = append(out, menus.MenuItem{Id: "space-mcp-sign-in:" + x.Name, Label: uiview.SignInLabel, Action: func() {
						u.McpSrc.SignInMCPWith(x.URL, u.ownAppOf(ownAppSpaceKey+x.URL, ask).app())
					}})
					break
				}
				out = append(out, menus.MenuItem{Id: "space-mcp-sign-in:" + x.Name, Label: uiview.SignInLabel, Action: func() { u.McpSrc.SignInMCP(x.URL) }},
					menus.MenuItem{Id: "space-mcp-key:" + x.Name, Label: "Paste a Key…", Action: func() { r.pasting = true }})
			}
		}
		checking := ""
		if u.mcpChecking(x.URL) {
			checking = "checking"
		}
		out = append(out, menus.MenuItem{Id: "space-mcp-check:" + x.Name, Label: "Check Again", Action: func() { u.McpSrc.CheckMCPServer(x.URL) }}.Unless(checking))
	}
	if x.Source == mcp.FromProject && mcp.Route(x.Route) == mcp.ThroughBento {
		hash := x.Hash()
		out = append(out, menus.MenuItem{Id: "space-mcp-turn-off:" + x.Name, Label: "Turn " + x.Name + " Off in " + sp.Name, Action: func() {
			u.Sink().Push(core.DecideMCPServer{SpaceID: sp.ID, Name: x.Name, Hash: hash, Scope: core.MCPNever, At: time.Now()})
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
			menus.MenuItem{Id: "space-mcp-bento:" + x.Name, Label: "Through bento", Radio: true, Ticked: cur.Through == core.ThroughBento, TickSlot: true,
				Line: "from each agent's next start: bento keeps its sign-in and holds its writes", Action: set(func(v *core.MCPServerSetting) { v.Through = core.ThroughBento })},
			menus.MenuItem{Id: "space-mcp-agent:" + x.Name, Label: "Each Agent on Its Own", Radio: true, Ticked: cur.Through == core.ThroughAgent, TickSlot: true,
				Line: "from each agent's next start: it signs in with /mcp and calls " + x.Name + " directly, and claude asks before each call", Action: set(func(v *core.MCPServerSetting) { v.Through = core.ThroughAgent })},
			menus.MenuItem{Id: "space-mcp-default:" + x.Name, Label: "As the Space Says", Radio: true, Ticked: cur.Through == "", TickSlot: true,
				Line: "All servers' MCP servers choice, then This Mac's", Action: set(func(v *core.MCPServerSetting) { v.Through = "" })},
		)
	}
	if x.Route == mcp.ThroughBento && x.Remote() && !mcpLocal(x.Source, x.URL) {
		entry := "settings:mcp-kept:" + HostOf(x.URL)
		line := "its " + u.mcpKeptWord(x.URL) + " is kept once for every space that uses " + HostOf(x.URL)
		out = append(out, menus.Separator(), menus.MenuItem{Id: "link:perms-sign-ins:" + x.Name, Label: "Settings › MCP Sign-ins…", Line: line, Action: func() {
			u.StackDialog(func() {
				u.OpenSettingsAt(uiview.PageMCP)
				u.Settings.jump = settingsJump{pending: true, page: uiview.PageMCP, section: "mcp-sign-ins", entry: entry}
			})
		}})
	}
	return out
}

const ownAppSpaceKey = "space:"

func (u *SettingsView) spaceMCPKeyField(gtx layout.Context, x mcp.Use, r *spaceMCPRow) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return u.LineField(gtx, &r.key, "field:space-mcp-key:"+x.Name, u.secretsKept("Paste "+x.Name+"'s key: it goes to the Keychain, never to a file"), false, false, false)
				}),
				kit.Hspace(theme.PadSmall),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.NowButton(gtx, &r.keep, "btn:space-mcp-keep-key:"+x.Name, "Keep Key")
				}),
			)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.GoogleKeyLine(gtx, r.key.Text(), ownAppSpaceKey, x.URL, &r.keySignIn)
		}),
	)
}

func inSandboxListed(sp core.Space) string {
	if p, ok := sandbox.NetworkPartsRun(sp.Sandbox); ok && p.Internet == core.InternetListed && !p.Host {
		return sandbox.InSandboxListedLine
	}
	return ""
}
