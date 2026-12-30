package settingsview

import (
	"image"
	"path"
	"slices"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/appsettings"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type settingsFind struct {
	Ed           widget.Editor
	query        string
	hits         []SettingEntry
	sel          int
	rows         []widget.Clickable
	list         widget.List
	showAll, ask widget.Clickable
	clearBtn     widget.Clickable
	landed       bool
	back         event.Tag
	order, stops []event.Tag
}

const landedRegion = "settings-landed"

func (f *settingsFind) words() []string {
	return strings.Fields(strings.ToLower(f.Ed.Text()))
}

func (f *settingsFind) active() bool { return strings.TrimSpace(f.Ed.Text()) != "" }

func (f *settingsFind) holdsMark() bool { return f.active() && len(f.hits) > 0 }

func (f *settingsFind) clear() bool {
	if !f.active() {
		return false
	}
	f.Ed.SetText("")
	f.query, f.hits, f.sel = "|", nil, 0
	return true
}

func (e SettingEntry) Words() string { return e.hint }

func (e SettingEntry) matches(words []string) bool {
	text := strings.ToLower(e.Label + " " + e.hint + " " + e.Setting + " " + e.value + " " + e.says)
	for _, w := range words {
		if !strings.Contains(text, w) {
			return false
		}
	}
	return true
}

func firstNamed(hits []SettingEntry, words []string) int {
	for i, e := range hits {
		if e.inLabel(words) {
			return i
		}
	}
	return 0
}

func (e SettingEntry) inLabel(words []string) bool {
	label := strings.ToLower(e.Label)
	for _, w := range words {
		if !strings.Contains(label, w) {
			return false
		}
	}
	return true
}

func (u *SettingsView) RowsOf(p uiview.SettingsPage) (*PageRows, bool) {
	b := u.NewRows(p)
	switch p {
	case uiview.PageGeneral:
		u.generalRows(b)
	case uiview.PageAgents:
		u.agentsRows(b)
	case uiview.PageNotifications:
		u.notificationsRows(b)
	case uiview.PageAnalytics:
		u.analyticsRows(b)
	case uiview.PageTerminal:
		u.terminalRows(b)
	case uiview.PageEditor:
		u.editorRows(b)
	case uiview.PageDiff:
		u.diffRows(b)
	case uiview.PageReview:
		u.reviewRows(b)
	case uiview.PagePulls:
		u.pullsRows(b)
	case uiview.PageWorktrees:
		u.worktreesRows(b)
	case uiview.PageSearch:
		u.searchRows(b)
	case uiview.PageConcierge:
		u.conciergeRows(b)
	case uiview.PageMCP:
		u.mcpRows(b)
	case uiview.PageGitHub:
		u.githubRows(b)
	case uiview.PageGitLab:
		u.gitlabRows(b)
	case uiview.PagePermissions:
		u.permissionsRows(b)
	case uiview.PageSpaces:
		u.spacesRows(b)
	case uiview.PageUsage:
		u.usageRows(b)
	case uiview.PageBeta:
		u.BetaRows(b)
	case uiview.PageRemEnvs:
		u.RemEnvsFound(b)
	case uiview.PageHistory:
		u.historyRows(b)
	case uiview.PageSandboxing:
		u.sandboxingRows(b)
	default:
		return nil, false
	}
	return b, true
}

