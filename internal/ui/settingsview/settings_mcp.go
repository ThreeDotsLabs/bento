package settingsview

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type mcpSettings struct {
	seeded    bool
	keyCmds   map[string]string
	planned   bool
	oldAsked  bool
	removeOld map[string]*widget.Clickable
	rows      map[string]*mcpSignInRow
	spaces    map[core.ID]*widget.Clickable
	used      map[string]*widget.Clickable
	sw        mcpSwitch
}

type mcpSignInRow struct {
	signIn, signOut, change, keep widget.Clickable
	keySignIn                     widget.Clickable
	pasting                       bool
	key, cmd                      widget.Editor
	cmdSeen                       string
}

func (s *mcpSettings) seed(st *core.State) {
	if s.seeded {
		return
	}
	s.seeded = true
	s.keyCmds = maps.Clone(st.Settings.MCP.KeyCommands)
	if s.keyCmds == nil {
		s.keyCmds = map[string]string{}
	}
	s.rows = map[string]*mcpSignInRow{}
	s.spaces, s.used = map[core.ID]*widget.Clickable{}, map[string]*widget.Clickable{}
	s.planned, s.oldAsked = false, false
}

func cloneMCP(m core.MCPSettings) core.MCPSettings {
	m.Servers = maps.Clone(m.Servers)
	return m
}

func (s *mcpSettings) row(url string) *mcpSignInRow {
	r, ok := s.rows[url]
	if !ok {
		r = &mcpSignInRow{}
		r.key.SingleLine, r.key.Mask = true, '•'
		r.cmd.SingleLine = true
		s.rows[url] = r
	}
	return r
}

func (s *mcpSettings) commands(st *core.State) []core.Command {
	if !s.seeded {
		return nil
	}
	var out []core.Command
	for _, url := range slices.Sorted(maps.Keys(s.keyCmds)) {
		if s.keyCmds[url] != st.Settings.MCP.KeyCommands[url] {
			out = append(out, core.SetMCPKeyCommand{URL: url, Command: s.keyCmds[url]})
		}
	}
	for url := range st.Settings.MCP.KeyCommands {
		if _, ok := s.keyCmds[url]; !ok {
			out = append(out, core.SetMCPKeyCommand{URL: url})
		}
	}
	return out
}

func (u *SettingsView) McpPlan(space core.ID) (mcp.SpacePlan, bool) {
	if u.McpSrc == nil {
		return mcp.SpacePlan{}, false
	}
	return u.McpSrc.MCPSpacePlan(space)
}

func useOf(x mcp.Use) core.MCPServerUse {
	return core.MCPServerUse{Name: x.Name, Hash: x.Hash(), Host: x.Host(), Source: string(x.Source), Route: string(x.Route), Hold: string(x.Hold), Why: x.Why,
		URL: x.URL, Command: x.CommandLine(), Sends: x.Sends(), File: x.File}
}

func mcpValueFrom(sp core.Space, key string, set bool) string {
	switch {
	case slices.Contains(sp.MCPMine, key):
		return "space.local.yml"
	case set:
		return "space.yml"
	}
	return "the default"
}

type mcpKept struct {
	url    string
	names  []string
	spaces []string
	uses   []mcpKeptUse
	sends  string
}

type mcpKeptUse struct {
	space  core.ID
	name   string
	server string
}

