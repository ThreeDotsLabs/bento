package settingsview

import (
	"maps"
	"slices"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"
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
}

type mcpSignInRow struct {
	signIn, signOut, change, keep widget.Clickable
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
		URL: x.URL, Command: x.CommandLine(), Sends: x.Sends()}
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
			if x.Source == mcp.FromBento || !x.Remote() || mcpLocal(x.URL) || mcp.Route(x.Route) != mcp.ThroughBento {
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
	slices.SortFunc(out, func(a, b mcpKept) int { return strings.Compare(HostOf(a.url), HostOf(b.url)) })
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
			u.SignInPress(ctl, run, gtx.Now)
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
	kept := u.mcpKeptURLs()
	b.Group("mcp-sign-ins", "Kept by bento", nil)
	const keptHelp = "What bento keeps for MCP servers on this Mac, in the Keychain as \"bento MCP\", one per server address. Agents in a sandbox never see these: bento's proxy adds them to each call."
	if len(kept) == 0 {
		b.Row(LookRow{ID: "settings:mcp-kept-none", Label: "Servers", Control: u.plainWords("", "Nothing yet", true),
			Line: "A server bento holds for a sandboxed agent asks for its sign-in when a call needs one."}, keptHelp)
	}
	for _, k := range kept {
		k := k
		r := s.row(k.url)
		b.InGroup(func(gtx layout.Context) layout.Dimensions {
			return u.Area("settings:mcp-kept:"+HostOf(k.url), func(gtx layout.Context) layout.Dimensions {
				return u.mcpKeptRow(gtx, k, r)
			})(gtx)
		})
		b.found("settings:mcp-kept:"+HostOf(k.url), HostOf(k.url), strings.Join(k.names, " ")+" "+strings.Join(k.spaces, " ")+" "+keptHelp)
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
	run := u.SignInViewOf(k.url, mcpKeptName(k), gtx.Now)
	ctl := u.SignInControlsOf("settings:" + k.url)
	words, dim := "", false
	var action, status, more layout.Widget
	switch {
	case kept == mcp.KeptSignIn && !again || run.Done():
		words = "Signed in"
		switch {
		case account != "":
			words += " as " + account + " (" + run.Name + " said so)"
		case read && kept == mcp.KeptSignIn:
			words += " · account unknown"
		}
		if run.Done() {
			words += " · " + uiview.Ago(gtx.Now, run.Run.Ended)
		}
		action = u.smallButton(&r.signOut, "btn:mcp-sign-out:"+host, "Sign Out")
	case kept == mcp.KeptKey || s.keyCmds[k.url] != "":
		words = "Key in Keychain"
		if kept != mcp.KeptKey {
			words = "Key from a command · " + s.keyCmds[k.url]
		}
		action = func(gtx layout.Context) layout.Dimensions {
			label := "Change Key…"
			if r.pasting {
				label = "Hide Key"
			}
			return u.dimLink(gtx, &r.change, "btn:mcp-change-key:"+host, label)
		}
	case k.sends != "":
		words, dim = "Nothing kept · its config sends "+k.sends, true
	case unread != "" && !run.Over():
		words = keychainUnreadWords
		action = func(gtx layout.Context) layout.Dimensions {
			return u.dimLink(gtx, &r.change, "btn:mcp-change-key:"+host, "Paste a Key…")
		}
	default:
		words = mcpNeedsSignInWords
		if again {
			words = mcpSignInAgainWords + " · the one kept couldn't be renewed"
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
		action = func(gtx layout.Context) layout.Dimensions {
			children := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.SignInMain(gtx, &r.signIn, ctl, main, run, uiview.SignInSmall)
			})}
			switch {
			case run.Run.Step == mcp.SignInFinding:
				children = append(children, kit.Hspace(8), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.dimLink(gtx, &ctl.Cancel, "btn:mcp-cancel-sign-in:"+host, uiview.CancelSignInLabel)
				}))
			case !run.Waits:
				children = append(children, kit.Hspace(8), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.dimLink(gtx, &r.change, "btn:mcp-change-key:"+host, "Paste a Key…")
				}))
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
		}
		if run.Run.Step == mcp.SignInWaiting && u.mcpKeptNothing(k) {
			more = func(gtx layout.Context) layout.Dimensions {
				return u.SignInLinks(gtx, ctl, "mcp-", host, run, true)
			}
		}
	}
	if status == nil {
		status = func(gtx layout.Context) layout.Dimensions {
			ink := theme.Text
			if dim {
				ink = theme.TextDim
			}
			l := u.Label(theme.FontUI, theme.TextSize, ink, words)
			l.MaxLines = 2
			return l.Layout(gtx)
		}
	}
	if r.pasting {
		more = func(gtx layout.Context) layout.Dimensions { return u.mcpKeyFields(gtx, k, r) }
	}
	used := func(gtx layout.Context) layout.Dimensions {
		if len(k.uses) == 0 {
			return u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "no space uses it now").Layout(gtx)
		}
		children := []layout.FlexChild{layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "used in ").Layout)}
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
	return u.LookRowView(gtx, LookRow{ID: "mcp-kept:" + host, Label: host, Mono: true, Sub: strings.Join(k.names, ", "),
		Control: besides(status, action), LineW: used, More: more})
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
		control := besides(u.plainWords("settings:mcp-space:"+sp.Name+":counts", counts, true), func(gtx layout.Context) layout.Dimensions {
			return u.dimLink(gtx, c, "link:mcp-space-open:"+sp.Name, "Tools and Permissions ›")
		})
		b.InGroup(func(gtx layout.Context) layout.Dimensions {
			return u.Area("settings:mcp-space:"+sp.Name, func(gtx layout.Context) layout.Dimensions {
				return u.LookRowView(gtx, LookRow{ID: "mcp-space:" + sp.Name, Label: sp.Name, Control: control, Line: line})
			})(gtx)
		})
		b.found("link:mcp-space-open:"+sp.Name, core.PermissionsPage(sp.Name), counts+". Which tools agents may call is set per space, on its own Tools and permissions page. When a space has no setting of its own, bento holds its servers' sign-ins and keys, and their writes wait for a card.")
	}
}