func (u *SettingsView) FixedEntries(p uiview.SettingsPage) []SettingEntry {
	at := func(id, label, hint string, then func(*SettingsState)) SettingEntry {
		return SettingEntry{page: p, section: settingsPageID(p), id: id, Label: label, hint: oswords.Say(hint), then: then}
	}
	debug := func(i int) func(*SettingsState) {
		return func(s *SettingsState) { s.DebugTab = i }
	}
	switch p {
	case uiview.PageKeymap:
		return []SettingEntry{
			at("settings:preset", "Keymap preset", strings.Join(keymap.PresetNames(), ", "), nil),
			at("settings:reset-all", "Reset All to Default", "", nil),
			at("settings:key-tips", "Key tips", keymap.KeyTipsLine, nil),
			at("settings:held-keys", keymap.HeldKeysLabel(), keymap.HeldKeysLine(), nil),
			at("settings:keys-as", "Show keys as", "Words or symbols: "+keysAsLine(), nil),
		}
	case uiview.PageAccounts:
		return []SettingEntry{
			at("settings:new-space-agent", core.NewSpaceAgentLabel, "The agent new spaces and the Concierge start on: Claude Code, Codex or an agent of your own.", nil),
			at("btn:account-add", "Add Account", "A plan, an API key or a gateway such as OpenRouter, for Claude Code, Codex or an agent of your own.", nil),
			at("btn:account-test-all", "Test All accounts", "Get each key its way and ask the agent with it.", nil),
			at("settings:new-agents:"+NewAgentsKey(core.AgentClaude), "Use for New Agents", "New agents: the default account each agent type starts on, Claude Code, Codex or your own.", nil),
			at("", "How the key reaches Claude Code", "Asked for when needed, or as a variable.", nil),
		}
	case uiview.PageDebug:
		return []SettingEntry{
			at("", "Startup", "How long bento took to start, step by step.", debug(0)),
			at("", "Performance", "Frames, freezes, CPU profiles.", debug(1)),
			at("", "Keep", "How much of the charts' history is kept in memory: 15 min, 1 h or 4 h (Performance, the gear).", debug(1)),
			at("", "Show a meter in the status bar, left of Claude usage", "CPU, memory, GPU, terminals or the busiest thread (Performance, the gear).", debug(1)),
			at("", "Mark agents and worktrees that use more than", "An orange chip and the row's share of the whole Mac (100% is every core) on the rows that use a lot of CPU (Performance, the gear).", debug(1)),
			at("", "Say in the status bar when the Mac is busy", "Mac busy, and who uses the cores (Performance, the gear).", debug(1)),
			at("", "Draw a scroll the moment it arrives", "Off: on the display's next tick (Performance, the gear).", debug(1)),
		}
	}
	return nil
}

func settingsPageID(p uiview.SettingsPage) string {
	for _, sp := range uiview.SubPages {
		if sp.Page == p {
			return sp.ID
		}
	}
	for _, sp := range uiview.SettingsPages {
		if sp.Page == p {
			return sp.ID
		}
	}
	return ""
}

func (u *SettingsView) findSettings(words []string, typed string) []SettingEntry {
	chip := u.Settings.Win.chip
	var out []SettingEntry
	switch chip {
	case "", "mac":
		out = u.findAppSettings(words, typed)
	case "changed":
		out = u.changedAppSettings(words)
	}
	return append(out, u.findSpaceSettings(words, chip)...)
}

func (u *SettingsView) changedAppSettings(words []string) []SettingEntry {
	now, def := appsettings.Values(u.State()), appDefaults()
	byPage := map[string][]string{}
	for key, v := range now {
		if strings.TrimSpace(v) == strings.TrimSpace(def[key]) {
			continue
		}
		if r, ok := appsettings.Find(key); ok {
			byPage[r.Page] = append(byPage[r.Page], key)
		}
	}
	var out, last []SettingEntry
	for _, p := range uiview.SettingsPages {
		keys := byPage[p.Name]
		if len(keys) == 0 {
			continue
		}
		slices.Sort(keys)
		var entries []SettingEntry
		if b, ok := u.RowsOf(p.Page); ok {
			entries = b.Entries
		} else {
			entries = u.FixedEntries(p.Page)
		}
		found := map[int]SettingEntry{}
		var own []SettingEntry
		for _, key := range keys {
			r, _ := appsettings.Find(key)
			e, i := SettingEntry{page: p.Page, section: settingsPageID(p.Page), Label: strings.TrimPrefix(appsettings.Name(key), r.Page+" › ")}, rowEntry(entries, r)
			if i >= 0 {
				if _, ok := found[i]; ok {
					continue
				}
				e = entries[i]
			}
			e.Setting, e.value, e.source = key, kitOr(r.ValueLabel(now[key]), "empty"), spacesettings.ThisMac
			if len(words) > 0 && !e.matches(words) {
				continue
			}
			if i >= 0 {
				found[i] = e
			} else {
				own = append(own, e)
			}
		}
		var hits []SettingEntry
		for i := range entries {
			if e, ok := found[i]; ok {
				hits = append(hits, e)
			}
		}
		hits = append(hits, own...)
		if p.Page == uiview.PageKeymap {
			last = hits
			continue
		}
		out = append(out, hits...)
	}
	return append(out, last...)
}

