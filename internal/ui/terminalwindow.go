package ui

import (
	"image"
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type terminalView struct {
	plus       kit.ActionClick
	more       widget.Clickable
	moreMenu   menus.Menu
	seen       []core.ID
	watching   bool
	lookTab    core.ID
	lookSince  time.Time
	keptUnread core.ID
	byItself   bool
	goTo       core.ID
	reveal     int
	lastArea   uiview.FocusArea
	noting     bool
}

func (u *UI) noteTerminalGoTo(id core.ID) bool {
	h, _, ok := u.state.TabHomeOf(id)
	if !ok || !h.IsWindow() {
		return false
	}
	if !u.terminalWin.noting {
		u.terminalWin.goTo = id
	}
	return true
}

func (u *UI) keyArea() *tabArea {
	if u.focusArea == uiview.AreaTerminal {
		return &u.terminal
	}
	return &u.main
}

func (u *UI) keyTabID() core.ID {
	if u.focusArea == uiview.AreaTerminal {
		return u.state.Terminal.ActiveTabID
	}
	return u.activeTabID()
}

func (u *UI) keyTab() (core.Tab, bool) {
	if u.focusArea == uiview.AreaTerminal {
		return u.state.TerminalTabActive()
	}
	return u.state.ActiveTab()
}

func (u *UI) areaOfPane(id core.ID) *tabArea {
	if u.state.InTerminalWindow(id) {
		return &u.terminal
	}
	return &u.main
}

func (u *UI) terminalWindowBody(gtx layout.Context) layout.Dimensions {
	a := &u.terminal
	if r := u.plan.dock[u.docks.place[uiview.TwTerminal]]; !r.Empty() {
		a.paneAt = r.Min.Add(image.Pt(0, u.bodyTop+gtx.Dp(theme.HeadHeight)))
	}
	return u.ToolWindowSub(gtx, core.TerminalName, a.tabs.headLayout(u, a), uiview.AreaTerminal, u.terminalToolbar, a.pane.layout(u, a))
}

func (u *UI) headMenuYields(gtx layout.Context) {
	for _, t := range u.state.Terminal.Tabs {
		if u.Row(t.ID).Menu.Area.Active() {
			hm := &u.headers[uiview.TwTerminal].menu
			hm.Area.Update(gtx)
			if hm.Area.Active() {
				hm.Area.Dismiss()
			}
			return
		}
	}
}

func (v *tabsView) headLayout(u *UI, a *tabArea) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		size := gtx.Constraints.Max
		h, ok := a.home(u)
		if !ok {
			return layout.Dimensions{Size: size}
		}
		gtx.Constraints = layout.Exact(size)
		plus := op.Record(gtx.Ops)
		plusDims := u.terminalPlus(gtx)
		plusCall := plus.Stop()
		gap := gtx.Dp(theme.Pad)
		sgtx := gtx
		sgtx.Constraints = layout.Constraints{Max: image.Pt(max(size.X-plusDims.Size.X-gap, 0), gtx.Dp(theme.TabHeight))}
		rec := op.Record(gtx.Ops)
		strip := v.strip(u, sgtx, h)
		stripCall := rec.Stop()
		if strip.Size.X > 0 {
			track := tabTrack(gtx, strip.Size).Add(image.Pt(gap, (size.Y-gtx.Dp(theme.TabHeight))/2))
			kit.FillRoundRectAt(gtx, track, kit.TrackFill(), tabRadius(track.Dy()))
		}
		st := op.Offset(image.Pt(gap, (size.Y-gtx.Dp(theme.TabHeight))/2)).Push(gtx.Ops)
		stripCall.Add(gtx.Ops)
		st.Pop()
		u.headMenuYields(gtx)
		x := gap + strip.Size.X
		if len(v.hidden) > 0 {
			t := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
			x += v.moreButton(u, gtx, h).Size.X
			t.Pop()
		}
		t := op.Offset(image.Pt(x, (size.Y-plusDims.Size.Y)/2)).Push(gtx.Ops)
		plusCall.Add(gtx.Ops)
		t.Pop()
		return layout.Dimensions{Size: size}
	}
}

