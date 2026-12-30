package ui

import (
	"cmp"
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
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/localcmd"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/search/fuzzy"
	"github.com/ThreeDotsLabs/bento/internal/ui/codeview"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/search"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
)

const searchFilesInAll = 5

var searchTabNames = []string{"All", "Spaces", "Agents", "Tabs", "Files", "Actions"}

type popupState struct {
	recentPopup
	keysPopup
	codeview.NavPopup
	gotoPopup
	newTabPopup
	search.SearchPopup
	typedRepos   map[string]bool
	typedChanges map[core.ID]bool
	uiview.PopupList

	ctrlHeld bool

	sheet  *sendSheet
	review *shipview.SubmitReview

	pick   *linkPick
	info   *infoPanel
	fwd    *forwardsPanel
	newf   *newFileState
	budget *budgetSheet
}

type recentPopup struct {
	recentAll []uiview.SwitcherEntry
	places    bool
}

type gotoPopup struct {
	gotoWT        core.ID
	gotoEntries   []gotoFileEntry
	gotoLineWrong bool
}

type newTabPopup struct {
	pasteNote   string
	level       levelPush
	crumb       widget.Clickable
	top         []uiview.SwitcherEntry
	topSelected int
	at          *windowview.NewTabPlace
	backQuery   string
	task        *taskField
}

func (u *UI) openPopup(p popupState) {
	p.Origin = u.focusArea
	u.popup = p
}

func (u *UI) dismissPopup() {
	area := u.popup.Origin
	u.ClosePopup()
	if !u.OverviewOpen() {
		u.focusArea = area
	}
}

func (u *UI) openSwitcher() {
	entries := u.switcherEntries()
	u.openPopup(popupState{PopupList: uiview.PopupList{Kind: uiview.PopupSwitcher, Entries: entries, Selected: u.switcherStart(entries)}, ctrlHeld: true})
}

func (u *UI) openSwitcherBack() {
	u.openSwitcher()
	p := &u.popup
	for i := len(p.Entries) - 1; i >= 0; i-- {
		if p.Entries[i].Tab && p.Entries[i].Id != "tab:"+string(u.activeTabID()) {
			p.Selected = i
			return
		}
	}
}

func (u *UI) openSearch() { u.openSearchOn(search.FilterAll) }

func (u *UI) openSearchOn(tab search.SearchFilter) {
	if tab != search.FilterActions {
		u.CountUse(func(c *reportpb.Usage) { c.NavigationOpened.SearchEverywhere++ })
	}
	u.openPopup(popupState{SearchPopup: search.SearchPopup{Tab: tab}, PopupList: uiview.PopupList{Kind: uiview.PopupSearch}})
	u.popup.Query.SingleLine, u.popup.Query.Submit = true, true
}

func (u *UI) openNewTabChooser() {
	u.LookForAgents()
	u.openPopup(popupState{PopupList: uiview.PopupList{Kind: uiview.PopupNewTab, Entries: u.newTabEntries()}})
}

func (u *UI) activePlace() windowview.NewTabPlace {
	sp, _ := u.state.Space(u.state.ActiveSpaceID)
	wt, _ := u.state.ActiveWorktree()
	return windowview.NewTabPlace{Sp: sp, Wt: wt}
}

func (u *UI) newTabAt() windowview.NewTabPlace {
	if at := u.popup.at; at != nil {
		return *at
	}
	return u.activePlace()
}

func (u *UI) OpenTab(at windowview.NewTabPlace, cmd core.NewTab) {
	if at.Card {
		cmd.Background = true
		u.Overview.ExpectTab(&u.WindowView, cmd.WorktreeID)
		u.sink.Push(cmd)
		return
	}
	u.sink.Push(cmd)
	u.focusArea = uiview.AreaPane
}

func (u *UI) newTabEntries() []uiview.SwitcherEntry { return u.newTabEntriesAt(u.activePlace()) }

func (u *UI) newTabEntriesAt(at windowview.NewTabPlace) []uiview.SwitcherEntry {
	sp := at.Sp
	_, name := u.SpaceAgent(sp)
	ownDetail, ownWarn := u.SpaceAgentDetailAt(sp, at.Wt)
	shell := "your login shell"
	if sp.Sandbox.On() {
		shell = "your login shell, on the Mac"
	}
	shellLabel := "Shell"
	remEnv, onRemEnv := u.state.RemEnv(at.Wt.RemEnv)
	if onRemEnv {
		shellLabel, shell = "Shell on "+remEnv.Name, "the account's login shell"
	}
	entries := []uiview.SwitcherEntry{
		{Id: "agent", Label: name, Detail: ownDetail, Warn: ownWarn},
		u.newWorktreeEntry(sp, name),
		{Id: "shell", Label: shellLabel, Detail: shell},
	}
	if sp.Sandbox.On() || onRemEnv {
		entries = append(entries, uiview.SwitcherEntry{Id: "sandbox-shell", Label: "Shell in this sandbox", Detail: "the agent's mounts, network and secrets"})
	}
	if others := u.OtherAgents(sp); len(others) > 0 {
		entries = append(entries, uiview.SwitcherEntry{Id: "agents", Label: "Agent with…", Detail: windowview.AgentNames(name, others) + "  ›"})
	}
	if rows := u.sandboxPickEntries(sp, at.Wt); len(rows) > 0 {
		entries = append(entries, uiview.SwitcherEntry{Id: "head:sandbox", Label: name + " in a different sandbox", Head: true})
		entries = append(entries, rows...)
	}
	if wt := at.Wt; wt.ID != "" {
		tab := u.activeTabIn(wt)
		pane, agent := u.frontAgentPane(wt)
		switch {
		case agent && !at.Card:
			entries = append(entries, u.continueEntries(pane)...)
		case fileDir(tab) != "":
			dir := fileDir(tab)
			entries = append(entries,
				uiview.SwitcherEntry{Id: "head:file", Label: filepath.Base(tab.Active().Path), Head: true},
				uiview.SwitcherEntry{Id: "file-shell", Label: "Shell in " + uiview.ShortDir(filepath.ToSlash(dir)) + "/", Detail: "the open file's folder", InFront: true},
			)
		}
	}
	return entries
}

func (u *UI) agentEntries(at windowview.NewTabPlace) []uiview.SwitcherEntry {
	sp := at.Sp
	_, name := u.SpaceAgent(sp)
	detail, warn := u.SpaceAgentDetailAt(sp, at.Wt)
	entries := []uiview.SwitcherEntry{{Id: "agent", Label: name, Detail: detail, Warn: warn}}
	for _, f := range u.OtherAgents(sp) {
		detail, warn := windowview.OtherAgentDetail(u.WindowView.AgentsSpace(sp, at.Wt), f)
		entries = append(entries, uiview.SwitcherEntry{Id: "agent-with:" + f.Word, Label: f.Name, Detail: detail, Warn: warn})
	}
	return entries
}

