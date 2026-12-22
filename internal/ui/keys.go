package ui

import (
	"maps"
	"slices"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/keytally"
	"github.com/ThreeDotsLabs/bento/internal/secureinput"
	"github.com/ThreeDotsLabs/bento/internal/ui/codeview"
	"github.com/ThreeDotsLabs/bento/internal/ui/findview"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/search"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
)

func (u *UI) Km() keymap.Keymap {
	preset, keys := u.state.Settings.KeymapPreset, u.state.Settings.Keybindings
	if !u.keymapSet || preset != u.keymapPreset || !maps.Equal(keys, u.keymapKeys) {
		u.keymapSet, u.keymapPreset, u.keymapKeys = true, preset, maps.Clone(keys)
		u.keymapCache = keymap.Resolve(preset, keys)
	}
	return u.keymapCache
}

func (u *UI) Hint(a keymap.Action) string { return u.Km().Hint(a) }

func (u *UI) Scopes() []keymap.Scope {
	switch u.focusArea {
	case uiview.AreaSpaces:
		if u.SpacesSelWorktree && u.SpacesSelFile == "" {
			return []keymap.Scope{keymap.Worktrees, keymap.Spaces, keymap.Trees, keymap.Outlines}
		}
		return []keymap.Scope{keymap.Spaces, keymap.Trees, keymap.Outlines}
	case uiview.AreaAgents:
		return []keymap.Scope{keymap.Agents, keymap.Outlines}
	case uiview.AreaCommit:
		return []keymap.Scope{keymap.CommitWindow, keymap.Trees, keymap.Outlines}
	case uiview.AreaPulls, uiview.AreaBranch:
		return []keymap.Scope{keymap.PullsWindow, keymap.Trees, keymap.Outlines}
	case uiview.AreaFiles:
		return []keymap.Scope{keymap.Trees}
	case uiview.AreaConcierge, uiview.AreaFind, uiview.AreaCompose:
		return nil
	case uiview.AreaTerminal:
		return []keymap.Scope{keymap.Terminal, keymap.Pane}
	case uiview.AreaOverview:
		return u.Overview.Scopes(&u.WindowView)
	}
	if tab, ok := u.state.ActiveTab(); ok && (tab.Kind() == core.PaneDiff || tab.Kind() == core.PaneCommit) {
		return []keymap.Scope{keymap.Pane, keymap.Diff}
	}
	if v, _, card, ok := u.ShipTabView(); ok && (v == core.ShipViewChanges || uiview.ShipTabOpen(card) && v != core.ShipViewTerminal) {
		return []keymap.Scope{keymap.Pane, keymap.Ship, keymap.Diff}
	}
	if tab, ok := u.state.ActiveTab(); ok && tab.Kind() == core.PaneShip {
		return []keymap.Scope{keymap.Pane, keymap.Ship}
	}
	if tab, ok := u.state.ActiveTab(); ok && tab.Kind() == core.PaneEditor {
		if codeview.IsMarkdownPath(tab.Active().Path) {
			return []keymap.Scope{keymap.Pane, keymap.Editor, keymap.Markdown}
		}
		return []keymap.Scope{keymap.Pane, keymap.Editor}
	}
	return []keymap.Scope{keymap.Pane}
}

