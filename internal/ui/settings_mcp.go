package ui

import (
	"maps"
	"slices"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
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

func (u *UI) mcpPlan(space core.ID) (mcp.SpacePlan, bool) {
	if u.mcpSrc == nil {
		return mcp.SpacePlan{}, false
	}
	return u.mcpSrc.MCPSpacePlan(space)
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

func (u *UI) mcpKeptURLs() []mcpKept {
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
	for i := range u.state.Spaces {
		sp := &u.state.Spaces[i]
		plan, ok := u.mcpPlan(sp.ID)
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
	for url := range u.settings.mcp.keyCmds {
		add(url, "", nil, "")
	}
	out := make([]mcpKept, 0, len(byURL))
	for _, k := range byURL {
		out = append(out, *k)
	}
	slices.SortFunc(out, func(a, b mcpKept) int { return strings.Compare(hostOf(a.url), hostOf(b.url)) })
	return out
}

func hostOf(url string) string {
	return mcp.Server{URL: url, Transport: mcp.HTTP}.Host()
}

func (u *UI) mcpPage(gtx layout.Context) layout.Dimensions {
	s := &u.settings.mcp
	s.seed(u.state)
	if u.mcpSrc != nil && !s.planned {
		s.planned = true
		for _, sp := range u.state.Spaces {
			u.mcpSrc.RefreshMCPSpacePlan(sp.ID)
		}
	}
	if u.mcpSrc != nil && !s.oldAsked {
		s.oldAsked = true
		u.mcpSrc.RefreshMCPOldSignIns()
	}
	for key, c := range s.removeOld {
		if c.Clicked(gtx) && u.mcpSrc != nil {
			u.mcpSrc.RemoveMCPOldSignIn(key)
		}
	}
	for _, sp := range u.state.Spaces {
		if c := s.spaces[sp.ID]; c != nil && c.Clicked(gtx) {
			u.stackDialog(func() { u.openSpacePermissions(sp, permChosenAll) })
			return layout.Dimensions{}
		}
	}
	for _, k := range u.mcpKeptURLs() {
		for _, use := range k.uses {
			if c := s.used[hostOf(k.url)+"\x00"+string(use.space)]; c != nil && c.Clicked(gtx) {
				if sp, ok := u.state.Space(use.space); ok {
					u.stackDialog(func() { u.openSpacePermissions(sp, use.server) })
					return layout.Dimensions{}
				}
			}
		}
	}
	for url, r := range s.rows {
		if u.mcpSrc == nil {
			break
		}
		run := u.signInViewOf(url, "", gtx.Now)
		ctl := u.signInControlsOf("settings:" + url)
		if r.signIn.Clicked(gtx) {
			u.signInPress(ctl, run, gtx.Now)
		}
		u.signInExtras(gtx, ctl, run)
		if r.signOut.Clicked(gtx) {
			u.mcpSrc.SignOutMCPServer(url)
		}
		if r.change.Clicked(gtx) {
			r.pasting = !r.pasting
			if r.pasting && r.cmdSeen != s.keyCmds[url] {
				r.cmdSeen = s.keyCmds[url]
				r.cmd.SetText(r.cmdSeen)
			}
		}
		if r.keep.Clicked(gtx) && strings.TrimSpace(r.key.Text()) != "" {
			u.mcpSrc.PasteMCPKey(url, r.key.Text())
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
	b := u.newRows(pageMCP)
	u.mcpRows(b)
	return u.layoutRows(gtx, b)
}

func (u *UI) mcpRows(b *pageRows) {
	s := &u.settings.mcp
	s.seed(u.state)
	b.section("mcp-sign-ins", "MCP Sign-ins")
	b.note("What bento keeps for MCP servers on this Mac, in the Keychain as \"bento MCP\", one per server address. Agents in a sandbox never see these: bento's proxy adds them to each call.")
	u.mcpSpaceRows(b)
	if !u.beta(core.BetaMCP) {
		b.note("MCP through bento is off (Settings › Beta): agents sign in themselves with /mcp. What bento kept stays below, with Sign Out.")
	}

	kept := u.mcpKeptURLs()
	if len(kept) > 0 || u.mcpHasOldSignIns() {
		b.widget(6, u.nowNote)
	}
	b.sub("Kept by bento")
	if len(kept) == 0 {
		b.note("Nothing yet. A server bento holds for a sandboxed agent asks for its sign-in when a call needs one, or here once a space uses it.")
	}
	for _, k := range kept {
		k := k
		r := s.row(k.url)
		b.widget(6, func(gtx layout.Context) layout.Dimensions {
			return u.area("settings:mcp-kept:"+hostOf(k.url), func(gtx layout.Context) layout.Dimensions {
				return u.mcpKeptRow(gtx, k, r)
			})(gtx)
		})
		b.found("settings:mcp-kept:"+hostOf(k.url), hostOf(k.url), strings.Join(k.names, " ")+" "+strings.Join(k.spaces, " "))
		if run := u.signInViewOf(k.url, mcpKeptName(k), u.now); run.run.Step == mcp.SignInWaiting && u.mcpKeptNothing(k) {
			b.widget(2, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 216}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					run := u.signInViewOf(k.url, mcpKeptName(k), gtx.Now)
					return u.signInLinks(gtx, u.signInControlsOf("settings:"+k.url), "mcp-", hostOf(k.url), run, true)
				})
			})
		}
		if r.pasting {
			b.widget(4, func(gtx layout.Context) layout.Dimensions { return u.mcpKeyFields(gtx, k, r) })
		}
	}
	u.mcpOldRows(b)

	b.sub("For spaces")
	b.note("When a space has no setting of its own, bento holds its servers' sign-ins and keys, and their writes wait for a card. A space changes them on its own Tools and permissions page, under All servers.")
	var differ []string
	for _, sp := range u.state.Spaces {
		if !sp.MCP.Equal(core.MCPSettings{}) {
			differ = append(differ, sp.Name)
		}
	}
	switch len(differ) {
	case 0:
	case 1:
		b.hint(differ[0] + " has its own.")
	default:
		b.hint(strings.Join(differ, ", ") + " have their own.")
	}
}

const keychainUnreadWords = "bento couldn't read the Keychain: unlock it, or Paste a Key…"

func mcpKeptName(k mcpKept) string {
	if len(k.names) > 0 {
		return k.names[0]
	}
	return ""
}

func (u *UI) mcpKeptNothing(k mcpKept) bool {
	kept := mcp.KeptNothing
	if u.mcpSrc != nil {
		if c, ok := u.mcpSrc.MCPCredential(k.url); ok {
			kept = c.Kind
		}
	}
	return kept == mcp.KeptNothing && u.settings.mcp.keyCmds[k.url] == "" && k.sends == ""
}

func (u *UI) mcpKeptRow(gtx layout.Context, k mcpKept, r *mcpSignInRow) layout.Dimensions {
	s := &u.settings.mcp
	kept, account, unread, read, again := mcp.KeptNothing, "", "", false, false
	if u.mcpSrc != nil {
		if c, ok := u.mcpSrc.MCPCredential(k.url); ok {
			kept, account, unread, read, again = c.Kind, c.Account, c.Unread, true, c.Again
		}
	}
	host := hostOf(k.url)
	run := u.signInViewOf(k.url, mcpKeptName(k), gtx.Now)
	ctl := u.signInControlsOf("settings:" + k.url)
	words, ink := "", theme.Text
	var action, status layout.Widget
	switch {
	case kept == mcp.KeptSignIn && !again || run.done():
		words = "Signed in"
		switch {
		case account != "":
			words += " as " + account + " (" + run.name + " said so)"
		case read && kept == mcp.KeptSignIn:
			words += " · account unknown"
		}
		if run.done() {
			words += " · " + ago(gtx.Now, run.run.Ended)
		}
		action = func(gtx layout.Context) layout.Dimensions {
			return u.nowButton(gtx, &r.signOut, "btn:mcp-sign-out:"+host, "Sign Out")
		}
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
			return u.quietLink(gtx, &r.change, "btn:mcp-change-key:"+host, label)
		}
	case k.sends != "":
		words, ink = "Nothing kept · its config sends "+k.sends, theme.TextDim
	case unread != "" && !run.over():
		words, ink = keychainUnreadWords, sbAmber()
		action = func(gtx layout.Context) layout.Dimensions {
			return u.quietLink(gtx, &r.change, "btn:mcp-change-key:"+host, "Paste a Key…")
		}
	default:
		words, ink = "Nothing kept · waits for a sign-in", sbAmber()
		if again {
			words = mcpSignInAgainWords + " · the one kept couldn't be renewed"
		}
		if run.over() {
			status = func(gtx layout.Context) layout.Dimensions {
				return u.signInState(gtx, "settings:mcp-kept:"+host+":status", run.narrow())
			}
		}
		main := "btn:mcp-sign-in:" + host
		if run.main == openAgainLabel {
			main = "btn:mcp-open-again:" + host
		}
		action = func(gtx layout.Context) layout.Dimensions {
			children := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.signInMain(gtx, &r.signIn, ctl, main, run, signInPill)
			})}
			switch {
			case run.run.Step == mcp.SignInFinding:
				children = append(children, hspace(theme.PadSmall), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.quietLink(gtx, &ctl.cancel, "btn:mcp-cancel-sign-in:"+host, cancelSignInLabel)
				}))
			case !run.waits:
				children = append(children, hspace(theme.PadSmall), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.quietLink(gtx, &r.change, "btn:mcp-change-key:"+host, "Paste a Key…")
				}))
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
		}
	}
	if status == nil {
		status = func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontUI, theme.TextSizeNote, ink, words)
			l.MaxLines = 2
			return l.Layout(gtx)
		}
	}
	used := func(gtx layout.Context) layout.Dimensions {
		if len(k.uses) == 0 {
			return u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "no space uses it now").Layout(gtx)
		}
		lines := make([]layout.FlexChild, 0, len(k.uses))
		for i, use := range k.uses {
			key := host + "\x00" + string(use.space)
			c := s.used[key]
			if c == nil {
				c = &widget.Clickable{}
				s.used[key] = c
			}
			lead := "used in "
			if i > 0 {
				lead = "and "
			}
			lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, lead).Layout),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return u.linkSized(gtx, c, "link:mcp-used:"+host+":"+use.name, use.name, theme.TextSizeNote)
					}),
				)
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = min(gtx.Dp(200), gtx.Constraints.Max.X)
			gtx.Constraints.Max.X = gtx.Constraints.Min.X
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(u.label(theme.FontMono, theme.TextSizeNote, theme.Text, host).Layout),
				layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, strings.Join(k.names, ", ")).Layout),
			)
		}),
		hspace(theme.Pad),
		layout.Flexed(1, status),
		hspace(theme.Pad),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = min(gtx.Dp(140), gtx.Constraints.Max.X)
			gtx.Constraints.Max.X = gtx.Constraints.Min.X
			dims := used(gtx)
			dims.Size.X = gtx.Constraints.Min.X
			return dims
		}),
		hspace(theme.Pad),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			w := min(gtx.Dp(190), gtx.Constraints.Max.X)
			gtx.Constraints.Min.X, gtx.Constraints.Max.X = 0, w
			dims := layout.Dimensions{}
			if action != nil {
				dims = action(gtx)
			}
			dims.Size.X = w
			return dims
		}),
	)
}