func (p *popupState) enterAgentLevel(entries []uiview.SwitcherEntry) {
	p.level.start(+1)
	p.top, p.topSelected = p.Entries, p.Selected
	p.Entries, p.Selected = entries, min(1, len(entries)-1)
	p.Rows.Restart()
}

func (p *popupState) leaveAgentLevel() bool {
	if p.Kind != uiview.PopupNewTab || p.top == nil {
		return false
	}
	p.level.start(-1)
	p.Entries, p.Selected = p.top, p.topSelected
	p.Rows.Restart()
	p.top = nil
	return true
}

func (u *UI) newTabMenu() []menus.MenuItem {
	u.LookForAgents()
	entries := u.newTabEntries()
	box := popupState{PopupList: uiview.PopupList{Kind: uiview.PopupNewTab, Entries: entries}}
	sp, _ := u.state.Space(u.state.ActiveSpaceID)
	wt, _ := u.state.ActiveWorktree()
	_, name := u.SpaceAgent(sp)
	items := make([]menus.MenuItem, 0, len(entries))
	for i, e := range entries {
		if e.Head {
			items = append(items, menus.Separator())
			continue
		}
		item := menus.MenuItem{Id: "newtab:" + e.Id, Label: e.Label, Disabled: !e.Pickable(), Action: func() { u.newTabChoice(e.Id) }}
		item.Number = box.entryNumber(i)
		switch key, sandboxType := strings.CutPrefix(e.Id, "sandbox-type:"); {
		case sandboxType:
			item.Label, item.Hint = name+" in "+e.Label, e.Detail
			if key == core.SandboxNone.Key() {
				item.Label = name + " with no sandbox"
			}
		case e.Id == "agents":
			item.Label, item.Action = "Agent with", nil
			item.Sub = menus.NumberRows(u.AgentWithItems(sp, wt, u.OtherAgents(sp)))
		case e.Id == "agent":
			if as := u.WindowView.AgentsSpace(sp, wt); as.Sandbox.On() {
				item.Label = name + " in " + as.Sandbox.Type.Name()
			}
			item.Hint, item.Of = u.Hint(keymap.NewAgentTab), keymap.NewAgentTab
		case e.Id == "shell":
			item.Hint, item.Of = u.Hint(keymap.NewShellTab), keymap.NewShellTab
		case e.Id == newWorktreeRow:
			item.Hint = e.Detail
			if e.Pickable() {
				item.Action = func() { u.openTaskField(u.activePlace(), nil) }
			}
		case e.Id == "file-shell":
			item.Hint = "folder of " + filepath.Base(u.activeTabIn(wt).Active().Path)
		case e.Id == continueRow:
			if pane, ok := u.frontAgentPane(wt); ok {
				if ag, found := u.state.AgentForPane(pane); found {
					item.Hint = "a copy of " + u.AgentTitle(&ag)
				}
			}
			item.Line = e.Line
		}
		if len(u.state.Spaces) == 0 {
			item.Disabled, item.Line, item.Sub = true, NoSpaceWhy, nil
		}
		items = append(items, item)
	}
	return append(items, menus.Separator(),
		menus.MenuItem{Id: "newtab-start-work", Label: "Start Work from a Link…", Action: u.openStartAsk},
		menus.MenuItem{Id: "newtab-open-link", Label: "Open a Link in bento…", Hint: u.Hint(keymap.OpenLink), Of: keymap.OpenLink, Action: u.openLinkAsk})
}

