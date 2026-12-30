package ui

import (
	"time"

	"image"
	"image/color"
	"slices"
	"strings"

	"gioui.org/io/pointer"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/lang"
	"github.com/ThreeDotsLabs/bento/internal/ui/codeview"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/usage"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
)

type titleBarView struct {
	newSpace                    widget.Clickable
	plus                        menus.Menu
	settings, overview          kit.ActionClick
	recent                      kit.ActionClick
	bell                        kit.ActionClick
	bellMenu                    menus.Menu
	feedback                    kit.ActionClick
	feedbackMenu                menus.Menu
	keys                        widget.Clickable
	switcher                    menus.Menu
	title                       widget.Clickable
	navBack, navForward         widget.Clickable
	navBackTip, navForwardTip   kit.Tooltip
	navBackMenu, navForwardMenu menus.Menu

	gapStart, gapEnd     int
	search               kit.ActionClick
	fieldStart, fieldEnd int
}

func (u *UI) SetTitleBarInset(dp unit.Dp) { u.titleInset = dp }

func (u *UI) TitleDragRegions() []image.Rectangle {
	return slices.Clone(u.dragRegions)
}

func (v *titleBarView) layout(u *UI) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		title, branch := "bento", ""
		if sp, ok := u.state.Space(u.state.ActiveSpaceID); ok {
			title = sp.Name
			if wt, ok := u.state.ActiveWorktree(); ok && !sp.NoGit {
				branch = wt.Branch
			} else if f, _, ok := u.state.CreationInFront(); ok && f.SpaceID == sp.ID {
				branch = f.Branch
			}
		}
		v.newSpace.Clicked(gtx)
		if v.settings.Clicked(gtx) {
			u.ShareClick(keymap.Settings)
			u.OpenSettingsWhereItWas()
		}
		if v.overview.Clicked(gtx) {
			u.ShareClick(keymap.ToggleOverview)
			u.ToggleOverview()
		}
		if v.recent.Clicked(gtx) {
			u.clickRecentTabs(gtx)
		}
		if v.bell.Clicked(gtx) {
			u.toggleHistory()
		}
		if v.keys.Clicked(gtx) {
			u.clickKeyboardShortcuts()
		}
		if v.feedback.Clicked(gtx) {
			u.toggleShareFeedback()
		}
		left, right := (theme.StripWidth-theme.RailGround)/2, barGap
		if u.titleInset > 0 {
			left = unit.Dp(float32(u.titleInset)*100/float32(u.InterfaceZoom())) + barGap
		}
		dims := kit.Hbar(gtx, theme.TitleBarHeight, theme.Surface, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: left, Right: right}.Layout(gtx, v.row(u, title, branch, gtx.Dp(left)))
		})
		u.dragRegions = u.dragRegions[:0]
		if u.titleInset > 0 && u.Modal() == "" {
			h := dims.Size.Y
			u.titleDragArea(gtx, image.Rect(0, 0, gtx.Dp(left), h))
			if v.fieldEnd > v.fieldStart {
				u.titleDragArea(gtx, image.Rect(v.gapStart, 0, v.fieldStart, h))
				u.titleDragArea(gtx, image.Rect(v.fieldEnd, 0, v.gapEnd, h))
			} else {
				u.titleDragArea(gtx, image.Rect(v.gapStart, 0, v.gapEnd, h))
			}
		}
		return dims
	}
}

func (u *UI) titleDragArea(gtx layout.Context, r image.Rectangle) {
	if r.Empty() {
		return
	}
	area := clip.Rect(r).Push(gtx.Ops)
	system.ActionInputOp(system.ActionMove).Add(gtx.Ops)
	area.Pop()
	dp := func(px int) int { return int(float32(px) / u.pxPerPoint) }
	u.dragRegions = append(u.dragRegions, image.Rect(dp(r.Min.X), dp(r.Min.Y), dp(r.Max.X), dp(r.Max.Y)))
}