func rowEntry(entries []SettingEntry, r appsettings.Row) int {
	first, inGroup := -1, r.Group == ""
	for i, e := range entries {
		if r.Group != "" && e.Label == r.Group {
			inGroup = true
		}
		if e.Heading || e.Label != r.Label {
			continue
		}
		if inGroup {
			return i
		}
		if first < 0 {
			first = i
		}
	}
	return first
}

func (u *SettingsView) findSpaceSettings(words []string, chip string) []SettingEntry {
	var out []SettingEntry
	for _, sp := range u.State().Spaces {
		for _, p := range uiview.SpacePageOrder {
			for _, e := range u.SpaceEntries(sp, p.Tab) {
				if chipPasses(chip, e) && (len(words) == 0 || e.matches(words)) {
					out = append(out, e)
				}
			}
		}
	}
	return out
}

func (u *SettingsView) SpaceEntries(sp core.Space, tab uiview.SpaceTab) []SettingEntry {
	var out []SettingEntry
	for _, v := range u.SpaceSettingsOf(sp).Values {
		if v.Key == core.NewWorktreesOnKey && len(u.State().Settings.RemEnvs) == 0 {
			continue
		}
		if uiview.TabOfKey(v.Key) != tab {
			continue
		}
		out = append(out, SettingEntry{
			space: sp.ID, spaceAs: sp.Name, tab: tab, Setting: v.Key, value: v.Text, says: v.Row.ValueLabel(v.Text), source: v.Source,
			Label: v.Row.Label, hint: oswords.Say(v.Row.Help), id: "setting-row:" + v.Key,
		})
	}
	if tab == uiview.SpaceTabOverview {
		for _, k := range u.SpaceSettingsOf(sp).Unknown {
			src := spacesettings.Team
			if k.Path == spacefile.Mine.Rel() {
				src = spacesettings.You
			}
			out = append(out, SettingEntry{
				space: sp.ID, spaceAs: sp.Name, tab: tab, Setting: unknownKey(k), source: src, value: "in " + path.Base(k.Path) + " only · ignored",
				Label: k.Key, hint: "in " + path.Base(k.Path) + " only: bento doesn't know it and ignores it", id: "overview-ignored:" + k.Key,
			})
		}
	}
	return out
}

func chipPasses(chip string, e SettingEntry) bool {
	switch chip {
	case "changed":
		if e.source == spacesettings.Default {
			return false
		}
		r, _ := spacesettings.Find(e.Setting)
		return !spacefile.SameValue(e.value, r.Default)
	case "team":
		return e.source == spacesettings.Team
	case "you":
		return e.source == spacesettings.You || e.source == spacesettings.ThisMac
	case "mac":
		return e.source == spacesettings.ThisMac
	}
	return true
}

func (u *SettingsView) findAppSettings(words []string, typed string) []SettingEntry {
	var out, last []SettingEntry
	for _, p := range uiview.SettingsPages {
		var entries []SettingEntry
		if b, ok := u.RowsOf(p.Page); ok {
			entries = b.Entries
		} else {
			entries = u.FixedEntries(p.Page)
		}
		var named, explained []SettingEntry
		controls := map[string]bool{}
		for _, e := range entries {
			switch {
			case !e.matches(words):
			case e.inLabel(words):
				named = append(named, e)
				controls[e.section] = controls[e.section] || !e.Heading
			default:
				explained = append(explained, e)
			}
		}
		hits := make([]SettingEntry, 0, len(named)+len(explained))
		for _, e := range named {
			if !e.Heading || !controls[e.section] {
				hits = append(hits, e)
			}
		}
		hits = append(hits, explained...)
		if p.Page != uiview.PageKeymap {
			out = append(out, hits...)
			continue
		}
		last = hits
		if len(words) == 0 {
			continue
		}
		if e, ok := shortcutsHit(words, typed); ok {
			last = append(last, e)
		}
	}
	return append(out, last...)
}

