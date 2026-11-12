package ui

import (
	"fmt"
	"image"
	"image/color"
	"time"

	"gioui.org/font"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/github"
	"github.com/ThreeDotsLabs/bento/internal/localcmd"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type spacesView struct {
	list        widget.List
	newSpace    widget.Clickable
	newSpaceRow widget.Clickable
	emptyMenu   menu
	filter      spacesFilterView
	rowsLen     int
	kinds       core.WorktreeKinds
}

type treeRow struct {
	space              *core.Space
	worktree           *core.Worktree
	file               *fileRow
	marks              []int
	scratch            string
	index              int
	n, of, dirty       int32
	reason             core.WorktreeKind
	hidden, hiddenOpen bool
	inGroup            bool
	depth              int8
	scratchHead        bool
	filtered           bool
	coming             bool
}

func (v *spacesView) rows(u *UI) []treeRow {
	rows := make([]treeRow, 0, v.rowsLen+4)
	v.kinds.Build(u.state)
	f := u.treeFilters[spacesNamesKey]
	filtering := f.active()
	for idx := range u.state.Spaces {
		sp := &u.state.Spaces[idx]
		if sp.Collapsed && !filtering {
			rows = append(rows, treeRow{space: sp, index: idx})
			continue
		}
		hiddenShown := u.hiddenOpen[sp.ID] || filtering
		kept := make([]*core.Worktree, 0, len(sp.Worktrees))
		var took [2][]*core.Worktree
		var tookN [2]int
		matched, hiddenDirty := 0, 0
		var spaceMarks []int
		for i := range sp.Worktrees {
			wt := &sp.Worktrees[i]
			kind := u.worktreeKind(&v.kinds, wt.ID)
			gone := u.state.HidesWorktree(wt.ID, kind) || hiddenShown && u.spacesHides(kind)
			if gone {
				tookN[kind-core.WorktreeMerged]++
				if u.dirtyLabel(wt.ID) != "" {
					d, _ := u.dirtyOf(wt.ID)
					hiddenDirty += d.Files
				}
			}
			if filtering {
				path := worktreePath(sp, wt)
				if !f.match(path) {
					continue
				}
				if matched == 0 {
					spaceMarks = f.spaceMarks(path, sp.Name)
				}
			}
			matched++
			if gone {
				took[kind-core.WorktreeMerged] = append(took[kind-core.WorktreeMerged], wt)
				continue
			}
			kept = append(kept, wt)
		}
		if filtering && matched == 0 {
			continue
		}
		head := treeRow{space: sp, index: idx}
		if filtering {
			head.filtered, head.marks, head.n, head.of = true, spaceMarks, int32(matched), int32(len(sp.Worktrees))
		}
		rows = append(rows, head)
		hiddenN, hiddenMatch := tookN[0]+tookN[1], len(took[0])+len(took[1])
		closes := hiddenN > 0 && (!filtering || hiddenMatch > 0)
		coming := 0
		if !filtering {
			coming = u.comingWorktrees(sp)
		}
		for _, n := range u.nested(sp, kept) {
			wt := n.wt
			row := treeRow{space: sp, index: idx, worktree: wt, depth: n.depth}
			if filtering {
				row.marks = f.marks(worktreePath(sp, wt), wt.DisplayName())
			}
			rows = append(rows, row)
			from := len(rows)
			rows = u.fileRows(rows, sp, idx, wt)
			for i := from; i < len(rows); i++ {
				rows[i].depth = n.depth
			}
		}
		if coming > 0 {
			rows = u.comingRows(rows, sp, idx)
		}
		if !closes {
			continue
		}
		open := hiddenShown
		rows = append(rows, treeRow{space: sp, index: idx, hidden: true, hiddenOpen: open, filtered: filtering, n: int32(hiddenMatch), of: int32(hiddenN), dirty: int32(hiddenDirty)})
		if !open {
			continue
		}
		for k, list := range took {
			if len(list) == 0 {
				continue
			}
			rows = append(rows, treeRow{space: sp, index: idx, reason: core.WorktreeMerged + core.WorktreeKind(k), filtered: filtering, n: int32(len(list)), of: int32(tookN[k])})
			for _, wt := range list {
				row := treeRow{space: sp, index: idx, worktree: wt, inGroup: true}
				if filtering {
					row.marks = f.marks(worktreePath(sp, wt), wt.DisplayName())
				}
				rows = append(rows, row)
				rows = u.fileRows(rows, sp, idx, wt)
			}
		}
	}
	if !filtering {
		rows = u.scratchRows(rows)
	}
	v.rowsLen = len(rows)
	return rows
}

func (v *spacesView) layout(u *UI) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if v.newSpace.Clicked(gtx) || v.newSpaceRow.Clicked(gtx) {
			u.openNewSpace()
		}
		toolbar := func(gtx layout.Context) layout.Dimensions { return v.toolbar(u, gtx) }
		return u.toolWindowSub(gtx, "Spaces", u.spacesSelHeader(gtx), areaSpaces, toolbar, func(gtx layout.Context) layout.Dimensions {
			u.spacesTreeDrawn()
			names := u.namesFilter()
			u.namesFilterInput(gtx)
			u.spacesFilterInput(gtx)
			rows := v.rows(u)
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					count, none := u.namesCount(names)
					return u.layoutTreeFilter(gtx, names, "spaces", areaSpaces, count, none)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if len(rows) == 0 {
						return layout.Dimensions{}
					}
					u.holdTop(gtx, &v.list.List, &u.keep.spacesTop, rows)
					return layoutList(gtx, &v.list.List, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
						return v.layoutRow(u, gtx, rows[i])
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if len(rows) == 0 || names.open {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: 12, Top: 6, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.quietLink(gtx, &v.newSpaceRow, "spaces:new-space-row", "+ New Space…")
					})
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return v.emptyMenu.layout(u, gtx, u.area("spaces:tree", func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min = gtx.Constraints.Max
						switch {
						case len(rows) > 0:
							return layout.Dimensions{Size: gtx.Constraints.Max}
						case names.active():
							return u.treeFilterEmpty(gtx, names, "spaces")
						}
						return u.emptyHint(gtx, "No spaces yet.")
					}), u.spacesEmptyMenu())
				}),
			)
		})
	}
}

