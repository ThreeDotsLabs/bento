package ui

import (
	"image/color"
	"slices"
	"strings"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
)

type dock uint8

const (
	dockLeftTop dock = iota
	dockLeftBottom
	dockRightTop
	dockRightBottom
	dockBottomLeft
	dockBottomRight
	dockCount
)

var (
	dockKeys   = [dockCount]string{core.DockLeftTop, core.DockLeftBottom, core.DockRightTop, core.DockRightBottom, core.DockBottomLeft, core.DockBottomRight}
	dockTitles = [dockCount]string{"Left Top", "Left Bottom", "Right Top", "Right Bottom", "Bottom Left", "Bottom Right"}
)

var movedTo = [dockCount]func(*reportpb.Usage){
	dockLeftTop:     func(c *reportpb.Usage) { c.Tabs.ToolWindowMovedTo.LeftTop++ },
	dockLeftBottom:  func(c *reportpb.Usage) { c.Tabs.ToolWindowMovedTo.LeftBottom++ },
	dockRightTop:    func(c *reportpb.Usage) { c.Tabs.ToolWindowMovedTo.RightTop++ },
	dockRightBottom: func(c *reportpb.Usage) { c.Tabs.ToolWindowMovedTo.RightBottom++ },
	dockBottomLeft:  func(c *reportpb.Usage) { c.Tabs.ToolWindowMovedTo.BottomLeft++ },
	dockBottomRight: func(c *reportpb.Usage) { c.Tabs.ToolWindowMovedTo.BottomRight++ },
}

var moveToGroups = [2][3]dock{{dockLeftTop, dockLeftBottom, dockBottomLeft}, {dockRightTop, dockRightBottom, dockBottomRight}}

func (k dock) inRow() bool { return k == dockBottomLeft || k == dockBottomRight }

type toolWindowSpec struct {
	strip        string
	saved        string
	title        string
	label        string
	area         uiview.FocusArea
	dock         dock
	action       keymap.Action
	opens        keymap.Action
	icon         uiview.StripGlyph
	badge        func(*UI, layout.Context) layout.Widget
	badgeTip     func(*UI) string
	body         func(*UI) layout.Widget
	height       func(u *UI, gtx layout.Context, below uiview.ToolWindowID, row bool) int
	minHeight    func(*UI) unit.Dp
	available    func(*UI) bool
	onShow       func(*UI)
	shown        func(*reportpb.Usage)
	toggle       func(*UI)
	withoutSpace string
}

var toolWindows [uiview.TwCount]toolWindowSpec