func shortcutsHit(words []string, typed string) (SettingEntry, bool) {
	n, first := 0, ""
	for _, info := range keymap.Actions {
		if !strings.Contains(strings.ToLower(info.Label), strings.Join(words, " ")) {
			continue
		}
		if n++; n == 1 {
			first = info.Label
		}
	}
	if n == 0 {
		return SettingEntry{}, false
	}
	label := "Shortcut: " + first
	if n > 1 {
		label = kit.Plural(n, "shortcut", "shortcuts") + ": " + first + "…"
	}
	return SettingEntry{page: uiview.PageKeymap, section: "keymap", id: "keymap", Label: label, then: func(s *SettingsState) {
		s.search.SetText(typed)
	}}, true
}

func (u *SettingsView) findInput(gtx layout.Context) {
	s := &u.Settings
	f := &s.Find
	u.findTab(gtx)
	filters := []event.Filter{
		key.Filter{Focus: &f.Ed, Name: key.NameDownArrow},
		key.Filter{Focus: &f.Ed, Name: key.NameUpArrow},
		key.Filter{Focus: &f.Ed, Name: key.NameReturn},
		key.Filter{Focus: &f.Ed, Name: key.NameEnter},
	}
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		if len(f.hits) == 0 {
			if e.Name == key.NameDownArrow {
				if row, ok := u.TabListStop(sidebarList); ok {
					u.FocusAtFramesEnd(row)
				}
			}
			continue
		}
		switch e.Name {
		case key.NameDownArrow:
			f.sel = f.step(1)
			f.reveal()
			u.findLive()
		case key.NameUpArrow:
			f.sel = f.step(-1)
			f.reveal()
			u.findLive()
		default:
			u.goToSetting(f.hits[f.sel])
		}
	}
	u.typeToFind(gtx)
	for {
		if _, ok := f.Ed.Update(gtx); !ok {
			break
		}
	}
	if f.clearBtn.Clicked(gtx) {
		f.clear()
		gtx.Execute(key.FocusCmd{Tag: &f.Ed})
	}
	if s.Win.chipClear.Clicked(gtx) || f.showAll.Clicked(gtx) {
		u.setFilter("")
	}
	chip := s.Win.chip
	if q := chip + "|" + strings.Join(f.words(), " "); q != f.query {
		f.query, f.sel = q, 0
		f.hits, f.landed = nil, false
		if q != "|" {
			f.hits = u.findSettings(f.words(), strings.TrimSpace(f.Ed.Text()))
			f.sel = firstNamed(f.hits, f.words())
		}
		defer f.reveal()
		f.list.Position = layout.Position{BeforeEnd: true}
		u.findLive()
	}
	for len(f.rows) < len(f.hits) {
		f.rows = append(f.rows, widget.Clickable{})
	}
	for i := range f.hits {
		c := &f.rows[i]
		clicked := c.Clicked(gtx)
		if _, pressed := u.PressedNow(gtx, c); pressed || clicked && !uiview.EndedPress(gtx, c) {
			f.sel = i
			u.goToSetting(f.hits[i])
		}
	}
}

func (f *settingsFind) HasHits() bool { return len(f.hits) > 0 }

func (f *settingsFind) step(d int) int {
	n := len(f.hits)
	return (f.sel + d + n) % n
}

func (u *SettingsView) findLive() {
	f := &u.Settings.Find
	if len(f.hits) == 0 {
		return
	}
	u.goToSetting(f.hits[f.sel])
	f.landed = false
}

func (f *settingsFind) reveal() {
	row := f.rowOf(f.sel)
	pos := &f.list.Position
	switch {
	case row <= pos.First:
		*pos = layout.Position{BeforeEnd: true, First: max(row-1, 0)}
	case pos.Count > 2 && row >= pos.First+pos.Count-1:
		*pos = layout.Position{BeforeEnd: true, First: row - pos.Count + 2}
	}
}

func (f *settingsFind) rowOf(hit int) int {
	row := 0
	for i := 0; i <= hit && i < len(f.hits); i++ {
		if i == 0 || f.hits[i].page != f.hits[i-1].page {
			row++
		}
		if i < hit {
			row++
		}
	}
	return row
}

