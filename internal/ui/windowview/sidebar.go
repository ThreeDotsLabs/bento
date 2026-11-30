package windowview

import (
	"fmt"
	"image"
	"image/color"
	"path"
	"strconv"
	"time"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/localcmd"
	"github.com/ThreeDotsLabs/bento/internal/ui/cpu"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/search"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type SpacesView struct {
	List        widget.List
	newSpace    widget.Clickable
	newSpaceRow widget.Clickable
	emptyMenu   menus.Menu
	filter      spacesFilterView
	rowsLen     int
	kinds       core.WorktreeKinds
	nestWt      []*core.Worktree
	nestDepth   []int8
	undo        spacesUndo
	drag        spacesDrag
}

func (v *SpacesView) Rows(u *WindowView) []uiview.TreeRow {
	rows := make([]uiview.TreeRow, 0, v.rowsLen+4)
	v.kinds.Build(u.State())
	f := u.TreeFilters()[uiview.SpacesNamesKey]
	filtering := f.Active()
	for idx := range u.State().Spaces {
		sp := &u.State().Spaces[idx]
		if (sp.Collapsed || v.drag.folds(sp.ID)) && !filtering {
			rows = append(rows, uiview.TreeRow{Space: sp, Index: idx})
			continue
		}
		hiddenShown := u.HiddenOpen[sp.ID] || filtering
		kept := make([]*core.Worktree, 0, len(sp.Worktrees))
		var took [2][]*core.Worktree
		var tookN [2]int
		matched, hiddenDirty := 0, 0
		var spaceMarks []int
		for i := range sp.Worktrees {
			wt := &sp.Worktrees[i]
			kind := u.worktreeKind(&v.kinds, wt.ID)
			gone := u.State().HidesWorktree(wt.ID, kind) || hiddenShown && u.spacesHides(kind)
			if gone {
				tookN[kind-core.WorktreeMerged]++
				if u.DirtyLabel(wt.ID) != "" {
					d, _ := u.DirtyOf(wt.ID)
					hiddenDirty += d.Files
				}
			}
			if filtering {
				path := uiview.WorktreePath(sp, wt)
				if !f.Match(path) {
					continue
				}
				if matched == 0 {
					spaceMarks = f.SpaceMarks(path, sp.Name)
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
		head := uiview.TreeRow{Space: sp, Index: idx}
		if filtering {
			head.Filtered, head.Marks, head.N, head.Of = true, spaceMarks, int32(matched), int32(len(sp.Worktrees))
		}
		rows = append(rows, head)
		hiddenN, hiddenMatch := tookN[0]+tookN[1], len(took[0])+len(took[1])
		closes := hiddenN > 0 && (!filtering || hiddenMatch > 0)
		coming := 0
		if !filtering {
			coming = u.ComingWorktrees(sp)
		}
		v.nestWt, v.nestDepth = u.NestedWorktrees(sp, kept, v.nestWt[:0], v.nestDepth[:0])
		for j, wt := range v.nestWt {
			depth := v.nestDepth[j]
			row := uiview.TreeRow{Space: sp, Index: idx, Worktree: wt, Depth: depth}
			if filtering {
				row.Marks = f.Marks(uiview.WorktreePath(sp, wt), wt.DisplayName())
			}
			rows = append(rows, row)
			from := len(rows)
			rows = u.FileRows(rows, sp, idx, wt)
			for i := from; i < len(rows); i++ {
				rows[i].Depth = depth
			}
		}
		if coming > 0 {
			rows = u.ComingRows(rows, sp, idx)
		}
		if !closes {
			continue
		}
		open := hiddenShown
		rows = append(rows, uiview.TreeRow{Space: sp, Index: idx, Hidden: true, HiddenOpen: open, Filtered: filtering, N: int32(hiddenMatch), Of: int32(hiddenN), Dirty: int32(hiddenDirty)})
		if !open {
			continue
		}
		for k, list := range took {
			if len(list) == 0 {
				continue
			}
			rows = append(rows, uiview.TreeRow{Space: sp, Index: idx, Reason: core.WorktreeMerged + core.WorktreeKind(k), Filtered: filtering, N: int32(len(list)), Of: int32(tookN[k])})
			for _, wt := range list {
				row := uiview.TreeRow{Space: sp, Index: idx, Worktree: wt, InGroup: true}
				if filtering {
					row.Marks = f.Marks(uiview.WorktreePath(sp, wt), wt.DisplayName())
				}
				rows = append(rows, row)
				rows = u.FileRows(rows, sp, idx, wt)
			}
		}
	}
	if !filtering {
		rows = u.ScratchRows(rows)
	}
	v.rowsLen = len(rows)
	return rows
}

func (v *SpacesView) Layout(u *WindowView) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if clicked := v.newSpace.Clicked(gtx); clicked || v.newSpaceRow.Clicked(gtx) {
			if clicked {
				u.CountAction(keymap.NewSpace, analytics.Click)
			}
			u.CountUse(func(c *reportpb.Usage) { c.NewSpace.OpenedFrom.SpacesWindow++ })
			u.OpenNewSpaceSheet()
		}
		toolbar := func(gtx layout.Context) layout.Dimensions { return v.toolbar(u, gtx) }
		return u.ToolWindowSub(gtx, "Spaces", u.spacesSelHeader(gtx), uiview.AreaSpaces, toolbar, func(gtx layout.Context) layout.Dimensions {
			u.SpacesTreeDrawn()
			names := u.NamesFilter()
			u.namesFilterInput(gtx)
			u.SpacesFilterInput(gtx)
			rows := v.Rows(u)
			folded := v.drag.foldsAny()
			v.dragEvents(u, gtx, rows)
			if v.drag.foldsAny() != folded {
				rows = v.Rows(u)
			}
			area := clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops)
			event.Op(gtx.Ops, &v.drag.tag)
			defer area.Pop()
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					count, none := u.namesCount(names)
					dims := u.LayoutTreeFilter(gtx, names, "spaces", uiview.AreaSpaces, count, none)
					v.drag.listTop = dims.Size.Y
					return dims
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if len(rows) == 0 {
						return layout.Dimensions{}
					}
					if v.drag.active() {
						return v.layoutDragging(u, gtx, rows)
					}
					return v.layoutList(u, gtx, rows)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if len(rows) == 0 || names.Open {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: 12, Top: 6, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.QuietLink(gtx, &v.newSpaceRow, "spaces:new-space-row", "+ New Space…")
					})
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return v.emptyMenu.Layout(u.MenusOf(), gtx, u.Area("spaces:tree", func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min = gtx.Constraints.Max
						switch {
						case len(rows) > 0:
							return layout.Dimensions{Size: gtx.Constraints.Max}
						case names.Active():
							return u.TreeFilterEmpty(gtx, names, "spaces")
						}
						return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(u.Label(theme.FontUI, theme.TextSize, theme.TextDim, "No spaces yet.").Layout),
								kit.Vspace(6),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return u.QuietLink(gtx, &v.newSpaceRow, "spaces:new-space-row", "+ New Space…")
								}),
							)
						})
					}), u.SpacesEmptyMenu())
				}),
			)
		})
	}
}

func (v *SpacesView) layoutRow(u *WindowView, gtx layout.Context, r uiview.TreeRow) layout.Dimensions {
	if r.Hidden {
		return v.layoutHiddenRow(u, gtx, r)
	}
	if r.Reason != core.WorktreeKept {
		return v.layoutHiddenReason(u, gtx, r)
	}
	if r.ScratchHead || r.Scratch != "" {
		return v.layoutScratchRow(u, gtx, r)
	}
	if r.Coming {
		return v.layoutComingRow(u, gtx, r)
	}
	if r.Worktree == nil {
		return v.layoutSpaceRow(u, gtx, r)
	}
	if r.File != nil {
		return u.LayoutFileRow(gtx, r, u.SpacesFileHost(r.InGroup, r.Depth))
	}
	return v.layoutWorktreeRow(u, gtx, r)
}