func (v *titleBarView) row(u *UI, title, branch string, offset int) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		v.switcher.Area.Activation = pointer.ButtonPrimary
		v.switcher.Area.AbsolutePosition = true
		v.title.Clicked(gtx)
		var leftWidth int
		feedbackWord := gtx.Constraints.Max.X >= gtx.Dp(feedbackWordMin)
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				dims := layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(v.navButtons(u)),
					kit.Hspace(barGap),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return v.switcher.LayoutLazy(&u.Menus, gtx, func(gtx layout.Context) layout.Dimensions {
							return u.Ringed(gtx, &v.title, kit.ButtonRadius(gtx), v.titleFace(u, title))
						}, u.spaceSwitcherMenu)
					}),
					kit.Hspace(barGap),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if branch == "" {
							return layout.Dimensions{}
						}
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return uiview.SmallIcon(gtx, u.icons.Branch, theme.IconInline)
							}),
							kit.Hspace(theme.PadSmall),
							layout.Rigid(kit.Labelled("title:branch", u.Dim(branch).Layout)),
						)
					}),
				)
				leftWidth = dims.Size.X
				return dims
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				v.gapStart = offset + leftWidth
				v.gapEnd = v.gapStart + gtx.Constraints.Max.X
				return v.searchField(u, gtx)
			}),
			layout.Rigid(u.updateButton),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				group := func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Right: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return u.ButtonTip(gtx, "btn:overview", "", &v.overview, keymap.ToggleOverview, kit.TipBelowEnd, func(gtx layout.Context) layout.Dimensions {
									dims := u.IconButton(gtx, &v.overview.Clickable, "btn:overview", u.icons.Overview, u.OverviewOpen(), 28)
									u.KeyDigit(gtx, "btn:overview", keymap.ToggleOverview, u.OverviewOpen(), dims.Size)
									if u.OverviewOpen() {
										kit.LabelledBox("btn:overview:pressed", menus.Nothing)(gtx)
									}
									return dims
								})
							})
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Right: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return u.recentButton(gtx, &v.recent)
							})
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							v.plus.Area.Activation = pointer.ButtonPrimary
							v.plus.Area.AbsolutePosition = true
							return v.plus.LayoutLazy(&u.Menus, gtx, func(gtx layout.Context) layout.Dimensions {
								dims := u.TipWith(gtx, "btn:new-space", "New Space, Worktree or Tab", "", kit.TipBelowEnd, func(gtx layout.Context) layout.Dimensions {
									return u.IconButton(gtx, &v.newSpace, "btn:new-space", u.icons.Add, false, 28)
								})
								if u.KeysHeld {
									u.HeldKey(gtx, "btn:new-space", keymap.NewWorktree, dims.Size, kit.KeyOnCorner)
								}
								return dims
							}, u.plusMenu)
						}),
						kit.Hspace(theme.PadSmall),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.keysButton(gtx, &v.keys) }),
						kit.Hspace(theme.PadSmall),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return v.bellMenu.LayoutLazy(&u.Menus, gtx, func(gtx layout.Context) layout.Dimensions {
								return u.notifBell(gtx, u.For(&v.bell, keymap.NotificationHistory))
							},
								func() []menus.MenuItem { return u.bellMenu(gtx.Now) })
						}),
						kit.Hspace(theme.PadSmall),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if u.state.Settings.FeedbackIconOff {
								return layout.Dimensions{}
							}
							return layout.Inset{Right: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return v.feedbackMenu.LayoutLazy(&u.Menus, gtx, func(gtx layout.Context) layout.Dimensions {
									return u.feedbackButton(gtx, &v.feedback, feedbackWord)
								}, u.feedbackIconMenu)
							})
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.ButtonTip(gtx, "btn:settings", "", &v.settings, keymap.Settings, kit.TipBelowEnd, func(gtx layout.Context) layout.Dimensions {
								return u.IconButton(gtx, &v.settings.Clickable, "btn:settings", u.icons.Settings, false, 28)
							})
						}),
					)
				}
				left, right := iconGroupPads(gtx, u.icons.Overview, u.icons.Settings)
				return capsuleGroundAt(gtx, left, right, kit.BarCapsuleFill(), group)
			}),
		)
	}
}

