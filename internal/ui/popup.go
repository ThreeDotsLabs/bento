package ui

import (
	"image"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/localcmd"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type popupKind int

const (
	popupNone popupKind = iota
	popupSwitcher
	popupSearch
	popupNewTab
	popupUsage
	popupSubmitReview
	popupRecent
	popupBatch
	popupOutbox
	popupBatchHelp
	popupGotoFile
	popupGotoLine
	popupFindInFiles
	popupScratch
	popupNavChooser
	popupLinkPick
	popupSymbols
	popupVimHelp
	popupHistory
	popupNew
	popupNewName
	popupCPU
	popupOverviewNew
	popupInfo
)

const searchFilesInAll = 5

type searchFilter int

const (
	filterAll searchFilter = iota
	filterSpaces
	filterAgents
	filterTabs
	filterFiles
	filterActions
)

var searchTabNames = []string{"All", "Spaces", "Agents", "Tabs", "Files", "Actions"}

type popupState struct {
	kind      popupKind
	tag       int
	pickNow   bool
	origin    focusArea
	tabClicks [6]widget.Clickable
	pasteNote string
	level     levelPush
	crumb     widget.Clickable
	menuActs  []searchItem
	ranked    []searchItem
	rankedFor rankKey
	setting   settingWidgets

	entries     []switcherEntry
	top         []switcherEntry
	topSelected int
	at          *newTabPlace
	backQuery   string
	recentAll   []switcherEntry
	places      bool
	selected    int
	hovered     string
	scroll      int
	ctrlHeld    bool

	sheet  *sendSheet
	review *submitReview

	query   widget.Editor
	tab     searchFilter
	results []searchItem
	focused bool
	clicks  []widget.Clickable
	counted string
	caret   queryCaret

	gotoWT      core.ID
	gotoEntries []gotoFileEntry
	nav         *navChooser
	symQuery    string
	symDue      time.Time
	symID       int
	pick        *linkPick
	info        *infoPanel
	newf        *newFileState
	task        *taskField
}

func (u *UI) openPopup(p popupState) {
	p.origin = u.focusArea
	u.popup = p
}

func (u *UI) dismissPopup() {
	area := u.popup.origin
	u.closePopup()
	if !u.overviewOpen() {
		u.focusArea = area
	}
}

func (u *UI) openSwitcher() {
	entries := u.switcherEntries()
	u.openPopup(popupState{kind: popupSwitcher, entries: entries, selected: u.switcherStart(entries), ctrlHeld: true})
}

func (u *UI) openSearch() { u.openSearchOn(filterAll) }

func (u *UI) openSearchOn(tab searchFilter) {
	u.openPopup(popupState{kind: popupSearch, tab: tab})
	u.popup.query.SingleLine, u.popup.query.Submit = true, true
}

func (u *UI) openNewTabChooser() {
	u.lookForAgents()
	u.openPopup(popupState{kind: popupNewTab, entries: u.newTabEntries()})
}

type newTabPlace struct {
	sp   core.Space
	wt   core.Worktree
	card bool
}

func (u *UI) activePlace() newTabPlace {
	sp, _ := u.state.Space(u.state.ActiveSpaceID)
	wt, _ := u.state.ActiveWorktree()
	return newTabPlace{sp: sp, wt: wt}
}

func (u *UI) newTabAt() newTabPlace {
	if at := u.popup.at; at != nil {
		return *at
	}
	return u.activePlace()
}

func (u *UI) openTab(at newTabPlace, cmd core.NewTab) {
	if at.card {
		cmd.Background = true
		u.overview.expectTab(u, cmd.WorktreeID)
		u.sink.Push(cmd)
		return
	}
	u.sink.Push(cmd)
	u.focusArea = areaPane
}

func (u *UI) newTabEntries() []switcherEntry { return u.newTabEntriesAt(u.activePlace()) }

func (u *UI) newTabEntriesAt(at newTabPlace) []switcherEntry {
	sp := at.sp
	_, name := u.spaceAgent(sp)
	ownDetail, ownWarn := u.spaceAgentDetail(sp)
	shell := "your login shell"
	if sp.Sandbox.On() {
		shell = "your login shell, on the Mac"
	}
	entries := []switcherEntry{
		{id: "agent", label: name, detail: ownDetail, warn: ownWarn},
		u.newWorktreeEntry(sp, name),
		{id: "shell", label: "Shell", detail: shell},
	}
	if sp.Sandbox.On() {
		entries = append(entries, switcherEntry{id: "sandbox-shell", label: "Shell in this sandbox", detail: "the agent's mounts, network and secrets"})
	}
	if others := u.otherAgents(sp); len(others) > 0 {
		entries = append(entries, switcherEntry{id: "agents", label: "Agent with…", detail: agentNames(name, others) + "  ›"})
	}
	if rows := u.sandboxPickEntries(sp); len(rows) > 0 {
		entries = append(entries, switcherEntry{id: "head:sandbox", label: name + " in a different sandbox", head: true})
		entries = append(entries, rows...)
	}
	if wt := at.wt; wt.ID != "" {
		tab := u.activeTabIn(wt)
		pane, agent := u.frontAgentPane(wt)
		switch {
		case agent && !at.card:
			entries = append(entries, u.continueEntries(pane)...)
		case fileDir(tab) != "":
			dir := fileDir(tab)
			entries = append(entries,
				switcherEntry{id: "head:file", label: filepath.Base(tab.Active().Path), head: true},
				switcherEntry{id: "file-shell", label: "Shell in " + shortDir(filepath.ToSlash(dir)) + "/", detail: "the open file's folder", inFront: true},
			)
		}
	}
	return entries
}

func (u *UI) agentEntries(sp core.Space) []switcherEntry {
	_, name := u.spaceAgent(sp)
	detail, warn := u.spaceAgentDetail(sp)
	entries := []switcherEntry{{id: "agent", label: name, detail: detail, warn: warn, ticked: true}}
	for _, f := range u.otherAgents(sp) {
		detail, warn := otherAgentDetail(sp, f)
		entries = append(entries, switcherEntry{id: "agent-with:" + f.Word, label: f.Name, detail: detail, warn: warn})
	}
	return entries
}

func (p *popupState) enterAgentLevel(entries []switcherEntry) {
	p.level.start(+1)
	p.top, p.topSelected = p.entries, p.selected
	p.entries, p.selected, p.scroll = entries, min(1, len(entries)-1), 0
}

func (p *popupState) leaveAgentLevel() bool {
	if p.kind != popupNewTab || p.top == nil {
		return false
	}
	p.level.start(-1)
	p.entries, p.selected, p.scroll = p.top, p.topSelected, 0
	p.top = nil
	return true
}

func (u *UI) newTabMenu() []menuItem {
	u.lookForAgents()
	entries := u.newTabEntries()
	box := popupState{kind: popupNewTab, entries: entries}
	sp, _ := u.state.Space(u.state.ActiveSpaceID)
	wt, _ := u.state.ActiveWorktree()
	_, name := u.spaceAgent(sp)
	items := make([]menuItem, 0, len(entries))
	for i, e := range entries {
		if e.head {
			items = append(items, separator())
			continue
		}
		item := menuItem{id: "newtab:" + e.id, label: e.label, disabled: !e.pickable(), action: func() { u.newTabChoice(e.id) }}
		item.number = box.entryNumber(i)
		switch key, sandboxType := strings.CutPrefix(e.id, "sandbox-type:"); {
		case sandboxType:
			item.label, item.hint = name+" in "+e.label, e.detail
			if key == core.SandboxNone.Key() {
				item.label = name + " with no sandbox"
			}
		case e.id == "agents":
			item.label, item.action = "Agent with", nil
			item.sub = numberRows(u.agentWithItems(sp, wt, u.otherAgents(sp)))
		case e.id == "agent":
			if sp.Sandbox.On() {
				item.label = name + " in " + sp.Sandbox.Type.Name()
			}
			item.hint = u.hint(keymap.NewAgentTab)
		case e.id == "shell":
			item.hint = u.hint(keymap.NewShellTab)
		case e.id == newWorktreeRow:
			item.hint = e.detail
			if e.pickable() {
				item.action = func() { u.openTaskField(u.activePlace(), nil) }
			}
		case e.id == "file-shell":
			item.hint = "folder of " + filepath.Base(u.activeTabIn(wt).Active().Path)
		case e.id == continueRow:
			if pane, ok := u.frontAgentPane(wt); ok {
				if ag, found := u.state.AgentForPane(pane); found {
					item.hint = "a copy of " + u.agentTitle(&ag)
				}
			}
			item.line = e.line
		}
		items = append(items, item)
	}
	return append(items, separator(), menuItem{id: "newtab-start-work", label: "Start Work from a Link…", action: u.openStartAsk})
}

func (u *UI) sandboxPickEntries(sp core.Space) []switcherEntry {
	var out []switcherEntry
	any := false
	for _, t := range core.SandboxTypes {
		if t == sp.Sandbox.Type || !u.sandboxTypeOffered(t, sp.Sandbox.Type) {
			continue
		}
		can, why, _ := u.typeState(t)
		e := switcherEntry{id: "sandbox-type:" + t.Key(), label: t.Name(), detail: why, off: !can, dim: !can}
		if can {
			e.detail, any = u.sandboxPickDetail(sp, t, why), true
			if w := sandboxBetaWord(t); w != "" {
				e.detail = w + " · " + e.detail
			}
		}
		if why, planned := u.sandboxPlannedFor(sp, t); planned {
			e.detail, e.off, e.dim = why, true, true
		}
		out = append(out, e)
	}
	if !any {
		return nil
	}
	return out
}

func (u *UI) sandboxPickDetail(sp core.Space, t core.SandboxType, why string) string {
	sb := sandbox.Pick(sp.Sandbox, t, u.state.Sandboxing.UsualNetwork)
	if !sb.On() {
		return "the agent runs as you, like in any terminal"
	}
	parts := []string{}
	if p := presetLabel(sb.Preset); p != "" {
		parts = append(parts, p)
	}
	for _, w := range sandbox.NetworkWords(t) {
		if w.Mode == sb.Network {
			parts = append(parts, w.Name+" network")
		}
	}
	if len(parts) == 0 {
		return why
	}
	return strings.Join(parts, " · ")
}

func (u *UI) closePopup() {
	if sh := u.popup.sheet; sh != nil && !sh.done {
		u.keepInstruction(sh)
	}
	if r := u.popup.review; r != nil {
		u.keepReview(r)
	}
	if f := u.popup.task; f != nil {
		u.keepTaskDraft(f)
	}
	u.popup = popupState{}
	u.refocus = true
}

func (u *UI) layoutPopup(gtx layout.Context) {
	p := &u.popup
	if u.clickedOutside(gtx, popupIDs[p.kind]) {
		if p.kind == popupRecent || p.kind == popupOverviewNew || p.top != nil || p.at != nil {
			u.dismissPopup()
			return
		}
		u.escape()
		return
	}
	switch p.kind {
	case popupSwitcher:
		u.layoutSwitcher(gtx)
	case popupSearch:
		u.layoutSearch(gtx)
	case popupNewTab:
		u.layoutNewTabChooser(gtx)
	case popupBatch:
		u.layoutBatchPopup(gtx)
	case popupOutbox:
		u.layoutOutboxPopup(gtx)
	case popupBatchHelp:
		u.layoutBatchHelp(gtx)
	case popupUsage:
		u.layoutUsagePopup(gtx)
	case popupRecent:
		u.layoutRecentTabs(gtx)
	case popupSubmitReview:
		u.layoutSubmitReview(gtx)
	case popupGotoFile:
		u.layoutGotoFile(gtx)
	case popupGotoLine:
		u.layoutGotoLine(gtx)
	case popupFindInFiles:
		u.layoutFindInFiles(gtx)
	case popupScratch:
		u.layoutScratchPicker(gtx)
	case popupNavChooser:
		u.layoutNavChooser(gtx)
	case popupLinkPick:
		if c := p.pick; c == nil || (!c.fresh && !c.drawn.Equal(gtx.Now)) {
			u.closePopup()
		} else {
			c.fresh = false
		}
	case popupSymbols:
		u.layoutSymbols(gtx)
	case popupVimHelp:
		u.layoutVimHelp(gtx)
	case popupHistory:
		u.layoutHistory(gtx)
	case popupNew:
		u.layoutNewList(gtx)
	case popupNewName:
		u.layoutNewName(gtx)
	case popupCPU:
		u.layoutCPUPanel(gtx)
	case popupOverviewNew:
		u.layoutOverviewNew(gtx)
	case popupInfo:
		c := p.info
		if c != nil && c.fresh && c.seen.IsZero() {
			c.seen = gtx.Now
		}
		if c == nil || (!c.fresh && !c.drawn.Equal(gtx.Now)) || (c.fresh && gtx.Now.Sub(c.seen) > infoFresh) {
			u.closePopup()
		} else if c.fresh {
			u.wakeAt(c.seen.Add(infoFresh))
		}
	}
}

var popupIDs = map[popupKind]string{
	popupSwitcher:     "popup:switcher",
	popupSearch:       "popup:search",
	popupNewTab:       "popup:newtab",
	popupUsage:        "popup:usage",
	popupCPU:          "popup:cpu",
	popupRecent:       "popup:recent",
	popupBatch:        "popup:batch",
	popupOutbox:       "popup:outbox",
	popupBatchHelp:    "popup:batch-help",
	popupSubmitReview: "popup:submit-review",
	popupGotoFile:     "popup:gotofile",
	popupGotoLine:     "popup:gotoline",
	popupFindInFiles:  "popup:find-in-files",
	popupScratch:      "popup:scratch",
	popupNavChooser:   "popup:nav",
	popupLinkPick:     "popup:link-pick",
	popupSymbols:      "popup:symbols",
	popupVimHelp:      "popup:vim-help",
	popupHistory:      "popup:history",
	popupNew:          "popup:new",
	popupNewName:      "popup:new-name",
	popupOverviewNew:  "popup:ovnew",
	popupInfo:         "popup:info",
}

func (u *UI) clickedOutside(gtx layout.Context, id string) bool {
	if id == "" {
		return false
	}
	pressed := false
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: u.tag(id + ":scrim"), Kinds: pointer.Press})
		if !ok {
			return pressed
		}
		if e, ok := ev.(pointer.Event); ok && e.Kind == pointer.Press {
			pressed = true
		}
	}
}