func init() {
	toolWindows = [uiview.TwCount]toolWindowSpec{
		uiview.TwSpaces: {
			strip: "strip:spaces", title: "Spaces", area: uiview.AreaSpaces, dock: dockLeftTop, action: keymap.ToggleSpaces,
			withoutSpace: "it lists the spaces: with none it says so, with + New Space… of its own",
			shown:        func(c *reportpb.Usage) { c.Tabs.ToolWindowShown.Spaces++ },
			icon:         setIcon(func(ic *kit.IconSet) *widget.Icon { return ic.Spaces }),
			body:         func(u *UI) layout.Widget { return u.Spaces.Layout(&u.WindowView) },
			onShow:       func(u *UI) { u.Spaces.FollowAgain() },
			height: func(u *UI, gtx layout.Context, below uiview.ToolWindowID, row bool) int {
				if below == uiview.TwAgents {
					return gtx.Constraints.Max.Y / 2
				}
				n := len(u.Spaces.Rows(&u.WindowView))
				rows := max(n, 2)
				field := 0
				if f, ok := u.treeFilters[uiview.SpacesNamesKey]; ok && f.Open {
					field = gtx.Dp(windowview.TreeFilterHeight)
				} else if n > 0 {
					rows++
				}
				most := gtx.Constraints.Max.Y / 3
				if row {
					most = gtx.Constraints.Max.Y / 2
				}
				return min(gtx.Dp(theme.ToolHeaderHeight)+field+rows*gtx.Dp(theme.RowHeight)+gtx.Dp(theme.PadSmall), most)
			},
		},
		uiview.TwAgents: {
			strip: "strip:agents", title: "Agents", area: uiview.AreaAgents, dock: dockLeftBottom, action: keymap.ToggleAgents,
			withoutSpace: "it lists the agents of the Terminal window's shells too, which need no space",
			shown:        func(c *reportpb.Usage) { c.Tabs.ToolWindowShown.Agents++ },
			icon:         setIcon(func(ic *kit.IconSet) *widget.Icon { return ic.Agents }),
			body:         func(u *UI) layout.Widget { return u.Agents.Layout(&u.WindowView) },
			onShow:       func(u *UI) { u.Agents.FollowAgain() },
		},
		uiview.TwCommit: {
			strip: "strip:commit", title: "Commit", area: uiview.AreaCommit, dock: dockLeftBottom, action: keymap.ToggleCommit, opens: keymap.Commit,
			shown: func(c *reportpb.Usage) { c.Tabs.ToolWindowShown.Commit++ },
			icon:  setIcon(func(ic *kit.IconSet) *widget.Icon { return ic.Commit }),
			body:  func(u *UI) layout.Widget { return u.Commit.Layout(&u.ShipView) },
			minHeight: func(u *UI) unit.Dp {
				h := defaultMinHeight
				if !u.state.Settings.CommitFormHidden {
					h += uiview.CommitFormHeight
				}
				return h
			},
			onShow: func(u *UI) {
				if wt, ok := u.DockWorktree(); ok {
					u.sink.Push(core.RefreshChanges{WorktreeID: wt.ID})
				}
			},
		},
		uiview.TwPulls: {
			strip: "strip:pulls", title: "Pull Requests", label: "pull requests", area: uiview.AreaPulls, dock: dockLeftBottom, action: keymap.TogglePullRequests,
			shown: func(c *reportpb.Usage) { c.Tabs.ToolWindowShown.PullRequests++ },
			icon:  setIcon(func(ic *kit.IconSet) *widget.Icon { return ic.Pr }),
			badge: func(u *UI, gtx layout.Context) layout.Widget { return u.PullsUnread() },
			body:  func(u *UI) layout.Widget { return u.Prs.Layout(&u.ShipView) },
			onShow: func(u *UI) {
				if wt, ok := u.DockWorktree(); ok {
					u.sink.Push(core.RefreshPRs{WorktreeID: wt.ID})
				}
			},
		},
		uiview.TwBranch: {
			strip: "strip:branch", title: shipview.BranchTitle, area: uiview.AreaBranch, dock: dockLeftBottom, action: keymap.ToggleBranch,
			icon: setIcon(func(ic *kit.IconSet) *widget.Icon { return ic.Branch }),
			body: func(u *UI) layout.Widget { return u.Br.LayoutBranch(&u.ShipView) },
		},
		uiview.TwFind: {
			strip: "strip:find", saved: "find-window", title: "Find", label: "Find", area: uiview.AreaFind, dock: dockBottomRight, action: keymap.ToggleFind,
			shown: func(c *reportpb.Usage) { c.Tabs.ToolWindowShown.FindWindow++ },
			icon:  setIcon(func(ic *kit.IconSet) *widget.Icon { return ic.Search }),
			body:  func(u *UI) layout.Widget { return u.LayoutFindWindow },
		},
		uiview.TwFiles: {
			strip: "strip:files", title: "Worktree", area: uiview.AreaFiles, dock: dockRightTop, action: keymap.ToggleFiles,
			shown:  func(c *reportpb.Usage) { c.Tabs.ToolWindowShown.Worktree++ },
			icon:   setIcon(func(ic *kit.IconSet) *widget.Icon { return ic.Folder }),
			body:   func(u *UI) layout.Widget { return u.files.layout(u) },
			onShow: func(u *UI) { u.files.tracked = "" },
		},
		uiview.TwConcierge: {
			strip: "strip:concierge", title: "Concierge", area: uiview.AreaConcierge, dock: dockRightTop, action: keymap.ToggleConcierge,
			shown: func(c *reportpb.Usage) { c.Tabs.ToolWindowShown.Concierge++ },
			icon: func(_ *kit.IconSet, gtx layout.Context, c color.NRGBA) layout.Dimensions {
				return kit.ConciergeMark(gtx, gtx.Constraints.Max.X, c)
			},
			badge:        func(u *UI, gtx layout.Context) layout.Widget { return u.conciergeBadge(gtx) },
			badgeTip:     (*UI).conciergeBadgeTip,
			toggle:       (*UI).ToggleConcierge,
			body:         func(u *UI) layout.Widget { return u.ConciergeBody },
			available:    func(u *UI) bool { return u.ConciergeSrc != nil },
			withoutSpace: "the Concierge sets up the first space: it needs none",
		},
		uiview.TwCompose: {
			strip: "strip:compose", title: "Compose", area: uiview.AreaCompose, dock: dockRightTop, action: keymap.ToggleCompose,
			shown: func(c *reportpb.Usage) { c.Tabs.ToolWindowShown.Compose++ },
			icon:  setIcon(func(ic *kit.IconSet) *widget.Icon { return ic.Stack }),
			body:  func(u *UI) layout.Widget { return u.composeBody },
		},
		uiview.TwTerminal: {
			strip: "strip:" + core.TerminalWindowKey, title: core.TerminalName, area: uiview.AreaTerminal, dock: dockBottomLeft, action: keymap.ToggleTerminalWindow,
			shown: func(c *reportpb.Usage) { c.Tabs.ToolWindowShown.TerminalWindow++ },
			icon: func(_ *kit.IconSet, gtx layout.Context, c color.NRGBA) layout.Dimensions {
				return kit.DrawIcon(gtx, outlineIcon("terminal-window"), c)
			},
			badge:        func(u *UI, gtx layout.Context) layout.Widget { return u.terminalBadge(gtx) },
			badgeTip:     (*UI).terminalBadgeTip,
			body:         func(u *UI) layout.Widget { return u.terminalWindowBody },
			onShow:       (*UI).terminalShown,
			withoutSpace: "its shells run in the home folder and belong to no space",
		},
	}
}

