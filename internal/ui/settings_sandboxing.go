package ui

import (
	"fmt"
	"image/color"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/spaceconfig"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type sandboxSettings struct {
	defaults  [4]widget.Clickable
	def       core.SandboxType
	nets      [5]widget.Clickable
	usual     core.NetworkMode
	engines   []widget.Clickable
	engine    string
	again     widget.Clickable
	accounts  widget.Clickable
	err       string
	page      widget.Clickable
	diskAsked bool
	rebuild   widget.Clickable
	clean     widget.Clickable
	cleanOK   widget.Clickable
	cleanNo   widget.Clickable
	confirm   bool
	buildLog  widget.Clickable
	logOpen   bool
}

func (s *sandboxSettings) seed(st core.SandboxSettings) {
	*s = sandboxSettings{def: st.DefaultType, usual: st.UsualNetwork, engine: st.Engine}
}

func (s *sandboxSettings) command(st core.SandboxSettings) (core.Command, bool) {
	if s.def == st.DefaultType && s.usual == st.UsualNetwork && s.engine == st.Engine {
		return nil, false
	}
	return core.SetSandboxDefaults{DefaultType: s.def, UsualNetwork: s.usual, Engine: s.engine}, true
}

var usualChoices = []core.NetworkMode{core.NetUnset, core.NetOpen, core.NetNoLocal, core.NetHost}

func (u *UI) typeMeans(id string, t core.SandboxType) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		l := u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, sandbox.WordsOf(t).Line)
		l.MaxLines = 0
		return u.area(id+":"+t.Key(), l.Layout)(gtx)
	}
}