func (u *UI) layoutNewTabChooser(gtx layout.Context) {
	p := &u.popup
	if p.task != nil {
		u.layoutTaskField(gtx)
		return
	}
	if !p.focused {
		p.focused = true
		gtx.Execute(key.FocusCmd{Tag: &p.tag})
	}
	u.newTabPaste(gtx, p)
	if p.crumb.Clicked(gtx) && !p.leaveAgentLevel() {
		u.backToOverviewNew()
	}
	for {
		ev, ok := p.numberedEvent(gtx, &p.tag, []key.Modifiers{0},
			key.FocusFilter{Target: &p.tag},
			key.Filter{Focus: &p.tag, Name: key.NameUpArrow},
			key.Filter{Focus: &p.tag, Name: key.NameDownArrow},
			key.Filter{Focus: &p.tag, Name: key.NameTab, Optional: key.ModShift},
			key.Filter{Focus: &p.tag, Name: key.NameReturn},
			key.Filter{Focus: &p.tag, Name: key.NameEscape},
			key.Filter{Focus: &p.tag, Name: key.NameRightArrow},
			key.Filter{Focus: &p.tag, Name: key.NameLeftArrow},
			key.Filter{Focus: &p.tag, Name: key.NameDeleteBackward},
			key.Filter{Focus: &p.tag, Name: newWorktreeLetter},
		)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		switch {
		case p.selectNumber(e, 0), p.selectLetter(e):
			if u.activateNewTabChooser() {
				return
			}
			if p.task != nil {
				u.layoutTaskField(gtx)
				return
			}
		case e.Name == key.NameEscape:
			u.escape()
			return
		case e.Name == key.NameRightArrow:
			if p.selected >= 0 && p.selected < len(p.entries) && p.entries[p.selected].id == "agents" {
				u.activateNewTabChooser()
			}
		case e.Name == key.NameLeftArrow, e.Name == key.NameDeleteBackward:
			if !p.leaveAgentLevel() && u.backToOverviewNew() {
				return
			}
		case e.Name == key.NameDownArrow, e.Name == key.NameTab && !e.Modifiers.Contain(key.ModShift):
			p.stepPickable(+1)
		case e.Name == key.NameUpArrow, e.Name == key.NameTab:
			p.stepPickable(-1)
		case e.Name == key.NameReturn:
			if u.activateNewTabChooser() {
				return
			}
			if p.task != nil {
				u.layoutTaskField(gtx)
				return
			}
		}
	}
	for i := range p.entries {
		for len(p.clicks) <= i {
			p.clicks = append(p.clicks, widget.Clickable{})
		}
		if p.clicks[i].Clicked(gtx) && p.entries[i].pickable() {
			p.selected = i
			if u.activateNewTabChooser() {
				return
			}
			if p.task != nil {
				u.layoutTaskField(gtx)
				return
			}
			break
		}
	}

	at := u.newTabAt()
	wt, sp := at.wt, at.sp
	u.overlay(gtx, layout.N, 120, 400, "popup:newtab", func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &p.tag)
		defer u.pushed(gtx, &p.level)()
		idx := make([]int, len(p.entries))
		for i := range idx {
			idx[i] = i
		}
		title, foot := "New tab", "1–9 opens · ↑↓ move · ↩ opens · Esc closes · ⌘V a link starts work on it"
		if p.top != nil {
			title, foot = "‹ New tab › Agent with", "1–9 opens · ↑↓ move · ↩ opens · ← or Esc back"
		}
		switch {
		case at.card:
			title = sp.Name + " / " + wt.DisplayName() + " ›"
			foot = "1–9 opens · ↑↓ move · ↩ opens · ⌫ back · Esc closes"
			if p.top != nil {
				title += " Agent with"
				foot = "1–9 opens · ↑↓ move · ↩ opens · ⌫ or Esc back"
			}
		case wt.ID != "":
			title += " · " + sp.Name + " / " + wt.DisplayName()
		}
		if p.pasteNote != "" {
			foot = p.pasteNote + " · " + foot
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.popupColumn(gtx, "newtab:", title, idx)
			}),
			layout.Rigid(hline(theme.BorderLight)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 12, Right: 12, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, foot)
					l.MaxLines = 2
					return u.area("newtab-foot", l.Layout)(gtx)
				})
			}),
		)
	})
}

