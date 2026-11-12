package ui

import (
	"maps"
	"slices"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
)

func (u *UI) km() keymap.Keymap {
	preset, keys := u.state.Settings.KeymapPreset, u.state.Settings.Keybindings
	if !u.keymapSet || preset != u.keymapPreset || !maps.Equal(keys, u.keymapKeys) {
		u.keymapSet, u.keymapPreset, u.keymapKeys = true, preset, maps.Clone(keys)
		u.keymapCache = keymap.Resolve(preset, keys)
	}
	return u.keymapCache
}

func (u *UI) hint(a keymap.Action) string { return u.km().Hint(a) }

func (u *UI) scopes() []keymap.Scope {
	switch u.focusArea {
	case areaSpaces:
		return []keymap.Scope{keymap.Spaces, keymap.Trees}
	case areaAgents:
		return []keymap.Scope{keymap.Agents}
	case areaCommit:
		return []keymap.Scope{keymap.CommitWindow, keymap.Trees}
	case areaPulls:
		return []keymap.Scope{keymap.PullsWindow, keymap.Trees}
	case areaFiles:
		return []keymap.Scope{keymap.Trees}
	case areaConcierge, areaFind, areaCompose:
		return nil
	case areaOverview:
		return u.overview.scopes(u)
	}
	if tab, ok := u.state.ActiveTab(); ok && tab.Kind() == core.PaneDiff {
		return []keymap.Scope{keymap.Pane, keymap.Diff}
	}
	if v, _, card, ok := u.shipTabView(); ok && (v == core.ShipViewChanges || shipTabOpen(card) && v != core.ShipViewTerminal) {
		return []keymap.Scope{keymap.Pane, keymap.Ship, keymap.Diff}
	}
	if tab, ok := u.state.ActiveTab(); ok && tab.Kind() == core.PaneShip {
		return []keymap.Scope{keymap.Pane, keymap.Ship}
	}
	if tab, ok := u.state.ActiveTab(); ok && tab.Kind() == core.PaneEditor {
		if isMarkdownPath(tab.Active().Path) {
			return []keymap.Scope{keymap.Pane, keymap.Editor, keymap.Markdown}
		}
		return []keymap.Scope{keymap.Pane, keymap.Editor}
	}
	return []keymap.Scope{keymap.Pane}
}

func (u *UI) handleKeys(gtx layout.Context) {
	km := u.km()
	var field event.Tag
	var place fieldPlace
	if u.leaveField {
		u.leaveField = false
		gtx.Execute(key.FocusCmd{Tag: &u.rootTag})
		u.refocus = true
	} else {
		field, place = u.focusedField(gtx)
	}
	u.inField = field != nil
	if field != nil && u.modal() == "" && place.area != u.focusArea && !u.overviewInside() {
		u.focusArea = place.area
		if place.window != twNone {
			u.lastToolWindow = place.window
		}
	}
	if u.commit.focusMessage && field == nil {
		field, place = &u.commit.message, fieldPlace{area: areaCommit, window: twCommit}
	}
	if u.focusArea != areaPane && u.focusArea != areaConcierge && u.modal() == "" && field == nil && !gtx.Source.Focused(&u.rootTag) && !u.overviewInside() {
		gtx.Execute(key.FocusCmd{Tag: &u.rootTag})
	}
	esc := key.Filter{Name: key.NameEscape}
	if d := u.diffPaneHere(); !u.drag.active && !u.tabs.drag.moving && u.modal() == "" && !u.anyMenuOpen() && !u.findBarOpen() && !d.textSel.on && !d.md.textSel.on && !u.prs.hist.comparing {
		esc.Focus = &u.rootTag
		if field != nil && place.area != areaPane {
			esc.Focus = field
		}
	}
	filters := []event.Filter{key.FocusFilter{Target: &u.rootTag}, esc, key.Filter{Name: key.NameShift, Optional: key.ModShift}}
	u.checkPrefix(field != nil)
	u.prefix.eatEdit = false
	prefixRoot := field == nil && !u.shellHasKeys()
	anyKey := key.Filter{Optional: key.ModCtrl | key.ModAlt | key.ModShift | key.ModCommand}
	hasAnyKey := false
	if prefixRoot {
		for _, f := range km.PrefixChord().Filters() {
			filters = append(filters, f)
		}
		if u.prefix.armed {
			filters, hasAnyKey = append(filters, anyKey), true
		}
	}
	kf := &u.keyFilters
	kf.root = kf.root[:0]
	typing := u.typing(gtx, field)
	closeUndo := u.trackCloseUndo(gtx, field)
	u.followMenuUndoClose(gtx.Now)
	for _, f := range u.chordFilters(km) {
		if (field != nil || u.diffEditFocused()) && isArrow(f.Name) {
			continue
		}
		if typing && isTextChord(f) && !(closeUndo && u.isUndoCloseFilter(f)) {
			continue
		}
		if f.Required == 0 {
			f.Focus = &u.rootTag
		}
		kf.root = append(kf.root, f)
	}
	filters = append(filters, kf.boxedRoot()...)
	filters = append(filters, u.navFilters()...)
	if u.overviewOpen() && u.vimOn() {
		filters = append(filters, key.Filter{Name: "K", Required: key.ModAlt}, key.Filter{Name: "J", Required: key.ModAlt})
	}
	if field == nil && u.modal() == "" {
		if _, _, ok := u.focusedTreeFilter(); ok {
			filters = append(filters, key.Filter{Focus: &u.rootTag, Optional: key.ModShift})
		}
	}
	for {
		if prefixRoot && u.prefix.armed && !hasAnyKey {
			filters, hasAnyKey = append(filters, anyKey), true
		}
		ev, ok := gtx.Event(filters...)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if ok && e.Name == key.NameShift && e.State == key.Release {
			u.shifts.release()
		}
		if ok && u.overviewOpen() {
			u.overview.arrival.keyEvent(e, gtx.Now)
			u.overview.arrival.heldOnTheWay(u.state.InFront(), e, gtx.Now)
		}
		if !ok || e.State != key.Press {
			continue
		}
		u.keyAt = gtx.Now
		if e.Name != key.NameShift {
			u.shifts.other()
		}
		if u.modal() == "" && u.prefixKey(gtx, e, u.scopes(), func(a keymap.Action) { u.runAction(gtx, a) }) {
			continue
		}
		switch {
		case prefixRoot && u.armPrefix(gtx, e):
		case e.Name == key.NameEscape && e.Modifiers == 0:
			u.escape()
		case e.Name == key.NameShift:
			if u.shifts.press(gtx.Now, u.typedMark(field)) && u.modal() == "" {
				u.runAction(gtx, keymap.SearchEverywhere)
			}
		default:
			if u.popup.kind == popupHistory && km.Chord(keymap.NotificationHistory).Matches(e) {
				u.closePopup()
				continue
			}
			if u.popup.kind == popupInfo && (km.Chord(keymap.AgentInfo).Matches(e) || km.Chord(keymap.AgentInfoInEditor).Matches(e)) {
				u.dismissPopup()
				continue
			}
			if u.popup.kind == popupSwitcher && km.Chord(keymap.Switcher).Matches(e) {
				u.popup.stepSwitcher(+1)
				continue
			}
			if u.openRecentNumber(e) || u.openSwitcherNumber(e) || u.popupDigit(gtx, e) {
				continue
			}
			if u.modal() != "" {
				continue
			}
			if u.overviewVimLine(e) {
				continue
			}
			if a, ok := km.Match(e, u.scopes()...); ok {
				u.runAction(gtx, a)
			} else if !u.navigate(e) {
				u.typeIntoTree(e)
			}
		}
	}
}