func (u *UI) sandboxPickEntries(sp core.Space, wt core.Worktree) []uiview.SwitcherEntry {
	h, onRemEnv := u.state.RemEnv(wt.RemEnv)
	var out []uiview.SwitcherEntry
	any := false
	for _, t := range core.SandboxTypes {
		if t == sp.Sandbox.Type || !u.SandboxTypeOffered(t, sp.Sandbox.Type) {
			continue
		}
		can, why, _ := u.TypeState(t)
		e := uiview.SwitcherEntry{Id: "sandbox-type:" + t.Key(), Label: t.Name(), Detail: why, Off: !can, Dim: !can}
		if can {
			e.Detail, any = u.sandboxPickDetail(sp, t, why), true
			if w := sandboxBetaWord(t); w != "" {
				e.Detail = w + " · " + e.Detail
			}
		}
		if why, gap := u.SandboxGapFor(sp, t); gap {
			e.Detail, e.Off, e.Dim = why, true, true
		}
		if onRemEnv && t != core.SandboxDocker {
			e.Detail, e.Off, e.Dim = core.RemEnvSandboxWhy(h), true, true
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
	if p := uiview.PresetLabel(sb.Preset); p != "" {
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

func (u *UI) ClosePopup() {
	if sh := u.popup.sheet; sh != nil && !sh.done {
		u.keepInstruction(sh)
	}
	if r := u.popup.review; r != nil {
		u.KeepReview(r)
	}
	if f := u.popup.task; f != nil {
		if !f.started && f.cont == nil {
			u.CountUse(func(c *reportpb.Usage) { c.Worktrees.NewWorktreeSheetLeft++ })
		}
		u.firstSheetLeft(f)
		u.keepTaskDraft(f)
	}
	if q := u.popup.Unread; q != "" {
		u.sink.Push(core.NoteSentence{Sentence: q, What: core.SentenceNoRow})
	}
	u.popup = popupState{}
	u.askRefocus()
}

func (u *UI) layoutPopup(gtx layout.Context) {
	p := &u.popup
	if u.clickedOutside(gtx, uiview.PopupIDs[p.Kind]) {
		if p.Kind == uiview.PopupRecent || p.Kind == uiview.PopupKeys || p.Kind == uiview.PopupOverviewNew || p.top != nil || p.at != nil {
			u.dismissPopup()
			return
		}
		u.Escape()
		return
	}
	switch p.Kind {
	case uiview.PopupSwitcher:
		u.layoutSwitcher(gtx)
	case uiview.PopupSearch:
		u.layoutSearch(gtx)
	case uiview.PopupNewTab:
		u.layoutNewTabChooser(gtx)
	case uiview.PopupBatch:
		u.layoutBatchPopup(gtx)
	case uiview.PopupOutbox:
		u.LayoutOutboxPopup(gtx)
	case uiview.PopupBatchHelp:
		u.layoutBatchHelp(gtx)
	case uiview.PopupUsage:
		u.LayoutUsagePopup(gtx)
	case uiview.PopupRecent:
		u.layoutRecentTabs(gtx)
	case uiview.PopupKeys:
		u.layoutKeysList(gtx)
	case uiview.PopupSubmitReview:
		u.LayoutSubmitReview(gtx)
	case uiview.PopupGotoFile:
		u.layoutGotoFile(gtx)
	case uiview.PopupGotoLine:
		u.layoutGotoLine(gtx)
	case uiview.PopupFindInFiles:
		u.LayoutFindInFiles(gtx)
	case uiview.PopupScratch:
		u.layoutScratchPicker(gtx)
	case uiview.PopupNavChooser:
		u.LayoutNavChooser(gtx)
	case uiview.PopupLinkPick:
		if c := p.pick; c == nil || (!c.fresh && !c.drawn.Equal(gtx.Now)) {
			u.ClosePopup()
		} else {
			c.fresh = false
		}
	case uiview.PopupSymbols:
		u.LayoutSymbols(gtx)
	case uiview.PopupVimHelp:
		u.LayoutVimHelp(gtx)
	case uiview.PopupHistory:
		u.layoutHistory(gtx)
	case uiview.PopupNew:
		u.layoutNewList(gtx)
	case uiview.PopupNewName:
		u.layoutNewName(gtx)
	case uiview.PopupCPU:
		u.LayoutCPUPanel(gtx)
	case uiview.PopupOverviewNew:
		u.layoutOverviewNew(gtx)
	case uiview.PopupBudget:
		u.layoutBudgetSheet(gtx)
	case uiview.PopupForwards:
		c := p.fwd
		if c != nil && c.fresh && c.seen.IsZero() {
			c.seen = gtx.Now
		}
		if c == nil || (!c.fresh && !c.drawn.Equal(gtx.Now)) || (c.fresh && gtx.Now.Sub(c.seen) > infoFresh) {
			u.ClosePopup()
		} else if c.fresh {
			u.WakeAt(c.seen.Add(infoFresh))
		}
	case uiview.PopupInfo:
		c := p.info
		if c != nil && c.fresh && c.seen.IsZero() {
			c.seen = gtx.Now
		}
		if c == nil || (!c.fresh && !c.drawn.Equal(gtx.Now)) || (c.fresh && gtx.Now.Sub(c.seen) > infoFresh) {
			u.ClosePopup()
		} else if c.fresh {
			u.WakeAt(c.seen.Add(infoFresh))
		}
	}
}

func (u *UI) clickedOutside(gtx layout.Context, id string) bool {
	if id == "" {
		return false
	}
	pressed := false
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: u.Tag(id + ":scrim"), Kinds: pointer.Press})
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
	if !p.Focused {
		p.Focused = true
		gtx.Execute(key.FocusCmd{Tag: &p.Tag})
	}
	u.newTabPaste(gtx, p)
	if p.crumb.Clicked(gtx) && !p.leaveAgentLevel() {
		u.backToOverviewNew()
	}
	for {
		ev, ok := p.numberedEvent(gtx, &p.Tag, []key.Modifiers{0},
			key.FocusFilter{Target: &p.Tag},
			key.Filter{Focus: &p.Tag, Name: key.NameUpArrow},
			key.Filter{Focus: &p.Tag, Name: key.NameDownArrow},
			key.Filter{Focus: &p.Tag, Name: key.NameTab, Optional: key.ModShift},
			key.Filter{Focus: &p.Tag, Name: key.NameReturn},
			key.Filter{Focus: &p.Tag, Name: key.NameEscape},
			key.Filter{Focus: &p.Tag, Name: key.NameRightArrow},
			key.Filter{Focus: &p.Tag, Name: key.NameLeftArrow},
			key.Filter{Focus: &p.Tag, Name: key.NameDeleteBackward},
			key.Filter{Focus: &p.Tag, Name: newWorktreeLetter},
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
			u.Escape()
			return
		case e.Name == key.NameRightArrow:
			if p.Selected >= 0 && p.Selected < len(p.Entries) && p.Entries[p.Selected].Id == "agents" {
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
	for i := range p.Entries {
		for len(p.Clicks) <= i {
			p.Clicks = append(p.Clicks, widget.Clickable{})
		}
		if p.Clicks[i].Clicked(gtx) && p.Entries[i].Pickable() {
			p.Selected = i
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
	wt, sp := at.Wt, at.Sp
	digits := kit.FootKey{ID: "digits", Keys: "1–9", Word: "Open"}
	title, foot := "New tab", []kit.FootKey{digits, {ID: "paste", Keys: keymap.Spell("⌘V"), Word: "Start Work on a Link"}}
	if p.top != nil {
		title, foot = "‹ New tab › Agent with", []kit.FootKey{digits, {ID: "back", Keys: keymap.Spell("←"), Word: "Back"}}
	}
	switch {
	case at.Card:
		title = sp.Name + " / " + wt.DisplayName() + " ›"
		foot = []kit.FootKey{digits, {ID: "back", Keys: keymap.Spell("⌫"), Word: "Back"}}
		if p.top != nil {
			title += " Agent with"
		}
	case wt.ID != "":
		title += " · " + sp.Name + " / " + wt.DisplayName()
	}
	if p.pasteNote != "" {
		foot = append([]kit.FootKey{kit.FootSays(p.pasteNote)}, foot...)
	}
	u.ListPopup(gtx, kit.ListPopup{
		ID:    "popup:newtab",
		Tag:   &p.Tag,
		Width: 400,
		Above: func(gtx layout.Context) layout.Dimensions { return u.newTabTitle(gtx, title) },
		Rows: func(gtx layout.Context) layout.Dimensions {
			defer u.pushed(gtx, &p.level)()
			return u.entryRows(gtx, "newtab:")
		},
		Foot: u.Area("newtab-foot", func(gtx layout.Context) layout.Dimensions { return u.ListFoot(gtx, "new-tab", foot) }),
	})
}

func (u *UI) newTabTitle(gtx layout.Context, title string) layout.Dimensions {
	p := &u.popup
	return u.ListTitle(gtx, func(gtx layout.Context) layout.Dimensions {
		words := func(ink kit.Colour, s string) layout.FlexChild {
			l := u.ListTitleWords(s)
			l.Color = ink
			return layout.Rigid(l.Layout)
		}
		crumb, rest, cut := strings.Cut(title, " › ")
		if p.top == nil || !cut {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, words(theme.TextDim, title))
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.QuietLink(gtx, &p.crumb, "newtab-back", crumb)
			}),
			kit.Hspace(theme.PadSmall),
			words(theme.TextDim, "› "+rest),
		)
	})
}

func (u *UI) entryRows(gtx layout.Context, prefix string) layout.Dimensions {
	p := &u.popup
	first := 0
	for first < len(p.Entries) && !p.Entries[first].Pickable() {
		first++
	}
	entries := p.Entries
	return u.ListRows(gtx, &p.Rows, len(entries), p.Selected, first, func(gtx layout.Context, i int) layout.Dimensions {
		if p.Kind == uiview.PopupNone || i >= len(p.Entries) {
			return layout.Dimensions{}
		}
		return u.entryRow(gtx, prefix, i)
	})
}

func (p *popupState) entryNumber(index int) string {
	if p.Kind != uiview.PopupNewTab && p.Kind != uiview.PopupRecent && p.Kind != uiview.PopupSwitcher && p.Kind != uiview.PopupOverviewNew {
		return ""
	}
	n := 0
	for i, e := range p.Entries {
		if !e.Pickable() || p.Kind == uiview.PopupSwitcher && !e.Tab || (p.Kind == uiview.PopupOverviewNew || p.Kind == uiview.PopupNewTab) && strings.HasPrefix(e.Id, "link:") {
			continue
		}
		if p.Kind == uiview.PopupNewTab && e.Letter != "" {
			if i == index {
				return e.Letter
			}
			continue
		}
		if p.Kind == uiview.PopupNewTab && e.InFront {
			if i == index {
				return strconv.Itoa(contextNumber)
			}
			continue
		}
		n++
		if p.Kind == uiview.PopupNewTab && n == contextNumber {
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

func (u *UI) openSwitcherNumber(e key.Event) bool {
	if u.popup.Kind != uiview.PopupSwitcher || !u.popup.selectNumber(e, uiview.SwitcherNumberMods) {
		return false
	}
	u.activateSwitcher()
	return true
}

func (p *popupState) numberLabel(index int) string {
	if (p.Kind == uiview.PopupOverviewNew || p.Kind == uiview.PopupNewTab) && strings.HasPrefix(p.Entries[index].Id, "link:") {
		return keymap.Spell("↩")
	}
	n := p.entryNumber(index)
	if n == "" || p.Kind != uiview.PopupRecent && p.Kind != uiview.PopupOverviewNew || p.Query.Text() == "" {
		return n
	}
	return keymap.Chord{Mods: uiview.RecentNumberMods(), Name: key.Name(n)}.String()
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
	for i := range p.Entries {
		if p.entryNumber(i) == string(e.Name) {
			p.Selected = i
			return true
		}
	}
	return false
}

func (p *popupState) stepPickable(delta int) {
	n := len(p.Entries)
	for i := 1; i <= n; i++ {
		next := ((p.Selected+delta*i)%n + n) % n
		if p.Entries[next].Pickable() {
			p.Selected = next
			return
		}
	}
}

func (u *UI) activateNewTabChooser() (closed bool) {
	p := &u.popup
	choice := ""
	if p.Selected >= 0 && p.Selected < len(p.Entries) {
		if !p.Entries[p.Selected].Pickable() {
			return false
		}
		choice = p.Entries[p.Selected].Id
	}
	if key, ok := strings.CutPrefix(choice, "sandbox-type:"); ok {
		if _, known := core.SandboxTypeByKey(key); !known {
			return false
		}
	}
	if choice == "agents" {
		p.enterAgentLevel(u.agentEntries(u.newTabAt()))
		return false
	}
	if choice == newWorktreeRow {
		u.enterTaskField(u.newTabAt(), nil)
		p.task.fromRows = true
		u.fillStartBack(p.task, u.newTabAt().Sp)
		p.level.start(+1)
		return false
	}
	if choice == continueRow {
		if at := u.newTabAt(); at.Wt.ID != "" {
			if pane, ok := u.frontAgentPane(at.Wt); ok {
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
		u.ClosePopup()
		u.StartWorkFrom(link)
		return true
	}
	at := u.newTabAt()
	u.ClosePopup()
	u.newTabChoiceAt(at, choice)
	return true
}

func (u *UI) newTabChoice(choice string) { u.newTabChoiceAt(u.activePlace(), choice) }

func (u *UI) newTabChoiceAt(at windowview.NewTabPlace, choice string) {
	wt := at.Wt
	if wt.ID == "" {
		return
	}
	if key, ok := strings.CutPrefix(choice, "sandbox-type:"); ok {
		if t, known := core.SandboxTypeByKey(key); known {
			u.OpenAgentTabAt(at, "", &t)
		}
		return
	}
	if word, ok := strings.CutPrefix(choice, "agent-with:"); ok {
		u.OpenAgentTabAt(at, word, nil)
		return
	}
	switch choice {
	case continueRow:
		if pane, ok := u.frontAgentPane(wt); ok {
			u.openContinueField(pane)
		}
	case "sandbox-shell":
		u.OpenTab(at, core.NewTab{WorktreeID: wt.ID, Kind: core.PaneShell, InSandbox: true})
	case "shell":
		u.OpenTab(at, core.NewTab{WorktreeID: wt.ID, Kind: core.PaneShell, Dir: tabDir(wt, u.activeTabIn(wt))})
	case "file-shell":
		u.OpenTab(at, core.NewTab{WorktreeID: wt.ID, Kind: core.PaneShell, Dir: filepath.Join(wt.Path, fileDir(u.activeTabIn(wt)))})
	default:
		u.OpenTab(at, core.NewTab{WorktreeID: wt.ID, Kind: core.PaneAgent})
	}
}

func (u *UI) layoutSwitcher(gtx layout.Context) {
	p := &u.popup
	if !p.Focused {
		p.Focused = true
		gtx.Execute(key.FocusCmd{Tag: &p.Tag})
	}
	for {
		filters := []event.Filter{
			key.FocusFilter{Target: &p.Tag},
			key.Filter{Focus: &p.Tag, Name: key.NameTab, Optional: key.ModCtrl | key.ModShift},
			key.Filter{Focus: &p.Tag, Name: key.NameUpArrow},
			key.Filter{Focus: &p.Tag, Name: key.NameDownArrow},
			key.Filter{Focus: &p.Tag, Name: key.NameLeftArrow},
			key.Filter{Focus: &p.Tag, Name: key.NameRightArrow},
			key.Filter{Focus: &p.Tag, Name: key.NameReturn},
			key.Filter{Focus: &p.Tag, Name: key.NameCtrl, Optional: key.ModCtrl},
			key.Filter{Focus: &p.Tag, Name: key.NameEscape},
		}
		ev, ok := p.numberedEvent(gtx, &p.Tag, []key.Modifiers{uiview.SwitcherNumberMods}, filters...)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok {
			continue
		}
		if e.Name == key.NameEscape && e.State == key.Press {
			u.Escape()
			return
		}
		if p.selectNumber(e, uiview.SwitcherNumberMods) {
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
			p.Selected = u.switcherAcross(p.Selected)
		case key.NameReturn:
			u.activateSwitcher()
			return
		}
	}
	for i := range p.Entries {
		for len(p.Clicks) <= i {
			p.Clicks = append(p.Clicks, widget.Clickable{})
		}
		if p.Clicks[i].Clicked(gtx) {
			p.Selected = i
			u.activateSwitcher()
			return
		}
	}

	u.Overlay(gtx, layout.N, 120, 640, "popup:switcher", func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &p.Tag)
		var tools, tabs []int
		for i, e := range p.Entries {
			if e.Tab {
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
					layout.Rigid(uiview.Vline(theme.BorderLight)),
					layout.Flexed(0.6, func(gtx layout.Context) layout.Dimensions {
						title := "Tabs, most recent first"
						if wt.ID != "" {
							title = "Tabs of " + sp.Name + " / " + wt.DisplayName() + ", most recent first"
						}
						return u.switcherColumn(gtx, title, tabs)
					}),
				)
			}),
			layout.Rigid(kit.Hline(theme.BorderLight)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 12, Right: 12, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.FootKeysOf(gtx, "switcher", []kit.FootKey{
						{ID: "columns", Keys: keymap.Spell("←→"), Word: "Switch Column"},
						{ID: "release", Keys: keymap.Spell("⌃"), Word: "Release to Open"},
					})
				})
			}),
		)
	})
}

func (p *popupState) stepSwitcher(delta int) {
	if n := len(p.Entries); n > 0 {
		p.Selected = ((p.Selected+delta)%n + n) % n
	}
}

func (u *UI) switcherColumn(gtx layout.Context, title string, idx []int) layout.Dimensions {
	return u.PopupColumn(gtx, "switcher:", title, idx)
}

func (u *UI) PopupColumn(gtx layout.Context, prefix, title string, idx []int) layout.Dimensions {
	children := []layout.FlexChild{kit.Vspace(6)}
	if title != "" {
		children = []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.ListHead(gtx, prefix+"title", title)
		})}
	}
	for _, i := range idx {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.entryRow(gtx, prefix, i) }))
	}
	children = append(children, kit.Vspace(6))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *UI) entryRow(gtx layout.Context, prefix string, i int) layout.Dimensions {
	p := &u.popup
	e := p.Entries[i]
	if e.Head {
		return u.ListHead(gtx, prefix+e.Id, e.Label)
	}
	look := popupRowLook{off: e.Off}
	if p.Kind == uiview.PopupNewTab || p.Kind == uiview.PopupRecent || p.Kind == uiview.PopupOverviewNew || p.Kind == uiview.PopupSwitcher && e.Tab {
		look.keyWidth, look.key = popupKeyColumn, p.numberLabel(i)
		if p.Kind == uiview.PopupRecent || p.Kind == uiview.PopupOverviewNew {
			look.keyWidth = search.SearchKeyColumn
		}
	}
	if e.Off && e.Line != "" {
		return u.Area(prefix+e.Id, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: kit.ListSide + look.keyWidth, Right: kit.ListSide, Top: theme.PadSmall + 2, Bottom: theme.PadSmall + 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				line := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, e.Line)
				line.MaxLines, line.LineHeightScale = 0, theme.Leading
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(u.Label(theme.FontUI, theme.TextSize, theme.TextDim, e.Label).Layout),
					kit.Vspace(2),
					layout.Rigid(u.Area("line:"+prefix+e.Id, line.Layout)),
				)
			})
		})(gtx)
	}
	look.spaceColumn = p.Kind == uiview.PopupRecent
	return u.popupRow(gtx, &p.Clicks[i], prefix+e.Id, i == p.Selected, look, e)
}

