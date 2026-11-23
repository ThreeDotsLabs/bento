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
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
)

type tabsView struct {
	newTab       widget.Clickable
	newMenu      menus.Menu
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
	moreMenu     menus.Menu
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
		kit.FillRect(gtx, size, theme.Surface)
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
			layout.Rigid(kit.Hline(theme.Border)),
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
	m.Area.Activation = pointer.ButtonPrimary
	m.Area.AbsolutePosition = true
	m.Width = tabMaxWidth + 40
	m.Numbered = true
	n := len(v.hidden)
	button := func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints = layout.Exact(size)
		return v.more.Layout(gtx, kit.Labelled("btn:tabs-more", func(gtx layout.Context) layout.Dimensions {
			open := m.Area.Active()
			held := !open && u.Held(&v.more, "btn:tabs-more")
			if open || held || v.more.Hovered() {
				bg := theme.SurfaceRaised
				switch {
				case open:
					bg = theme.Selected
				case held:
					bg = theme.Pressed
				}
				kit.FillRoundRect(gtx, size, bg, gtx.Dp(theme.Radius))
			}
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !v.hiddenAgents {
							return layout.Dimensions{}
						}
						return layout.Inset{Right: theme.PadSmall}.Layout(gtx,
							kit.LabelledBox("tabs-more-dot:"+v.hiddenWorst.String(), u.DotWidget(v.hiddenWorst, false)))
					}),
					layout.Rigid(kit.LabelledBox("tabs-more-count:"+strconv.Itoa(n),
						u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.Text, strconv.Itoa(n)).Layout)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return kit.SmallIconColour(gtx, u.icons.Dropdown, theme.IconChevron, theme.TextDim)
					}),
				)
			})
		}))
	}
	trigger := func(gtx layout.Context) layout.Dimensions {
		if m.Area.Active() {
			return button(gtx)
		}
		title := "1 tab out of sight"
		if n != 1 {
			title = strconv.Itoa(n) + " tabs out of sight"
		}
		return u.TipWith(gtx, "btn:tabs-more", title, "", kit.TipBelowEnd, button)
	}
	m.LayoutLazy(&u.Menus, gtx, trigger, func() []menus.MenuItem {
		items := make([]menus.MenuItem, 0, len(v.hidden))
		for _, tab := range wt.Tabs {
			if !slices.Contains(v.hidden, tab.ID) {
				continue
			}
			item := menus.MenuItem{Id: "hidden-tab:" + string(tab.ID), Label: u.shownTabTitle(wt, tab), Action: func() {
				v.shown = ""
				u.SelectTab(tab.ID)
			}}
			if f := u.tabFile(wt, tab); f != "" {
				item.Icon = f
			} else {
				item.Dot, item.Status, item.DotNone = true, u.state.TabStatus(tab.ID), windowview.TabKind(tab) != core.PaneAgent
			}
			items = append(items, item)
		}
		return menus.NumberRows(items)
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
		m.Area.Activation = pointer.ButtonPrimary
		m.Area.AbsolutePosition = true
		m.First = true
		m.Numbered = true
		button := func(gtx layout.Context) layout.Dimensions {
			return u.IconButton(gtx, &v.newTab, "btn:new-tab", u.icons.Add, m.Area.Active() || u.popup.Kind == uiview.PopupNewTab, 28)
		}
		trigger := func(gtx layout.Context) layout.Dimensions {
			if m.Area.Active() {
				return button(gtx)
			}
			return u.ActionTip(gtx, "btn:new-tab", "", keymap.NewTab, kit.TipBelow, button)
		}
		return m.LayoutLazy(&u.Menus, gtx, trigger, func() []menus.MenuItem {
			items := u.newTabMenu()
			m.Width = 0
			if len(items) > 3 {
				m.Width = 420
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
		if len(tab.Panes) > 0 && windowview.TabKind(tab) == core.PaneAgent {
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
	return layout.Inset{Left: theme.PadSmall}.Layout(gtx, kit.LabelledBox("tab-sandbox:"+string(tab.ID),
		uiview.SbIcon(u.sbIcons.Types[t], uiview.SbAmber(), 12)))
}

func (v *tabsView) tab(u *UI, wt core.Worktree, tab core.Tab, idx int, active bool) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		st := u.Row(tab.ID)
		return st.Menu.LayoutLazy(&u.Menus, gtx, v.tabBody(u, st, wt, tab, idx, active), func() []menus.MenuItem { return u.tabMenu(wt, tab, idx) })
	}
}

func (v *tabsView) tabBody(u *UI, st *windowview.RowState, wt core.Worktree, tab core.Tab, idx int, active bool) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		closed, closeNow := false, false
		for {
			c, ok := st.Extra.Update(gtx)
			if !ok {
				break
			}
			closed = true
			if c.Modifiers.Contain(key.ModAlt) {
				closeNow = true
			}
		}
		clicked := st.Click.Clicked(gtx)
		_, pressed := u.PressedNow(gtx, &st.Click)
		switch {
		case closed && closeNow:
			u.CloseTabNow(tab)
		case closed:
			u.CloseTab(tab)
		case pressed && !st.Extra.Hovered() && !u.rename.active(uiview.RenameTab, tab.ID):
			u.SelectTab(tab.ID)
		case clicked && !uiview.EndedPress(gtx, &st.Click):
			u.SelectTab(tab.ID)
		case middleClicked(gtx, st):
			u.CloseTab(tab)
		}
		cut := false
		dims := u.HoverArea(gtx, &st.Tip, func(gtx layout.Context) layout.Dimensions {
			return v.tabBox(u, gtx, st, wt, tab, active, &cut)
		})
		split := len(tab.Panes) > 1
		if (cut || split) && st.Tip.Showing(gtx.Now) && u.Modal() == "" && !st.Menu.Area.Active() && !v.drag.moving {
			u.TooltipBox(gtx, "tooltip:tab:"+string(tab.ID), dims.Size, kit.TipBelow, 420, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, u.shownTabTitle(wt, tab))
				l.MaxLines = 0
				chord := layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if idx >= len(keymap.SelectTabActions) {
						return layout.Dimensions{}
					}
					h := u.Hint(keymap.SelectTabActions[idx])
					if h == "" {
						return layout.Dimensions{}
					}
					return kit.LabelledBox("tab-chord:"+string(tab.ID), u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, h).Layout)(gtx)
				})
				if !split {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(l.Layout), chord)
				}
				panes := strconv.Itoa(len(tab.Panes)) + " panes"
				note := ""
				if tab.Zoomed {
					note = "one zoomed over the others"
					if h := u.Hint(keymap.ZoomPane); h != "" {
						note += " · " + h + " shows them all"
					}
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(l.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
							layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, panes).Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if note == "" {
									return layout.Dimensions{}
								}
								return layout.Inset{Left: theme.Pad}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, note).Layout)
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
	return layout.Inset{Left: theme.Pad}.Layout(gtx, kit.LabelledBox(id, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				w, h := gtx.Dp(12), gtx.Dp(10)
				ink := theme.TextDim
				if tab.Zoomed {
					ink = theme.Accent
				}
				u.Strokes.Rrect(gtx, image.Rect(0, 0, w, h), gtx.Dp(1), 1, ink)
				if tab.Zoomed {
					in := gtx.Dp(3)
					kit.FillRectAt(gtx, image.Rect(in, in, w-in, h-in), ink)
				} else {
					kit.FillRectAt(gtx, image.Rect(w/2, 1, w/2+1, h-1), ink)
					kit.FillRectAt(gtx, image.Rect(w/2, h/2, w-1, h/2+1), ink)
				}
				return layout.Dimensions{Size: image.Pt(w, h)}
			}),
			kit.Hspace(theme.PadSmall),
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, strconv.Itoa(n)).Layout),
		)
	}))
}