func (u *UI) chordFilters(km keymap.Keymap) []key.Filter {
	kf := &u.keyFilters
	if kf.shadow == nil {
		kf.shadow, kf.allowed = map[keymap.Chord]bool{}, map[keymap.Scope]bool{}
	}
	clear(kf.shadow)
	clear(kf.allowed)
	shadow, allowed := kf.shadow, kf.allowed
	if u.focusArea == areaPane && u.terminalFocused() || u.focusArea == areaConcierge || u.overview.frontTerminal(u) {
		for _, info := range keymap.Actions {
			if info.Scope != keymap.Terminal {
				continue
			}
			if c := km.Chord(info.ID); !c.IsZero() {
				shadow[c] = true
			}
		}
	}
	if st, _, ok := u.activeEditor(); ok && u.editorFocused() {
		scopes := editorScopes(st)
		for _, info := range keymap.Actions {
			if !slices.Contains(scopes, info.Scope) {
				continue
			}
			if c := km.Chord(info.ID); !c.IsZero() {
				shadow[c] = true
			}
		}
	}
	if u.diffEditFocused() {
		for a := range diffEditActions {
			if c := km.Chord(a); !c.IsZero() {
				shadow[c] = true
			}
		}
	}
	if u.overviewOpen() && u.review.composer.open {
		if c := km.Chord(keymap.OverviewDone); !c.IsZero() {
			shadow[c] = true
		}
	}
	allowed[keymap.Global] = true
	for _, s := range u.scopes() {
		allowed[s] = true
	}
	filters := kf.chords[:0]
	for _, info := range keymap.Actions {
		if !allowed[info.Scope] || info.ID == keymap.Prefix {
			continue
		}
		if info.ID == keymap.UndoClose && (u.closeUndo.notice == "" || u.closeUndo.typed) {
			continue
		}
		c := km.Chord(info.ID)
		if c.IsZero() || shadow[c] {
			continue
		}
		filters = c.AppendFilters(filters)
	}
	kf.chords = filters
	return filters
}

type keyFilters struct {
	shadow                  map[keymap.Chord]bool
	allowed                 map[keymap.Scope]bool
	chords, root, boxedFrom []key.Filter
	boxed                   []event.Filter
}

func (kf *keyFilters) boxedRoot() []event.Filter {
	if kf.boxed != nil && slices.Equal(kf.root, kf.boxedFrom) {
		return kf.boxed
	}
	kf.boxedFrom = append(kf.boxedFrom[:0], kf.root...)
	kf.boxed = make([]event.Filter, len(kf.root))
	for i, f := range kf.root {
		kf.boxed[i] = f
	}
	return kf.boxed
}

func (u *UI) matchInText(e key.Event, scopes ...keymap.Scope) (keymap.Action, bool) {
	a, ok := u.paneMatch(e, scopes...)
	if !ok || !isArrow(e.Name) {
		return a, ok
	}
	if info, found := keymap.Lookup(a); found && (info.Scope == keymap.Pane || info.Scope == keymap.Global) {
		return "", false
	}
	return a, ok
}

func isTextChord(f key.Filter) bool {
	switch f.Name {
	case "Z":
		return f.Required.Contain(key.ModShortcut) && f.Required&^(key.ModShortcut|key.ModShift) == 0
	case "X", "C", "V", "A":
		return f.Required == key.ModShortcut
	}
	return false
}

func (u *UI) typing(gtx layout.Context, field event.Tag) bool {
	if _, ok := field.(*widget.Editor); ok {
		return true
	}
	for ed := range u.editorsPrev {
		if gtx.Source.Focused(ed) {
			return true
		}
	}
	return false
}

func isArrow(n key.Name) bool {
	switch n {
	case key.NameLeftArrow, key.NameRightArrow, key.NameUpArrow, key.NameDownArrow:
		return true
	}
	return false
}

func (u *UI) terminalFocused() bool {
	tab, ok := u.state.ActiveTab()
	if !ok || len(tab.Panes) == 0 {
		return false
	}
	switch tab.Kind() {
	case core.PaneDiff, core.PanePR, core.PaneEditor, core.PanePerf, core.PaneSandboxes, core.PanePushed, core.PaneShip:
		return false
	}
	return true
}

type shiftTap struct {
	at       time.Time
	released bool
	mark     uint64
}

const doubleShiftGap = 300 * time.Millisecond