func (u *UI) sandboxingPage(gtx layout.Context) layout.Dimensions {
	s := &u.settings.sb
	for i, t := range core.SandboxTypes {
		if s.defaults[i].Clicked(gtx) {
			if ok, _, _ := u.typeState(t); ok {
				s.def = t
			}
		}
	}
	for i, m := range usualChoices {
		if s.nets[i].Clicked(gtx) {
			s.usual = m
		}
	}
	if s.accounts.Clicked(gtx) {
		u.settings.page = pageAccounts
	}
	section := func(title string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 14, Bottom: 6}.Layout(gtx, u.label(theme.FontUIBold, theme.TextSize, theme.Text, title).Layout)
		})
	}
	dim := func(text string) layout.FlexChild {
		l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, text)
		l.MaxLines = 0
		return layout.Rigid(l.Layout)
	}
	if s.page.Clicked(gtx) {
		u.leaveSettings(func() { u.openSandboxes(u.sandboxesSpaceFor(u.state.ActiveSpaceID)) })
	}
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "This Mac's engines, Speed and Measure, Isolation and Verify, disk and bento's image are on the Sandboxes page. Here: what new spaces start with.")
					l.MaxLines = 0
					return l.Layout(gtx)
				}),
				hspace(10),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.link(gtx, &s.page, "btn:settings-sandboxes-page", "Sandboxes page…")
				}),
			)
		}),
	}
	children = append(children, section("New spaces run in"))
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		var row []layout.FlexChild
		for i, t := range core.SandboxTypes {
			ok, _, _ := u.typeState(t)
			if !ok && t != s.def || !u.sandboxTypeOffered(t, u.state.Sandboxing.DefaultType) {
				continue
			}
			row = append(row, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Right: 14}.Layout(gtx, u.sandboxTypeName(t, func(gtx layout.Context) layout.Dimensions {
					return u.radioButton(gtx, &s.defaults[i], "settings:sandbox-default:"+t.Key(), t.Name(), "", s.def == t)
				}))
			}))
		}
		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, row...)
	}), vspace(4), layout.Rigid(u.typeMeans("settings:sandbox-default-means", s.def)), vspace(4),
		dim("A space's own choice is kept in the space; this only seeds New Space."))

	children = append(children, section("My usual network choice"))
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		var row []layout.FlexChild
		for i, m := range usualChoices {
			name := sandbox.NetworkName(m)
			if m == core.NetUnset {
				name = "Ask every time"
			}
			row = append(row, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Right: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.radioButton(gtx, &s.nets[i], "settings:sandbox-network:"+string(m), name, "", s.usual == m)
				})
			}))
		}
		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, row...)
	}), dim("Preselected when you pick a sandbox for a new space; with Ask every time, nothing is."))

	children = append(children, section("Sign-in and keys"))
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Sandboxed agents sign in with their space's account, your terminal's sign-in included. Keys stay on this Mac, sandbox or not: an agent reaches Anthropic through bento, which adds the account's key to each request.")
				l.MaxLines = 0
				return u.area("sandbox-signin", l.Layout)(gtx)
			}),
			hspace(10),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.link(gtx, &s.accounts, "btn:settings-accounts", "Accounts…")
			}),
		)
	}))
	if s.err != "" {
		children = append(children, vspace(4), layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, sbRed(), s.err).Layout))
	}
	return u.scrolled(gtx, &u.settings.sbList, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (u *UI) checkedAgo() string {
	if u.sandbox == nil {
		return ""
	}
	det, ok := u.sandbox.SandboxDetection()
	if !ok {
		return "checking…"
	}
	d := time.Since(det.At)
	if d < time.Minute {
		return "checked just now"
	}
	return fmt.Sprintf("checked %d min ago", int(d.Minutes()))
}

func (u *UI) detectedRows() []layout.FlexChild {
	row := func(id string, t core.SandboxType, name, state string, c color.NRGBA, detail string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 3, Bottom: 3}.Layout(gtx, u.area("runtime:"+id, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Top: 2}.Layout(gtx, sbIcon(u.sbIcons.types[t], theme.TextDim, 15))
					}),
					hspace(8),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
									layout.Flexed(1, u.label(theme.FontUIMedium, theme.TextSize, theme.Text, name).Layout),
									layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, c, state).Layout),
								)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if detail == "" {
									return layout.Dimensions{}
								}
								l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, detail)
								l.MaxLines = 2
								return l.Layout(gtx)
							}),
						)
					}),
				)
			}))
		})
	}
	if u.sandbox == nil {
		return []layout.FlexChild{row("none", core.SandboxNone, "No sandbox", "Always available", theme.TextDim, "")}
	}
	det, ok := u.sandbox.SandboxDetection()
	if !ok {
		return []layout.FlexChild{layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Looking at what this Mac can run…").Layout)}
	}
	var out []layout.FlexChild
	if det.Mac.Available {
		detail := det.Mac.Detail
		if !sandbox.Implemented(core.SandboxMac) {
			detail = "not in this version yet"
		}
		out = append(out, row("mac", core.SandboxMac, "Mac sandbox", "Available", sbGreen(), detail))
	} else {
		out = append(out, row("mac", core.SandboxMac, "Mac sandbox", "Not available", theme.TextDim, det.Mac.Detail))
	}
	if len(det.Engines) == 0 {
		out = append(out, row("docker", core.SandboxDocker, "Docker", "Not found", theme.TextDim, "install OrbStack or Docker Desktop"))
	}
	chosen, _ := det.Engine(u.state.Sandboxing.Engine)
	for _, e := range det.Engines {
		state, c := "Running · "+e.Version, sbGreen()
		switch {
		case e.TooOld:
			state, c = "Too old · needs "+sandboxMinDesktop(), sbRed()
		case !e.Running:
			state, c = strings.ToUpper(e.Err[:1])+e.Err[1:], theme.TextDim
		}
		detail := strings.TrimPrefix(e.Endpoint, "unix://")
		if e.Endpoint == chosen.Endpoint && e.Usable() {
			detail = "used by bento · " + detail
		}
		out = append(out, row("docker:"+e.Name, core.SandboxDocker, e.Name, state, c, detail))
	}
	if det.Lima.Installed {
		out = append(out, row("vm", core.SandboxVM, "Private VM", "Ready · Lima", sbGreen(), "one VM per space with its own Docker, only the space's folders inside"))
	} else {
		out = append(out, row("vm", core.SandboxVM, "Private VM", "Needs Lima", theme.TextDim, "brew install lima: one VM per space with its own Docker"))
	}
	if det.AppleContainer.Installed {
		out = append(out, row("apple-container", core.SandboxVM, "Apple container", "Not supported yet", theme.TextDim, "Docker can't run inside it"))
	}
	return out
}