func (u *UI) mcpSpaceRows(b *pageRows) {
	s := &u.settings.mcp
	if len(u.state.Spaces) == 0 {
		return
	}
	b.sub("Which tools agents may call is set per space")
	for _, sp := range u.state.Spaces {
		c := s.spaces[sp.ID]
		if c == nil {
			c = &widget.Clickable{}
			s.spaces[sp.ID] = c
		}
		counts := u.spaceCountWords(sp)
		b.widget(6, func(gtx layout.Context) layout.Dimensions {
			return u.area("settings:mcp-space:"+sp.Name, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = min(gtx.Dp(200), gtx.Constraints.Max.X)
						gtx.Constraints.Max.X = gtx.Constraints.Min.X
						return u.label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, sp.Name).Layout(gtx)
					}),
					hspace(theme.Pad),
					layout.Flexed(1, u.area("settings:mcp-space:"+sp.Name+":counts", u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, counts).Layout)),
					hspace(theme.Pad),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.linkSized(gtx, c, "link:mcp-space-open:"+sp.Name, "Open…", theme.TextSizeNote)
					}),
				)
			})(gtx)
		})
		b.found("link:mcp-space-open:"+sp.Name, core.PermissionsPage(sp.Name), counts)
	}
	b.note("Open… is that space's Tools and permissions page, in this window. \"used in\" a space goes to its page on that server.")
}