func (s *shiftTap) press(now time.Time, mark uint64) bool {
	if !s.at.IsZero() && s.released && now.Sub(s.at) < doubleShiftGap && mark == s.mark {
		*s = shiftTap{}
		return true
	}
	*s = shiftTap{at: now, mark: mark}
	return false
}

func (s *shiftTap) release() { s.released = !s.at.IsZero() }

func (s *shiftTap) other() { *s = shiftTap{} }

func (u *UI) typedMark(field event.Tag) uint64 {
	if ed, ok := field.(*widget.Editor); ok {
		start, end := ed.Selection()
		return uint64(ed.Len())<<40 ^ uint64(start)<<20 ^ uint64(end)
	}
	if st, _, ok := u.activeEditor(); ok && u.editorFocused() && st.buf != nil {
		return st.buf.Version()
	}
	if st := u.diff.edit.st; st != nil && st.buf != nil && u.diffEditFocused() {
		return st.buf.Version()
	}
	return 0
}

func (u *UI) modal() string {
	switch {
	case u.dialog.kind != dialogNone:
		return "dialog"
	case u.rename.kind != renameNone:
		return "rename"
	case u.popup.kind != popupNone:
		return "popup"
	}
	if _, ok := u.largeCard(); ok || u.startSheetOpen() {
		return "sheet"
	}
	return ""
}

func (u *UI) escape() {
	switch {
	case u.drag.cancel(u):
	case u.tabs.drag.cancel():
	case u.dismissMenus():
	case u.popup.review != nil && u.popup.review.run.running():
	case u.popup.clearRecentQuery():
	case u.popup.leaveAgentLevel():
	case u.popup.task != nil && u.popup.task.closeBaseList():
	case u.leaveTaskField():
	case u.backToOverviewNew():
	case u.popup.kind == popupFindInFiles && u.find.mask.closeCombo():
	case u.popup.kind == popupHistory:
		u.closePopup()
	case u.popup.newf != nil:
		area := u.popup.newf.area
		u.closePopup()
		u.focusArea = area
	case u.popup.kind != popupNone:
		u.dismissPopup()
	case u.settings.capturing:
		u.settings.capturing = false
	case u.rename.kind != renameNone:
		u.endRename()
	case u.dialog.closeCombos():
	case u.dialog.kind == dialogSettings && u.settings.page == pageAccounts && u.closeAccountSheet():
	case u.closeToolsPanel():
	case u.sheetEscape():
	case u.dialog.kind == dialogSandboxMove:
		u.cancelSandboxMove()
	case u.settingsOpen() && u.clearSettingsSearch():
	case u.prStopCreate():
	case u.dialog.kind != dialogNone:
		u.closeDialog()
	case u.cancelStartSheet():
	case u.closeSheet():
	case u.prs.base.closeCombo():
	case u.closeTreeFilter():
	case u.closeFindBar():
	case u.clearTerminalSelection():
	case u.cancelCompare():
	case u.clearDiffSelection():
	case u.clearMultiSelection():
	case u.overviewEscape():
	case u.focusArea != areaPane:
		u.focusArea = areaPane
		u.focusedTab = ""
		u.leaveField = true
	default:
		u.focusedTab = ""
	}
}

func (u *UI) menuKeys(gtx layout.Context) {
	var open *menu
	for _, m := range u.menus {
		if m.area.Active() {
			open = m
		}
	}
	if open == nil {
		return
	}
	filters := u.menuFilters[:0]
	filters = append(filters,
		key.Filter{Name: key.NameUpArrow},
		key.Filter{Name: key.NameDownArrow},
		key.Filter{Name: key.NameRightArrow},
		key.Filter{Name: key.NameLeftArrow},
		key.Filter{Name: key.NameReturn},
	)
	if open.numbered {
		for _, name := range "123456789" {
			filters = append(filters, key.Filter{Name: key.Name(string(name))})
		}
		filters = append(filters, key.Filter{Name: newWorktreeLetter})
	}
	u.menuFilters = filters
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		if open.numbered && len(e.Name) == 1 && (e.Name >= "1" && e.Name <= "9" || e.Name == newWorktreeLetter) && e.Modifiers == 0 {
			open.pick(string(e.Name))
			continue
		}
		switch e.Name {
		case key.NameDownArrow:
			open.move(+1)
		case key.NameUpArrow:
			open.move(-1)
		case key.NameRightArrow:
			open.enter()
		case key.NameLeftArrow:
			open.leave()
		case key.NameReturn:
			open.confirm()
		}
	}
}

func (u *UI) anyMenuOpen() bool {
	for _, m := range u.menus {
		if m.area.Active() {
			return true
		}
	}
	return false
}

func (u *UI) dismissMenus() bool {
	closed := false
	for _, m := range u.menus {
		if m.area.Active() {
			m.area.Dismiss()
			closed = true
		}
	}
	return closed
}

func (u *UI) closeMenusUnderOverlay(window []*menu) {
	if m := u.modal(); m == "" || m == "rename" {
		return
	}
	for _, m := range window {
		if m.area.Active() && !u.popup.info.owns(m) {
			m.area.Dismiss()
		}
	}
}

func (u *UI) findBarOpen() bool {
	tab, ok := u.state.ActiveTab()
	if !ok || len(tab.Panes) == 0 {
		return false
	}
	if f := u.pageFind(tab); f != nil {
		return f.open
	}
	st, ok := u.term.tags[tab.Active().ID]
	return ok && st.find.open
}

func (u *UI) closeFindBar() bool {
	tab, ok := u.state.ActiveTab()
	if !ok || len(tab.Panes) == 0 {
		return false
	}
	if f := u.pageFind(tab); f != nil {
		if !f.open {
			return false
		}
		u.closeBar(f)
		if tab.Kind() == core.PaneEditor {
			u.code.state(tab.Active().ID).shown().matches = nil
			u.focusArea = areaPane
			u.refocus = true
		}
		return true
	}
	st := u.term.state(tab.Active().ID)
	if !st.find.open {
		return false
	}
	u.closeBar(&st.find)
	u.term.refocus = tab.Active().ID
	return true
}