var badgeHomes = map[uiview.ToolWindowID]string{
	uiview.TwPulls:     "a pull request's news: the mark on its worktree's row in Spaces, and its notification",
	uiview.TwConcierge: "the Concierge's changes waiting for approval: the status bar's Needs you, F2 to the next ask, and the notification",
	uiview.TwTerminal:  "a shell of the window that failed: its notice in the corner",
}

var windowsNotCounted = map[uiview.ToolWindowID]string{
	uiview.TwBranch: "the usage report has no field for the Branch window yet: adding one regenerates the report's protobuf, which needs buf",
}

func (u *UI) stripGlyph(id uiview.ToolWindowID) uiview.StripGlyph {
	spec := &toolWindows[id]
	if id == uiview.TwConcierge {
		return u.conciergeGlyph
	}
	if id != uiview.TwPulls || spec.icon == nil {
		return spec.icon
	}
	wt, _ := u.DockWorktree()
	site := u.HostSite(wt.ID)
	if site == "" {
		return spec.icon
	}
	return func(_ *kit.IconSet, gtx layout.Context, c color.NRGBA) layout.Dimensions {
		return u.HostMark(gtx, site, unit.Dp(float32(gtx.Constraints.Max.X)/gtx.Metric.PxPerDp), c)
	}
}

func (u *UI) windowKey(id uiview.ToolWindowID) keymap.Action {
	spec := &toolWindows[id]
	if spec.opens != "" && u.Hint(spec.action) == "" {
		return spec.opens
	}
	return spec.action
}

func (u *UI) windowTitle(id uiview.ToolWindowID) string {
	if id == uiview.TwPulls {
		wt, _ := u.DockWorktree()
		return u.HostTitle(wt.ID)
	}
	return toolWindows[id].title
}

func setIcon(pick func(*kit.IconSet) *widget.Icon) uiview.StripGlyph {
	return func(icons *kit.IconSet, gtx layout.Context, c color.NRGBA) layout.Dimensions {
		return kit.DrawIcon(gtx, pick(icons), c)
	}
}

func (s *toolWindowSpec) key() string { return strings.TrimPrefix(s.strip, "strip:") }

func (s *toolWindowSpec) stateKey() string {
	if s.saved != "" {
		return s.saved
	}
	return s.key()
}

func windowOfKey(key string) uiview.ToolWindowID {
	for id := uiview.TwSpaces; id < uiview.TwCount; id++ {
		if toolWindows[id].key() == key {
			return id
		}
	}
	return uiview.TwNone
}

func windowOfStateKey(key string) uiview.ToolWindowID {
	for id := uiview.TwSpaces; id < uiview.TwCount; id++ {
		if toolWindows[id].stateKey() == key {
			return id
		}
	}
	return uiview.TwNone
}