func (v *spacesView) layoutRow(u *UI, gtx layout.Context, r treeRow) layout.Dimensions {
	if r.hidden {
		return v.layoutHiddenRow(u, gtx, r)
	}
	if r.reason != core.WorktreeKept {
		return v.layoutHiddenReason(u, gtx, r)
	}
	if r.scratchHead || r.scratch != "" {
		return v.layoutScratchRow(u, gtx, r)
	}
	if r.coming {
		return v.layoutComingRow(u, gtx, r)
	}
	if r.worktree == nil {
		return v.layoutSpaceRow(u, gtx, r)
	}
	if r.file != nil {
		return u.layoutFileRow(gtx, r, u.spacesFileHost(r.inGroup, r.depth))
	}
	return v.layoutWorktreeRow(u, gtx, r)
}

func (v *spacesView) layoutSpaceRow(u *UI, gtx layout.Context, r treeRow) layout.Dimensions {
	sp, idx := *r.space, r.index
	st := u.row(sp.ID)
	toggled := st.extra.Clicked(gtx)
	clicked := st.click.Clicked(gtx)
	_, pressed := u.pressedNow(gtx, &st.click)
	selectNow := pressed && !st.extra.Hovered() && !u.rename.active(renameSpace, sp.ID) || clicked && !endedPress(gtx, &st.click)
	if toggled || selectNow {
		u.releaseNested()
	}
	switch {
	case toggled:
		u.sink.Push(core.ToggleSpaceCollapsed{ID: sp.ID})
	case selectNow && u.overviewOpen():
		u.spacesSelWorktree = false
		u.spacesSelFile = ""
		u.dropSpacesSelection()
		u.focusToolWindow(gtx, twSpaces)
		if pressed && u.pressCount(gtx, "space:"+string(sp.ID)) == 2 {
			u.spacesGo(r.space, nil)
			break
		}
		u.overview.fromSpaces(u, r.space, nil)
	case selectNow:
		u.sink.Push(core.SelectSpace{ID: sp.ID})
		u.spacesSelWorktree = false
		u.spacesSelFile = ""
		u.dropSpacesSelection()
		u.focusToolWindow(gtx, twSpaces)
	}
	filtering := r.filtered
	chevron := u.icons.expanded
	if sp.Collapsed && !filtering {
		chevron = u.icons.collapsed
	}
	status := u.state.SpaceStatus(sp.ID)
	atSpace, _ := u.spacesAt()
	selected := sp.ID == atSpace && !u.spacesSelWorktree && u.spacesSelFile == ""
	return st.menu.layoutLazy(u, gtx, func(gtx layout.Context) layout.Dimensions {
		dims := u.clickRowIn(gtx, &st.click, "space:"+sp.Name, selected, areaSpaces, theme.RowHeight, func(gtx layout.Context) layout.Dimensions {
			semantic.SelectedOp(selected).Add(gtx.Ops)
			return layout.Inset{Left: theme.PadSmall, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return st.extra.Layout(gtx, labelled("space-toggle:"+sp.Name, func(gtx layout.Context) layout.Dimensions {
							return smallIcon(gtx, chevron, theme.IconChevron)
						}))
					}),
					hspace(theme.PadSmall),
					layout.Rigid(u.pulsedDotWidget(status, len(sp.Worktrees) == 0, u.spacePulse(sp.ID, status))),
					hspace(theme.Pad),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						if u.rename.active(renameSpace, sp.ID) {
							return u.rename.editor(u, gtx, "rename:"+string(sp.ID))
						}
						name := u.label(theme.FontUIBold, theme.TextSize, theme.Text, sp.Name)
						if !filtering {
							return name.Layout(gtx)
						}
						name.MaxLines = 1
						of := filterCount(int(r.n), int(r.of), "worktrees")
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
							layout.Rigid(markedLabel(name, r.marks)),
							hspace(theme.Pad),
							layout.Rigid(labelledBox("space-matches:"+sp.Name+":"+countID(of), u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, of).Layout)),
						)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !u.commandBusy(core.RefreshWorktrees{SpaceID: sp.ID}) {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: theme.PadSmall}.Layout(gtx, labelledBox("refresh-spinner:"+sp.Name, u.loader(theme.StatusColor(core.Working), loaderSmall)))
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						err := u.fetchFailed(sp)
						if err == "" {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.tipped(gtx, "tooltip:fetch-failed:"+sp.Name, "Fetching main failed, so the counts are from the last fetch. "+firstLineOf(err), u.area("fresh:fetch-failed:"+sp.Name, func(gtx layout.Context) layout.Dimensions {
								return smallIconColour(gtx, u.icons.checkFail, 12, theme.TextFaint)
							}))
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !sp.Collapsed || filtering {
							return layout.Dimensions{}
						}
						return u.arriving(gtx, lateKey{lateDirtyRollup, sp.ID}, func(gtx layout.Context) layout.Dimensions {
							return u.dirtyRollup(gtx, sp)
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !sp.Collapsed || filtering {
							return layout.Dimensions{}
						}
						return u.spaceCPUMark(gtx, st, r.space)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !sp.Collapsed || filtering {
							return layout.Dimensions{}
						}
						text, sentence := u.spaceRollupWords(sp)
						if text == "" {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.textTip(gtx, "fresh:rollup:"+sp.Name, sentence, u.area("fresh:rollup:"+sp.Name, u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, text).Layout))
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !u.state.Settings.UsagePrefs().Shares {
							return layout.Dimensions{}
						}
						share := u.state.WeeklyShare(core.UsageBySpace, sp.ID, u.now).Percent
						if share < core.UsageShareNotable {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.spaceShare(gtx, sp, share)
						})
					}),
				)
			})
		})
		u.spaceCPUTip(gtx, st, r.space, dims.Size)
		return dims
	}, func() []menuItem { return u.spaceMenu(sp, idx) })
}