func (u *SettingsView) goToSetting(e SettingEntry) {
	s := &u.Settings
	if e.space != "" {
		sp, ok := u.State().Space(e.space)
		if !ok {
			return
		}
		u.ShowSpacePage(sp, e.tab)
		u.ShowPaneOf(sp, e.Setting)
		s.Find.landed = true
		s.Win.Jump = uiview.SpaceJump{Pending: true, Space: e.space, Tab: e.tab, Key: e.Setting}
		return
	}
	u.GoToAppPage(e.page)
	s.Find.landed = true
	s.jump = settingsJump{pending: true, page: e.page, section: e.section, entry: e.Key()}
	if e.then != nil {
		e.then(s)
	}
}

func samePlace(a, b SettingEntry) bool {
	return a.page == b.page && a.space == b.space && a.tab == b.tab
}

func (u *SettingsView) noHit(gtx layout.Context) layout.Dimensions {
	f := &u.Settings.Find
	typed := strings.TrimSpace(f.Ed.Text())
	why := u.SetUpWhy()
	if f.ask.Clicked(gtx) && why == "" {
		u.askConciergeAbout(typed)
		return layout.Dimensions{}
	}
	const id, label = "btn:settings-no-hit-ask", "Ask the Concierge About It…"
	return layout.Inset{Left: 16, Right: 12, Top: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = 0
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(u.Area("settings:no-hits", u.NoteColour("No setting has “"+typed+"”.", theme.TextDim))),
			kit.Vspace(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if why != "" {
					return u.disabledRowButton(gtx, id, label)
				}
				return u.rowButton(gtx, &f.ask, id, label)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if why == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Top: 4}.Layout(gtx, u.Area("settings:no-hits:why", u.NoteColour(why, uiview.SbAmber())))
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if u.Settings.Win.chip == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Top: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.rowButton(gtx, &f.showAll, "btn:settings-filter-show-all", "Show All")
				})
			}),
		)
	})
}

func filterLeavesNothing(chip string) string {
	switch chip {
	case "changed":
		return "Nothing is changed from the default yet."
	case "team":
		return "Nothing is set by the team yet."
	case "you":
		return "Nothing is set for you alone yet."
	case "mac":
		return "Nothing is kept by bento yet."
	}
	return "Nothing is here."
}

func (u *SettingsView) findTop(gtx layout.Context) layout.Dimensions {
	w := &u.Settings.Win
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: navFillIn, Right: 8, Top: 12, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, u.findField),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: 4}.Layout(gtx, u.findFilter)
					}),
				)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if w.chip == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: 12, Right: 12, Bottom: 6}.Layout(gtx, u.filterChipOn)
		}),
	)
}

const findPlaceholder = "Search"

func (u *SettingsView) findFilter(gtx layout.Context) layout.Dimensions {
	w := &u.Settings.Win
	m := w.Sp.Menu("settings-filter")
	m.Width = 280
	w.funnel.Clicked(gtx)
	items := func() []menus.MenuItem {
		out := []menus.MenuItem{menuHead("settings-filter-head", "Show"),
			{Id: "settings-chip:all", Label: "All settings", Radio: true, Ticked: w.chip == "", Action: func() { u.setFilter("") }}}
		for _, c := range settingsChips {
			out = append(out, menus.MenuItem{Id: "settings-chip:" + c.id, Label: c.menu, Hint: c.where, Radio: true, Ticked: w.chip == c.id, Action: func() { u.setFilter(c.id) }})
		}
		return out
	}
	return m.LayoutLazy(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
		tip := "Show: " + filterMenuWord(w.chip)
		if m.Area.Active() {
			tip = ""
		}
		return kit.LabelledBox("settings-filter:is:"+kit.CmpOr(w.chip, "all"), func(gtx layout.Context) layout.Dimensions {
			return u.winTip(gtx, "settings-filter", tip, func(gtx layout.Context) layout.Dimensions {
				return u.IconButton(gtx, &w.funnel, "settings-filter:more", u.Icons().Filter, w.chip != "" || m.Area.Active(), 24)
			})
		})(gtx)
	}, items)
}

func (u *SettingsView) setFilter(id string) {
	u.Settings.Win.chip = id
	u.Settings.Find.query = "\x00"
}

func filterMenuWord(id string) string {
	for _, c := range settingsChips {
		if c.id == id {
			return c.menu
		}
	}
	return "All settings"
}