func (u *SettingsView) spaceCountWords(sp core.Space) string {
	plan, ok := u.McpPlan(sp.ID)
	if !ok || u.McpSrc == nil {
		return "not read yet"
	}
	uses, connectors, _ := u.permsServers(sp, plan)
	need, runs, asks, off := 0, 0, 0, 0
	for _, x := range uses {
		if u.McpRowStatus(sp, useOf(x)).Group == McpGroupNeedsYou {
			need++
		}
	}
	for _, x := range append(uses, connectorUses(connectors)...) {
		r, a, o := u.McpSrc.MCPServerCounts(sp.ID, x)
		runs, asks, off = runs+r, asks+a, off+o
	}
	out := kit.Plural(len(uses)+len(connectors), "server", "servers")
	if need > 0 {
		out += " · " + uiview.Itoa(need) + " need you"
	}
	if c := mcp.CountWords(runs, asks, off); c != "" {
		out += " · " + c
	}
	return out
}

func connectorUses(names []string) []mcp.Use {
	out := make([]mcp.Use, 0, len(names))
	for _, n := range names {
		out = append(out, mcp.Use{Server: mcp.Server{Name: n, Source: mcp.FromUser}})
	}
	return out
}

func (u *SettingsView) mcpKeyFields(gtx layout.Context, k mcpKept, r *mcpSignInRow) layout.Dimensions {
	field := func(id string, ed *widget.Editor, hint string, mono bool) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			border := theme.BorderLight
			if gtx.Source.Focused(ed) {
				border = theme.Accent
			}
			u.TextField(ed, uiview.AreaPane)
			return u.InputBox(gtx, border, theme.Bg, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				es := material.Editor(u.Th.Theme, ed, hint)
				es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontUI, theme.TextSizeNote, theme.Text, theme.TextFaint, theme.TextSelection
				if mono {
					es.Font = theme.FontMono
				}
				return u.Area(id, es.Layout)(gtx)
			})
		}
	}
	host := HostOf(k.url)
	gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(520))
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, field("field:mcp-key:"+host, &r.key, "Paste the key: it goes to the Keychain, never to a file", false)),
					kit.Hspace(theme.PadSmall),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.SmallButton(gtx, &r.keep, "btn:mcp-keep-key:"+host, "Keep Key", false)
					}),
				)
			}),
			kit.Vspace(6),
			layout.Rigid(field("field:mcp-key-command:"+host, &r.cmd, "Or a command that prints it: op read op://dev/linear/key", true)),
			kit.Vspace(2),
			layout.Rigid(u.NoteColour("It runs on your Mac when the proxy needs the key; kept when you stop typing.", theme.TextDim)),
		)
	}(gtx)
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
		control := besides(func(gtx layout.Context) layout.Dimensions {
			return u.Label(theme.FontMono, theme.TextSizeNote, theme.TextDim, o.URL).Layout(gtx)
		}, u.smallButton(c, "btn:mcp-remove-old:"+o.Server, "Remove It"))
		b.Row(LookRow{ID: "btn:mcp-remove-old:" + o.Server, Label: o.Server, Named: o.Server + " old sign-in", Control: control,
			Line: "Not used while bento holds sign-ins; an agent can sign in again with /mcp."},
			"claude's own /mcp sign-ins in the shared Claude folder (home: shared), from before bento held them. They stay until you remove them.")
	}
}