func (u *UI) terminalPlus(gtx layout.Context) layout.Dimensions {
	w := &u.terminalWin
	if w.plus.Clicked(gtx) {
		u.newTerminalShell()
	}
	gtx.Constraints.Min = image.Point{}
	return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.ButtonTip(gtx, "btn:terminal-new-tab", "New Shell Tab", &w.plus, keymap.NewTab, kit.TipBelow, func(gtx layout.Context) layout.Dimensions {
			return u.IconButton(gtx, &w.plus.Clickable, "btn:terminal-new-tab", u.icons.Add, false, 24)
		})
	})
}

func (u *UI) terminalToolbar(gtx layout.Context) layout.Dimensions {
	w := &u.terminalWin
	m := &w.moreMenu
	m.Area.Activation = pointer.ButtonPrimary
	m.Area.AbsolutePosition = true
	w.more.Clicked(gtx)
	return m.LayoutLazy(&u.Menus, gtx, func(gtx layout.Context) layout.Dimensions {
		return u.IconButton(gtx, &w.more, "terminal:more", u.icons.More, m.Area.Active(), 22)
	}, u.terminalMoreMenu)
}

func (u *UI) terminalMoreMenu() []menus.MenuItem {
	tab, hasTab := u.state.TerminalTabActive()
	hasTab = hasTab && len(tab.Panes) > 0
	noTab := ""
	if !hasTab {
		noTab = noTabInTerminal
	}
	split := func(dir core.SplitDir) func() {
		return func() {
			if t, ok := u.state.TerminalTabActive(); ok && len(t.Panes) > 0 {
				u.focusArea = uiview.AreaTerminal
				u.sink.Push(core.SplitPane{PaneID: t.Active().ID, Dir: dir, Kind: core.PaneShell})
			}
		}
	}
	var moveTo, resize, narrower, wider, keep menus.MenuItem
	for _, it := range u.toolWindowMenu(uiview.TwTerminal) {
		switch {
		case it.Id == "move-to":
			moveTo = it
		case strings.HasPrefix(it.Id, keepInSidebarID):
			keep = it
		case it.Of == keymap.ResizeMode:
			resize = it
		case it.Of == keymap.ResizeNarrower:
			narrower = it
		case it.Of == keymap.ResizeWider:
			wider = it
		}
	}
	return []menus.MenuItem{
		{Id: "terminal-new-shell-tab", Label: "New Shell Tab", Hint: u.Hint(keymap.NewTab), Of: keymap.NewTab, Action: u.newTerminalShell},
		{Id: "terminal-split-right", Label: "Split Right", Hint: u.Hint(keymap.SplitRight), Of: keymap.SplitRight, Disabled: !hasTab, Line: noTab, Action: split(core.SplitH)},
		{Id: "terminal-split-down", Label: "Split Down", Hint: u.Hint(keymap.SplitDown), Of: keymap.SplitDown, Disabled: !hasTab, Line: noTab, Action: split(core.SplitV)},
		{Id: "terminal-close-all", Label: "Close All Tabs", Hint: u.Hint(keymap.CloseAllTabs), Of: keymap.CloseAllTabs, Disabled: !hasTab, Line: noTab, Action: u.closeAllTerminalTabs},
		menus.Separator(),
		moveTo,
		resize,
		narrower,
		wider,
		menus.Separator(),
		keep,
		{Id: "hide-terminal", Label: "Hide " + core.TerminalName, Hint: u.Hint(keymap.HideActiveTool), Of: keymap.HideActiveTool, Action: func() { u.HideToolWindow(uiview.TwTerminal) }},
	}
}