func (u *SettingsView) filterChipOn(gtx layout.Context) layout.Dimensions {
	w := &u.Settings.Win
	name := ""
	for _, c := range settingsChips {
		if c.id == w.chip {
			name = c.name
		}
	}
	const id = "btn:settings-filter-clear"
	gtx.Constraints.Min = image.Point{}
	return kit.LabelledBox("settings-filter-chip:"+w.chip, func(gtx layout.Context) layout.Dimensions {
		return w.chipClear.Layout(gtx, kit.LabelledBox(id, func(gtx layout.Context) layout.Dimensions {
			return layout.Background{}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					kit.ChipFace(gtx, gtx.Constraints.Min, true, w.chipClear.Hovered(), u.Held(&w.chipClear, id))
					return layout.Dimensions{Size: gtx.Constraints.Min}
				},
				func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 8, Right: 6, Top: 2, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.Text, name).Layout),
							kit.Hspace(5),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return kit.SmallIconColour(gtx, u.Icons().Close, 12, theme.TextDim)
							}),
						)
					})
				},
			)
		}))
	})(gtx)
}

func (u *SettingsView) findHits(gtx layout.Context) layout.Dimensions {
	s := &u.Settings
	f := &s.Find
	if len(f.hits) == 0 {
		if f.active() {
			return u.noHit(gtx)
		}
		return layout.Inset{Left: 16, Right: 12, Top: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = 0
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(u.Area("settings:no-hits", u.NoteColour(filterLeavesNothing(s.Win.chip), theme.TextDim))),
				kit.Vspace(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.rowButton(gtx, &f.showAll, "btn:settings-filter-show-all", "Show All")
				}),
			)
		})
	}
	type row struct {
		page uiview.SettingsPage
		hit  int
	}
	var rows []row
	for i, h := range f.hits {
		if i == 0 || !samePlace(h, f.hits[i-1]) {
			rows = append(rows, row{page: h.page, hit: -(i + 1)})
		}
		rows = append(rows, row{page: h.page, hit: i})
	}
	f.list.Axis = layout.Vertical
	return kit.LayoutList(gtx, &f.list.List, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
		r := rows[i]
		if r.hit < 0 {
			h := f.hits[-r.hit-1]
			id, name := settingsPageID(r.page), uiview.PageName(r.page)
			if h.space != "" {
				id, name = h.spaceAs+":"+uiview.SpaceTabID(h.tab), h.spaceAs+" › "+uiview.SpaceTabName(h.tab)
			}
			return layout.Inset{Left: 16, Right: 12, Top: 10, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, u.Area("settings-hits:"+id, u.Label(theme.FontUIMedium, theme.TextSizeNote, theme.TextDim, name).Layout)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if h.space != "" {
							return layout.Dimensions{}
						}
						return u.pageMark(gtx, r.page, id)
					}),
				)
			})
		}
		h := f.hits[r.hit]
		on := r.hit == f.sel
		if h.space == "" && h.value == "" {
			return u.ClickRow(gtx, &f.rows[r.hit], "settings-hit:"+h.Key(), on, theme.MenuRowHeight, func(gtx layout.Context) layout.Dimensions {
				semantic.SelectedOp(on).Add(gtx.Ops)
				return layout.Inset{Left: 24, Right: 12}.Layout(gtx, u.Label(theme.FontUI, theme.TextSize, theme.Text, h.Label).Layout)
			})
		}
		value := kitOr(h.says, h.value)
		if value == "" || value == "not set" {
			value = "Not set"
		}
		content := func(gtx layout.Context) layout.Dimensions {
			semantic.SelectedOp(on).Add(gtx.Ops)
			return layout.Inset{Left: 24, Right: 10, Top: 4, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								l := u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, h.Label)
								l.MaxLines = 2
								return l.Layout(gtx)
							}),
							kit.Hspace(6),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.SourceTag(gtx, "settings-hit-tag:"+h.Key(), h.source)
							}),
						)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, value)
						l.MaxLines = 3
						return l.Layout(gtx)
					}),
				)
			})
		}
		mgtx := gtx
		mgtx.Constraints = layout.Constraints{Min: image.Pt(gtx.Constraints.Max.X, 0), Max: image.Pt(gtx.Constraints.Max.X, gtx.Dp(400))}
		m := op.Record(gtx.Ops)
		size := content(mgtx).Size
		m.Stop()
		height := unit.Dp(float32(size.Y) / max(gtx.Metric.PxPerDp, 1))
		return u.ClickRow(gtx, &f.rows[r.hit], "settings-hit:"+h.Key(), on, max(theme.MenuRowHeight, height), content)
	})
}