type stripView struct {
	btns    [uiview.TwCount]kit.ActionClick
	menus   [uiview.TwCount]menus.Menu
	presses [uiview.TwCount]bool
}

type strippedIcon struct {
	id   uiview.ToolWindowID
	call op.CallOp
	size image.Point
}

func (v *stripView) layout(u *UI, s *side) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		size := image.Pt(gtx.Dp(theme.StripWidth), gtx.Constraints.Max.Y)
		gtx.Constraints = layout.Exact(size)
		kit.FillRect(gtx, size, theme.Surface)
		for id := range v.btns {
			if v.btns[id].Clicked(gtx) {
				u.ShareClick(toolWindows[id].action)
				u.railButton(uiview.ToolWindowID(id))
			}
		}
		s.stripAt = image.Rectangle{Min: s.origin, Max: s.origin.Add(size)}
		iconsX := 0
		if s.right {
			iconsX = 1
		}
		width, pad := size.X-1, gtx.Dp(theme.PadSmall)
		dragging := u.drag.active
		var icons [3][]strippedIcon
		for g, k := range [3]dock{s.top, s.bottom, s.foot} {
			icons[g] = v.buttons(u, s, gtx, k)
		}
		slot := gtx.Dp(stripSlot)
		place := func(g, y int) int {
			s.icons[g], s.slots[g] = s.icons[g][:0], image.Rectangle{}
			if len(icons[g]) == 0 && dragging {
				at := image.Pt(iconsX+(width-slot)/2, y)
				s.slots[g] = image.Rectangle{Min: at, Max: at.Add(image.Pt(slot, slot))}
				kit.DashedRect(gtx, s.slots[g], theme.TextFaint, gtx.Dp(1))
				labelRect(gtx, s.slots[g], "strip-slot:"+dockKeys[[3]dock{s.top, s.bottom, s.foot}[g]])
				return y + slot + pad
			}
			for _, ic := range icons[g] {
				at := image.Pt(iconsX+(width-ic.size.X)/2, y)
				t := op.Offset(at).Push(gtx.Ops)
				ic.call.Add(gtx.Ops)
				t.Pop()
				s.icons[g] = append(s.icons[g], stripIcon{id: ic.id, r: image.Rectangle{Min: at, Max: at.Add(ic.size)}})
				y += ic.size.Y + pad
			}
			return y
		}
		y := place(0, gtx.Dp(2))
		s.lineY = -1
		if dragging || len(icons[0]) > 0 && len(icons[1]) > 0 {
			s.lineY = y + pad
			lw := gtx.Dp(stripLineWidth)
			line := image.Rect(iconsX+(width-lw)/2, s.lineY, iconsX+(width-lw)/2+lw, s.lineY+1)
			name := "strip-line:left"
			if s.right {
				name = "strip-line:right"
			}
			labelRect(gtx, line, name)
			y = s.lineY + 1 + 2*pad
			if !dragging {
				y = s.lineY - pad
				gap, lw := gtx.Dp(12), gtx.Dp(16)
				ly := y - pad + gap/2
				kit.FillRectAt(gtx, image.Rect(iconsX+(width-lw)/2, ly, iconsX+(width-lw)/2+lw, ly+max(gtx.Dp(1)/2, 1)), theme.BorderLight)
				y += gap - pad
			}
		}
		place(1, y)
		h := 0
		for i, ic := range icons[2] {
			h += ic.size.Y
			if i > 0 {
				h += pad
			}
		}
		if len(icons[2]) == 0 && dragging {
			h = slot
		}
		place(2, size.Y-pad-h)
		return layout.Dimensions{Size: size}
	}
}

func (u *UI) railLit(id uiview.ToolWindowID) bool { return u.columnOf(id) != nil }

