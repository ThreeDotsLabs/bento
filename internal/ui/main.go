package ui

import (
	"image"
	"image/color"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type tabsView struct {
	newTab       widget.Clickable
	newMenu      menu
	scrollX      int
	hscroll      int
	shown        core.ID
	shownIdx     int
	drag         tabDrag
	slide        tabSlide
	hidden       []core.ID
	hiddenWorst  core.Status
	hiddenAgents bool
	more         widget.Clickable
	moreMenu     menu
}

const (
	tabMaxWidth   unit.Dp = 240
	tabMoreWidth  unit.Dp = 52
	tabMoreHeight unit.Dp = 28
)

func (v *tabsView) layout(u *UI) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(theme.TabHeight))
		gtx.Constraints = layout.Exact(size)
		fillRect(gtx, size, theme.Surface)
		wt, ok := u.state.ActiveWorktree()
		if !ok {
			return layout.Dimensions{Size: size}
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				plus := op.Record(gtx.Ops)
				plusDims := v.plus(u, gtx)
				plusCall := plus.Stop()
				runW := 0
				if sp, ok := u.state.Space(u.state.ActiveSpaceID); ok && u.runShown(sp, wt) {
					rgtx := gtx
					rgtx.Constraints.Min = image.Point{}
					run := op.Record(gtx.Ops)
					runDims := layout.Inset{Left: theme.PadSmall, Right: theme.PadSmall}.Layout(rgtx, func(gtx layout.Context) layout.Dimensions {
						return u.runButton(gtx, sp, wt)
					})
					runCall := run.Stop()
					runW = runDims.Size.X
					t := op.Offset(image.Pt(gtx.Constraints.Max.X-runW, (gtx.Constraints.Max.Y-runDims.Size.Y)/2)).Push(gtx.Ops)
					runCall.Add(gtx.Ops)
					t.Pop()
				}
				sgtx := gtx
				sgtx.Constraints = layout.Constraints{Max: image.Pt(gtx.Constraints.Max.X-plusDims.Size.X-runW, gtx.Constraints.Max.Y)}
				strip := v.strip(u, sgtx, wt)
				x := strip.Size.X
				if len(v.hidden) > 0 {
					t := op.Offset(image.Pt(x, 0)).Push(gtx.Ops)
					x += v.moreButton(u, gtx, wt).Size.X
					t.Pop()
				}
				t := op.Offset(image.Pt(x, (gtx.Constraints.Max.Y-plusDims.Size.Y)/2)).Push(gtx.Ops)
				plusCall.Add(gtx.Ops)
				t.Pop()
				return layout.Dimensions{Size: gtx.Constraints.Max}
			}),
			layout.Rigid(hline(theme.Border)),
		)
	}
}