func (u *SettingsView) findTab(gtx layout.Context) {
	f := &u.Settings.Find
	at, _, _ := gtx.Source.Focus()
	in := f.back != nil && u.SameChoices(f.back, at)
	if f.back != nil && !in && !gtx.Focused(&f.Ed) && !gtx.Focused(u.MenusOf().RootFocusTag()) {
		f.back = nil
	}
	if in {
		for {
			ev, ok := gtx.Event(key.Filter{Focus: at, Name: key.NameTab, Required: key.ModShift})
			if !ok {
				break
			}
			if e, ok := ev.(key.Event); ok && e.State == key.Press {
				f.back = nil
				gtx.Execute(key.FocusCmd{Tag: &f.Ed})
				break
			}
		}
	}
	if !f.landed || !f.active() || !gtx.Focused(&f.Ed) {
		return
	}
	f.order = gtx.Source.FocusOrder(f.order[:0])
	stops, ok := u.RegionStops(landedRegion, f.order, f.stops[:0])
	f.stops = stops
	if !ok || len(stops) == 0 {
		return
	}
	for {
		ev, ok := gtx.Event(key.Filter{Focus: &f.Ed, Name: key.NameTab})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			f.back = stops[0]
			gtx.Execute(key.FocusCmd{Tag: stops[0]})
		}
	}
}

func (u *SettingsView) findField(gtx layout.Context) layout.Dimensions {
	f := &u.Settings.Find
	h := gtx.Dp(28)
	gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = h, h
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	size := image.Pt(gtx.Constraints.Max.X, h)
	kit.RimFace(gtx, image.Rectangle{Max: size}, h/2, kit.RaisedFill())
	if gtx.Source.Focused(&f.Ed) {
		u.Strokes.Rrect(gtx, image.Rectangle{Max: size}, h/2, float32(gtx.Dp(1))*1.5, theme.Accent)
	}
	return layout.Inset{Left: navLabelLeft - navFillIn, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = 0
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return uiview.SmallIcon(gtx, u.Icons().Search, theme.IconInline)
				}),
				kit.Hspace(6),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					es := u.Editor(&f.Ed, findPlaceholder)
					es.Font = theme.FontUI
					es.TextSize = theme.TextSize
					es.Color = theme.Text
					es.HintColor = theme.TextFaint
					es.SelectionColor = theme.TextSelection
					return u.Area("field:settings-search", es.Layout)(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if f.Ed.Len() == 0 {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.TipWith(gtx, "settings-search-clear", "Clear Search", "Esc", kit.TipAbove, func(gtx layout.Context) layout.Dimensions {
							return u.IconButton(gtx, &f.clearBtn, "btn:settings-search-clear", u.Icons().Close, false, 18)
						})
					})
				}),
			)
		})
	})
}

func (u *SettingsView) typeToFind(gtx layout.Context) {
	f := &u.Settings.Find
	if gtx.Source.Focused(&f.Ed) || u.TypingInSettings(gtx) || u.Settings.IconPick != nil {
		return
	}
	for {
		ev, ok := gtx.Event(typeToFindFilters...)
		if !ok {
			return
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		r := typedRune(e)
		if r == 0 {
			continue
		}
		f.Ed.SetCaret(f.Ed.Len(), f.Ed.Len())
		f.Ed.Insert(string(r))
		gtx.Execute(key.FocusCmd{Tag: &f.Ed})
	}
}

var typeToFindFilters = func() []event.Filter {
	var fs []event.Filter
	for _, r := range "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789" {
		fs = append(fs, key.Filter{Name: key.Name(string(r)), Optional: key.ModShift})
	}
	return fs
}()

func typedRune(e key.Event) rune {
	rs := []rune(string(e.Name))
	if len(rs) != 1 {
		return 0
	}
	r := rs[0]
	switch {
	case r >= 'A' && r <= 'Z':
		if !e.Modifiers.Contain(key.ModShift) {
			r += 'a' - 'A'
		}
		return r
	case r >= '0' && r <= '9' && !e.Modifiers.Contain(key.ModShift):
		return r
	}
	return 0
}