func (v *stripView) buttons(u *UI, s *side, gtx layout.Context, d dock) []strippedIcon {
	tip := kit.TipRight
	if s.right {
		tip = kit.TipLeft
	}
	gtx.Constraints.Min = image.Point{}
	var icons []strippedIcon
	for _, id := range u.docks.in(d) {
		spec := &toolWindows[id]
		if !u.buttonStands(&u.docks, id) {
			continue
		}
		title := ""
		if spec.badgeTip != nil {
			title = spec.badgeTip(u)
		}
		glyph := u.stripGlyph(id)
		if id == uiview.TwConcierge {
			glyph = u.conciergeRailGlyph
		}
		folded := u.foldedAway(id)
		if title == "" && folded {
			title = spec.title + " · hidden while the window is narrow"
		}
		button := func(gtx layout.Context) layout.Dimensions {
			return u.ButtonTip(gtx, spec.strip, title, &v.btns[id], u.windowKey(id), tip, func(gtx layout.Context) layout.Dimensions {
				draw := func(gtx layout.Context, c color.NRGBA) layout.Dimensions {
					if u.drag.dragging(id) {
						c = theme.TextFaint
					}
					return glyph(&u.icons, gtx, c)
				}
				lit := u.railLit(id)
				dims := u.RailButton(gtx, &v.btns[id].Clickable, spec.strip, draw, lit)
				u.KeyDigit(gtx, spec.strip, spec.action, lit, dims.Size)
				return dims
			})
		}
		var badge layout.Widget
		if spec.badge != nil {
			badge = spec.badge(u, gtx)
		}
		if badge == nil && folded {
			badge = windowview.FoldedDot(spec.key())
		}
		if badge != nil {
			plain := button
			button = func(gtx layout.Context) layout.Dimensions {
				return layout.Stack{Alignment: layout.NE}.Layout(gtx, layout.Stacked(plain), layout.Stacked(badge))
			}
		}
		m := op.Record(gtx.Ops)
		dims := u.pressArea(gtx, &v.presses[id], id, func(gtx layout.Context) layout.Dimensions {
			return v.menus[id].LayoutLazy(&u.Menus, gtx, button, func() []menus.MenuItem { return u.toolWindowMenu(id) })
		})
		icons = append(icons, strippedIcon{id: id, call: m.Stop(), size: dims.Size})
	}
	return icons
}

func (u *UI) ToolWindow(gtx layout.Context, title string, area uiview.FocusArea, toolbar layout.Widget, content layout.Widget) layout.Dimensions {
	return u.ToolWindowSub(gtx, title, nil, area, toolbar, content)
}

func (u *UI) ToolWindowSub(gtx layout.Context, title string, sub layout.Widget, area uiview.FocusArea, toolbar layout.Widget, content layout.Widget) layout.Dimensions {
	focused := u.focusArea == area
	titleColour, titleFont := theme.TextDim, theme.FontUIMedium
	if focused {
		titleColour = theme.Text
	}
	id := windowOfArea(area)
	h := &u.headers[id]
	if h.hide.Clicked(gtx) {
		u.ShareClick(keymap.HideActiveTool)
		u.HideToolWindow(id)
	}
	named := title
	if l := toolWindows[id].label; l != "" {
		named = l
	}
	name := u.Area("toolwindow:"+strings.ToLower(named)+focusSuffix(focused), u.Label(titleFont, theme.TextSizeNote, titleColour, title).Layout)
	header := func(gtx layout.Context) layout.Dimensions {
		return kit.Hbar(gtx, theme.HeadHeight, color.NRGBA{}, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: 7}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(name),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						spare := gtx.Constraints.Max.X
						if sub == nil {
							return layout.Dimensions{Size: image.Pt(spare, 0)}
						}
						dims := layout.Inset{Left: theme.PadSmall}.Layout(gtx, sub)
						dims.Size.X = spare
						return dims
					}),
					layout.Rigid(toolbar),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.hideButton(gtx, id)
					}),
				)
			})
		})
	}
	return u.TabToolRegion(gtx, toolTabRegion(id), func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return h.menu.LayoutLazy(&u.Menus, gtx, header, func() []menus.MenuItem { return u.toolWindowMenu(id) })
			}),
			layout.Flexed(1, content),
		)
	})
}