func (u *SettingsView) mcpKeptURLs() []mcpKept {
	byURL := map[string]*mcpKept{}
	add := func(url, name string, sp *core.Space, sends string) {
		k := byURL[url]
		if k == nil {
			k = &mcpKept{url: url, sends: sends}
			byURL[url] = k
		}
		if name != "" && !slices.Contains(k.names, name) {
			k.names = append(k.names, name)
		}
		if sp != nil && !slices.Contains(k.spaces, sp.Name) {
			k.spaces = append(k.spaces, sp.Name)
			k.uses = append(k.uses, mcpKeptUse{space: sp.ID, name: sp.Name, server: name})
		}
	}
	for i := range u.State().Spaces {
		sp := &u.State().Spaces[i]
		plan, ok := u.McpPlan(sp.ID)
		if !ok {
			continue
		}
		for _, x := range plan.Uses {
			if x.Source == mcp.FromBento || !x.Remote() || mcpLocal(x.Source, x.URL) || mcp.Route(x.Route) != mcp.ThroughBento {
				continue
			}
			add(x.URL, x.Name, sp, x.Sends())
		}
	}
	for url := range u.Settings.mcp.keyCmds {
		add(url, "", nil, "")
	}
	out := make([]mcpKept, 0, len(byURL))
	for _, k := range byURL {
		out = append(out, *k)
	}
	waits := make(map[string]int, len(out))
	for _, k := range out {
		if u.mcpKeptNothing(k) {
			waits[k.url] = -1
		}
	}
	slices.SortFunc(out, func(a, b mcpKept) int {
		return cmp.Or(waits[a.url]-waits[b.url], strings.Compare(mcpKeptTitle(a), mcpKeptTitle(b)), strings.Compare(a.url, b.url))
	})
	return out
}

func HostOf(url string) string {
	return mcp.Server{URL: url, Transport: mcp.HTTP}.Host()
}

func (u *SettingsView) mcpPage(gtx layout.Context) layout.Dimensions {
	s := &u.Settings.mcp
	s.seed(u.State())
	if u.McpSrc != nil && !s.planned {
		s.planned = true
		for _, sp := range u.State().Spaces {
			u.McpSrc.RefreshMCPSpacePlan(sp.ID)
		}
	}
	if u.McpSrc != nil && !s.oldAsked {
		s.oldAsked = true
		u.McpSrc.RefreshMCPOldSignIns()
	}
	for key, c := range s.removeOld {
		if c.Clicked(gtx) && u.McpSrc != nil {
			u.McpSrc.RemoveMCPOldSignIn(key)
		}
	}
	for _, sp := range u.State().Spaces {
		if c := s.spaces[sp.ID]; c != nil && c.Clicked(gtx) {
			u.StackDialog(func() { u.OpenSpacePermissions(sp, PermChosenAll) })
			return layout.Dimensions{}
		}
	}
	for _, k := range u.mcpKeptURLs() {
		for _, use := range k.uses {
			if c := s.used[HostOf(k.url)+"\x00"+string(use.space)]; c != nil && c.Clicked(gtx) {
				if sp, ok := u.State().Space(use.space); ok {
					u.StackDialog(func() { u.OpenSpacePermissions(sp, use.server) })
					return layout.Dimensions{}
				}
			}
		}
	}
	for url, r := range s.rows {
		if u.McpSrc == nil {
			break
		}
		run := u.SignInViewOf(url, "", gtx.Now)
		ctl := u.SignInControlsOf("settings:" + url)
		if r.signIn.Clicked(gtx) {
			if ask := u.appAsk(url); ask.Needed {
				u.signInWithApp(ctl, run, url, u.ownAppOf(ownAppSettingsKey+url, ask))
			} else {
				u.SignInPress(ctl, run, gtx.Now)
			}
		}
		u.SignInExtras(gtx, ctl, run)
		if r.signOut.Clicked(gtx) {
			u.McpSrc.SignOutMCPServer(url)
		}
		if r.change.Clicked(gtx) {
			r.pasting = !r.pasting
			if r.pasting && r.cmdSeen != s.keyCmds[url] {
				r.cmdSeen = s.keyCmds[url]
				r.cmd.SetText(r.cmdSeen)
			}
		}
		if r.keep.Clicked(gtx) && strings.TrimSpace(r.key.Text()) != "" {
			u.McpSrc.PasteMCPKey(url, r.key.Text())
			r.key.SetText("")
			r.pasting = false
		}
		if r.pasting {
			if c := strings.TrimSpace(r.cmd.Text()); c != s.keyCmds[url] && (c != "" || s.keyCmds[url] != "") {
				if c == "" {
					delete(s.keyCmds, url)
				} else {
					s.keyCmds[url] = c
				}
				r.cmdSeen = c
			}
		}
	}
	b := u.NewRows(uiview.PageMCP)
	u.mcpRows(b)
	return u.LayoutRows(gtx, b)
}