func windowOfArea(a uiview.FocusArea) uiview.ToolWindowID {
	for id := uiview.TwSpaces; id < uiview.TwCount; id++ {
		if toolWindows[id].area == a {
			return id
		}
	}
	return uiview.TwNone
}

type docks struct {
	place  [uiview.TwCount]dock
	order  []uiview.ToolWindowID
	active [dockCount]uiview.ToolWindowID
}

func newDocks() docks {
	var d docks
	for id := uiview.TwSpaces; id < uiview.TwCount; id++ {
		d.place[id] = toolWindows[id].dock
		d.order = append(d.order, id)
	}
	return d
}

func (d *docks) load(places []core.ToolWindowPlace) {
	var order []uiview.ToolWindowID
	for _, p := range places {
		id, k := windowOfStateKey(p.Window), slices.Index(dockKeys[:], p.Dock)
		if id == uiview.TwNone || k < 0 || slices.Contains(order, id) {
			continue
		}
		d.place[id] = dock(k)
		order = append(order, id)
	}
	for id := uiview.TwSpaces; id < uiview.TwCount; id++ {
		if slices.Contains(order, id) {
			continue
		}
		at := len(order)
		if id > uiview.TwSpaces {
			at = slices.Index(order, id-1) + 1
		}
		order = slices.Insert(order, at, id)
	}
	d.order = order
}

func (d *docks) layout() []core.ToolWindowPlace {
	places := make([]core.ToolWindowPlace, 0, len(d.order))
	for _, id := range d.order {
		places = append(places, core.ToolWindowPlace{Window: toolWindows[id].stateKey(), Dock: dockKeys[d.place[id]]})
	}
	return places
}

func (d *docks) clone() docks {
	c := *d
	c.order = slices.Clone(d.order)
	return c
}

func (d *docks) in(k dock) []uiview.ToolWindowID {
	var ids []uiview.ToolWindowID
	for _, id := range d.order {
		if d.place[id] == k {
			ids = append(ids, id)
		}
	}
	return ids
}

func (d *docks) move(id uiview.ToolWindowID, k dock, before uiview.ToolWindowID) {
	shown := d.shown(id)
	d.hide(id)
	d.order = slices.DeleteFunc(d.order, func(o uiview.ToolWindowID) bool { return o == id })
	d.place[id] = k
	at := len(d.order)
	if before != uiview.TwNone && before != id && d.place[before] == k {
		at = slices.Index(d.order, before)
	} else if others := d.in(k); len(others) > 0 {
		at = slices.Index(d.order, others[len(others)-1]) + 1
	}
	d.order = slices.Insert(d.order, at, id)
	if shown {
		d.show(id)
	}
}

func (d *docks) shown(id uiview.ToolWindowID) bool {
	return id != uiview.TwNone && d.active[d.place[id]] == id
}

func (d *docks) anyShown(ks ...dock) bool {
	for _, k := range ks {
		if d.active[k] != uiview.TwNone {
			return true
		}
	}
	return false
}

func (d *docks) show(id uiview.ToolWindowID) {
	d.active[d.place[id]] = id
}

func (d *docks) hide(id uiview.ToolWindowID) {
	if d.shown(id) {
		d.active[d.place[id]] = uiview.TwNone
	}
}

func (d *docks) openKeys() []string {
	keys := []string{}
	for _, id := range d.active {
		if id != uiview.TwNone {
			keys = append(keys, toolWindows[id].stateKey())
		}
	}
	return keys
}

func (u *UI) changeOpen(change func()) {
	was := u.docks.openKeys()
	u.openDepth++
	change()
	u.openDepth--
	if now := u.docks.openKeys(); u.openDepth == 0 && !slices.Equal(was, now) {
		u.sink.Push(core.SetOpenToolWindows{Windows: now})
	}
}

func (u *UI) restoreToolWindows() {
	u.terminalWin.byItself = true
	defer func() { u.terminalWin.byItself = false }()
	keys := u.state.OpenToolWindows
	if keys == nil {
		keys = []string{toolWindows[uiview.TwSpaces].stateKey(), toolWindows[uiview.TwAgents].stateKey()}
	}
	for _, key := range keys {
		id := windowOfStateKey(key)
		if id == uiview.TwPulls && u.reviewWasOpen() {
			id = uiview.TwBranch
		}
		if id == uiview.TwNone || !u.toolWindowAvailable(id) {
			continue
		}
		u.docks.show(id)
		if f := toolWindows[id].onShow; f != nil {
			f(u)
		}
	}
}