func (u *UI) sandboxImageRows(gtx layout.Context, s *sandboxSettings, section func(string) layout.FlexChild, dim func(string) layout.FlexChild) []layout.FlexChild {
	if u.sandbox == nil {
		return nil
	}
	if !s.diskAsked {
		s.diskAsked = true
		u.sandbox.RefreshSandboxDisk()
	}
	if s.rebuild.Clicked(gtx) && !u.heldInProposal() {
		u.sandbox.BuildSandboxImage()
	}
	if s.buildLog.Clicked(gtx) {
		s.logOpen = !s.logOpen
	}
	if s.clean.Clicked(gtx) {
		s.confirm = true
	}
	if s.cleanNo.Clicked(gtx) {
		s.confirm = false
	}
	if s.cleanOK.Clicked(gtx) {
		s.confirm = false
		if !u.heldInProposal() {
			u.sandbox.CleanSandbox()
		}
	}
	st := u.sandbox.SandboxDisk()
	r := st.Report
	line := func(label, text string, col color.NRGBA) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontUI, theme.TextSizeSmall, col, text)
			l.MaxLines = 0
			return u.area(label, l.Layout)(gtx)
		})
	}
	withLink := func(label, text string, col color.NRGBA, c *widget.Clickable, id, link string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.label(theme.FontUI, theme.TextSizeSmall, col, text)
					l.MaxLines = 0
					return u.area(label, l.Layout)(gtx)
				}),
				hspace(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if c == nil || st.Doing != "" {
						return layout.Dimensions{}
					}
					return u.link(gtx, c, id, link)
				}),
			)
		})
	}
	out := []layout.FlexChild{section("bento's image")}
	switch {
	case strings.HasPrefix(st.Doing, "Building"):
		out = append(out, withLink("sandbox-image", st.Doing+"…", sbAmber(), &s.buildLog, "btn:sandbox-image-log", map[bool]string{false: "Show the log", true: "Hide the log"}[s.logOpen]))
	case st.At.IsZero():
		out = append(out, line("sandbox-image", "Looking at the engine…", theme.TextDim))
	case r.Built:
		text := fmt.Sprintf("%s · built %s · %s", firstTag(r.Image.Tags), resolvedAgo(r.Image.Created), bytesText(r.Image.Size))
		out = append(out, withLink("sandbox-image", text, theme.TextDim, &s.rebuild, "btn:sandbox-image-build", "Rebuild"))
	default:
		out = append(out, withLink("sandbox-image", "Not built yet: the first sandboxed start builds it, or build it now.", theme.TextDim, &s.rebuild, "btn:sandbox-image-build", "Build now"))
	}
	if s.logOpen && st.Log != "" {
		out = append(out, vspace(4), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			lines := strings.Split(st.Log, "\n")
			if len(lines) > 12 {
				lines = lines[len(lines)-12:]
			}
			l := u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, strings.Join(lines, "\n"))
			l.MaxLines = 0
			return l.Layout(gtx)
		}))
	}
	out = append(out, dim("Built on this Mac from bento's own Dockerfile; it isn't pulled from a registry yet."))

	out = append(out, section("Disk"))
	if !st.At.IsZero() {
		stopped := len(r.OldContainers)
		out = append(out, line("sandbox-disk", fmt.Sprintf("Images: %d (%s) · volumes: %d (%s) · containers: %d, %d stopped",
			len(r.Images), bytesText(r.Size(r.Images, nil)), len(r.Volumes), bytesText(r.Size(nil, r.Volumes)), len(r.Containers), stopped), theme.TextDim))
		unused := r.Unused()
		switch {
		case unused == 0:
			out = append(out, line("sandbox-unused", "Nothing unused.", theme.TextDim))
		case s.confirm:
			text := cleanUpQuestion(r)
			out = append(out, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, u.label(theme.FontUI, theme.TextSizeSmall, sbAmber(), text).Layout),
					hspace(8),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.confirmRow(gtx, &s.cleanNo, "btn:sandbox-clean-no", &s.cleanOK, "btn:sandbox-clean-ok", "Clean Up", true)
					}),
				)
			}))
		default:
			text := "Unused: " + joinAnd(unusedParts(r))
			if size := r.Size(r.OldImages, r.OldVolumes); size > 0 {
				text += " · " + bytesText(size)
			}
			out = append(out, withLink("sandbox-unused", text, theme.TextDim, &s.clean, "btn:sandbox-clean", "Clean Up…"))
		}
	}
	if st.Doing == "Cleaning up" {
		out = append(out, line("sandbox-cleaning", "Cleaning up…", sbAmber()))
	}
	if st.Problem != "" {
		out = append(out, line("sandbox-disk-problem", st.Problem, sbRed()))
	}
	return out
}