func (u *UI) terminalTabMenu(tab core.Tab, idx int) []menus.MenuItem {
	tabs := u.state.Terminal.Tabs
	items := []menus.MenuItem{
		{Id: "new-shell-tab", Label: "New Shell Tab", Hint: u.Hint(keymap.NewTab), Of: keymap.NewTab, Action: u.newTerminalShell},
		menus.Separator(),
		{Id: "rename-tab", Label: "Rename", Hint: u.Hint(keymap.RenameTab), Of: keymap.RenameTab, Action: func() { u.StartRename(uiview.RenameTab, tab.ID, tab.Title) }},
	}
	if p, ok := shellFailure(tab); ok {
		items = append(items, shellUnreadItem(tab, p, func() {
			if tab.ID == u.terminalWin.lookTab {
				u.terminalWin.keptUnread = p.ID
			}
			u.sink.Push(core.MarkShellUnread{PaneID: p.ID})
		}))
	}
	items = append(items,
		menus.Separator(),
		menus.MenuItem{Id: "move-tab-left", Label: "Move Left", Hint: u.Hint(keymap.MoveTabLeft), Of: keymap.MoveTabLeft, Disabled: idx == 0, Why: uiview.FirstTabWhy(tab, idx), Action: func() { u.sink.Push(core.MoveTab{ID: tab.ID, Delta: -1}) }},
		menus.MenuItem{Id: "move-tab-right", Label: "Move Right", Hint: u.Hint(keymap.MoveTabRight), Of: keymap.MoveTabRight, Disabled: idx == len(tabs)-1, Why: uiview.LastTabWhy(tab, idx, len(tabs)), Action: func() { u.sink.Push(core.MoveTab{ID: tab.ID, Delta: +1}) }},
		menus.Separator(),
	)
	if n := len(tab.Panes); n > 1 {
		items = append(items,
			menus.MenuItem{Id: "close-pane", Label: "Close Pane", Hint: u.Hint(keymap.CloseTab), Of: keymap.CloseTab, Action: func() { u.sink.Push(core.ClosePane{PaneID: tab.Active().ID}) }},
			menus.MenuItem{Id: "close-tab", Label: "Close Tab (" + strconv.Itoa(n) + " panes)", Action: func() { u.CloseTab(tab) }},
		)
	} else {
		items = append(items, menus.MenuItem{Id: "close-tab", Label: "Close", Hint: u.Hint(keymap.CloseTab), Of: keymap.CloseTab, Action: func() { u.CloseTab(tab) }})
	}
	return append(items,
		closeOthersItem(len(tabs), func() { u.closeOtherTerminalTabs(tab) }),
		menus.MenuItem{Id: "close-all-tabs", Label: "Close All", Hint: u.Hint(keymap.CloseAllTabs), Of: keymap.CloseAllTabs, Action: u.closeAllTerminalTabs},
	)
}

func (u *UI) newTerminalShell() {
	u.focusArea = uiview.AreaTerminal
	u.terminal.focusedTab = ""
	u.sink.Push(core.NewTab{Home: core.TerminalHome, Kind: core.PaneShell})
}

func (u *UI) closeOtherTerminalTabs(keep core.Tab) {
	var others []core.Tab
	for _, t := range u.state.Terminal.Tabs {
		if t.ID != keep.ID {
			others = append(others, t)
		}
	}
	u.CloseTabs(others, core.CloseOtherTabs{ID: keep.ID})
}

func (u *UI) closeAllTerminalTabs() {
	u.CloseTabs(u.state.Terminal.Tabs, core.CloseAllTabs{Home: core.TerminalHome})
}

func (u *UI) terminalShown() {
	w := &u.terminalWin
	if len(u.state.Terminal.Tabs) == 0 {
		u.sink.Push(core.NewTab{Home: core.TerminalHome, Kind: core.PaneShell})
		if !w.byItself {
			u.focusArea = uiview.AreaTerminal
			u.lastToolWindow = uiview.TwTerminal
			u.terminal.focusedTab = ""
		}
		return
	}
	if w.byItself {
		return
	}
	if id := u.terminalFailedTab(); id != "" {
		w.noting = true
		u.sink.Push(core.SelectTab{ID: id})
		w.noting = false
	}
}

func (u *UI) terminalFailedTab() core.ID {
	var id core.ID
	var last time.Time
	for _, t := range u.state.Terminal.Tabs {
		for _, p := range t.Panes {
			if p.Ended.Mark() && (id == "" || p.Ended.End.After(last)) {
				id, last = t.ID, p.Ended.End
			}
		}
	}
	return id
}

func (u *UI) showTerminalByItself() {
	if u.docks.shown(uiview.TwTerminal) {
		return
	}
	u.terminalWin.byItself = true
	defer func() { u.terminalWin.byItself = false }()
	u.ShowToolWindow(uiview.TwTerminal)
}

func (u *UI) goToTerminalTab(id core.ID) {
	u.showTerminalByItself()
	u.focusArea = uiview.AreaTerminal
	u.lastToolWindow = uiview.TwTerminal
	u.terminal.focusedTab = ""
	u.sink.Push(core.SelectTab{ID: id})
}