func (u *UI) handleKeys(gtx layout.Context) {
	km := u.Km()
	u.notePaneCame()
	if id := u.backPending; id != uiview.TwNone {
		u.backPending = uiview.TwNone
		u.FocusToolWindow(gtx, id)
	}
	u.keyListStop(gtx)
	u.keyControlEsc(gtx)
	var field event.Tag
	var place fieldPlace
	if u.leaveField {
		u.leaveField = false
		gtx.Execute(key.FocusCmd{Tag: &u.rootTag})
		u.askRefocus()
	} else {
		field, place = u.focusedField(gtx)
	}
	u.inField = field != nil
	if field != nil && u.Modal() == "" && place.area != u.focusArea && !u.OverviewInside() {
		u.focusArea = place.area
		if place.window != uiview.TwNone {
			u.lastToolWindow = place.window
		}
	}
	if u.Commit.FocusMessage && field == nil {
		field, place = &u.Commit.Message, fieldPlace{area: uiview.AreaCommit, window: uiview.TwCommit}
	}
	onToolControl := field == nil && (u.toolWindowTab(gtx) || u.rowButtonKeys(gtx))
	if u.focusArea != uiview.AreaPane && u.focusArea != uiview.AreaConcierge && u.focusArea != uiview.AreaTerminal && u.Modal() == "" && field == nil && !onToolControl && !gtx.Source.Focused(&u.rootTag) && !u.OverviewInside() && !u.balloonKeys.holds() {
		gtx.Execute(key.FocusCmd{Tag: &u.rootTag})
	}
	esc := key.Filter{Name: key.NameEscape}
	if d := u.DiffPaneHere(); !u.drag.active && !u.main.tabs.drag.moving && !u.terminal.tabs.drag.moving && u.Modal() == "" && !u.AnyMenuOpen() && !u.findBarOpen() && !d.TextSel.On && !d.Md.TextSel.On && !u.Prs.Hist.Comparing && !u.Br.Hist.Comparing {
		esc.Focus = &u.rootTag
		if field != nil && place.area != uiview.AreaPane {
			esc.Focus = field
		}
	}
	if u.signInTermLive() {
		esc.Focus = &u.rootTag
	}
	if u.Kit.PinnedTip != nil && u.Modal() == "" {
		esc.Focus = nil
	}
	kf := &u.keyFilters
	filters := append(kf.frame[:0], key.FocusFilter{Target: &u.rootTag}, esc, key.Filter{Name: key.NameShift, Optional: key.ModShift})
	defer func() { kf.frame = filters[:0] }()
	u.checkPrefix(field != nil)
	u.prefix.eatEdit = false
	prefixRoot := field == nil && !u.shellHasKeys() && !keymap.TextOwns(km.PrefixChord())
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
	kf.root = kf.root[:0]
	u.noteFullScreen(gtx)
	typing := u.typing(gtx, field)
	closeUndo := u.trackCloseUndo(gtx, field)
	u.followMenuUndoClose(gtx.Now)
	selecting := u.selectionHasKeys(gtx)
	u.sheetKeys = u.Modal() == "sheet" && field == nil && !u.startSheetOpen() && !u.usageTab.SheetOpen() && u.FocusInTopScope(gtx)
	for _, f := range u.chordFilters(km, selecting) {
		if (field != nil || u.DiffEditFocused()) && isArrow(f.Name) {
			continue
		}
		if typing && isTextChord(f) && !(closeUndo && u.isUndoCloseFilter(f)) {
			continue
		}
		if typing && leftToField(km, f, fieldLeaves) {
			continue
		}
		if (u.EditorFocused() || u.DiffEditFocused()) && leftToField(km, f, textLeaves) {
			continue
		}
		if f.Required == 0 && !keysListKey(km, f) && !menuKeyFilter(km, f) {
			f.Focus = &u.rootTag
		}
		kf.root = append(kf.root, f)
	}
	filters = append(filters, kf.boxedRoot()...)
	filters = append(filters, u.navFilters()...)
	filters = append(filters, u.resizeFilters(gtx)...)
	filters = append(filters, u.vimListFilters()...)
	if u.OverviewOpen() && u.VimOn() {
		filters = append(filters, key.Filter{Name: "K", Required: key.ModAlt}, key.Filter{Name: "J", Required: key.ModAlt})
	}
	if field == nil && u.Modal() == "" {
		if _, _, ok := u.focusedTreeFilter(); ok || u.pullsListKeys() {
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
		if ed, edit := ev.(key.EditEvent); edit && u.typeEditIntoAgent(ed, gtx.Now) {
			continue
		}
		e, ok := ev.(key.Event)
		u.keyRepeat = ok && e.Repeat
		if ok {
			u.SeenKey(e)
		}
		if ok && e.State == key.Press && !e.Repeat {
			u.keyAnswered = ""
		}
		if ok && e.Name == key.NameShift && e.State == key.Release {
			u.shifts.release()
		}
		if ok && u.OverviewOpen() {
			u.Overview.Arrival.KeyEvent(e, gtx.Now)
			u.Overview.Arrival.HeldOnTheWay(u.state.InFront(), e, gtx.Now)
		}
		if !ok || e.State != key.Press {
			continue
		}
		if u.keyAfterTypedIn(e, gtx.Now) {
			continue
		}
		e = km.InsertAsCopy(e)
		u.keyAt = gtx.Now
		u.line.keyCame(e.Name)
		if u.resizeKey(e) {
			continue
		}
		if e.Name != key.NameShift {
			u.shifts.other()
		}
		if u.Modal() == "" && u.PrefixKey(gtx, e, u.Scopes(), func(a keymap.Action) { u.RunAction(gtx, a, analytics.Shortcut) }) {
			continue
		}
		switch {
		case prefixRoot && u.ArmPrefix(gtx, e, u.Scopes()):
		case e.Name == key.NameEscape && e.Modifiers == 0:
			u.Escape()
		case e.Name == key.NameShift:
			if u.shifts.press(gtx.Now, u.typedMark(field)) && u.Modal() == "" {
				u.RunAction(gtx, keymap.SearchEverywhere, analytics.Shortcut)
			}
		default:
			if u.popup.Kind == uiview.PopupHistory && km.Chord(keymap.NotificationHistory).Matches(e) {
				u.ClosePopup()
				continue
			}
			if u.popup.Kind == uiview.PopupKeys && keysListChord(km, e) {
				u.dismissPopup()
				continue
			}
			if u.popup.Kind == uiview.PopupForwards && km.Chord(keymap.ForwardingPanel).Matches(e) {
				u.dismissPopup()
				continue
			}
			if u.popup.Kind == uiview.PopupInfo && (km.Chord(keymap.AgentInfo).Matches(e) || km.Chord(keymap.AgentInfoInEditor).Matches(e)) {
				u.dismissPopup()
				continue
			}
			if u.popup.Kind == uiview.PopupSwitcher && km.Chord(keymap.Switcher).Matches(e) {
				u.popup.stepSwitcher(+1)
				continue
			}
			if u.popup.Kind == uiview.PopupSwitcher && km.Chord(keymap.SwitcherBack).Matches(e) {
				u.popup.stepSwitcher(-1)
				continue
			}
			if u.openRecentNumber(e) || u.openSwitcherNumber(e) || u.popupDigit(gtx, e) {
				continue
			}
			if a, ok := matchActions(km, e, selectionActions); ok && selecting {
				u.RunAction(gtx, a, analytics.Shortcut)
				continue
			}
			if u.Modal() == "sheet" && u.foldSheetForChord(km, e) {
			} else if u.Modal() == "sheet" && u.sheetChord(km, e) {
				continue
			} else if u.closesWindowByChord(km, e) {
				u.Escape()
				continue
			} else if u.Modal() != "" {
				continue
			}
			if u.OverviewVimLine(e) {
				continue
			}
			if u.focusArea == uiview.AreaAgents {
				u.Agents.KeyUsed(gtx.Now)
			}
			if u.focusArea == uiview.AreaFiles {
				u.files.hide.keyAt = gtx.Now
			}
			if v, a, ok := u.diffCaretKey(km, e); ok {
				u.CountAction(a, analytics.Shortcut)
				v.CaretAction(&u.CodeView, a)
			} else if a, ok := matchActions(km, e, u.pageActions(selecting)); ok {
				u.RunAction(gtx, a, analytics.Shortcut)
			} else if a, ok := km.Match(e, u.Scopes()...); ok {
				u.RunAction(gtx, a, analytics.Shortcut)
			} else if u.fileDragSpace(e) {
			} else if u.vimListKey(gtx, e) {
			} else if !u.navigate(e) {
				u.typeIntoTree(gtx, e)
			}
		}
	}
}

func (u *UI) closesWindowByChord(km keymap.Keymap, e key.Event) bool {
	if !km.Chord(keymap.CloseTab).Matches(e) || u.Settings.Capturing {
		return false
	}
	return u.dialog.kind == uiview.DialogSettings || u.dialog.kind == uiview.DialogSpaceSettings || u.popup.Kind == uiview.PopupInfo
}

var sheetKeeps = []keymap.Action{keymap.ShipApprove, keymap.ShipSendBack, keymap.ShipSendBackNote}

var sheetPresses = []keymap.Action{keymap.ShipApprove, keymap.ShipSendBack}

func (u *UI) sheetChord(km keymap.Keymap, e key.Event) bool {
	if !u.sheetKeys {
		return false
	}
	a, ok := km.Match(e, keymap.Ship)
	if !ok || a != keymap.ShipApprove && a != keymap.ShipSendBack {
		return false
	}
	return u.SheetChord(a == keymap.ShipSendBack)
}

func (u *UI) foldSheetForChord(km keymap.Keymap, e key.Event) bool {
	if u.startSheetOpen() || u.usageTab.SheetOpen() {
		return false
	}
	a, ok := km.Match(e, u.Scopes()...)
	if !ok || slices.Contains(sheetKeeps, a) {
		return false
	}
	return u.CloseSheet()
}

var keysListActions = []keymap.Action{keymap.KeyboardShortcuts, keymap.KeyboardShortcutsKey}

func keysListKey(km keymap.Keymap, f key.Filter) bool {
	for _, a := range keysListActions {
		if c := km.Chord(a); !c.IsZero() && !c.Prefix && f.Name == c.Name && f.Required == c.Mods {
			return true
		}
	}
	return false
}

func keysListChord(km keymap.Keymap, e key.Event) bool {
	for _, a := range keysListActions {
		if c := km.Chord(a); !c.IsZero() && c.Matches(e) {
			return true
		}
	}
	return false
}

var overviewFilesActions = []keymap.Action{keymap.FindInPage, keymap.EditCopy, keymap.EditSelectAll}

var selectionActions = []keymap.Action{keymap.EditCopy, keymap.EditSelectAll}

var agentsListActions = []keymap.Action{keymap.AgentInfo}

func (u *UI) pageActions(selecting bool) []keymap.Action {
	if u.focusArea == uiview.AreaOverview {
		if _, ok := u.Overview.FilesWorktree(&u.WindowView); ok {
			return overviewFilesActions
		}
	}
	if selecting {
		return selectionActions
	}
	if u.focusArea == uiview.AreaAgents && u.Agents.HeadOn(&u.WindowView) == "" {
		return agentsListActions
	}
	return nil
}

func (u *UI) selectionHasKeys(gtx layout.Context) bool {
	return u.md.HasKeyboard(gtx) || u.noticeSelectedText(gtx) != ""
}

func matchActions(km keymap.Keymap, e key.Event, actions []keymap.Action) (keymap.Action, bool) {
	for _, a := range actions {
		if km.Chord(a).Matches(e) {
			return a, true
		}
	}
	return "", false
}

func (u *UI) chordFilters(km keymap.Keymap, selecting bool) []key.Filter {
	kf := &u.keyFilters
	if kf.shadow == nil {
		kf.shadow, kf.allowed = map[keymap.Chord]bool{}, map[keymap.Scope]bool{}
	}
	clear(kf.shadow)
	clear(kf.allowed)
	shadow, allowed := kf.shadow, kf.allowed
	if u.terminalHasKeys() {
		for _, info := range keymap.Actions {
			if info.Scope != keymap.Terminal && !u.keyIsThePrograms(info.ID) {
				continue
			}
			if c := km.Chord(info.ID); !c.IsZero() {
				shadow[c] = true
			}
		}
	}
	if st, _, ok := u.ActiveEditor(); ok && u.EditorFocused() {
		scopes := codeview.EditorScopes(st)
		for _, info := range keymap.Actions {
			if !slices.Contains(scopes, info.Scope) {
				continue
			}
			if c := km.Chord(info.ID); !c.IsZero() {
				shadow[c] = true
			}
		}
	}
	if u.DiffEditFocused() {
		for a := range codeview.DiffEditActions {
			if c := km.Chord(a); !c.IsZero() {
				shadow[c] = true
			}
		}
	}
	if u.OverviewOpen() && u.review.Composer.Open {
		if c := km.Chord(keymap.OverviewDone); !c.IsZero() {
			shadow[c] = true
		}
	}
	allowed[keymap.Global] = true
	for _, s := range u.Scopes() {
		allowed[s] = true
	}
	filters := kf.chords[:0]
	for _, a := range u.pageActions(selecting) {
		if c := km.Chord(a); !shadow[c] || selecting {
			filters = c.AppendFilters(filters)
		}
	}
	if _, ok := u.diffCaretHere(); ok {
		for _, a := range codeview.DiffCaretActions() {
			if c := km.Chord(a); !shadow[c] {
				filters = c.AppendFilters(filters)
			}
		}
	}
	for _, info := range keymap.Actions {
		if !allowed[info.Scope] || info.ID == keymap.Prefix {
			continue
		}
		if info.ID == keymap.UndoClose && (u.closeUndo.notice == "" || u.closeUndo.typed || u.closeUndo.inText) && !u.spacesUndoArmed() {
			continue
		}
		c := km.Chord(info.ID)
		if c.IsZero() || shadow[c] {
			continue
		}
		filters = c.AppendFilters(filters)
	}
	if u.sheetKeys && !allowed[keymap.Ship] {
		for _, a := range sheetPresses {
			if c := km.Chord(a); !c.IsZero() {
				filters = c.AppendFilters(filters)
			}
		}
	}
	if c := km.Chord(keymap.EditCopy); keymap.Current() == keymap.PC && asksFor(filters, c) {
		filters = append(filters, keymap.InsertCopyFilter())
	}
	kf.chords = filters
	return filters
}

func asksFor(filters []key.Filter, c keymap.Chord) bool {
	if c.IsZero() || c.Prefix {
		return false
	}
	for _, f := range filters {
		if f.Name == c.Name && f.Required == c.Mods {
			return true
		}
	}
	return false
}

type keyFilters struct {
	shadow                  map[keymap.Chord]bool
	allowed                 map[keymap.Scope]bool
	chords, root, boxedFrom []key.Filter
	boxed                   []event.Filter
	frame                   []event.Filter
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

func (u *UI) MatchInText(e key.Event, scopes ...keymap.Scope) (keymap.Action, bool) {
	a, ok := u.PaneMatch(e, scopes...)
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
		return f.Required.Contain(keymap.Shortcut()) && f.Required&^(keymap.Shortcut()|key.ModShift) == 0
	case "X", "C", "V", "A":
		return f.Required == keymap.Shortcut()
	case keymap.NameInsert:
		return f.Required == key.ModCtrl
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
	if v, _, card, ok := u.ShipTabView(); ok && v == core.ShipViewTerminal {
		return u.Term.State(card.Caller).HadKeys
	}
	switch tab.Kind() {
	case core.PaneDiff, core.PanePR, core.PaneEditor, core.PanePerf, core.PaneUsage, core.PaneWhatsNew, core.PaneFeedback, core.PaneSandboxes, core.PanePushed, core.PaneShip, core.PaneGitHub, core.PaneRemEnv, core.PaneCommit:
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
	if st, _, ok := u.ActiveEditor(); ok && u.EditorFocused() && st.Buf != nil {
		return st.Buf.Version()
	}
	if st := u.diff.Edit.St; st != nil && st.Buf != nil && u.DiffEditFocused() {
		return st.Buf.Version()
	}
	return 0
}

func (u *UI) Modal() string {
	switch {
	case u.state.StoppingAll != nil:
		return "stopping"
	case u.quitWait != nil && u.dialog.kind == uiview.DialogNone:
		return "quit-wait"
	case u.signInSheetOpen(), u.planSignInSheetOpen():
		return "sign-in"
	case u.dialog.kind != uiview.DialogNone:
		return "dialog"
	case u.rename.kind != uiview.RenameNone:
		return "rename"
	case u.popup.Kind != uiview.PopupNone:
		return "popup"
	}
	if _, ok := u.LargeCard(); ok || u.startSheetOpen() || u.usageTab.SheetOpen() {
		return "sheet"
	}
	return ""
}

func (u *UI) Escape() {
	switch {
	case u.quitWait != nil && u.dialog.kind == uiview.DialogNone:
		u.DontQuit()
	case u.signInEscape():
	case u.planSignInEscape():
	case u.remEnvSheetEscape():
	case u.drag.cancel(u):
	case u.fileDrag.cancel(u.now):
	case u.whatsNew.big != "" && u.Modal() == "":
		u.whatsNew.big = ""
	case u.main.tabs.drag.cancel():
	case u.terminal.tabs.drag.cancel():
	case u.Spaces.CancelDrag():
	case u.CancelSettingsDrag():
	case u.popup.Kind == uiview.PopupFindInFiles && u.CancelFindDrag():
	case u.Kit.UnpinTip():
	case u.clearMenuFilter():
	case u.dismissMenus():
	case u.popup.review != nil && u.popup.review.Run.Running():
	case u.popup.clearRecentQuery():
	case u.popup.clearKeysQuery():
	case u.popup.leaveAgentLevel():
	case u.popup.task != nil && u.popup.task.closeBaseList():
	case u.leaveTaskField():
	case u.backToOverviewNew():
	case u.popup.Kind == uiview.PopupFindInFiles && u.FindCloseCombos():
	case u.leaveRowButton():
	case u.popup.Kind == uiview.PopupUsage && u.DropMoveAsk():
	case u.popup.Kind == uiview.PopupHistory:
		u.ClosePopup()
	case u.popup.newf != nil:
		area := u.popup.newf.area
		u.ClosePopup()
		u.focusArea = area
	case u.leaveForwardField():
	case u.popup.Kind != uiview.PopupNone:
		u.dismissPopup()
	case u.feedbackEscape():
	case u.Settings.Capturing:
		u.Settings.Capturing = false
	case u.CloseIconPicker():
	case u.rename.kind != uiview.RenameNone:
		u.endRename()
	case u.dialog.closeCombos():
	case u.dialog.kind == uiview.DialogSettings && u.Settings.Page == uiview.PageAccounts && u.CloseAccountSheet():
	case u.dialog.kind == uiview.DialogSettings && u.CloseMCPSwitchSheet():
	case u.SheetEscape():
	case u.CloseToolsPanel():
	case u.dialog.kind == uiview.DialogSandboxMove:
		u.CancelSandboxMove()
	case u.SettingsOpen() && u.ClearSettingsSearch():
	case u.settingsBack():
	case u.PrStopCreate():
	case u.dialog.kind != uiview.DialogNone:
		u.CloseDialog()
	case u.cancelStartSheet():
	case u.usageTab.CloseSheet():
	case u.CloseSheet():
	case u.closeRowPanels():
	case u.FindCloseLists():
	case u.Br.Base.CloseCombo():
	case u.closeTreeFilter():
	case u.closeFindBar():
	case u.clearTerminalSelection():
	case u.cancelCompare():
	case u.ClearDiffSelection():
	case u.endCutInTree():
	case u.clearMultiSelection():
	case u.OverviewEscape():
	case u.focusArea == uiview.AreaTerminal:
		u.terminal.focusedTab = ""
	case u.focusArea != uiview.AreaPane:
		u.focusArea = uiview.AreaPane
		u.main.focusedTab = ""
		u.leaveField = true
	default:
		if id := u.paneBackTo(); id != uiview.TwNone {
			u.backPending = id
			return
		}
		u.main.focusedTab = ""
	}
}

func (u *UI) menuButtonKeys(gtx layout.Context) {
	if u.AnyMenuOpen() {
		return
	}
	for _, m := range u.openMenus {
		m.ButtonKeys(gtx, &u.Menus)
	}
}

func (u *UI) menuKeys(gtx layout.Context) {
	var open *menus.Menu
	for _, m := range u.openMenus {
		if m.Area.Active() {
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
	if open.FilterHint == "" {
		filters = append(filters, key.Filter{Name: key.NameSpace})
	}
	if open.Numbered {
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
		if open.Numbered && len(e.Name) == 1 && (e.Name >= "1" && e.Name <= "9" || e.Name == newWorktreeLetter) && e.Modifiers == 0 {
			open.Pick(string(e.Name))
			continue
		}
		switch e.Name {
		case key.NameDownArrow:
			open.Move(+1)
		case key.NameUpArrow:
			open.Move(-1)
		case key.NameRightArrow:
			open.Enter()
		case key.NameLeftArrow:
			open.Leave()
		case key.NameReturn, key.NameSpace:
			open.Confirm()
		}
	}
}

func (u *UI) AnyMenuOpen() bool {
	for _, m := range u.openMenus {
		if m.Area.Active() {
			return true
		}
	}
	return false
}

func (u *UI) dismissMenus() bool {
	closed := false
	for _, m := range u.openMenus {
		if m.Area.Active() {
			m.Area.Dismiss()
			closed = true
		}
	}
	return closed
}

func (u *UI) closeMenusUnderOverlay(window []*menus.Menu) {
	if m := u.Modal(); m == "" || m == "rename" {
		return
	}
	for _, m := range window {
		if m.Area.Active() && !u.popup.info.owns(m) && !u.popup.fwd.owns(m) {
			m.Area.Dismiss()
		}
	}
}

func (u *UI) findBarOpen() bool {
	tab, ok := u.keyTab()
	if !ok || len(tab.Panes) == 0 {
		return false
	}
	if f := u.pageFind(tab); f != nil {
		return f.Open
	}
	st, ok := u.Term.Tags[tab.Active().ID]
	return ok && st.Find.Open
}

func (u *UI) closeFindBar() bool {
	tab, ok := u.keyTab()
	if !ok || len(tab.Panes) == 0 {
		return false
	}
	if f := u.pageFind(tab); f != nil {
		if !f.Open {
			return false
		}
		u.CloseBar(f)
		if tab.Kind() == core.PaneEditor {
			u.Code.State(tab.Active().ID).Shown().Matches = nil
			u.focusArea = uiview.AreaPane
			u.askRefocus()
		}
		return true
	}
	st := u.Term.State(tab.Active().ID)
	if !st.Find.Open {
		return false
	}
	u.CloseBar(&st.Find)
	u.Term.Refocus = tab.Active().ID
	return true
}

func (u *UI) clearTerminalSelection() bool {
	tab, ok := u.keyTab()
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

func (u *UI) ZoomDiff(step int) {
	if step == 0 {
		u.sink.Push(core.SetDiffFontSize{})
		return
	}
	u.sink.Push(core.SetDiffFontSize{Size: float64(u.DiffFontSize()) + float64(step)})
}

func (u *UI) ToggleDiffWrap() {
	u.sink.Push(core.SetDiffWrap{On: !u.state.Settings.DiffWrap})
}

func (u *UI) ZoomTerminal(step int) {
	if step == 0 {
		u.sink.Push(core.SetTerminalFontSize{})
		return
	}
	u.sink.Push(core.SetTerminalFontSize{Size: float64(u.TerminalFontSize()) + float64(step)})
}

func (u *UI) InterfaceZoom() int {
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
	u.sink.Push(core.SetInterfaceZoom{Percent: u.InterfaceZoom() + step*core.InterfaceZoomStep})
}

func (u *UI) ChoseAction(a keymap.Action) { u.CountAction(a, analytics.Menu) }

func (u *UI) CountAction(a keymap.Action, how analytics.How) {
	u.analytics.Action(a, how)
	u.knowsKeys(a)
	way := keytally.Hand
	if how == analytics.Shortcut {
		way = keytally.Key
	}
	u.countUse(a, way)
}

func (u *UI) CountByHand(a keymap.Action) {
	u.knowsKeys(a)
	u.countUse(a, keytally.Hand)
}

func (u *UI) ShareClick(a keymap.Action) { u.analytics.Action(a, analytics.Click) }

func (u *UI) CountMenuBar(a keymap.Action, byKey bool) {
	u.knowsKeys(a)
	way := keytally.Hand
	if byKey {
		way = keytally.Key
	}
	u.countUse(a, way)
}

func (u *UI) countListRun(a keymap.Action) {
	u.analytics.Action(a, analytics.FindAction)
	u.countUse(a, keytally.List)
}

func (u *UI) countUse(a keymap.Action, way keytally.Way) {
	if err := u.keys.Use(a, way, u.now); err != nil {
		u.keysErr = err
	}
	if way == keytally.Hand {
		u.maybeKeyTip(a)
	}
}

func (u *UI) SetKeyTally(s keytally.Store) error {
	k, err := keytally.LoadKeeper(s)
	u.keys = k
	return err
}

func (u *UI) KeyTallyErr() error {
	err := u.keysErr
	u.keysErr = nil
	return err
}

func (u *UI) RunAction(gtx layout.Context, a keymap.Action, how analytics.How) {
	u.CountAction(a, how)
	u.actionHow = how
	u.doAction(gtx, a)
}

func (u *UI) doAction(gtx layout.Context, a keymap.Action) {
	if u.focusArea == uiview.AreaTerminal && u.Modal() == "" && u.terminalAction(gtx, a) {
		return
	}
	if a == keymap.ToggleOverview {
		u.ToggleOverview()
		return
	}
	if a == keymap.ShipSendBackNote {
		if card, ok := u.sendBackCardHere(); ok {
			u.OpenSendBack(card)
		}
		return
	}
	stays := false
	if u.OverviewOpen() || u.Overview.Opening {
		if a == keymap.ShipApprove || a == keymap.ShipSendBack || a == keymap.OverviewDone && u.Overview.FrontAsks(&u.WindowView) {
			u.Overview.Decide(&u.WindowView, gtx, a == keymap.ShipSendBack)
			return
		}
		if u.Overview.FilesAction(&u.WindowView, a) || u.RunOverviewAction(a) {
			return
		}
		selection := slices.Contains(selectionActions, a) && u.selectionHasKeys(gtx)
		stays = selection || windowview.OverviewKeeps(a) || u.Overview.KeepsInFiles(&u.WindowView, a) || u.DockKeeps(a)
		if !stays {
			u.CloseOverview()
		}
	}
	if gitChords[a] {
		if sp, ok := u.ActiveNoGit(); ok {
			u.sayNoGit(sp)
			return
		}
	}
	if v, wt, card, ok := u.ShipTabView(); ok && !u.OverviewOpen() && v == core.ShipViewChanges && uiview.ShipTabOpen(card) && u.ShipStepPaneShown(uiview.HomeShip, card) {
		if info, ok := keymap.Lookup(a); ok && info.Scope == keymap.Diff && a != keymap.MarkReviewed {
			if a == keymap.CommentOnLines && !u.NoteOnPreviewSelection(gtx) {
				u.NoteOnHoveredStep(wt, card, v)
			}
			return
		}
	}
	if v, wt, card, ok := u.ShipTabView(); ok && !u.OverviewOpen() && v == core.ShipViewChanges && uiview.ShipTabOpen(card) && u.ShipChangesAction(a, wt) {
		return
	}
	if v, wt, card, ok := u.ShipTabView(); ok && !u.OverviewOpen() && v != core.ShipViewChanges && v != core.ShipViewTerminal && uiview.ShipTabOpen(card) {
		if info, ok := keymap.Lookup(a); ok && info.Scope == keymap.Diff {
			if a == keymap.CommentOnLines && !u.NoteOnPreviewSelection(gtx) {
				u.NoteOnHoveredStep(wt, card, v)
			}
			return
		}
	}
	wt, hasWorktree := u.state.ActiveWorktree()
	if stays {
		wt, hasWorktree = u.DockWorktree()
	}
	if w, ok := u.Overview.FilesWorktree(&u.WindowView); ok {
		wt, hasWorktree = w, true
	}
	tab, hasTab := u.state.ActiveTab()
	sp, hasSpace := u.state.Space(u.state.ActiveSpaceID)
	if stays && u.focusArea == uiview.AreaSpaces {
		s, w := u.SpacesChosen()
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
		u.ZoomTerminal(1)
	case keymap.TerminalZoomOut:
		u.ZoomTerminal(-1)
	case keymap.TerminalZoomReset:
		u.ZoomTerminal(0)
	case keymap.ZoomInterfaceIn:
		u.zoomInterface(1)
	case keymap.ZoomInterfaceOut:
		u.zoomInterface(-1)
	case keymap.ZoomInterfaceReset:
		u.zoomInterface(0)
	case keymap.TerminalPageUp, keymap.TerminalPageDown, keymap.TerminalToTop, keymap.TerminalToBottom:
		u.Term.ScrollActive(&u.WindowView, a)
	case keymap.NewSpace:
		u.OpenNewSpaceSheet()
	case keymap.ShowRemEnvs:
		u.OpenSettingsAt(uiview.PageRemEnvs)
	case keymap.ShowRemovedWorktrees:
		u.OpenRemovedWorktrees()
	case keymap.AddRemEnv:
		u.OpenAddRemEnv()
	case keymap.RemoveRemEnv:
		if h, ok := u.activeRemEnv(); ok {
			u.askRemoveRemEnv(h)
		}
	case keymap.UpdateRemEnv:
		if why := u.ActionWhy(a); why != "" {
			u.notifyRefused(why)
		} else if h, ok := u.activeRemEnv(); ok && u.remEnvUpdateDue(h) {
			u.askUpdateRemEnv(h)
		}
	case keymap.UpdateRemEnvs:
		u.offerRemEnvUpdates()
	case keymap.ChangeRemEnvFolder:
		if why := u.ActionWhy(a); why != "" {
			u.notifyRefused(why)
		} else if h, ok := u.activeRemEnv(); ok && remEnvFolderGrey(h) == "" {
			u.OpenRemEnvFolder(h)
		}
	case keymap.RemoveRemEnvServer:
		if why := u.ActionWhy(a); why != "" {
			u.notifyRefused(why)
		} else if h, ok := u.activeRemEnv(); ok {
			u.askRemoveRemEnvServer(h)
		}
	case keymap.ShowRemEnvConversations:
		if h, ok := u.activeRemEnv(); ok && h.Revision != 0 {
			u.OpenRemEnvConversations(h)
		}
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
	case keymap.SplitPane:
		if hasTab {
			u.SplitAlong(tab.Active().ID)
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
			u.sink.Push(u.ClosePaneCmd(tab.Active().ID))
		}
	case keymap.SendPrefix:
		u.sendPrefix()
	case keymap.RenameSpace:
		if u.renameTreeSelection() {
			break
		}
		if hasSpace {
			u.StartRename(uiview.RenameSpace, sp.ID, sp.Name)
		}
	case keymap.SpaceSettings, keymap.SpaceSettingsInSpaces:
		if hasSpace {
			u.OpenSpaceSettingsOn(sp, uiview.SpaceTabOverview)
		}
	case keymap.MoveSpaceUp, keymap.MoveSpaceDown:
		delta := -1
		if a == keymap.MoveSpaceDown {
			delta = 1
		}
		if u.focusArea == uiview.AreaSpaces {
			u.moveSpacesCursorRow(delta)
			break
		}
		if hasSpace {
			u.WindowView.MoveSpace(&sp, delta)
		}
	case keymap.DeleteSelected:
		if p, ok := u.scratchSelPath(); ok {
			u.DeleteScratch(p)
			break
		}
		if u.SpacesSelFile == windowview.ScratchesSel {
			break
		}
		if u.deleteTreeSelection() {
			break
		}
		if sel := u.SelectedWorktrees(); len(sel) > 0 {
			if wts, ok := u.allFromBento(sel); ok {
				u.askRemoveFromBento(wts)
				break
			}
			u.ConfirmRemoveWorktrees("", sel)
			break
		}
		if hasSpace && u.SpacesSelWorktree && hasWorktree {
			u.RemoveWorktree(sp, wt)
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
		u.newWorktreeKey(sp, hasSpace)
	case keymap.StartWork:
		u.openStartAsk()
	case keymap.OpenLink:
		u.openLinkAsk()
	case keymap.OpenUsage:
		u.sink.Push(core.OpenUsageTab{})
	case keymap.WhatsNew:
		u.sink.Push(core.OpenWhatsNew{})
	case keymap.StartBudgetWhile:
		u.OpenWhileSheet()
	case keymap.EndBudgetWhile:
		if u.state.While != nil {
			u.sink.Push(core.EndBudgetWhile{})
		}
	case keymap.MoveChanges:
		if hasSpace && hasWorktree && !wt.Removing {
			u.openMoveChanges(wt, nil)
		}
	case keymap.RemoveWorktree:
		if hasSpace && hasWorktree {
			u.RemoveWorktree(sp, wt)
		}
	case keymap.CopyWorktreePath:
		if _, _, paths, ok := u.treeFiles(); ok && u.focusArea == uiview.AreaSpaces {
			uiview.CopyText(gtx, strings.Join(paths, "\n"))
		} else if sel := u.SelectedWorktrees(); len(sel) > 0 {
			uiview.CopyText(gtx, windowview.WorktreePaths(sel))
		} else if hasWorktree {
			uiview.CopyText(gtx, wt.Path)
		}
	case keymap.NewTab:
		switch {
		case hasWorktree:
			u.openNewTabChooser()
		case len(u.state.Spaces) == 0:
			u.OpenOverviewNewTab()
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
			u.CloseTab(tab)
		} else if _, _, ok := u.state.CreationInFront(); ok {
			u.sink.Push(core.NavigateBack{})
		}
	case keymap.CloseTabNow:
		if hasTab && len(tab.Panes) > 1 {
			u.sink.Push(core.ClosePane{PaneID: tab.Active().ID, Now: true})
		} else if hasTab {
			u.CloseTabNow(tab)
		}
	case keymap.ReopenClosedTab:
		u.reopenClosedTab()
	case keymap.UndoClose:
		u.undoCloseKey(gtx.Now)
	case keymap.CloseAllTabs:
		if hasWorktree {
			u.CloseAllTabs(wt)
		}
	case keymap.RenameWorktree:
		if wsp, ok := u.state.SpaceOfWorktree(wt.ID); hasWorktree && ok {
			u.StartWorktreeRename(wsp, wt)
		}
	case keymap.RenameTab:
		if hasTab {
			u.StartRename(uiview.RenameTab, tab.ID, tab.Title)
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
			u.SelectTab(wt.Tabs[(idx+step+len(wt.Tabs))%len(wt.Tabs)].ID)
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
		if sel := u.SelectedAgents(); len(sel) > 0 {
			u.CloseAgents(sel)
		} else if ag, _, ok := u.ActiveAgent(); ok {
			u.sink.Push(core.KillAgent{ID: ag.ID})
		}
	case keymap.KillAgentNow:
		if ag, _, ok := u.ActiveAgent(); ok {
			u.sink.Push(core.KillAgent{ID: ag.ID, Now: true})
		}
	case keymap.RenamePane:
		if ag, name, ok := u.ActiveAgent(); ok {
			u.StartRename(uiview.RenamePane, ag.PaneID, name)
		}
	case keymap.CopyAgentPath:
		if sel := u.SelectedAgents(); len(sel) > 0 {
			uiview.CopyText(gtx, u.AgentPaths(sel))
		} else if hasWorktree {
			uiview.CopyText(gtx, wt.Path)
		}
	case keymap.AgentSleep, keymap.AgentWake:
		sel := u.SelectedAgents()
		if len(sel) == 0 {
			if ag, _, ok := u.ActiveAgent(); ok {
				sel = []core.Agent{ag}
			}
		}
		var panes []core.ID
		for _, ag := range sel {
			panes = append(panes, ag.PaneID)
		}
		if len(panes) == 0 {
			break
		}
		if a == keymap.AgentWake {
			u.sink.Push(core.WakeAgents{PaneIDs: panes})
		} else {
			u.sink.Push(core.SleepAgents{PaneIDs: panes})
		}
	case keymap.MarkAgentUnread:
		if sel := u.SelectedAgents(); len(sel) > 0 {
			u.MarkUnread(sel)
		} else if ag, _, ok := u.ActiveAgent(); ok {
			u.MarkUnread([]core.Agent{ag})
		}
	case keymap.NextBlocked, keymap.PreviousBlocked:
		if n, ok := u.needNeighbour(a == keymap.NextBlocked); ok {
			u.CountUse(func(c *reportpb.Usage) { c.Agents.NextThatNeedsYou++ })
			u.goToNeed(n)
		}
	case keymap.NavigateBack:
		if u.HoldBack(gtx.Now) {
			break
		}
		if u.backInBranchWindow() {
			break
		}
		u.NavGo(core.NavigateBack{})
	case keymap.NavigateForward:
		u.NavGo(core.NavigateForward{})
	case keymap.Switcher:
		u.openSwitcher()
	case keymap.SwitcherBack:
		u.openSwitcherBack()
	case keymap.RecentTabs:
		u.openRecentTabs()
	case keymap.Sandboxes:
		u.OpenSandboxes(u.SandboxesSpaceFor(sp.ID))
	case keymap.SearchEverywhere:
		u.openSearch()
	case keymap.FindAction:
		u.openSearchOn(search.FilterActions)
	case keymap.KeyboardShortcuts, keymap.KeyboardShortcutsKey:
		u.toggleKeyboardShortcuts()
	case keymap.NotificationHistory:
		u.toggleHistory()
	case keymap.ShareFeedback:
		u.OpenShareFeedback(core.FeedbackPlace{From: u.feedbackFrom()}, nil)
	case keymap.WriteFeedbackOnGitHub:
		u.writeFeedbackOnGitHub()
	case keymap.BalloonKeys:
		u.goToBalloon(gtx)
	case keymap.ContextMenu, keymap.ContextMenuKey:
		u.showContextMenu(gtx)
	case keymap.MuteNotifications:
		u.toggleMute(gtx.Now)
	case keymap.DismissAllNotifications:
		u.DismissAllPings(gtx.Now)
	case keymap.AgentRestart, keymap.AgentRestartFresh:
		if ag, _, ok := u.ActiveAgent(); ok {
			u.Restart([]core.ID{ag.PaneID}, core.PendingRestart{Fresh: a == keymap.AgentRestartFresh})
		} else {
			u.notifyRefused(NoAgentInView)
		}
	case keymap.EngineStart, keymap.EngineDontStart, keymap.EngineOpen, keymap.EngineInterruptAll, keymap.EngineRestart, keymap.RemEnvTryAgain:
		if cmd, ok := engineActionCmd(u.state, a, gtx.Now); ok {
			u.sink.Push(cmd)
		}
	case keymap.AgentsRestart:
		var panes []core.ID
		for _, ag := range u.SelectedAgents() {
			panes = append(panes, ag.PaneID)
		}
		if len(panes) == 0 {
			if ag, _, ok := u.ActiveAgent(); ok {
				panes = []core.ID{ag.PaneID}
			}
		}
		if len(panes) > 0 {
			u.Restart(panes, core.PendingRestart{})
		}
	case keymap.AgentInfo:
		u.agentInfoAction(false)
	case keymap.AgentInfoInEditor:
		u.agentInfoAction(true)
	case keymap.ShowCPUUse:
		u.OpenCPUPanel()
	case keymap.ForwardingPanel:
		u.forwardingAction()
	case keymap.ToggleSpaces, keymap.ToggleAgents, keymap.ToggleCommit, keymap.ToggleFiles, keymap.TogglePullRequests, keymap.ToggleBranch, keymap.ToggleCompose, keymap.ToggleTerminalWindow, keymap.ToggleFind:
		for id := uiview.TwSpaces; id < uiview.TwCount; id++ {
			if toolWindows[id].action == a {
				u.toolWindowKey(gtx, id)
			}
		}
	case keymap.BranchChanges, keymap.BranchHistory:
		u.showBranchSide(gtx, a == keymap.BranchHistory)
	case keymap.CreatePullRequest:
		if hasWorktree {
			u.OpenCreatePR(wt)
		}
	case keymap.RefreshPulls:
		if hasWorktree {
			u.sink.Push(core.RefreshPRs{WorktreeID: wt.ID})
		}
	case keymap.OpenOnGitHub:
		u.OpenOnGitHub()
	case keymap.OpenConversation:
		u.OpenActiveConversation()
	case keymap.SendPRToAgent:
		if hasWorktree {
			u.SendPRToAgent(wt)
		}
	case keymap.PRToDraft, keymap.PRReady:
		u.DraftKey(a == keymap.PRReady)
	case keymap.PRClose, keymap.PRReopen:
		u.CloseKey(a == keymap.PRReopen)
	case keymap.PREdit:
		u.EditKey()
	case keymap.PRRerunFailed:
		u.RerunFailedKey()
	case keymap.HideChangedLines, keymap.ShowChangedLines:
		u.sink.Push(core.SetChangedLinesShown{Shown: a == keymap.ShowChangedLines})
	case keymap.RunWorkflow:
		if hasWorktree {
			u.OpenRunWorkflow(wt, "", "")
		}
	case keymap.NewIssue:
		if hasWorktree {
			u.OpenNewIssue(wt)
		}
	case keymap.IssueClose:
		u.IssueKey(core.IssueClose)
	case keymap.IssueReopen:
		u.IssueKey(core.IssueReopen)
	case keymap.IssueEdit:
		u.IssueKey(core.IssueEdit)
	case keymap.PRRerequestReview:
		u.ReRequestKey()
	case keymap.MoveToAccount:
		if !u.OpenSelectionAccounts() {
			u.moveToAccountKey()
		}
	case keymap.AgentFork:
		u.forkKey()
	case keymap.AgentMovePlace:
		u.moveKey()
	case keymap.AddRemote:
		if hasSpace {
			u.openAddRemote(sp)
		}
	case keymap.AddToGit, keymap.KeepOnDisk, keymap.AddToGitignore, keymap.IgnoreForMe:
		if hasWorktree {
			u.commitGitKey(a, wt)
		}
	case keymap.Update, keymap.PullBranch, keymap.MergeIntoBase, keymap.FetchMain:
		if hasSpace && hasWorktree {
			u.updateKey(a, sp, wt)
		}
	case keymap.BringMainHere, keymap.UseMacMainThere:
		if hasSpace && hasWorktree {
			u.remEnvMainKey(a, sp, wt)
		}
	case keymap.RemoveWhenMerged:
		if hasSpace && hasWorktree && !wt.Removing {
			u.removeWhenMergedKey(sp, wt)
		}
	case keymap.ShipReword, keymap.ShipUndoCommit:
		u.ShipCommitKey(a == keymap.ShipUndoCommit)
	case keymap.Commit:
		if u.docks.shown(uiview.TwCommit) && u.focusArea == uiview.AreaCommit && gtx.Source.Focused(&u.Commit.Message) {
			u.toolWindowKey(gtx, uiview.TwCommit)
			break
		}
		u.SaveAllEditors()
		if hasWorktree {
			u.ShowToolWindow(uiview.TwCommit)
			if u.state.Settings.CommitFormHidden {
				u.sink.Push(core.SetCommitFormHidden{Hidden: false})
			}
			u.focusArea, u.lastToolWindow = uiview.AreaCommit, uiview.TwCommit
			u.Commit.FocusMessage = true
		}
	case keymap.ShipApprove, keymap.ShipSendBack:
		u.ShipChord(gtx, a == keymap.ShipSendBack)
	case keymap.ShipNextStep, keymap.ShipPreviousStep:
	case keymap.ShipView:
		if u.OverviewInside() {
			u.Overview.CycleView(&u.WindowView)
			break
		}
		u.CycleShipView()
	case keymap.CommitNow:
		if hasWorktree {
			u.CommitFromForm(wt, false)
		}
	case keymap.CommitAndPush:
		if hasWorktree {
			u.CommitFromForm(wt, true)
		}
	case keymap.ShipStart:
		if hasWorktree {
			u.ShipStart(wt)
		}
	case keymap.ShipAsk:
		if hasWorktree {
			u.AskToShip(wt)
		}
	case keymap.ShipShow:
		if hasWorktree {
			u.sink.Push(core.OpenShip{WorktreeID: wt.ID})
		}
	case keymap.Push:
		u.SaveAllEditors()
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
		if v := u.Review(); hasWorktree && shipview.InReview(u.focusArea) && v.TreeShown() {
			if p := v.Src.Selected(wt); p != "" {
				u.sink.Push(v.Src.SelectCmd(wt.ID, p, true))
			}
		} else if hasWorktree && wt.Changes.Selected != "" {
			u.sink.Push(core.SelectChange{WorktreeID: wt.ID, Path: wt.Changes.Selected, Open: true})
		}
	case keymap.RollbackSelected:
		if hasWorktree {
			u.RollbackSelected(wt)
		}
	case keymap.DeleteFiles:
		if hasWorktree {
			u.deleteSelectedCommitFiles(wt)
		}
	case keymap.DeleteBranchFiles:
		if v := u.Review(); hasWorktree && v.TreeShown() {
			u.DeleteTreeFiles(wt, v.SelectedFiles(wt))
		}
	case keymap.ToggleTicked:
		u.ToggleSelectedTick()
	case keymap.ExpandAll, keymap.CollapseAll:
		fold := a == keymap.CollapseAll
		switch {
		case u.focusArea == uiview.AreaSpaces:
			u.sink.Push(core.SetSpacesCollapsed{Collapsed: fold})
		case u.focusArea == uiview.AreaAgents:
			u.Agents.FoldAll(&u.WindowView, fold)
		case shipview.InReview(u.focusArea) && u.Review().TreeShown():
			u.Review().FoldAll(fold)
		case hasWorktree:
			u.Commit.FoldAll(wt.ID, fold)
		}
	case keymap.RefreshChanges:
		if hasWorktree {
			u.sink.Push(core.RefreshChanges{WorktreeID: wt.ID})
		}
	case keymap.NextChange:
		u.DiffPaneHere().StepHunk(1)
	case keymap.PreviousChange:
		u.DiffPaneHere().StepHunk(-1)
	case keymap.NextFile:
		if u.stepCommitFile(1) {
			break
		}
		if _, _, tree := u.TreeSourceFor(wt); hasWorktree && tree {
			u.StepTreeFile(wt, 1)
		} else {
			u.StepFile(1)
		}
	case keymap.PreviousFile:
		if u.stepCommitFile(-1) {
			break
		}
		if _, _, tree := u.TreeSourceFor(wt); hasWorktree && tree {
			u.StepTreeFile(wt, -1)
		} else {
			u.StepFile(-1)
		}
	case keymap.FilterFiles, keymap.FilterAgents:
		u.openTreeFilter(gtx)
	case keymap.SelectOpenedFile:
		switch u.focusArea {
		case uiview.AreaSpaces:
			u.Spaces.LocateOpened(&u.WindowView)
		case uiview.AreaAgents:
			u.Agents.LocateOpened(&u.WindowView)
		default:
			u.selectOpenedFile(gtx)
		}
	case keymap.RenameFile:
		u.renameTreeSelection()
	case keymap.NewInTree:
		u.newInTree()
	case keymap.DeleteTreeFiles, keymap.TrashTreeFiles:
		u.deleteTreeSelection()
	case keymap.CopyTreeFiles:
		u.copyTreeSelection(false)
	case keymap.CutTreeFiles:
		u.copyTreeSelection(true)
	case keymap.MoveHere:
		u.moveHere()
	case keymap.DuplicateTreeFiles:
		u.duplicateTreeSelection()
	case keymap.PasteFiles:
		if wt, dir, ok := u.pasteTarget(); ok {
			u.PasteFiles(wt, dir)
		}
	case keymap.FindInPage:
		if v, ok := u.overviewDiff(); ok {
			u.openDiffFind(gtx, v)
			break
		}
		if st, _, ok := u.ActiveEditor(); ok {
			u.Code.OpenFind(&u.CodeView, gtx, st, false)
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
		} else if t := u.md.SelectedText(gtx); t != "" {
			u.pendingCopy = t
		} else if _, ok := u.overviewDiff(); ok {
			u.CopyDiffSelection()
		} else if st, _, ok := u.ActiveEditor(); ok {
			u.Code.Copy(&u.CodeView, st)
		} else if _, ok := u.diffHere(); ok {
			u.CopyDiffSelection()
		}
	case keymap.EditSelectAll:
		if u.md.SelectAll(gtx) {
		} else if v, ok := u.overviewDiff(); ok {
			v.SelectAll()
		} else if st, _, ok := u.ActiveEditor(); ok && st.Buf != nil {
			st.SelectAll()
		} else if u.md.SelectAllHovered() {
		} else if v, ok := u.diffHere(); ok {
			v.SelectAll()
		}
	case keymap.GotoFile:
		u.openGotoFile()
	case keymap.FindInFiles:
		u.OpenFindAt(u.findAtTree())
	case keymap.NewScratch:
		u.newScratchFile()
	case keymap.EditorSave, keymap.EditorGotoLine, keymap.EditorReplace, keymap.EditorFindNext, keymap.EditorFindPrev,
		keymap.EditorDuplicate, keymap.EditorDeleteLine, keymap.EditorMoveLineUp, keymap.EditorMoveLineDown,
		keymap.EditorMoveStmtUp, keymap.EditorMoveStmtDown,
		keymap.EditorComment, keymap.EditorExtendSel, keymap.EditorShrinkSel, keymap.EditorSelectNext,
		keymap.EditorUnselectLast, keymap.EditorSelectAllOcc, keymap.EditorZoomIn, keymap.EditorZoomOut,
		keymap.EditorZoomReset, keymap.EditorSoftWrap, keymap.EditorCommentLines, keymap.EditorReformat, keymap.EditorReformatFile, keymap.EditorShowDocs,
		keymap.EditorDeclaration, keymap.EditorImplementation, keymap.EditorUsages, keymap.EditorUsagesInFile,
		keymap.EditorGotoSymbol, keymap.EditorToggleVim, keymap.EditorVimKeys, keymap.ServerLog, keymap.CodeProblems, keymap.EditorAnnotate,
		keymap.MarkdownBold, keymap.MarkdownItalic, keymap.MarkdownStrike, keymap.MarkdownCode, keymap.MarkdownLink,
		keymap.MarkdownTask:
		if st, wt, ok := u.ActiveEditor(); ok && st.Buf != nil {
			u.Code.RunAction(&u.CodeView, gtx, st, wt, a)
		}
	case keymap.EditorPinTab:
		if tab, ok := u.state.ActiveTab(); ok && tab.Kind() == core.PaneLogs {
			u.sink.Push(core.PinLogsTab{TabID: tab.ID})
		} else if st, wt, ok := u.ActiveEditor(); ok && st.Buf != nil {
			u.Code.RunAction(&u.CodeView, gtx, st, wt, a)
		}
	case keymap.DiffExpandAll:
		u.DiffPaneHere().ToggleExpandAll(&u.CodeView)
	case keymap.DiffZoomIn:
		u.ZoomDiff(+1)
	case keymap.DiffZoomOut:
		u.ZoomDiff(-1)
	case keymap.DiffZoomReset:
		u.ZoomDiff(0)
	case keymap.DiffSoftWrap:
		u.ToggleDiffWrap()
	case keymap.CompareCommits:
		d := u.DiffPaneHere()
		u.StartCompare(uiview.FileSource{Number: d.Pr, Branch: d.Branch})
	case keymap.ShowAllCommits:
		u.showAllCommits()
	case keymap.NextUnseen:
		u.DiffPaneHere().JumpUnseen(1)
	case keymap.PreviousUnseen:
		u.DiffPaneHere().JumpUnseen(-1)
	case keymap.ToggleUnified:
		d := u.DiffPaneHere()
		d.SetUnified(&u.CodeView, !d.Unified)
	case keymap.CommentOnLines:
		if hasWorktree {
			u.DiffPaneHere().CommentOnHover(&u.CodeView, wt)
		}
	case keymap.DiffRevert:
		if hasWorktree {
			u.DiffPaneHere().RevertHere(&u.CodeView, wt)
		}
	case keymap.AgentBeside:
		if hasWorktree {
			u.ToggleBeside(u.DiffPaneHere(), wt)
		}
	case keymap.Outbox:
		u.OpenOutboxPopup()
	case keymap.SendBatch:
		if hasWorktree {
			u.OpenBatchSheet(wt, u.batchTargetHere(wt))
		}
	case keymap.ShowBatch:
		if hasWorktree {
			if t, ok := u.firstBatchThread(wt); ok {
				u.review.Batch.Cursor = t.ID
				u.revealThread(wt, t)
			}
		}
	case keymap.DiscardBatch:
		if hasWorktree {
			u.discardBatch(wt)
		}
	case keymap.MarkReviewed:
		_, _, tree := u.TreeSourceFor(wt)
		switch {
		case !hasWorktree:
		case shipview.InReview(u.focusArea) && u.Review().TreeShown():
			u.Review().MarkSelectionAndMoveOn(&u.ShipView, wt)
		case tree && u.focusArea != uiview.AreaCommit:
			u.MarkSelectedTreeReviewed(wt)
		default:
			u.MarkSelectedReviewed()
		}
	case keymap.FocusPane:
		u.focusArea = uiview.AreaPane
		u.main.focusedTab = ""
	case keymap.HideActiveTool:
		u.hideActiveToolWindow()
	case keymap.ResizeMode:
		u.startResize()
	case keymap.ResizeNarrower:
		u.resizeWidth(false)
	case keymap.ResizeWider:
		u.resizeWidth(true)
	case keymap.ToggleConcierge:
		u.ToggleConcierge()
	case keymap.AskConcierge:
		u.AskConcierge("")
	case keymap.ReviewProposal:
		u.ReviewWaitingProposal()
	case keymap.SetUpWithConcierge:
		u.setUpWithConcierge(fromElsewhere)
	case keymap.StarBento:
		u.StarBento()
	case keymap.HideAllTools:
		u.hideAllToolWindows()
	case keymap.ToggleTerminal:
		u.toggleTerminal(wt, hasWorktree)
	case keymap.Settings:
		u.OpenSettingsWhereItWas()
	case keymap.CycleAppearance:
		u.cycleAppearance()
	case keymap.SecureKeyboardEntry:
		if u.NoSecureInput {
			u.sink.Push(core.AddNotice{Notice: core.Notice{Title: "No Secure Keyboard Entry here", Body: secureinput.Why, Info: true}})
			break
		}
		u.sink.Push(core.SetSecureKeyboardEntry{On: !u.state.Settings.SecureKeyboardEntry})
	case keymap.TurnOffSecureInput:
		if u.state.SecureInput.Held {
			u.sink.Push(core.TurnOffSecureInput{})
			break
		}
		u.sink.Push(core.AddNotice{Notice: u.noSecureInputToTurnOff()})
	default:
		for i, sa := range keymap.SelectSpaceActions {
			if sa == a && i < len(u.state.Spaces) {
				u.sink.Push(core.SelectSpace{ID: u.state.Spaces[i].ID})
			}
		}
		for i, ta := range keymap.SelectTabActions {
			if ta == a && hasWorktree && i < len(wt.Tabs) {
				u.SelectTab(wt.Tabs[i].ID)
			}
		}
	}
}

func (u *UI) toolWindowKey(gtx layout.Context, id uiview.ToolWindowID) {
	if u.OverviewOpen() && u.sideOf(id).folded && !u.inRowDock(id) {
		u.overviewRailButton(id)
		return
	}
	switch {
	case !u.docks.shown(id):
		u.ShowToolWindow(id)
		u.FocusToolWindow(gtx, id)
	case u.focusArea != toolWindows[id].area:
		u.FocusToolWindow(gtx, id)
	default:
		u.HideToolWindow(id)
		u.focusArea = u.RestArea()
		u.main.focusedTab = ""
	}
}

type fieldPlace struct {
	area   uiview.FocusArea
	window uiview.ToolWindowID
}

func (u *UI) TextField(ed event.Tag, area uiview.FocusArea) {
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

func (u *UI) FocusToolWindow(gtx layout.Context, id uiview.ToolWindowID) {
	u.focusArea = toolWindows[id].area
	u.lastToolWindow = id
	if id == uiview.TwTerminal {
		u.terminal.focusedTab = ""
		u.terminalKeyFocus(gtx)
		return
	}
	gtx.Execute(key.FocusCmd{Tag: &u.rootTag})
}

func (u *UI) ActiveAgent() (core.Agent, string, bool) {
	if u.PanelInOverview() {
		ag, ok := u.state.AgentForPane(u.state.Overview.Selected)
		if !ok {
			return core.Agent{}, "", false
		}
		return ag, u.AgentTitle(&ag), true
	}
	tab, ok := u.state.ActiveTab()
	if !ok || len(tab.Panes) == 0 {
		return core.Agent{}, "", false
	}
	ag, ok := u.state.AgentForPane(tab.Active().ID)
	if !ok {
		return core.Agent{}, "", false
	}
	return ag, u.AgentTitle(&ag), true
}

func (u *UI) hideActiveToolWindow() {
	target := u.lastToolWindow
	if id := windowOfArea(u.focusArea); id != uiview.TwNone {
		target = id
	}
	if !u.docks.shown(target) {
		target = uiview.TwNone
		for id := uiview.TwSpaces; id < uiview.TwCount && target == uiview.TwNone; id++ {
			if u.docks.shown(id) {
				target = id
			}
		}
	}
	if target == uiview.TwNone {
		return
	}
	u.HideToolWindow(target)
	u.focusArea = uiview.AreaPane
	u.main.focusedTab = ""
}

func (u *UI) toggleTerminal(wt core.Worktree, ok bool) {
	if !ok {
		return
	}
	for _, t := range wt.Tabs {
		if t.Kind() == core.PaneShell {
			if t.ID == wt.ActiveTabID {
				if u.main.previousTab != "" && u.main.previousTab != t.ID {
					u.SelectTab(u.main.previousTab)
				}
				return
			}
			u.CountUse(func(c *reportpb.Usage) { c.Tabs.ToolWindowShown.Terminal++ })
			u.SelectTab(t.ID)
			return
		}
	}
	u.CountUse(func(c *reportpb.Usage) { c.Tabs.ToolWindowShown.Terminal++ })
	u.newShellTab(wt, u.activeTabIn(wt))
}

func (u *UI) closeSpace(sp core.Space) {
	u.CloseWorktrees(sp.Worktrees, core.CloseSpace{ID: sp.ID})
}

func (u *UI) pageFind(tab core.Tab) *findview.FindBar {
	switch tab.Kind() {
	case core.PaneDiff:
		return &u.diff.Find.Bar
	case core.PaneShip:
		if v, ok := u.diffHere(); ok && v != &u.diff {
			return &v.Find.Bar
		}
	case core.PanePR:
		return &u.PrTab.Find.Bar
	case core.PaneEditor:
		return &u.Code.State(tab.Active().ID).Shown().Find
	}
	return nil
}

func (u *UI) diffHere() (*codeview.DiffPane, bool) {
	if v, ok := u.overviewDiff(); ok {
		return v, true
	}
	if v, _, card, ok := u.ShipTabView(); ok && !u.OverviewOpen() && v == core.ShipViewChanges && uiview.ShipTabOpen(card) {
		if sc := u.ShipSteps[uiview.HomeShip]; sc != nil {
			return u.shipPanes[uiview.HomeShip], true
		}
	}
	tab, ok := u.state.ActiveTab()
	if ok && tab.Kind() == core.PaneCommit && u.commitTab.diff != nil {
		return u.commitTab.diff, true
	}
	return &u.diff, ok && tab.Kind() == core.PaneDiff
}

func (u *UI) diffCaretHere() (*codeview.DiffPane, bool) {
	if u.EditorFocused() || u.DiffEditFocused() {
		return nil, false
	}
	if u.OverviewOpen() {
		return u.overviewDiff()
	}
	if u.focusArea != uiview.AreaPane {
		return nil, false
	}
	return u.diffHere()
}

func (u *UI) diffCaretKey(km keymap.Keymap, e key.Event) (*codeview.DiffPane, keymap.Action, bool) {
	v, ok := u.diffCaretHere()
	if !ok {
		return nil, "", false
	}
	for _, a := range codeview.DiffCaretActions() {
		if km.Chord(a).Matches(e) {
			return v, a, true
		}
	}
	return nil, "", false
}

func (u *UI) overviewDiff() (*codeview.DiffPane, bool) {
	if _, ok := u.Overview.FilesWorktree(&u.WindowView); ok {
		if sc := u.ShipSteps[uiview.HomeOverviewShip]; sc != nil {
			return u.shipPanes[uiview.HomeOverviewShip], true
		}
	}
	return nil, false
}

func (u *UI) DiffPaneHere() *codeview.DiffPane {
	v, _ := u.diffHere()
	return v
}

func (u *UI) openDiffFind(gtx layout.Context, v *codeview.DiffPane) {
	if v.Md.On {
		v.SetRendered(&u.CodeView, false)
	}
	v.Find.Bar.OpenBar(gtx)
	if !u.OverviewOpen() {
		u.focusArea = uiview.AreaPane
	}
}

func (u *UI) openPageFind(gtx layout.Context, tab core.Tab, ok bool) {
	if !ok || len(tab.Panes) == 0 {
		return
	}
	if f := u.pageFind(tab); f != nil {
		if tab.Kind() == core.PaneDiff && u.diff.Md.On {
			u.diff.SetRendered(&u.CodeView, false)
		}
		f.OpenBar(gtx)
		u.focusArea = uiview.AreaPane
	}
}

func (u *UI) SetFocusArea(a uiview.FocusArea) { u.focusArea = a }

func (u *UI) RootFocusTag() event.Tag { return &u.rootTag }

func (u *UI) SetRefocus() { u.askRefocus() }

func (u *UI) NoteMenu(m *menus.Menu) { u.openMenus = append(u.openMenus, m) }

func (u *UI) MenusOf() *menus.Menus { return &u.Menus }