func (v *SpacesView) layoutSpaceRow(u *WindowView, gtx layout.Context, r uiview.TreeRow) layout.Dimensions {
	sp, idx := *r.Space, r.Index
	st := u.Row(sp.ID)
	toggled := st.Extra.Clicked(gtx)
	clicked := st.Click.Clicked(gtx)
	_, pressed := u.PressedNow(gtx, &st.Click)
	selectNow := pressed && !st.Extra.Hovered() && !u.Renaming(uiview.RenameSpace, sp.ID) || clicked && !uiview.EndedPress(gtx, &st.Click)
	if toggled || selectNow {
		u.ReleaseNested()
	}
	switch {
	case toggled:
		u.Sink().Push(core.ToggleSpaceCollapsed{ID: sp.ID})
	case selectNow && u.OverviewOpen():
		u.SpacesSelWorktree = false
		u.SpacesSelFile = ""
		u.DropSpacesSelection()
		u.FocusToolWindow(gtx, uiview.TwSpaces)
		if pressed && u.PressCount(gtx, "space:"+string(sp.ID)) == 2 {
			u.SpacesGo(r.Space, nil)
			break
		}
		u.Overview.FromSpaces(u, r.Space, nil)
	case selectNow:
		u.Sink().Push(core.SelectSpace{ID: sp.ID})
		u.SpacesSelWorktree = false
		u.SpacesSelFile = ""
		u.DropSpacesSelection()
		u.FocusToolWindow(gtx, uiview.TwSpaces)
	}
	filtering := r.Filtered
	chevron := u.Icons().Expanded
	if (sp.Collapsed || v.drag.folds(sp.ID)) && !filtering {
		chevron = u.Icons().Collapsed
	}
	status := u.State().SpaceStatus(sp.ID)
	atSpace, _ := u.SpacesAt()
	selected := sp.ID == atSpace && !u.SpacesSelWorktree && u.SpacesSelFile == ""
	return st.Menu.LayoutLazy(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
		dims := u.ClickRowInAt(gtx, &st.Click, "space:"+sp.Name, selected, u.FocusArea() == uiview.AreaSpaces, theme.RowHeight, func(gtx layout.Context) layout.Dimensions {
			semantic.SelectedOp(selected).Add(gtx.Ops)
			return layout.Inset{Left: theme.PadSmall, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return st.Extra.Layout(gtx, kit.Labelled("space-toggle:"+sp.Name, func(gtx layout.Context) layout.Dimensions {
							return uiview.SmallIcon(gtx, chevron, theme.IconChevron)
						}))
					}),
					kit.Hspace(theme.PadSmall),
					layout.Rigid(u.pulsedDot(status, len(sp.Worktrees) == 0, uiview.PulseOf{Space: sp.ID})),
					kit.Hspace(theme.Pad),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						if u.Renaming(uiview.RenameSpace, sp.ID) {
							return u.RenameEditor(gtx, "rename:"+string(sp.ID))
						}
						name := u.Label(theme.FontUIBold, theme.TextSize, theme.Text, sp.Name)
						if !filtering {
							return name.Layout(gtx)
						}
						name.MaxLines = 1
						of := uiview.FilterCount(int(r.N), int(r.Of), "worktrees")
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
							layout.Rigid(uiview.MarkedLabel(name, r.Marks)),
							kit.Hspace(theme.Pad),
							layout.Rigid(kit.LabelledBox("space-matches:"+sp.Name+":"+CountID(of), u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, of).Layout)),
						)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !u.CommandBusy(core.RefreshWorktrees{SpaceID: sp.ID}) {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: theme.PadSmall}.Layout(gtx, kit.LabelledBox("refresh-spinner:"+sp.Name, u.Loader(theme.StatusColor(core.Working), uiview.LoaderSmall)))
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						err := u.FetchFailed(sp)
						if err == "" {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.Tipped(gtx, "tooltip:fetch-failed:"+sp.Name, "Fetching main failed, so the counts are from the last fetch. "+uiview.FirstLineOf(err), u.Area("fresh:fetch-failed:"+sp.Name, func(gtx layout.Context) layout.Dimensions {
								return kit.SmallIconColour(gtx, u.Icons().CheckFail, 12, theme.TextFaint)
							}))
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !sp.Collapsed || filtering {
							return layout.Dimensions{}
						}
						return u.Arriving(gtx, LateKey{lateDirtyRollup, sp.ID}, func(gtx layout.Context) layout.Dimensions {
							return u.DirtyRollup(gtx, sp)
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !sp.Collapsed || filtering {
							return layout.Dimensions{}
						}
						return u.SpaceCPUMark(gtx, &st.cpuMark, r.Space)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !sp.Collapsed || filtering {
							return layout.Dimensions{}
						}
						text, sentence := u.SpaceRollupWords(sp)
						if text == "" {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.TextTip(gtx, "fresh:rollup:"+sp.Name, sentence, u.Area("fresh:rollup:"+sp.Name, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, text).Layout))
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !u.State().Settings.UsagePrefs().Shares {
							return layout.Dimensions{}
						}
						share := u.State().WeeklyShare(core.UsageBySpace, sp.ID, u.Now()).Percent
						if share < core.UsageShareNotable {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.SpaceShare(gtx, sp, share)
						})
					}),
				)
			})
		})
		u.SpaceCPUTip(gtx, &st.cpuMark, r.Space, dims.Size)
		return dims
	}, func() []menus.MenuItem { return u.SpaceMenu(sp, idx) })
}

