package ui

import (
	"image/color"
	"slices"
	"strings"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type toolWindowID uint8

const (
	twNone toolWindowID = iota
	twSpaces
	twAgents
	twCommit
	twPulls
	twFind
	twFiles
	twConcierge
	twCompose
	twCount
)

type dock uint8

const (
	dockLeftTop dock = iota
	dockLeftBottom
	dockRightTop
	dockRightBottom
	dockCount
)

var (
	dockKeys   = [dockCount]string{core.DockLeftTop, core.DockLeftBottom, core.DockRightTop, core.DockRightBottom}
	dockTitles = [dockCount]string{"Left Top", "Left Bottom", "Right Top", "Right Bottom"}
)

type toolWindowSpec struct {
	strip     string
	title     string
	area      focusArea
	dock      dock
	action    keymap.Action
	icon      stripGlyph
	badge     func(*UI, layout.Context) layout.Widget
	badgeTip  func(*UI) string
	body      func(*UI) layout.Widget
	height    func(*UI, layout.Context) int
	minHeight func(*UI) unit.Dp
	available func(*UI) bool
	beta      core.BetaFeature
	onShow    func(*UI)
	toggle    func(*UI)
}

var toolWindows [twCount]toolWindowSpec

func init() {
	toolWindows = [twCount]toolWindowSpec{
		twSpaces: {
			strip: "strip:spaces", title: "Spaces", area: areaSpaces, dock: dockLeftTop, action: keymap.ToggleSpaces,
			icon: setIcon(func(ic *iconSet) *widget.Icon { return ic.spaces }),
			body: func(u *UI) layout.Widget { return u.spaces.layout(u) },
			height: func(u *UI, gtx layout.Context) int {
				n := len(u.spaces.rows(u))
				rows := max(n, 2)
				field := 0
				if f, ok := u.treeFilters[spacesNamesKey]; ok && f.open {
					field = gtx.Dp(treeFilterHeight)
				} else if n > 0 {
					rows++
				}
				return min(gtx.Dp(theme.ToolHeaderHeight)+field+rows*gtx.Dp(theme.RowHeight)+gtx.Dp(theme.PadSmall), gtx.Constraints.Max.Y/3)
			},
		},
		twAgents: {
			strip: "strip:agents", title: "Agents", area: areaAgents, dock: dockLeftBottom, action: keymap.ToggleAgents,
			icon: setIcon(func(ic *iconSet) *widget.Icon { return ic.agents }),
			body: func(u *UI) layout.Widget { return u.agents.layout(u) },
		},
		twCommit: {
			strip: "strip:commit", title: "Commit", area: areaCommit, dock: dockLeftBottom, action: keymap.ToggleCommit,
			icon: setIcon(func(ic *iconSet) *widget.Icon { return ic.commit }),
			body: func(u *UI) layout.Widget { return u.commit.layout(u) },
			minHeight: func(u *UI) unit.Dp {
				h := defaultMinHeight
				if !u.state.Settings.CommitFormHidden {
					h += commitFormHeight
				}
				return h
			},
			onShow: func(u *UI) {
				if wt, ok := u.dockWorktree(); ok {
					u.sink.Push(core.RefreshChanges{WorktreeID: wt.ID})
				}
			},
		},
		twPulls: {
			strip: "strip:pulls", title: "Pull Requests", area: areaPulls, dock: dockLeftBottom, action: keymap.TogglePullRequests,
			icon:  setIcon(func(ic *iconSet) *widget.Icon { return ic.pr }),
			badge: func(u *UI, gtx layout.Context) layout.Widget { return u.pullsUnread() },
			body:  func(u *UI) layout.Widget { return u.prs.layout(u) },
			onShow: func(u *UI) {
				if wt, ok := u.dockWorktree(); ok {
					u.sink.Push(core.RefreshPRs{WorktreeID: wt.ID})
				}
			},
		},
		twFind: {
			strip: "strip:find", title: "Find", area: areaFind, dock: dockLeftBottom, action: keymap.FindInFiles,
			body: func(u *UI) layout.Widget { return u.layoutFindWindow },
		},
		twFiles: {
			strip: "strip:files", title: "Worktree", area: areaFiles, dock: dockLeftBottom, action: keymap.ToggleFiles,
			icon:   setIcon(func(ic *iconSet) *widget.Icon { return ic.folder }),
			body:   func(u *UI) layout.Widget { return u.files.layout(u) },
			onShow: func(u *UI) { u.files.tracked = "" },
		},
		twConcierge: {
			strip: "strip:concierge", title: "Concierge", area: areaConcierge, dock: dockRightTop, action: keymap.ToggleConcierge,
			icon: func(_ *UI, gtx layout.Context, c color.NRGBA) layout.Dimensions {
				return hatIcon(gtx, gtx.Constraints.Max.X, c)
			},
			badge:     func(u *UI, gtx layout.Context) layout.Widget { return u.conciergeWaiting(gtx) },
			badgeTip:  (*UI).conciergeWaitingTip,
			toggle:    (*UI).toggleConcierge,
			body:      func(u *UI) layout.Widget { return u.conciergeBody },
			available: func(u *UI) bool { return u.conciergeSrc != nil },
			beta:      core.BetaConcierge,
		},
		twCompose: {
			strip: "strip:compose", title: "Compose", area: areaCompose, dock: dockRightTop, action: keymap.ToggleCompose,
			icon: setIcon(func(ic *iconSet) *widget.Icon { return ic.stack }),
			body: func(u *UI) layout.Widget { return u.composeBody },
		},
	}
}

type stripGlyph func(u *UI, gtx layout.Context, c color.NRGBA) layout.Dimensions

func setIcon(pick func(*iconSet) *widget.Icon) stripGlyph {
	return func(u *UI, gtx layout.Context, c color.NRGBA) layout.Dimensions {
		return drawIcon(gtx, pick(&u.icons), c)
	}
}

func (s *toolWindowSpec) key() string { return strings.TrimPrefix(s.strip, "strip:") }

func windowOfKey(key string) toolWindowID {
	for id := twSpaces; id < twCount; id++ {
		if toolWindows[id].key() == key {
			return id
		}
	}
	return twNone
}

func windowOfArea(a focusArea) toolWindowID {
	for id := twSpaces; id < twCount; id++ {
		if toolWindows[id].area == a {
			return id
		}
	}
	return twNone
}

type docks struct {
	place  [twCount]dock
	order  []toolWindowID
	active [dockCount]toolWindowID
}

func newDocks() docks {
	var d docks
	for id := twSpaces; id < twCount; id++ {
		d.place[id] = toolWindows[id].dock
		d.order = append(d.order, id)
	}
	return d
}

func (d *docks) load(places []core.ToolWindowPlace) {
	var order []toolWindowID
	for _, p := range places {
		id, k := windowOfKey(p.Window), slices.Index(dockKeys[:], p.Dock)
		if id == twNone || k < 0 || slices.Contains(order, id) {
			continue
		}
		d.place[id] = dock(k)
		order = append(order, id)
	}
	for id := twSpaces; id < twCount; id++ {
		if !slices.Contains(order, id) {
			order = append(order, id)
		}
	}
	d.order = order
}

func (d *docks) layout() []core.ToolWindowPlace {
	places := make([]core.ToolWindowPlace, 0, len(d.order))
	for _, id := range d.order {
		places = append(places, core.ToolWindowPlace{Window: toolWindows[id].key(), Dock: dockKeys[d.place[id]]})
	}
	return places
}

func (d *docks) in(k dock) []toolWindowID {
	var ids []toolWindowID
	for _, id := range d.order {
		if d.place[id] == k {
			ids = append(ids, id)
		}
	}
	return ids
}

func (d *docks) move(id toolWindowID, k dock, before toolWindowID) {
	shown := d.shown(id)
	d.hide(id)
	d.order = slices.DeleteFunc(d.order, func(o toolWindowID) bool { return o == id })
	d.place[id] = k
	at := len(d.order)
	if before != twNone && before != id && d.place[before] == k {
		at = slices.Index(d.order, before)
	} else if others := d.in(k); len(others) > 0 {
		at = slices.Index(d.order, others[len(others)-1]) + 1
	}
	d.order = slices.Insert(d.order, at, id)
	if shown {
		d.show(id)
	}
}

func (d *docks) shown(id toolWindowID) bool {
	return id != twNone && d.active[d.place[id]] == id
}

func (d *docks) anyShown(ks ...dock) bool {
	for _, k := range ks {
		if d.active[k] != twNone {
			return true
		}
	}
	return false
}

func (d *docks) show(id toolWindowID) {
	d.active[d.place[id]] = id
}

func (d *docks) hide(id toolWindowID) {
	if d.shown(id) {
		d.active[d.place[id]] = twNone
	}
}

func (d *docks) openKeys() []string {
	keys := []string{}
	for _, id := range d.active {
		if id != twNone && id != twFind {
			keys = append(keys, toolWindows[id].key())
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
	keys := u.state.OpenToolWindows
	if keys == nil {
		keys = []string{toolWindows[twSpaces].key(), toolWindows[twAgents].key()}
	}
	for _, key := range keys {
		id := windowOfKey(key)
		if id == twNone || id == twFind || !u.toolWindowAvailable(id) {
			continue
		}
		u.docks.show(id)
		if f := toolWindows[id].onShow; f != nil {
			f(u)
		}
	}
}

func (u *UI) showToolWindow(id toolWindowID) {
	if u.docks.shown(id) || !u.toolWindowAvailable(id) {
		return
	}
	u.changeOpen(func() {
		off := u.docks.active[u.docks.place[id]]
		u.docks.show(id)
		if off != twNone && u.focusArea == toolWindows[off].area {
			u.focusArea = u.restArea()
		}
	})
	if f := toolWindows[id].onShow; f != nil {
		f(u)
	}
}

func (u *UI) hideToolWindow(id toolWindowID) {
	if !u.docks.shown(id) {
		return
	}
	u.changeOpen(func() { u.docks.hide(id) })
	if u.focusArea == toolWindows[id].area {
		u.focusArea = u.restArea()
		u.focusedTab = ""
	}
}

func (u *UI) moveToolWindow(id toolWindowID, k dock, before toolWindowID) {
	off := twNone
	if u.docks.shown(id) && u.docks.place[id] != k {
		off = u.docks.active[k]
	}
	prev := u.docks.layout()
	u.changeOpen(func() { u.docks.move(id, k, before) })
	next := u.docks.layout()
	if slices.Equal(prev, next) {
		return
	}
	if off != twNone && u.focusArea == toolWindows[off].area {
		u.focusArea = u.restArea()
	}
	def := newDocks()
	if slices.Equal(next, def.layout()) {
		next = nil
	}
	u.sink.Push(core.SetToolWindowLayout{Places: next})
}

func (u *UI) toolWindowMenu(id toolWindowID) []menuItem {
	spec := &toolWindows[id]
	toggle := menuItem{id: "show-" + spec.key(), label: "Show " + spec.title, hint: u.hint(spec.action), action: func() { u.toggleToolWindow(id) }}
	if u.docks.shown(id) {
		toggle.id, toggle.label = "hide-"+spec.key(), "Hide "+spec.title
	} else if sp, ok := u.activeNoGit(); ok && gitWindow(id) {
		toggle = needsGit(sp, toggle)
	}
	var to []menuItem
	for k := range dockCount {
		to = append(to, menuItem{
			id: "move-to:" + dockKeys[k], label: dockTitles[k], ticked: u.docks.place[id] == k,
			action: func() { u.moveToolWindow(id, k, twNone) },
		})
	}
	return []menuItem{toggle, separator(), {id: "move-to", label: "Move To", sub: to}}
}

func (u *UI) toggleToolWindow(id toolWindowID) {
	if f := toolWindows[id].toggle; f != nil {
		f(u)
		return
	}
	if sp, ok := u.activeNoGit(); ok && gitWindow(id) && !u.docks.shown(id) {
		u.sayNoGit(sp)
		return
	}
	if u.docks.shown(id) {
		u.hideToolWindow(id)
	} else {
		u.showToolWindow(id)
	}
}

func (u *UI) railButton(id toolWindowID) {
	if u.overviewOpen() || u.overview.opening {
		u.overviewRailButton(id)
		return
	}
	u.toggleToolWindow(id)
}

func (u *UI) hideAllToolWindows() {
	if !u.docks.anyShown(dockLeftTop, dockLeftBottom, dockRightTop, dockRightBottom) {
		return
	}
	u.changeOpen(func() {
		for id := twSpaces; id < twCount; id++ {
			u.hideToolWindow(id)
		}
	})
	u.focusArea = u.restArea()
}

func (u *UI) toolWindowAvailable(id toolWindowID) bool {
	spec := toolWindows[id]
	if spec.beta != "" && !u.beta(spec.beta) {
		return false
	}
	return spec.available == nil || spec.available(u)
}

func (u *UI) toolWindowBody(id toolWindowID) layout.Widget {
	if id == twNone {
		return func(layout.Context) layout.Dimensions { return layout.Dimensions{} }
	}
	return func(gtx layout.Context) layout.Dimensions {
		return u.contain(gtx, "the "+toolWindows[id].title+" window", func(gtx layout.Context) layout.Dimensions {
			return toolWindows[id].body(u)(gtx)
		})
	}
}

func (u *UI) toolWindowHeight(id toolWindowID, gtx layout.Context) int {
	if f := toolWindows[id].height; f != nil {
		return f(u, gtx)
	}
	return gtx.Constraints.Max.Y / 2
}

const defaultMinHeight = theme.ToolHeaderHeight + 6*theme.RowHeight

func (u *UI) toolWindowMinHeight(id toolWindowID) unit.Dp {
	if f := toolWindows[id].minHeight; f != nil {
		return f(u)
	}
	return defaultMinHeight
}