func (u *UI) clearTerminalSelection() bool {
	tab, ok := u.state.ActiveTab()
	if !ok || len(tab.Panes) == 0 {
		return false
	}
	t := u.shells(tab.Active().ID)
	if t == nil {
		return false
	}
	if _, has := t.SelectionText(); !has {
		return false
	}
	t.ClearSelection()
	return true
}

func (u *UI) zoomDiff(step int) {
	if step == 0 {
		u.sink.Push(core.SetDiffFontSize{})
		return
	}
	u.sink.Push(core.SetDiffFontSize{Size: float64(u.diffFontSize()) + float64(step)})
}

func (u *UI) toggleDiffWrap() {
	u.sink.Push(core.SetDiffWrap{On: !u.state.Settings.DiffWrap})
}

func (u *UI) zoomTerminal(step int) {
	if step == 0 {
		u.sink.Push(core.SetTerminalFontSize{})
		return
	}
	u.sink.Push(core.SetTerminalFontSize{Size: float64(u.terminalFontSize()) + float64(step)})
}

func (u *UI) interfaceZoom() int {
	if z := u.state.Settings.InterfaceZoom; z != 0 {
		return z
	}
	return 100
}

func (u *UI) zoomInterface(step int) {
	if step == 0 {
		u.sink.Push(core.SetInterfaceZoom{})
		return
	}
	u.sink.Push(core.SetInterfaceZoom{Percent: u.interfaceZoom() + step*core.InterfaceZoomStep})
}

