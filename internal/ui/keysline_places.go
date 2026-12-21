package ui

import (
	"slices"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type keyPlace string

const (
	placeSpaces        keyPlace = "spaces"
	placeAgents        keyPlace = "agents"
	placeCommit        keyPlace = "commit"
	placePulls         keyPlace = "pulls"
	placeBranch        keyPlace = "branch"
	placeFiles         keyPlace = "files"
	placeCompose       keyPlace = "compose"
	placeFind          keyPlace = "find"
	placeConcierge     keyPlace = "concierge"
	placeTerminal      keyPlace = "terminal-window"
	placeOverview      keyPlace = "overview"
	placeOver          keyPlace = "over"
	placeField         keyPlace = "field"
	placeDiffTyped     keyPlace = "pane:diff:typed"
	placeDiffMd        keyPlace = "pane:diff:rendered"
	placeShipTerminal  keyPlace = "pane:ship:terminal"
	placeBalloon       keyPlace = "balloon"
	placeListStop      keyPlace = "list-stop"
	placeControl       keyPlace = "control"
	placeWindowControl keyPlace = "window-control"
	placeLinesRows     keyPlace = "lines-rows"
)

const panePrefix = "pane:"

var panePlaces = map[core.PaneKind]keyPlace{}

func init() {
	for p := range keyPlaces {
		if kind, ok := strings.CutPrefix(string(p), panePrefix); ok && !strings.Contains(kind, ":") {
			panePlaces[core.PaneKind(kind)] = p
		}
	}
}

func panePlace(k core.PaneKind) keyPlace {
	if p, ok := panePlaces[k]; ok {
		return p
	}
	return keyPlace(panePrefix + string(k))
}

var areaPlaces = map[uiview.FocusArea]keyPlace{
	uiview.AreaSpaces:    placeSpaces,
	uiview.AreaAgents:    placeAgents,
	uiview.AreaCommit:    placeCommit,
	uiview.AreaPulls:     placePulls,
	uiview.AreaBranch:    placeBranch,
	uiview.AreaConcierge: placeConcierge,
	uiview.AreaFind:      placeFind,
	uiview.AreaFiles:     placeFiles,
	uiview.AreaCompose:   placeCompose,
	uiview.AreaOverview:  placeOverview,
	uiview.AreaTerminal:  placeTerminal,
}

type placeSpec struct {
	none      string
	title     func(u *UI) string
	entries   []lineEntry
	entriesOf func(u *UI) []lineEntry
}

func (p *placeSpec) entriesNow(u *UI) []lineEntry {
	if p.entriesOf != nil {
		return p.entriesOf(u)
	}
	entries := u.vimEntries(p.entries)
	if !slices.ContainsFunc(entries, func(e lineEntry) bool { return e.hideUnlit && !e.isLit(u) }) {
		return entries
	}
	return slices.DeleteFunc(slices.Clone(entries), func(e lineEntry) bool { return e.hideUnlit && !e.isLit(u) })
}

const (
	noneTerminal = "a terminal: every bare key is its program's, and a line of them would name keys bento never reads (Z4)"
	noneOver     = "laid over the window: it says its keys in its own foot, never in the status bar (N5)"
	noneField    = "a field of text: every bare key is the text's"
	noneButtons  = "a page of buttons and fields with no list or reading keys of its own: Tab walks it, and Tab is no button (it is under Here)"
)

var (
	entryMove     = lineEntry{id: "move", keys: []key.Name{key.NameUpArrow, key.NameDownArrow}, word: "Move", name: "Move"}
	entryOpen     = lineEntry{id: "open", keys: []key.Name{key.NameReturn}, word: "Open", name: "Open"}
	entryBack     = lineEntry{id: "back", keys: []key.Name{key.NameEscape}, word: "Back", name: "Back to the Tab", wordOf: (*UI).backToWords}
	entryPaneBack = lineEntry{id: "back", keys: []key.Name{key.NameEscape}, word: "Back", name: "Back to the Tool Window",
		wordOf:    (*UI).paneBackWords,
		lit:       func(u *UI) bool { return u.paneBackTo() != uiview.TwNone || u.paneEscNow() != "" },
		hideUnlit: true,
		press:     func(u *UI, _ layout.Context, _ key.Name) { u.Escape() }}
	entryFilter = lineEntry{id: "filter", typed: true, word: "to filter", name: "Filter the List"}
	entryTab    = lineEntry{id: "tab", keys: []key.Name{key.NameTab}, word: "Next", name: "The Window's Buttons", hereOnly: true}
	entryResize = lineEntry{id: "resize", action: keymap.ResizeMode, word: "Resize", name: "Resize…", wordOf: func(u *UI) string {
		if actionKeyWords(u.Km(), keymap.ResizeMode) == "" {
			return "Resize…"
		}
		return "Resize"
	}}
	entryNarrower = lineEntry{id: "resize-narrower", action: keymap.ResizeNarrower, word: "Narrower", name: "Resize Narrower"}
	entryWider    = lineEntry{id: "resize-wider", action: keymap.ResizeWider, word: "Wider", name: "Resize Wider"}
	entryWidth    = lineEntry{id: "resize-width", word: "Width", name: "Resize Narrower or Wider", pair: []lineEntry{entryNarrower, entryWider}}
	entryMenu     = lineEntry{id: "menu", action: keymap.ContextMenu, word: "Menu", name: "Open the Menu of the Row", lit: (*UI).menuKeyOpens, press: func(u *UI, gtx layout.Context, _ key.Name) {
		u.askContextMenu(gtx)
	}}
	entryTabMenu = named(entryMenu, "Open the Tab's Menu")
	entryOnward  = lineEntry{id: "tab-on", keys: []key.Name{key.NameTab}, word: "Next", name: "Go On Past the List"}
	entryScroll  = lineEntry{id: "scroll", keys: []key.Name{key.NameUpArrow, key.NameDownArrow}, word: "Scroll", name: "Scroll"}
	entryPage    = lineEntry{id: "page", keys: []key.Name{key.NameSpace}, word: "Page Down", name: "Page Down"}
)

func fold(lit func(u *UI) bool) lineEntry {
	return lineEntry{id: "fold", keys: []key.Name{key.NameLeftArrow, key.NameRightArrow}, word: "Fold", name: "Fold or Unfold", lit: lit}
}

func rowButton(word, name string) lineEntry {
	return lineEntry{id: "button", keys: []key.Name{key.NameRightArrow}, word: word, name: name, lit: func(u *UI) bool {
		list := u.rowList()
		return list != "" && len(u.RowButtonNames(list)) > 0
	}}
}

var (
	agentsRight = lineEntry{id: "button", keys: []key.Name{key.NameRightArrow}, word: "Into the Agent",
		name: "Into the Agent's Terminal, or Onto Its Resume",
		lit: func(u *UI) bool {
			if _, in := u.Agents.TypingGoesIn(&u.WindowView); in {
				return true
			}
			list := u.rowList()
			return list != "" && len(u.RowButtonNames(list)) > 0
		}}
	agentsTyped = lineEntry{id: "filter", typed: true, word: "to write to the agent", name: "Write to the Agent",
		vimWord: "Filter", vimName: "Filter the List",
		lit:   (*UI).typesIntoAgent,
		press: func(u *UI, _ layout.Context, _ key.Name) { u.listIntoPane() }}
	agentsFilter = lineEntry{id: "find", action: keymap.FilterAgents, word: "Filter", name: "Filter the List"}
)

func named(e lineEntry, name string) lineEntry {
	e.name = name
	return e
}

var keyPlaces = map[keyPlace]placeSpec{
	placeSpaces: {title: toolTitle(uiview.TwSpaces), entries: []lineEntry{
		entryMove, entryOpen,
		fold(func(u *UI) bool {
			rows := u.Spaces.Rows(&u.WindowView)
			i := u.spacesCursor(rows)
			return i >= 0 && (rows[i].File == nil || rows[i].File.Dir)
		}),
		rowButton("Pull Request", "Onto the Worktree's Pull Request"),
		entryFilter, entryMenu, entryResize, entryWidth, entryTab, entryBack,
	}},
	placeAgents: {title: toolTitle(uiview.TwAgents), entries: []lineEntry{
		entryMove, named(entryOpen, "Open Its Tab"),
		named(fold(func(u *UI) bool { return u.Agents.HeadOn(&u.WindowView) != "" }), "Fold or Unfold a Group"),
		agentsRight, agentsTyped, agentsFilter,
		entryMenu, entryResize, entryWidth, entryTab, entryBack,
	}},
	placeCommit: {title: toolTitle(uiview.TwCommit), entries: []lineEntry{
		entryMove, entryOpen,
		fold(func(u *UI) bool { _, folds := u.CommitRowOn(); return folds }),
		{id: "tick", action: keymap.ToggleTicked, word: "Include in Commit", name: "Include in Commit", lit: func(u *UI) bool {
			on, _ := u.CommitRowOn()
			return on && !u.state.Settings.ChangesStaged
		}},
		rowButton("Its Buttons", "Onto the Row's Tick and Its Reviewed Eye"),
		entryFilter, entryMenu, entryResize, entryWidth, entryTab, entryBack,
	}},
	placeBranch: {title: toolTitle(uiview.TwBranch), entries: []lineEntry{
		entryMove, entryOpen,
		fold(func(u *UI) bool { return u.PullsHeaderOn() }),
		{id: "filter", typed: true, word: "to search", name: "Search the Files", lit: func(u *UI) bool { return u.Br.TreeShown() }},
		rowButton("Its Button", "Onto the Row's Button: a File's or Folder's Reviewed Eye"),
		entryMenu, entryResize, entryWidth, entryTab, entryBack,
	}},
	placePulls: {title: func(u *UI) string { return u.windowTitle(uiview.TwPulls) }, entries: []lineEntry{
		entryMove, entryOpen,
		fold(func(u *UI) bool { return u.PullsHeaderOn() }),
		{id: "filter", typed: true, word: "to search", name: "Search the List", lit: func(u *UI) bool {
			return u.pullsListKeys() || u.Prs.TreeShown()
		}},
		rowButton("Its Button", "Onto the Row's Button: a File's or Folder's Reviewed Eye, the Branch's Create…"),
		entryMenu, entryResize, entryWidth, entryTab, entryBack,
	}},
	placeListStop: {title: func(u *UI) string { return toolWindows[u.line.stopWindow].title }, entries: []lineEntry{
		entryMove, entryOpen, entryOnward,
	}},
	placeControl: {title: func(*UI) string { return "" }, entries: []lineEntry{
		{id: "press", keys: []key.Name{key.NameSpace}, word: "Press", name: "Press the Control"},
		entryOnward,
		{id: "back", keys: []key.Name{key.NameEscape}, word: "Back", name: "Back to the Tab", wordOf: (*UI).backToWords, press: func(u *UI, _ layout.Context, _ key.Name) {
			u.backFromControl()
		}},
	}},
	placeLinesRows: {title: func(*UI) string { return "Changed Lines" }, entries: []lineEntry{
		{id: "move", keys: []key.Name{key.NameUpArrow, key.NameDownArrow}, word: "Move", name: "Move", press: pressLinesKey},
		{id: "open", keys: []key.Name{key.NameReturn}, word: "Open", name: "Open the Row", press: pressLinesKey},
		entryOnward,
		{id: "back", keys: []key.Name{key.NameEscape}, word: "Back", name: "Back to the Tab", wordOf: (*UI).backToWords, press: func(u *UI, _ layout.Context, _ key.Name) {
			u.backFromControl()
		}},
	}},
	placeWindowControl: {title: func(u *UI) string { return toolWindows[windowOfArea(u.focusArea)].title }, entries: []lineEntry{
		{id: "press", keys: []key.Name{key.NameSpace}, word: "Press", name: "Press the Control"},
		entryOnward,
		{id: "back", keys: []key.Name{key.NameEscape}, word: "Back to the List", name: "Back to the List", press: func(u *UI, gtx layout.Context, _ key.Name) {
			gtx.Execute(key.FocusCmd{Tag: &u.rootTag})
		}},
	}},
	placeFiles: {title: toolTitle(uiview.TwFiles), entries: []lineEntry{
		entryMove, entryOpen,
		fold(func(u *UI) bool {
			rows := u.files.rows(u)
			i := uiview.FileCursor(rows, u.FilesSelFile)
			return i >= 0 && rows[i].File != nil && rows[i].File.Dir
		}),
		entryFilter, entryMenu, entryResize, entryWidth, entryTab, entryBack,
	}},
	placeCompose: {title: toolTitle(uiview.TwCompose), entries: []lineEntry{
		entryMove,
		{id: "open", keys: []key.Name{key.NameReturn}, word: "Logs", name: "Open Its Logs"},
		fold(func(u *UI) bool {
			v := &u.compose
			at := slices.IndexFunc(v.shown, func(r composeRow) bool { return r.id == v.sel })
			return at >= 0 && v.shown[at].container == nil && v.shown[at].stack.Created()
		}),
		entryMenu, entryResize, entryWidth, entryTab, entryBack,
	}},
	placeFind: {title: toolTitle(uiview.TwFind), entries: []lineEntry{
		entryMove, entryOpen, entryResize, entryWidth, entryTab, entryBack,
	}},
	placeConcierge: {none: noneTerminal},
	placeTerminal:  {none: noneTerminal},
	placeOverview:  {none: "the Overview: it says its keys on its own line, over the board (overview:hints)"},
	placeOver:      {none: noneOver},
	placeField:     {none: noneField},
	placeBalloon:   {title: balloonLineTitle, entriesOf: (*UI).balloonLine},

	panePlace(core.PaneAgent):     {none: noneTerminal},
	panePlace(core.PaneShell):     {none: noneTerminal},
	panePlace(core.PaneTask):      {none: noneTerminal},
	panePlace(core.PaneConcierge): {none: noneTerminal},
	panePlace(core.PaneRun):       {none: noneTerminal},
	panePlace(core.PaneLogs):      {none: noneTerminal},
	panePlace(core.PaneSignIn):    {none: noneTerminal},
	placeShipTerminal:             {none: noneTerminal},
	panePlace(core.PaneEditor): {title: (*UI).paneTitle, entries: []lineEntry{
		{id: "back", keys: []key.Name{key.NameEscape}, word: "Back", name: "Back to the Tool Window", wordOf: (*UI).editorBackWords,
			lit:       func(u *UI) bool { return u.editorBackWords() != "" },
			hideUnlit: true,
			press:     func(u *UI, gtx layout.Context, _ key.Name) { u.EditorEscape(gtx) }},
	}},
	panePlace(core.PanePushed):    {none: noneButtons},
	panePlace(core.PaneSandboxes): {none: noneButtons},
	panePlace(core.PaneRemEnv):    {none: noneButtons},
	panePlace(core.PaneGitHub):    {none: noneButtons},
	panePlace(core.PaneCommit): {title: (*UI).paneTitle, entries: []lineEntry{
		entryScroll, entryPage,
		{id: "next-change", action: keymap.NextChange, word: "Next Change", name: "Next Change"},
		{id: "next-file", action: keymap.NextFile, word: "Next File", name: "Next File"},
		{id: "comment", action: keymap.CommentOnLines, word: "Comment", name: "Comment on Lines…"},
		entryTabMenu, entryTab, entryPaneBack,
	}},

	panePlace(core.PaneDiff): {title: (*UI).paneTitle, entries: []lineEntry{
		entryScroll, entryPage,
		{id: "next-change", action: keymap.NextChange, word: "Next Change", name: "Next Change"},
		{id: "comment", action: keymap.CommentOnLines, word: "Comment", name: "Comment on Lines…"},
		entryTabMenu, entryTab, entryPaneBack,
	}},
	placeDiffTyped: {title: (*UI).paneTitle, entries: []lineEntry{
		{id: "typing", says: func(u *UI) (string, string) { return "Typing", "edits " + u.diffFileHere() }, name: "Typing Edits the File", word: "edits"},
		{id: "next-change", action: keymap.NextChange, word: "Next Change", name: "Next Change"},
		{id: "comment", action: keymap.CommentOnLines, word: "Comment", name: "Comment on Lines…"},
		entryTab,
		{id: "back", keys: []key.Name{key.NameEscape}, word: "Back", name: "Back to the Tool Window", wordOf: (*UI).diffBackWords, press: func(u *UI, gtx layout.Context, _ key.Name) {
			u.pressDiffBack(gtx)
		}},
	}},
	placeDiffMd: {title: (*UI).paneTitle, entries: []lineEntry{
		entryScroll, entryPage,
		{id: "comment", action: keymap.CommentOnLines, word: "Comment", name: "Comment on Lines…"},
		entryTabMenu, entryTab, entryPaneBack,
	}},
	panePlace(core.PanePR):       {title: (*UI).paneTitle, entries: []lineEntry{entryScroll, entryPage, entryTabMenu, entryTab, entryPaneBack}},
	panePlace(core.PaneUsage):    {title: (*UI).paneTitle, entries: []lineEntry{entryScroll, entryPage, entryTabMenu, entryTab, entryPaneBack}},
	panePlace(core.PaneWhatsNew): {title: (*UI).paneTitle, entries: []lineEntry{entryScroll, entryPage, entryTabMenu, entryTab, entryPaneBack}},
	panePlace(core.PaneFeedback): {title: (*UI).paneTitle, entries: []lineEntry{entryTabMenu, entryTab, entryPaneBack}},
	panePlace(core.PanePerf):     {title: (*UI).paneTitle, entries: []lineEntry{entryScroll, entryPage, entryTabMenu, entryTab, entryPaneBack}},
	panePlace(core.PaneShip):     {title: (*UI).paneTitle, entries: []lineEntry{entryScroll, entryPage, entryTabMenu, entryTab, entryPaneBack}},
}

func (u *UI) keyPlaceNow(gtx layout.Context) keyPlace {
	switch {
	case u.Modal() != "" || u.AnyMenuOpen() || u.menuOver:
		return placeOver
	case u.balloonKeys.holds():
		return placeBalloon
	case u.OverviewOpen():
		return placeOverview
	}
	if region, ok := u.ListStop(gtx); ok {
		if id := windowOfRegion(region); id != uiview.TwNone {
			u.line.stopWindow = id
			return placeListStop
		}
	}
	if tag, _ := u.focusedField(gtx); tag != nil {
		return placeField
	}
	if t := u.LinesKeys; t != nil && gtx.Source.Focused(t) {
		return placeLinesRows
	}
	if _, ok := u.controlStop(gtx); ok {
		if u.focusArea == uiview.AreaPane {
			return placeControl
		}
		return placeWindowControl
	}
	if p, ok := areaPlaces[u.focusArea]; ok {
		return p
	}
	return u.panePlaceNow()
}

func (u *UI) panePlaceNow() keyPlace {
	tab, ok := u.state.ActiveTab()
	if !ok || len(tab.Panes) == 0 {
		return placeOver
	}
	switch tab.Kind() {
	case core.PaneEditor:
		return panePlace(core.PaneEditor)
	case core.PaneShip:
		if v, _, _, ok := u.ShipTabView(); ok && v == core.ShipViewTerminal {
			return placeShipTerminal
		}
	}
	if v, ok := u.diffHere(); ok {
		switch {
		case v.Md.Shown:
			return placeDiffMd
		case v.ReadingTyping():
			return placeDiffTyped
		case tab.Kind() == core.PaneCommit:
			return panePlace(core.PaneCommit)
		}
		return panePlace(core.PaneDiff)
	}
	return panePlace(tab.Kind())
}

func (u *UI) diffFileHere() string {
	if wt, ok := u.state.ActiveWorktree(); ok && core.SelectedFile(wt.Changes.Selected) {
		return wt.Changes.Selected
	}
	return "this file"
}

func pressLinesKey(u *UI, gtx layout.Context, k key.Name) { u.PressLinesKey(gtx, k) }