func (u *SettingsView) mcpRows(b *PageRows) {
	s := &u.Settings.mcp
	s.seed(u.State())
	u.mcpSwitchRows(b)
	kept := u.mcpKeptURLs()
	const keptHelp = "What bento keeps for MCP servers on this Mac, in the Keychain as \"bento MCP\", one per server address. Agents in a sandbox never see these: bento's proxy adds them to each call."
	var need, signed, own []mcpKept
	add := func(k mcpKept) {
		r := s.row(k.url)
		b.InGroup(func(gtx layout.Context) layout.Dimensions {
			return u.Area("settings:mcp-kept:"+HostOf(k.url), func(gtx layout.Context) layout.Dimensions {
				return u.mcpKeptRow(gtx, k, r)
			})(gtx)
		})
		b.found("settings:mcp-kept:"+HostOf(k.url), HostOf(k.url), strings.Join(k.names, " ")+" "+strings.Join(k.spaces, " ")+" "+keptHelp)
	}
	for _, k := range kept {
		switch {
		case u.mcpSendsItsOwn(k):
			own = append(own, k)
		case u.mcpNeedsYou(k):
			need = append(need, k)
		default:
			signed = append(signed, k)
		}
	}
	section := "mcp-sign-ins"
	for _, g := range []struct {
		title string
		kept  []mcpKept
	}{{"Need you", need}, {"Signed in", signed}} {
		if len(g.kept) == 0 {
			continue
		}
		b.Group(section, g.title, nil)
		section = "mcp-signed-in"
		for _, k := range g.kept {
			add(k)
		}
	}
	if len(need)+len(signed) == 0 {
		b.Group(section, "Signed in", nil)
		b.Row(LookRow{ID: "settings:mcp-kept-none", Label: "Servers", Control: u.plainWords("", "Nothing yet", true),
			Line: "Servers bento manages for sandboxed agents ask to sign in when first called."}, keptHelp)
	}
	if len(own) > 0 {
		b.GroupWithLead("mcp-own-config", "Nothing to keep", "These servers send what they need from their own config, so bento keeps nothing for them.", nil)
		for _, k := range own {
			add(k)
		}
	}
	u.mcpOldRows(b)
	u.mcpSpaceRows(b)
}

const keychainUnreadWords = "bento couldn't read the Keychain: unlock it, or Paste a Key…"

func mcpKeptName(k mcpKept) string {
	if len(k.names) > 0 {
		return k.names[0]
	}
	return ""
}

func mcpKeptTitle(k mcpKept) string {
	if len(k.names) > 0 {
		return strings.Join(k.names, ", ")
	}
	return HostOf(k.url)
}

func (u *SettingsView) mcpSendsItsOwn(k mcpKept) bool {
	if k.sends == "" || u.Settings.mcp.keyCmds[k.url] != "" {
		return false
	}
	if u.McpSrc == nil {
		return true
	}
	c, ok := u.McpSrc.MCPCredential(k.url)
	return !ok || c.Kind == mcp.KeptNothing || c.Again
}

func (u *SettingsView) mcpNeedsYou(k mcpKept) bool {
	if u.McpSrc != nil {
		if c, ok := u.McpSrc.MCPCredential(k.url); ok && (c.Again || c.Unread != "") {
			return u.Settings.mcp.keyCmds[k.url] == ""
		}
	}
	return u.mcpKeptNothing(k)
}

func (u *SettingsView) mcpKeptNothing(k mcpKept) bool {
	kept := mcp.KeptNothing
	if u.McpSrc != nil {
		if c, ok := u.McpSrc.MCPCredential(k.url); ok {
			kept = c.Kind
		}
	}
	return kept == mcp.KeptNothing && u.Settings.mcp.keyCmds[k.url] == "" && k.sends == ""
}