func (v *tabsView) moreButton(u *UI, gtx layout.Context, wt core.Worktree) layout.Dimensions {
	room := image.Pt(gtx.Dp(tabMoreWidth), gtx.Constraints.Max.Y)
	gap := gtx.Dp(theme.PadSmall)
	size := image.Pt(room.X-gap, gtx.Dp(tabMoreHeight))
	defer op.Offset(image.Pt(gap, (room.Y-size.Y)/2)).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(size)
	m := &v.moreMenu
	m.area.Activation = pointer.ButtonPrimary
	m.area.AbsolutePosition = true
	m.width = tabMaxWidth + 40
	m.numbered = true
	n := len(v.hidden)
	button := func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints = layout.Exact(size)
		return v.more.Layout(gtx, labelled("btn:tabs-more", func(gtx layout.Context) layout.Dimensions {
			open := m.area.Active()
			held := !open && u.held(&v.more, "btn:tabs-more")
			if open || held || v.more.Hovered() {
				bg := theme.SurfaceRaised
				switch {
				case open:
					bg = theme.Selected
				case held:
					bg = theme.Pressed
				}
				fillRoundRect(gtx, size, bg, gtx.Dp(theme.Radius))
			}
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !v.hiddenAgents {
							return layout.Dimensions{}
						}
						return layout.Inset{Right: theme.PadSmall}.Layout(gtx,
							labelledBox("tabs-more-dot:"+v.hiddenWorst.String(), u.dotWidget(v.hiddenWorst, false)))
					}),
					layout.Rigid(labelledBox("tabs-more-count:"+strconv.Itoa(n),
						u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.Text, strconv.Itoa(n)).Layout)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return smallIconColour(gtx, u.icons.dropdown, theme.IconChevron, theme.TextDim)
					}),
				)
			})
		}))
	}
	trigger := func(gtx layout.Context) layout.Dimensions {
		if m.area.Active() {
			return button(gtx)
		}
		title := "1 tab out of sight"
		if n != 1 {
			title = strconv.Itoa(n) + " tabs out of sight"
		}
		return u.tipWith(gtx, "btn:tabs-more", title, "", tipBelowEnd, button)
	}
	m.layoutLazy(u, gtx, trigger, func() []menuItem {
		items := make([]menuItem, 0, len(v.hidden))
		for _, tab := range wt.Tabs {
			if !slices.Contains(v.hidden, tab.ID) {
				continue
			}
			item := menuItem{id: "hidden-tab:" + string(tab.ID), label: tab.Title, action: func() {
				v.shown = ""
				u.selectTab(tab.ID)
			}}
			if f := u.tabFile(wt, tab); f != "" {
				item.icon = f
			} else {
				item.dot, item.status, item.dotNone = true, u.state.TabStatus(tab.ID), tabKind(tab) != core.PaneAgent
			}
			items = append(items, item)
		}
		return numberRows(items)
	})
	return layout.Dimensions{Size: room}
}

func (u *UI) tabFile(wt core.Worktree, tab core.Tab) string {
	if tab.Kind() == core.PaneEditor {
		return tab.Active().Path
	}
	return u.diffTabFile(wt, tab)
}

func (v *tabsView) plus(u *UI, gtx layout.Context) layout.Dimensions {
	gtx.Constraints.Min = image.Point{}
	return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		m := &v.newMenu
		m.area.Activation = pointer.ButtonPrimary
		m.area.AbsolutePosition = true
		m.first = true
		m.numbered = true
		button := func(gtx layout.Context) layout.Dimensions {
			return u.iconButton(gtx, &v.newTab, "btn:new-tab", u.icons.add, m.area.Active() || u.popup.kind == popupNewTab, 28)
		}
		trigger := func(gtx layout.Context) layout.Dimensions {
			if m.area.Active() {
				return button(gtx)
			}
			return u.actionTip(gtx, "btn:new-tab", "", keymap.NewTab, tipBelow, button)
		}
		return m.layoutLazy(u, gtx, trigger, func() []menuItem {
			items := u.newTabMenu()
			m.width = 0
			if len(items) > 3 {
				m.width = 420
			}
			return items
		})
	})
}