func (v *SpacesView) layoutWorktreeRow(u *WindowView, gtx layout.Context, r uiview.TreeRow) layout.Dimensions {
	wt := r.Worktree
	st := u.Row(wt.ID)
	_, clicked := st.Click.Update(gtx)
	mods, pressed := u.PressedNow(gtx, &st.Click)
	if pressed || clicked {
		u.ReleaseNested()
	}
	if (pressed || clicked && !uiview.EndedPress(gtx, &st.Click)) && !wt.Removing {
		switch {
		case u.spacesSelClick(*wt, mods):
		case u.OverviewOpen():
			u.SpacesSelWorktree = true
			u.SpacesSelFile = ""
			if pressed && u.PressCount(gtx, "worktree:"+string(wt.ID)) == 2 {
				u.SpacesGo(r.Space, wt)
				break
			}
			u.Overview.FromSpaces(u, r.Space, wt)
		default:
			u.Sink().Push(core.OpenWorktree{ID: wt.ID})
			u.SpacesSelWorktree = true
			u.SpacesSelFile = ""
		}
		u.FocusToolWindow(gtx, uiview.TwSpaces)
	}
	status := u.State().WorktreeStatus(wt.ID)
	hasAgents := false
	for _, ag := range u.State().Agents {
		if ag.WorktreeID == wt.ID {
			hasAgents = true
			break
		}
	}
	current := wt.ID == u.State().ActiveWorktreeID
	multi := u.SpacesSel.Has(uiview.SpacesSelOwner, string(wt.ID))
	_, atWorktree := u.SpacesAt()
	selected := wt.ID == atWorktree && u.SpacesSelFile == "" && (u.SpacesSelWorktree || multi)
	if u.SpacesSel.Active(uiview.SpacesSelOwner) {
		selected = selected && multi
	}
	id := fmt.Sprintf("worktree:%s/%s", r.Space.Name, wt.DisplayName())
	nameColour := theme.Text
	nameFont := theme.FontUI
	if current {
		nameFont = theme.FontUIBold
	}
	if u.MergedShown(wt.ID) || wt.Removing || wt.Gone || r.InGroup {
		nameColour = theme.TextFaint
	}
	indent := theme.PadSmall + theme.Indent + unit.Dp(r.Depth)*theme.Indent
	if r.InGroup {
		indent += theme.Indent
	}
	from := ""
	if r.Depth > 0 {
		from = u.NestedFrom(r.Space, wt)
	}
	shares := u.State().Settings.UsagePrefs().Shares
	share := u.State().WeeklyShare(core.UsageByWorktree, wt.ID, u.Now()).Percent
	st.Menu.Width = worktreeMenuWidth
	return st.Menu.LayoutLazy(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
		plainRow := func(gtx layout.Context) layout.Dimensions {
			return u.TreeRowFillAt(gtx, &st.Click, id, selected, multi, u.FocusArea() == uiview.AreaSpaces, theme.RowHeight, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: indent, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.FilesChevron(gtx, &st.files, *r.Space, *wt)
						}),
						kit.Hspace(theme.PadSmall),
						layout.Rigid(u.pulsedDot(status, !hasAgents, uiview.PulseOf{Worktree: wt.ID})),
						kit.Hspace(theme.Pad),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							if r.Space.NoGit {
								return kit.LabelledBox("no-git:"+r.Space.Name, u.Label(nameFont, theme.TextSize, theme.TextDim, noGitBranch).Layout)(gtx)
							}
							name := u.Label(nameFont, theme.TextSize, nameColour, wt.DisplayName())
							if !wt.Removing && !wt.Gone {
								if len(r.Marks) > 0 {
									name.MaxLines = 1
									if r.InGroup {
										name.Color = theme.TextDim
									}
								}
								if from == "" && wt.RemoveOnMerge == nil {
									return uiview.DrawMarked(gtx, name, r.Marks)
								}
								name.MaxLines = 1
								goes, goesW := "", 0
								if w := wt.RemoveOnMerge; w != nil {
									goes, goesW = u.mergeWaitWords(gtx, *w, name, r.Marks)
								}
								return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										gtx.Constraints.Min.X = 0
										gtx.Constraints.Max.X = max(gtx.Constraints.Max.X-goesW, 0)
										return uiview.DrawMarked(gtx, name, r.Marks)
									}),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										if goes == "" {
											return layout.Dimensions{}
										}
										l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, goes)
										l.MaxLines = 1
										return layout.Inset{Left: theme.PadSmall}.Layout(gtx, kit.LabelledBox("merge-wait-words:"+r.Space.Name+"/"+wt.DisplayName(), l.Layout))
									}),
									layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
										if from == "" {
											return layout.Dimensions{}
										}
										return u.FromWhenRoom(gtx, "from:"+r.Space.Name+"/"+wt.DisplayName(), from)
									}),
								)
							}
							name.MaxLines = 1
							word := "removing"
							if wt.Gone {
								word = "removed"
							}
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
								layout.Flexed(1, name.Layout),
								kit.Hspace(theme.PadSmall),
								layout.Rigid(kit.LabelledBox("worktree-word:"+r.Space.Name+"/"+wt.DisplayName(), u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, word).Layout)),
								kit.Hspace(theme.PadSmall),
							)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							kind := "remove"
							op, running := u.State().RunningRemoval(r.Space.ID)
							if !wt.Removing {
								kind = "push"
								op, running = u.State().RunningPush(wt.ID)
							}
							if !running && !wt.Removing {
								return layout.Dimensions{}
							}
							name := r.Space.Name + "/" + wt.DisplayName()
							dims := u.HoverArea(gtx, &st.pushTip, func(gtx layout.Context) layout.Dimensions {
								return layout.Inset{Right: theme.PadSmall}.Layout(gtx, kit.LabelledBox(kind+"-spinner:"+name, u.Loader(theme.StatusColor(core.Working), uiview.LoaderSmall)))
							})
							if running && st.pushTip.Showing(gtx.Now) && u.Modal() == "" {
								u.TooltipBox(gtx, "tooltip:"+kind+":"+name, dims.Size, kit.TipRight, 360, u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, PushLine(op, gtx.Now)).Layout)
							}
							return dims
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.Arriving(gtx, LateKey{LateDirty, wt.ID}, func(gtx layout.Context) layout.Dimensions {
								return u.DirtyBadge(gtx, r.Space.Name, *wt)
							})
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.WorktreeCPUMark(gtx, &st.cpuMark, r.Space.Name, wt)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.BatchChip(gtx, r.Space.Name, *wt)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.Arriving(gtx, LateKey{latePR, wt.ID}, func(gtx layout.Context) layout.Dimensions {
								return u.PrBadge(gtx, r.Space.Name, *wt, &st.prSuggest, &st.prOpen)
							})
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.Arriving(gtx, LateKey{lateFresh, wt.ID}, func(gtx layout.Context) layout.Dimensions {
								return u.FreshBadge(gtx, r.Space.Name, *wt)
							})
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.MergeWaitMark(gtx, r.Space.Name, *wt)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if !shares || share < core.UsageShareNotable {
								return layout.Dimensions{}
							}
							return layout.Inset{Left: theme.PadSmall}.Layout(gtx, u.ShareLabel("usage:worktree-share:"+r.Space.Name+"/"+wt.Branch, share))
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
			kit.LabelledBox("current-worktree:"+r.Space.Name+"/"+wt.DisplayName(), func(gtx layout.Context) layout.Dimensions {
				size := image.Pt(gtx.Dp(3), dims.Size.Y)
				kit.FillRect(gtx, size, theme.Accent)
				return layout.Dimensions{Size: size}
			})(gtx)
			return dims
		}
		var pr forge.PR
		hasPR := false
		if u.Pulls() != nil {
			pr, hasPR = u.Pulls().PRForBranch(wt.ID)
		}
		want, hasWant := core.PRWant{}, false
		if !hasPR {
			want, hasWant = u.PrWant(*wt)
		}
		fresh, hasFresh := u.FreshnessOf(wt.ID)
		dirty, hasDirty := u.DirtyCardShown(wt.ID)
		hasShare := shares && share >= core.UsageShareNotable
		if !hasShare && !hasPR && !hasWant && !hasFresh && !hasDirty {
			dims := row(gtx)
			u.WorktreeCPUTip(gtx, &st.cpuMark, r.Space.Name, wt, dims.Size)
			return dims
		}
		dims := u.HoverArea(gtx, &st.Tip, row)
		u.WorktreeCPUTip(gtx, &st.cpuMark, r.Space.Name, wt, dims.Size)
		if !st.Tip.Showing(gtx.Now) || st.partTip(gtx.Now) || u.Modal() != "" {
			return dims
		}
		var parts []layout.Widget
		if hasDirty {
			parts = append(parts, func(gtx layout.Context) layout.Dimensions { return u.DirtyCard(gtx, *r.Space, *wt, dirty, &st.dirty) })
		}
		if hasFresh {
			parts = append(parts, func(gtx layout.Context) layout.Dimensions { return u.FreshCard(gtx, *r.Space, *wt, fresh, &st.fresh) })
		}
		if hasShare {
			parts = append(parts, func(gtx layout.Context) layout.Dimensions { return u.WorktreeTooltip(gtx, *r.Space, *wt) })
		}
		if hasPR {
			parts = append(parts, func(gtx layout.Context) layout.Dimensions { return u.PrTooltip(gtx, wt.ID, pr) })
		}
		if hasWant {
			parts = append(parts, func(gtx layout.Context) layout.Dimensions { return u.PrWantTooltip(gtx, want, wt.PR.Draft) })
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
			u.StickyTooltipBox(gtx, &st.Tip, tipID, dims.Size, kit.TipRight, 340, content)
		} else {
			u.TooltipBox(gtx, tipID, dims.Size, kit.TipRight, 320, content)
		}
		return dims
	}, func() []menus.MenuItem {
		if u.SpacesSel.Has(uiview.SpacesSelOwner, string(wt.ID)) {
			return u.selectionMenu()
		}
		u.DropSpacesSelection()
		return u.WorktreeMenu(gtx, *r.Space, *wt)
	})
}

func (u *WindowView) EmptyHint(gtx layout.Context, s string) layout.Dimensions {
	return layout.Center.Layout(gtx, u.Label(theme.FontUI, theme.TextSize, theme.TextDim, s).Layout)
}

