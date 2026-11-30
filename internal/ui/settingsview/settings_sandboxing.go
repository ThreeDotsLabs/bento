package settingsview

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
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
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

func (u *SettingsView) typeMeans(id string, t core.SandboxType) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, sandbox.WordsOf(t).Line)
		l.MaxLines = 0
		return u.Area(id+":"+t.Key(), l.Layout)(gtx)
	}
}

func (u *SettingsView) sandboxingPage(gtx layout.Context) layout.Dimensions {
	s := &u.Settings.sb
	for i, t := range core.SandboxTypes {
		if s.defaults[i].Clicked(gtx) {
			if ok, _, _ := u.TypeState(t); ok {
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
		u.Settings.Page = uiview.PageAccounts
		u.countPage(uiview.PageAccounts)
	}
	if s.page.Clicked(gtx) {
		u.leaveSettings(func() { u.OpenSandboxes(u.SandboxesSpaceFor(u.State().ActiveSpaceID)) })
	}
	b := u.NewRows(uiview.PageSandboxing)
	u.sandboxingRows(b)
	return u.LayoutRows(gtx, b)
}

func (u *SettingsView) sandboxingRows(b *PageRows) {
	s := &u.Settings.sb
	b.Group("sandboxing", "", nil)
	var types []popItem
	var shown []core.SandboxType
	for _, t := range core.SandboxTypes {
		ok, _, _ := u.TypeState(t)
		if !ok && t != s.def || !u.SandboxTypeOffered(t, u.State().Sandboxing.DefaultType) {
			continue
		}
		types = append(types, popItem{id: t.Key(), words: t.Name()})
		shown = append(shown, t)
	}
	runIn := func(gtx layout.Context) layout.Dimensions {
		on := -1
		for i, t := range shown {
			if t == s.def {
				on = i
			}
		}
		return u.choicePopUp("settings:sandbox-default", types, on, func(i int) {
			if ok, _, _ := u.TypeState(shown[i]); ok {
				s.def = shown[i]
			}
		})(gtx)
	}
	b.Row(u.macRow("sandboxing.new_spaces_run_in", LookRow{ID: "settings:sandbox-default", Label: "New spaces run in", Control: runIn,
		LineW: u.typeMeans("settings:sandbox-default-means", s.def), Problem: s.err}),
		"New spaces start with: no sandbox, the macOS sandbox, Docker or a Private VM. A space's own choice is kept in the space; this only seeds New Space.")
	var ids, words []string
	for _, m := range usualChoices {
		name := sandbox.NetworkName(m)
		if m == core.NetUnset {
			name = "Ask every time"
		}
		ids, words = append(ids, string(m)), append(words, name)
	}
	usual := func(gtx layout.Context) layout.Dimensions {
		on := -1
		for i, m := range usualChoices {
			if s.usual == m {
				on = i
			}
		}
		return u.LookTrack(gtx, "settings:sandbox-network", ids, words, on, func(i int) { s.usual = usualChoices[i] })
	}
	b.Row(u.macRow("sandboxing.usual_network", LookRow{ID: "settings:sandbox-network", Label: "Usual network", Named: "My usual network choice", Control: usual,
		Line: "Preselected when you pick a sandbox for a new space."}),
		"With Ask every time, nothing is preselected.")

	b.Group("sandboxing-mac", "Engines and sign-in", nil)
	b.Row(LookRow{ID: "btn:settings-sandboxes-page", Label: "Engines, image and disk", Control: u.smallButton(&s.page, "btn:settings-sandboxes-page", "Sandboxes Page…")},
		"This Mac's engines, Speed and Measure, Isolation and Verify, disk and bento's image are on the Sandboxes page. Disk: images, volumes and containers; Clean up. bento's image.")
	b.Row(LookRow{ID: "btn:settings-accounts", Label: "Sign-in and keys", Control: u.smallButton(&s.accounts, "btn:settings-accounts", "Accounts…"),
		LineW: u.Area("sandbox-signin", u.NoteColour("Agents sign in with their space's account; keys stay on this Mac.", theme.TextDim))},
		"Sign-in for sandboxes. Sandboxed agents sign in with their space's account, your terminal's sign-in included. Keys stay on this Mac, sandbox or not: an agent reaches Anthropic through bento, which adds the account's key to each request.")
}

func (u *SettingsView) checkedAgo() string {
	if u.Sandbox() == nil {
		return ""
	}
	det, ok := u.Sandbox().SandboxDetection()
	if !ok {
		return "checking…"
	}
	d := time.Since(det.At)
	if d < time.Minute {
		return "checked just now"
	}
	return fmt.Sprintf("checked %d min ago", int(d.Minutes()))
}

func (u *SettingsView) detectedRows() []layout.FlexChild {
	row := func(id string, t core.SandboxType, name, state string, c color.NRGBA, detail string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 3, Bottom: 3}.Layout(gtx, u.Area("runtime:"+id, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Top: 2}.Layout(gtx, uiview.SbIcon(u.SbIcons().Types[t], theme.TextDim, 15))
					}),
					kit.Hspace(8),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
									layout.Flexed(1, u.Label(theme.FontUIMedium, theme.TextSize, theme.Text, name).Layout),
									layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, c, state).Layout),
								)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if detail == "" {
									return layout.Dimensions{}
								}
								l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, detail)
								l.MaxLines = 2
								return l.Layout(gtx)
							}),
						)
					}),
				)
			}))
		})
	}
	if u.Sandbox() == nil {
		return []layout.FlexChild{row("none", core.SandboxNone, "No sandbox", "Always available", theme.TextDim, "")}
	}
	det, ok := u.Sandbox().SandboxDetection()
	if !ok {
		return []layout.FlexChild{layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Looking at what this Mac can run…").Layout)}
	}
	var out []layout.FlexChild
	if det.Mac.Available {
		detail := det.Mac.Detail
		if !sandbox.Implemented(core.SandboxMac) {
			detail = "not in this version yet"
		}
		out = append(out, row("mac", core.SandboxMac, "Mac sandbox", "Available", theme.Text, detail))
	} else {
		out = append(out, row("mac", core.SandboxMac, "Mac sandbox", "Not available", theme.TextDim, det.Mac.Detail))
	}
	if len(det.Engines) == 0 {
		out = append(out, row("docker", core.SandboxDocker, "Docker", "Not found", theme.TextDim, "install OrbStack or Docker Desktop"))
	}
	chosen, _ := det.Engine(u.State().Sandboxing.Engine)
	for _, e := range det.Engines {
		state, c := "Running · "+e.Version, theme.Text
		switch {
		case e.TooOld:
			state, c = "✕ Too old · needs "+sandboxMinDesktop(), theme.Text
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
		out = append(out, row("vm", core.SandboxVM, "Private VM", "Ready · Lima", theme.Text, "one VM per space with its own Docker, only the space's folders inside"))
	} else {
		out = append(out, row("vm", core.SandboxVM, "Private VM", "Needs Lima", theme.TextDim, "brew install lima: one VM per space with its own Docker"))
	}
	if det.AppleContainer.Installed {
		out = append(out, row("apple-container", core.SandboxVM, "Apple container", "Not supported yet", theme.TextDim, "Docker can't run inside it"))
	}
	return out
}

func (u *SettingsView) sandboxImageRows(gtx layout.Context, s *sandboxSettings, section func(string) layout.FlexChild, dim func(string) layout.FlexChild) []layout.FlexChild {
	if u.Sandbox() == nil {
		return nil
	}
	if !s.diskAsked {
		s.diskAsked = true
		u.Sandbox().RefreshSandboxDisk()
	}
	if s.rebuild.Clicked(gtx) && !u.HeldInProposal() {
		u.Sandbox().BuildSandboxImage()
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
		if !u.HeldInProposal() {
			u.Sandbox().CleanSandbox()
		}
	}
	st := u.Sandbox().SandboxDisk()
	r := st.Report
	line := func(label, text string, col color.NRGBA) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeSmall, col, text)
			l.MaxLines = 0
			return u.Area(label, l.Layout)(gtx)
		})
	}
	withLink := func(label, text string, col color.NRGBA, c *widget.Clickable, id, link string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSizeSmall, col, text)
					l.MaxLines = 0
					return u.Area(label, l.Layout)(gtx)
				}),
				kit.Hspace(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if c == nil || st.Doing != "" {
						return layout.Dimensions{}
					}
					return u.dimLink(gtx, c, id, link)
				}),
			)
		})
	}
	out := []layout.FlexChild{section("bento's image")}
	switch {
	case strings.HasPrefix(st.Doing, "Building"):
		out = append(out, withLink("sandbox-image", st.Doing+"…", theme.TextDim, &s.buildLog, "btn:sandbox-image-log", map[bool]string{false: "Show the log", true: "Hide the log"}[s.logOpen]))
	case st.At.IsZero():
		out = append(out, line("sandbox-image", "Looking at the engine…", theme.TextDim))
	case r.Built:
		text := fmt.Sprintf("%s · built %s · %s", firstTag(r.Image.Tags), resolvedAgo(r.Image.Created), bytesText(r.Image.Size))
		out = append(out, withLink("sandbox-image", text, theme.TextDim, &s.rebuild, "btn:sandbox-image-build", "Rebuild"))
	default:
		out = append(out, withLink("sandbox-image", "Not built yet: the first sandboxed start builds it, or build it now.", theme.TextDim, &s.rebuild, "btn:sandbox-image-build", "Build now"))
	}
	if s.logOpen && st.Log != "" {
		out = append(out, kit.Vspace(4), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			lines := strings.Split(st.Log, "\n")
			if len(lines) > 12 {
				lines = lines[len(lines)-12:]
			}
			l := u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, strings.Join(lines, "\n"))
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
					layout.Flexed(1, u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, text).Layout),
					kit.Hspace(8),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.confirmRow(gtx, &s.cleanNo, "btn:sandbox-clean-no", &s.cleanOK, "btn:sandbox-clean-ok", "Clean Up", true)
					}),
				)
			}))
		default:
			text := "Unused: " + uiview.JoinAnd(unusedParts(r))
			if size := r.Size(r.OldImages, r.OldVolumes); size > 0 {
				text += " · " + bytesText(size)
			}
			out = append(out, withLink("sandbox-unused", text, theme.TextDim, &s.clean, "btn:sandbox-clean", "Clean Up…"))
		}
	}
	if st.Doing == "Cleaning up" {
		out = append(out, line("sandbox-cleaning", "Cleaning up…", theme.TextDim))
	}
	if st.Problem != "" {
		out = append(out, line("sandbox-disk-problem", "✕ "+st.Problem, theme.Text))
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

func (u *SettingsView) spacesPage(gtx layout.Context) layout.Dimensions {
	s := &u.Settings.spaces
	if s.rows == nil {
		s.rows = map[core.ID]*widget.Clickable{}
	}
	if _, ok := u.State().Space(s.selected); !ok {
		s.selected = u.State().ActiveSpaceID
	}
	for _, sp := range u.State().Spaces {
		c := s.rows[sp.ID]
		if c == nil {
			continue
		}
		c.Clicked(gtx)
		if _, pressed := u.PressedNow(gtx, c); pressed {
			s.selected = sp.ID
			if u.PressCount(gtx, "settings-space:"+string(sp.ID)) == 2 {
				u.editSpaceFromSettings(sp)
				return layout.Dimensions{}
			}
		}
	}
	if s.edit.Clicked(gtx) {
		if sp, ok := u.State().Space(s.selected); ok {
			u.editSpaceFromSettings(sp)
			return layout.Dimensions{}
		}
	}
	b := u.NewRows(uiview.PageSpaces)
	u.spacesRows(b)
	return u.LayoutRows(gtx, b)
}

func (u *SettingsView) editSpaceFromSettings(sp core.Space) {
	u.StackDialog(func() { u.OpenSpaceSettings(sp) })
}

type spaceCell struct {
	id, words string
	own       bool
	amber     bool
	mono      bool
}

func (u *SettingsView) spaceCells(sp core.Space) []spaceCell {
	cells := []spaceCell{{id: "sandbox", words: "No sandbox", own: true}}
	if sp.Sandbox.On() {
		words := sp.Sandbox.Type.Name() + " · Balanced"
		amber := false
		if l := sandbox.Loosenings(sp.Sandbox, ""); len(l) > 0 {
			words, amber = sp.Sandbox.Type.Name()+" · "+l[0].Short, true
			if len(l) > 1 {
				words += " and " + uiview.Itoa(len(l)-1) + " more"
			}
		}
		cells[0] = spaceCell{id: "sandbox", words: words, own: true, amber: amber}
	}
	account := spaceCell{id: "account", words: "Default"}
	if sp.Account != "" {
		account = spaceCell{id: "account", words: sp.Account, own: true}
	} else if a, src, ok := u.State().SpaceAccount(sp.ID, core.AgentClaude); ok && src == core.AccountFromSpaceProject {
		account = spaceCell{id: "account", words: "The repository's · " + a.Name, own: true}
	}
	cells = append(cells, account)
	command := spaceCell{id: "command", words: "Default"}
	if cfg := u.SpaceConfigOf(sp, u.Now()); cfg.CommandFrom != spaceconfig.LayerDefault && cfg.Agent.Command != spaceconfig.DefaultCommand {
		command = spaceCell{id: "command", words: cfg.Agent.Command, own: true, mono: true}
	}
	cells = append(cells, command)
	m := sp.MCP
	var parts []string
	if m.Through == core.ThroughAgent {
		parts = append(parts, "Agents hold sign-ins")
	}
	if m.NoHold {
		parts = append(parts, "Writes go through")
	}
	if n := len(m.Servers); n > 0 {
		parts = append(parts, kit.Plural(n, "server set", "servers set"))
	}
	mcpCell := spaceCell{id: "mcp", words: "Default"}
	if len(parts) > 0 {
		mcpCell = spaceCell{id: "mcp", words: strings.Join(parts, " · "), own: true}
	}
	return append(cells, mcpCell)
}

func (u *SettingsView) spacesColumns() ([]string, []unit.Dp) {
	return []string{"Sandbox", "Account", "Agent command", "MCP"}, []unit.Dp{190, 110, 0, 110}
}

func (u *SettingsView) spacesRows(b *PageRows) {
	s := &u.Settings.spaces
	if s.rows == nil {
		s.rows = map[core.ID]*widget.Clickable{}
	}
	open := "Edit… or a double-click"
	if h := u.Hint(keymap.SpaceSettings); h != "" {
		open += ", or " + h + " for the active space"
	}
	follows := "Default: agent " + core.NewSpaceAgentLabel + ", none picked yet (Settings › Accounts)"
	if pick := u.State().NewSpaceAgentNow(); pick.Known() {
		def, _ := u.State().DefaultAccount(u.State().AgentWordKind(pick.Word))
		follows = "Default: account " + kit.CmpOr(def.Name, "this Mac's sign-in") + " (Settings › Accounts) · agent command " + pick.Word + ", the " + core.NewSpaceAgentLabel
	}
	follows += " · MCP: bento holds sign-ins, writes wait for a card"
	newType := u.State().Sandboxing.DefaultType
	starts := "No sandbox"
	if newType != core.SandboxNone {
		starts = newType.Name() + " · Balanced"
	}
	help := "What a space has of its own. Everything else follows the defaults on each page. A space's settings are its own pages: " + open + ". " + follows + ". Sandboxes are copied, never followed: new spaces start with " + starts + " (Settings › Sandboxing); existing spaces keep theirs."
	var edit layout.Widget
	if len(u.State().Spaces) > 0 {
		edit = u.smallButton(&s.edit, "btn:settings-space-edit", "Edit…")
	}
	b.Group("spaces-list", "What each space has of its own", edit)
	if len(u.State().Spaces) == 0 {
		b.Row(LookRow{ID: "settings:spaces-none", Label: "No spaces yet", Line: "New Space… (⌘N) adds a repository."}, help)
		return
	}
	heads, widths := u.spacesColumns()
	row := func(gtx layout.Context, first layout.Widget, cells []layout.Widget) layout.Dimensions {
		fixed, rest := gtx.Dp(LookLabelColumn), gtx.Dp(lookRowGap)*len(cells)
		for _, w := range widths {
			if w == 0 {
				rest += gtx.Dp(120)
			}
			fixed += gtx.Dp(w)
		}
		scale := min(1, float32(gtx.Constraints.Max.X-rest)/float32(max(fixed, 1)))
		width := func(w unit.Dp) int { return max(int(float32(gtx.Dp(w))*scale), 0) }
		children := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			w := min(width(LookLabelColumn), gtx.Constraints.Max.X)
			gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
			return first(gtx)
		})}
		for i, c := range cells {
			child := layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				w := min(width(widths[i]), gtx.Constraints.Max.X)
				gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
				return c(gtx)
			})
			if widths[i] == 0 {
				child = layout.Flexed(1, c)
			}
			children = append(children, kit.Hspace(lookRowGap), child)
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, children...)
	}
	b.InGroup(func(gtx layout.Context) layout.Dimensions {
		head := func(text string) layout.Widget {
			return u.Label(theme.FontUIBold, theme.TextSizeNote, theme.TextDim, text).Layout
		}
		cells := make([]layout.Widget, len(heads))
		for i, h := range heads {
			cells[i] = head(h)
		}
		return layout.Inset{Left: lookRowPadX, Right: lookRowPadX, Top: 8, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return row(gtx, head("Space"), cells)
		})
	})
	b.found("btn:settings-space-edit", "Edit a space's settings", help)
	for _, sp := range u.State().Spaces {
		c := s.rows[sp.ID]
		if c == nil {
			c = &widget.Clickable{}
			s.rows[sp.ID] = c
		}
		cells := u.spaceCells(sp)
		b.InGroup(func(gtx layout.Context) layout.Dimensions {
			ws := make([]layout.Widget, len(cells))
			for i, cell := range cells {
				ink, font := theme.TextDim, theme.FontUI
				if cell.own {
					ink = theme.Text
				}
				if cell.mono {
					font = theme.FontMono
				}
				state := "default"
				if cell.own {
					state = "own"
				}
				words := func(gtx layout.Context) layout.Dimensions {
					l := u.Label(font, theme.TextSizeNote, ink, cell.words)
					l.MaxLines = 1
					return l.Layout(gtx)
				}
				label := "settings-space-cell:" + sp.Name + ":" + cell.id + ":" + state
				ws[i] = u.Area(label, words)
				if cell.amber {
					ws[i] = u.Area(label, func(gtx layout.Context) layout.Dimensions { return u.CautionBefore(gtx, label, words) })
				}
			}
			name := func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(u.Label(theme.FontUI, theme.TextSize, theme.Text, sp.Name).Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, sp.Path)
						l.MaxLines = 1
						return l.Layout(gtx)
					}),
				)
			}
			return c.Layout(gtx, kit.Labelled("settings-space-row:"+sp.Name, func(gtx layout.Context) layout.Dimensions {
				return layout.Background{}.Layout(gtx,
					func(gtx layout.Context) layout.Dimensions {
						switch held := u.Held(c, "settings-space-row:"+sp.Name); {
						case sp.ID == s.selected:
							kit.FillRect(gtx, gtx.Constraints.Min, theme.Selected)
						case held || c.Hovered():
							kit.FillRect(gtx, gtx.Constraints.Min, kit.StateFill(theme.Hover, theme.Hover, theme.Pressed, held, true))
						}
						return layout.Dimensions{Size: gtx.Constraints.Min}
					},
					func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						return layout.Inset{Left: lookRowPadX, Right: lookRowPadX, Top: 8, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return row(gtx, name, ws)
						})
					},
				)
			}))
		})
		b.found("settings-space-row:"+sp.Name, sp.Name+" Settings", sp.Path)
	}
	b.OnPage(8, u.Area("settings:spaces-defaults", u.NoteColour(follows+".", theme.TextDim)))
}

func cleanUpQuestion(r sandbox.DiskReport) string {
	text := "Remove " + uiview.JoinAnd(unusedParts(r))
	if size := r.Size(r.OldImages, r.OldVolumes); size > 0 {
		text += " (" + bytesText(size) + ")"
	}
	return text + "?"
}

func unusedParts(r sandbox.DiskReport) []string {
	var parts []string
	add := func(n int, one, many string) {
		if n > 0 {
			parts = append(parts, kit.Plural(n, one, many))
		}
	}
	add(len(r.OldImages), "old image", "old images")
	add(len(r.OldVolumes), "volume of a space that is gone", "volumes of spaces that are gone")
	add(len(r.OldContainers), "stopped container", "stopped containers")
	add(len(r.OldTools)+len(r.OldEngineTools), "tool version no space uses", "tool versions no space uses")
	return parts
}