func (u *UI) spaceCountWords(sp core.Space) string {
	if !u.beta(core.BetaMCP) {
		return "MCP through bento is off: github's reads only"
	}
	plan, ok := u.mcpPlan(sp.ID)
	if !ok || u.mcpSrc == nil {
		return "not read yet"
	}
	uses, connectors, _ := u.permsServers(sp, plan)
	need, runs, asks, off := 0, 0, 0, 0
	for _, x := range uses {
		if u.mcpRowStatus(sp, useOf(x)).group == mcpGroupNeedsYou {
			need++
		}
	}
	for _, x := range append(uses, connectorUses(connectors)...) {
		r, a, o := u.mcpSrc.MCPServerCounts(sp.ID, x)
		runs, asks, off = runs+r, asks+a, off+o
	}
	out := plural(len(uses)+len(connectors), "server", "servers")
	if need > 0 {
		out += " · " + itoa(need) + " need you"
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

func (u *UI) mcpKeyFields(gtx layout.Context, k mcpKept, r *mcpSignInRow) layout.Dimensions {
	field := func(id string, ed *widget.Editor, hint string, mono bool) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			border := theme.BorderLight
			if gtx.Source.Focused(ed) {
				border = theme.Accent
			}
			u.textField(ed, areaPane)
			return u.inputBox(gtx, border, theme.Bg, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				es := material.Editor(u.th.Theme, ed, hint)
				es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontUI, theme.TextSizeNote, theme.Text, theme.TextFaint, theme.TextSelection
				if mono {
					es.Font = theme.FontMono
				}
				return u.area(id, es.Layout)(gtx)
			})
		}
	}
	host := hostOf(k.url)
	return layout.Inset{Left: 216}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, field("field:mcp-key:"+host, &r.key, "Paste the key: it goes to the Keychain, never to a file", false)),
					hspace(theme.PadSmall),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.nowButton(gtx, &r.keep, "btn:mcp-keep-key:"+host, "Keep Key")
					}),
				)
			}),
			vspace(4),
			layout.Rigid(field("field:mcp-key-command:"+host, &r.cmd, "Or a command that prints it: op read op://dev/linear/key", true)),
			vspace(2),
			layout.Rigid(u.noteColour("The command runs on your Mac when the proxy needs the key, as a secret's does; it is kept when you stop typing or leave the field.", theme.TextDim)),
		)
	})
}