func (u *SettingsView) mcpKeptRow(gtx layout.Context, k mcpKept, r *mcpSignInRow) layout.Dimensions {
	s := &u.Settings.mcp
	kept, account, unread, read, again := mcp.KeptNothing, "", "", false, false
	if u.McpSrc != nil {
		if c, ok := u.McpSrc.MCPCredential(k.url); ok {
			kept, account, unread, read, again = c.Kind, c.Account, c.Unread, true, c.Again
		}
	}
	host := HostOf(k.url)
	ask := u.appAsk(k.url)
	run := u.SignInViewOf(k.url, mcpKeptName(k), gtx.Now)
	ctl := u.SignInControlsOf("settings:" + k.url)
	words, under, ink := "", "", StateFine()
	var status, more layout.Widget
	var actions []layout.Widget
	switch {
	case kept == mcp.KeptSignIn && !again || run.Done():
		words = "Signed in"
		switch {
		case account != "":
			under = account
		case read && kept == mcp.KeptSignIn:
			under = run.Name + " didn't say as whom"
		}
		if run.Done() {
			ago := uiview.Ago(gtx.Now, run.Run.Ended)
			if under == "" {
				under = uiview.UpperFirst(ago)
			} else {
				under += ", " + ago
			}
		}
		actions = append(actions, u.smallButton(&r.signOut, "btn:mcp-sign-out:"+host, "Sign Out"))
	case kept == mcp.KeptKey && !again || s.keyCmds[k.url] != "":
		words = "Key in Keychain"
		if kept != mcp.KeptKey {
			words, under = "Key from a command", s.keyCmds[k.url]
		}
		label := "Change Key…"
		if r.pasting {
			label = "Cancel"
		}
		actions = append(actions, u.smallButton(&r.change, "btn:mcp-change-key:"+host, label))
	case k.sends != "":
		if !strings.HasSuffix(k.sends, " in its address") {
			words, under = "Sends its own", k.sends
		}
	case unread != "" && !run.Over():
		words, under, ink = "Can't be read", "Unlock the Keychain, or paste a key.", StateBad()
		actions = append(actions, u.smallButton(&r.change, "btn:mcp-change-key:"+host, "Paste a Key…"))
	default:
		words, ink = mcpNeedsSignInWords, StateWaits()
		if again {
			words, under = mcpSignInAgainWords, "The one kept couldn't be renewed."
		}
		if run.Over() {
			status = func(gtx layout.Context) layout.Dimensions {
				return u.SignInState(gtx, "settings:mcp-kept:"+host+":status", run.Narrow())
			}
		}
		main := "btn:mcp-sign-in:" + host
		if run.Main == uiview.OpenAgainLabel {
			main = "btn:mcp-open-again:" + host
		}
		switch {
		case run.Run.Step == mcp.SignInFinding:
			actions = append(actions, func(gtx layout.Context) layout.Dimensions {
				return u.dimLink(gtx, &ctl.Cancel, "btn:mcp-cancel-sign-in:"+host, uiview.CancelSignInLabel)
			})
		case !run.Waits && !ask.Needed:
			label := "Paste a Key…"
			if r.pasting {
				label = "Cancel"
			}
			actions = append(actions, func(gtx layout.Context) layout.Dimensions {
				return u.dimLink(gtx, &r.change, "btn:mcp-change-key:"+host, label)
			})
		}
		actions = append(actions, func(gtx layout.Context) layout.Dimensions {
			return u.SignInMain(gtx, &r.signIn, ctl, main, run, uiview.SignInRow)
		})
		if run.Run.Step == mcp.SignInWaiting && u.mcpKeptNothing(k) {
			more = func(gtx layout.Context) layout.Dimensions {
				return u.SignInLinks(gtx, ctl, "mcp-", host, run, true)
			}
		}
	}
	if r.pasting {
		more = func(gtx layout.Context) layout.Dimensions { return u.mcpKeyFields(gtx, k, r) }
	}
	if ask.Needed {
		below := more
		more = func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if below == nil {
						return layout.Dimensions{}
					}
					return layout.Inset{Bottom: 8}.Layout(gtx, below)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.OwnAppBlock(gtx, ownAppSettingsKey, k.url, kit.CmpOr(mcpKeptName(k), host), ask)
				}),
			)
		}
	}
	used := func(gtx layout.Context) layout.Dimensions { return u.mcpKeptUsed(gtx, k) }
	t := Thing{ID: "mcp-kept:" + host, Tile: u.Monogram(mcpKeptTitle(k)), Name: mcpKeptTitle(k), Beside: host, BesideMono: true,
		State: words, StateUnder: under, Ink: ink, StateW: status, After: used, Actions: Actions(actions...), More: more}
	if t.Name == host {
		t.Beside = ""
	}
	return u.ThingView(gtx, t)
}