func (v *tabsView) tabBox(u *UI, gtx layout.Context, st *windowview.RowState, wt core.Worktree, tab core.Tab, active bool, cut *bool) layout.Dimensions {
	status := u.state.TabStatus(tab.ID)
	titled, _ := tab.TitlePane()
	hasAgent := titled.AgentID != ""
	showClose := active || st.Click.Hovered() || st.Extra.Hovered()
	preview := (tab.Kind() == core.PaneEditor || tab.Kind() == core.PaneLogs) && !tab.Active().Pinned
	dirty := u.EditorTabDirty(tab)
	return st.Click.Layout(gtx, kit.Labelled("tab:"+string(tab.ID), func(gtx layout.Context) layout.Dimensions {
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
							return kit.LabelledBox("tab-busy:"+string(tab.ID), u.Loader(theme.StatusColor(core.Working), uiview.LoaderSmall))(gtx)
						}
						return u.PulsedDotWidget(status, !hasAgent, u.tabPulse(tab.ID, status))(gtx)
					}),
					kit.Hspace(theme.Pad),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						f := u.diffTabFile(wt, tab)
						if f == "" {
							return layout.Dimensions{}
						}
						return layout.Inset{Right: theme.PadSmall}.Layout(gtx, u.FileIcon("tab:"+string(tab.ID), f, theme.IconInline))
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if u.diffTabFile(wt, tab) == "" || !u.diff.HasUnseen() {
							return layout.Dimensions{}
						}
						return layout.Inset{Right: theme.PadSmall}.Layout(gtx, u.UnseenDot("tab-unseen:"+string(tab.ID)))
					}),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = 0
						if u.rename.active(uiview.RenameTab, tab.ID) {
							return u.rename.editor(u, gtx, "rename:"+string(tab.ID))
						}
						dims, short := labelCut(gtx, u.Label(labelFont, theme.TextSize, labelColour, u.shownTabTitle(wt, tab)))
						*cut = short
						return dims
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.tabShellMark(gtx, tab) }),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.TabAgentMark(gtx, tab) }),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.tabPanesMark(gtx, tab) }),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.TabStartNote(gtx, tab) }),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.tabSandboxMark(gtx, tab) }),
					kit.Hspace(theme.Pad),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return st.Extra.Layout(gtx, kit.Labelled("tab-close:"+string(tab.ID), func(gtx layout.Context) layout.Dimensions {
							px := gtx.Dp(16)
							gtx.Constraints = layout.Exact(image.Pt(px, px))
							if dirty && !st.Extra.Hovered() {
								return layout.Center.Layout(gtx, kit.LabelledBox("tab-dirty:"+string(tab.ID), func(gtx layout.Context) layout.Dimensions {
									d := gtx.Dp(7)
									kit.FillRoundRectAt(gtx, image.Rect(0, 0, d, d), theme.StatusColor(core.Working), d/2)
									return layout.Dimensions{Size: image.Pt(d, d)}
								}))
							}
							if !showClose {
								return layout.Dimensions{Size: gtx.Constraints.Max}
							}
							colour := theme.TextDim
							if st.Extra.Hovered() {
								colour = theme.Text
							}
							return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return kit.SmallIconColour(gtx, u.icons.Close, theme.IconChevron, colour)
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
			kit.FillRectAt(gtx, image.Rect(0, 0, dims.Size.X, h+1), theme.Bg)
			underline := theme.Accent
			if u.focusArea != uiview.AreaPane {
				underline = theme.TextFaint
			}
			kit.FillRectAt(gtx, image.Rect(0, h-1, dims.Size.X, h+1), underline)
		case st.Click.Hovered():
			kit.FillRectAt(gtx, image.Rect(0, 0, dims.Size.X, h), theme.Hover)
		}
		st.MiddleSize = dims.Size
		defer clip.Rect{Max: dims.Size}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &st.Middle)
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

func middleClicked(gtx layout.Context, st *windowview.RowState) bool {
	clicked := false
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &st.Middle, Kinds: pointer.Press | pointer.Release | pointer.Cancel})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch e.Kind {
		case pointer.Press:
			st.MiddleDown = e.Buttons.Contain(pointer.ButtonTertiary)
		case pointer.Release:
			if st.MiddleDown && !e.Buttons.Contain(pointer.ButtonTertiary) {
				st.MiddleDown = false
				clicked = e.Position.X >= 0 && e.Position.Y >= 0 && e.Position.X < float32(st.MiddleSize.X) && e.Position.Y < float32(st.MiddleSize.Y)
			}
		case pointer.Cancel:
			st.MiddleDown = false
		}
	}
	return clicked
}