func (u *UI) watchTerminalStrip(now time.Time) {
	w := &u.terminalWin
	if w.goTo != "" {
		w.goTo = ""
		u.showTerminalByItself()
		u.focusArea = uiview.AreaTerminal
		u.lastToolWindow = uiview.TwTerminal
		u.terminal.focusedTab = ""
	}
	if from := w.lastArea; u.focusArea != from {
		w.lastArea = u.focusArea
		w.noting = true
		switch {
		case u.focusArea == uiview.AreaTerminal:
			if t, ok := u.state.TerminalTabActive(); ok {
				u.sink.Push(core.SelectTab{ID: t.ID})
			}
		case from == uiview.AreaTerminal && u.focusArea == uiview.AreaPane && !u.OverviewOpen():
			if t, ok := u.state.ActiveTab(); ok {
				u.sink.Push(core.SelectTab{ID: t.ID})
			}
		}
		w.noting = false
	}
	tabs := u.state.Terminal.Tabs
	if !w.watching {
		w.watching = true
		w.seen = tabIDsOf(w.seen[:0], tabs)
		w.reveal = u.state.Terminal.Reveal
		return
	}
	if r := u.state.Terminal.Reveal; r != w.reveal {
		w.reveal = r
		u.showTerminalByItself()
	}
	var arrived core.ID
	for _, t := range tabs {
		if !slices.Contains(w.seen, t.ID) {
			arrived = t.ID
		}
	}
	emptied := len(w.seen) > 0 && len(tabs) == 0
	w.seen = tabIDsOf(w.seen[:0], tabs)
	switch {
	case emptied && u.docks.shown(uiview.TwTerminal):
		u.HideToolWindow(uiview.TwTerminal)
	case arrived == "":
	case !u.docks.shown(uiview.TwTerminal):
		u.showTerminalByItself()
	case u.focusArea != uiview.AreaTerminal && u.state.Terminal.ActiveTabID != arrived:
		w.noting = true
		u.sink.Push(core.SelectTab{ID: arrived})
		w.noting = false
	}
	u.lookAtTerminalTab(now)
}

func (u *UI) lookAtTerminalTab(now time.Time) {
	w := &u.terminalWin
	tab, ok := u.state.TerminalTabActive()
	if !ok || !u.docks.shown(uiview.TwTerminal) || !u.windowFocused {
		w.lookTab, w.keptUnread = "", ""
		return
	}
	if w.lookTab != tab.ID {
		w.lookTab, w.lookSince, w.keptUnread = tab.ID, now, ""
	}
	for _, p := range tab.Panes {
		if !p.Ended.Mark() || p.ID == w.keptUnread || p.Ended.Told && p.Ended.End.After(w.lookSince) {
			continue
		}
		if wait := w.lookSince.Add(core.SeenDelay); now.Before(wait) {
			u.WakeAt(wait)
			continue
		}
		u.sink.Push(core.ShellEndHandled{PaneID: p.ID})
	}
}

func tabIDsOf(out []core.ID, tabs []core.Tab) []core.ID {
	for _, t := range tabs {
		out = append(out, t.ID)
	}
	return out
}

func (u *UI) terminalFailures() int {
	n := 0
	for _, t := range u.state.Terminal.Tabs {
		for _, p := range t.Panes {
			if p.Ended.Mark() {
				n++
			}
		}
	}
	return n
}

func (u *UI) terminalBadge(gtx layout.Context) layout.Widget {
	if u.docks.shown(uiview.TwTerminal) || u.terminalFailures() == 0 {
		return nil
	}
	return kit.LabelledBox("strip:terminal:failed", func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 3, Right: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return uiview.FilledDot(gtx, theme.PRClosed, gtx.Dp(8))
		})
	})
}

func (u *UI) terminalBadgeTip() string {
	n := u.terminalFailures()
	if n == 0 || u.docks.shown(uiview.TwTerminal) {
		return ""
	}
	return core.TerminalName + " · " + strconv.Itoa(n) + " failed"
}