func (v *tabsView) strip(u *UI, gtx layout.Context, wt core.Worktree) layout.Dimensions {
	avail, h := gtx.Constraints.Max.X, gtx.Constraints.Max.Y
	type placed struct {
		call op.CallOp
		x, w int
	}
	tabs := make([]placed, len(wt.Tabs))
	total, activeIdx := 0, -1
	for i, tab := range wt.Tabs {
		tgtx := gtx
		tgtx.Constraints = layout.Constraints{Max: image.Pt(min(avail, gtx.Dp(tabMaxWidth)), h)}
		m := op.Record(gtx.Ops)
		dims := v.tab(u, wt, tab, i, tab.ID == wt.ActiveTabID)(tgtx)
		tabs[i] = placed{call: m.Stop(), x: total, w: dims.Size.X}
		if tab.ID == wt.ActiveTabID {
			activeIdx = i
		}
		total += dims.Size.X
	}
	if total > avail {
		avail = max(avail-gtx.Dp(tabMoreWidth), 0)
	}
	limit := max(0, total-avail)
	xs, ws := make([]int, len(tabs)), make([]int, len(tabs))
	for i, p := range tabs {
		xs[i], ws[i] = p.x, p.w
	}
	dragged := func() (from, dx int) {
		for i, tab := range wt.Tabs {
			if tab.ID == v.drag.id {
				return i, int(v.drag.x-v.drag.pressX) + v.scrollX - v.drag.pressScroll
			}
		}
		return -1, 0
	}
	v.drag.update(u, gtx, v.scrollX,
		func(x int) (core.Tab, bool) {
			for i, p := range tabs {
				if x >= p.x && x < p.x+p.w {
					return wt.Tabs[i], true
				}
			}
			return core.Tab{}, false
		},
		func() (int, int) {
			from, dx := dragged()
			if from < 0 {
				return -1, -1
			}
			_, target, _, _ := tabSlots(xs, ws, from, dx)
			return from, target
		})
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &v.hscroll, Kinds: pointer.Scroll,
			ScrollX: pointer.ScrollRange{Min: -v.scrollX, Max: limit - v.scrollX},
			ScrollY: pointer.ScrollRange{Min: -v.scrollX, Max: limit - v.scrollX}})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok && e.Kind == pointer.Scroll {
			d := e.Scroll.X
			if d == 0 {
				d = e.Scroll.Y
			}
			v.scrollX += int(d)
		}
	}
	if activeIdx >= 0 && (wt.ActiveTabID != v.shown || activeIdx != v.shownIdx) {
		v.shown, v.shownIdx = wt.ActiveTabID, activeIdx
		v.scrollX = revealScroll(v.scrollX, tabs[activeIdx].x, tabs[activeIdx].x+tabs[activeIdx].w, avail)
	}
	v.scrollX = v.drag.autoScroll(gtx, v.scrollX, limit, avail)
	v.scrollX = min(max(v.scrollX, 0), limit)
	v.noteHidden(u, wt, xs, ws, avail, limit > 0)
	from, held := -1, -1
	if v.drag.moving || v.drag.landing {
		var dx int
		from, dx = dragged()
		if from >= 0 {
			_, _, gapX, placed := tabSlots(xs, ws, from, dx)
			if v.drag.landing {
				placed[from] = gapX
			} else {
				held = from
			}
			for i := range tabs {
				tabs[i].x = placed[i]
			}
		}
	}
	if v.drag.landing {
		v.drag.reset()
	}
	ids := make([]core.ID, len(tabs))
	placedXs := make([]int, len(tabs))
	for i, tab := range wt.Tabs {
		ids[i], placedXs[i] = tab.ID, tabs[i].x
	}
	v.slide.step(gtx, ids, xs, placedXs, held, held >= 0)
	for i := range tabs {
		tabs[i].x = placedXs[i]
	}
	size := image.Pt(min(total, avail), h)
	stack := clip.Rect{Max: size}.Push(gtx.Ops)
	event.Op(gtx.Ops, &v.hscroll)
	event.Op(gtx.Ops, &v.drag.tag)
	semantic.LabelOp("tabs").Add(gtx.Ops)
	off := op.Offset(image.Pt(-v.scrollX, 0)).Push(gtx.Ops)
	order := make([]int, 0, len(tabs))
	for i := range tabs {
		if i != from {
			order = append(order, i)
		}
	}
	if from >= 0 {
		order = append(order, from)
	}
	for _, i := range order {
		t := op.Offset(image.Pt(tabs[i].x, 0)).Push(gtx.Ops)
		tabs[i].call.Add(gtx.Ops)
		t.Pop()
	}
	off.Pop()
	stack.Pop()
	return layout.Dimensions{Size: size}
}

func (v *tabsView) noteHidden(u *UI, wt core.Worktree, xs, ws []int, avail int, overflow bool) {
	v.hidden, v.hiddenWorst, v.hiddenAgents = v.hidden[:0], core.Idle, false
	if !overflow {
		return
	}
	for i, tab := range wt.Tabs {
		if xs[i] >= v.scrollX && xs[i]+ws[i] <= v.scrollX+avail {
			continue
		}
		v.hidden = append(v.hidden, tab.ID)
		if len(tab.Panes) > 0 && tabKind(tab) == core.PaneAgent {
			v.hiddenAgents = true
			v.hiddenWorst = core.Worst(v.hiddenWorst, u.state.TabStatus(tab.ID))
		}
	}
}

func revealScroll(scroll, x0, x1, avail int) int {
	if x1-scroll > avail {
		scroll = x1 - avail
	}
	if x0 < scroll {
		scroll = x0
	}
	return scroll
}

