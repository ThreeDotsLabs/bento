package ui

import (
	"fmt"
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

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type titleBarView struct {
	newSpace                    widget.Clickable
	plus                        menu
	overview                    widget.Clickable
	settings                    widget.Clickable
	bell                        widget.Clickable
	bellMenu                    menu
	switcher                    menu
	title                       widget.Clickable
	navBack, navForward         widget.Clickable
	navBackTip, navForwardTip   tooltip
	navBackMenu, navForwardMenu menu

	gapStart, gapEnd     int
	search               widget.Clickable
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
			}
		}
		v.newSpace.Clicked(gtx)
		if v.settings.Clicked(gtx) {
			u.openSettings()
		}
		if v.overview.Clicked(gtx) {
			u.toggleOverview()
		}
		if v.bell.Clicked(gtx) {
			u.toggleHistory()
		}
		left := theme.Pad + theme.PadSmall + unit.Dp(float32(u.titleInset)*100/float32(u.interfaceZoom()))
		dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return hbar(gtx, theme.TitleBarHeight-1, theme.Surface, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: left, Right: theme.Pad}.Layout(gtx, v.row(u, title, branch, gtx.Dp(left)))
				})
			}),
			layout.Rigid(hline(theme.Border)),
		)
		u.dragRegions = u.dragRegions[:0]
		if u.titleInset > 0 && u.modal() == "" {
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
		v.switcher.area.Activation = pointer.ButtonPrimary
		v.switcher.area.AbsolutePosition = true
		v.title.Clicked(gtx)
		var leftWidth int
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				dims := layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(v.navButtons(u)),
					hspace(theme.Pad),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return v.switcher.layoutLazy(u, gtx, func(gtx layout.Context) layout.Dimensions {
							return v.title.Layout(gtx, labelled("title:space", func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
									layout.Rigid(u.label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, title).Layout),
									hspace(theme.PadSmall),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										if len(u.state.Spaces) == 0 {
											return layout.Dimensions{}
										}
										return smallIcon(gtx, u.icons.dropdown, theme.IconChevron)
									}),
								)
							}))
						}, u.spaceSwitcherMenu)
					}),
					hspace(theme.Pad),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if branch == "" {
							return layout.Dimensions{}
						}
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions { return smallIcon(gtx, u.icons.branch, theme.IconInline) }),
							hspace(theme.PadSmall),
							layout.Rigid(labelled("title:branch", u.dim(branch).Layout)),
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
				if !u.beta(core.BetaOverview) {
					return layout.Dimensions{}
				}
				return layout.Inset{Right: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.actionTip(gtx, "btn:overview", "", keymap.ToggleOverview, tipBelowEnd, func(gtx layout.Context) layout.Dimensions {
						dims := u.iconButton(gtx, &v.overview, "btn:overview", u.icons.overview, u.overviewOpen(), 28)
						if u.overviewOpen() {
							labelledBox("btn:overview:pressed", nothing)(gtx)
						}
						return dims
					})
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				v.plus.area.Activation = pointer.ButtonPrimary
				v.plus.area.AbsolutePosition = true
				return v.plus.layoutLazy(u, gtx, func(gtx layout.Context) layout.Dimensions {
					return u.tipWith(gtx, "btn:new-space", "New Space, Worktree or Tab", "", tipBelowEnd, func(gtx layout.Context) layout.Dimensions {
						return u.iconButton(gtx, &v.newSpace, "btn:new-space", u.icons.add, false, 28)
					})
				}, u.plusMenu)
			}),
			hspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return v.bellMenu.layoutLazy(u, gtx, func(gtx layout.Context) layout.Dimensions { return u.notifBell(gtx, &v.bell) },
					func() []menuItem { return u.bellMenu(gtx.Now) })
			}),
			hspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.actionTip(gtx, "btn:settings", "", keymap.Settings, tipBelowEnd, func(gtx layout.Context) layout.Dimensions {
					return u.iconButton(gtx, &v.settings, "btn:settings", u.icons.settings, false, 28)
				})
			}),
		)
	}
}

type stripView struct {
	btns    [twCount]widget.Clickable
	menus   [twCount]menu
	presses [twCount]bool
}

