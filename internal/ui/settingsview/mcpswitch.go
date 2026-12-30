package settingsview

import (
	"image"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/appsettings"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const mcpSwitchSection = "mcp-switch"

const mcpSwitchEntry = "settings:mcp-switch"

type mcpSwitch struct {
	sheet *mcpSwitchSheet
	scrim widget.Clickable
	from  string
}

type mcpSwitchSheet struct {
	facts  mcpSwitchFacts
	keep   map[string]*widget.Bool
	addrs  map[string]*widget.Bool
	copy   map[string]*widget.Clickable
	copied map[string]time.Time
}

type mcpSwitchFacts struct {
	own           []mcpOwnServer
	addrs         []mcpSheetAddr
	stays, spaces []string
	sandboxed     []string
}

type mcpOwnServer struct {
	name, url, clientID string
	port                int
}

type mcpSheetAddr struct {
	space   core.ID
	name    string
	address string
}

func (a mcpSheetAddr) key() string { return string(a.space) + "\x00" + a.address }

func (u *SettingsView) MCPSwitchLabel() string {
	if u.State().Settings.MCP.Through == core.ThroughAgent {
		return "MCP Servers: Each Agent on Its Own…"
	}
	return "MCP Servers: Through bento…"
}

const MCPSwitchLinkLine = "every agent's MCP servers on this Mac, in Settings › MCP Sign-ins"

func (u *SettingsView) ShowMCPSwitch(from string) {
	u.OpenSettingsOn(uiview.PageMCP, mcpSwitchSection)
	u.Settings.jump.entry = mcpSwitchEntry
	u.Settings.mcp.sw.from = from
}

func (u *SettingsView) MCPSwitchMenuItem(id, server string) menus.MenuItem {
	return menus.MenuItem{Id: "link:mcp-switch:" + id, Label: u.MCPSwitchLabel(), Line: MCPSwitchLinkLine, Action: func() {
		u.ShowMCPSwitch(server)
	}}
}

func (u *SettingsView) mcpSwitchRows(b *PageRows) {
	s := &u.Settings.mcp.sw
	b.Group(mcpSwitchSection, "", nil)
	on := u.State().Settings.MCP.Through == core.ThroughAgent
	grey := ""
	if u.mcpManaged() {
		grey = "This Mac's organisation manages MCP: Claude Code reaches its servers as it says, whatever this switch says."
	}
	line := "bento keeps the sign-ins in the Keychain, holds writes on a card and logs every call. A space's and a server's own choice win."
	if on {
		line = "Each agent signs in itself and calls its servers directly, from its next start: its token stays where it runs, no write waits on a card, bento logs no call."
		if keep := u.State().Settings.MCP.Keep; len(keep) > 0 {
			line += " Stays with bento: " + strings.Join(keep, ", ") + "."
		}
	}
	if s.from != "" {
		line += " " + mcpSwitchFor(s.from, u.mcpOwnApp(s.from))
	}
	help := "MCP servers go through bento by default: it signs in, keeps the token, holds writes and logs calls. Each agent on its own signs in with /mcp and reaches the server directly, in a sandbox too: bento opens its sign-in page in your browser and carries the way back."
	b.Row(LookRow{ID: "mcp-switch", Label: appsettings.MCPServersLabel, Caution: on && grey == "", Grey: grey, Line: line,
		Control: func(gtx layout.Context) layout.Dimensions {
			if grey != "" {
				gtx = gtx.Disabled()
			}
			at := 0
			if on {
				at = 1
			}
			return u.LookTrack(gtx, "mcp-switch", []string{"bento", "agent"}, []string{appsettings.MCPThroughBento, appsettings.MCPOnTheirOwn}, at, kit.ArrowChooses, func(i int) {
				if i == 1 {
					u.openMCPSwitchSheet()
					return
				}
				u.Sink().Push(core.SetMCPThrough{Through: core.ThroughBento, Keep: u.State().Settings.MCP.Keep})
				s.from = ""
			})
		}}, help)
	b.found(mcpSwitchEntry, appsettings.MCPServersLabel, help)
	if !on && u.mcpLeftAfterOwn() {
		b.InGroup(u.plainWords("settings:mcp-switch:left", "Agents' own sign-ins stay in their sandboxes: a sandbox's home removed or rebuilt takes them with it. Addresses let through for them stay in each space's Sandbox › Addresses let through, with Remove.", true))
	}
}

func mcpSwitchFor(server string, own bool) string {
	if own {
		return "On its own, " + server + " needs its client secret in each agent's own config (claude mcp add --client-secret), or Claude Code stops at \"client_secret is missing\"; the sheet keeps it with bento unless you untick it."
	}
	return "On its own, each agent signs in to " + server + " itself, once per sandbox."
}

func (u *SettingsView) mcpOwnApp(name string) bool {
	for _, o := range u.mcpSwitchFacts().own {
		if o.name == name {
			return true
		}
	}
	return false
}

func (u *SettingsView) mcpLeftAfterOwn() bool {
	spaces := u.State().Spaces
	for i := range spaces {
		for _, e := range spaces[i].Sandbox.Except {
			if e.Note == core.MCPOnItsOwnNote {
				return true
			}
		}
	}
	return false
}

func (u *SettingsView) mcpManaged() bool {
	spaces := u.State().Spaces
	for i := range spaces {
		if p, ok := u.McpPlan(spaces[i].ID); ok && p.Managed {
			return true
		}
	}
	return false
}

func (u *SettingsView) mcpSwitchFacts() mcpSwitchFacts {
	var f mcpSwitchFacts
	ownSeen := map[string]bool{}
	spaces := u.State().Spaces
	for i := range spaces {
		sp := &spaces[i]
		plan, ok := u.McpPlan(sp.ID)
		if !ok {
			continue
		}
		if sp.MCP.Through != "" {
			f.spaces = append(f.spaces, sp.Name)
			continue
		}
		if plan.Sandboxed {
			f.sandboxed = append(f.sandboxed, sp.Name)
		}
		for _, x := range plan.Uses {
			switch {
			case x.Source == mcp.FromBento, x.Why == mcp.WhySecret:
				if !slices.Contains(f.stays, x.Name) {
					f.stays = append(f.stays, x.Name)
				}
				continue
			case !x.Remote() || x.Route == mcp.Off || x.Route == mcp.TurnedOff || x.Route == mcp.NotHere && x.Why == mcp.WhyReplaced:
				continue
			case sp.MCP.Servers[x.Name].Through != "":
				continue
			}
			if x.SignsInWithOwnApp() && !ownSeen[x.URL] {
				ownSeen[x.URL] = true
				o := mcpOwnServer{name: x.Name, url: x.URL}
				if x.OAuth != nil {
					o.clientID, o.port = x.OAuth.ClientID, x.OAuth.Port
				}
				if ask := u.appAsk(x.URL); ask.ClientID != "" {
					o.clientID, o.port = ask.ClientID, ask.Port
				}
				f.own = append(f.own, o)
			}
			if runs, ok := sandbox.NetworkPartsRun(sp.Sandbox); ok && plan.Sandboxed && sp.Sandbox.Type.Containers() && !runs.Open() && !runs.Local {
				host := mcpHostPort(x.URL)
				if onLocalNetwork(host) && !slices.ContainsFunc(sp.Sandbox.Except, func(e core.NetException) bool { return e.Address == host }) {
					a := mcpSheetAddr{space: sp.ID, name: sp.Name, address: host}
					if !slices.ContainsFunc(f.addrs, func(b mcpSheetAddr) bool { return b.key() == a.key() }) {
						f.addrs = append(f.addrs, a)
					}
				}
			}
		}
	}
	return f
}

func mcpHostPort(url string) string {
	rest := url
	if i := strings.Index(rest, "://"); i >= 0 {
		rest = rest[i+3:]
	}
	if i := strings.IndexAny(rest, "/?#"); i >= 0 {
		rest = rest[:i]
	}
	return rest
}

func onLocalNetwork(hostPort string) bool {
	host := hostPort
	if ap, err := netip.ParseAddrPort(hostPort); err == nil {
		host = ap.Addr().String()
	} else if i := strings.LastIndexByte(hostPort, ':'); i >= 0 && strings.Count(hostPort, ":") == 1 {
		host = hostPort[:i]
	}
	if strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".lan") || strings.HasSuffix(host, ".home.arpa") {
		return true
	}
	ip, err := netip.ParseAddr(strings.Trim(host, "[]"))
	return err == nil && !ip.IsLoopback() && (ip.IsPrivate() || ip.IsLinkLocalUnicast())
}