func (u *UI) reviewWasOpen() bool {
	wt, ok := u.state.ActiveWorktree()
	return ok && wt.PR.Tab == core.TabBranch && wt.PR.Number == 0 && wt.PR.Branch.Open
}

func (u *UI) ShowToolWindow(id uiview.ToolWindowID) {
	if u.docks.shown(id) || !u.toolWindowAvailable(id) {
		return
	}
	u.changeOpen(func() {
		off := u.docks.active[u.docks.place[id]]
		u.docks.show(id)
		if off != uiview.TwNone && u.focusArea == toolWindows[off].area {
			u.focusArea = u.RestArea()
		}
	})
	if f := toolWindows[id].shown; f != nil {
		u.CountUse(f)
	}
	if f := toolWindows[id].onShow; f != nil {
		f(u)
	}
}

func (u *UI) HideToolWindow(id uiview.ToolWindowID) {
	if !u.docks.shown(id) {
		return
	}
	u.changeOpen(func() { u.docks.hide(id) })
	if u.focusArea == toolWindows[id].area {
		u.focusArea = u.RestArea()
		u.main.focusedTab = ""
	}
}

func (u *UI) moveToolWindow(id uiview.ToolWindowID, k dock, before uiview.ToolWindowID) {
	off := uiview.TwNone
	if u.docks.shown(id) && u.docks.place[id] != k {
		off = u.docks.active[k]
	}
	elsewhere := u.docks.place[id] != k
	prev := u.docks.layout()
	u.changeOpen(func() { u.docks.move(id, k, before) })
	next := u.docks.layout()
	if slices.Equal(prev, next) {
		return
	}
	if off != uiview.TwNone && u.focusArea == toolWindows[off].area {
		u.focusArea = u.RestArea()
	}
	def := newDocks()
	if slices.Equal(next, def.layout()) {
		next = nil
	}
	u.sink.Push(core.SetToolWindowLayout{Places: next})
	if elsewhere {
		u.CountUse(movedTo[k])
	}
}

func (u *UI) toolWindowMenu(id uiview.ToolWindowID) []menus.MenuItem {
	spec := &toolWindows[id]
	toggle := menus.MenuItem{Id: "show-" + spec.key(), Label: "Show " + u.windowTitle(id), Hint: u.Hint(u.windowKey(id)), Of: spec.action, Action: func() { u.toggleToolWindow(id) }}
	if u.docks.shown(id) {
		toggle.Id, toggle.Label = "hide-"+spec.key(), "Hide "+u.windowTitle(id)
	} else if sp, ok := u.ActiveNoGit(); ok && uiview.GitWindow(id) {
		toggle = shipview.NeedsGit(sp, toggle)
	}
	var to []menus.MenuItem
	for g, group := range moveToGroups {
		if g > 0 {
			to = append(to, menus.Separator())
		}
		for _, k := range group {
			it := menus.MenuItem{
				Id: "move-to:" + dockKeys[k], Label: dockTitles[k], Radio: true, Ticked: u.docks.place[id] == k,
				Action: func() { u.moveToolWindow(id, k, uiview.TwNone) },
			}
			if it.Ticked {
				it.Disabled, it.Hint = true, u.windowTitle(id)+" is there already"
			}
			to = append(to, it)
		}
	}
	resizeKey := u.resizeHint(id)
	resize := menus.MenuItem{Id: "resize-" + spec.key(), Label: "Resize…", Hint: resizeKey, NoHint: resizeKey == "", Of: keymap.ResizeMode, Action: func() { u.resizeToolWindow(id) }}
	narrower := menus.MenuItem{Id: "resize-narrower-" + spec.key(), Label: "Resize Narrower", Hint: u.Hint(keymap.ResizeNarrower), Of: keymap.ResizeNarrower, Action: func() { u.resizeToolWindowWidth(id, false) }}
	wider := menus.MenuItem{Id: "resize-wider-" + spec.key(), Label: "Resize Wider", Hint: u.Hint(keymap.ResizeWider), Of: keymap.ResizeWider, Action: func() { u.resizeToolWindowWidth(id, true) }}
	return []menus.MenuItem{toggle, menus.Separator(), {Id: "move-to", Label: "Move To", Sub: to}, resize, narrower, wider, menus.Separator(), u.keepInSidebarItem(id)}
}