func firstTag(tags []string) string {
	if len(tags) == 0 {
		return "(untagged)"
	}
	return tags[0]
}

func bytesText(n int64) string {
	switch {
	case n >= 1e9:
		return fmt.Sprintf("%.1f GB", float64(n)/1e9)
	case n >= 1e6:
		return fmt.Sprintf("%.0f MB", float64(n)/1e6)
	case n >= 1e3:
		return fmt.Sprintf("%.0f KB", float64(n)/1e3)
	}
	return fmt.Sprintf("%d bytes", n)
}

func sandboxMinDesktop() string { return "4.44.3" }

type spacesSettings struct {
	selected core.ID
	rows     map[core.ID]*widget.Clickable
	edit     widget.Clickable
}

func (u *UI) spacesPage(gtx layout.Context) layout.Dimensions {
	s := &u.settings.spaces
	if s.rows == nil {
		s.rows = map[core.ID]*widget.Clickable{}
	}
	if _, ok := u.state.Space(s.selected); !ok {
		s.selected = u.state.ActiveSpaceID
	}
	for _, sp := range u.state.Spaces {
		c := s.rows[sp.ID]
		if c == nil {
			continue
		}
		c.Clicked(gtx)
		if _, pressed := u.pressedNow(gtx, c); pressed {
			s.selected = sp.ID
			if u.pressCount(gtx, "settings-space:"+string(sp.ID)) == 2 {
				u.editSpaceFromSettings(sp)
				return layout.Dimensions{}
			}
		}
	}
	if s.edit.Clicked(gtx) {
		if sp, ok := u.state.Space(s.selected); ok {
			u.editSpaceFromSettings(sp)
			return layout.Dimensions{}
		}
	}
	b := u.newRows(pageSpaces)
	u.spacesRows(b)
	return u.layoutRows(gtx, b)
}

func (u *UI) editSpaceFromSettings(sp core.Space) {
	u.stackDialog(func() { u.openSpaceSettings(sp) })
}

type spaceCell struct {
	id, words string
	own       bool
	amber     bool
	mono      bool
}