func (u *SettingsView) openMCPSwitchSheet() {
	f := u.mcpSwitchFacts()
	sh := &mcpSwitchSheet{facts: f, keep: map[string]*widget.Bool{}, addrs: map[string]*widget.Bool{}, copy: map[string]*widget.Clickable{}, copied: map[string]time.Time{}}
	for _, o := range f.own {
		sh.keep[o.name] = &widget.Bool{Value: true}
		sh.copy[o.name] = &widget.Clickable{}
	}
	for _, a := range f.addrs {
		sh.addrs[a.key()] = &widget.Bool{Value: true}
	}
	u.Settings.mcp.sw.sheet = sh
}

func (u *SettingsView) MCPSwitchSheetOpen() bool {
	return u.Settings.mcp.sw.sheet != nil && u.Settings.Page == uiview.PageMCP
}

func (u *SettingsView) CloseMCPSwitchSheet() bool {
	if !u.MCPSwitchSheetOpen() {
		return false
	}
	u.Settings.mcp.sw.sheet = nil
	return true
}

func mcpAddCommand(o mcpOwnServer) string {
	parts := []string{"claude mcp add --scope user --transport http"}
	if o.clientID != "" {
		parts = append(parts, "--client-id "+o.clientID)
	}
	parts = append(parts, "--client-secret")
	if o.port > 0 {
		parts = append(parts, "--callback-port "+strconv.Itoa(o.port))
	}
	parts = append(parts, o.name, o.url)
	return strings.Join(parts, " ")
}