func (u *WindowView) LoadingHint(gtx layout.Context, s string) layout.Dimensions {
	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.Spinner(theme.Accent)),
			kit.Hspace(theme.PadSmall),
			layout.Rigid(u.Label(theme.FontUI, theme.TextSize, theme.TextDim, s).Layout),
		)
	})
}

type AgentsView struct {
	List         widget.List
	sort         widget.Clickable
	sortMenu     menus.Menu
	sortTip      kit.Tooltip
	search       widget.Clickable
	match        agentMatcher
	Ask          *search.AgentAsk
	askClear     widget.Clickable
	order        []core.ID
	orderSort    core.AgentSort
	holdUntil    time.Time
	orderMemo    agentOrderMemo
	said         agentSaidLines
	hover        uiview.HoverState
	shares       agentShares
	resumeAll    widget.Clickable
	resumeAllTip kit.Tooltip
	markAllIdle  widget.Clickable
	revealPane   core.ID
	hide         agentsHide
	showHidden   widget.Clickable
}

type agentRow struct {
	Header         string
	folded         bool
	hiddenRow, dim bool
	n              int
	Agent          *core.Agent
	Space          *core.Space
	branch         string
	marks          agentMarks
}

func (v *AgentsView) Rows(u *WindowView) []agentRow {
	rows, hidden := v.stateRows(u, v.allRows(u))
	if v.foldsShown(u) {
		rows = foldAgentRows(rows, u.State().Sidebar.AgentsFolded)
	}
	return append(rows, v.hiddenSection(u, hidden)...)
}

func (v *AgentsView) OpenRows(u *WindowView) []agentRow {
	rows, _ := v.stateRows(u, v.allRows(u))
	return rows
}

func (v *AgentsView) allRows(u *WindowView) []agentRow {
	fresh := u.AgentOrder()
	order := v.order
	if order == nil {
		order = fresh
	}
	return u.filterAgentRows(AgentRowsFor(u.State(), HeldOrder(order, fresh), u.State().Sidebar.AgentsGrouped))
}

func (v *AgentsView) Layout(u *WindowView) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		v.updateOrder(u, gtx)
		v.filterUpdate(u, gtx)
		toolbar := func(gtx layout.Context) layout.Dimensions { return v.toolbar(u, gtx) }
		return u.ToolWindowSub(gtx, "Agents", u.agentsSelHeader(gtx), uiview.AreaAgents, toolbar, func(gtx layout.Context) layout.Dimensions {
			filter := u.AgentsFilter()
			u.agentsFilterInput(gtx)
			rows := v.Rows(u)
			v.takeShares(u, rows)
			if next, ok := NextAgeChange(u.State().Agents, gtx.Now); ok {
				u.WakeAt(next)
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					count, none := u.agentsFilterCount(filter, rows)
					return u.LayoutTreeFilter(gtx, filter, "agents", uiview.AreaAgents, count, none)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.askLine(u, gtx) }),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if u.State().Interrupted() == 0 {
						return layout.Dimensions{}
					}
					return v.interruptedLine(u, gtx)
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					switch {
					case len(rows) > 0:
					case filter.Active():
						return u.TreeFilterEmpty(gtx, filter, "agents")
					default:
						return u.EmptyHint(gtx, "No agents running.")
					}
					v.reveal(rows)
					list := func(gtx layout.Context) layout.Dimensions {
						return v.hover.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return kit.LayoutList(gtx, &v.List.List, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
								return v.layoutRow(u, gtx, rows[i])
							})
						})
					}
					if !rows[0].hiddenRow {
						return list(gtx)
					}
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.allHiddenLine(u, gtx, v.hide.count) }),
						layout.Flexed(1, list),
					)
				}),
			)
		})
	}
}