func (v *spacesView) layoutWorktreeRow(u *UI, gtx layout.Context, r treeRow) layout.Dimensions {
	wt := r.worktree
	st := u.row(wt.ID)
	_, clicked := st.click.Update(gtx)
	mods, pressed := u.pressedNow(gtx, &st.click)
	if pressed || clicked {
		u.releaseNested()
	}
	if (pressed || clicked && !endedPress(gtx, &st.click)) && !wt.Removing {
		switch {
		case u.spacesSelClick(*wt, mods):
		case u.overviewOpen():
			u.spacesSelWorktree = true
			u.spacesSelFile = ""
			if pressed && u.pressCount(gtx, "worktree:"+string(wt.ID)) == 2 {
				u.spacesGo(r.space, wt)
				break
			}
			u.overview.fromSpaces(u, r.space, wt)
		default:
			u.sink.Push(core.OpenWorktree{ID: wt.ID})
			u.spacesSelWorktree = true
			u.spacesSelFile = ""
		}
		u.focusToolWindow(gtx, twSpaces)
	}
	status := u.state.WorktreeStatus(wt.ID)
	hasAgents := false
	for _, ag := range u.state.Agents {
		if ag.WorktreeID == wt.ID {
			hasAgents = true
			break
		}
	}
	current := wt.ID == u.state.ActiveWorktreeID
	multi := u.spacesSel.has(spacesSelOwner, string(wt.ID))
	_, atWorktree := u.spacesAt()
	selected := wt.ID == atWorktree && u.spacesSelFile == "" && (u.spacesSelWorktree || multi)
	if u.spacesSel.active(spacesSelOwner) {
		selected = selected && multi
	}
	id := fmt.Sprintf("worktree:%s/%s", r.space.Name, wt.DisplayName())
	nameColour := theme.Text
	nameFont := theme.FontUI
	if current {
		nameFont = theme.FontUIBold
	}
	if u.mergedShown(wt.ID) || wt.Removing || r.inGroup {
		nameColour = theme.TextFaint
	}
	indent := theme.PadSmall + theme.Indent + unit.Dp(r.depth)*theme.Indent
	if r.inGroup {
		indent += theme.Indent
	}
	from := ""
	if r.depth > 0 {
		from = u.nestedFrom(r.space, wt)
	}
	shares := u.state.Settings.UsagePrefs().Shares
	share := u.state.WeeklyShare(core.UsageByWorktree, wt.ID, u.now).Percent
	st.menu.width = worktreeMenuWidth
	return st.menu.layoutLazy(u, gtx, func(gtx layout.Context) layout.Dimensions {
		plainRow := func(gtx layout.Context) layout.Dimensions {
			return u.treeRowFill(gtx, &st.click, id, selected, multi, areaSpaces, theme.RowHeight, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: indent, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.filesChevron(gtx, &st.files, *r.space, *wt)
						}),
						hspace(theme.PadSmall),
						layout.Rigid(u.pulsedDotWidget(status, !hasAgents, u.worktreePulse(wt.ID, status))),
						hspace(theme.Pad),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							if r.space.NoGit {
								return labelledBox("no-git:"+r.space.Name, u.label(nameFont, theme.TextSize, theme.TextDim, noGitBranch).Layout)(gtx)
							}
							name := u.label(nameFont, theme.TextSize, nameColour, wt.DisplayName())
							if !wt.Removing {
								if len(r.marks) > 0 {
									name.MaxLines = 1
									if r.inGroup {
										name.Color = theme.TextDim
									}
								}
								if from == "" {
									return drawMarked(gtx, name, r.marks)
								}
								name.MaxLines = 1
								return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										gtx.Constraints.Min.X = 0
										return drawMarked(gtx, name, r.marks)
									}),
									layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
										return u.fromWhenRoom(gtx, "from:"+r.space.Name+"/"+wt.DisplayName(), from)
									}),
								)
							}
							name.MaxLines = 1
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
								layout.Flexed(1, name.Layout),
								hspace(theme.PadSmall),
								layout.Rigid(u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "removing").Layout),
								hspace(theme.PadSmall),
							)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							kind := "remove"
							op, running := u.state.RunningRemoval(r.space.ID)
							if !wt.Removing {
								kind = "push"
								op, running = u.state.RunningPush(wt.ID)
							}
							if !running && !wt.Removing {
								return layout.Dimensions{}
							}
							name := r.space.Name + "/" + wt.DisplayName()
							dims := u.hoverArea(gtx, &st.pushTip, func(gtx layout.Context) layout.Dimensions {
								return layout.Inset{Right: theme.PadSmall}.Layout(gtx, labelledBox(kind+"-spinner:"+name, u.loader(theme.StatusColor(core.Working), loaderSmall)))
							})
							if running && st.pushTip.showing(gtx.Now) && u.modal() == "" {
								u.tooltipBox(gtx, "tooltip:"+kind+":"+name, dims.Size, tipRight, 360, u.label(theme.FontUI, theme.TextSizeSmall, theme.Text, pushLine(op, gtx.Now)).Layout)
							}
							return dims
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.arriving(gtx, lateKey{lateDirty, wt.ID}, func(gtx layout.Context) layout.Dimensions {
								return u.dirtyBadge(gtx, r.space.Name, *wt)
							})
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.worktreeCPUMark(gtx, st, r.space.Name, wt)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.batchChip(gtx, r.space.Name, *wt)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.arriving(gtx, lateKey{latePR, wt.ID}, func(gtx layout.Context) layout.Dimensions {
								return u.prBadge(gtx, r.space.Name, *wt, &st.prSuggest, &st.prOpen)
							})
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.arriving(gtx, lateKey{lateFresh, wt.ID}, func(gtx layout.Context) layout.Dimensions {
								return u.freshBadge(gtx, r.space.Name, *wt)
							})
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.mergeWaitMark(gtx, r.space.Name, *wt)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if !shares || share < core.UsageShareNotable {
								return layout.Dimensions{}
							}
							return layout.Inset{Left: theme.PadSmall}.Layout(gtx, u.shareLabel("usage:worktree-share:"+r.space.Name+"/"+wt.Branch, share))
						}),
					)
				})
			})
		}
		row := func(gtx layout.Context) layout.Dimensions {
			dims := plainRow(gtx)
			if !current {
				return dims
			}
			labelledBox("current-worktree:"+r.space.Name+"/"+wt.DisplayName(), func(gtx layout.Context) layout.Dimensions {
				size := image.Pt(gtx.Dp(3), dims.Size.Y)
				fillRect(gtx, size, theme.Accent)
				return layout.Dimensions{Size: size}
			})(gtx)
			return dims
		}
		var pr github.PR
		hasPR := false
		if u.pulls != nil {
			pr, hasPR = u.pulls.PRForBranch(wt.ID)
		}
		want, hasWant := core.PRWant{}, false
		if !hasPR {
			want, hasWant = u.prWant(*wt)
		}
		fresh, hasFresh := u.freshnessOf(wt.ID)
		dirty, hasDirty := u.dirtyCardShown(wt.ID)
		hasShare := shares && share >= core.UsageShareNotable
		if !hasShare && !hasPR && !hasWant && !hasFresh && !hasDirty {
			dims := row(gtx)
			u.worktreeCPUTip(gtx, st, r.space.Name, wt, dims.Size)
			return dims
		}
		dims := u.hoverArea(gtx, &st.tip, row)
		u.worktreeCPUTip(gtx, st, r.space.Name, wt, dims.Size)
		if !st.tip.showing(gtx.Now) || st.partTip(gtx.Now) || u.modal() != "" {
			return dims
		}
		var parts []layout.Widget
		if hasDirty {
			parts = append(parts, func(gtx layout.Context) layout.Dimensions { return u.dirtyCard(gtx, *r.space, *wt, dirty, &st.dirty) })
		}
		if hasFresh {
			parts = append(parts, func(gtx layout.Context) layout.Dimensions { return u.freshCard(gtx, *r.space, *wt, fresh, &st.fresh) })
		}
		if hasShare {
			parts = append(parts, func(gtx layout.Context) layout.Dimensions { return u.worktreeTooltip(gtx, *r.space, *wt) })
		}
		if hasPR {
			parts = append(parts, func(gtx layout.Context) layout.Dimensions { return u.prTooltip(gtx, pr) })
		}
		if hasWant {
			parts = append(parts, func(gtx layout.Context) layout.Dimensions { return u.prWantTooltip(gtx, want, wt.PR.Draft) })
		}
		content := func(gtx layout.Context) layout.Dimensions {
			children := make([]layout.FlexChild, 0, len(parts))
			for i, p := range parts {
				top := unit.Dp(0)
				if i > 0 {
					top = theme.Pad
				}
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: top}.Layout(gtx, p)
				}))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		}
		tipID := "tooltip:worktree:" + string(wt.ID)
		if hasFresh || hasDirty {
			u.stickyTooltipBox(gtx, &st.tip, tipID, dims.Size, tipRight, 340, content)
		} else {
			u.tooltipBox(gtx, tipID, dims.Size, tipRight, 320, content)
		}
		return dims
	}, func() []menuItem {
		if u.spacesSel.has(spacesSelOwner, string(wt.ID)) {
			return u.selectionMenu()
		}
		u.dropSpacesSelection()
		return u.worktreeMenu(gtx, *r.space, *wt)
	})
}