func (u *UI) tabSandboxMark(gtx layout.Context, tab core.Tab) layout.Dimensions {
	if len(tab.Panes) == 0 {
		return layout.Dimensions{}
	}
	p := tab.Active()
	sp, _, _, ok := u.state.Pane(p.ID)
	if !ok || !sandbox.PickedByPane(sp, p) {
		return layout.Dimensions{}
	}
	t := *p.SandboxPick
	return layout.Inset{Left: theme.PadSmall}.Layout(gtx, labelledBox("tab-sandbox:"+string(tab.ID),
		sbIcon(u.sbIcons.types[t], sbAmber(), 12)))
}

func (v *tabsView) tab(u *UI, wt core.Worktree, tab core.Tab, idx int, active bool) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		st := u.row(tab.ID)
		return st.menu.layoutLazy(u, gtx, v.tabBody(u, st, wt, tab, idx, active), func() []menuItem { return u.tabMenu(wt, tab, idx) })
	}
}

func (v *tabsView) tabBody(u *UI, st *rowState, wt core.Worktree, tab core.Tab, idx int, active bool) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		closed, closeNow := false, false
		for {
			c, ok := st.extra.Update(gtx)
			if !ok {
				break
			}
			closed = true
			if c.Modifiers.Contain(key.ModAlt) {
				closeNow = true
			}
		}
		clicked := st.click.Clicked(gtx)
		_, pressed := u.pressedNow(gtx, &st.click)
		switch {
		case closed && closeNow:
			u.closeTabNow(tab)
		case closed:
			u.closeTab(tab)
		case pressed && !st.extra.Hovered() && !u.rename.active(renameTab, tab.ID):
			u.selectTab(tab.ID)
		case clicked && !endedPress(gtx, &st.click):
			u.selectTab(tab.ID)
		case middleClicked(gtx, st):
			u.closeTab(tab)
		}
		cut := false
		dims := u.hoverArea(gtx, &st.tip, func(gtx layout.Context) layout.Dimensions {
			return v.tabBox(u, gtx, st, wt, tab, active, &cut)
		})
		split := len(tab.Panes) > 1
		if (cut || split) && st.tip.showing(gtx.Now) && u.modal() == "" && !st.menu.area.Active() && !v.drag.moving {
			u.tooltipBox(gtx, "tooltip:tab:"+string(tab.ID), dims.Size, tipBelow, 420, func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUI, theme.TextSizeSmall, theme.Text, tab.Title)
				l.MaxLines = 0
				chord := layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if idx >= len(keymap.SelectTabActions) {
						return layout.Dimensions{}
					}
					h := u.hint(keymap.SelectTabActions[idx])
					if h == "" {
						return layout.Dimensions{}
					}
					return labelledBox("tab-chord:"+string(tab.ID), u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, h).Layout)(gtx)
				})
				if !split {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(l.Layout), chord)
				}
				panes := strconv.Itoa(len(tab.Panes)) + " panes"
				note := ""
				if tab.Zoomed {
					note = "one zoomed over the others"
					if h := u.hint(keymap.ZoomPane); h != "" {
						note += " · " + h + " shows them all"
					}
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(l.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
							layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, panes).Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if note == "" {
									return layout.Dimensions{}
								}
								return layout.Inset{Left: theme.Pad}.Layout(gtx, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, note).Layout)
							}),
						)
					}),
					chord,
				)
			})
		}
		return dims
	}
}

func (u *UI) tabPanesMark(gtx layout.Context, tab core.Tab) layout.Dimensions {
	n := len(tab.Panes)
	if n < 2 {
		return layout.Dimensions{}
	}
	id := "tab-panes:" + string(tab.ID) + ":" + strconv.Itoa(n)
	if tab.Zoomed {
		id += ":zoomed"
	}
	return layout.Inset{Left: theme.Pad}.Layout(gtx, labelledBox(id, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				w, h := gtx.Dp(12), gtx.Dp(10)
				ink := theme.TextDim
				if tab.Zoomed {
					ink = theme.Accent
				}
				u.strokes.rrect(gtx, image.Rect(0, 0, w, h), gtx.Dp(1), 1, ink)
				if tab.Zoomed {
					in := gtx.Dp(3)
					fillRectAt(gtx, image.Rect(in, in, w-in, h-in), ink)
				} else {
					fillRectAt(gtx, image.Rect(w/2, 1, w/2+1, h-1), ink)
					fillRectAt(gtx, image.Rect(w/2, h/2, w-1, h/2+1), ink)
				}
				return layout.Dimensions{Size: image.Pt(w, h)}
			}),
			hspace(theme.PadSmall),
			layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, strconv.Itoa(n)).Layout),
		)
	}))
}