func (v *AgentsView) reveal(rows []agentRow) {
	id := v.revealPane
	if id == "" {
		return
	}
	v.revealPane = ""
	l := &v.List.List
	for i, r := range rows {
		if r.Agent == nil || r.Agent.PaneID != id {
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

func (v *AgentsView) takeShares(u *WindowView, rows []agentRow) {
	v.shares.reset(u.State(), u.Now())
	for _, r := range rows {
		if r.Agent != nil {
			v.shares.add(u, r.Agent)
		}
	}
}

type agentShares struct {
	by      map[core.ID]float64
	col     bool
	kept    map[core.ID]float64
	keptRev uint64
	keptAt  time.Time
}

const agentSharesKept = time.Second

func (s *agentShares) reset(st *core.State, now time.Time) {
	if s.by == nil {
		s.by, s.kept = make(map[core.ID]float64), make(map[core.ID]float64)
	}
	clear(s.by)
	s.col = false
	if s.keptRev != st.UsageTabRev || s.keptAt.IsZero() || now.Sub(s.keptAt) >= agentSharesKept || now.Before(s.keptAt) {
		clear(s.kept)
		s.keptRev, s.keptAt = st.UsageTabRev, now
	}
}

func (s *agentShares) share(st *core.State, id core.ID, now time.Time) float64 {
	p, ok := s.kept[id]
	if !ok {
		p = st.WeeklyShare(core.UsageByAgent, id, now).Percent
		s.kept[id] = p
	}
	return p
}

func (s *agentShares) add(u *WindowView, ag *core.Agent) {
	if u.State().Settings.UsagePrefs().Shares {
		p := s.share(u.State(), ag.ID, u.Now())
		s.by[ag.ID] = p
		s.col = s.col || p >= core.UsageShareNotable
	}
	s.col = s.col || u.agentLimitAccount(ag) != ""
}

func (v *AgentsView) sortButton(u *WindowView, gtx layout.Context) layout.Dimensions {
	v.sortMenu.Area.Activation = pointer.ButtonPrimary
	v.sortMenu.Area.AbsolutePosition = true
	v.sort.Clicked(gtx)
	sb := u.State().Sidebar
	recent := sb.AgentsSort != core.SortBySpace
	items := func() []menus.MenuItem {
		return append([]menus.MenuItem{
			{Id: "agents-sort-recent", Label: "Sort by Recent Activity", Radio: true, Ticked: recent, Action: func() { u.Sink().Push(core.SetAgentsSort{Sort: core.SortByRecent}) }},
			{Id: "agents-sort-space", Label: "Sort by Space Order", Radio: true, Ticked: !recent, Action: func() { u.Sink().Push(core.SetAgentsSort{Sort: core.SortBySpace}) }},
			menus.Separator(),
			{Id: "agents-group", Label: "Group by Space", Ticked: sb.AgentsGrouped, Action: func() { u.Sink().Push(core.SetAgentsGrouped{Grouped: !sb.AgentsGrouped}) }},
			{Id: "agents-said", Label: "Show What New Results Say", Ticked: !sb.AgentsHideSaid, Action: func() { u.Sink().Push(core.SetAgentsSaid{Hide: !sb.AgentsHideSaid}) }},
			menus.Separator(),
		}, v.hideItems(u)...)
	}
	lit := sb.AgentsHideIdle || sb.AgentsHideWorking
	return v.sortMenu.LayoutLazy(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
		dims := u.HoverArea(gtx, &v.sortTip, func(gtx layout.Context) layout.Dimensions {
			return u.IconButton(gtx, &v.sort, "agents:sort", u.Icons().Filter, lit || v.sortMenu.Area.Active(), 24)
		})
		if v.sortTip.Showing(gtx.Now) && !v.sortMenu.Area.Active() && u.Modal() == "" {
			u.TooltipBox(gtx, "tooltip:agents-sort", dims.Size, kit.TipBelow, 260, u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, v.funnelTip(u)).Layout)
		}
		return dims
	}, items)
}

func (v *AgentsView) layoutRow(u *WindowView, gtx layout.Context, r agentRow) layout.Dimensions {
	switch {
	case r.hiddenRow:
		return v.layoutHiddenRow(u, gtx, r)
	case r.Agent == nil && r.dim:
		return v.layoutHiddenSpace(u, gtx, r)
	case r.Agent == nil:
		return v.agentGroupRow(u, gtx, r)
	case r.dim:
		return dimmed(gtx, func(gtx layout.Context) layout.Dimensions { return v.layoutAgentRow(u, gtx, r) })
	}
	return v.layoutAgentRow(u, gtx, r)
}

func (v *AgentsView) layoutAgentRow(u *WindowView, gtx layout.Context, r agentRow) layout.Dimensions {
	ag := r.Agent
	st := u.Row(ag.ID)
	u.agentRowInput(gtx, st, ag, uiview.Resumable(*ag))
	active := false
	if tab, ok := u.State().ActiveTab(); ok && tab.ID == ag.TabID {
		active = true
	}
	if u.OverviewPanelShown() {
		active = u.panelLead(ag)
		if st.Click.Hovered() {
			u.Overview.Board.panelHover = ag.PaneID
		}
	}
	multi := u.AgentsSel.Has(AgentsSelOwner, string(ag.ID))
	if u.AgentsSel.Active(AgentsSelOwner) {
		active = active && multi
	}
	return u.agentRowView(gtx, r, agentRowHome{
		st: st, id: st.agentIDsOf(ag.ID).row, lead: active, multi: multi, area: uiview.AreaAgents,
		share: v.shares.by[ag.ID], shareCol: v.shares.col, said: v.saidOf(u, ag),
		menu: v.menuOf(u, st, ag.ID),
	})
}

func (v *AgentsView) menuOf(u *WindowView, st *RowState, id core.ID) func() []menus.MenuItem {
	if st.agentMenu != nil && st.agentMenuOf == id {
		return st.agentMenu
	}
	st.agentMenuOf = id
	st.agentMenu = func() []menus.MenuItem {
		st.Menu.Width = 0
		if u.AgentsSel.Has(AgentsSelOwner, string(id)) {
			return u.agentsSelectionMenu()
		}
		u.DropAgentsSelection()
		ag, ok := u.State().Agent(id)
		if !ok {
			return nil
		}
		return u.AgentMenu(ag, u.AgentTitle(&ag))
	}
	return st.agentMenu
}

type agentRowHome struct {
	st          *RowState
	id          string
	lead, multi bool
	area        uiview.FocusArea
	share       float64
	shareCol    bool
	said        agentSaid
	menu        func() []menus.MenuItem
}

type agentUnder uint8

const (
	underNone agentUnder = iota
	underWait
	underPreparing
	underAccount
	underSaid
	underHold
)

func (u *WindowView) agentUnderKind(ag *core.Agent, shown core.Status, said agentSaid) (agentUnder, core.RowUnder) {
	under := u.State().UnderOf(ag, shown, core.Said{Verdict: said.verdict, Line: said.line}, u.accountWords(ag))
	return underKinds[under.Kind], under
}

var underKinds = map[core.UnderKind]agentUnder{core.UnderNone: underNone, core.UnderWait: underWait,
	core.UnderPreparing: underPreparing, core.UnderAccount: underAccount, core.UnderSaid: underSaid, core.UnderHold: underHold}

func (u *WindowView) accountWords(ag *core.Agent) string {
	if len(u.State().Settings.Accounts) == 0 && len(u.State().AccountUsage) == 0 {
		return ""
	}
	return u.State().AccountWords(ag)
}

func (u *WindowView) agentUnderOf(ag *core.Agent, shown core.Status, said agentSaid) layout.Widget {
	kind, under := u.agentUnderKind(ag, shown, said)
	if kind == underNone {
		return nil
	}
	return func(gtx layout.Context) layout.Dimensions { return u.drawUnder(gtx, ag, kind, under, said, nil) }
}

func (u *WindowView) drawUnder(gtx layout.Context, ag *core.Agent, kind agentUnder, under core.RowUnder, said agentSaid, tip *kit.Tooltip) layout.Dimensions {
	switch kind {
	case underWait:
		return u.agentWaitLine(gtx, ag, under.Wait, tip)
	case underPreparing:
		return u.agentPreparingLine(gtx, ag, under.Text)
	case underAccount:
		return u.agentLineIn(gtx, ag, under.Text, theme.Accent)
	case underSaid:
		return u.agentSaidLine(gtx, ag, said)
	case underHold:
		return u.agentHoldLine(gtx, ag, under.Text)
	}
	return layout.Dimensions{}
}

type agentLinesOf struct {
	r             agentRow
	st            *RowState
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
	a                      agentLinesOf
	shown                  core.Status
	signs                  agentSignsOf
	name                   string
	resume                 bool
	kind                   agentUnder
	under                  core.RowUnder
	titleW, underW, dotW   layout.Widget
	ringW, dotBoxW, hoverW layout.Widget
	dotSize                image.Point
}

func (u *WindowView) agentLinesFor(a agentLinesOf) agentLines {
	ag, st := a.r.Agent, a.st
	d := &st.lines
	d.a = a
	d.resume = uiview.Resumable(*ag)
	d.shown = u.State().AgentStatus(ag)
	d.signs = agentSignsOf{st: st, ag: ag, shown: d.shown, share: a.share, shareCol: a.shareCol, resume: d.resume}
	d.signs.limitAccount = u.agentLimitAccount(ag)
	d.name = u.AgentTitle(ag)
	d.kind, d.under = u.agentUnderKind(ag, d.shown, a.said)
	if d.titleW == nil {
		d.titleW = func(gtx layout.Context) layout.Dimensions { return d.title(u, gtx) }
		d.underW = func(gtx layout.Context) layout.Dimensions { return d.underLine(u, gtx) }
	}
	l := agentLines{shown: d.shown, signs: d.signs, title: d.titleW}
	if d.kind != underNone {
		l.under = d.underW
	}
	return l
}

func (d *agentLinesDraw) dot(u *WindowView) layout.Widget {
	if d.dotW == nil {
		d.ringW = func(gtx layout.Context) layout.Dimensions {
			ag := d.a.r.Agent
			return u.PulsedDot(gtx, d.shown, ag.Asleep, uiview.PulseOf{Agent: ag.ID})
		}
		d.dotBoxW = func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: d.dotSize} }
		d.hoverW = func(gtx layout.Context) layout.Dimensions {
			id := d.a.st.agentIDsOf(d.a.r.Agent.ID).asleepLabel()
			return kit.AreaWith(gtx, u.Tag(id), id, d.dotBoxW)
		}
		d.dotW = func(gtx layout.Context) layout.Dimensions {
			ag, st := d.a.r.Agent, d.a.st
			ids := st.agentIDsOf(ag.ID)
			dims := kit.LabelBox(gtx, ids.dotLabel(d.shown), d.ringW)
			if !ag.Asleep {
				return dims
			}
			u.Strokes.Zz(gtx, dims.Size.X, gtx.Metric.PxPerDp, asleepZzColour())
			d.dotSize = dims.Size
			u.HoverArea(gtx, &st.asleepTip, d.hoverW)
			if st.asleepTip.Showing(gtx.Now) && u.Modal() == "" {
				u.TooltipBox(gtx, "tooltip:"+ids.asleepLabel(), dims.Size, kit.TipRight, 280,
					u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, AsleepTip(*ag, gtx.Now)).Layout)
			}
			return dims
		}
	}
	return d.dotW
}

func asleepZzColour() color.NRGBA {
	return theme.Mix(theme.TextFaint, theme.Bg, 0.35)
}

func AsleepTip(ag core.Agent, now time.Time) string {
	return "Asleep since " + ClockTime(ag.AsleepAt, now) + " to free memory. A key you type or a prompt sent to it wakes it."
}