func toolTabRegion(id uiview.ToolWindowID) string { return "tool:" + toolWindows[id].key() }

func (u *UI) toolWindowTab(gtx layout.Context) bool {
	if u.focusArea == uiview.AreaOverview && u.Modal() == "" && !u.OverviewInside() {
		return u.WalkRegion(gtx, &u.twTab, windowview.OverviewBarRegion, &u.rootTag)
	}
	id := windowOfArea(u.focusArea)
	if id == uiview.TwNone || u.focusArea == uiview.AreaConcierge || u.focusArea == uiview.AreaTerminal || u.Modal() != "" || u.OverviewInside() {
		return false
	}
	return u.WalkRegion(gtx, &u.twTab, toolTabRegion(id), &u.rootTag)
}

type toolHeader struct {
	hide kit.ActionClick
	menu menus.Menu
}

const hideGap unit.Dp = 6

func (u *UI) hideButton(gtx layout.Context, id uiview.ToolWindowID) layout.Dimensions {
	label := "hide:" + toolWindows[id].key()
	return layout.Inset{Left: hideGap}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.ButtonTip(gtx, label, "Hide", &u.headers[id].hide, keymap.HideActiveTool, kit.TipBelowEnd, func(gtx layout.Context) layout.Dimensions {
			return u.IconButton(gtx, &u.headers[id].hide.Clickable, label, u.icons.Hide, false, 22)
		})
	})
}

func focusSuffix(focused bool) string {
	if focused {
		return ":focused"
	}
	return ""
}

type statusBarView struct {
	push      widget.Clickable
	account   widget.Clickable
	remove    widget.Clickable
	create    widget.Clickable
	move      widget.Clickable
	applying  widget.Clickable
	busy      widget.Clickable
	meter     widget.Clickable
	awake     awakeView
	needs     needsView
	outbox    outboxView
	usage     usage.UsageView
	agentTip  kit.Tooltip
	agentMenu menus.Menu
	langMenu  menus.Menu
	problems  widget.Clickable
}

func (v *statusBarView) langSegment(u *UI, gtx layout.Context, st *codeview.EditorState, s lang.Status, words string) layout.Dimensions {
	if words == "" || st == nil {
		return layout.Dimensions{}
	}
	v.langMenu.Area.Activation = pointer.ButtonPrimary
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, " · ").Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return v.langMenu.LayoutLazy(&u.Menus, gtx,
				kit.LabelledBox("status:lang", u.Label(theme.FontUI, theme.TextSizeSmall, codeview.LangTone(s), words).Layout),
				func() []menus.MenuItem { return u.LangMenu(st, s) })
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			word, worst := codeview.ProblemsWord(s)
			if v.problems.Clicked(gtx) && word != "" {
				u.ShowCodeProblems(st)
			}
			if word == "" {
				return layout.Dimensions{}
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, " · ").Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return v.problems.Layout(gtx, kit.LabelledBox("status:problems", u.Label(theme.FontUI, theme.TextSizeSmall, codeview.ProblemColour(worst), word).Layout))
				}),
			)
		}),
	)
}

func (v *statusBarView) agentSegment(u *UI, gtx layout.Context, segment layout.Widget, share float64, agent core.Agent) layout.Dimensions {
	if share < core.UsageShareNotable {
		return segment(gtx)
	}
	dims := u.HoverArea(gtx, &v.agentTip, segment)
	if v.agentTip.Showing(gtx.Now) && u.Modal() == "" {
		u.TooltipBox(gtx, "tooltip:agent", dims.Size, kit.TipAbove, 340, func(gtx layout.Context) layout.Dimensions {
			sp, _ := u.state.Space(agent.SpaceID)
			where := sp.Name
			for _, wt := range sp.Worktrees {
				if wt.ID == agent.WorktreeID && wt.Branch != "" {
					where += " / " + wt.Branch
				}
			}
			return u.AgentTooltip(gtx, agent, u.state.AgentTitle(agent.ID), where)
		})
	}
	return dims
}