func (u *UI) emptyHint(gtx layout.Context, s string) layout.Dimensions {
	return layout.Center.Layout(gtx, u.label(theme.FontUI, theme.TextSize, theme.TextDim, s).Layout)
}

func (u *UI) loadingHint(gtx layout.Context, s string) layout.Dimensions {
	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.spinner(theme.Accent)),
			hspace(theme.PadSmall),
			layout.Rigid(u.label(theme.FontUI, theme.TextSize, theme.TextDim, s).Layout),
		)
	})
}

type agentsView struct {
	list         widget.List
	sort         widget.Clickable
	sortMenu     menu
	sortTip      tooltip
	search       widget.Clickable
	match        agentMatcher
	ask          *agentAsk
	askClear     widget.Clickable
	order        []core.ID
	orderSort    core.AgentSort
	holdUntil    time.Time
	orderMemo    agentOrderMemo
	said         agentSaidLines
	hover        hoverState
	shares       agentShares
	resumeAll    widget.Clickable
	resumeAllTip tooltip
	markAllIdle  widget.Clickable
	revealPane   core.ID
}

type agentRow struct {
	header string
	folded bool
	n      int
	agent  *core.Agent
	space  *core.Space
	branch string
	marks  agentMarks
}

func (v *agentsView) rows(u *UI) []agentRow {
	rows := v.openRows(u)
	if !v.foldsShown(u) {
		return rows
	}
	return foldAgentRows(rows, u.state.Sidebar.AgentsFolded)
}

func (v *agentsView) openRows(u *UI) []agentRow {
	fresh := u.agentOrder()
	order := v.order
	if order == nil {
		order = fresh
	}
	return u.filterAgentRows(agentRowsFor(u.state, heldOrder(order, fresh), u.state.Sidebar.AgentsGrouped))
}

func (v *agentsView) layout(u *UI) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		v.updateOrder(u, gtx)
		v.filterUpdate(u, gtx)
		toolbar := func(gtx layout.Context) layout.Dimensions { return v.toolbar(u, gtx) }
		return u.toolWindowSub(gtx, "Agents", u.agentsSelHeader(gtx), areaAgents, toolbar, func(gtx layout.Context) layout.Dimensions {
			filter := u.agentsFilter()
			u.agentsFilterInput(gtx)
			rows := v.rows(u)
			v.takeShares(u, rows)
			if next, ok := nextAgeChange(u.state.Agents, gtx.Now); ok {
				u.wakeAt(next)
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					count, none := u.agentsFilterCount(filter, rows)
					return u.layoutTreeFilter(gtx, filter, "agents", areaAgents, count, none)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.askLine(u, gtx) }),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if u.state.Interrupted() == 0 {
						return layout.Dimensions{}
					}
					return v.interruptedLine(u, gtx)
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					switch {
					case len(rows) > 0:
					case filter.active():
						return u.treeFilterEmpty(gtx, filter, "agents")
					default:
						return u.emptyHint(gtx, "No agents running.")
					}
					v.reveal(rows)
					return v.hover.layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layoutList(gtx, &v.list.List, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
							return v.layoutRow(u, gtx, rows[i])
						})
					})
				}),
			)
		})
	}
}