type paneView struct {
	focus       widget.Clickable
	newAgent    widget.Clickable
	newShell    widget.Clickable
	dividers    map[string]*paneDivider
	rects       map[core.ID]image.Rectangle
	rectsTab    core.ID
	area        image.Point
	marked      core.ID
	markedFaint bool
	asked       core.ID
	press       int
}

func (v *paneView) pressTakesKeys(u *UI, gtx layout.Context) {
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &v.press, Kinds: pointer.Press})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok && e.Kind == pointer.Press && !u.OverviewInside() {
			u.focusArea = uiview.AreaPane
		}
	}
	event.Op(gtx.Ops, &v.press)
}

func (v *paneView) layout(u *UI) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		kit.Fill(gtx, theme.Bg)
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		v.pressTakesKeys(u, gtx)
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
			return u.Code.Layout(&u.CodeView, gtx, wt, pane)
		}
		if pane.Kind == core.PaneDiff {
			wt, _ := u.state.ActiveWorktree()
			return u.diff.Layout(&u.CodeView, gtx, wt, u.DiffTabSrc(wt))
		}
		if pane.Kind == core.PanePR {
			wt, _ := u.state.ActiveWorktree()
			return u.PrTab.Layout(&u.ShipView, gtx, wt, pane.PR)
		}
		if pane.Kind == core.PaneGitHub {
			wt, _ := u.state.ActiveWorktree()
			return u.ShipView.GitHub.Layout(&u.ShipView, gtx, wt, pane)
		}
		if pane.Kind == core.PaneSandboxes {
			return layout.UniformInset(theme.Pad*2).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.SandboxesPage(gtx, pane)
			})
		}
		if pane.Kind == core.PanePerf {
			u.perfTab.InTab = true
			return layout.UniformInset(theme.Pad).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.LayoutPerf(gtx, &u.perfTab)
			})
		}
		if pane.Kind == core.PaneUsage {
			return u.layoutUsageTab(gtx)
		}
		if pane.Kind == core.PanePushed {
			wt, _ := u.state.ActiveWorktree()
			return u.LayoutPushed(gtx, wt, tab, pane.Pushed)
		}
		if pane.Kind == core.PaneShip {
			wt, _ := u.state.ActiveWorktree()
			u.noteShownTab(tab.ID)
			return u.LayoutShipTab(gtx, wt, tab)
		}
		u.autoFocus(gtx, tab, pane)
		return v.layoutPanes(u, gtx, tab)
	}
}

