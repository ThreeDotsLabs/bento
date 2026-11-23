package settingsview

import (
	"image"
	"path"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type settingsFind struct {
	Ed    widget.Editor
	query string
	hits  []SettingEntry
	sel   int
	rows  []widget.Clickable
	list  widget.List
}

func (f *settingsFind) words() []string {
	return strings.Fields(strings.ToLower(f.Ed.Text()))
}

func (f *settingsFind) active() bool { return strings.TrimSpace(f.Ed.Text()) != "" }

func (f *settingsFind) clear() bool {
	if !f.active() {
		return false
	}
	f.Ed.SetText("")
	f.query, f.hits, f.sel = "|", nil, 0
	return true
}

func (e SettingEntry) matches(words []string) bool {
	text := strings.ToLower(e.Label + " " + e.hint + " " + e.Setting + " " + e.value)
	for _, w := range words {
		if !strings.Contains(text, w) {
			return false
		}
	}
	return true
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
	case uiview.PageNotifications:
		u.notificationsRows(b)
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
		return SettingEntry{page: p, section: settingsPageID(p), id: id, Label: label, hint: hint, then: then}
	}
	debug := func(i int) func(*SettingsState) {
		return func(s *SettingsState) { s.DebugTab = i }
	}
	switch p {
	case uiview.PageKeymap:
		return []SettingEntry{
			at("settings:preset", "Keymap preset", strings.Join(keymap.PresetNames(), ", "), nil),
			at("settings:reset-all", "Reset All to Default", "", nil),
		}
	case uiview.PageAccounts:
		return []SettingEntry{
			at("btn:account-add", "Add Account", "A plan, an API key or a gateway such as OpenRouter, for Claude Code, Codex or an agent of your own.", nil),
			at("btn:account-test-all", "Test All accounts", "Get each key its way and ask the agent with it.", nil),
			at("", "Use for New Agents", "Which account new agents of each type start with.", nil),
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
	if chip == "" || chip == "mac" {
		out = u.findAppSettings(words, typed)
	}
	return append(out, u.findSpaceSettings(words, chip)...)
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
		if uiview.TabOfKey(v.Key) != tab {
			continue
		}
		out = append(out, SettingEntry{
			space: sp.ID, spaceAs: sp.Name, tab: tab, Setting: v.Key, value: v.Text, source: v.Source,
			Label: v.Row.Label, hint: v.Row.Help, id: "setting-row:" + v.Key,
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
		return e.source == spacesettings.You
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
		if !ok || e.State != key.Press || len(f.hits) == 0 {
			continue
		}
		switch e.Name {
		case key.NameDownArrow:
			f.sel = (f.sel + 1) % len(f.hits)
			f.reveal()
		case key.NameUpArrow:
			f.sel = (f.sel - 1 + len(f.hits)) % len(f.hits)
			f.reveal()
		default:
			u.goToSetting(f.hits[f.sel])
		}
	}
	for {
		if _, ok := f.Ed.Update(gtx); !ok {
			break
		}
	}
	chip := s.Win.chip
	if q := chip + "|" + strings.Join(f.words(), " "); q != f.query {
		f.query, f.sel = q, 0
		f.hits = nil
		if q != "|" {
			f.hits = u.findSettings(f.words(), strings.TrimSpace(f.Ed.Text()))
		}
		f.list.Position = layout.Position{BeforeEnd: true}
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
		s.Win.Jump = uiview.SpaceJump{Pending: true, Space: e.space, Tab: e.tab, Key: e.Setting}
		return
	}
	u.GoToAppPage(e.page)
	s.jump = settingsJump{pending: true, page: e.page, section: e.section, entry: e.Key()}
	if e.then != nil {
		e.then(s)
	}
}

func samePlace(a, b SettingEntry) bool {
	return a.page == b.page && a.space == b.space && a.tab == b.tab
}

func chipName(chip string) string {
	switch chip {
	case "changed":
		return "changed from bento's default in any space"
	case "team":
		return "set by a space's team"
	case "you":
		return "set for you only in any space"
	case "mac":
		return "kept on this Mac"
	}
	return "here"
}

func (u *SettingsView) findField(gtx layout.Context) layout.Dimensions {
	f := &u.Settings.Find
	border := theme.BorderLight
	if gtx.Source.Focused(&f.Ed) {
		border = theme.Accent
	}
	return u.InputBox(gtx, border, theme.Bg, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return uiview.SmallIcon(gtx, u.Icons().Search, theme.IconInline)
			}),
			kit.Hspace(6),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				es := u.Editor(&f.Ed, "Search settings, keys, values")
				es.Font = theme.FontUI
				es.TextSize = theme.TextSize
				es.Color = theme.Text
				es.HintColor = theme.TextFaint
				es.SelectionColor = theme.TextSelection
				return u.Area("field:settings-search", es.Layout)(gtx)
			}),
			layout.Rigid(u.findFilter),
		)
	})
}