func (v *agentsView) reveal(rows []agentRow) {
	id := v.revealPane
	if id == "" {
		return
	}
	v.revealPane = ""
	l := &v.list.List
	for i, r := range rows {
		if r.agent == nil || r.agent.PaneID != id {
			continue
		}
		switch {
		case i < l.Position.First:
			l.Position.First, l.Position.Offset = i, 0
		case l.Position.Count > 1 && i >= l.Position.First+l.Position.Count-1:
			l.Position.First, l.Position.Offset = i-l.Position.Count+2, 0
		}
		return
	}
}

const agentShareColumn unit.Dp = 36

const (
	agentAgeColumn unit.Dp = 30
	agentDialRoom  unit.Dp = 6 + 9 + 3
)

func (v *agentsView) takeShares(u *UI, rows []agentRow) {
	v.shares.reset()
	for _, r := range rows {
		if r.agent != nil {
			v.shares.add(u, r.agent)
		}
	}
}

type agentShares struct {
	by  map[core.ID]float64
	col bool
}

func (s *agentShares) reset() {
	if s.by == nil {
		s.by = make(map[core.ID]float64)
	}
	clear(s.by)
	s.col = false
}

func (s *agentShares) add(u *UI, ag *core.Agent) {
	if u.state.Settings.UsagePrefs().Shares {
		p := u.state.WeeklyShare(core.UsageByAgent, ag.ID, u.now).Percent
		s.by[ag.ID] = p
		s.col = s.col || p >= core.UsageShareNotable
	}
	s.col = s.col || u.agentLimitAccount(ag) != ""
}

func (v *agentsView) sortButton(u *UI, gtx layout.Context) layout.Dimensions {
	v.sortMenu.area.Activation = pointer.ButtonPrimary
	v.sortMenu.area.AbsolutePosition = true
	v.sort.Clicked(gtx)
	sb := u.state.Sidebar
	recent := sb.AgentsSort != core.SortBySpace
	name := "Space"
	if recent {
		name = "Recent"
	}
	items := []menuItem{
		{id: "agents-sort-recent", label: "Sort by Recent Activity", ticked: recent, action: func() { u.sink.Push(core.SetAgentsSort{Sort: core.SortByRecent}) }},
		{id: "agents-sort-space", label: "Sort by Space Order", ticked: !recent, action: func() { u.sink.Push(core.SetAgentsSort{Sort: core.SortBySpace}) }},
		separator(),
		{id: "agents-group", label: "Group by Space", ticked: sb.AgentsGrouped, action: func() { u.sink.Push(core.SetAgentsGrouped{Grouped: !sb.AgentsGrouped}) }},
		{id: "agents-said", label: "Show What New Results Say", ticked: !sb.AgentsHideSaid, action: func() { u.sink.Push(core.SetAgentsSaid{Hide: !sb.AgentsHideSaid}) }},
	}
	return v.sortMenu.layout(u, gtx, func(gtx layout.Context) layout.Dimensions {
		dims := u.hoverArea(gtx, &v.sortTip, func(gtx layout.Context) layout.Dimensions {
			return u.dropButton(gtx, &v.sort, "agents:sort", u.icons.sort, name, v.sortMenu.area.Active())
		})
		if v.sortTip.showing(gtx.Now) && !v.sortMenu.area.Active() && u.modal() == "" {
			u.tooltipBox(gtx, "tooltip:agents-sort", dims.Size, tipBelow, 200, u.label(theme.FontUI, theme.TextSizeSmall, theme.Text, "Sort and group").Layout)
		}
		return dims
	}, items)
}

func (v *agentsView) layoutRow(u *UI, gtx layout.Context, r agentRow) layout.Dimensions {
	if r.agent == nil {
		return v.agentGroupRow(u, gtx, r)
	}
	ag := r.agent
	st := u.row(ag.ID)
	u.agentRowInput(gtx, st, ag, resumable(*ag))
	active := false
	if tab, ok := u.state.ActiveTab(); ok && tab.ID == ag.TabID {
		active = true
	}
	if u.overviewPanel() != nil {
		active = u.panelLead(ag)
		if st.click.Hovered() {
			u.overview.board.panelHover = ag.PaneID
		}
	}
	multi := u.agentsSel.has(agentsSelOwner, string(ag.ID))
	if u.agentsSel.active(agentsSelOwner) {
		active = active && multi
	}
	return u.agentRowView(gtx, r, agentRowHome{
		st: st, id: st.agentIDsOf(ag.ID).row, lead: active, multi: multi, area: areaAgents,
		share: v.shares.by[ag.ID], shareCol: v.shares.col, said: v.saidOf(u, ag),
		menu: v.menuOf(u, st, ag.ID),
	})
}

func (v *agentsView) menuOf(u *UI, st *rowState, id core.ID) func() []menuItem {
	if st.agentMenu != nil && st.agentMenuOf == id {
		return st.agentMenu
	}
	st.agentMenuOf = id
	st.agentMenu = func() []menuItem {
		st.menu.width = 0
		if u.agentsSel.has(agentsSelOwner, string(id)) {
			return u.agentsSelectionMenu()
		}
		u.dropAgentsSelection()
		ag, ok := u.state.Agent(id)
		if !ok {
			return nil
		}
		return u.agentMenu(ag, u.agentTitle(&ag))
	}
	return st.agentMenu
}

type agentRowHome struct {
	st          *rowState
	id          string
	lead, multi bool
	area        focusArea
	share       float64
	shareCol    bool
	said        agentSaid
	menu        func() []menuItem
}