func (u *UI) mcpHasOldSignIns() bool {
	if u.mcpSrc == nil {
		return false
	}
	old, read := u.mcpSrc.MCPOldSignIns()
	return read && len(old) > 0
}

func (u *UI) mcpOldRows(b *pageRows) {
	s := &u.settings.mcp
	if u.mcpSrc == nil {
		return
	}
	old, read := u.mcpSrc.MCPOldSignIns()
	if !read || len(old) == 0 {
		return
	}
	if s.removeOld == nil {
		s.removeOld = map[string]*widget.Clickable{}
	}
	b.sub("Sign-ins agents made themselves")
	b.note("claude's own /mcp sign-ins in the shared Claude folder (home: shared), from before bento held them. With bento holding sign-ins they aren't used; they stay until you remove them, and an agent can sign in again with /mcp.")
	for _, o := range old {
		o := o
		c := s.removeOld[o.Key]
		if c == nil {
			c = &widget.Clickable{}
			s.removeOld[o.Key] = c
		}
		b.widget(4, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, o.Server).Layout),
				hspace(theme.Pad),
				layout.Flexed(1, u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, o.URL).Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.nowButton(gtx, c, "btn:mcp-remove-old:"+o.Server, "Remove It")
				}),
			)
		})
		b.entry("btn:mcp-remove-old:"+o.Server, o.Server+" old sign-in")
	}
}