func (u *UI) runAction(gtx layout.Context, a keymap.Action) {
	if a == keymap.ToggleOverview {
		u.toggleOverview()
		return
	}
	if a == keymap.ShipSendBackNote {
		if card, ok := u.sendBackCardHere(); ok {
			u.openSendBack(card)
		}
		return
	}
	stays := false
	if u.overviewOpen() || u.overview.opening {
		if a == keymap.ShipApprove || a == keymap.ShipSendBack || a == keymap.OverviewDone && u.overview.frontAsks(u) {
			u.overview.decide(u, gtx, a == keymap.ShipSendBack)
			return
		}
		if u.overview.filesAction(u, a) || u.runOverviewAction(a) {
			return
		}
		stays = overviewKeeps(a) || u.overview.keepsInFiles(u, a) || u.dockKeeps(a)
		if !stays {
			u.closeOverview()
		}
	}
	if gitChords[a] {
		if sp, ok := u.activeNoGit(); ok {
			u.sayNoGit(sp)
			return
		}
	}
	if v, wt, card, ok := u.shipTabView(); ok && !u.overviewOpen() && v == core.ShipViewChanges && shipTabOpen(card) && u.shipStepPaneShown(homeShip, card) {
		if info, ok := keymap.Lookup(a); ok && info.Scope == keymap.Diff && a != keymap.MarkReviewed {
			if a == keymap.CommentOnLines && !u.noteOnPreviewSelection(gtx) {
				u.noteOnHoveredStep(wt, card, v)
			}
			return
		}
	}
	if v, wt, card, ok := u.shipTabView(); ok && !u.overviewOpen() && v == core.ShipViewChanges && shipTabOpen(card) && u.shipChangesAction(a, wt) {
		return
	}
	if v, wt, card, ok := u.shipTabView(); ok && !u.overviewOpen() && v != core.ShipViewChanges && v != core.ShipViewTerminal && shipTabOpen(card) {
		if info, ok := keymap.Lookup(a); ok && info.Scope == keymap.Diff {
			if a == keymap.CommentOnLines && !u.noteOnPreviewSelection(gtx) {
				u.noteOnHoveredStep(wt, card, v)
			}
			return
		}
	}
	wt, hasWorktree := u.state.ActiveWorktree()
	if stays {
		wt, hasWorktree = u.dockWorktree()
	}
	if w, ok := u.overview.filesWorktree(u); ok {
		wt, hasWorktree = w, true
	}
	tab, hasTab := u.state.ActiveTab()
	sp, hasSpace := u.state.Space(u.state.ActiveSpaceID)
	if stays && u.focusArea == areaSpaces {
		s, w := u.spacesChosen()
		sp, hasSpace = core.Space{}, s != nil
		if s != nil {
			sp = *s
		}
		wt, hasWorktree = core.Worktree{}, w != nil
		if w != nil {
			wt = *w
		}
	}
	switch a {
	case keymap.TerminalZoomIn:
		u.zoomTerminal(1)
	case keymap.TerminalZoomOut:
		u.zoomTerminal(-1)
	case keymap.TerminalZoomReset:
		u.zoomTerminal(0)
	case keymap.ZoomInterfaceIn:
		u.zoomInterface(1)
	case keymap.ZoomInterfaceOut:
		u.zoomInterface(-1)
	case keymap.ZoomInterfaceReset:
		u.zoomInterface(0)
	case keymap.TerminalPageUp, keymap.TerminalPageDown, keymap.TerminalToTop, keymap.TerminalToBottom:
		u.term.scrollActive(a)
	case keymap.NewSpace:
		u.openNewSpace()
	case keymap.LastPane:
		if _, ok := tab.Pane(tab.LastPaneID); hasTab && ok && tab.LastPaneID != tab.Active().ID {
			u.focusPaneNow(gtx, tab.LastPaneID)
		} else {
			u.lastPane()
		}
	case keymap.SplitRight, keymap.SplitDown:
		if hasTab && core.Splittable(tab.Active().Kind) {
			dir := core.SplitH
			if a == keymap.SplitDown {
				dir = core.SplitV
			}
			u.splitPane(tab.Active().ID, dir, core.PaneShell)
		}
	case keymap.FocusLeft, keymap.FocusRight, keymap.FocusUp, keymap.FocusDown:
		if hasTab {
			dir := map[keymap.Action]core.Direction{keymap.FocusLeft: core.Left, keymap.FocusRight: core.Right, keymap.FocusUp: core.Up, keymap.FocusDown: core.Down}[a]
			if id, ok := u.paneNeighbour(tab, dir); ok {
				u.focusPaneNow(gtx, id)
			}
		}
	case keymap.NextPane:
		if leaves := tab.LayoutOrDefault().Leaves(); hasTab && len(leaves) > 1 {
			i := slices.Index(leaves, tab.Active().ID)
			u.focusPaneNow(gtx, leaves[(i+1)%len(leaves)])
		}
	case keymap.ZoomPane:
		if hasTab && len(tab.Panes) > 1 {
			u.sink.Push(core.ToggleZoom{TabID: tab.ID})
		}
	case keymap.ClosePane:
		if hasTab && core.Splittable(tab.Active().Kind) {
			u.sink.Push(u.closePaneCmd(tab.Active().ID))
		}
	case keymap.SendPrefix:
		u.sendPrefix()
	case keymap.RenameSpace:
		if u.renameTreeSelection() {
			break
		}
		if hasSpace {
			u.startRename(renameSpace, sp.ID, sp.Name)
		}
	case keymap.SpaceSettings, keymap.SpaceSettingsInSpaces:
		if hasSpace {
			u.openSpaceSettingsOn(sp, spaceTabOverview)
		}
	case keymap.MoveSpaceUp, keymap.MoveSpaceDown:
		if hasSpace {
			delta := -1
			if a == keymap.MoveSpaceDown {
				delta = 1
			}
			u.sink.Push(core.MoveSpace{ID: sp.ID, Delta: delta})
		}
	case keymap.DeleteSelected:
		if u.deleteTreeSelection() {
			break
		}
		if sel := u.selectedWorktrees(); len(sel) > 0 {
			u.confirmRemoveWorktrees("", sel)
			break
		}
		if hasSpace && u.spacesSelWorktree && hasWorktree {
			u.removeWorktree(sp, wt)
		} else if hasSpace {
			u.closeSpace(sp)
		}
	case keymap.NextSpace, keymap.PreviousSpace:
		if n := len(u.state.Spaces); n > 1 && hasSpace {
			idx := 0
			for i, s := range u.state.Spaces {
				if s.ID == sp.ID {
					idx = i
				}
			}
			step := 1
			if a == keymap.PreviousSpace {
				step = -1
			}
			u.sink.Push(core.SelectSpace{ID: u.state.Spaces[(idx+step+n)%n].ID})
		}
	case keymap.NewWorktree:
		if hasSpace {
			u.openNewWorktree(sp.ID)
		}
	case keymap.StartWork:
		u.openStartAsk()
	case keymap.MoveChanges:
		if hasSpace && hasWorktree && !wt.Removing {
			u.openMoveChanges(wt, nil)
		}
	case keymap.RemoveWorktree:
		if hasSpace && hasWorktree {
			u.removeWorktree(sp, wt)
		}
	case keymap.CopyWorktreePath:
		if sel := u.selectedWorktrees(); len(sel) > 0 {
			copyText(gtx, worktreePaths(sel))
		} else if hasWorktree {
			copyText(gtx, wt.Path)
		}
	case keymap.NewTab:
		if hasWorktree {
			u.openNewTabChooser()
		}
	case keymap.NewAgentTab:
		if hasWorktree {
			u.sink.Push(core.NewTab{WorktreeID: wt.ID, Kind: core.PaneAgent})
		}
	case keymap.NewShellTab:
		if hasWorktree {
			u.newShellTab(wt, u.activeTabIn(wt))
		}
	case keymap.RunToggle:
		if hasWorktree {
			u.toggleRun(wt)
		}
	case keymap.CloseTab:
		if hasTab && len(tab.Panes) > 1 {
			u.sink.Push(core.ClosePane{PaneID: tab.Active().ID})
		} else if hasTab {
			u.closeTab(tab)
		}
	case keymap.CloseTabNow:
		if hasTab && len(tab.Panes) > 1 {
			u.sink.Push(core.ClosePane{PaneID: tab.Active().ID, Now: true})
		} else if hasTab {
			u.closeTabNow(tab)
		}
	case keymap.ReopenClosedTab:
		u.reopenClosedTab()
	case keymap.UndoClose:
		u.undoCloseKey(gtx.Now)
	case keymap.CloseAllTabs:
		if hasWorktree {
			u.closeAllTabs(wt)
		}
	case keymap.RenameTab:
		if hasTab {
			u.startRename(renameTab, tab.ID, tab.Title)
		}
	case keymap.NextTab, keymap.PreviousTab:
		if hasWorktree && hasTab && len(wt.Tabs) > 1 {
			idx := 0
			for i, t := range wt.Tabs {
				if t.ID == tab.ID {
					idx = i
				}
			}
			step := 1
			if a == keymap.PreviousTab {
				step = -1
			}
			u.selectTab(wt.Tabs[(idx+step+len(wt.Tabs))%len(wt.Tabs)].ID)
		}
	case keymap.MoveTabLeft, keymap.MoveTabRight:
		if hasTab {
			delta := -1
			if a == keymap.MoveTabRight {
				delta = 1
			}
			u.sink.Push(core.MoveTab{ID: tab.ID, Delta: delta})
		}
	case keymap.KillAgent:
		if sel := u.selectedAgents(); len(sel) > 0 {
			u.closeAgents(sel)
		} else if ag, _, ok := u.activeAgent(); ok {
			u.sink.Push(core.KillAgent{ID: ag.ID})
		}
	case keymap.KillAgentNow:
		if ag, _, ok := u.activeAgent(); ok {
			u.sink.Push(core.KillAgent{ID: ag.ID, Now: true})
		}
	case keymap.RenamePane:
		if ag, name, ok := u.activeAgent(); ok {
			u.startRename(renamePane, ag.PaneID, name)
		}
	case keymap.CopyAgentPath:
		if sel := u.selectedAgents(); len(sel) > 0 {
			copyText(gtx, u.agentPaths(sel))
		} else if hasWorktree {
			copyText(gtx, wt.Path)
		}
	case keymap.MarkAgentUnread:
		if sel := u.selectedAgents(); len(sel) > 0 {
			u.markUnread(sel)
		} else if ag, _, ok := u.activeAgent(); ok {
			u.markUnread([]core.Agent{ag})
		}
	case keymap.NextBlocked, keymap.PreviousBlocked:
		if n, ok := u.needNeighbour(a == keymap.NextBlocked); ok {
			u.goToNeed(n)
		}
	case keymap.NavigateBack:
		if u.holdBack(gtx.Now) {
			break
		}
		u.navGo(core.NavigateBack{})
	case keymap.NavigateForward:
		u.navGo(core.NavigateForward{})
	case keymap.Switcher:
		u.openSwitcher()
	case keymap.RecentTabs:
		u.openRecentTabs()
	case keymap.Sandboxes:
		u.openSandboxes(u.sandboxesSpaceFor(sp.ID))
	case keymap.SearchEverywhere:
		u.openSearch()
	case keymap.FindAction:
		u.openSearchOn(filterActions)
	case keymap.NotificationHistory:
		u.toggleHistory()
	case keymap.MuteNotifications:
		u.toggleMute(gtx.Now)
	case keymap.AgentRestart, keymap.AgentRestartFresh:
		if ag, _, ok := u.activeAgent(); ok {
			u.restart([]core.ID{ag.PaneID}, core.PendingRestart{Fresh: a == keymap.AgentRestartFresh})
		}
	case keymap.AgentsRestart:
		var panes []core.ID
		for _, ag := range u.selectedAgents() {
			panes = append(panes, ag.PaneID)
		}
		if len(panes) == 0 {
			if ag, _, ok := u.activeAgent(); ok {
				panes = []core.ID{ag.PaneID}
			}
		}
		if len(panes) > 0 {
			u.restart(panes, core.PendingRestart{})
		}
	case keymap.AgentInfo:
		u.agentInfoAction(false)
	case keymap.AgentInfoInEditor:
		u.agentInfoAction(true)
	case keymap.ShowCPUUse:
		u.openCPUPanel()
	case keymap.ToggleSpaces, keymap.ToggleAgents, keymap.ToggleCommit, keymap.ToggleFiles, keymap.TogglePullRequests, keymap.ToggleCompose:
		for id := twSpaces; id < twCount; id++ {
			if toolWindows[id].action == a {
				u.toolWindowKey(gtx, id)
			}
		}
	case keymap.CreatePullRequest:
		if hasWorktree {
			u.openCreatePR(wt)
		}
	case keymap.RefreshPulls:
		if hasWorktree {
			u.sink.Push(core.RefreshPRs{WorktreeID: wt.ID})
		}
	case keymap.OpenOnGitHub:
		u.openOnGitHub()
	case keymap.OpenConversation:
		u.openActiveConversation()
	case keymap.Commit:
		u.saveAllEditors()
		if hasWorktree {
			u.showToolWindow(twCommit)
			if u.state.Settings.CommitFormHidden {
				u.sink.Push(core.SetCommitFormHidden{Hidden: false})
			}
			u.focusArea, u.lastToolWindow = areaCommit, twCommit
			u.commit.focusMessage = true
		}
	case keymap.ShipApprove, keymap.ShipSendBack:
		u.shipChord(gtx, a == keymap.ShipSendBack)
	case keymap.ShipNextStep, keymap.ShipPreviousStep:
	case keymap.ShipView:
		if u.overviewInside() {
			u.overview.cycleView(u)
			break
		}
		u.cycleShipView()
	case keymap.CommitNow:
		if hasWorktree {
			u.commitFromForm(wt, false)
		}
	case keymap.CommitAndPush:
		if hasWorktree {
			u.commitFromForm(wt, true)
		}
	case keymap.ShipStart:
		if hasWorktree {
			u.shipStart(wt)
		}
	case keymap.ShipAsk:
		if hasWorktree {
			u.askToShip(wt)
		}
	case keymap.ShipShow:
		if hasWorktree {
			u.sink.Push(core.OpenShip{WorktreeID: wt.ID})
		}
	case keymap.Push:
		u.saveAllEditors()
		if !hasWorktree {
			break
		}
		if n, running := u.state.RunningPush(wt.ID); running {
			if n.Hidden {
				u.sink.Push(core.SetNoticeHidden{ID: n.ID})
			}
			break
		}
		u.sink.Push(core.RequestPush{WorktreeID: wt.ID})
	case keymap.ShowDiff:
		if hasWorktree && u.focusArea == areaPulls && u.prs.treeShown() {
			if p := u.prs.src.selected(wt); p != "" {
				u.sink.Push(u.prs.src.selectCmd(wt.ID, p, true))
			}
		} else if hasWorktree && wt.Changes.Selected != "" {
			u.sink.Push(core.SelectChange{WorktreeID: wt.ID, Path: wt.Changes.Selected, Open: true})
		}
	case keymap.RollbackSelected:
		if hasWorktree {
			u.rollbackSelected(wt)
		}
	case keymap.DeleteFiles:
		if hasWorktree {
			u.deleteSelectedCommitFiles(wt)
		}
	case keymap.DeleteBranchFiles:
		if hasWorktree && u.prs.treeShown() {
			u.deleteTreeFiles(wt, u.prs.selectedFiles(wt))
		}
	case keymap.ToggleTicked:
		u.toggleSelectedTick()
	case keymap.ExpandAll:
		switch {
		case u.focusArea == areaPulls && u.prs.treeShown():
			u.prs.foldAll(false)
		case hasWorktree:
			u.commit.foldAll(wt.ID, false)
		}
	case keymap.CollapseAll:
		switch {
		case u.focusArea == areaPulls && u.prs.treeShown():
			u.prs.foldAll(true)
		case hasWorktree:
			u.commit.foldAll(wt.ID, true)
		}
	case keymap.RefreshChanges:
		if hasWorktree {
			u.sink.Push(core.RefreshChanges{WorktreeID: wt.ID})
		}
	case keymap.NextChange:
		u.diffPaneHere().stepHunk(1)
	case keymap.PreviousChange:
		u.diffPaneHere().stepHunk(-1)
	case keymap.NextFile:
		if _, _, tree := u.treeSourceFor(wt); hasWorktree && tree {
			u.stepTreeFile(wt, 1)
		} else {
			u.stepFile(1)
		}
	case keymap.PreviousFile:
		if _, _, tree := u.treeSourceFor(wt); hasWorktree && tree {
			u.stepTreeFile(wt, -1)
		} else {
			u.stepFile(-1)
		}
	case keymap.FilterFiles, keymap.FilterAgents:
		u.openTreeFilter(gtx)
	case keymap.SelectOpenedFile:
		u.selectOpenedFile(gtx)
	case keymap.RenameFile:
		u.renameTreeSelection()
	case keymap.NewInTree:
		if !u.newInTree() {
			u.openNewSpace()
		}
	case keymap.DeleteTreeFiles:
		u.deleteTreeSelection()
	case keymap.PasteFiles:
		if wt, dir, ok := u.pasteTarget(); ok {
			u.pasteFiles(wt, dir)
		}
	case keymap.FindInPage:
		if st, _, ok := u.activeEditor(); ok {
			u.code.openFind(u, gtx, st, false)
			break
		}
		if v, ok := u.diffHere(); ok && v != &u.diff {
			u.openDiffFind(gtx, v)
			break
		}
		u.openPageFind(gtx, tab, hasTab)
	case keymap.EditCopy:
		if t := u.noticeSelectedText(gtx); t != "" {
			u.pendingCopy = t
		} else if st, _, ok := u.activeEditor(); ok {
			u.code.copy(u, st)
		} else if t := u.md.selectedText(gtx); t != "" {
			u.pendingCopy = t
		} else if _, ok := u.diffHere(); ok {
			u.copyDiffSelection()
		}
	case keymap.EditSelectAll:
		if st, _, ok := u.activeEditor(); ok && st.buf != nil {
			st.selectAll()
		} else if v, ok := u.diffHere(); ok {
			v.selectAll()
		}
	case keymap.GotoFile:
		u.openGotoFile()
	case keymap.FindInFiles:
		u.openFindInFiles()
	case keymap.NewScratch:
		u.newScratchFile()
	case keymap.EditorSave, keymap.EditorGotoLine, keymap.EditorReplace, keymap.EditorFindNext, keymap.EditorFindPrev,
		keymap.EditorDuplicate, keymap.EditorDeleteLine, keymap.EditorMoveLineUp, keymap.EditorMoveLineDown,
		keymap.EditorMoveStmtUp, keymap.EditorMoveStmtDown,
		keymap.EditorComment, keymap.EditorExtendSel, keymap.EditorShrinkSel, keymap.EditorSelectNext,
		keymap.EditorUnselectLast, keymap.EditorSelectAllOcc, keymap.EditorZoomIn, keymap.EditorZoomOut,
		keymap.EditorZoomReset, keymap.EditorSoftWrap, keymap.EditorCommentLines,
		keymap.EditorDeclaration, keymap.EditorImplementation, keymap.EditorUsages, keymap.EditorUsagesInFile,
		keymap.EditorGotoSymbol, keymap.EditorToggleVim, keymap.EditorVimKeys, keymap.EditorAnnotate,
		keymap.MarkdownBold, keymap.MarkdownItalic, keymap.MarkdownStrike, keymap.MarkdownCode, keymap.MarkdownLink,
		keymap.MarkdownTask:
		if st, wt, ok := u.activeEditor(); ok && st.buf != nil {
			u.code.runAction(u, gtx, st, wt, a)
		}
	case keymap.EditorPinTab:
		if tab, ok := u.state.ActiveTab(); ok && tab.Kind() == core.PaneLogs {
			u.sink.Push(core.PinLogsTab{TabID: tab.ID})
		} else if st, wt, ok := u.activeEditor(); ok && st.buf != nil {
			u.code.runAction(u, gtx, st, wt, a)
		}
	case keymap.DiffExpandAll:
		u.diffPaneHere().toggleExpandAll(u)
	case keymap.DiffZoomIn:
		u.zoomDiff(+1)
	case keymap.DiffZoomOut:
		u.zoomDiff(-1)
	case keymap.DiffZoomReset:
		u.zoomDiff(0)
	case keymap.DiffSoftWrap:
		u.toggleDiffWrap()
	case keymap.CompareCommits:
		d := u.diffPaneHere()
		u.startCompare(fileSource{number: d.pr, branch: d.branch})
	case keymap.ShowAllCommits:
		u.showAllCommits()
	case keymap.NextUnseen:
		u.diffPaneHere().jumpUnseen(1)
	case keymap.PreviousUnseen:
		u.diffPaneHere().jumpUnseen(-1)
	case keymap.ToggleUnified:
		d := u.diffPaneHere()
		d.setUnified(u, !d.unified)
	case keymap.CommentOnLines:
		if hasWorktree {
			u.diffPaneHere().commentOnHover(u, wt)
		}
	case keymap.DiffRevert:
		if hasWorktree {
			u.diffPaneHere().revertHere(u, wt)
		}
	case keymap.AgentBeside:
		if hasWorktree {
			u.toggleBeside(u.diffPaneHere(), wt)
		}
	case keymap.Outbox:
		u.openOutboxPopup()
	case keymap.SendBatch:
		if hasWorktree {
			u.openBatchSheet(wt, u.batchTargetHere(wt))
		}
	case keymap.ShowBatch:
		if hasWorktree {
			if t, ok := u.firstBatchThread(wt); ok {
				u.review.batch.cursor = t.ID
				u.revealThread(wt, t)
			}
		}
	case keymap.DiscardBatch:
		if hasWorktree {
			u.discardBatch(wt)
		}
	case keymap.MarkReviewed:
		_, _, tree := u.treeSourceFor(wt)
		switch {
		case !hasWorktree:
		case u.focusArea == areaPulls && u.prs.treeShown():
			u.prs.markSelectionAndMoveOn(u, wt)
		case tree && u.focusArea != areaCommit:
			u.markSelectedTreeReviewed(wt)
		default:
			u.markSelectedReviewed()
		}
	case keymap.FocusPane:
		u.focusArea = areaPane
		u.focusedTab = ""
	case keymap.HideActiveTool:
		u.hideActiveToolWindow()
	case keymap.ToggleConcierge:
		u.toggleConcierge()
	case keymap.AskConcierge:
		u.showConcierge()
	case keymap.ReviewProposal:
		u.reviewWaitingProposal()
	case keymap.HideAllTools:
		u.hideAllToolWindows()
	case keymap.ToggleTerminal:
		u.toggleTerminal(wt, hasWorktree)
	case keymap.Settings:
		u.openSettings()
	case keymap.CycleAppearance:
		u.cycleAppearance()
	default:
		for i, sa := range keymap.SelectSpaceActions {
			if sa == a && i < len(u.state.Spaces) {
				u.sink.Push(core.SelectSpace{ID: u.state.Spaces[i].ID})
			}
		}
		for i, ta := range keymap.SelectTabActions {
			if ta == a && hasWorktree && i < len(wt.Tabs) {
				u.selectTab(wt.Tabs[i].ID)
			}
		}
	}
}