func (u *SettingsView) mcpKeptUsed(gtx layout.Context, k mcpKept) layout.Dimensions {
	s := &u.Settings.mcp
	host := HostOf(k.url)
	{
		if len(k.uses) == 0 {
			return u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "No space uses it now").Layout(gtx)
		}
		children := []layout.FlexChild{layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Used in ").Layout)}
		for i, use := range k.uses {
			key := host + "\x00" + string(use.space)
			c := s.used[key]
			if c == nil {
				c = &widget.Clickable{}
				s.used[key] = c
			}
			if i > 0 {
				children = append(children, layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, ", ").Layout))
			}
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.dimLink(gtx, c, "link:mcp-used:"+host+":"+use.name, use.name+" ›")
			}))
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, children...)
	}
}

const mcpNeedsSignInWords = "Needs a sign-in"

func (u *SettingsView) mcpSpaceRows(b *PageRows) {
	s := &u.Settings.mcp
	if len(u.State().Spaces) == 0 {
		return
	}
	b.Group("mcp-spaces", "Each space's own", nil)
	for _, sp := range u.State().Spaces {
		c := s.spaces[sp.ID]
		if c == nil {
			c = &widget.Clickable{}
			s.spaces[sp.ID] = c
		}
		counts := u.spaceCountWords(sp)
		line := ""
		if !sp.MCP.Equal(core.MCPSettings{}) {
			line = "Its own sign-in settings, on its page under All servers."
		}
		b.InGroup(func(gtx layout.Context) layout.Dimensions {
			return u.Area("settings:mcp-space:"+sp.Name, func(gtx layout.Context) layout.Dimensions {
				return u.spaceLinkRow(gtx, "mcp-space:"+sp.Name, "link:mcp-space-open:"+sp.Name, sp.Name, counts, "settings:mcp-space:"+sp.Name+":counts", line, c)
			})(gtx)
		})
		b.found("link:mcp-space-open:"+sp.Name, core.PermissionsPage(sp.Name), counts+". Which tools agents may call is set per space, on its own MCP and permissions page. When a space has no setting of its own, bento holds its servers' sign-ins and keys, and their writes wait for a card.")
	}
}

func (u *SettingsView) spaceCountWords(sp core.Space) string {
	plan, ok := u.McpPlan(sp.ID)
	if !ok || u.McpSrc == nil {
		return "Not read yet"
	}
	uses, connectors, _ := u.permsServers(sp, plan)
	need := 0
	for _, x := range uses {
		if u.McpRowStatus(sp, useOf(x)).Group == McpGroupNeedsYou {
			need++
		}
	}
	out := kit.Plural(len(uses)+len(connectors), "server", "servers")
	if need > 0 {
		out += ", " + kit.Plural(need, "needs", "need") + " you"
	}
	if c := u.spaceToolCounts(sp, uses, connectors); c != "" {
		out += ". " + uiview.UpperFirst(c)
	}
	return out
}