func (u *UI) pushStatus(gtx layout.Context, c *widget.Clickable) layout.Dimensions {
	wt, ok := u.state.ActiveWorktree()
	if !ok {
		return layout.Dimensions{}
	}
	n, ok := u.state.RunningPush(wt.ID)
	if !ok || u.followsCardRow(n) {
		return layout.Dimensions{}
	}
	return u.operationStatus(gtx, c, n, "status:push")
}

func (u *UI) removeStatus(gtx layout.Context, c *widget.Clickable) layout.Dimensions {
	running := u.state.Removals()
	if len(running) == 0 {
		return layout.Dimensions{}
	}
	return u.operationStatus(gtx, c, running[0], "status:remove")
}

func (u *UI) moveStatus(gtx layout.Context, c *widget.Clickable) layout.Dimensions {
	running := u.state.Moves()
	if len(running) == 0 {
		return layout.Dimensions{}
	}
	return u.operationStatus(gtx, c, running[0], "status:move")
}

func (u *UI) createStatus(gtx layout.Context, c *widget.Clickable) layout.Dimensions {
	for i := range u.state.Notices {
		if n := &u.state.Notices[i]; n.Kind == core.CreateKind && n.Creating() && n.MoveOf == "" && !u.followsCardRow(*n) && !u.creationInFront(*n) {
			return u.operationStatus(gtx, c, *n, "status:create")
		}
	}
	return layout.Dimensions{}
}

func (u *UI) operationStatus(gtx layout.Context, c *widget.Clickable, n core.Notice, id string) layout.Dimensions {
	if c.Clicked(gtx) && n.Hidden {
		u.sink.Push(core.SetNoticeHidden{ID: n.ID})
	}
	text := windowview.PushLine(n, gtx.Now)
	return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.QuietControl(gtx, c, id, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "· ").Layout),
				layout.Rigid(u.operationMark(n, uiview.LoaderSmall)),
				kit.Hspace(theme.PadSmall),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.Digits(theme.FontUI), theme.TextSizeSmall, theme.TextDim, text)
					l.MaxLines = 1
					return l.Layout(gtx)
				}),
			)
		})
	})
}

func (u *UI) statusPane() (core.Pane, bool) {
	if u.state.Overview.Open {
		id := u.state.InFront()
		if id == "" {
			id = u.state.Overview.Selected
		}
		if id == "" {
			return core.Pane{}, false
		}
		_, _, pane, ok := u.state.Pane(id)
		return pane, ok
	}
	tab, ok := u.state.ActiveTab()
	if !ok || len(tab.Panes) == 0 {
		return core.Pane{}, false
	}
	return tab.Active(), true
}