func (p *popupState) entryNumber(index int) string {
	if p.kind != popupNewTab && p.kind != popupRecent && p.kind != popupSwitcher && p.kind != popupOverviewNew {
		return ""
	}
	n := 0
	for i, e := range p.entries {
		if !e.pickable() || p.kind == popupSwitcher && !e.tab || (p.kind == popupOverviewNew || p.kind == popupNewTab) && strings.HasPrefix(e.id, "link:") {
			continue
		}
		if p.kind == popupNewTab && e.letter != "" {
			if i == index {
				return e.letter
			}
			continue
		}
		if p.kind == popupNewTab && e.inFront {
			if i == index {
				return strconv.Itoa(contextNumber)
			}
			continue
		}
		n++
		if p.kind == popupNewTab && n == contextNumber {
			n++
		}
		if n > 9 {
			break
		}
		if i == index {
			return strconv.Itoa(n)
		}
	}
	return ""
}

const contextNumber = 7

const (
	recentNumberMods   = key.ModShortcut
	switcherNumberMods = key.ModCtrl
)

func (u *UI) openSwitcherNumber(e key.Event) bool {
	if u.popup.kind != popupSwitcher || !u.popup.selectNumber(e, switcherNumberMods) {
		return false
	}
	u.activateSwitcher()
	return true
}