type strippedIcon struct {
	id   toolWindowID
	call op.CallOp
	size image.Point
}

func (v *stripView) layout(u *UI, s *side) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		size := image.Pt(gtx.Dp(theme.StripWidth), gtx.Constraints.Max.Y)
		gtx.Constraints = layout.Exact(size)
		fillRect(gtx, size, theme.Surface)
		for id := range v.btns {
			if v.btns[id].Clicked(gtx) {
				u.railButton(toolWindowID(id))
			}
		}
		s.stripAt = image.Rectangle{Min: s.origin, Max: s.origin.Add(size)}
		iconsX, borderX := 0, size.X-1
		if s.right {
			iconsX, borderX = 1, 0
		}
		fillRectAt(gtx, image.Rect(borderX, 0, borderX+1, size.Y), theme.Border)
		width, pad := size.X-1, gtx.Dp(theme.PadSmall)
		for g, k := range [2]dock{s.top, s.bottom} {
			icons := v.buttons(u, s, gtx, k)
			y := pad
			if g == 1 {
				y = size.Y - pad
				for i, ic := range icons {
					y -= ic.size.Y
					if i > 0 {
						y -= pad
					}
				}
			}
			s.icons[g] = s.icons[g][:0]
			for _, ic := range icons {
				at := image.Pt(iconsX+(width-ic.size.X)/2, y)
				t := op.Offset(at).Push(gtx.Ops)
				ic.call.Add(gtx.Ops)
				t.Pop()
				s.icons[g] = append(s.icons[g], stripIcon{id: ic.id, r: image.Rectangle{Min: at, Max: at.Add(ic.size)}})
				y += ic.size.Y + pad
			}
		}
		return layout.Dimensions{Size: size}
	}
}

func (u *UI) railLit(id toolWindowID) bool { return u.columnOf(id) != nil }

func (v *stripView) buttons(u *UI, s *side, gtx layout.Context, d dock) []strippedIcon {
	tip := tipRight
	if s.right {
		tip = tipLeft
	}
	gtx.Constraints.Min = image.Point{}
	var icons []strippedIcon
	for _, id := range u.docks.in(d) {
		spec := &toolWindows[id]
		if spec.icon == nil || !u.toolWindowAvailable(id) {
			continue
		}
		title := ""
		if spec.badgeTip != nil {
			title = spec.badgeTip(u)
		}
		folded := u.foldedAway(id)
		if title == "" && folded {
			title = spec.title + " · folded away, the window is too narrow for it beside the board: click to show it over the board"
		}
		button := func(gtx layout.Context) layout.Dimensions {
			return u.actionTip(gtx, spec.strip, title, spec.action, tip, func(gtx layout.Context) layout.Dimensions {
				draw := func(gtx layout.Context, c color.NRGBA) layout.Dimensions {
					if u.drag.dragging(id) {
						c = theme.TextFaint
					}
					return spec.icon(u, gtx, c)
				}
				return u.glyphButton(gtx, &v.btns[id], spec.strip, draw, u.railLit(id), 32)
			})
		}
		var badge layout.Widget
		if spec.badge != nil {
			badge = spec.badge(u, gtx)
		}
		if badge == nil && folded {
			badge = foldedDot(spec.key())
		}
		if badge != nil {
			plain := button
			button = func(gtx layout.Context) layout.Dimensions {
				return layout.Stack{Alignment: layout.NE}.Layout(gtx, layout.Stacked(plain), layout.Stacked(badge))
			}
		}
		m := op.Record(gtx.Ops)
		dims := u.pressArea(gtx, &v.presses[id], id, func(gtx layout.Context) layout.Dimensions {
			return v.menus[id].layoutLazy(u, gtx, button, func() []menuItem { return u.toolWindowMenu(id) })
		})
		icons = append(icons, strippedIcon{id: id, call: m.Stop(), size: dims.Size})
	}
	return icons
}

func (u *UI) toolWindow(gtx layout.Context, title string, area focusArea, toolbar layout.Widget, content layout.Widget) layout.Dimensions {
	return u.toolWindowSub(gtx, title, nil, area, toolbar, content)
}