func (v *tabsView) tabBox(u *UI, gtx layout.Context, st *rowState, wt core.Worktree, tab core.Tab, active bool, cut *bool) layout.Dimensions {
	status := u.state.TabStatus(tab.ID)
	titled, _ := tab.TitlePane()
	hasAgent := titled.AgentID != ""
	showClose := active || st.click.Hovered() || st.extra.Hovered()
	preview := (tab.Kind() == core.PaneEditor || tab.Kind() == core.PaneLogs) && !tab.Active().Pinned
	dirty := u.editorTabDirty(tab)
	return st.click.Layout(gtx, labelled("tab:"+string(tab.ID), func(gtx layout.Context) layout.Dimensions {
		h := gtx.Dp(theme.TabHeight) - 1
		gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = h, h
		m := op.Record(gtx.Ops)
		labelFont, labelColour := tabTitleFace(active, preview)
		dims := layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad + 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if g, ok := u.tabGlyphFor(wt, tab); ok {
							return glyphWidget("tab-icon:"+string(tab.ID), g, gtx.Dp(theme.IconInline))(gtx)
						}
						if !hasAgent && tab.ShellMark(gtx.Now) == core.ShellMarkBusy {
							return labelledBox("tab-busy:"+string(tab.ID), u.loader(theme.StatusColor(core.Working), loaderSmall))(gtx)
						}
						return u.pulsedDotWidget(status, !hasAgent, u.tabPulse(tab.ID, status))(gtx)
					}),
					hspace(theme.Pad),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						f := u.diffTabFile(wt, tab)
						if f == "" {
							return layout.Dimensions{}
						}
						return layout.Inset{Right: theme.PadSmall}.Layout(gtx, u.fileIcon("tab:"+string(tab.ID), f, theme.IconInline))
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if u.diffTabFile(wt, tab) == "" || !u.diff.hasUnseen() {
							return layout.Dimensions{}
						}
						return layout.Inset{Right: theme.PadSmall}.Layout(gtx, u.unseenDot("tab-unseen:"+string(tab.ID)))
					}),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = 0
						if u.rename.active(renameTab, tab.ID) {
							return u.rename.editor(u, gtx, "rename:"+string(tab.ID))
						}
						dims, short := labelCut(gtx, u.label(labelFont, theme.TextSize, labelColour, tab.Title))
						*cut = short
						return dims
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.tabShellMark(gtx, tab) }),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.tabAgentMark(gtx, tab) }),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.tabPanesMark(gtx, tab) }),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.tabStartNote(gtx, tab) }),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.tabSandboxMark(gtx, tab) }),
					hspace(theme.Pad),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return st.extra.Layout(gtx, labelled("tab-close:"+string(tab.ID), func(gtx layout.Context) layout.Dimensions {
							px := gtx.Dp(16)
							gtx.Constraints = layout.Exact(image.Pt(px, px))
							if dirty && !st.extra.Hovered() {
								return layout.Center.Layout(gtx, labelledBox("tab-dirty:"+string(tab.ID), func(gtx layout.Context) layout.Dimensions {
									d := gtx.Dp(7)
									fillRoundRectAt(gtx, image.Rect(0, 0, d, d), theme.StatusColor(core.Working), d/2)
									return layout.Dimensions{Size: image.Pt(d, d)}
								}))
							}
							if !showClose {
								return layout.Dimensions{Size: gtx.Constraints.Max}
							}
							colour := theme.TextDim
							if st.extra.Hovered() {
								colour = theme.Text
							}
							return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return smallIconColour(gtx, u.icons.close, theme.IconChevron, colour)
							})
						}))
					}),
				)
			})
		})
		content := m.Stop()
		dims.Size.Y = h
		switch {
		case active:
			fillRectAt(gtx, image.Rect(0, 0, dims.Size.X, h+1), theme.Bg)
			underline := theme.Accent
			if u.focusArea != areaPane {
				underline = theme.TextFaint
			}
			fillRectAt(gtx, image.Rect(0, h-1, dims.Size.X, h+1), underline)
		case st.click.Hovered():
			fillRectAt(gtx, image.Rect(0, 0, dims.Size.X, h), theme.Hover)
		}
		st.middleSize = dims.Size
		defer clip.Rect{Max: dims.Size}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &st.middle)
		content.Add(gtx.Ops)
		return dims
	}))
}