func (u *SettingsView) findFilter(gtx layout.Context) layout.Dimensions {
	w := &u.Settings.Win
	m := w.Sp.Menu("settings-filter")
	m.Width = 220
	word := "All"
	for _, c := range settingsChips {
		if c.id == w.chip {
			word = c.name
		}
	}
	pick := func(id string) func() {
		return func() {
			w.chip = id
			u.Settings.Find.query = "\x00"
		}
	}
	return m.LayoutLazy(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
		return kit.LabelledBox("settings-filter:more", kit.LabelledBox("settings-filter:is:"+kit.CmpOr(w.chip, "all"), func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, word).Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return kit.SmallIconColour(gtx, u.Icons().Dropdown, 12, theme.TextDim)
					}),
				)
			})
		}))(gtx)
	}, func() []menus.MenuItem {
		items := []menus.MenuItem{menuHead("settings-filter-head", "Show"),
			{Id: "settings-chip:all", Label: "All settings", Radio: true, Ticked: w.chip == "", Action: pick("")}}
		for _, c := range settingsChips {
			items = append(items, menus.MenuItem{Id: "settings-chip:" + c.id, Label: chipMenuWords(c.id), Radio: true, Ticked: w.chip == c.id, Action: pick(c.id)})
		}
		return items
	})
}

func chipMenuWords(id string) string {
	switch id {
	case "changed":
		return "Changed from the default"
	case "team":
		return "Set by the team"
	case "you":
		return "Yours"
	case "mac":
		return "Kept on this Mac"
	}
	return id
}

func (u *SettingsView) findHits(gtx layout.Context) layout.Dimensions {
	s := &u.Settings
	f := &s.Find
	if len(f.hits) == 0 {
		why := "No setting has “" + strings.TrimSpace(f.Ed.Text()) + "” on it or under it."
		if !f.active() {
			why = "No setting is " + chipName(s.Win.chip) + "."
		}
		return layout.Inset{Left: 16, Right: 12, Top: 8}.Layout(gtx, u.Area("settings:no-hits", u.NoteColour(why, theme.TextDim)))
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
		if h.space == "" {
			return u.ClickRow(gtx, &f.rows[r.hit], "settings-hit:"+h.Key(), on, theme.MenuRowHeight, func(gtx layout.Context) layout.Dimensions {
				semantic.SelectedOp(on).Add(gtx.Ops)
				return layout.Inset{Left: 24, Right: 12}.Layout(gtx, u.Label(theme.FontUI, theme.TextSize, theme.Text, h.Label).Layout)
			})
		}
		value := h.value
		if value == "" {
			value = "not set"
		}
		content := func(gtx layout.Context) layout.Dimensions {
			semantic.SelectedOp(on).Add(gtx.Ops)
			return layout.Inset{Left: 24, Right: 10, Top: 4, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								l := u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, h.Label)
								l.MaxLines = 2
								return l.Layout(gtx)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								l := u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, value)
								l.MaxLines = 3
								return l.Layout(gtx)
							}),
						)
					}),
					kit.Hspace(6),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.SourceTag(gtx, "settings-hit-tag:"+h.Key(), h.source)
					}),
				)
			})
		}
		mgtx := gtx
		mgtx.Constraints = layout.Constraints{Max: image.Pt(gtx.Constraints.Max.X, gtx.Dp(400))}
		m := op.Record(gtx.Ops)
		size := content(mgtx).Size
		m.Stop()
		height := unit.Dp(float32(size.Y) / max(gtx.Metric.PxPerDp, 1))
		return u.ClickRow(gtx, &f.rows[r.hit], "settings-hit:"+h.Key(), on, max(theme.MenuRowHeight, height), content)
	})
}