func (v *statusBarView) layout(u *UI) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		left, name, model := "no agent", "", ""
		var langWords, navWords string
		var langStatus lang.Status
		var langEditor *codeview.EditorState
		var status core.Status
		hasStatus := false
		var agent core.Agent
		var secure string
		if pane, ok := u.statusPane(); ok {
			secure = windowview.SecureWords(u.state, pane, !u.NoSecureInput)
			switch pane.Kind {
			case core.PaneTask:
				name, left = "task", "· "+pane.Command
			case core.PaneRun:
				name, left = "run", "· "+pane.Command
				if pane.RunStopping {
					left += " · Stopping…"
				}
			case core.PaneShip:
				name, left = "ship", ""
				if _, wt, _, ok := u.state.Pane(pane.ID); ok {
					left = "· " + wt.DisplayName()
				}
			case core.PaneLogs:
				name, left = "logs", "· docker compose logs · "+pane.Compose
				if pane.Service != "" {
					left += " · " + pane.Service
				}
			case core.PaneEditor:
				name, left = pane.Path, ""
				if st, ok := u.Code.States[pane.ID]; ok && st.Buf != nil {
					saved := "Saved"
					switch {
					case st.SaveFormatText() != "":
						saved = st.SaveFormatText()
					case st.SavePending:
						saved = "Saving…"
					case st.SaveErr != "":
						saved = "Not saved"
					case st.Dirty():
						saved = "Unsaved"
					}
					pos := st.PositionText()
					if st.Rendered {
						pos = codeview.RenderedStatus(st)
					}
					if words := u.wordsStatus(st); words != "" {
						pos += " · " + words
					}
					left = "· " + pos + " · " + codeview.LanguageName(pane.Path) + " · " + saved
					if ls := u.LangStatus(st); codeview.LangText(ls) != "" {
						langStatus, langEditor = ls, st
						langWords = codeview.LangText(ls)
						if c := codeview.LangClock(ls, gtx.Now); c != "" {
							langWords += " · " + c
						}
						if !ls.Since.IsZero() {
							u.WakeAt(gtx.Now.Add(time.Second - gtx.Now.Sub(ls.Since)%time.Second))
						}
					}
					if nt := st.NavText(); nt != "" {
						navWords = " · " + nt
					}
					if ft := st.FormatText(gtx.Now); ft != "" {
						navWords += " · " + ft
					}
				}
			case core.PaneShell:
				name, left = "shell", "· "+windowview.TerminalBackend
				if t := u.shells(pane.ID); t != nil {
					if title := t.Snapshot().Title; title != "" {
						left += " · " + title
					}
				}
			default:
				if ag, ok := u.state.AgentForPane(pane.ID); ok {
					name = ag.Name
					parts := []string{}
					if words := uiview.AgentModelWords(ag); words != "" {
						parts = append(parts, words)
					}
					shown := u.state.AgentStatus(&ag)
					if why := u.PaneNotRunning(pane); why == windowview.DidntStart || why == windowview.NotAttached || why == windowview.WaitsForSignIn || pane.StopLeft != nil && why != "" {
						parts = append(parts, why)
					} else if u.state.MayBeDone(&ag) {
						parts = append(parts, windowview.MayBeDoneWord)
					} else {
						parts = append(parts, uiview.AgentState(shown))
					}
					if ag.Asleep {
						parts = append(parts, "asleep")
					}
					if windowview.TerminalBackendIsFake {
						parts = append(parts, "fake terminal (no libghostty-vt for this platform)")
					}
					left = "· " + strings.Join(parts, " · ")
					model = ag.Model
					status, hasStatus = shown, true
					agent = ag
				}
			}
		}
		narrow := gtx.Constraints.Max.X < gtx.Dp(usage.UsageNarrow)
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(kit.Hline(theme.Border)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return kit.Hbar(gtx, theme.StatusBarHeight-1, theme.Surface, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: theme.Pad, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						prefs := u.state.Settings.UsagePrefs()
						share := 0.0
						if hasStatus && prefs.Shares {
							share = u.state.AgentShare(agent.ID, u.now).Percent
						}
						segment := func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									st, _, ok := u.ActiveEditor()
									if !ok {
										return layout.Dimensions{}
									}
									return u.VimChip(gtx, st)
								}),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if !hasStatus {
										return layout.Dimensions{}
									}
									return u.DotSized(gtx, status, false, theme.DotSmall)
								}),
								kit.Hspace(theme.PadSmall+2),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if name == "" {
										return layout.Dimensions{}
									}
									return u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, name).Layout(gtx)
								}),
								kit.Hspace(theme.PadSmall),
								layout.Rigid(kit.LabelledBox("status:mode", func(gtx layout.Context) layout.Dimensions {
									words, ok := strings.CutPrefix(left, "· ")
									if model == "" || !ok || !u.HasModelMark(model) {
										return u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, left).Layout(gtx)
									}
									return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
										layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "· ").Layout),
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											return layout.Inset{Right: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
												return u.ModelMark(gtx, model, theme.IconStatus, theme.TextDim)
											})
										}),
										layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, words).Layout),
									)
								})),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return v.langSegment(u, gtx, langEditor, langStatus, langWords)
								}),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if navWords == "" {
										return layout.Dimensions{}
									}
									return u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, navWords).Layout(gtx)
								}),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.secureStatus(gtx, secure) }),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if !hasStatus {
										return layout.Dimensions{}
									}
									return u.AccountChip(gtx, &v.account, agent)
								}),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.rowStatus(gtx, &v.applying) }),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.pushStatus(gtx, &v.push) }),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.createStatus(gtx, &v.create) }),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.removeStatus(gtx, &v.remove) }),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.moveStatus(gtx, &v.move) }),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if share < core.UsageShareNotable {
										return layout.Dimensions{}
									}
									return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
										return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
											layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "· ").Layout),
											layout.Rigid(u.ShareLabelAt("usage:agent-share", share, theme.TextSizeSmall, kit.BadgeGlyphSmall)),
											layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, " wk").Layout),
										)
									})
								}),
							)
						}
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if !hasStatus {
									return segment(gtx)
								}
								return v.agentMenu.LayoutLazy(&u.Menus, gtx, func(gtx layout.Context) layout.Dimensions {
									return v.agentSegment(u, gtx, segment, share, agent)
								}, func() []menus.MenuItem { return u.AgentGroup(agent, windowview.AgentAt{}) })
							}),
							layout.Flexed(1, u.layoutKeysLine),
							layout.Rigid(u.rollingStatus),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								dims := u.SandboxesStatus(gtx, &u.sbxStatus)
								if dims.Size.X > 0 {
									dims.Size.X += gtx.Dp(14)
								}
								return dims
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.MacBusyStatus(gtx, &v.busy)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.perfMeter(gtx, &v.meter)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.awakeStatus(gtx, &v.awake) }),
							layout.Rigid(u.usageTab.LayoutWhileStatus),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.LayoutUsageView(&v.usage, gtx, narrow)
							}),
							kit.Hspace(14),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.outboxPill(gtx, &v.outbox)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.needsPill(gtx, &v.needs)
							}),
						)
					})
				})
			}),
		)
	}
}

