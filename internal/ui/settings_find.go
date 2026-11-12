package ui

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
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type settingsFind struct {
	ed    widget.Editor
	query string
	hits  []settingEntry
	sel   int
	rows  []widget.Clickable
	list  widget.List
}

func (f *settingsFind) words() []string {
	return strings.Fields(strings.ToLower(f.ed.Text()))
}

func (f *settingsFind) active() bool { return strings.TrimSpace(f.ed.Text()) != "" }

func (f *settingsFind) clear() bool {
	if !f.active() {
		return false
	}
	f.ed.SetText("")
	f.query, f.hits, f.sel = "|", nil, 0
	return true
}

func (e settingEntry) matches(words []string) bool {
	text := strings.ToLower(e.label + " " + e.hint + " " + e.setting + " " + e.value)
	for _, w := range words {
		if !strings.Contains(text, w) {
			return false
		}
	}
	return true
}

func (e settingEntry) inLabel(words []string) bool {
	label := strings.ToLower(e.label)
	for _, w := range words {
		if !strings.Contains(label, w) {
			return false
		}
	}
	return true
}

func (u *UI) rowsOf(p settingsPage) (*pageRows, bool) {
	b := u.newRows(p)
	switch p {
	case pageGeneral:
		u.generalRows(b)
	case pageNotifications:
		u.notificationsRows(b)
	case pageTerminal:
		u.terminalRows(b)
	case pageEditor:
		u.editorRows(b)
	case pageDiff:
		u.diffRows(b)
	case pageReview:
		u.reviewRows(b)
	case pagePulls:
		u.pullsRows(b)
	case pageWorktrees:
		u.worktreesRows(b)
	case pageSearch:
		u.searchRows(b)
	case pageConcierge:
		u.conciergeRows(b)
	case pageMCP:
		u.mcpRows(b)
	case pageGitHub:
		u.githubRows(b)
	case pagePermissions:
		u.permissionsRows(b)
	case pageSpaces:
		u.spacesRows(b)
	case pageUsage:
		u.usageRows(b)
	case pageBeta:
		u.betaRows(b)
	case pageHistory:
		u.historyRows(b)
	default:
		return nil, false
	}
	return b, true
}