func (d *agentLinesDraw) title(u *WindowView, gtx layout.Context) layout.Dimensions {
	a := &d.a
	ag, st := a.r.Agent, a.st
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(d.dot(u)),
		kit.Hspace(theme.Pad),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if a.rename && u.Renaming(uiview.RenamePane, ag.PaneID) {
				return u.RenameEditor(gtx, "rename:"+string(ag.PaneID))
			}
			font, colour := AgentTitleLook(d.shown)
			name := layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return uiview.DrawMarked(gtx, u.Label(font, theme.TextSize, colour, d.name), a.r.marks.title)
			})
			if a.wrapTitle != nil {
				name = layout.Rigid(a.wrapTitle(func(gtx layout.Context) layout.Dimensions {
					return uiview.DrawMarked(gtx, u.Label(font, theme.TextSize, colour, d.name), a.r.marks.title)
				}))
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				name,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					word := u.pickedAgentWord(ag.PaneID)
					if word == "" {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: theme.PadSmall}.Layout(gtx, kit.LabelledBox("agent-picked:"+string(ag.ID),
						u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextFaint, word).Layout))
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
				return u.RowResume(gtx, st, *ag)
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

func (d *agentLinesDraw) underLine(u *WindowView, gtx layout.Context) layout.Dimensions {
	return u.drawUnder(gtx, d.a.r.Agent, d.kind, d.under, d.a.said, &d.a.st.waitTip)
}

func (u *WindowView) agentRowView(gtx layout.Context, r agentRow, h agentRowHome) layout.Dimensions {
	ag, st := r.Agent, h.st
	paneName := u.AgentTitle(ag)
	space := ""
	if !u.State().Sidebar.AgentsGrouped {
		space = r.Space.Name
	}
	shares := u.State().Settings.UsagePrefs().Shares
	share := h.share
	lines := u.agentLinesFor(agentLinesOf{r: r, st: st, space: space, share: share, shareCol: h.shareCol, said: h.said, rename: true})
	under := lines.under
	height := theme.RowHeight
	if under != nil {
		height += agentUnderHeight
	}
	signs := lines.signs
	return st.Menu.LayoutLazy(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
		titleLine := func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.Pad, Right: theme.Pad}.Layout(gtx, lines.title)
		}
		row := func(gtx layout.Context) layout.Dimensions {
			return u.TreeRowFillAt(gtx, &st.Click, h.id, h.lead, h.multi, u.FocusArea() == h.area, height, func(gtx layout.Context) layout.Dimensions {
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
		dims := u.HoverArea(gtx, &st.Tip, row)
		if st.Tip.Showing(gtx.Now) && !st.partTip(gtx.Now) && u.Modal() == "" {
			u.TooltipBox(gtx, "tooltip:agent:"+string(ag.ID), dims.Size, kit.TipRight, 320, func(gtx layout.Context) layout.Dimensions {
				return u.AgentTooltip(gtx, *ag, paneName, r.Space.Name+" / "+r.branch)
			})
		}
		u.agentSignsTips(gtx, signs, dims.Size)
		return dims
	}, h.menu)
}

func AgentTitleLook(shown core.Status) (font.Font, color.NRGBA) {
	face, colour := theme.FontUI, theme.Text
	switch {
	case agentNeedsYou(shown):
		face = theme.FontUIBold
	case shown == core.Idle:
		colour = theme.TextDim
	}
	return face, colour
}

func AgentPlaceInk() color.NRGBA { return theme.TextFaint }

const AgentPlaceCut unit.Dp = 72

func (u *WindowView) placeWidth(gtx layout.Context, s string) int {
	at := PlaceFace{gtx.Metric.PxPerSp, theme.FontUI.Typeface}
	if at != u.PlaceAt || len(u.PlaceWidths) > 512 {
		u.PlaceAt, u.PlaceWidths = at, nil
	}
	if w, ok := u.PlaceWidths[s]; ok {
		return w
	}
	if u.PlaceWidths == nil {
		u.PlaceWidths = map[string]int{}
	}
	w := u.TextWidth(gtx, theme.FontUI, theme.TextSizeNote, s)
	u.PlaceWidths[s] = w
	return w
}

type PlaceFace struct {
	pxPerSp float32
	face    font.Typeface
}

func (u *WindowView) agentPlace(gtx layout.Context, r agentRow, space, id string) layout.Dimensions {
	none := layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
	room := gtx.Constraints.Max.X - gtx.Dp(3*theme.Pad)
	cut := gtx.Dp(AgentPlaceCut)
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
	ink := AgentPlaceInk()
	return layout.E.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 2 * theme.Pad, Right: theme.Pad}.Layout(gtx, kit.LabelledBox(id, func(gtx layout.Context) layout.Dimensions {
			branch := func(gtx layout.Context) layout.Dimensions {
				return uiview.DrawMarked(gtx, u.Label(theme.FontUI, theme.TextSizeNote, ink, r.branch), r.marks.branch)
			}
			if !showSpace {
				return branch(gtx)
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return uiview.DrawMarked(gtx, u.Label(theme.FontUI, theme.TextSizeNote, ink, space), r.marks.space)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !showBranch {
						return layout.Dimensions{}
					}
					return u.Label(theme.FontUI, theme.TextSizeNote, ink, " · ").Layout(gtx)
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

func (u *WindowView) agentAge(gtx layout.Context, st *RowState, ag core.Agent, shown core.Status, col unit.Dp) layout.Dimensions {
	gtx.Constraints.Min.X = gtx.Dp(col)
	if !showsAge(ag) {
		return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
	}
	colour, face := uiview.AgentAgeInk(shown), theme.FontUI
	if shown == core.Done || shown == core.Interrupted {
		face.Weight = font.Medium
	}
	age := max(gtx.Now.Sub(ag.OrderAt()), 0)
	text := st.agentIDsOf(ag.ID).ageWords(age)
	id := string(ag.ID)
	dims := u.HoverArea(gtx, &st.ageTip, u.Area(st.agentIDsOf(ag.ID).age, func(gtx layout.Context) layout.Dimensions {
		label := u.Label(face, theme.TextSizeNote, colour, text).Layout
		if shown != core.Working {
			return layout.E.Layout(gtx, label)
		}
		return layout.E.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				kit.Hspace(6),
				layout.Rigid(kit.LabelledBox(st.agentIDsOf(ag.ID).running, func(gtx layout.Context) layout.Dimensions {
					return u.runningDial(gtx, age, theme.TextFaint)
				})),
				kit.Hspace(3),
				layout.Rigid(label),
			)
		})
	}))
	if st.ageTip.Showing(gtx.Now) && u.Modal() == "" {
		u.TooltipBox(gtx, "tooltip:agent-age:"+id, dims.Size, kit.TipRight, 280, u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, AgeTip(ag, gtx.Now)).Layout)
	}
	return dims
}

func (u *WindowView) TabOf(ag *core.Agent) (core.Tab, bool) {
	for _, sp := range u.State().Spaces {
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

func (u *WindowView) agentWaitLine(gtx layout.Context, ag *core.Agent, w core.Waiting, tip *kit.Tooltip) layout.Dimensions {
	return layout.Inset{Left: theme.Pad + theme.Dot + theme.Pad, Right: theme.Pad}.Layout(gtx, kit.LabelledBox("agent-waits:"+string(ag.ID)+":"+w.Kind.String(), func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Point{}
		word := layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSizeNote, theme.StatusColor(core.Blocked), WaitingWord(w)).Layout)
		mark := layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !w.Wider {
				return layout.Dimensions{}
			}
			return signCaution(u, gtx, "agent-waits:"+string(ag.ID))
		})
		if w.Detail == "" {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, word,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !w.Wider {
						return layout.Dimensions{}
					}
					return layout.Spacer{Width: 4}.Layout(gtx)
				}), mark)
		}
		detail := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, w.Detail)
		detail.MaxLines = 1
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			word,
			layout.Rigid(layout.Spacer{Width: 4}.Layout),
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "·").Layout),
			layout.Rigid(layout.Spacer{Width: 4}.Layout),
			mark,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				if tip == nil || u.TextWidth(gtx, theme.FontUI, theme.TextSizeNote, w.Detail) <= gtx.Constraints.Max.X {
					return detail.Layout(gtx)
				}
				dims := u.HoverArea(gtx, tip, detail.Layout)
				if tip.Showing(gtx.Now) {
					u.TooltipBox(gtx, "tooltip:agent-waits:"+string(ag.ID)+":"+w.Kind.String(), dims.Size, kit.TipAbove, 320,
						u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, WaitingWord(w)+" · "+w.Detail).Layout)
				}
				return dims
			}),
		)
	}))
}