func (u *UI) terminalAction(gtx layout.Context, a keymap.Action) bool {
	tabs := u.state.Terminal.Tabs
	tab, hasTab := u.state.TerminalTabActive()
	idx := slices.IndexFunc(tabs, func(t core.Tab) bool { return t.ID == tab.ID })
	switch a {
	case keymap.NewTab, keymap.NewShellTab:
		u.newTerminalShell()
	case keymap.NewAgentTab:
	case keymap.CloseTab, keymap.CloseTabNow:
		now := a == keymap.CloseTabNow
		switch {
		case hasTab && len(tab.Panes) > 1:
			u.sink.Push(core.ClosePane{PaneID: tab.Active().ID, Now: now})
		case hasTab && now:
			u.CloseTabNow(tab)
		case hasTab:
			u.CloseTab(tab)
		}
	case keymap.CloseAllTabs:
		if len(tabs) > 0 {
			u.closeAllTerminalTabs()
		}
	case keymap.ReopenClosedTab:
		if r, ok := u.closedInTerminal(); ok {
			u.sink.Push(core.ReopenTab{ID: r.TabID})
		}
	case keymap.RenameTab:
		if hasTab {
			u.StartRename(uiview.RenameTab, tab.ID, tab.Title)
		}
	case keymap.NextTab, keymap.PreviousTab:
		if hasTab && len(tabs) > 1 {
			step := 1
			if a == keymap.PreviousTab {
				step = -1
			}
			u.goToTerminalTab(tabs[(idx+step+len(tabs))%len(tabs)].ID)
		}
	case keymap.MoveTabLeft, keymap.MoveTabRight:
		if hasTab {
			delta := -1
			if a == keymap.MoveTabRight {
				delta = 1
			}
			u.sink.Push(core.MoveTab{ID: tab.ID, Delta: delta})
		}
	case keymap.SplitRight, keymap.SplitDown:
		if hasTab && len(tab.Panes) > 0 {
			dir := core.SplitH
			if a == keymap.SplitDown {
				dir = core.SplitV
			}
			u.splitPane(tab.Active().ID, dir, core.PaneShell)
		}
	case keymap.SplitPane:
		if hasTab && len(tab.Panes) > 0 {
			u.SplitAlong(tab.Active().ID)
		}
	case keymap.FocusLeft, keymap.FocusRight, keymap.FocusUp, keymap.FocusDown:
		if hasTab {
			dir := map[keymap.Action]core.Direction{keymap.FocusLeft: core.Left, keymap.FocusRight: core.Right, keymap.FocusUp: core.Up, keymap.FocusDown: core.Down}[a]
			if id, ok := u.paneNeighbourIn(&u.terminal, tab, dir); ok {
				u.focusPaneNow(gtx, id)
			}
		}
	case keymap.NextPane:
		if leaves := tab.LayoutOrDefault().Leaves(); hasTab && len(leaves) > 1 {
			i := slices.Index(leaves, tab.Active().ID)
			u.focusPaneNow(gtx, leaves[(i+1)%len(leaves)])
		}
	case keymap.LastPane:
		prev := u.terminal.previousTab
		switch _, ok := tab.Pane(tab.LastPaneID); {
		case hasTab && ok && tab.LastPaneID != tab.Active().ID:
			u.focusPaneNow(gtx, tab.LastPaneID)
		case prev != "" && prev != tab.ID && slices.ContainsFunc(tabs, func(t core.Tab) bool { return t.ID == prev }):
			u.goToTerminalTab(prev)
		}
	case keymap.ZoomPane:
		if hasTab && len(tab.Panes) > 1 {
			u.sink.Push(core.ToggleZoom{TabID: tab.ID})
		}
	case keymap.ClosePane:
		if hasTab && len(tab.Panes) > 0 {
			u.sink.Push(u.ClosePaneCmd(tab.Active().ID))
		}
	default:
		i := slices.Index(keymap.SelectTabActions, a)
		if i < 0 {
			return false
		}
		if i < len(tabs) {
			u.goToTerminalTab(tabs[i].ID)
		}
	}
	return true
}

func (u *UI) closedInTerminal() (core.RecentTab, bool) {
	for _, r := range u.state.Recent {
		if r.WorktreeID == core.TerminalHome && r.Closed && u.state.CanReopen(r) {
			return r, true
		}
	}
	return core.RecentTab{}, false
}

func (u *UI) terminalKeyFocus(gtx layout.Context) {
	if tab, ok := u.state.TerminalTabActive(); ok && len(tab.Panes) > 0 {
		gtx.Execute(key.FocusCmd{Tag: &u.Term.State(tab.Active().ID).Tag})
	}
}