func (u *UI) toolWindowSub(gtx layout.Context, title string, sub layout.Widget, area focusArea, toolbar layout.Widget, content layout.Widget) layout.Dimensions {
	focused := u.focusArea == area
	headerFill, titleColour := color.NRGBA{}, theme.TextDim
	if focused {
		headerFill, titleColour = theme.Hover, theme.Text
	}
	id := windowOfArea(area)
	h := &u.headers[id]
	if h.hide.Clicked(gtx) {
		u.hideToolWindow(id)
	}
	name := u.area("toolwindow:"+strings.ToLower(title)+focusSuffix(focused), u.label(theme.FontUIBold, theme.TextSizeNote, titleColour, title).Layout)
	if f := toolWindows[id].beta; f != "" {
		name = u.withBetaMark(f, name)
	}
	header := func(gtx layout.Context) layout.Dimensions {
		return hbar(gtx, theme.ToolHeaderHeight, headerFill, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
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
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return h.menu.layoutLazy(u, gtx, header, func() []menuItem { return u.toolWindowMenu(id) })
		}),
		layout.Flexed(1, content),
	)
}

type toolHeader struct {
	hide widget.Clickable
	menu menu
}

const hideGap unit.Dp = 6

func (u *UI) hideButton(gtx layout.Context, id toolWindowID) layout.Dimensions {
	label := "hide:" + toolWindows[id].key()
	return layout.Inset{Left: hideGap}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.actionTip(gtx, label, "Hide", keymap.HideActiveTool, tipBelowEnd, func(gtx layout.Context) layout.Dimensions {
			return u.iconButton(gtx, &u.headers[id].hide, label, u.icons.hide, false, 22)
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
	needs     needsView
	outbox    outboxView
	usage     usageView
	agentTip  tooltip
	agentMenu menu
}

func (v *statusBarView) agentSegment(u *UI, gtx layout.Context, segment layout.Widget, share float64, agent core.Agent) layout.Dimensions {
	if share < core.UsageShareNotable {
		return segment(gtx)
	}
	dims := u.hoverArea(gtx, &v.agentTip, segment)
	if v.agentTip.showing(gtx.Now) && u.modal() == "" {
		u.tooltipBox(gtx, "tooltip:agent", dims.Size, tipAbove, 340, func(gtx layout.Context) layout.Dimensions {
			sp, _ := u.state.Space(agent.SpaceID)
			where := sp.Name
			for _, wt := range sp.Worktrees {
				if wt.ID == agent.WorktreeID && wt.Branch != "" {
					where += " / " + wt.Branch
				}
			}
			return u.agentTooltip(gtx, agent, u.state.AgentTitle(agent.ID), where)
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
		if n := &u.state.Notices[i]; n.Kind == core.CreateKind && n.Creating() && !u.followsCardRow(*n) {
			return u.operationStatus(gtx, c, *n, "status:create")
		}
	}
	return layout.Dimensions{}
}

func (u *UI) operationStatus(gtx layout.Context, c *widget.Clickable, n core.Notice, id string) layout.Dimensions {
	if c.Clicked(gtx) && n.Hidden {
		u.sink.Push(core.SetNoticeHidden{ID: n.ID})
	}
	text := pushLine(n, gtx.Now)
	return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.quietControl(gtx, c, id, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "· ").Layout),
				layout.Rigid(u.loader(theme.StatusColor(core.Working), loaderSmall)),
				hspace(theme.PadSmall),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, text)
					l.MaxLines = 1
					return l.Layout(gtx)
				}),
			)
		})
	})
}