func (v *titleBarView) titleFace(u *UI, title string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		v.switcher.TriggerLit, v.switcher.Drop = true, gtx.Dp(theme.PadSmall)
		fill := kit.BarCapsuleFill()
		if v.switcher.IsOpen() {
			fill = theme.Selected
		}
		return v.title.Layout(gtx, kit.Labelled("title:space", func(gtx layout.Context) layout.Dimensions {
			words := u.Label(theme.FontUIBold, theme.TextSize, theme.Text, title)
			chevron := len(u.state.Spaces) > 0
			left, right := titleInkPads(gtx, words, u.icons.Dropdown, chevron)
			row := gtx.Dp(capsuleHeight - 2*capsulePad)
			return capsuleGroundAt(gtx, left, right, fill, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min = image.Point{}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return kit.OnXMiddle(gtx, words, row) }),
					kit.Hspace(theme.PadSmall),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !chevron {
							return layout.Dimensions{}
						}
						return inkMiddleIcon(gtx, u.icons.Dropdown, theme.IconChevron, theme.TextDim)
					}),
				)
			})
		}))
	}
}

func titleInkPads(gtx layout.Context, words material.LabelStyle, chevron *widget.Icon, hasChevron bool) (left, right int) {
	ink := kit.InkOf(gtx, words)
	end := ink.Width - ink.End
	if hasChevron {
		_, end = iconInkInset(chevron, gtx.Dp(theme.IconChevron))
	}
	return kit.InkPads(gtx.Dp(kit.CapsuleInkRoom), ink.Left, end)
}