func (u *SettingsView) spaceToolWords(sp core.Space) string {
	plan, ok := u.McpPlan(sp.ID)
	if !ok || u.McpSrc == nil {
		return "Not read yet"
	}
	uses, connectors, _ := u.permsServers(sp, plan)
	return uiview.UpperFirst(kitOr(u.spaceToolCounts(sp, uses, connectors), "No tool read yet"))
}

func (u *SettingsView) spaceToolCounts(sp core.Space, uses []mcp.Use, connectors []string) string {
	runs, asks, off := 0, 0, 0
	for _, x := range append(slices.Clone(uses), connectorUses(connectors)...) {
		r, a, o := u.McpSrc.MCPServerCounts(sp.ID, x)
		runs, asks, off = runs+r, asks+a, off+o
	}
	return strings.ReplaceAll(mcp.CountWords(runs, asks, off), " · ", ", ")
}

func connectorUses(names []string) []mcp.Use {
	out := make([]mcp.Use, 0, len(names))
	for _, n := range names {
		out = append(out, mcp.Use{Server: mcp.Server{Name: n, Source: mcp.FromUser}})
	}
	return out
}

const ownAppSettingsKey = "settings:"

func (u *SettingsView) mcpKeyFields(gtx layout.Context, k mcpKept, r *mcpSignInRow) layout.Dimensions {
	host := HostOf(k.url)
	name := kit.CmpOr(mcpKeptName(k), host)
	gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(560))
	line := func(label string, w layout.Widget) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					px := gtx.Dp(ownAppKindW)
					gtx.Constraints.Min.X, gtx.Constraints.Max.X = px, px
					return u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, label).Layout(gtx)
				}),
				layout.Flexed(1, w),
			)
		})
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		line("Key", func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return u.LineField(gtx, &r.key, "field:mcp-key:"+host, u.secretsKept("Paste it: it goes to the Keychain, never to a file"), false, false, false)
				}),
				kit.Hspace(theme.PadSmall),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.SmallButton(gtx, &r.keep, "btn:mcp-keep-key:"+host, "Keep Key", false)
				}),
			)
		}),
		line("", func(gtx layout.Context) layout.Dimensions {
			return u.GoogleKeyLine(gtx, r.key.Text(), ownAppSettingsKey, k.url, &r.keySignIn)
		}),
		kit.Vspace(6),
		line("Or a command", func(gtx layout.Context) layout.Dimensions {
			return u.LineField(gtx, &r.cmd, "field:mcp-key-command:"+host, `op read "op://Private/`+name+`/key"`, true, true, false)
		}),
		line("", u.ownAppNote("mcp-key-command-note:"+host, "Runs on your Mac each time "+name+" needs the key; kept when you stop typing.", theme.TextDim)),
	)
}

func (u *SettingsView) mcpHasOldSignIns() bool {
	if u.McpSrc == nil {
		return false
	}
	old, read := u.McpSrc.MCPOldSignIns()
	return read && len(old) > 0
}

func (u *SettingsView) mcpOldRows(b *PageRows) {
	s := &u.Settings.mcp
	if u.McpSrc == nil {
		return
	}
	old, read := u.McpSrc.MCPOldSignIns()
	if !read || len(old) == 0 {
		return
	}
	if s.removeOld == nil {
		s.removeOld = map[string]*widget.Clickable{}
	}
	b.Group("mcp-old", "Sign-ins agents made themselves", nil)
	for _, o := range old {
		o := o
		c := s.removeOld[o.Key]
		if c == nil {
			c = &widget.Clickable{}
			s.removeOld[o.Key] = c
		}
		b.Thing(Thing{ID: "btn:mcp-remove-old:" + o.Server, Tile: u.Monogram(o.Server), Name: o.Server, Beside: o.URL, BesideMono: true,
			Line:    "Not used while bento holds sign-ins. An agent can sign in again with /mcp.",
			Actions: u.smallButton(c, "btn:mcp-remove-old:"+o.Server, "Remove It")}, o.Server+" old sign-in",
			"claude's own /mcp sign-ins in the shared Claude folder (home: shared), from before bento held them. They stay until you remove them.")
	}
}