func (u *UI) spaceCells(sp core.Space) []spaceCell {
	cells := []spaceCell{{id: "sandbox", words: "No sandbox", own: true, amber: true}}
	if sp.Sandbox.On() {
		words := sp.Sandbox.Type.Name() + " · Balanced"
		amber := false
		if l := sandbox.Loosenings(sp.Sandbox, ""); len(l) > 0 {
			words, amber = sp.Sandbox.Type.Name()+" · "+l[0].Short, true
			if len(l) > 1 {
				words += " and " + itoa(len(l)-1) + " more"
			}
		}
		cells[0] = spaceCell{id: "sandbox", words: words, own: true, amber: amber}
	}
	account := spaceCell{id: "account", words: "Default"}
	if sp.Account != "" {
		account = spaceCell{id: "account", words: sp.Account, own: true}
	} else if a, src, ok := u.state.SpaceAccount(sp.ID, core.AgentClaude); ok && src == core.AccountFromSpaceProject {
		account = spaceCell{id: "account", words: "The repository's · " + a.Name, own: true}
	}
	cells = append(cells, account)
	command := spaceCell{id: "command", words: "Default"}
	if cfg := u.spaceConfigOf(sp, u.now); cfg.CommandFrom != spaceconfig.LayerDefault && cfg.Agent.Command != spaceconfig.DefaultCommand {
		command = spaceCell{id: "command", words: cfg.Agent.Command, own: true, mono: true}
	}
	cells = append(cells, command)
	if u.beta(core.BetaMCP) {
		m := sp.MCP
		var parts []string
		if m.Through == core.ThroughAgent {
			parts = append(parts, "Agents hold sign-ins")
		}
		if m.NoHold {
			parts = append(parts, "Writes go through")
		}
		if n := len(m.Servers); n > 0 {
			parts = append(parts, plural(n, "server set", "servers set"))
		}
		mcpCell := spaceCell{id: "mcp", words: "Default"}
		if len(parts) > 0 {
			mcpCell = spaceCell{id: "mcp", words: strings.Join(parts, " · "), own: true}
		}
		cells = append(cells, mcpCell)
	}
	return cells
}

func (u *UI) spacesColumns() ([]string, []unit.Dp) {
	heads, widths := []string{"Sandbox", "Account", "Agent command"}, []unit.Dp{150, 110, 0}
	if u.beta(core.BetaMCP) {
		heads, widths = append(heads, "MCP"), append(widths, 110)
	}
	return heads, widths
}