func (v *paneView) layoutEmpty(u *UI, gtx layout.Context) layout.Dimensions {
	wt, hasWorktree := u.state.ActiveWorktree()
	if !hasWorktree && u.startShows() {
		return u.layoutStartScreen(gtx)
	}
	if hasWorktree && v.newAgent.Clicked(gtx) {
		u.sink.Push(core.NewTab{WorktreeID: wt.ID, Kind: core.PaneAgent})
	}
	if hasWorktree && v.newShell.Clicked(gtx) {
		u.newShellTab(wt, u.activeTabIn(wt))
	}
	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeTitle, theme.TextDim, "No agent session open").Layout),
			kit.Vspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !hasWorktree {
					return u.Dim("Open a worktree in the sidebar.").Layout(gtx)
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						sp, _ := u.state.Space(u.state.ActiveSpaceID)
						return u.Button(gtx, &v.newAgent, "btn:new-agent-tab-empty", u.NewAgentTabLabel(sp), true)
					}),
					kit.Hspace(theme.Pad),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Button(gtx, &v.newShell, "btn:new-shell-tab-empty", "New Shell Tab", false)
					}),
				)
			}),
		)
	})
}

func (u *UI) autoFocus(gtx layout.Context, tab core.Tab, pane core.Pane) {
	if u.Modal() != "" {
		return
	}
	paneChanged := u.shownPane != pane.ID
	u.shownPane = pane.ID
	if !u.noteShownTab(tab.ID) && !paneChanged && !u.refocus {
		return
	}
	u.refocus = false
	if u.focusArea != uiview.AreaPane {
		return
	}
	st := u.Term.State(pane.ID)
	if st.Find.Open {
		st.Find.FocusQuery = true
		return
	}
	gtx.Execute(key.FocusCmd{Tag: &st.Tag})
}

func (u *UI) autoFocusEditor(gtx layout.Context, tab core.Tab, pane core.Pane) {
	if u.Modal() != "" {
		return
	}
	if !u.noteShownTab(tab.ID) && !u.refocus {
		return
	}
	u.refocus = false
	if u.focusArea != uiview.AreaPane {
		return
	}
	st := u.Code.State(pane.ID).Shown()
	if wt, ok := u.state.ActiveWorktree(); ok && !u.keep.takeLeaveReveal() {
		u.RevealFile(wt.ID, pane.Path)
	}
	if st.Find.Open {
		st.Find.FocusQuery = true
		return
	}
	gtx.Execute(key.FocusCmd{Tag: &st.Tag})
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

func (u *UI) ShellHereItem(wt core.Worktree, dir string) menus.MenuItem {
	return menus.MenuItem{Id: "dir-new-shell-tab", Label: "New Shell Tab Here", Action: func() {
		u.sink.Push(core.NewTab{WorktreeID: wt.ID, Kind: core.PaneShell, Dir: filepath.Join(wt.Path, dir)})
		u.focusArea = uiview.AreaPane
	}}
}

func fileManagerName() string {
	if runtime.GOOS == "darwin" {
		return "Finder"
	}
	return "File Manager"
}

func (u *UI) FinderItem(wt core.Worktree, dir string) menus.MenuItem {
	return menus.MenuItem{Id: "dir-open-finder", Label: "Open in " + fileManagerName(), Action: func() {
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

func (u *UI) SelectTab(id core.ID) {
	u.focusArea = uiview.AreaPane
	u.sink.Push(core.SelectTab{ID: id})
}