type agentUnder uint8

const (
	underNone agentUnder = iota
	underWait
	underPreparing
	underAccount
	underSaid
)

func (u *UI) agentUnderKind(ag *core.Agent, shown core.Status, said agentSaid) agentUnder {
	switch {
	case shown == core.Blocked && u.state.WaitingFor(ag).Kind != core.WaitNone:
		return underWait
	case u.preparing(ag):
		return underPreparing
	case u.hasAccountLine(ag):
		return underAccount
	case said.line != "":
		return underSaid
	}
	return underNone
}

func (u *UI) agentUnderOf(ag *core.Agent, shown core.Status, said agentSaid) layout.Widget {
	switch u.agentUnderKind(ag, shown, said) {
	case underWait:
		w := u.state.WaitingFor(ag)
		return func(gtx layout.Context) layout.Dimensions { return u.agentWaitLine(gtx, ag, w) }
	case underPreparing:
		line := u.preparingOf(ag)
		return func(gtx layout.Context) layout.Dimensions { return u.agentPreparingLine(gtx, ag, line) }
	case underAccount:
		line, ink := u.agentAccountLine(ag)
		return func(gtx layout.Context) layout.Dimensions { return u.agentLineIn(gtx, ag, line, ink) }
	case underSaid:
		return func(gtx layout.Context) layout.Dimensions { return u.agentSaidLine(gtx, ag, said) }
	}
	return nil
}

type agentLinesOf struct {
	r             agentRow
	st            *rowState
	space         string
	share         float64
	shareCol      bool
	said          agentSaid
	rename        bool
	wrapTitle     func(layout.Widget) layout.Widget
	before, after layout.Widget
}

type agentLines struct {
	shown core.Status
	signs agentSignsOf
	title layout.Widget
	under layout.Widget
}

type agentLinesDraw struct {
	u              *UI
	a              agentLinesOf
	shown          core.Status
	signs          agentSignsOf
	name           string
	resume         bool
	kind           agentUnder
	titleW, underW layout.Widget
}

func (u *UI) agentLinesFor(a agentLinesOf) agentLines {
	ag, st := a.r.agent, a.st
	d := &st.lines
	d.u, d.a = u, a
	d.resume = resumable(*ag)
	d.shown = u.state.AgentStatus(ag)
	d.signs = agentSignsOf{st: st, ag: ag, shown: d.shown, share: a.share, shareCol: a.shareCol, resume: d.resume}
	d.signs.limitAccount = u.agentLimitAccount(ag)
	d.name = u.agentTitle(ag)
	d.kind = u.agentUnderKind(ag, d.shown, a.said)
	if d.titleW == nil {
		d.titleW, d.underW = d.title, d.underLine
	}
	l := agentLines{shown: d.shown, signs: d.signs, title: d.titleW}
	if d.kind != underNone {
		l.under = d.underW
	}
	return l
}

func (d *agentLinesDraw) title(gtx layout.Context) layout.Dimensions {
	u, a := d.u, &d.a
	ag, st := a.r.agent, a.st
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(u.pulsedDotWidget(d.shown, false, u.agentPulse(ag.ID, d.shown))),
		hspace(theme.Pad),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if a.rename && u.rename.active(renamePane, ag.PaneID) {
				return u.rename.editor(u, gtx, "rename:"+string(ag.PaneID))
			}
			font, colour := agentTitleLook(d.shown)
			name := layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return drawMarked(gtx, u.label(font, theme.TextSize, colour, d.name), a.r.marks.title)
			})
			if a.wrapTitle != nil {
				name = layout.Rigid(a.wrapTitle(func(gtx layout.Context) layout.Dimensions {
					return drawMarked(gtx, u.label(font, theme.TextSize, colour, d.name), a.r.marks.title)
				}))
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				name,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					word := u.pickedAgentWord(ag.PaneID)
					if word == "" {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: theme.PadSmall}.Layout(gtx, labelledBox("agent-picked:"+string(ag.ID),
						u.label(theme.FontMono, theme.TextSizeSmall, theme.TextFaint, word).Layout))
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return u.agentPlace(gtx, a.r, a.space, st.agentIDsOf(ag.ID).place)
				}),
			)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if a.before == nil {
				return layout.Dimensions{}
			}
			return a.before(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !d.resume {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.rowResume(gtx, st, *ag)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.agentSigns(gtx, d.signs) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if a.after == nil {
				return layout.Dimensions{}
			}
			return a.after(gtx)
		}),
	)
}

func (d *agentLinesDraw) underLine(gtx layout.Context) layout.Dimensions {
	u, ag := d.u, d.a.r.agent
	switch d.kind {
	case underWait:
		return u.agentWaitLine(gtx, ag, u.state.WaitingFor(ag))
	case underPreparing:
		return u.agentPreparingLine(gtx, ag, u.preparingOf(ag))
	case underAccount:
		line, ink := u.agentAccountLine(ag)
		return u.agentLineIn(gtx, ag, line, ink)
	case underSaid:
		return u.agentSaidLine(gtx, ag, d.a.said)
	}
	return layout.Dimensions{}
}