func (u *UI) toolWindowKey(gtx layout.Context, id toolWindowID) {
	if u.overviewOpen() && u.sideOf(id).folded {
		u.overviewRailButton(id)
		return
	}
	switch {
	case !u.docks.shown(id):
		u.showToolWindow(id)
		u.focusToolWindow(gtx, id)
	case u.focusArea != toolWindows[id].area:
		u.focusToolWindow(gtx, id)
	default:
		u.hideToolWindow(id)
		u.focusArea = u.restArea()
		u.focusedTab = ""
	}
}

type fieldPlace struct {
	area   focusArea
	window toolWindowID
}

func (u *UI) textField(ed event.Tag, area focusArea) {
	if u.fields == nil {
		u.fields = map[event.Tag]fieldPlace{}
	}
	u.fields[ed] = fieldPlace{area, windowOfArea(area)}
}

func (u *UI) focusedField(gtx layout.Context) (event.Tag, fieldPlace) {
	for tag, place := range u.fieldsPrev {
		if gtx.Source.Focused(tag) {
			return tag, place
		}
	}
	return nil, fieldPlace{}
}

func (u *UI) focusToolWindow(gtx layout.Context, id toolWindowID) {
	u.focusArea = toolWindows[id].area
	u.lastToolWindow = id
	gtx.Execute(key.FocusCmd{Tag: &u.rootTag})
}