func (p *popupState) numberLabel(index int) string {
	if (p.kind == popupOverviewNew || p.kind == popupNewTab) && strings.HasPrefix(p.entries[index].id, "link:") {
		return "↩"
	}
	n := p.entryNumber(index)
	if n == "" || p.kind != popupRecent && p.kind != popupOverviewNew || p.query.Text() == "" {
		return n
	}
	return keymap.Chord{Mods: recentNumberMods, Name: key.Name(n)}.String()
}

func (p *popupState) numberedEvent(gtx layout.Context, focus event.Tag, mods []key.Modifiers, filters ...event.Filter) (event.Event, bool) {
	for _, m := range mods {
		for _, name := range "123456789" {
			filters = append(filters, key.Filter{Focus: focus, Name: key.Name(string(name)), Required: m})
		}
	}
	return gtx.Event(filters...)
}

func (p *popupState) selectNumber(e key.Event, mods key.Modifiers) bool {
	if e.State != key.Press || e.Modifiers != mods || len(e.Name) != 1 || e.Name < "1" || e.Name > "9" {
		return false
	}
	for i := range p.entries {
		if p.entryNumber(i) == string(e.Name) {
			p.selected = i
			return true
		}
	}
	return false
}

func (p *popupState) stepPickable(delta int) {
	n := len(p.entries)
	for i := 1; i <= n; i++ {
		next := ((p.selected+delta*i)%n + n) % n
		if p.entries[next].pickable() {
			p.selected = next
			return
		}
	}
}

func (u *UI) activateNewTabChooser() (closed bool) {
	p := &u.popup
	choice := ""
	if p.selected >= 0 && p.selected < len(p.entries) {
		if !p.entries[p.selected].pickable() {
			return false
		}
		choice = p.entries[p.selected].id
	}
	if key, ok := strings.CutPrefix(choice, "sandbox-type:"); ok {
		if _, known := core.SandboxTypeByKey(key); !known {
			return false
		}
	}
	if choice == "agents" {
		p.enterAgentLevel(u.agentEntries(u.newTabAt().sp))
		return false
	}
	if choice == newWorktreeRow {
		u.enterTaskField(u.newTabAt(), nil)
		p.task.fromRows = true
		p.level.start(+1)
		return false
	}
	if choice == continueRow {
		if at := u.newTabAt(); at.wt.ID != "" {
			if pane, ok := u.frontAgentPane(at.wt); ok {
				u.enterContinueField(at, pane)
				if p.task != nil {
					p.task.fromRows = true
					p.level.start(+1)
				}
			}
		}
		return false
	}
	if link, ok := strings.CutPrefix(choice, "link:"); ok {
		u.closePopup()
		u.startWorkFrom(link)
		return true
	}
	at := u.newTabAt()
	u.closePopup()
	u.newTabChoiceAt(at, choice)
	return true
}

func (u *UI) newTabChoice(choice string) { u.newTabChoiceAt(u.activePlace(), choice) }

func (u *UI) newTabChoiceAt(at newTabPlace, choice string) {
	wt := at.wt
	if wt.ID == "" {
		return
	}
	if key, ok := strings.CutPrefix(choice, "sandbox-type:"); ok {
		if t, known := core.SandboxTypeByKey(key); known {
			u.openAgentTabAt(at, "", &t)
		}
		return
	}
	if word, ok := strings.CutPrefix(choice, "agent-with:"); ok {
		u.openAgentTabAt(at, word, nil)
		return
	}
	switch choice {
	case continueRow:
		if pane, ok := u.frontAgentPane(wt); ok {
			u.openContinueField(pane)
		}
	case "sandbox-shell":
		u.openTab(at, core.NewTab{WorktreeID: wt.ID, Kind: core.PaneShell, InSandbox: true})
	case "shell":
		u.openTab(at, core.NewTab{WorktreeID: wt.ID, Kind: core.PaneShell, Dir: tabDir(wt, u.activeTabIn(wt))})
	case "file-shell":
		u.openTab(at, core.NewTab{WorktreeID: wt.ID, Kind: core.PaneShell, Dir: filepath.Join(wt.Path, fileDir(u.activeTabIn(wt)))})
	default:
		u.openTab(at, core.NewTab{WorktreeID: wt.ID, Kind: core.PaneAgent})
	}
}