func (u *UI) agentRowView(gtx layout.Context, r agentRow, h agentRowHome) layout.Dimensions {
	ag, st := r.agent, h.st
	paneName := u.agentTitle(ag)
	space := ""
	if !u.state.Sidebar.AgentsGrouped {
		space = r.space.Name
	}
	shares := u.state.Settings.UsagePrefs().Shares
	share := h.share
	lines := u.agentLinesFor(agentLinesOf{r: r, st: st, space: space, share: share, shareCol: h.shareCol, said: h.said, rename: true})
	under := lines.under
	height := theme.RowHeight
	if under != nil {
		height += agentUnderHeight
	}
	signs := lines.signs
	return st.menu.layoutLazy(u, gtx, func(gtx layout.Context) layout.Dimensions {
		titleLine := func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.Pad, Right: theme.Pad}.Layout(gtx, lines.title)
		}
		row := func(gtx layout.Context) layout.Dimensions {
			return u.treeRowFill(gtx, &st.click, h.id, h.lead, h.multi, h.area, height, func(gtx layout.Context) layout.Dimensions {
				if under == nil {
					return titleLine(gtx)
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, gtx.Dp(theme.RowHeight)))
						return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X = gtx.Constraints.Max.X
							return titleLine(gtx)
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, gtx.Dp(agentUnderHeight)))
						defer op.Offset(image.Pt(0, -gtx.Dp(agentUnderLift))).Push(gtx.Ops).Pop()
						return under(gtx)
					}),
				)
			})
		}
		if !shares || share < core.UsageShareNotable {
			dims := row(gtx)
			u.agentSignsTips(gtx, signs, dims.Size)
			return dims
		}
		dims := u.hoverArea(gtx, &st.tip, row)
		if st.tip.showing(gtx.Now) && !st.partTip(gtx.Now) && u.modal() == "" {
			u.tooltipBox(gtx, "tooltip:agent:"+string(ag.ID), dims.Size, tipRight, 320, func(gtx layout.Context) layout.Dimensions {
				return u.agentTooltip(gtx, *ag, paneName, r.space.Name+" / "+r.branch)
			})
		}
		u.agentSignsTips(gtx, signs, dims.Size)
		return dims
	}, h.menu)
}

func agentTitleLook(shown core.Status) (font.Font, color.NRGBA) {
	face, colour := theme.FontUI, theme.Text
	switch {
	case agentNeedsYou(shown):
		face = theme.FontUIBold
	case shown == core.Idle:
		colour = theme.TextDim
	}
	return face, colour
}

func agentPlaceInk() color.NRGBA { return theme.TextFaint }

func agentAgeInk(shown core.Status) color.NRGBA {
	switch shown {
	case core.Blocked:
		return theme.StatusColor(core.Blocked)
	case core.Done, core.Interrupted:
		return theme.TextDim
	}
	return theme.TextFaint
}

const agentPlaceCut unit.Dp = 72

func (u *UI) placeWidth(gtx layout.Context, s string) int {
	at := placeFace{gtx.Metric.PxPerSp, theme.FontUI.Typeface}
	if at != u.placeAt || len(u.placeWidths) > 512 {
		u.placeAt, u.placeWidths = at, nil
	}
	if w, ok := u.placeWidths[s]; ok {
		return w
	}
	if u.placeWidths == nil {
		u.placeWidths = map[string]int{}
	}
	w := u.textWidth(gtx, theme.FontUI, theme.TextSizeNote, s)
	u.placeWidths[s] = w
	return w
}

type placeFace struct {
	pxPerSp float32
	face    font.Typeface
}

func (u *UI) agentPlace(gtx layout.Context, r agentRow, space, id string) layout.Dimensions {
	none := layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
	room := gtx.Constraints.Max.X - gtx.Dp(3*theme.Pad)
	cut := gtx.Dp(agentPlaceCut)
	branchW := u.placeWidth(gtx, r.branch)
	spaceW, sepW := 0, 0
	if space != "" {
		spaceW, sepW = u.placeWidth(gtx, space), u.placeWidth(gtx, " · ")
	}
	showSpace, showBranch := space != "", true
	switch {
	case spaceW+sepW+branchW <= room:
	case space == "" && room >= cut:
	case space != "" && spaceW+sepW+cut <= room:
	case space != "" && (spaceW <= room || room >= cut):
		showBranch = false
	default:
		return none
	}
	ink := agentPlaceInk()
	return layout.E.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 2 * theme.Pad, Right: theme.Pad}.Layout(gtx, labelledBox(id, func(gtx layout.Context) layout.Dimensions {
			branch := func(gtx layout.Context) layout.Dimensions {
				return drawMarked(gtx, u.label(theme.FontUI, theme.TextSizeNote, ink, r.branch), r.marks.branch)
			}
			if !showSpace {
				return branch(gtx)
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return drawMarked(gtx, u.label(theme.FontUI, theme.TextSizeNote, ink, space), r.marks.space)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !showBranch {
						return layout.Dimensions{}
					}
					return u.label(theme.FontUI, theme.TextSizeNote, ink, " · ").Layout(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !showBranch {
						return layout.Dimensions{}
					}
					return branch(gtx)
				}),
			)
		}))
	})
}

func (u *UI) agentAge(gtx layout.Context, st *rowState, ag core.Agent, shown core.Status, col unit.Dp) layout.Dimensions {
	gtx.Constraints.Min.X = gtx.Dp(col)
	if !showsAge(ag) {
		return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
	}
	colour, face := agentAgeInk(shown), theme.FontUI
	if shown == core.Done || shown == core.Interrupted {
		face.Weight = font.Medium
	}
	age := max(gtx.Now.Sub(ag.OrderAt()), 0)
	text := st.agentIDsOf(ag.ID).ageWords(age)
	id := string(ag.ID)
	dims := u.hoverArea(gtx, &st.ageTip, u.area(st.agentIDsOf(ag.ID).age, func(gtx layout.Context) layout.Dimensions {
		label := u.label(face, theme.TextSizeNote, colour, text).Layout
		if shown != core.Working {
			return layout.E.Layout(gtx, label)
		}
		return layout.E.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				hspace(6),
				layout.Rigid(labelledBox(st.agentIDsOf(ag.ID).running, func(gtx layout.Context) layout.Dimensions {
					return u.runningDial(gtx, age, theme.TextFaint)
				})),
				hspace(3),
				layout.Rigid(label),
			)
		})
	}))
	if st.ageTip.showing(gtx.Now) && u.modal() == "" {
		u.tooltipBox(gtx, "tooltip:agent-age:"+id, dims.Size, tipRight, 280, u.label(theme.FontUI, theme.TextSizeSmall, theme.Text, ageTip(ag, gtx.Now)).Layout)
	}
	return dims
}