func (u *UI) keepInSidebarItem(id uiview.ToolWindowID) menus.MenuItem {
	spec := &toolWindows[id]
	kept := u.keptInSidebar(id)
	return menus.MenuItem{Id: keepInSidebarID + spec.key(), Label: "Keep in Sidebar", Ticked: kept, Action: func() {
		u.sink.Push(core.SetSidebarWindow{Window: spec.stateKey(), Off: kept, ByHand: true})
	}}
}

const keepInSidebarID = "keep-in-sidebar-"

func (u *UI) toggleToolWindow(id uiview.ToolWindowID) {
	if f := toolWindows[id].toggle; f != nil {
		f(u)
		return
	}
	if sp, ok := u.ActiveNoGit(); ok && uiview.GitWindow(id) && !u.docks.shown(id) {
		u.sayNoGit(sp)
		return
	}
	if u.docks.shown(id) {
		u.HideToolWindow(id)
	} else {
		u.ShowToolWindow(id)
	}
}

func (u *UI) railButton(id uiview.ToolWindowID) {
	if u.OverviewOpen() || u.Overview.Opening {
		u.overviewRailButton(id)
		return
	}
	u.toggleToolWindow(id)
}

func (u *UI) hideAllToolWindows() {
	if !u.docks.anyShown(dockLeftTop, dockLeftBottom, dockRightTop, dockRightBottom, dockBottomLeft, dockBottomRight) {
		back := u.hidTools
		u.hidTools = nil
		u.changeOpen(func() {
			for _, id := range back {
				u.ShowToolWindow(id)
			}
		})
		return
	}
	u.hidTools = nil
	u.changeOpen(func() {
		for id := uiview.TwSpaces; id < uiview.TwCount; id++ {
			if u.docks.shown(id) {
				u.hidTools = append(u.hidTools, id)
			}
			u.HideToolWindow(id)
		}
	})
	u.focusArea = u.RestArea()
}

func (u *UI) buttonStands(d *docks, id uiview.ToolWindowID) bool {
	return toolWindows[id].icon != nil && u.toolWindowAvailable(id) && (u.keptInSidebar(id) || d.shown(id))
}

func (u *UI) keptInSidebar(id uiview.ToolWindowID) bool {
	return u.state.Settings.InSidebar(toolWindows[id].stateKey())
}

func (u *UI) toolWindowAvailable(id uiview.ToolWindowID) bool {
	spec := toolWindows[id]
	return spec.available == nil || spec.available(u)
}

func (u *UI) toolWindowBody(id uiview.ToolWindowID) layout.Widget {
	if id == uiview.TwNone {
		return func(layout.Context) layout.Dimensions { return layout.Dimensions{} }
	}
	return func(gtx layout.Context) layout.Dimensions {
		dims := u.contain(gtx, "the "+toolWindows[id].title+" window", func(gtx layout.Context) layout.Dimensions {
			if len(u.state.Spaces) == 0 && toolWindows[id].withoutSpace == "" {
				return u.noSpaceWindow(gtx, id)
			}
			return toolWindows[id].body(u)(gtx)
		})
		return dims
	}
}

func (u *UI) noSpaceWindow(gtx layout.Context, id uiview.ToolWindowID) layout.Dimensions {
	spec := &toolWindows[id]
	none := func(layout.Context) layout.Dimensions { return layout.Dimensions{} }
	return u.ToolWindow(gtx, u.windowTitle(id), spec.area, none, func(gtx layout.Context) layout.Dimensions {
		return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.NoSpaceHint(gtx, spec.key(), func(c *reportpb.Usage) { c.NewSpace.OpenedFrom.ToolWindow++ })
		})
	})
}

func (u *UI) toolWindowHeight(id uiview.ToolWindowID, gtx layout.Context, below uiview.ToolWindowID, row bool) int {
	if f := toolWindows[id].height; f != nil {
		return f(u, gtx, below, row)
	}
	return gtx.Constraints.Max.Y / 2
}

const defaultMinHeight = theme.ToolHeaderHeight + 6*theme.RowHeight

func (u *UI) toolWindowMinHeight(id uiview.ToolWindowID) unit.Dp {
	if f := toolWindows[id].minHeight; f != nil {
		return f(u)
	}
	return defaultMinHeight
}