func tabTitleFace(active, preview bool) (font.Font, color.NRGBA) {
	face, ink := theme.FontUI, theme.TextDim
	if active {
		face, ink = theme.FontUIMedium, theme.Text
	}
	if preview {
		face.Style = font.Italic
	}
	return face, ink
}

func labelCut(gtx layout.Context, l material.LabelStyle) (layout.Dimensions, bool) {
	m := op.Record(gtx.Ops)
	paint.ColorOp{Color: l.Color}.Add(gtx.Ops)
	colour := m.Stop()
	tl := widget.Label{Alignment: l.Alignment, MaxLines: l.MaxLines, Truncator: l.Truncator, WrapPolicy: l.WrapPolicy, LineHeight: l.LineHeight, LineHeightScale: l.LineHeightScale}
	dims, info := tl.LayoutDetailed(gtx, l.Shaper, l.Font, l.TextSize, l.Text, colour)
	return dims, info.Truncated > 0
}

func middleClicked(gtx layout.Context, st *rowState) bool {
	clicked := false
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &st.middle, Kinds: pointer.Press | pointer.Release | pointer.Cancel})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch e.Kind {
		case pointer.Press:
			st.middleDown = e.Buttons.Contain(pointer.ButtonTertiary)
		case pointer.Release:
			if st.middleDown && !e.Buttons.Contain(pointer.ButtonTertiary) {
				st.middleDown = false
				clicked = e.Position.X >= 0 && e.Position.Y >= 0 && e.Position.X < float32(st.middleSize.X) && e.Position.Y < float32(st.middleSize.Y)
			}
		case pointer.Cancel:
			st.middleDown = false
		}
	}
	return clicked
}

type paneView struct {
	focus       widget.Clickable
	newAgent    widget.Clickable
	newShell    widget.Clickable
	startWork   widget.Clickable
	dividers    map[string]*paneDivider
	rects       map[core.ID]image.Rectangle
	rectsTab    core.ID
	area        image.Point
	marked      core.ID
	markedFaint bool
	asked       core.ID
}

func (v *paneView) layout(u *UI) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		fill(gtx, theme.Bg)
		v.marked, v.markedFaint = "", false
		tab, ok := u.state.ActiveTab()
		if !ok || len(tab.Panes) == 0 {
			return v.layoutEmpty(u, gtx)
		}
		pane := tab.Active()
		if pane.Kind == core.PaneDiff || pane.Kind == core.PanePR {
			u.noteShownTab(tab.ID)
		}
		if pane.Kind == core.PaneEditor {
			wt, _ := u.state.ActiveWorktree()
			u.autoFocusEditor(gtx, tab, pane)
			return u.code.layout(u, gtx, wt, pane)
		}
		if pane.Kind == core.PaneDiff {
			wt, _ := u.state.ActiveWorktree()
			return u.diff.layout(u, gtx, wt, u.diffTabSrc(wt))
		}
		if pane.Kind == core.PanePR {
			wt, _ := u.state.ActiveWorktree()
			return u.prTab.layout(u, gtx, wt, pane.PR)
		}
		if pane.Kind == core.PaneSandboxes {
			return layout.UniformInset(theme.Pad*2).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.sandboxesPage(gtx, pane)
			})
		}
		if pane.Kind == core.PanePerf {
			u.perfTab.inTab = true
			return layout.UniformInset(theme.Pad).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.layoutPerf(gtx, &u.perfTab)
			})
		}
		if pane.Kind == core.PanePushed {
			wt, _ := u.state.ActiveWorktree()
			return u.layoutPushed(gtx, wt, tab, pane.Pushed)
		}
		if pane.Kind == core.PaneShip {
			wt, _ := u.state.ActiveWorktree()
			u.noteShownTab(tab.ID)
			return u.layoutShipTab(gtx, wt, tab)
		}
		u.autoFocus(gtx, tab, pane)
		return v.layoutPanes(u, gtx, tab)
	}
}