func (u *UI) fixedEntries(p settingsPage) []settingEntry {
	at := func(id, label, hint string, then func(*settingsState)) settingEntry {
		return settingEntry{page: p, section: settingsPageID(p), id: id, label: label, hint: hint, then: then}
	}
	debug := func(i int) func(*settingsState) {
		return func(s *settingsState) { s.debugTab = i }
	}
	switch p {
	case pageKeymap:
		return []settingEntry{
			at("settings:preset", "Keymap preset", strings.Join(keymap.PresetNames(), ", "), nil),
			at("settings:reset-all", "Reset All to Default", "", nil),
		}
	case pageSandboxing:
		return []settingEntry{
			at("", "New spaces start with", "No sandbox, the macOS sandbox, Docker or a Private VM.", nil),
			at("", "My usual network choice", "", nil),
			at("", "Sign-in for sandboxes", "Settings › Accounts: the space's account reaches its sandbox.", nil),
			at("", "bento's image", "", nil),
			at("", "Disk", "Images, volumes and containers; Clean up.", nil),
		}
	case pageAccounts:
		return []settingEntry{
			at("btn:account-add", "Add Account", "A plan, an API key or a gateway such as OpenRouter, for Claude Code, Codex or an agent of your own.", nil),
			at("btn:account-test-all", "Test All accounts", "Get each key its way and ask the agent with it.", nil),
			at("", "Use for New Agents", "Which account new agents of each type start with.", nil),
			at("", "How the key reaches Claude Code", "Asked for when needed, or as a variable.", nil),
		}
	case pageDebug:
		return []settingEntry{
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

func settingsPageID(p settingsPage) string {
	for _, sp := range settingsPages {
		if sp.page == p {
			return sp.id
		}
	}
	return ""
}

func (u *UI) findSettings(words []string, typed string) []settingEntry {
	chip := u.settings.win.chip
	var out []settingEntry
	if chip == "" || chip == "mac" {
		out = u.findAppSettings(words, typed)
	}
	return append(out, u.findSpaceSettings(words, chip)...)
}

func (u *UI) findSpaceSettings(words []string, chip string) []settingEntry {
	var out []settingEntry
	for _, sp := range u.state.Spaces {
		for _, p := range spacePageOrder {
			for _, e := range u.spaceEntries(sp, p.tab) {
				if chipPasses(chip, e) && (len(words) == 0 || e.matches(words)) {
					out = append(out, e)
				}
			}
		}
	}
	return out
}

func (u *UI) spaceEntries(sp core.Space, tab spaceTab) []settingEntry {
	var out []settingEntry
	for _, v := range u.spaceSettingsOf(sp).Values {
		if tabOfKey(v.Key) != tab {
			continue
		}
		out = append(out, settingEntry{
			space: sp.ID, spaceAs: sp.Name, tab: tab, setting: v.Key, value: v.Text, source: v.Source,
			label: v.Row.Label, hint: v.Row.Help, id: "setting-row:" + v.Key,
		})
	}
	if tab == spaceTabOverview {
		for _, k := range u.spaceSettingsOf(sp).Unknown {
			src := spacesettings.Team
			if k.Path == spacefile.Mine.Rel() {
				src = spacesettings.You
			}
			out = append(out, settingEntry{
				space: sp.ID, spaceAs: sp.Name, tab: tab, setting: unknownKey(k), source: src, value: "in " + path.Base(k.Path) + " only · ignored",
				label: k.Key, hint: "in " + path.Base(k.Path) + " only: bento doesn't know it and ignores it", id: "overview-ignored:" + k.Key,
			})
		}
	}
	return out
}

func chipPasses(chip string, e settingEntry) bool {
	switch chip {
	case "changed":
		if e.source == spacesettings.Default {
			return false
		}
		r, _ := spacesettings.Find(e.setting)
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

func (u *UI) findAppSettings(words []string, typed string) []settingEntry {
	var out, last []settingEntry
	for _, p := range settingsPages {
		var entries []settingEntry
		if b, ok := u.rowsOf(p.page); ok {
			entries = b.entries
		} else {
			entries = u.fixedEntries(p.page)
		}
		var named, explained []settingEntry
		controls := map[string]bool{}
		for _, e := range entries {
			switch {
			case !e.matches(words):
			case e.inLabel(words):
				named = append(named, e)
				controls[e.section] = controls[e.section] || !e.heading
			default:
				explained = append(explained, e)
			}
		}
		hits := make([]settingEntry, 0, len(named)+len(explained))
		for _, e := range named {
			if !e.heading || !controls[e.section] {
				hits = append(hits, e)
			}
		}
		hits = append(hits, explained...)
		if p.page != pageKeymap {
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

func shortcutsHit(words []string, typed string) (settingEntry, bool) {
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
		return settingEntry{}, false
	}
	label := "Shortcut: " + first
	if n > 1 {
		label = plural(n, "shortcut", "shortcuts") + ": " + first + "…"
	}
	return settingEntry{page: pageKeymap, section: "keymap", id: "keymap", label: label, then: func(s *settingsState) {
		s.search.SetText(typed)
	}}, true
}

func (u *UI) findInput(gtx layout.Context) {
	s := &u.settings
	f := &s.find
	filters := []event.Filter{
		key.Filter{Focus: &f.ed, Name: key.NameDownArrow},
		key.Filter{Focus: &f.ed, Name: key.NameUpArrow},
		key.Filter{Focus: &f.ed, Name: key.NameReturn},
		key.Filter{Focus: &f.ed, Name: key.NameEnter},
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
		if _, ok := f.ed.Update(gtx); !ok {
			break
		}
	}
	chip := s.win.chip
	if q := chip + "|" + strings.Join(f.words(), " "); q != f.query {
		f.query, f.sel = q, 0
		f.hits = nil
		if q != "|" {
			f.hits = u.findSettings(f.words(), strings.TrimSpace(f.ed.Text()))
		}
		f.list.Position = layout.Position{BeforeEnd: true}
	}
	for len(f.rows) < len(f.hits) {
		f.rows = append(f.rows, widget.Clickable{})
	}
	for i := range f.hits {
		c := &f.rows[i]
		clicked := c.Clicked(gtx)
		if _, pressed := u.pressedNow(gtx, c); pressed || clicked && !endedPress(gtx, c) {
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

func (u *UI) goToSetting(e settingEntry) {
	s := &u.settings
	if e.space != "" {
		sp, ok := u.state.Space(e.space)
		if !ok {
			return
		}
		u.showSpacePage(sp, e.tab)
		s.win.jump = spaceJump{pending: true, space: e.space, tab: e.tab, key: e.setting}
		return
	}
	u.goToAppPage(e.page)
	s.jump = settingsJump{pending: true, page: e.page, section: e.section, entry: e.key()}
	if e.then != nil {
		e.then(s)
	}
}

func samePlace(a, b settingEntry) bool {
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

func (u *UI) findField(gtx layout.Context) layout.Dimensions {
	f := &u.settings.find
	border := theme.BorderLight
	if gtx.Source.Focused(&f.ed) {
		border = theme.Accent
	}
	return u.inputBox(gtx, border, theme.Bg, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return smallIcon(gtx, u.icons.search, theme.IconInline) }),
			hspace(6),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				es := u.editor(&f.ed, "Search settings, keys, values")
				es.Font = theme.FontUI
				es.TextSize = theme.TextSize
				es.Color = theme.Text
				es.HintColor = theme.TextFaint
				es.SelectionColor = theme.TextSelection
				return u.area("field:settings-search", es.Layout)(gtx)
			}),
		)
	})
}

func (u *UI) findHits(gtx layout.Context) layout.Dimensions {
	s := &u.settings
	f := &s.find
	if len(f.hits) == 0 {
		why := "No setting has “" + strings.TrimSpace(f.ed.Text()) + "” on it or under it."
		if !f.active() {
			why = "No setting is " + chipName(s.win.chip) + "."
		}
		return layout.Inset{Left: 16, Right: 12, Top: 8}.Layout(gtx, u.area("settings:no-hits", u.noteColour(why, theme.TextDim)))
	}
	type row struct {
		page settingsPage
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
	return layoutList(gtx, &f.list.List, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
		r := rows[i]
		if r.hit < 0 {
			h := f.hits[-r.hit-1]
			id, name := settingsPageID(r.page), pageName(r.page)
			if h.space != "" {
				id, name = h.spaceAs+":"+spaceTabID(h.tab), h.spaceAs+" › "+spaceTabName(h.tab)
			}
			return layout.Inset{Left: 16, Right: 12, Top: 10, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, u.area("settings-hits:"+id, u.label(theme.FontUIMedium, theme.TextSizeNote, theme.TextDim, name).Layout)),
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
			return u.clickRow(gtx, &f.rows[r.hit], "settings-hit:"+h.key(), on, theme.MenuRowHeight, func(gtx layout.Context) layout.Dimensions {
				semantic.SelectedOp(on).Add(gtx.Ops)
				return layout.Inset{Left: 24, Right: 12}.Layout(gtx, u.label(theme.FontUI, theme.TextSize, theme.Text, h.label).Layout)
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
								l := u.label(theme.FontUI, theme.TextSizeNote, theme.Text, h.label)
								l.MaxLines = 2
								return l.Layout(gtx)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								l := u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, value)
								l.MaxLines = 3
								return l.Layout(gtx)
							}),
						)
					}),
					hspace(6),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.sourceTag(gtx, "settings-hit-tag:"+h.key(), h.source)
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
		return u.clickRow(gtx, &f.rows[r.hit], "settings-hit:"+h.key(), on, max(theme.MenuRowHeight, height), content)
	})
}