func signCaution(u *WindowView, gtx layout.Context, id string) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			dims := u.Caution(gtx, id, kit.CautionSizeSmall)
			dims.Baseline = gtx.Dp(1)
			return dims
		}),
		layout.Rigid(layout.Spacer{Width: 4}.Layout),
	)
}

type agentSaid struct{ verdict, line string }

func verdictWords(verdict string) (string, kit.Colour, font.Font) {
	word := core.VerdictWord(verdict)
	switch verdict {
	case localcmd.VerdictAsks, localcmd.VerdictFailed:
		return word, theme.StatusColor(core.Blocked), theme.FontUIBold
	case localcmd.VerdictPartial:
		return word, theme.StatusColor(core.Working), theme.FontUI
	case localcmd.VerdictDone:
		return word, theme.StatusColor(core.Done), theme.FontUI
	}
	return "", theme.TextDim, theme.FontUI
}

func (u *WindowView) agentSaidLine(gtx layout.Context, ag *core.Agent, said agentSaid) layout.Dimensions {
	return layout.Inset{Left: theme.Pad + theme.Dot + theme.Pad, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Point{}
		line := func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, said.line)
			l.MaxLines = 1
			return kit.LabelledBox("agent-said:"+string(ag.ID), l.Layout)(gtx)
		}
		word, ink, face := verdictWords(said.verdict)
		if word == "" {
			return line(gtx)
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(kit.LabelledBox("agent-verdict:"+string(ag.ID)+":"+said.verdict, u.Label(face, theme.TextSizeNote, ink, word).Layout)),
			layout.Rigid(layout.Spacer{Width: 4}.Layout),
			layout.Flexed(1, line),
		)
	})
}

func (v *AgentsView) saidOf(_ *WindowView, ag *core.Agent) agentSaid {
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

func (l *agentSaidLines) stale(u *WindowView) bool {
	n := 0
	for i := range u.State().Agents {
		ag := &u.State().Agents[i]
		said := freshSaid(u.State(), ag)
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

func (l *agentSaidLines) take(u *WindowView) {
	l.hidden = u.State().Sidebar.AgentsHideSaid
	if !l.stale(u) {
		return
	}
	said := map[core.ID]agentSaid{}
	for i := range u.State().Agents {
		if s := freshSaid(u.State(), &u.State().Agents[i]); s.line != "" {
			said[u.State().Agents[i].ID] = s
		}
	}
	l.by = said
}

func (u *WindowView) agentAccountLine(ag *core.Agent) (string, kit.Colour) {
	if restarts, name := u.accountLineOf(ag); restarts && name != "" {
		return "restarts on " + name + " when its turn ends", theme.Accent
	}
	return "", theme.TextDim
}

func (u *WindowView) hasAccountLine(ag *core.Agent) bool {
	restarts, name := u.accountLineOf(ag)
	return restarts && name != ""
}

func (u *WindowView) agentLimitAccount(ag *core.Agent) string {
	if restarts, name := u.accountLineOf(ag); !restarts {
		return name
	}
	return ""
}

func (u *WindowView) accountLineOf(ag *core.Agent) (restarts bool, name string) {
	if len(u.State().Settings.Accounts) == 0 && len(u.State().AccountUsage) == 0 {
		return false, ""
	}
	_, _, pane, ok := u.State().Pane(ag.PaneID)
	if !ok {
		return false, ""
	}
	if next, ok := u.State().Account(pane.AccountNext); ok {
		return true, next.Name
	}
	if ag.Status != core.Working && u.State().AnyAccountAtLimit(u.Now()) && u.AtLimit(ag.PaneID) {
		if acc, ok := u.State().PaneAccount(ag.PaneID); ok {
			return false, acc.Name
		}
	}
	return false, ""
}

func (u *WindowView) agentPreparingLine(gtx layout.Context, ag *core.Agent, text string) layout.Dimensions {
	return layout.Inset{Left: theme.Pad + theme.Dot + theme.Pad, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Point{}
		l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, text)
		l.MaxLines = 1
		return kit.LabelledBox("agent-preparing:"+string(ag.ID), l.Layout)(gtx)
	})
}

func (u *WindowView) agentLineIn(gtx layout.Context, ag *core.Agent, text string, ink kit.Colour) layout.Dimensions {
	return layout.Inset{Left: theme.Pad + theme.Dot + theme.Pad, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Point{}
		l := u.Label(theme.FontUI, theme.TextSizeNote, ink, text)
		l.MaxLines = 1
		return kit.LabelledBox("agent-account:"+string(ag.ID), l.Layout)(gtx)
	})
}

func (v *SpacesView) layoutComingRow(u *WindowView, gtx layout.Context, r uiview.TreeRow) layout.Dimensions {
	if int(r.N) >= len(u.State().Notices) || !ComingOf(&u.State().Notices[r.N], r.Space) {
		return layout.Dimensions{}
	}
	n := u.State().Notices[r.N]
	st := u.Row(n.ID)
	name := r.Space.Name + "/" + n.Branch
	gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, gtx.Dp(theme.RowHeight)))
	return u.Area("worktree-creating:"+name, func(gtx layout.Context) layout.Dimensions {
		return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return v.comingRow(u, gtx, st, n, name)
		})
	})(gtx)
}

func (v *SpacesView) comingRow(u *WindowView, gtx layout.Context, st *RowState, n core.Notice, name string) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		kit.Hspace(theme.PadSmall+theme.Indent),
		kit.Hspace(theme.IconChevron),
		kit.Hspace(theme.PadSmall),
		layout.Rigid(u.DotWidget(core.Idle, true)),
		kit.Hspace(theme.Pad),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			branch := u.Label(theme.FontUI, theme.TextSize, theme.TextDim, n.Branch)
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Flexed(1, branch.Layout),
				kit.Hspace(theme.PadSmall),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "creating").Layout),
				kit.Hspace(theme.PadSmall),
			)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			dims := u.HoverArea(gtx, &st.pushTip, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Right: theme.PadSmall}.Layout(gtx, kit.LabelledBox("create-spinner:"+name, u.Loader(theme.StatusColor(core.Working), uiview.LoaderSmall)))
			})
			if st.pushTip.Showing(gtx.Now) && u.Modal() == "" {
				u.TooltipBox(gtx, "tooltip:create:"+name, dims.Size, kit.TipRight, 360, u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, PushLine(n, gtx.Now)).Layout)
			}
			return dims
		}),
		kit.Hspace(theme.Pad),
	)
}