func (u *UI) spacesRows(b *pageRows) {
	s := &u.settings.spaces
	if s.rows == nil {
		s.rows = map[core.ID]*widget.Clickable{}
	}
	b.section("spaces-list", "Spaces")
	open := "Edit… or a double-click"
	if h := u.hint(keymap.SpaceSettings); h != "" {
		open += ", or " + h + " for the active space"
	}
	b.note("What a space has of its own. Everything else follows the defaults on each page. A space's settings are its own dialog: " + open + ".")
	if len(u.state.Spaces) == 0 {
		b.note("No spaces yet: New Space… (⌘N) adds a repository.")
		return
	}
	heads, widths := u.spacesColumns()
	row := func(gtx layout.Context, first layout.Widget, cells []layout.Widget) layout.Dimensions {
		children := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			w := min(gtx.Dp(190), gtx.Constraints.Max.X)
			gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
			return first(gtx)
		})}
		for i, c := range cells {
			child := layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				w := min(gtx.Dp(widths[i]), gtx.Constraints.Max.X)
				gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
				return c(gtx)
			})
			if widths[i] == 0 {
				child = layout.Flexed(1, c)
			}
			children = append(children, hspace(theme.PadSmall), child)
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, children...)
	}
	b.widget(10, func(gtx layout.Context) layout.Dimensions {
		head := func(text string) layout.Widget {
			return u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, text).Layout
		}
		cells := make([]layout.Widget, len(heads))
		for i, h := range heads {
			cells[i] = head(h)
		}
		return layout.Inset{Left: theme.PadSmall, Right: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return row(gtx, head("Space"), cells)
		})
	})
	b.widget(4, hline(theme.Border))
	for _, sp := range u.state.Spaces {
		c := s.rows[sp.ID]
		if c == nil {
			c = &widget.Clickable{}
			s.rows[sp.ID] = c
		}
		cells := u.spaceCells(sp)
		b.widget(0, func(gtx layout.Context) layout.Dimensions {
			ws := make([]layout.Widget, len(cells))
			for i, cell := range cells {
				ink, font := theme.TextDim, theme.FontUI
				if cell.own {
					ink = theme.Text
				}
				if cell.amber {
					ink = sbAmber()
				}
				if cell.mono {
					font = theme.FontMono
				}
				state := "default"
				if cell.own {
					state = "own"
				}
				ws[i] = u.area("settings-space-cell:"+sp.Name+":"+cell.id+":"+state, func(gtx layout.Context) layout.Dimensions {
					l := u.label(font, theme.TextSizeNote, ink, cell.words)
					l.MaxLines = 1
					return l.Layout(gtx)
				})
			}
			name := func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(u.label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, sp.Name).Layout),
					hspace(6),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, sp.Path)
						l.MaxLines = 1
						return l.Layout(gtx)
					}),
				)
			}
			return c.Layout(gtx, labelled("settings-space-row:"+sp.Name, func(gtx layout.Context) layout.Dimensions {
				return layout.Background{}.Layout(gtx,
					func(gtx layout.Context) layout.Dimensions {
						switch held := u.held(c, "settings-space-row:"+sp.Name); {
						case sp.ID == s.selected:
							fillRoundRect(gtx, gtx.Constraints.Min, theme.Selected, gtx.Dp(theme.Radius))
						case held || c.Hovered():
							fillRoundRect(gtx, gtx.Constraints.Min, stateFill(theme.Hover, theme.Hover, theme.Pressed, held, true), gtx.Dp(theme.Radius))
						}
						return layout.Dimensions{Size: gtx.Constraints.Min}
					},
					func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						return layout.Inset{Left: theme.PadSmall, Right: theme.PadSmall, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return row(gtx, name, ws)
						})
					},
				)
			}))
		})
		b.found("settings-space-row:"+sp.Name, sp.Name+" Settings", sp.Path)
	}
	b.widget(4, hline(theme.Border))
	b.widget(8, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, u.noteColour("Double-click a row, or select it and Edit…, for its settings.", theme.TextDim)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.button(gtx, &s.edit, "btn:settings-space-edit", "Edit…", false)
			}),
		)
	})
	b.entry("btn:settings-space-edit", "Edit a space's settings")
	def, _ := u.state.DefaultAccount(core.AgentClaude)
	follows := "When a space has no setting of its own: account " + cmpOr(def.Name, "this Mac's sign-in") + " (Settings › Accounts) · agent command " + spaceconfig.DefaultCommand
	if u.beta(core.BetaMCP) {
		follows += " · MCP: bento holds sign-ins, writes wait for a card"
	} else {
		follows += " · MCP: as Claude Code has it (MCP through bento is off in Settings › Beta)"
	}
	b.widget(14, u.noteColour(follows+".", theme.Text))
	newType := u.state.Sandboxing.DefaultType
	starts := "No sandbox"
	if newType != core.SandboxNone {
		starts = newType.Name() + " · Balanced"
	}
	b.widget(6, u.noteColour("Sandboxes are copied, never followed: new spaces start with "+starts+" (Settings › Sandboxing); existing spaces keep theirs.", theme.TextDim))
}

func cleanUpQuestion(r sandbox.DiskReport) string {
	text := "Remove " + joinAnd(unusedParts(r))
	if size := r.Size(r.OldImages, r.OldVolumes); size > 0 {
		text += " (" + bytesText(size) + ")"
	}
	return text + "?"
}

func unusedParts(r sandbox.DiskReport) []string {
	var parts []string
	add := func(n int, one, many string) {
		if n > 0 {
			parts = append(parts, plural(n, one, many))
		}
	}
	add(len(r.OldImages), "old image", "old images")
	add(len(r.OldVolumes), "volume of a space that is gone", "volumes of spaces that are gone")
	add(len(r.OldContainers), "stopped container", "stopped containers")
	add(len(r.OldTools)+len(r.OldEngineTools), "tool version no space uses", "tool versions no space uses")
	return parts
}