func (v *statusBarView) layout(u *UI) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		left, name := "no agent", ""
		var status core.Status
		hasStatus := false
		var agent core.Agent
		if tab, ok := u.state.ActiveTab(); ok && len(tab.Panes) > 0 {
			switch pane := tab.Active(); pane.Kind {
			case core.PaneTask:
				name, left = "task", "· "+pane.Command
			case core.PaneRun:
				name, left = "run", "· "+pane.Command
			case core.PaneSignIn:
				name, left = "sign-in", ""
				if v, ok := u.signInTabOf(pane.ID); ok {
					left = "· " + v.Account.Name + "'s sign-in, on this Mac"
				}
			case core.PaneLogs:
				name, left = "logs", "· docker compose logs · "+pane.Compose
				if pane.Service != "" {
					left += " · " + pane.Service
				}
			case core.PaneEditor:
				name, left = pane.Path, ""
				if st, ok := u.code.states[pane.ID]; ok && st.buf != nil {
					saved := "Saved"
					switch {
					case st.savePending:
						saved = "Saving…"
					case st.saveErr != "":
						saved = "Not saved"
					case st.dirty():
						saved = "Unsaved"
					}
					pos := st.positionText()
					if st.rendered {
						pos = renderedStatus(st)
					}
					if words := u.wordsStatus(st); words != "" {
						pos += " · " + words
					}
					left = "· " + pos + " · " + languageName(pane.Path) + " · " + saved
					if lt := langText(u.langStatus(st)); lt != "" {
						left += " · " + lt
					}
					if nt := st.navText(); nt != "" {
						left += " · " + nt
					}
				}
			case core.PaneShell:
				name, left = "shell", "· "+TerminalBackend
				if t := u.shells(pane.ID); t != nil {
					if title := t.Snapshot().Title; title != "" {
						left += " · " + title
					}
				}
			default:
				if ag, ok := u.state.AgentForPane(pane.ID); ok {
					name = ag.Name
					parts := []string{}
					if ag.Model != "" {
						parts = append(parts, ag.Model)
						if ag.ContextUsed >= 0 {
							parts = append(parts, fmt.Sprintf("%d%% context", ag.ContextUsed))
						}
					}
					shown := u.state.AgentStatus(&ag)
					parts = append(parts, agentState(shown))
					if TerminalBackendIsFake {
						parts = append(parts, "fake terminal (no libghostty-vt for this platform)")
					}
					left = "· " + strings.Join(parts, " · ")
					status, hasStatus = shown, true
					agent = ag
				}
			}
		}
		narrow := gtx.Constraints.Max.X < gtx.Dp(usageNarrow)
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(hline(theme.Border)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return hbar(gtx, theme.StatusBarHeight-1, theme.Surface, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: theme.Pad, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						prefs := u.state.Settings.UsagePrefs()
						share := 0.0
						if hasStatus && prefs.Show {
							share = u.state.WeeklyShare(core.UsageByAgent, agent.ID, u.now).Percent
						}
						segment := func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									st, _, ok := u.activeEditor()
									if !ok {
										return layout.Dimensions{}
									}
									return u.vimChip(gtx, st)
								}),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if !hasStatus {
										return layout.Dimensions{}
									}
									return u.dotSized(gtx, status, false, theme.DotSmall)
								}),
								hspace(theme.PadSmall+2),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if name == "" {
										return layout.Dimensions{}
									}
									return u.label(theme.FontUI, theme.TextSizeSmall, theme.Text, name).Layout(gtx)
								}),
								hspace(theme.PadSmall),
								layout.Rigid(labelled("status:mode", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, left).Layout)),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if !hasStatus {
										return layout.Dimensions{}
									}
									return u.accountChip(gtx, &v.account, agent)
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
										return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
											layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "· ").Layout),
											layout.Rigid(u.shareLabel("usage:agent-share", share)),
											layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, " wk").Layout),
										)
									})
								}),
							)
						}
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if !u.prefix.armed {
									return layout.Dimensions{}
								}
								return layout.Inset{Right: theme.PadSmall}.Layout(gtx, labelledBox("status:prefix", func(gtx layout.Context) layout.Dimensions {
									return u.keycap(gtx, u.km().PrefixChord().String()+" …")
								}))
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if !hasStatus {
									return segment(gtx)
								}
								return v.agentMenu.layoutLazy(u, gtx, func(gtx layout.Context) layout.Dimensions {
									return v.agentSegment(u, gtx, segment, share, agent)
								}, func() []menuItem { return u.agentGroup(agent, agentAt{}) })
							}),
							layout.Flexed(1, layout.Spacer{}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								dims := u.sandboxesStatus(gtx, &u.sbxStatus)
								if dims.Size.X > 0 {
									dims.Size.X += gtx.Dp(14)
								}
								return dims
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.macBusyStatus(gtx, &v.busy)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.perfMeter(gtx, &v.meter)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return v.usage.layout(u, gtx, narrow)
							}),
							hspace(14),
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