func (u *SettingsView) mcpSwitchSheetView(gtx layout.Context) layout.Dimensions {
	s := &u.Settings.mcp.sw
	size := gtx.Constraints.Max
	paint.FillShape(gtx.Ops, theme.Overlay, clip.Rect{Max: size}.Op())
	s.scrim.Layout(gtx, u.Area("mcp-switch-sheet:scrim", func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: size}
	}))
	return u.TabScoped(gtx, "mcp-switch-sheet", func(gtx layout.Context) layout.Dimensions {
		return layout.N.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			w := min(gtx.Dp(sandboxConfirmWidth+60), size.X-gtx.Dp(24))
			gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
			hang := u.sheetHang(gtx, size.Y)
			gtx.Constraints.Max.Y = size.Y - gtx.Dp(24) - hang
			return layout.Inset{Top: 12 + gtx.Metric.PxToDp(hang)}.Layout(gtx, u.mcpSwitchPanel)
		})
	})
}

func (u *SettingsView) mcpSwitchPanel(gtx layout.Context) layout.Dimensions {
	s := &u.Settings.mcp.sw
	sh := s.sheet
	f := sh.facts
	yes := func() {
		var keep []string
		for _, o := range f.own {
			if sh.keep[o.name].Value {
				keep = append(keep, o.name)
			}
		}
		u.Sink().Push(core.SetMCPThrough{Through: core.ThroughAgent, Keep: keep})
		for _, a := range f.addrs {
			if sh.addrs[a.key()].Value {
				u.Sink().Push(core.LoosenSpaceNetwork{SpaceID: a.space, Allow: a.address, Note: core.MCPOnItsOwnNote})
			}
		}
		s.sheet, s.from = nil, ""
	}
	for {
		ev, has := gtx.Event(key.Filter{Name: key.NameReturn, Required: keymap.Shortcut()})
		if !has {
			break
		}
		if e, isKey := ev.(key.Event); isKey && e.State == key.Press && !e.Repeat {
			yes()
			return layout.Dimensions{}
		}
	}
	for name, c := range sh.copy {
		if c.Clicked(gtx) {
			for _, o := range f.own {
				if o.name == name {
					u.SetPendingCopy(mcpAddCommand(o))
					sh.copied[name] = gtx.Now
					u.WakeAt(gtx.Now.Add(2 * time.Second))
				}
			}
		}
	}
	who := "Every agent in every space, now and later, on this Mac and its remote environments"
	if len(f.sandboxed) > 0 {
		who += ", in its sandbox too"
	}
	a := asksheet.Ask{ID: "mcp-switch-sheet", Caution: true,
		Title: "Let every agent connect to its MCP servers on its own?",
		Fact:  "From each agent's next start; running agents restart when idle. Back to Through bento by the same switch, in Settings › MCP Sign-ins.",
		No:    asksheet.Button{Label: "Cancel"},
		Yes:   asksheet.Button{Label: "Let Agents Connect on Their Own", Chord: keymap.Spell("⌘↩"), Kind: kit.ButtonPrimary}}
	a.Rows = []asksheet.Row{
		{ID: "who", Kind: "Who", Value: who},
		{ID: "writes", Kind: "Writes", Value: "go straight to the server: none waits on a card"},
		{ID: "calls", Kind: "Calls", Value: "bento logs none"},
		{ID: "signs-in", Kind: "Signs in", Value: "each agent itself: the token stays where it runs, inside its sandbox, where it reads it",
			Sub: "Each sandbox signs in once and keeps it across restarts. What bento keeps stays in the Keychain, unused."},
	}
	if len(f.stays) > 0 {
		a.Rows = append(a.Rows, asksheet.Row{ID: "stays", Kind: "Stays with bento", Value: strings.Join(f.stays, ", "), Sub: "bento's own tools and GitHub, and servers that send a space's secret only bento has"})
	}
	if len(f.spaces) > 0 {
		a.Rows = append(a.Rows, asksheet.Row{ID: "own-files", Kind: "As they say", Value: mcpList(f.spaces), Sub: "their space's files choose for them", Faint: true})
	}
	for _, a2 := range f.addrs[:min(len(f.addrs), mcpSheetMost)] {
		a.Rows = append(a.Rows, asksheet.Row{ID: "addr:" + a2.address, Kind: "Let through", Tick: sh.addrs[a2.key()], Value: a2.address, Mono: true, Aside: "in " + a2.name + "'s sandbox", Caution: true})
	}
	if n := len(f.addrs) - mcpSheetMost; n > 0 {
		a.Rows = append(a.Rows, asksheet.Row{ID: "addr-more", Kind: "", Value: "+" + strconv.Itoa(n) + " more, each in its space's Sandbox › Addresses let through", Faint: true})
	}
	for _, o := range f.own[:min(len(f.own), mcpSheetMost)] {
		o := o
		row := asksheet.Row{ID: "keep:" + o.name, Kind: "Keep with bento", Tick: sh.keep[o.name], Value: o.name, Option: true,
			Sub: "signs in with your own app: on its own, Claude Code needs its client secret in its own config, or it stops at \"client_secret is missing\""}
		if !sh.keep[o.name].Value {
			row.Sub = "Give each agent its secret first, in its own terminal (it asks for the secret):"
			row.Below = func(gtx layout.Context) layout.Dimensions {
				label := "Copy"
				if at, ok := sh.copied[o.name]; ok && gtx.Now.Sub(at) < 2*time.Second {
					label = "Copied"
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, u.Area("mcp-switch-sheet:command:"+o.name, func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontMono, theme.TextSizeSmall, theme.Text, mcpAddCommand(o))
						l.MaxLines = 5
						return l.Layout(gtx)
					})),
					kit.Hspace(theme.PadSmall),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.smallButton(sh.copy[o.name], "btn:mcp-switch-copy:"+o.name, label)(gtx)
					}),
				)
			}
		}
		a.Rows = append(a.Rows, row)
	}
	var press asksheet.Press
	dims := kit.LabelledBox("dialog:mcp-switch-sheet", func(gtx layout.Context) layout.Dimensions {
		d, p := u.AskSheet(gtx, &a)
		press = p
		return d
	})(gtx)
	switch press.Kind {
	case asksheet.PressNo:
		s.sheet = nil
	case asksheet.PressYes:
		yes()
	}
	return dims
}

const mcpSheetMost = 6

func mcpList(names []string) string {
	if len(names) <= 4 {
		return strings.Join(names, ", ")
	}
	return strings.Join(names[:3], ", ") + " and " + strconv.Itoa(len(names)-3) + " more"
}

func (u *SettingsView) mcpSwitchOverlay(gtx layout.Context, size image.Point) {
	if !u.MCPSwitchSheetOpen() {
		return
	}
	top := gtx.Dp(theme.TitleBarHeight) + 1
	st := op.Offset(image.Pt(0, top)).Push(gtx.Ops)
	g := gtx
	g.Constraints = layout.Exact(image.Pt(size.X, max(size.Y-top, 0)))
	u.mcpSwitchSheetView(g)
	st.Pop()
}