func (v *paneView) layoutEmpty(u *UI, gtx layout.Context) layout.Dimensions {
	wt, hasWorktree := u.state.ActiveWorktree()
	if v.focus.Clicked(gtx) {
		u.openNewSpace()
	}
	if v.startWork.Clicked(gtx) {
		u.openStartAsk()
	}
	if u.demo.watch.Clicked(gtx) && u.demoOffered() {
		u.watchDemo()
	}
	if hasWorktree && v.newAgent.Clicked(gtx) {
		u.sink.Push(core.NewTab{WorktreeID: wt.ID, Kind: core.PaneAgent})
	}
	if hasWorktree && v.newShell.Clicked(gtx) {
		u.newShellTab(wt, u.activeTabIn(wt))
	}
	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.label(theme.FontUI, theme.TextSizeTitle, theme.TextDim, "No agent session open").Layout),
			vspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				switch {
				case hasWorktree:
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							sp, _ := u.state.Space(u.state.ActiveSpaceID)
							return u.button(gtx, &v.newAgent, "btn:new-agent-tab-empty", u.newAgentTabLabel(sp), true)
						}),
						hspace(theme.Pad),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.button(gtx, &v.newShell, "btn:new-shell-tab-empty", "New Shell Tab", false)
						}),
					)
				case len(u.state.Spaces) > 0:
					return u.dim("Open a worktree in the sidebar.").Layout(gtx)
				default:
					return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(u.dim("Add a folder, or start from an issue or pull request link: bento clones it and starts.").Layout),
						vspace(theme.Pad),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return u.button(gtx, &v.focus, "btn:new-space-empty", "New Space…", true)
								}),
								hspace(theme.Pad),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return u.button(gtx, &v.startWork, "btn:start-work-empty", "Start Work from a Link…", false)
								}),
							)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if !u.demoOffered() {
								return layout.Dimensions{}
							}
							return layout.Inset{Top: theme.Pad}.Layout(gtx, u.withBetaMark(core.BetaDemo, func(gtx layout.Context) layout.Dimensions {
								return u.quietLink(gtx, &u.demo.watch, "btn:watch-demo", "Watch the demo")
							}))
						}),
					)
				}
			}),
		)
	})
}

func (u *UI) autoFocus(gtx layout.Context, tab core.Tab, pane core.Pane) {
	if u.modal() != "" {
		return
	}
	paneChanged := u.shownPane != pane.ID
	u.shownPane = pane.ID
	if !u.noteShownTab(tab.ID) && !paneChanged && !u.refocus {
		return
	}
	u.refocus = false
	if u.focusArea != areaPane {
		return
	}
	st := u.term.state(pane.ID)
	if st.find.open {
		st.find.focusQuery = true
		return
	}
	gtx.Execute(key.FocusCmd{Tag: &st.tag})
}

func (u *UI) autoFocusEditor(gtx layout.Context, tab core.Tab, pane core.Pane) {
	if u.modal() != "" {
		return
	}
	if !u.noteShownTab(tab.ID) && !u.refocus {
		return
	}
	u.refocus = false
	if u.focusArea != areaPane {
		return
	}
	st := u.code.state(pane.ID).shown()
	if wt, ok := u.state.ActiveWorktree(); ok && !u.keep.takeLeaveReveal() {
		u.revealFile(wt.ID, pane.Path)
	}
	if st.find.open {
		st.find.focusQuery = true
		return
	}
	gtx.Execute(key.FocusCmd{Tag: &st.tag})
}