func (u *UI) layoutSwitcher(gtx layout.Context) {
	p := &u.popup
	if !p.focused {
		p.focused = true
		gtx.Execute(key.FocusCmd{Tag: &p.tag})
	}
	for {
		filters := []event.Filter{
			key.FocusFilter{Target: &p.tag},
			key.Filter{Focus: &p.tag, Name: key.NameTab, Optional: key.ModCtrl | key.ModShift},
			key.Filter{Focus: &p.tag, Name: key.NameUpArrow},
			key.Filter{Focus: &p.tag, Name: key.NameDownArrow},
			key.Filter{Focus: &p.tag, Name: key.NameLeftArrow},
			key.Filter{Focus: &p.tag, Name: key.NameRightArrow},
			key.Filter{Focus: &p.tag, Name: key.NameReturn},
			key.Filter{Focus: &p.tag, Name: key.NameCtrl, Optional: key.ModCtrl},
			key.Filter{Focus: &p.tag, Name: key.NameEscape},
		}
		ev, ok := p.numberedEvent(gtx, &p.tag, []key.Modifiers{switcherNumberMods}, filters...)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok {
			continue
		}
		if e.Name == key.NameEscape && e.State == key.Press {
			u.escape()
			return
		}
		if p.selectNumber(e, switcherNumberMods) {
			u.activateSwitcher()
			return
		}
		if e.Name == key.NameCtrl {
			if e.State == key.Release && p.ctrlHeld {
				u.activateSwitcher()
				return
			}
			continue
		}
		if e.State != key.Press {
			continue
		}
		switch e.Name {
		case key.NameTab, key.NameDownArrow:
			if e.Name == key.NameTab && e.Modifiers.Contain(key.ModShift) {
				p.stepSwitcher(-1)
			} else {
				p.stepSwitcher(+1)
			}
		case key.NameUpArrow:
			p.stepSwitcher(-1)
		case key.NameLeftArrow, key.NameRightArrow:
			p.selected = u.switcherAcross(p.selected)
		case key.NameReturn:
			u.activateSwitcher()
			return
		}
	}
	for i := range p.entries {
		for len(p.clicks) <= i {
			p.clicks = append(p.clicks, widget.Clickable{})
		}
		if p.clicks[i].Clicked(gtx) {
			p.selected = i
			u.activateSwitcher()
			return
		}
	}

	u.overlay(gtx, layout.N, 120, 640, "popup:switcher", func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &p.tag)
		var tools, tabs []int
		for i, e := range p.entries {
			if e.tab {
				tabs = append(tabs, i)
			} else {
				tools = append(tools, i)
			}
		}
		wt, _ := u.state.ActiveWorktree()
		sp, _ := u.state.Space(u.state.ActiveSpaceID)
		rows := max(len(tools), len(tabs))
		colHeight := gtx.Dp(30) + rows*gtx.Dp(theme.MenuRowHeight) + gtx.Dp(6)
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, colHeight)
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
					layout.Flexed(0.4, func(gtx layout.Context) layout.Dimensions {
						return u.switcherColumn(gtx, "Tool windows", tools)
					}),
					layout.Rigid(vline(theme.BorderLight)),
					layout.Flexed(0.6, func(gtx layout.Context) layout.Dimensions {
						title := "Tabs, most recent first"
						if wt.ID != "" {
							title = "Tabs of " + sp.Name + " / " + wt.DisplayName() + ", most recent first"
						}
						return u.switcherColumn(gtx, title, tabs)
					}),
				)
			}),
			layout.Rigid(hline(theme.BorderLight)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 12, Right: 12, Top: 6, Bottom: 6}.Layout(gtx,
					u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "hold ⌃ · Tab / ⇧Tab · ↑↓ move · ←→ switch column · release ⌃ or ↩ opens · Esc closes").Layout)
			}),
		)
	})
}

func (p *popupState) stepSwitcher(delta int) {
	if n := len(p.entries); n > 0 {
		p.selected = ((p.selected+delta)%n + n) % n
	}
}

func (u *UI) switcherColumn(gtx layout.Context, title string, idx []int) layout.Dimensions {
	return u.popupColumn(gtx, "switcher:", title, idx)
}