const popupKeyColumn unit.Dp = 18

func dotLabel(e uiview.SwitcherEntry) string {
	if e.NoAgent {
		return "none"
	}
	return e.Status.String()
}

func (u *UI) switcherAcross(selected int) int {
	var tools, tabs []int
	for i, e := range u.popup.Entries {
		if e.Tab {
			tabs = append(tabs, i)
		} else {
			tools = append(tools, i)
		}
	}
	from, to := tools, tabs
	if selected < len(u.popup.Entries) && u.popup.Entries[selected].Tab {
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
	if p.Selected >= 0 && p.Selected < len(p.Entries) {
		e := p.Entries[p.Selected]
		switch {
		case strings.HasPrefix(e.Id, "tool:"):
			u.ClosePopup()
			u.goToToolWindow(windowOfKey(strings.TrimPrefix(e.Id, "tool:")))
			return
		case strings.HasPrefix(e.Id, "tab:"):
			u.sink.Push(core.SelectTab{ID: core.ID(strings.TrimPrefix(e.Id, "tab:"))})
			u.focusArea = uiview.AreaPane
		}
	}
	u.ClosePopup()
}

func (u *UI) goToToolWindow(id uiview.ToolWindowID) {
	if id == uiview.TwNone {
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
	u.ShowToolWindow(id)
	u.focusArea, u.lastToolWindow = spec.area, id
}

func (u *UI) layoutSearch(gtx layout.Context) {
	p := &u.popup
	if !p.Focused {
		p.Focused = true
		gtx.Execute(key.FocusCmd{Tag: &p.Query})
	}
	if p.PickNow {
		p.PickNow = false
		if u.runSearchResult() {
			return
		}
	}
	for {
		ev, ok := gtx.Event(codeview.DigitFilters(&p.Query,
			key.Filter{Focus: &p.Query, Name: key.NameUpArrow},
			key.Filter{Focus: &p.Query, Name: key.NameDownArrow},
			key.Filter{Focus: &p.Query, Name: key.NameTab, Optional: key.ModShift},
			key.Filter{Focus: &p.Query, Name: key.NameEscape},
			key.Filter{Focus: &p.Query, Name: key.NameReturn, Required: key.ModAlt},
		)...)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		if i := p.digitRow(uiview.FieldDigit(e, p.Query.Text())); i >= 0 {
			p.Selected = i
			if u.runSearchResult() {
				return
			}
			continue
		}
		switch e.Name {
		case key.NameEscape:
			u.Escape()
			return
		case key.NameDownArrow:
			p.Selected = search.StepRow(p.Results, p.Selected, 1)
		case key.NameUpArrow:
			p.Selected = search.StepRow(p.Results, p.Selected, -1)
		case key.NameReturn:
			if u.markSearchMisread() {
				return
			}
		case key.NameTab:
			if !e.Modifiers.Contain(key.ModShift) && u.askInAgents() {
				return
			}
			if e.Modifiers.Contain(key.ModShift) {
				p.Tab = (p.Tab - 1 + search.SearchFilter(len(searchTabNames))) % search.SearchFilter(len(searchTabNames))
			} else {
				p.Tab = (p.Tab + 1) % search.SearchFilter(len(searchTabNames))
			}
			p.Selected = 0
			p.Rows.Restart()
		}
	}
	changed := false
	for {
		ev, ok := p.Query.Update(gtx)
		if !ok {
			break
		}
		switch ev.(type) {
		case widget.SubmitEvent:
			if u.runSearchResult() {
				return
			}
		case widget.ChangeEvent:
			p.Selected, p.Counted = 0, ""
			changed = true
			p.Asks.Typed(gtx.Now)
		}
	}
	u.pickSearchTab(gtx)
	if u.SettingClicks(gtx) {
		return
	}
	if p.MenuActs == nil {
		p.MenuActs = u.menuActions(gtx)
	}
	p.Asks.Waits = false
	p.Results = u.searchResults()
	if p.Asks.Waits {
		gtx.Execute(op.InvalidateCmd{At: p.Asks.TypedAt.Add(search.NumberQuiet)})
	}
	if changed {
		p.Rows.Restart()
	}
	if changed || p.Selected >= len(p.Results) || !search.Runs(p.Results[p.Selected]) {
		u.SearchFirstPick()
	}
	for i := range p.Results {
		if p.Results[i].Kind == search.SearchSetting {
			continue
		}
		if i < len(p.Clicks) && p.Clicks[i].Clicked(gtx) {
			p.Selected = i
			if u.runSearchResult() {
				return
			}
			gtx.Execute(op.InvalidateCmd{})
			break
		}
	}
	for len(p.Clicks) < len(p.Results) {
		p.Clicks = append(p.Clicks, widget.Clickable{})
	}

	u.ListPopup(gtx, kit.ListPopup{
		ID:  "popup:search",
		Top: searchTop, Width: kit.ListPopupWide,
		Above: u.searchTabs,
		Head: func(gtx layout.Context) layout.Dimensions {
			return u.ListField(gtx, u.icons.Search, u.SearchQuery)
		},
		Rows: u.searchResultRows,
		Foot: u.SearchFoot,
	})
}

const searchTop = 80

func (u *UI) pickSearchTab(gtx layout.Context) {
	p := &u.popup
	for i := range searchTabNames {
		c := &p.TabClicks[i]
		clicked := c.Clicked(gtx)
		if _, pressed := u.PressedNow(gtx, c); (pressed || clicked && !uiview.EndedPress(gtx, c)) && p.Tab != search.SearchFilter(i) {
			p.Tab, p.Selected = search.SearchFilter(i), 0
			p.Rows.Restart()
		}
	}
}

func (u *UI) searchTabs(gtx layout.Context) layout.Dimensions {
	p := &u.popup
	children := make([]layout.FlexChild, 0, len(searchTabNames))
	for i, name := range searchTabNames {
		c := &p.TabClicks[i]
		active := search.SearchFilter(i) == p.Tab
		id := "search-tab:" + strings.ToLower(name)
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return c.Layout(gtx, kit.Labelled(id, func(gtx layout.Context) layout.Dimensions {
				semantic.SelectedOp(active).Add(gtx.Ops)
				colour, f := theme.TextDim, theme.FontUI
				switch {
				case active:
					colour, f = theme.Text, theme.FontUIMedium
				case c.Hovered():
					colour = theme.Text
				}
				m := op.Record(gtx.Ops)
				dims := layout.Inset{Left: 12, Right: 12, Top: 8, Bottom: 8}.Layout(gtx, u.Label(f, theme.TextSize, colour, name).Layout)
				call := m.Stop()
				if u.Held(c, id) {
					kit.FillRectAt(gtx, image.Rectangle{Max: dims.Size}, theme.Pressed)
				}
				if active {
					kit.FillRectAt(gtx, image.Rect(0, dims.Size.Y-2, dims.Size.X, dims.Size.Y), theme.Accent)
				}
				call.Add(gtx.Ops)
				return dims
			}))
		}))
	}
	return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, children...)
}