func (u *UI) activeAgent() (core.Agent, string, bool) {
	if u.panelInOverview() {
		ag, ok := u.state.AgentForPane(u.state.Overview.Selected)
		if !ok {
			return core.Agent{}, "", false
		}
		return ag, u.agentTitle(&ag), true
	}
	tab, ok := u.state.ActiveTab()
	if !ok || len(tab.Panes) == 0 {
		return core.Agent{}, "", false
	}
	ag, ok := u.state.AgentForPane(tab.Active().ID)
	if !ok {
		return core.Agent{}, "", false
	}
	return ag, u.agentTitle(&ag), true
}

func (u *UI) hideActiveToolWindow() {
	target := u.lastToolWindow
	if id := windowOfArea(u.focusArea); id != twNone {
		target = id
	}
	if !u.docks.shown(target) {
		target = twNone
		for id := twSpaces; id < twCount && target == twNone; id++ {
			if u.docks.shown(id) {
				target = id
			}
		}
	}
	if target == twNone {
		return
	}
	u.hideToolWindow(target)
	u.focusArea = areaPane
	u.focusedTab = ""
}

func (u *UI) toggleTerminal(wt core.Worktree, ok bool) {
	if !ok {
		return
	}
	for _, t := range wt.Tabs {
		if t.Kind() == core.PaneShell {
			if t.ID == wt.ActiveTabID {
				if u.previousTab != "" && u.previousTab != t.ID {
					u.selectTab(u.previousTab)
				}
				return
			}
			u.selectTab(t.ID)
			return
		}
	}
	u.newShellTab(wt, u.activeTabIn(wt))
}