func (u *UI) popupColumn(gtx layout.Context, prefix, title string, idx []int) layout.Dimensions {
	p := &u.popup
	children := []layout.FlexChild{vspace(6)}
	if title != "" {
		children = []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 12, Right: 12, Top: 10, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				crumb, rest, cut := strings.Cut(title, " › ")
				if p.kind != popupNewTab || p.top == nil || !cut {
					return u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, title).Layout(gtx)
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.quietLink(gtx, &p.crumb, "newtab-back", crumb)
					}),
					hspace(theme.PadSmall),
					layout.Rigid(u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "› "+rest).Layout),
				)
			})
		})}
	}
	for _, i := range idx {
		e := p.entries[i]
		labelColor, detailColor := theme.Text, theme.TextDim
		if e.dim {
			labelColor = theme.TextDim
		}
		if e.warn {
			detailColor = sbAmber()
		}
		if e.head {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 12, Right: 12, Top: 8, Bottom: 2}.Layout(gtx,
					labelledBox(prefix+e.id, u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, e.label).Layout))
			}))
			continue
		}
		if e.off && e.line != "" {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.area(prefix+e.id, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 12, Right: 12, Top: theme.PadSmall + 2, Bottom: theme.PadSmall + 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return layout.Dimensions{Size: image.Pt(gtx.Dp(18), 0)}
							}),
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								line := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, e.line)
								line.MaxLines = 0
								return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
									layout.Rigid(u.label(theme.FontUI, theme.TextSize, labelColor, e.label).Layout),
									vspace(2),
									layout.Rigid(u.area("line:"+prefix+e.id, line.Layout)),
								)
							}),
						)
					})
				})(gtx)
			}))
			continue
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.clickRow(gtx, &p.clicks[i], prefix+e.id, i == p.selected, theme.MenuRowHeight, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 12, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if p.kind != popupNewTab && p.kind != popupRecent && p.kind != popupOverviewNew && !(p.kind == popupSwitcher && e.tab) {
								return layout.Dimensions{}
							}
							gtx.Constraints.Min.X = gtx.Dp(18)
							if p.kind == popupRecent || p.kind == popupOverviewNew {
								gtx.Constraints.Min.X = gtx.Dp(28)
							}
							return labelledBox("number:"+prefix+e.id, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, p.numberLabel(i)).Layout)(gtx)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if p.kind == popupNewTab && p.top != nil {
								slot := gtx.Dp(theme.IconInline)
								size := image.Pt(slot+gtx.Dp(theme.Pad), slot)
								if e.ticked {
									gtx.Constraints = layout.Exact(image.Pt(slot, slot))
									labelledBox("tick:"+prefix+e.id, func(gtx layout.Context) layout.Dimensions {
										return smallIconColour(gtx, u.icons.tick, theme.IconInline, theme.Accent)
									})(gtx)
								}
								return layout.Dimensions{Size: size}
							}
							if !e.dot && e.glyph == nil && e.strip == nil {
								return layout.Dimensions{}
							}
							return layout.Inset{Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								slot := gtx.Dp(theme.IconInline)
								gtx.Constraints = layout.Exact(image.Pt(slot, slot))
								if e.strip != nil {
									return labelledBox("icon:"+prefix+e.id, func(gtx layout.Context) layout.Dimensions {
										return e.strip(u, gtx, theme.TextDim)
									})(gtx)
								}
								if e.glyph != nil {
									return glyphWidget("icon:"+prefix+e.id, *e.glyph, slot)(gtx)
								}
								return layout.Center.Layout(gtx, labelledBox("dot:"+prefix+e.id+":"+dotLabel(e), u.dotWidget(e.status, e.noAgent)))
							})
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if e.file == "" {
								return layout.Dimensions{}
							}
							return layout.Inset{Right: theme.PadSmall}.Layout(gtx, u.fileIcon(prefix+e.id, e.file, theme.IconInline))
						}),
						layout.Rigid(markedLabel(u.label(theme.FontUI, theme.TextSize, labelColor, e.label), e.labelMarks)),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if _, _, _, ok := shellMarkGlyph(e.shell); !ok {
								return layout.Dimensions{}
							}
							return layout.Inset{Left: theme.PadSmall}.Layout(gtx, u.shellMarkWidget("recent-shell", e.id, e.shell))
						}),
						layout.Flexed(1, layout.Spacer{}.Layout),
						hspace(theme.Pad),
						layout.Rigid(markedLabel(u.label(theme.FontUI, theme.TextSizeSmall, detailColor, e.detail), e.detailMarks)),
					)
				})
			})
		}))
	}
	children = append(children, vspace(6))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func dotLabel(e switcherEntry) string {
	if e.noAgent {
		return "none"
	}
	return e.status.String()
}

func (u *UI) switcherAcross(selected int) int {
	var tools, tabs []int
	for i, e := range u.popup.entries {
		if e.tab {
			tabs = append(tabs, i)
		} else {
			tools = append(tools, i)
		}
	}
	from, to := tools, tabs
	if selected < len(u.popup.entries) && u.popup.entries[selected].tab {
		from, to = tabs, tools
	}
	if len(to) == 0 {
		return selected
	}
	row := 0
	for r, i := range from {
		if i == selected {
			row = r
		}
	}
	return to[min(row, len(to)-1)]
}

func (u *UI) activateSwitcher() {
	p := &u.popup
	if p.selected >= 0 && p.selected < len(p.entries) {
		e := p.entries[p.selected]
		switch {
		case strings.HasPrefix(e.id, "tool:"):
			u.closePopup()
			u.goToToolWindow(windowOfKey(strings.TrimPrefix(e.id, "tool:")))
			return
		case strings.HasPrefix(e.id, "tab:"):
			u.sink.Push(core.SelectTab{ID: core.ID(strings.TrimPrefix(e.id, "tab:"))})
			u.focusArea = areaPane
		}
	}
	u.closePopup()
}

func (u *UI) goToToolWindow(id toolWindowID) {
	if id == twNone {
		return
	}
	spec := &toolWindows[id]
	if u.docks.shown(id) && u.focusArea == spec.area {
		return
	}
	if spec.toggle != nil {
		spec.toggle(u)
		return
	}
	u.showToolWindow(id)
	u.focusArea, u.lastToolWindow = spec.area, id
}