func (u *UI) searchResults() []search.SearchItem {
	p := &u.popup
	p.Unread = ""
	var kinds map[search.SearchKind]bool
	switch p.Tab {
	case search.FilterSpaces:
		kinds = map[search.SearchKind]bool{search.SearchSpace: true, search.SearchWorktree: true}
	case search.FilterAgents:
		kinds = map[search.SearchKind]bool{search.SearchAgent: true}
	case search.FilterTabs:
		kinds = map[search.SearchKind]bool{search.SearchTab: true}
	case search.FilterFiles:
		kinds = map[search.SearchKind]bool{search.SearchFile: true}
	case search.FilterActions:
		kinds = map[search.SearchKind]bool{search.SearchAction: true}
	}
	if p.Tab == search.FilterAll || p.Tab == search.FilterActions {
		if rows := u.linkRows(p.Query.Text()); rows != nil {
			return rows
		}
	}
	items := u.SearchIndex()
	if q := strings.TrimSpace(p.Query.Text()); q != "" {
		covered := map[keymap.Action]bool{}
		var inView, rest []search.SearchItem
		for _, it := range p.MenuActs {
			if it.Covers != "" {
				covered[it.Covers] = true
			}
			if it.InView {
				inView = append(inView, it)
			} else {
				rest = append(rest, it)
			}
		}
		named := items[:0:0]
		for _, it := range items {
			if it.Kind == search.SearchAction && covered[it.Action] {
				continue
			}
			named = append(named, it)
		}
		if p.NamedFor != q {
			p.NamedActs, p.NamedFor = u.namedAgentActs(q), q
		}
		items = slices.Concat(inView, named, rest, p.NamedActs)
	}
	if kinds != nil {
		filtered := items[:0:0]
		for _, it := range items {
			if kinds[it.Kind] {
				filtered = append(filtered, it)
			}
		}
		items = filtered
	}
	q := p.Query.Text()
	if p.Tab == search.FilterActions && strings.TrimSpace(q) == "" {
		for i := range items {
			items[i].Score = 1000 - i
		}
		return items
	}
	key := search.RankKey{Query: q, Tab: p.Tab, Rows: len(items), Greyed: search.GreyedSum(items)}
	if p.Ranked == nil || p.RankedFor != key {
		p.Ranked, p.RankedFor = search.SearchRank(items, q), key
	}
	out := slices.Clone(p.Ranked)
	slices.SortStableFunc(out, func(a, b search.SearchItem) int { return cmp.Compare(boolInt(a.Off), boolInt(b.Off)) })
	named := search.Named(out, q)
	var whole, startsAs []search.SearchItem
	if named >= 0 {
		whole = []search.SearchItem{out[named]}
		if it := out[named]; it.Off && it.Kind == search.SearchAction {
			out = slices.Insert(slices.Delete(out, named, named+1), 0, it)
		}
	} else if it, ok := search.StartsAsAction(items, q); ok {
		startsAs = []search.SearchItem{it}
	}
	if len(out) > 12 {
		out = out[:12]
	}
	switch p.Tab {
	case search.FilterFiles:
		out = u.SearchFiles(q, 40)
	case search.FilterActions:
		out = append(u.NumberItems(q), out...)
	case search.FilterAll:
		if files := u.SearchFiles(q, searchFilesInAll); search.LooksLikeAFile(q) {
			out = append(files, out...)
		} else {
			out = append(out, files...)
		}
		set := u.SetItems(q)
		c := []search.SearchItem(nil)
		if len(set) == 0 {
			c = u.SearchCommand(q)
		}
		if u.readsCommit() && len(c) == 1 && u.commitsHere(c[0]) {
			if i := slices.IndexFunc(items, func(it search.SearchItem) bool { return it.Action == keymap.CommitAndPush }); i >= 0 {
				id := items[i].Id
				out = slices.DeleteFunc(out, func(it search.SearchItem) bool { return it.Id == id })
				c = []search.SearchItem{c[0], items[i]}
			}
		}
		var titles []search.SearchItem
		if len(set) == 0 && !u.readsHost() && !u.readsCommit() {
			titles = u.TitleItems(q)
		}
		if act := u.windowRead(); act != "" && len(c) > 0 {
			same := func(it search.SearchItem) bool { return it.Action == act || it.Of == act }
			out, whole, startsAs = slices.DeleteFunc(out, same), slices.DeleteFunc(whole, same), slices.DeleteFunc(startsAs, same)
		}
		if len(titles) > 0 {
			out = slices.DeleteFunc(out, func(it search.SearchItem) bool { return it.Partial })
			under := 0
			for under < len(out) && search.HasWords(q, out[under]) {
				under++
			}
			out = slices.Insert(out, under, titles...)
		}
		if len(set) > 0 || len(c) > 0 {
			out = slices.DeleteFunc(out, func(it search.SearchItem) bool { return it.Partial })
		}
		if len(startsAs) > 0 && len(set) == 0 && (len(c) == 0 || search.CutsTheName(c[0], startsAs[0])) {
			whole = startsAs
			if len(c) == 0 {
				out = slices.DeleteFunc(out, func(it search.SearchItem) bool { return it.Id == whole[0].Id })
				out = slices.Concat(whole, out)
			}
		}
		if len(whole) > 0 && (len(set) > 0 || len(c) > 0) {
			out = slices.DeleteFunc(out, func(it search.SearchItem) bool { return it.Id == whole[0].Id })
			out = slices.Concat(whole, set, c, out)
		} else if len(set) > 0 {
			out = append(set, out...)
		} else if len(c) > 0 {
			if len(out) > 0 && u.thatOne(out[0], c[0]) {
				out = append(out[:1:1], append(c, out[1:]...)...)
			} else {
				out = append(c, out...)
			}
		}
		var wish []search.SearchItem
		if len(set) == 0 && len(c) == 0 {
			wish = u.SettingItems(q)
			out = append(wish, out...)
		}
		commits := u.commitRows(q)
		if read := len(set) + len(c) + len(titles) + len(startsAs) + len(wish) + len(commits); read == 0 &&
			!u.state.Settings.NoLocalCommands && len(strings.Fields(q)) > 1 && !search.HasRow(out, q) {
			p.Unread = strings.TrimSpace(q)
		}
		out = append(commits, out...)
	}
	if text := strings.TrimSpace(q); text != "" && u.ConciergeSrc != nil && (p.Tab == search.FilterActions || p.Tab == search.FilterAll) {
		out = append(out, search.SearchItem{Kind: search.SearchAsk, Id: "action:ask-concierge-text", Title: "Ask the Concierge: “" + text + "”", Detail: "types it into the chat", Cmd: core.ConciergeType{Text: text}})
	}
	return out
}