func (u *UI) closeSpace(sp core.Space) {
	u.closeWorktrees(sp.Worktrees, core.CloseSpace{ID: sp.ID})
}

func (u *UI) pageFind(tab core.Tab) *findBar {
	switch tab.Kind() {
	case core.PaneDiff:
		return &u.diff.find.bar
	case core.PaneShip:
		if v, ok := u.diffHere(); ok && v != &u.diff {
			return &v.find.bar
		}
	case core.PanePR:
		return &u.prTab.find.bar
	case core.PaneEditor:
		return &u.code.state(tab.Active().ID).shown().find
	}
	return nil
}

func (u *UI) diffHere() (*diffPane, bool) {
	if _, ok := u.overview.filesWorktree(u); ok {
		if sc := u.shipSteps[homeOverviewShip]; sc != nil {
			return &sc.pane, true
		}
	}
	if v, _, card, ok := u.shipTabView(); ok && !u.overviewOpen() && v == core.ShipViewChanges && shipTabOpen(card) {
		if sc := u.shipSteps[homeShip]; sc != nil {
			return &sc.pane, true
		}
	}
	tab, ok := u.state.ActiveTab()
	return &u.diff, ok && tab.Kind() == core.PaneDiff
}

func (u *UI) diffPaneHere() *diffPane {
	v, _ := u.diffHere()
	return v
}

func (u *UI) openDiffFind(gtx layout.Context, v *diffPane) {
	if v.md.on {
		v.setRendered(u, false)
	}
	v.find.bar.openBar(gtx)
	if !u.overviewOpen() {
		u.focusArea = areaPane
	}
}

func (u *UI) openPageFind(gtx layout.Context, tab core.Tab, ok bool) {
	if !ok || len(tab.Panes) == 0 {
		return
	}
	if f := u.pageFind(tab); f != nil {
		if tab.Kind() == core.PaneDiff && u.diff.md.on {
			u.diff.setRendered(u, false)
		}
		f.openBar(gtx)
		u.focusArea = areaPane
	}
}