func (u *UI) layoutSearch(gtx layout.Context) {
	p := &u.popup
	if !p.focused {
		p.focused = true
		gtx.Execute(key.FocusCmd{Tag: &p.query})
	}
	for {
		ev, ok := gtx.Event(
			key.Filter{Focus: &p.query, Name: key.NameUpArrow},
			key.Filter{Focus: &p.query, Name: key.NameDownArrow},
			key.Filter{Focus: &p.query, Name: key.NameTab, Optional: key.ModShift},
			key.Filter{Focus: &p.query, Name: key.NameEscape},
			key.Filter{Focus: &p.query, Name: key.NameReturn, Required: key.ModAlt},
		)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		switch e.Name {
		case key.NameEscape:
			u.escape()
			return
		case key.NameDownArrow:
			if n := len(p.results); n > 0 {
				p.selected = (p.selected + 1) % n
			}
		case key.NameUpArrow:
			if n := len(p.results); n > 0 {
				p.selected = (p.selected - 1 + n) % n
			}
		case key.NameReturn:
			if u.markSearchMisread() {
				return
			}
		case key.NameTab:
			if !e.Modifiers.Contain(key.ModShift) && u.askInAgents() {
				return
			}
			if e.Modifiers.Contain(key.ModShift) {
				p.tab = (p.tab - 1 + searchFilter(len(searchTabNames))) % searchFilter(len(searchTabNames))
			} else {
				p.tab = (p.tab + 1) % searchFilter(len(searchTabNames))
			}
			p.selected = 0
		}
	}
	changed := false
	for {
		ev, ok := p.query.Update(gtx)
		if !ok {
			break
		}
		switch ev.(type) {
		case widget.SubmitEvent:
			if u.runSearchResult() {
				return
			}
		case widget.ChangeEvent:
			p.selected, p.counted = 0, ""
			changed = true
		}
	}
	u.pickSearchTab(gtx)
	if u.settingClicks(gtx) {
		return
	}
	if p.menuActs == nil {
		p.menuActs = u.menuActions(gtx)
	}
	p.results = u.searchResults()
	if changed {
		u.searchFirstPick()
	}
	if p.selected >= len(p.results) {
		p.selected = 0
	}
	for i := range p.results {
		if p.results[i].kind == searchSetting {
			continue
		}
		if i < len(p.clicks) && p.clicks[i].Clicked(gtx) {
			p.selected = i
			if u.runSearchResult() {
				return
			}
			gtx.Execute(op.InvalidateCmd{})
			break
		}
	}
	for len(p.clicks) < len(p.results) {
		p.clicks = append(p.clicks, widget.Clickable{})
	}

	u.overlay(gtx, layout.N, 80, 760, "popup:search", func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(u.searchTabs),
			layout.Rigid(hline(theme.BorderLight)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 12, Right: 12, Top: 8, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return u.searchQuery(gtx)
				})
			}),
			layout.Rigid(hline(theme.BorderLight)),
			layout.Rigid(u.searchResultRows),
			layout.Rigid(hline(theme.BorderLight)),
			layout.Rigid(u.searchFoot),
		)
	})
}

func (u *UI) pickSearchTab(gtx layout.Context) {
	p := &u.popup
	for i := range searchTabNames {
		c := &p.tabClicks[i]
		clicked := c.Clicked(gtx)
		if _, pressed := u.pressedNow(gtx, c); (pressed || clicked && !endedPress(gtx, c)) && p.tab != searchFilter(i) {
			p.tab, p.selected = searchFilter(i), 0
		}
	}
}

func (u *UI) searchTabs(gtx layout.Context) layout.Dimensions {
	p := &u.popup
	children := make([]layout.FlexChild, 0, len(searchTabNames))
	for i, name := range searchTabNames {
		c := &p.tabClicks[i]
		active := searchFilter(i) == p.tab
		id := "search-tab:" + strings.ToLower(name)
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return c.Layout(gtx, labelled(id, func(gtx layout.Context) layout.Dimensions {
				semantic.SelectedOp(active).Add(gtx.Ops)
				colour, f := theme.TextDim, theme.FontUI
				switch {
				case active:
					colour, f = theme.Text, theme.FontUIMedium
				case c.Hovered():
					colour = theme.Text
				}
				m := op.Record(gtx.Ops)
				dims := layout.Inset{Left: 12, Right: 12, Top: 8, Bottom: 8}.Layout(gtx, u.label(f, theme.TextSize, colour, name).Layout)
				call := m.Stop()
				if u.held(c, id) {
					fillRectAt(gtx, image.Rectangle{Max: dims.Size}, theme.Pressed)
				}
				if active {
					fillRectAt(gtx, image.Rect(0, dims.Size.Y-2, dims.Size.X, dims.Size.Y), theme.Accent)
				}
				call.Add(gtx.Ops)
				return dims
			}))
		}))
	}
	return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, children...)
}

func (u *UI) searchResults() []searchItem {
	p := &u.popup
	var kinds map[searchKind]bool
	switch p.tab {
	case filterSpaces:
		kinds = map[searchKind]bool{searchSpace: true, searchWorktree: true}
	case filterAgents:
		kinds = map[searchKind]bool{searchAgent: true}
	case filterTabs:
		kinds = map[searchKind]bool{searchTab: true}
	case filterFiles:
		kinds = map[searchKind]bool{searchFile: true}
	case filterActions:
		kinds = map[searchKind]bool{searchAction: true}
	}
	if p.tab == filterAll || p.tab == filterActions {
		if rows := u.linkRows(p.query.Text()); rows != nil {
			return rows
		}
	}
	items := u.searchIndex()
	if strings.TrimSpace(p.query.Text()) != "" {
		items = append(items, p.menuActs...)
	}
	if kinds != nil {
		filtered := items[:0:0]
		for _, it := range items {
			if kinds[it.kind] {
				filtered = append(filtered, it)
			}
		}
		items = filtered
	}
	q := p.query.Text()
	if p.tab == filterActions && strings.TrimSpace(q) == "" {
		for i := range items {
			items[i].score = 1000 - i
		}
		return items
	}
	key := rankKey{query: q, tab: p.tab, rows: len(items)}
	if p.ranked == nil || p.rankedFor != key {
		p.ranked, p.rankedFor = searchRank(items, q), key
	}
	out := slices.Clone(p.ranked)
	if len(out) > 12 {
		out = out[:12]
	}
	switch p.tab {
	case filterFiles:
		out = u.searchFiles(q, 40)
	case filterAll:
		if files := u.searchFiles(q, searchFilesInAll); looksLikeAFile(q) {
			out = append(files, out...)
		} else {
			out = append(out, files...)
		}
		set := u.setItems(q)
		c := []searchItem(nil)
		if len(set) == 0 {
			c = u.searchCommand(q)
		}
		if len(set) > 0 || len(c) > 0 {
			out = slices.DeleteFunc(out, func(it searchItem) bool { return it.partial })
		}
		if len(set) > 0 {
			out = append(set, out...)
		} else if len(c) > 0 {
			if len(out) > 0 && u.thatOne(out[0], c[0]) {
				out = append(out[:1:1], append(c, out[1:]...)...)
			} else {
				out = append(c, out...)
			}
		}
		out = append(u.settingItems(q), out...)
	}
	if text := strings.TrimSpace(q); text != "" && u.conciergeSrc != nil && u.beta(core.BetaConcierge) && (p.tab == filterActions || p.tab == filterAll) {
		out = append(out, searchItem{kind: searchAsk, id: "action:ask-concierge-text", title: "Ask Concierge: “" + text + "”", detail: "types it into the chat", cmd: core.ConciergeType{Text: text}})
	}
	return out
}