func (u *UI) thatOne(found, command search.SearchItem) bool {
	switch command.Id {
	case "command:problem":
		return found.Whole && !u.readsCommit()
	case "command:" + localcmd.NewAgent, "command:" + localcmd.NewShell:
		if u.placeSaid() {
			return false
		}
	default:
		return false
	}
	switch found.Kind {
	case search.SearchAgent, search.SearchTab, search.SearchSpace, search.SearchWorktree:
		return found.Whole
	case search.SearchAction:
		return found.Whole && aboutSaid(found, u.popup.Query.Text())
	}
	return false
}

func (u *UI) readsCommit() bool {
	r := u.Command.Starts
	return r != nil && u.Command.Query == strings.TrimSpace(u.popup.Query.Text()) && r.Call.Action == localcmd.Commit
}

func (u *UI) readsHost() bool {
	r := u.Command.Starts
	if r == nil || u.Command.Query != strings.TrimSpace(u.popup.Query.Text()) {
		return false
	}
	switch r.Call.Action {
	case localcmd.Find, localcmd.StartWork, localcmd.CreatePR, localcmd.NewIssue:
		return true
	}
	return false
}

func (u *UI) windowRead() keymap.Action {
	if !u.readsHost() {
		return ""
	}
	switch u.Command.Starts.Call.Action {
	case localcmd.CreatePR:
		return keymap.CreatePullRequest
	case localcmd.NewIssue:
		return keymap.NewIssue
	}
	return ""
}