func (u *UI) noteShownTab(id core.ID) bool {
	if u.focusedTab == id {
		return false
	}
	if u.focusedTab != "" {
		u.previousTab = u.focusedTab
	}
	u.focusedTab = id
	return true
}

func (u *UI) newShellTab(wt core.Worktree, from core.Tab) {
	u.sink.Push(core.NewTab{WorktreeID: wt.ID, Kind: core.PaneShell, Dir: tabDir(wt, from)})
}

func (u *UI) shellHereItem(wt core.Worktree, dir string) menuItem {
	return menuItem{id: "dir-new-shell-tab", label: "New Shell Tab Here", action: func() {
		u.sink.Push(core.NewTab{WorktreeID: wt.ID, Kind: core.PaneShell, Dir: filepath.Join(wt.Path, dir)})
		u.focusArea = areaPane
	}}
}

func fileManagerName() string {
	if runtime.GOOS == "darwin" {
		return "Finder"
	}
	return "File Manager"
}

func (u *UI) finderItem(wt core.Worktree, dir string) menuItem {
	return menuItem{id: "dir-open-finder", label: "Open in " + fileManagerName(), action: func() {
		u.sink.Push(core.OpenLink{Target: filepath.Join(wt.Path, dir), Kind: core.LinkURL})
	}}
}

func (u *UI) activeTabIn(wt core.Worktree) core.Tab {
	if wt.ID != u.state.ActiveWorktreeID {
		return core.Tab{}
	}
	for _, t := range wt.Tabs {
		if t.ID == wt.ActiveTabID {
			return t
		}
	}
	return core.Tab{}
}

func tabDir(wt core.Worktree, tab core.Tab) string {
	if len(tab.Panes) == 0 {
		return ""
	}
	p := tab.Active()
	switch {
	case p.Kind == core.PaneShell:
		return p.Cwd
	case p.AgentID != "" && p.AgentDir != "" && p.AgentDir != ".":
		return filepath.Join(wt.Path, p.AgentDir)
	}
	return ""
}

func fileDir(tab core.Tab) string {
	if len(tab.Panes) == 0 {
		return ""
	}
	p := tab.Active()
	if p.Kind != core.PaneEditor || p.Scratch || p.Path == "" {
		return ""
	}
	if dir := filepath.Dir(p.Path); dir != "." {
		return dir
	}
	return ""
}

func (u *UI) selectTab(id core.ID) {
	u.focusArea = areaPane
	u.sink.Push(core.SelectTab{ID: id})
}

const ringPill = -1

func (u *UI) ringed(gtx layout.Context, c *widget.Clickable, r int, w layout.Widget) layout.Dimensions {
	dims := w(gtx)
	if r == ringPill {
		r = dims.Size.Y / 2
	}
	if gtx.Source.Focused(c) {
		u.strokes.rrect(gtx, image.Rectangle{Max: dims.Size}.Inset(-2), r+2, 2, theme.Accent)
	}
	return dims
}

func (u *UI) box(gtx layout.Context, border, fill color.NRGBA, content layout.Widget) layout.Dimensions {
	return u.boxPadded(gtx, border, fill, theme.Pad, content)
}

func (u *UI) boxPadded(gtx layout.Context, border, fill color.NRGBA, pad unit.Dp, content layout.Widget) layout.Dimensions {
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			r := image.Rectangle{Max: gtx.Constraints.Min}
			rr := clip.RRect{Rect: r, SE: gtx.Dp(theme.Radius), SW: gtx.Dp(theme.Radius), NE: gtx.Dp(theme.Radius), NW: gtx.Dp(theme.Radius)}
			if fill.A != 0 {
				fillRoundRectAt(gtx, r, fill, gtx.Dp(theme.Radius))
			}
			u.strokes.rrect(gtx, rr.Rect, gtx.Dp(theme.Radius), 1, border)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(pad).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return content(gtx)
			})
		},
	)
}

func (u *UI) button(gtx layout.Context, c *widget.Clickable, id, label string, primary bool) layout.Dimensions {
	kind := buttonPlain
	if primary {
		kind = buttonPrimary
	}
	return u.buttonWith(gtx, c, id, kind, buttonRegular, u.buttonLabel(buttonRegular, label))
}