type rankKey struct {
	query string
	tab   searchFilter
	rows  int
}

func (u *UI) thatOne(found, command searchItem) bool {
	switch command.id {
	case "command:problem":
		return found.whole
	case "command:" + localcmd.NewAgent, "command:" + localcmd.NewShell:
		if u.placeSaid() {
			return false
		}
	default:
		return false
	}
	switch found.kind {
	case searchAgent, searchTab, searchSpace, searchWorktree:
		return found.whole
	case searchAction:
		return found.whole && found.about != ""
	}
	return false
}

func (u *UI) placeSaid() bool {
	for _, s := range u.command.spans {
		if s.Kind == localcmd.SpanSpace || s.Kind == localcmd.SpanWorktree {
			return true
		}
	}
	return false
}

func (u *UI) searchResultRows(gtx layout.Context) layout.Dimensions {
	p := &u.popup
	if len(p.results) == 0 {
		return layout.Inset{Left: 12, Top: 10, Bottom: 10}.Layout(gtx, u.label(theme.FontUI, theme.TextSize, theme.TextDim, "no match").Layout)
	}
	var children []layout.FlexChild
	lastKind := searchKind(-1)
	for i := range p.results {
		it := p.results[i]
		if it.kind != lastKind {
			lastKind = it.kind
			if name := it.kind.String(); name != "" {
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 12, Top: 6, Bottom: 2}.Layout(gtx,
						u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, name).Layout)
				}))
			}
		}
		if it.kind == searchSetting {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.searchSettingRow(gtx, it, i == p.selected)
			}))
			continue
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.clickRow(gtx, &p.clicks[i], "search:"+it.id, i == p.selected, searchRowHeight(it), func(gtx layout.Context) layout.Dimensions {
				return u.searchRow(gtx, it, i == p.selected)
			})
		}))
		for n, line := range it.lines {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.searchCommandLine(gtx, n+1, line)
			}))
		}
	}
	children = append(children, vspace(4))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *UI) runSearchResult() bool {
	p := &u.popup
	if p.selected < 0 || p.selected >= len(p.results) {
		u.closePopup()
		return true
	}
	it := p.results[p.selected]
	if it.kind == searchSetting && it.setting != nil && it.setting.Old == it.setting.Value {
		return false
	}
	switch it.id {
	case "command:problem", "command:not-run", "command:set-list":
		return false
	case "command:agents":
		return u.askInAgents()
	case "command:count":
		p.counted, u.command = it.sentence, commandRead{}
		p.results = u.searchResults()
		u.searchFirstPick()
		return false
	}
	u.closePopup()
	switch {
	case it.kind == searchSetting:
		u.applySetting(it)
		u.focusArea = areaPane
	case it.id == "action:ask-concierge-text":
		u.askConcierge(it.cmd.(core.ConciergeType).Text)
	case len(it.steps) > 0 || len(it.runs) > 0:
		if len(it.steps) > 0 {
			u.sink.Push(core.RunTyped{Sentence: it.sentence, Steps: it.steps})
			u.focusArea = areaPane
		}
		for _, run := range it.runs {
			run()
		}
	case it.cmd != nil:
		if c, ok := it.cmd.(core.FocusAgent); ok && u.overviewOpen() {
			u.goToAgent(c.ID)
			break
		}
		u.sink.Push(it.cmd)
		u.focusArea = areaPane
	case it.action != "":
		u.pendingAction = it.action
	}
	return true
}

func (u *UI) overlay(gtx layout.Context, anchor layout.Direction, top int, width int, id string, content layout.Widget) {
	u.overlayAt(gtx, anchor, layout.Inset{Top: unitDp(top)}, width, id, content)
}

func (u *UI) overlayAt(gtx layout.Context, anchor layout.Direction, inset layout.Inset, width int, id string, content layout.Widget) {
	macro := op.Record(gtx.Ops)
	size := gtx.Constraints.Max
	stack := clip.Rect{Max: size}.Push(gtx.Ops)
	u.area(id+":scrim", func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: size} })(gtx)
	inset.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return anchor.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			w := min(gtx.Dp(unitDp(width)), gtx.Constraints.Max.X-2*gtx.Dp(theme.Pad))
			gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
			gtx.Constraints.Min.Y = 0
			return u.surface(gtx, 6, u.area(id, content))
		})
	})
	stack.Pop()
	op.Defer(gtx.Ops, macro.Stop())
}

func (u *UI) activeAgentKind(now time.Time) core.AgentKind {
	_, cfg := u.activeSpaceConfig(now)
	return core.AgentKindOf(cfg.Agent.Command)
}

func (u *UI) markSearchMisread() bool {
	p := &u.popup
	if p.selected < 0 || p.selected >= len(p.results) || (p.results[p.selected].kind != searchCommand && p.results[p.selected].kind != searchSetting) {
		return false
	}
	u.sink.Push(core.MarkMisread{Sentence: strings.TrimSpace(p.query.Text())})
	u.closePopup()
	return true
}

func (u *UI) askInAgents() bool {
	p := &u.popup
	if len(p.results) == 0 || p.results[0].ask == nil {
		return false
	}
	u.agents.ask = p.results[0].ask
	u.closePopup()
	u.showToolWindow(twAgents)
	u.focusArea = areaAgents
	return true
}