func (u *UI) commitsHere(it search.SearchItem) bool {
	return slices.ContainsFunc(it.Steps, func(st core.TypedStep) bool {
		cmd, ok := st.Cmd.(core.CommitTyped)
		return ok && cmd.WorktreeID == u.state.ActiveWorktreeID
	})
}

func aboutSaid(it search.SearchItem, q string) bool {
	title := search.SearchWords(it.Title)
	about := search.SearchWords(it.About)
	for _, w := range search.SearchWords(q) {
		if search.SearchAround[w] || slices.Contains(title, w) {
			continue
		}
		if slices.ContainsFunc(about, func(a string) bool { return search.SaysWord(w, a) >= localcmd.WordStart }) {
			return true
		}
	}
	return false
}

func (u *UI) placeSaid() bool {
	for _, s := range u.Command.Spans {
		if s.Kind == localcmd.SpanSpace || s.Kind == localcmd.SpanWorktree {
			return true
		}
	}
	return false
}

func (u *UI) searchResultRows(gtx layout.Context) layout.Dimensions {
	p := &u.popup
	if len(p.Results) == 0 {
		says, way := u.searchEmpty()
		return u.ListEmpty(gtx, "search:empty", says, way)
	}
	words := queryWords(p.Query.Text())
	return u.ListRows(gtx, &p.Rows, len(p.Results), p.Selected, search.FirstPick(p.Results), func(gtx layout.Context, i int) layout.Dimensions {
		if len(p.Results[i].Lines) == 0 {
			return u.searchResultRow(gtx, i, words)
		}
		children := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.searchResultRow(gtx, i, words) })}
		for n, line := range p.Results[i].Lines {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.SearchCommandLine(gtx, n+1, line, u.RowNumber("", ""))
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (u *UI) searchEmpty() (says, way string) {
	p := &u.popup
	q := strings.TrimSpace(p.Query.Text())
	what := strings.TrimSuffix(strings.ToLower(searchTabNames[p.Tab]), "s")
	if q == "" {
		if p.Tab == search.FilterFiles {
			return "Type a part of a file's name or path.", ""
		}
		return "There is nothing here yet.", ""
	}
	if p.Tab == search.FilterAll {
		return "Nothing matches “" + q + "”.", ""
	}
	return noneMatches(what, q), keymap.KeyWord(key.NameTab) + " looks for it among the other kinds."
}

func (u *UI) searchResultRow(gtx layout.Context, i int, words []*fuzzy.Filter) layout.Dimensions {
	p := &u.popup
	it := p.Results[i]
	id := "search:" + it.Id
	chosen := i == p.Selected
	keyCol := u.RowNumber(id, p.rowKey(i))
	if it.Kind == search.SearchSetting {
		return u.SearchSettingRow(gtx, it, chosen, keyCol)
	}
	if it.Kind != search.SearchCommand && it.Kind != search.SearchHost && it.Agent == nil {
		look := popupRowLook{keyWidth: search.SearchKeyColumn, key: p.rowKey(i), iconColumn: true, off: it.Off}
		return u.popupRow(gtx, &p.Clicks[i], id, chosen, look, u.searchEntry(it, words))
	}
	runs := search.Runs(it)
	return u.popupRowFace(gtx, &p.Clicks[i], id, chosen && runs, runs && !it.Off, search.SearchRowHeight(it), func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: kit.ListRowSide, Right: kit.ListRowSide}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				keyCol,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return u.SearchRow(gtx, it, chosen) }),
			)
		})
	})
}