func isNumber(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func (u *UI) tabOf(ag *core.Agent) (core.Tab, bool) {
	for _, sp := range u.state.Spaces {
		for _, wt := range sp.Worktrees {
			for _, t := range wt.Tabs {
				if t.ID == ag.TabID {
					return t, true
				}
			}
		}
	}
	return core.Tab{}, false
}

const (
	agentUnderHeight unit.Dp = 16
	agentUnderLift   unit.Dp = 3
)

func (u *UI) agentWaitLine(gtx layout.Context, ag *core.Agent, w core.Waiting) layout.Dimensions {
	return layout.Inset{Left: theme.Pad + theme.Dot + theme.Pad, Right: theme.Pad}.Layout(gtx, labelledBox("agent-waits:"+string(ag.ID)+":"+w.Kind.String(), func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Point{}
		word := layout.Rigid(u.label(theme.FontUIMedium, theme.TextSizeNote, theme.StatusColor(core.Blocked), waitingWord(w)).Layout)
		if w.Detail == "" {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, word)
		}
		detail := u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, w.Detail)
		detail.MaxLines = 1
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			word,
			layout.Rigid(layout.Spacer{Width: 4}.Layout),
			layout.Rigid(u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "·").Layout),
			layout.Rigid(layout.Spacer{Width: 4}.Layout),
			layout.Flexed(1, detail.Layout),
		)
	}))
}

type agentSaid struct{ verdict, line string }

func verdictWords(verdict string) (string, colour, font.Font) {
	switch verdict {
	case localcmd.VerdictAsks:
		return "asks:", theme.StatusColor(core.Blocked), theme.FontUIBold
	case localcmd.VerdictFailed:
		return "failed:", theme.StatusColor(core.Blocked), theme.FontUIBold
	case localcmd.VerdictPartial:
		return "part done ·", theme.StatusColor(core.Working), theme.FontUI
	case localcmd.VerdictDone:
		return "done ·", theme.StatusColor(core.Done), theme.FontUI
	}
	return "", theme.TextDim, theme.FontUI
}

func (u *UI) agentSaidLine(gtx layout.Context, ag *core.Agent, said agentSaid) layout.Dimensions {
	return layout.Inset{Left: theme.Pad + theme.Dot + theme.Pad, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Point{}
		line := func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, said.line)
			l.MaxLines = 1
			return labelledBox("agent-said:"+string(ag.ID), l.Layout)(gtx)
		}
		word, ink, face := verdictWords(said.verdict)
		if word == "" {
			return line(gtx)
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(labelledBox("agent-verdict:"+string(ag.ID)+":"+said.verdict, u.label(face, theme.TextSizeNote, ink, word).Layout)),
			layout.Rigid(layout.Spacer{Width: 4}.Layout),
			layout.Flexed(1, line),
		)
	})
}

func (v *agentsView) saidOf(_ *UI, ag *core.Agent) agentSaid {
	return v.said.of(ag.ID)
}

type agentSaidLines struct {
	by     map[core.ID]agentSaid
	hidden bool
}

func (l *agentSaidLines) of(id core.ID) agentSaid { return l.by[id] }

func freshSaid(s *core.State, ag *core.Agent) agentSaid {
	if ag.Status != core.Done || s.Sidebar.AgentsHideSaid || ag.LeftLine == "" {
		return agentSaid{}
	}
	return agentSaid{verdict: ag.Verdict, line: ag.LeftLine}
}

func (l *agentSaidLines) stale(u *UI) bool {
	n := 0
	for i := range u.state.Agents {
		ag := &u.state.Agents[i]
		said := freshSaid(u.state, ag)
		if said.line == "" {
			continue
		}
		n++
		if l.by[ag.ID] != said {
			return true
		}
	}
	return n != len(l.by)
}

func (l *agentSaidLines) take(u *UI) {
	l.hidden = u.state.Sidebar.AgentsHideSaid
	if !l.stale(u) {
		return
	}
	said := map[core.ID]agentSaid{}
	for i := range u.state.Agents {
		if s := freshSaid(u.state, &u.state.Agents[i]); s.line != "" {
			said[u.state.Agents[i].ID] = s
		}
	}
	l.by = said
}

func (u *UI) agentAccountLine(ag *core.Agent) (string, colour) {
	if restarts, name := u.accountLineOf(ag); restarts && name != "" {
		return "restarts on " + name + " when its turn ends", theme.Accent
	}
	return "", theme.TextDim
}

func (u *UI) hasAccountLine(ag *core.Agent) bool {
	restarts, name := u.accountLineOf(ag)
	return restarts && name != ""
}

func (u *UI) agentLimitAccount(ag *core.Agent) string {
	if restarts, name := u.accountLineOf(ag); !restarts {
		return name
	}
	return ""
}

func (u *UI) accountLineOf(ag *core.Agent) (restarts bool, name string) {
	if len(u.state.Settings.Accounts) == 0 && len(u.state.AccountUsage) == 0 {
		return false, ""
	}
	_, _, pane, ok := u.state.Pane(ag.PaneID)
	if !ok {
		return false, ""
	}
	if next, ok := u.state.Account(pane.AccountNext); ok {
		return true, next.Name
	}
	if ag.Status != core.Working && u.state.AnyAccountAtLimit(u.now) && u.atLimit(ag.PaneID) {
		if acc, ok := u.state.PaneAccount(ag.PaneID); ok {
			return false, acc.Name
		}
	}
	return false, ""
}

func (u *UI) agentPreparingLine(gtx layout.Context, ag *core.Agent, text string) layout.Dimensions {
	return layout.Inset{Left: theme.Pad + theme.Dot + theme.Pad, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Point{}
		l := u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, text)
		l.MaxLines = 1
		return labelledBox("agent-preparing:"+string(ag.ID), l.Layout)(gtx)
	})
}

func (u *UI) agentLineIn(gtx layout.Context, ag *core.Agent, text string, ink colour) layout.Dimensions {
	return layout.Inset{Left: theme.Pad + theme.Dot + theme.Pad, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Point{}
		l := u.label(theme.FontUI, theme.TextSizeNote, ink, text)
		l.MaxLines = 1
		return labelledBox("agent-account:"+string(ag.ID), l.Layout)(gtx)
	})
}