func (v *SpacesView) layoutScratchRow(u *WindowView, gtx layout.Context, r uiview.TreeRow) layout.Dimensions {
	if r.ScratchHead {
		st := u.Row("scratches")
		if st.Click.Clicked(gtx) {
			u.ToggleScratches()
		}
		return u.ClickRowInAt(gtx, &st.Click, "scratches", false, u.FocusArea() == uiview.AreaSpaces, theme.RowHeight, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.Pad, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				ic := u.Icons().Collapsed
				if u.ScratchesOpen() {
					ic = u.Icons().Expanded
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return kit.SmallIconColour(gtx, ic, theme.IconChevron, theme.TextFaint)
					}),
					kit.Hspace(theme.PadSmall),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return kit.SmallIconColour(gtx, u.Icons().Edit, theme.IconInline, theme.TextDim)
					}),
					kit.Hspace(theme.PadSmall+2),
					layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSize, theme.TextDim, "Scratches").Layout),
				)
			})
		})
	}
	p := r.Scratch
	st := u.Row(core.ID("scratch:" + p))
	wt, hasWT := u.State().ActiveWorktree()
	for {
		_, ok := st.Click.Update(gtx)
		if !ok {
			break
		}
		if !hasWT {
			continue
		}
		u.SpacesSelFile = "scratch:" + p
		u.Sink().Push(core.OpenFile{WorktreeID: wt.ID, Path: p, Scratch: true, Pin: true})
		if u.ClickCount(gtx, "scratch:"+p) >= 2 {
			u.SetFocusArea(uiview.AreaPane)
			u.SetRefocus()
		} else {
			u.FocusToolWindow(gtx, uiview.TwSpaces)
		}
	}
	selected := u.SpacesSelFile == "scratch:"+p
	open := false
	if hasWT {
		for _, t := range u.State().EditorTabs(wt.ID) {
			if t.Active().Path == p {
				open = true
			}
		}
	}
	return u.ClickRowInAt(gtx, &st.Click, "scratch:"+path.Base(p), selected, u.FocusArea() == uiview.AreaSpaces, theme.RowHeight, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: theme.Pad + theme.Indent, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.FileIcon("scratch:"+path.Base(p), p, theme.IconInline)),
				kit.Hspace(theme.PadSmall+2),
				layout.Flexed(1, u.Label(theme.FontUI, theme.TextSize, theme.Text, path.Base(p)).Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !open {
						return layout.Dimensions{}
					}
					return u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "open").Layout(gtx)
				}),
			)
		})
	})
}

func (v *AgentsView) interruptedLine(u *WindowView, gtx layout.Context) layout.Dimensions {
	total, left := 0, 0
	for _, ag := range u.State().Agents {
		if ag.Status == core.Interrupted {
			total++
			if !ag.Resuming {
				left++
			}
		}
	}
	if left > 0 && v.resumeAll.Clicked(gtx) {
		u.Sink().Push(core.ResumeInterrupted{})
	}
	if left > 0 && v.markAllIdle.Clicked(gtx) {
		u.Sink().Push(core.DismissInterrupted{})
	}
	count := u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.Text, kit.Plural(total, "agent", "agents")+" interrupted by the restart")
	count.MaxLines = 1
	dot := layout.Rigid(u.DotWidget(core.Interrupted, false))
	actions := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if left == 0 {
				return u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "resuming…").Layout(gtx)
			}
			dims := u.HoverArea(gtx, &v.resumeAllTip, func(gtx layout.Context) layout.Dimensions {
				return u.SmallButton(gtx, &v.resumeAll, "agents:resume-all", "Resume All", true)
			})
			if v.resumeAllTip.Showing(gtx.Now) && u.Modal() == "" {
				u.TooltipBox(gtx, "tooltip:agents-resume-all", dims.Size, kit.TipBelow, 280, u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, u.ResumeTip()+" of each").Layout)
			}
			return dims
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if left == 0 {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.Tipped(gtx, "tooltip:agents-mark-all-idle", "Leaves them at their prompt, their turn unfinished", func(gtx layout.Context) layout.Dimensions {
					return u.SmallButton(gtx, &v.markAllIdle, "agents:mark-all-idle", "Mark All as Idle", false)
				})
			})
		}),
	}
	bar := func(children ...layout.FlexChild) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			return kit.Hbar(gtx, theme.RowHeight+4, theme.SurfaceRaised, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: theme.Pad, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
				})
			})
		}
	}
	return u.Area("agents:interrupted", func(gtx layout.Context) layout.Dimensions {
		if gtx.Constraints.Max.X >= gtx.Dp(interruptedLineWide) {
			return bar(append([]layout.FlexChild{dot, kit.Hspace(theme.Pad), layout.Flexed(1, count.Layout)}, actions...)...)(gtx)
		}
		under := append([]layout.FlexChild{kit.Hspace(theme.Dot + theme.Pad)}, actions...)
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(bar(dot, kit.Hspace(theme.Pad), layout.Flexed(1, count.Layout))),
			layout.Rigid(bar(under...)),
		)
	})(gtx)
}

type RowState struct {
	Asked                        uint64
	lines                        agentLinesDraw
	Click                        widget.Clickable
	Extra                        widget.Clickable
	files                        widget.Clickable
	prSuggest                    widget.Clickable
	prOpen                       widget.Clickable
	pushTip                      kit.Tooltip
	Menu                         menus.Menu
	Middle, MiddleDown           bool
	MiddleSize                   image.Point
	Tip                          kit.Tooltip
	ageTip                       kit.Tooltip
	asleepTip                    kit.Tooltip
	waitTip                      kit.Tooltip
	shellsTip, subsTip, shareTip kit.Tooltip
	cpuMark                      cpu.CpuMarkState
	Resume                       widget.Clickable
	ResumeTip                    kit.Tooltip
	fresh                        FreshLinks
	dirty                        DirtyLinks
	agentMenu                    func() []menus.MenuItem
	agentMenuOf                  core.ID
	ids                          agentRowIDs
}

type agentRowIDs struct {
	of                                      core.ID
	age, running, subs, shells, outbox, cpu string
	share, limit, row, place                string
	ageText                                 string
	ageOf                                   time.Duration
	dot                                     string
	dotOf                                   core.Status
	dotSet                                  bool
	asleep                                  string
}

func (x *agentRowIDs) asleepLabel() string {
	if x.asleep == "" {
		x.asleep = "agent-asleep:" + string(x.of)
	}
	return x.asleep
}

func (x *agentRowIDs) dotLabel(s core.Status) string {
	if !x.dotSet || x.dotOf != s {
		x.dot, x.dotOf, x.dotSet = "agent-dot:"+string(x.of)+":"+s.String(), s, true
	}
	return x.dot
}

func (x *agentRowIDs) ageWords(d time.Duration) string {
	unit := ageUnit(d)
	if at := d / unit * unit; x.ageText == "" || at != x.ageOf {
		x.ageText, x.ageOf = AgeLabel(d), at
	}
	return x.ageText
}

func (st *RowState) agentIDsOf(id core.ID) *agentRowIDs {
	if x := &st.ids; x.of != id || x.age == "" {
		a := string(id)
		*x = agentRowIDs{of: id, age: "agent-age:" + a, running: "agent-running:" + a, subs: "agent-subagents:" + a,
			shells: "agent-shells:" + a, outbox: "agent-outbox:" + a, cpu: "cpu:agent:" + a, share: "usage:agent-share:" + a,
			limit: "usage:agent-limit:" + a,
			row:   "agent:" + a, place: "agent-place:" + a}
	}
	return &st.ids
}

func (st *RowState) partTip(now time.Time) bool {
	for _, t := range []*kit.Tooltip{&st.ageTip, &st.asleepTip, &st.subsTip, &st.shellsTip, &st.shareTip, &st.ResumeTip, &st.pushTip, &st.cpuMark.Tip} {
		if t.Showing(now) {
			return true
		}
	}
	return false
}

func (u *WindowView) mergeWaitWords(gtx layout.Context, w core.MergeRemoval, name material.LabelStyle, marks []int) (string, int) {
	natural := func(draw layout.Widget) int {
		measure := gtx
		measure.Constraints = layout.Constraints{Max: image.Pt(1<<20, gtx.Constraints.Max.Y)}
		m := op.Record(gtx.Ops)
		d := draw(measure)
		m.Stop()
		return d.Size.X
	}
	width := func(words string) int {
		return natural(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, words).Layout) + gtx.Dp(theme.PadSmall)
	}
	long := "goes when " + w.WaitWords()
	nameW := natural(func(gtx layout.Context) layout.Dimensions { return uiview.DrawMarked(gtx, name, marks) })
	if lw := width(long); nameW+lw <= gtx.Constraints.Max.X {
		return long, lw
	}
	short := "after its PR"
	if w.PR > 0 {
		short = "after #" + strconv.Itoa(w.PR)
	}
	return short, width(short)
}