func (u *UI) runSearchResult() bool {
	p := &u.popup
	if p.Selected < 0 || p.Selected >= len(p.Results) {
		u.ClosePopup()
		return true
	}
	it := p.Results[p.Selected]
	if !search.Runs(it) {
		return false
	}
	switch it.Id {
	case "command:agents":
		return u.askInAgents()
	case "command:count":
		p.Counted, u.Command = it.Sentence, search.CommandRead{}
		p.Results = u.searchResults()
		u.SearchFirstPick()
		return false
	}
	u.ClosePopup()
	if ran := typedRuns[it.Does]; ran != nil && !it.Off {
		u.CountUse(ran)
	}
	switch {
	case it.Off && it.Action == "":
		u.notifyRefused(it.Why)
	case it.Kind == search.SearchSetting:
		u.ApplySetting(it)
		u.focusArea = uiview.AreaPane
	case it.Id == "action:ask-concierge-text":
		text := it.Cmd.(core.ConciergeType).Text
		u.sink.Push(core.NoteSentence{Sentence: text, What: core.SentenceAsked})
		u.AskConcierge(text)
	case len(it.Steps) > 0 || len(it.Runs) > 0:
		if len(it.Steps) > 0 {
			if slices.ContainsFunc(it.Steps, func(st core.TypedStep) bool { _, ok := st.Cmd.(core.CommitTyped); return ok }) {
				u.SaveAllEditors()
			}
			u.sink.Push(core.RunTyped{Sentence: it.Sentence, Steps: it.Steps})
			u.focusArea = uiview.AreaPane
		}
		for _, run := range it.Runs {
			run()
		}
	case it.Cmd != nil:
		if c, ok := it.Cmd.(core.FocusAgent); ok && u.OverviewOpen() {
			u.GoToAgent(c.ID)
			break
		}
		if it.Kind == search.SearchFile {
			u.CountUse(func(c *reportpb.Usage) { c.Editor.FileOpenedFrom.SearchResult++ })
		}
		u.sink.Push(it.Cmd)
		u.focusArea = uiview.AreaPane
	case it.Action != "":
		u.pendingAction, u.pendingHow = it.Action, analytics.FindAction
	}
	return true
}

func (u *UI) activeAgentKind(now time.Time) core.AgentKind {
	_, cfg := u.activeSpaceConfig(now)
	return core.AgentKindOf(cfg.Agent.Command)
}

func (u *UI) markSearchMisread() bool {
	p := &u.popup
	if p.Selected < 0 || p.Selected >= len(p.Results) || (p.Results[p.Selected].Kind != search.SearchCommand && p.Results[p.Selected].Kind != search.SearchSetting) {
		return false
	}
	u.sink.Push(core.MarkMisread{Sentence: strings.TrimSpace(p.Query.Text()), Read: search.ReadAs(p.Results[p.Selected])})
	u.ClosePopup()
	return true
}

func (u *UI) askInAgents() bool {
	p := &u.popup
	if len(p.Results) == 0 || p.Results[0].Ask == nil {
		return false
	}
	u.Agents.Ask = p.Results[0].Ask
	u.ClosePopup()
	u.ShowToolWindow(uiview.TwAgents)
	u.focusArea = uiview.AreaAgents
	return true
}

func (u *UI) SetPopupList(l uiview.PopupList) { u.popup = popupState{PopupList: l} }

func (u *UI) PopupList() *uiview.PopupList { return &u.popup.PopupList }

func (u *UI) SearchRef() search.SearchRef {
	return search.SearchRef{PopupList: &u.popup.PopupList, SearchPopup: &u.popup.SearchPopup}
}

func (u *UI) ClearPopup() { u.popup = popupState{} }

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
