package windowview

import (
	"fmt"
	"image"
	"image/color"
	"path"
	"strconv"
	"strings"
	"time"

	"gioui.org/f32"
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
	List                           widget.List
	newSpace                       kit.ActionClick
	expandAll, collapseAll, locate kit.ActionClick
	newSpaceRow                    kit.ActionClick
	emptyMenu                      menus.Menu
	filter                         spacesFilterView
	rowsLen                        int
	followed                       listFollow
	kinds                          core.WorktreeKinds
	nestWt                         []*core.Worktree
	nestDepth                      []int8
	undo                           spacesUndo
	drag                           spacesDrag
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
			if line, _ := u.FetchFailed(sp); line != "" {
				rows = append(rows, uiview.TreeRow{Space: sp, Index: idx, Said: true})
			}
			continue
		}
		hiddenShown := u.HiddenOpen[sp.ID] || filtering
		kept := make([]*core.Worktree, 0, len(sp.Worktrees))
		var took [2][]*core.Worktree
		var tookN [2]int
		matched, hiddenDirty := 0, 0
		var spaceMarks []int
		fetchSaid := false
		for i := range sp.Worktrees {
			wt := &sp.Worktrees[i]
			fr, known := u.FreshnessOf(wt.ID)
			kind := v.kinds.Kind(wt.ID, known && fr.State() == core.FreshMerged)
			fetchSaid = fetchSaid || known && fr.FetchLine != ""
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
		if fetchSaid {
			rows = append(rows, uiview.TreeRow{Space: sp, Index: idx, Said: true})
		}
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
			if line, _ := u.CountFailed(wt.ID); line != "" || wt.MadeFor != nil {
				rows = append(rows, uiview.TreeRow{Space: sp, Index: idx, Worktree: wt, Depth: depth, Said: true})
			}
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
				if line, _ := u.CountFailed(wt.ID); line != "" || wt.MadeFor != nil {
					rows = append(rows, uiview.TreeRow{Space: sp, Index: idx, Worktree: wt, InGroup: true, Said: true})
				}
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
				u.ShareClick(keymap.NewSpace)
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
			fileHost := u.SpacesFileHost(false, 0).Key
			u.FileDragEvents(gtx, fileHost, uiview.TreeGeo{
				RowAt:  func(y int) (uiview.TreeRow, bool) { return v.rowAt(rows, y) },
				InList: func(p f32.Point) bool { return !v.outside(p) },
				Scroll: func(dy int) { v.List.Position.Offset += dy },
				ListH:  v.drag.listTop + v.drag.listH,
			})
			area := clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops)
			event.Op(gtx.Ops, &v.drag.tag)
			u.FileDragArea(gtx, fileHost)
			defer area.Pop()
			defer u.LayoutFileDragChip(gtx, fileHost)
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
						return u.QuietLink(gtx, u.For(&v.newSpaceRow, keymap.NewSpace), "spaces:new-space-row", "+ New Space…")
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
									return u.QuietLink(gtx, u.For(&v.newSpaceRow, keymap.NewSpace), "spaces:new-space-row", "+ New Space…")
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
	if r.Said {
		return v.layoutSaidRow(u, gtx, r)
	}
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

func (v *SpacesView) layoutSaidRow(u *WindowView, gtx layout.Context, r uiview.TreeRow) layout.Dimensions {
	left := treeNameLeft
	var id, line, whole, tail string
	ink := theme.Danger
	if wt := r.Worktree; wt == nil {
		id = "fetch-failed:" + r.Space.Name
		line, whole = u.FetchFailed(r.Space)
		whole += "\nThe counts are from the last fetch that worked."
	} else {
		id = "count-failed:" + r.Space.Name + "/" + wt.Branch
		line, whole = u.CountFailed(wt.ID)
		if line == "" {
			id = "made-for:" + r.Space.Name + "/" + wt.Branch
			line = u.State().MadeForWords(*wt)
			whole, ink = line, theme.TextDim
			if i := strings.LastIndex(line, " from "); i > 0 {
				line, tail = line[:i], line[i:]
			}
		}
		left += treeShift(r)
	}
	gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, gtx.Dp(theme.RowHeight)))
	return layout.Inset{Left: left, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		tip := u.Tip(id)
		dims := u.HoverArea(gtx, tip, u.Area(id, func(gtx layout.Context) layout.Dimensions {
			size := gtx.Constraints.Max
			gtx.Constraints.Min = image.Point{}
			if tail == "" {
				u.Label(theme.FontUI, theme.TextSizeNote, ink, line).Layout(gtx)
				return layout.Dimensions{Size: size}
			}
			defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
			semantic.LabelOp(whole).Add(gtx.Ops)
			m := op.Record(gtx.Ops)
			td := u.Label(theme.FontUI, theme.TextSizeNote, ink, tail).Layout(gtx)
			drawTail := m.Stop()
			lgtx := gtx
			lgtx.Constraints.Max.X = max(0, size.X-td.Size.X)
			lead := u.Label(theme.FontUI, theme.TextSizeNote, ink, line)
			lead.MaxLines = 1
			ld := lead.Layout(lgtx)
			st := op.Offset(image.Pt(ld.Size.X, 0)).Push(gtx.Ops)
			drawTail.Add(gtx.Ops)
			st.Pop()
			return layout.Dimensions{Size: size}
		}))
		if tip.Showing(gtx.Now) && u.Modal() == "" {
			l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, whole)
			l.MaxLines = 8
			u.TooltipBox(gtx, "tooltip:"+id, dims.Size, kit.TipRight, 360, l.Layout)
		}
		return dims
	})
}

func (v *SpacesView) layoutSpaceRow(u *WindowView, gtx layout.Context, r uiview.TreeRow) layout.Dimensions {
	sp, idx := *r.Space, r.Index
	st := u.Row(sp.ID)
	toggled := st.Extra.Clicked(gtx)
	clicked := st.Click.Clicked(gtx)
	_, pressed := u.PressedNow(gtx, &st.Click)
	if pressed && u.OnRowMark(gtx, &st.fileMark.Tip) {
		pressed, clicked = false, false
	}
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
		if pressed && u.PressCount(gtx, "space:"+string(sp.ID))%2 == 0 {
			u.Sink().Push(core.ToggleSpaceCollapsed{ID: sp.ID})
			u.FocusToolWindow(gtx, uiview.TwSpaces)
			break
		}
		if sp.ID != u.State().ActiveSpaceID {
			for i, s := range u.State().Spaces {
				if s.ID == sp.ID && i < len(keymap.SelectSpaceActions) {
					u.CountByHand(keymap.SelectSpaceActions[i])
				}
			}
		}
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
	u.RowFold(&st.Extra)
	var refresh kit.Load
	if u.CommandBusy(core.RefreshWorktrees{SpaceID: sp.ID}) {
		refresh = kit.Load{What: "git is listing the worktrees of " + sp.Name, Op: "space/refresh", Since: u.CommandSince(core.RefreshWorktrees{SpaceID: sp.ID})}
	}
	return u.UnderLoad(gtx, "refresh-wait:"+sp.Name, refresh, layout.Inset{Left: theme.Pad, Right: theme.Pad, Bottom: 4}, func(gtx layout.Context) layout.Dimensions {
		return st.Menu.LayoutLazy(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
			dims := u.ClickRowInAt(gtx, &st.Click, "space:"+sp.Name, selected, u.FocusArea() == uiview.AreaSpaces, theme.RowHeight, func(gtx layout.Context) layout.Dimensions {
				semantic.SelectedOp(selected).Add(gtx.Ops)
				return layout.Inset{Left: treeDotLeft, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(u.pulsedDot(status, len(sp.Worktrees) == 0, uiview.PulseOf{Space: sp.ID})),
						kit.Hspace(treeTileLeft-treeDotLeft-theme.Dot),
						layout.Rigid(kit.LabelledBox("space-tile:"+sp.Name, func(gtx layout.Context) layout.Dimensions { return u.SpaceTile(gtx, sp.Name) })),
						kit.Hspace(spaceTileGap),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							if u.Renaming(uiview.RenameSpace, sp.ID) {
								return u.RenameEditor(gtx, "rename:"+string(sp.ID))
							}
							name := u.Label(theme.FontUIBold, theme.TextSize, kit.RowWords(gtx), sp.Name)
							fileMark := u.spaceFileMark(st, sp)
							if !filtering && fileMark != nil {
								mark := gtx.Dp(kit.FileMarkSize)*9/8 + gtx.Dp(5)
								return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										gtx.Constraints.Max.X = max(gtx.Constraints.Max.X-mark, 0)
										name.MaxLines = 1
										return name.Layout(gtx)
									}),
									kit.Hspace(5),
									layout.Rigid(fileMark),
								)
							}
							if !filtering {
								return name.Layout(gtx)
							}
							name.MaxLines = 1
							of := uiview.FilterCount(int(r.N), int(r.Of), "worktrees")
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
								layout.Rigid(uiview.MarkedLabel(name, r.Marks)),
								kit.Hspace(theme.Pad),
								layout.Rigid(kit.LabelledBox("space-matches:"+sp.Name+":"+CountID(of), u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, of).Layout)),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if fileMark == nil {
										return layout.Dimensions{}
									}
									return layout.Inset{Left: 5}.Layout(gtx, fileMark)
								}),
							)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if !u.CommandBusy(core.RefreshWorktrees{SpaceID: sp.ID}) {
								return layout.Dimensions{}
							}
							return layout.Inset{Left: theme.PadSmall}.Layout(gtx, kit.LabelledBox("refresh-spinner:"+sp.Name, u.Loader(theme.StatusColor(core.Working), uiview.LoaderSmall)))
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
							roll := u.SpaceRollupOf(sp)
							if !roll.Shown() {
								return layout.Dimensions{}
							}
							return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return u.TextTip(gtx, "fresh:rollup:"+sp.Name, roll.Sentence, u.Area("fresh:rollup:"+sp.Name, func(gtx layout.Context) layout.Dimensions {
									return u.SpaceRollupMarks(gtx, sp.Name, roll)
								}))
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
						kit.Hspace(theme.PadSmall),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.RingedFold(gtx, &st.Extra, kit.Labelled("space-toggle:"+sp.Name, func(gtx layout.Context) layout.Dimensions {
								ink := theme.TextDim
								if st.Extra.Hovered() {
									ink = kit.InkOver(ink)
								}
								return kit.SmallIconColour(gtx, chevron, theme.IconChevron, ink)
							}))
						}),
					)
				})
			})
			u.SpaceCPUTip(gtx, &st.cpuMark, r.Space, dims.Size)
			return dims
		}, func() []menus.MenuItem {
			return append(append(u.SpaceMenu(sp, idx), menus.Separator()), AllSpacesFoldItems(u)...)
		})
	})
}

func AllSpacesFoldItems(u *WindowView) []menus.MenuItem {
	anyOpen, anyFolded := false, false
	spaces := u.State().Spaces
	for i := range spaces {
		if spaces[i].Collapsed {
			anyFolded = true
		} else {
			anyOpen = true
		}
	}
	foldedWhy, openWhy, none := "", "", ""
	switch {
	case len(spaces) == 0:
		none = uiview.NoSpaceWhy
	case !anyOpen:
		foldedWhy = "Every space is folded already"
	case !anyFolded:
		openWhy = "Every space is open already"
	}
	return []menus.MenuItem{
		{Id: "spaces-fold-all", Label: "Collapse All Spaces", Hint: u.Hint(keymap.CollapseAll), Of: keymap.CollapseAll, Disabled: !anyOpen, Line: none, Why: foldedWhy, Action: func() {
			u.Sink().Push(core.SetSpacesCollapsed{Collapsed: true})
		}},
		{Id: "spaces-open-all", Label: "Expand All Spaces", Hint: u.Hint(keymap.ExpandAll), Of: keymap.ExpandAll, Disabled: !anyFolded, Line: none, Why: openWhy, Action: func() {
			u.Sink().Push(core.SetSpacesCollapsed{Collapsed: false})
		}},
	}
}

func worktreeRemEnvMark(u *WindowView, gtx layout.Context, r uiview.TreeRow) layout.Dimensions {
	wt := r.Worktree
	h, ok := u.State().RemEnv(wt.RemEnv)
	if !ok {
		return layout.Dimensions{}
	}
	name := r.Space.Name + "/" + wt.DisplayName()
	words, ink, label := core.OnRemEnvWords(h), theme.TextDim, "worktree-on-remenv:"+name
	f, notReached := u.State().RowNotReached(*wt)
	switch busy := u.RemEnvOverloaded(h); {
	case notReached:
		words, ink, label = core.ReachRowHover(h.Name, f, u.Now()), theme.Danger, label+":not-reached"
	case u.RemEnvRowFailed(*wt) != "":
		words, ink, label = u.RemEnvRowFailed(*wt), theme.Danger, label+":failed"
		notReached = true
	case busy != "":
		words, ink, label = words+"\n"+busy, theme.Caution, label+":busy"
	}
	return layout.Inset{Right: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.Tipped(gtx, "tooltip:worktree-on-remenv:"+name, words, kit.LabelledBox(label, func(gtx layout.Context) layout.Dimensions {
			if notReached {
				return kit.StruckIconColour(gtx, u.Icons().Server, theme.IconInline, ink)
			}
			return kit.SmallIconColour(gtx, u.Icons().Server, theme.IconInline, ink)
		}))
	})
}

func remEnvMainNoted(u *WindowView, gtx layout.Context, r uiview.TreeRow, name material.LabelStyle, note string) layout.Dimensions {
	id := r.Space.Name + "/" + r.Worktree.DisplayName()
	name.MaxLines = 1
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = 0
			return uiview.DrawMarked(gtx, name, r.Marks)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.PadSmall, Right: theme.PadSmall}.Layout(gtx, kit.LabelledBox("remenv-main-mark:"+id, func(gtx layout.Context) layout.Dimensions {
				return kit.SmallIconColour(gtx, u.Icons().Compare, theme.IconInline, theme.Caution)
			}))
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, note)
			l.MaxLines = 1
			return kit.LabelledBox("remenv-main-note:"+id, l.Layout)(gtx)
		}),
	)
}

func worktreeMarksWords(u *WindowView, r uiview.TreeRow, now time.Time) []kit.TipLine {
	wt := r.Worktree
	var lines []kit.TipLine
	if h, ok := u.State().RemEnv(wt.RemEnv); ok {
		if f, down := u.State().RowNotReached(*wt); down {
			lines = append(lines, kit.TipLine{Text: core.ReachRowHover(h.Name, f, now), C: theme.Text, Wrap: true})
		} else {
			lines = append(lines, kit.TipLine{Text: core.OnRemEnvWords(h), C: theme.Text})
			if busy := u.RemEnvOverloaded(h); busy != "" {
				lines = append(lines, kit.TipLine{Text: busy, C: theme.Caution})
			}
		}
	}
	if op, running := u.State().RunningPush(wt.ID); running {
		lines = append(lines, kit.TipLine{Text: PushLine(op, now), C: theme.Text})
	}
	if whole := u.State().StayedRowHover(wt.ID); whole != "" {
		lines = append(lines, kit.TipLine{Text: whole, C: theme.Text, Wrap: true})
	}
	return lines
}

func (v *SpacesView) layoutWorktreeRow(u *WindowView, gtx layout.Context, r uiview.TreeRow) layout.Dimensions {
	wt := r.Worktree
	st := u.Row(wt.ID)
	_, clicked := st.Click.Update(gtx)
	mods, pressed := u.PressedNow(gtx, &st.Click)
	if pressed && u.OnRowMark(gtx, &st.dirtyMark.Tip, &st.freshMark.Tip, &st.pr.Tip, &st.pr.WantTip) {
		pressed, clicked = false, false
	}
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
		case pressed && u.PressCount(gtx, "worktree:"+string(wt.ID))%2 == 0:
			u.ToggleFiles(wt.ID)
			u.SpacesSelWorktree = true
			u.SpacesSelFile = ""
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
	indent := treeChildDotLeft + treeShift(r)
	if _, ok := u.State().RemEnv(wt.RemEnv); ok {
		indent -= theme.IconInline + theme.PadSmall
	}
	from := ""
	if r.Depth > 0 {
		from = u.NestedFrom(r.Space, wt)
	}
	shares := u.State().Settings.UsagePrefs().Shares
	share := u.State().WeeklyShare(core.UsageByWorktree, wt.ID, u.Now()).Percent
	u.RowFold(&st.files)
	cursor := selected && !u.SpacesSel.Active(uiview.SpacesSelOwner) && u.FocusArea() == uiview.AreaSpaces
	if c, name := u.PrBadgeButton(wt, &st.pr, cursor); c != nil {
		u.ListRowButton(SpacesList, c, name, cursor)
	}
	st.Menu.Width = worktreeMenuWidth
	return st.Menu.LayoutLazy(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
		plainRow := func(gtx layout.Context) layout.Dimensions {
			return u.TreeRowFillAt(gtx, &st.Click, id, selected, multi, u.FocusArea() == uiview.AreaSpaces, theme.RowHeight, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: indent, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return worktreeRemEnvMark(u, gtx, r) }),
						layout.Rigid(kit.LabelledBox("worktree-dot:"+r.Space.Name+"/"+wt.DisplayName(), u.pulsedDot(status, !hasAgents, uiview.PulseOf{Worktree: wt.ID}))),
						kit.Hspace(treeChildNameGap),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							if u.Renaming(uiview.RenameWorktree, wt.ID) {
								return u.RenameEditor(gtx, "rename:"+string(wt.ID))
							}
							if r.Space.NoGit {
								return kit.LabelledBox("no-git:"+r.Space.Name, u.Label(nameFont, theme.TextSize, theme.TextDim, noGitBranch).Layout)(gtx)
							}
							name := u.Label(nameFont, theme.TextSize, kit.RowInk(gtx, nameColour), wt.DisplayName())
							if !wt.Removing && !wt.Gone {
								if len(r.Marks) > 0 {
									name.MaxLines = 1
									if r.InGroup {
										name.Color = theme.TextDim
									}
								}
								stayed := u.State().StayedRowWords(wt.ID)
								if d, mainsRow, ok := u.State().RemEnvMainRow(wt.ID); ok && from == "" && wt.RemoveOnMerge == nil && stayed == "" {
									return remEnvMainNoted(u, gtx, r, name, core.RemEnvMainNote(d, u.State().MachineName(wt.RemEnv), mainsRow))
								}
								if from == "" && wt.RemoveOnMerge == nil && stayed == "" {
									return uiview.DrawMarked(gtx, name, r.Marks)
								}
								name.MaxLines = 1
								goes, goesW, wordsID := "", 0, "merge-wait-words:"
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
										if stayed == "" {
											return layout.Dimensions{}
										}
										gtx.Constraints.Min.X = 0
										gtx.Constraints.Max.X = max(gtx.Constraints.Max.X-goesW, 0)
										return u.stayedNote(&st.stayedTip, "worktree-stayed:"+r.Space.Name+"/"+wt.DisplayName(), stayed, u.State().StayedRowHover(wt.ID))(gtx)
									}),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										if goes == "" {
											return layout.Dimensions{}
										}
										l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, goes)
										l.MaxLines = 1
										return layout.Inset{Left: theme.PadSmall}.Layout(gtx, kit.LabelledBox(wordsID+r.Space.Name+"/"+wt.DisplayName(), l.Layout))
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
								u.TooltipBox(gtx, "tooltip:"+kind+":"+name, dims.Size, kit.TipRight, 360, u.Label(theme.Digits(theme.FontUI), theme.TextSizeSmall, theme.Text, PushLine(op, gtx.Now)).Layout)
							}
							return dims
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.WorktreeCPUMark(gtx, &st.cpuMark, r.Space.Name, wt)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.BatchChip(gtx, r.Space.Name, *wt)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.Arriving(gtx, LateKey{latePR, wt.ID}, func(gtx layout.Context) layout.Dimensions {
								return u.PrBadge(gtx, r.Space.Name, *wt, &st.pr)
							})
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.Arriving(gtx, LateKey{LateDirty, wt.ID}, func(gtx layout.Context) layout.Dimensions {
								d, ok := u.DirtyCardShown(wt.ID)
								return u.pinnedMark(gtx, &st.dirtyMark, "dirty:"+r.Space.Name+"/"+wt.Branch, ok && d.Err == "", func(gtx layout.Context) layout.Dimensions {
									return u.DirtyBadge(gtx, r.Space.Name, *wt)
								})
							})
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.Arriving(gtx, LateKey{lateFresh, wt.ID}, func(gtx layout.Context) layout.Dimensions {
								_, ok := u.FreshnessOf(wt.ID)
								return u.pinnedMark(gtx, &st.freshMark, "fresh:"+r.Space.Name+"/"+wt.Branch, ok, func(gtx layout.Context) layout.Dimensions {
									return u.FreshBadge(gtx, r.Space.Name, *wt)
								})
							})
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.MergeWaitMark(gtx, r.Space.Name, *wt)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if !shares || share < core.UsageShareNotable {
								return layout.Dimensions{}
							}
							id := "usage:worktree-share:" + r.Space.Name + "/" + wt.Branch
							return u.RowMark(gtx, nil, &st.shareTip, id, func(gtx layout.Context) layout.Dimensions {
								return layout.Inset{Left: theme.PadSmall}.Layout(gtx, u.ShareLabel(id, share))
							})
						}),
						kit.Hspace(theme.PadSmall),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.FilesChevron(gtx, &st.files, *r.Space, *wt, selected || multi || st.Click.Hovered())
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
				return layout.Dimensions{Size: image.Pt(gtx.Dp(3), dims.Size.Y)}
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
		keyed := cursor && u.Modal() == ""
		dims := u.KeyRowArea(gtx, &st.Tip, keyed, row)
		u.WorktreeCPUTip(gtx, &st.cpuMark, r.Space.Name, wt, dims.Size)
		defer v.markCards(u, gtx, st, *r.Space, *wt, hasDirty, dirty, hasFresh, fresh, hasShare, dims.Size)
		if !st.Tip.RingShowing(gtx.Now) || u.Modal() != "" {
			return dims
		}
		var parts []layout.Widget
		if words := worktreeMarksWords(u, r, gtx.Now); len(words) > 0 {
			parts = append(parts, func(gtx layout.Context) layout.Dimensions { return u.TooltipLines(gtx, words) })
		}
		cpuBox := u.WorktreeCPUBox(wt)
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
		if cpuBox != nil {
			parts = append(parts, cpuBox)
		}
		if len(parts) == 0 {
			return dims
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
		u.TooltipBox(gtx, "tooltip:worktree:"+string(wt.ID), dims.Size, kit.TipRight, 340, content)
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

func (u *WindowView) LoadingHint(gtx layout.Context, s string, load kit.Load) layout.Dimensions {
	var wait core.StepWait
	if load.What != "" {
		wait = u.LoadWait(gtx, "loading", load)
	}
	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(u.Spinner(theme.Accent)),
					kit.Hspace(theme.PadSmall),
					layout.Rigid(u.Label(theme.FontUI, theme.TextSize, theme.TextDim, s).Layout),
				)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(520))
				gtx.Constraints.Min.X = 0
				return u.WaitLine(gtx, "loading", wait)
			}),
		)
	})
}

type AgentsView struct {
	List                           widget.List
	sort                           widget.Clickable
	sortMenu                       menus.Menu
	sortTip                        kit.Tooltip
	search                         kit.ActionClick
	match                          agentMatcher
	expandAll, collapseAll, locate kit.ActionClick
	Ask                            *search.AgentAsk
	askClear                       widget.Clickable
	order                          []core.ID
	orderSort                      core.AgentSort
	holdUntil                      time.Time
	keyAt                          time.Time
	run                            arrowRun
	orderMemo                      agentOrderMemo
	said                           agentSaidLines
	hover                          uiview.HoverState
	shares                         agentShares
	resumeAll                      widget.Clickable
	resumeAllTip                   kit.Tooltip
	markAllIdle                    widget.Clickable
	helperTry                      widget.Clickable
	helperEnd                      widget.Clickable
	helperMenu                     menus.Menu
	engines                        map[string]*engineLineState
	revealPane                     core.ID
	followed                       listFollow
	head, headTab, revealHead      core.ID
	hide                           agentsHide
	showHidden                     widget.Clickable
}

type agentRow struct {
	Header         string
	folded         bool
	hiddenRow, dim bool
	n              int
	Agent          *core.Agent
	Space          *core.Space
	branch         string
	marks          *agentMarks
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
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.helperLine(u, gtx) }),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.engineLines(u, gtx) }),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					switch {
					case len(rows) > 0:
					case filter.Active():
						return u.TreeFilterEmpty(gtx, filter, "agents")
					default:
						return u.EmptyHint(gtx, "No agents running.")
					}
					list := func(gtx layout.Context) layout.Dimensions {
						v.follow(u, gtx, rows)
						v.reveal(rows, gtx.Constraints.Max.Y)
						return v.hover.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return kit.LayoutList(gtx, &v.List.List, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
								if groupGapAbove(rows, i) {
									return layout.Inset{Top: groupGap}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
										return v.layoutRow(u, gtx, rows[i])
									})
								}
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

func (v *AgentsView) follow(u *WindowView, gtx layout.Context, rows []agentRow) {
	i := v.agentsCursor(u, rows)
	var key followRow
	if i >= 0 {
		key = agentFollowRow(rows[i])
	}
	if v.followed.moved(key, gtx.Now, u.KeyAt()) && i >= 0 {
		kit.ShowRow(&v.List.List, i, gtx.Constraints.Max.Y)
	}
}

func (v *AgentsView) FollowAgain() { v.followed.again() }

func agentFollowRow(r agentRow) followRow {
	switch {
	case r.Agent != nil:
		return followRow{row: r.Agent.ID}
	case r.Space != nil:
		return followRow{space: r.Space.ID, kind: 'h'}
	}
	return followRow{kind: 'x'}
}

func (v *AgentsView) reveal(rows []agentRow, height int) {
	id, head := v.revealPane, v.revealHead
	if id == "" && head == "" {
		return
	}
	v.revealPane, v.revealHead = "", ""
	for i, r := range rows {
		switch {
		case head != "" && r.Agent == nil && r.Space != nil && r.Space.ID == head:
		case id != "" && r.Agent != nil && r.Agent.PaneID == id:
		default:
			continue
		}
		kit.ShowRow(&v.List.List, i, height)
		return
	}
}

const agentShareColumn unit.Dp = 44

const (
	agentAgeColumn unit.Dp = 27
	agentDialRoom  unit.Dp = 4 + 9 + 3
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
	if s.keptRev != st.UsageTabRev || s.keptAt.IsZero() || now.Sub(s.keptAt) >= agentSharesKept || now.Before(s.keptAt) {
		clear(s.kept)
		s.keptRev, s.keptAt = st.UsageTabRev, now
	}
}

func (s *agentShares) share(st *core.State, id core.ID, now time.Time) float64 {
	p, ok := s.kept[id]
	if !ok {
		p = st.AgentShare(id, now).Percent
		s.kept[id] = p
	}
	return p
}

func (s *agentShares) add(u *WindowView, ag *core.Agent) {
	if u.State().Settings.UsagePrefs().Shares {
		s.by[ag.ID] = s.share(u.State(), ag.ID, u.Now())
	}
}

func (v *AgentsView) sortButton(u *WindowView, gtx layout.Context) layout.Dimensions {
	v.sortMenu.Area.Activation = pointer.ButtonPrimary
	v.sortMenu.Area.AbsolutePosition = true
	v.sort.Clicked(gtx)
	sb := u.State().Sidebar
	recent := sb.AgentsSort != core.SortBySpace
	items := func() []menus.MenuItem {
		var engines []menus.MenuItem
		for _, l := range append(u.State().EngineLines(time.Now()), u.State().ReachLines(u.Now())...) {
			engines = append(engines, EngineLineMenu(func(cmd core.Command) { lineCmd(u, cmd) }, l)...)
		}
		if len(engines) > 0 {
			engines = append(engines, menus.Separator())
		}
		return append(append(engines, []menus.MenuItem{
			{Id: "agents-sort-recent", Label: "Sort by Recent Activity", Radio: true, Ticked: recent, Action: func() { u.Sink().Push(core.SetAgentsSort{Sort: core.SortByRecent}) }},
			{Id: "agents-sort-space", Label: "Sort by Space Order", Radio: true, Ticked: !recent, Action: func() { u.Sink().Push(core.SetAgentsSort{Sort: core.SortBySpace}) }},
			menus.Separator(),
			{Id: "agents-group", Label: "Group by Space", Ticked: sb.AgentsGrouped, Action: func() { u.Sink().Push(core.SetAgentsGrouped{Grouped: !sb.AgentsGrouped}) }},
			{Id: "agents-said", Label: "Show What New Results Say", Ticked: !sb.AgentsHideSaid, Action: func() { u.Sink().Push(core.SetAgentsSaid{Hide: !sb.AgentsHideSaid}) }},
			menus.Separator(),
		}...), v.hideItems(u)...)
	}
	lit := sb.HidesAny()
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
	u.agentRowInput(gtx, st, ag, uiview.Resumable(u.State(), *ag))
	if st.Click.Pressed() {
		v.head = ""
	}
	active := false
	if tab, ok := u.State().ActiveTab(); ok && tab.ID == ag.TabID {
		active = v.headOn(u) == ""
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
	v.rowButtons(u, st, ag, active)
	return u.agentRowView(gtx, r, agentRowHome{
		st: st, id: st.agentIDsOf(ag.ID).row, lead: active, multi: multi, area: uiview.AreaAgents,
		share: v.shares.by[ag.ID], said: v.saidOf(u, ag),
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
			st.Menu.Width = agentsSelMenuWidth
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
	underFrom
	underTrouble
	underStuck
)

func (u *WindowView) agentUnderKind(ag *core.Agent, shown core.Status, said agentSaid) (agentUnder, core.RowUnder) {
	under := u.State().UnderOf(ag, u.Now(), shown, core.Said{Verdict: said.verdict, Line: said.line}, u.accountWords(ag))
	return underKinds[under.Kind], under
}

var underKinds = map[core.UnderKind]agentUnder{core.UnderNone: underNone, core.UnderWait: underWait,
	core.UnderPreparing: underPreparing, core.UnderAccount: underAccount, core.UnderSaid: underSaid, core.UnderHold: underHold, core.UnderFrom: underFrom,
	core.UnderTrouble: underTrouble, core.UnderStuck: underStuck}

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
	case underStuck:
		return u.agentLineIn(gtx, ag, under.Word, theme.StatusColor(core.Blocked))
	case underPreparing:
		return u.agentPreparingLine(gtx, ag, under.Text)
	case underAccount:
		return u.agentLineIn(gtx, ag, under.Text, theme.Accent)
	case underSaid:
		return u.agentSaidLine(gtx, ag, said)
	case underHold:
		return u.agentHoldLine(gtx, ag, under.Text)
	case underFrom:
		return u.agentLineIn(gtx, ag, under.Text, theme.TextFaint)
	case underTrouble:
		return u.agentLineIn(gtx, ag, under.Text, theme.TextDim)
	}
	return layout.Dimensions{}
}

type agentLinesOf struct {
	r             agentRow
	st            *RowState
	space         string
	share         float64
	said          agentSaid
	rename        bool
	hovered       bool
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
	cut                    bool
}

func (u *WindowView) agentLinesFor(a agentLinesOf) agentLines {
	ag, st := a.r.Agent, a.st
	d := &st.lines
	d.a = a
	d.resume = uiview.Resumable(u.State(), *ag)
	d.shown = u.State().AgentStatus(ag)
	d.signs = agentSignsOf{st: st, ag: ag, shown: d.shown, share: a.share, resume: d.resume}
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
			return u.PulsedDot(gtx, d.shown, ag.Asleep || u.State().RowFaint(ag), uiview.PulseOf{Agent: ag.ID})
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
			engine, stopped := u.State().StoppedWith(ag)
			reach, notReached := u.State().NotReached(ag)
			if !ag.Asleep && !stopped && !notReached {
				return dims
			}
			tip := ""
			if notReached {
				tip = core.ReachHover(reach, *ag)
			} else if stopped {
				tip = core.EngineHover(engine)
			} else {
				u.Strokes.Zz(gtx, dims.Size.X, gtx.Metric.PxPerDp, asleepZzColour())
				tip = AsleepTip(*ag, gtx.Now)
			}
			d.dotSize = dims.Size
			u.HoverArea(gtx, &st.asleepTip, d.hoverW)
			if st.asleepTip.Showing(gtx.Now) && u.Modal() == "" {
				u.TooltipBox(gtx, "tooltip:"+ids.asleepLabel(), dims.Size, kit.TipRight, 280,
					u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, tip).Layout)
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
	return "Asleep since " + ClockTime(ag.AsleepAt, now) + " to free memory; type or send a prompt to wake it."
}

func (d *agentLinesDraw) title(u *WindowView, gtx layout.Context) layout.Dimensions {
	a := &d.a
	ag, st := a.r.Agent, a.st
	d.cut = false
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(d.dot(u)),
		kit.Hspace(theme.Pad),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if a.rename && u.Renaming(uiview.RenamePane, ag.PaneID) {
				return u.RenameEditor(gtx, "rename:"+string(ag.PaneID))
			}
			font, colour := AgentTitleLook(d.shown)
			if _, ok := u.State().NotReached(ag); ok {
				colour = theme.TextDim
			}
			colour = kit.RowInk(gtx, colour)
			reserve := 0
			if u.State().MayBeDone(ag) {
				reserve = min(gtx.Constraints.Max.X*2/3, u.rowTextWidth(gtx, theme.FontUI, theme.TextSizeNote, MayBeDoneWord)+gtx.Dp(3*theme.Pad+4))
			}
			if reserve == 0 {
				reserve = u.branchReserve(gtx, a.r, a.hovered)
			}
			d.cut = u.rowTextWidth(gtx, font, theme.TextSize, d.name) > gtx.Constraints.Max.X-reserve
			name := layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X -= reserve
				return uiview.DrawMarked(gtx, u.Label(font, theme.TextSize, colour, d.name), a.r.marks.Title())
			})
			if a.wrapTitle != nil {
				name = layout.Rigid(a.wrapTitle(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Max.X -= reserve
					return uiview.DrawMarked(gtx, u.Label(font, theme.TextSize, colour, d.name), a.r.marks.Title())
				}))
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				name,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					word := u.pickedAgentWord(ag.PaneID)
					if word == "" || word == d.name {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: theme.PadSmall}.Layout(gtx, kit.LabelledBox("agent-picked:"+string(ag.ID),
						u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextFaint, word).Layout))
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					dims, whole := u.agentPlace(gtx, a.r, a.space, st.agentIDsOf(ag.ID).place)
					d.cut = d.cut || !whole
					return dims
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
	lines := u.agentLinesFor(agentLinesOf{r: r, st: st, space: space, share: share, said: h.said, rename: true, hovered: st.Click.Hovered()})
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
		notable := shares && share >= core.UsageShareNotable
		if !notable {
			macro := op.Record(gtx.Ops)
			dims := row(gtx)
			drawn := macro.Stop()
			if !st.lines.cut {
				drawn.Add(gtx.Ops)
				u.agentSignsTips(gtx, signs, dims.Size)
				return dims
			}
			row = replayed(drawn, dims)
		}
		u.KeyRowTip(&st.Tip, h.lead && u.FocusArea() == h.area && u.Modal() == "")
		dims := u.HoverArea(gtx, &st.Tip, row)
		if st.Tip.Showing(gtx.Now) && !st.partTip(gtx.Now) && u.Modal() == "" {
			where := r.Space.Name + " / " + r.branch
			width := agentWholeTipWidth
			if notable {
				width = 320
			}
			u.TooltipBox(gtx, "tooltip:agent:"+string(ag.ID), dims.Size, kit.TipRight, width, func(gtx layout.Context) layout.Dimensions {
				if !notable {
					return u.TooltipLines(gtx, []kit.TipLine{{Text: paneName, C: theme.Text}, {Text: where, C: theme.TextDim}})
				}
				return u.AgentTooltip(gtx, *ag, paneName, where)
			})
		}
		u.agentSignsTips(gtx, signs, dims.Size)
		return dims
	}, h.menu)
}

func replayed(drawn op.CallOp, dims layout.Dimensions) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		drawn.Add(gtx.Ops)
		return dims
	}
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

func (u *WindowView) branchReserve(gtx layout.Context, r agentRow, hovered bool) int {
	if r.branch == "" || r.Space != nil && r.Space.NoGit {
		return 0
	}
	w := u.placeWidth(gtx, r.branch)
	if !hovered {
		w = min(w, gtx.Dp(AgentPlaceCut))
	}
	return min(gtx.Constraints.Max.X*2/3, w+gtx.Dp(3*theme.Pad))
}

const AgentSpaceCut unit.Dp = 44

const agentWholeTipWidth unit.Dp = 520

func (u *WindowView) placeWidth(gtx layout.Context, s string) int {
	return u.rowTextWidth(gtx, theme.FontUI, theme.TextSizeNote, s)
}

func (u *WindowView) rowTextWidth(gtx layout.Context, f font.Font, size unit.Sp, s string) int {
	at := PlaceFace{gtx.Metric.PxPerSp, theme.FontUI.Typeface}
	if at != u.PlaceAt || len(u.PlaceWidths) > 1024 {
		u.PlaceAt, u.PlaceWidths = at, nil
	}
	key := RowText{f, size, s}
	if w, ok := u.PlaceWidths[key]; ok {
		return w
	}
	if u.PlaceWidths == nil {
		u.PlaceWidths = map[RowText]int{}
	}
	w := u.TextWidth(gtx, f, size, s)
	u.PlaceWidths[key] = w
	return w
}

type PlaceFace struct {
	pxPerSp float32
	face    font.Typeface
}

type RowText struct {
	f    font.Font
	size unit.Sp
	s    string
}

type placeFit struct {
	space, branch bool
	spaceMax      int
	cut           bool
}

func fitPlace(room, cut, stub, spaceW, sepW, branchW int, spaceFirst bool) placeFit {
	switch {
	case spaceW == 0 && branchW <= room:
		return placeFit{branch: true}
	case spaceW == 0 && room >= cut:
		return placeFit{branch: true, cut: true}
	case spaceW == 0:
		return placeFit{cut: true}
	case spaceW+sepW+branchW <= room:
		return placeFit{space: true, branch: true}
	case spaceFirst && spaceW+sepW+cut <= room:
		return placeFit{space: true, branch: true, cut: true}
	case spaceFirst && (spaceW <= room || room >= cut):
		return placeFit{space: true, cut: true}
	case spaceFirst:
		return placeFit{cut: true}
	case stub+sepW+branchW <= room:
		return placeFit{space: true, branch: true, spaceMax: room - sepW - branchW, cut: true}
	case branchW <= room || room >= cut:
		return placeFit{branch: true, cut: true}
	default:
		return placeFit{cut: true}
	}
}

func (u *WindowView) agentPlace(gtx layout.Context, r agentRow, space, id string) (dims layout.Dimensions, whole bool) {
	if u.State().MayBeDone(r.Agent) {
		return u.mayBeDonePlace(gtx, id), false
	}
	room := gtx.Constraints.Max.X - gtx.Dp(3*theme.Pad)
	branchW := u.placeWidth(gtx, r.branch)
	spaceW, sepW := 0, 0
	if space != "" {
		spaceW, sepW = u.placeWidth(gtx, space), u.placeWidth(gtx, " · ")
	}
	spaceFirst := r.branch == "" || (r.Space != nil && r.Space.NoGit)
	fit := fitPlace(room, gtx.Dp(AgentPlaceCut), gtx.Dp(AgentSpaceCut), spaceW, sepW, branchW, spaceFirst)
	if !fit.space && !fit.branch {
		return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}, false
	}
	ink := kit.RowInk(gtx, AgentPlaceInk())
	return layout.E.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 2 * theme.Pad, Right: theme.Pad}.Layout(gtx, kit.LabelledBox(id, func(gtx layout.Context) layout.Dimensions {
			branch := func(gtx layout.Context) layout.Dimensions {
				text, marks := r.branch, r.marks.Branch()
				if branchW > gtx.Constraints.Max.X {
					keep := endCut(r.branch, gtx.Constraints.Max.X, func(s string) int { return u.placeWidth(gtx, s) })
					text, marks = endCutText(r.branch, keep), cutMarks(marks, len(r.branch), keep)
				}
				return uiview.DrawMarked(gtx, u.Label(theme.FontUI, theme.TextSizeNote, ink, text), marks)
			}
			if !fit.space {
				return branch(gtx)
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if fit.spaceMax > 0 {
						gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, fit.spaceMax)
					}
					return uiview.DrawMarked(gtx, u.Label(theme.FontUI, theme.TextSizeNote, ink, space), r.marks.Space())
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !fit.branch {
						return layout.Dimensions{}
					}
					return u.Label(theme.FontUI, theme.TextSizeNote, ink, " · ").Layout(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !fit.branch {
						return layout.Dimensions{}
					}
					return branch(gtx)
				}),
			)
		}))
	}), !fit.cut
}

func (u *WindowView) agentAge(gtx layout.Context, st *RowState, ag core.Agent, shown core.Status, col unit.Dp) layout.Dimensions {
	gtx.Constraints.Min.X = gtx.Dp(col)
	gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(col+agentDialRoom))
	if !showsAge(ag) {
		return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
	}
	colour, face := kit.RowInk(gtx, uiview.AgentAgeInk(shown)), theme.FontUI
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
				kit.Hspace(4),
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
		word := layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSizeNote, kit.RowInk(gtx, theme.StatusColor(core.Blocked)), WaitingWord(w)).Layout)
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
		dim := kit.RowInk(gtx, theme.TextDim)
		detail := u.Label(theme.FontUI, theme.TextSizeNote, dim, w.Detail)
		detail.MaxLines = 1
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			word,
			layout.Rigid(layout.Spacer{Width: 4}.Layout),
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, dim, "·").Layout),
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
		l := u.Label(theme.FontUI, theme.TextSizeNote, kit.RowInk(gtx, ink), text)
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
	front, _, inFront := u.State().CreationInFront()
	selected := inFront && front.Notice == n.ID
	if st.Click.Clicked(gtx) && !selected && n.MoveOf == "" {
		u.Sink().Push(core.FrontCreate{Notice: n.ID})
	}
	gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, gtx.Dp(theme.RowHeight)))
	return u.Area("worktree-creating:"+name, func(gtx layout.Context) layout.Dimensions {
		return u.ClickRowInAt(gtx, &st.Click, "worktree-creating-row:"+name, selected, u.FocusArea() == uiview.AreaSpaces, theme.RowHeight, func(gtx layout.Context) layout.Dimensions {
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return v.comingRow(u, gtx, st, n, name)
			})
		})
	})(gtx)
}

func (v *SpacesView) comingRow(u *WindowView, gtx layout.Context, st *RowState, n core.Notice, name string) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		kit.Hspace(treeChildDotLeft),
		layout.Rigid(u.DotWidget(core.Idle, true)),
		kit.Hspace(treeChildNameGap),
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
				u.TooltipBox(gtx, "tooltip:create:"+name, dims.Size, kit.TipRight, 360, u.Label(theme.Digits(theme.FontUI), theme.TextSizeSmall, theme.Text, PushLine(n, gtx.Now)).Layout)
			}
			return dims
		}),
		kit.Hspace(theme.Pad),
	)
}

const scratchIconLeft = treeTileLeft + (kit.SpaceTileSide-theme.IconInline)/2

func (v *SpacesView) layoutScratchRow(u *WindowView, gtx layout.Context, r uiview.TreeRow) layout.Dimensions {
	if r.ScratchHead {
		st := u.Row("scratches")
		if st.Click.Clicked(gtx) {
			u.ToggleScratches()
			u.SpacesSelFile = ScratchesSel
			u.FocusToolWindow(gtx, uiview.TwSpaces)
		}
		return u.ClickRowInAt(gtx, &st.Click, "scratches", u.SpacesSelFile == ScratchesSel, u.FocusArea() == uiview.AreaSpaces, theme.RowHeight, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: scratchIconLeft, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				ic := u.Icons().Collapsed
				if u.ScratchesOpen() {
					ic = u.Icons().Expanded
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return kit.SmallIconColour(gtx, u.Icons().Edit, theme.IconInline, theme.TextDim)
					}),
					kit.Hspace(treeNameLeft-scratchIconLeft-theme.IconInline),
					layout.Flexed(1, u.Label(theme.FontUIMedium, theme.TextSize, theme.TextDim, "Scratches").Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return kit.SmallIconColour(gtx, ic, theme.IconChevron, theme.TextFaint)
					}),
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
		u.SpacesSelFile = ScratchSelPrefix + p
		u.Sink().Push(core.OpenFile{WorktreeID: wt.ID, Path: p, Scratch: true, Pin: true})
		if u.ClickCount(gtx, "scratch:"+p) >= 2 {
			u.SetFocusArea(uiview.AreaPane)
			u.SetRefocus()
		} else {
			u.FocusToolWindow(gtx, uiview.TwSpaces)
		}
	}
	selected := u.SpacesSelFile == ScratchSelPrefix+p
	open := false
	if hasWT {
		for _, t := range u.State().EditorTabs(wt.ID) {
			if t.Active().Path == p {
				open = true
			}
		}
	}
	return st.Menu.LayoutLazy(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
		return v.scratchRowBody(u, gtx, st, p, selected, open)
	}, func() []menus.MenuItem { return u.ScratchMenu(p) })
}

func (v *SpacesView) scratchRowBody(u *WindowView, gtx layout.Context, st *RowState, p string, selected, open bool) layout.Dimensions {
	return u.ClickRowInAt(gtx, &st.Click, "scratch:"+path.Base(p), selected, u.FocusArea() == uiview.AreaSpaces, theme.RowHeight, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: scratchIconLeft, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.FileIcon("scratch:"+path.Base(p), p, theme.IconInline)),
				kit.Hspace(treeNameLeft-scratchIconLeft-theme.IconInline),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return u.Label(theme.FontUI, theme.TextSize, kit.RowWords(gtx), path.Base(p)).Layout(gtx)
				}),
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

const interruptedSecondLine unit.Dp = 16

func (v *AgentsView) interruptedLine(u *WindowView, gtx layout.Context) layout.Dimensions {
	total, left, off := 0, 0, ""
	var resumes []*core.Agent
	by := ": Bento's daemon stopped"
	agents := u.State().Agents
	for i := range agents {
		ag := &agents[i]
		if ag.Status != core.Interrupted {
			continue
		}
		if _, waits := u.State().StoppedWith(ag); waits || ag.CutByEngine != "" && ag.Resuming {
			continue
		}
		if _, didnt := u.State().DidntStart(ag.PaneID); didnt {
			continue
		}
		total++
		if ag.CutByEngine != "" || ag.CutByExit {
			by = ag.InterruptedBy()
		} else if !ag.CutByHelper {
			by = " by the restart"
		}
		if !ag.Resuming {
			left++
			if why := u.State().ResumeOff(ag); why == "" {
				resumes = append(resumes, ag)
			} else if off == "" {
				off = why
			}
		}
	}
	if total == 0 {
		return layout.Dimensions{}
	}
	if len(resumes) > 0 && v.resumeAll.Clicked(gtx) {
		u.Sink().Push(core.ResumeInterrupted{})
	}
	if left > 0 && v.markAllIdle.Clicked(gtx) {
		u.Sink().Push(core.DismissInterrupted{})
	}
	says := kit.Plural(total, "agent", "agents") + " interrupted" + by
	count := u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.Text, says)
	count.MaxLines = 1
	dot := layout.Rigid(u.DotWidget(core.Interrupted, false))
	actions := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if left == 0 {
				return u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "resuming…").Layout(gtx)
			}
			if len(resumes) == 0 {
				return u.SmallDisabledButton(gtx, "agents:resume-all", "Resume All", off)
			}
			dims := u.HoverArea(gtx, &v.resumeAllTip, func(gtx layout.Context) layout.Dimensions {
				return u.SmallButton(gtx, &v.resumeAll, "agents:resume-all", "Resume All", true)
			})
			if v.resumeAllTip.Showing(gtx.Now) && u.Modal() == "" {
				u.TooltipBox(gtx, "tooltip:agents-resume-all", dims.Size, kit.TipBelow, 280, u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, uiview.UpperFirst(u.State().ResumeAllSays(resumes))).Layout)
			}
			return dims
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if left == 0 {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.Tipped(gtx, "tooltip:agents-mark-all-idle", "Keep agents at their prompt without ending their turn", func(gtx layout.Context) layout.Dimensions {
					return u.SmallButton(gtx, &v.markAllIdle, "agents:mark-all-idle", "Mark All as Idle", false)
				})
			})
		}),
	}
	ground := color.NRGBA{}
	tall := func(height unit.Dp, children ...layout.FlexChild) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			return kit.Hbar(gtx, height, ground, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: theme.Pad, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
				})
			})
		}
	}
	bar := func(children ...layout.FlexChild) layout.Widget { return tall(theme.RowHeight+4, children...) }
	lines := func(gtx layout.Context) layout.Dimensions {
		if gtx.Constraints.Max.X >= gtx.Dp(interruptedLineWide) {
			return bar(append([]layout.FlexChild{dot, kit.Hspace(theme.Pad), layout.Flexed(1, count.Layout)}, actions...)...)(gtx)
		}
		under := append([]layout.FlexChild{kit.Hspace(theme.Dot + theme.Pad)}, actions...)
		room := gtx.Constraints.Max.X - gtx.Dp(theme.Pad+theme.Dot+theme.Pad+theme.Pad)
		height := theme.RowHeight + 4
		if u.TextWidth(gtx, theme.FontUIMedium, theme.TextSizeSmall, says) > room {
			count.MaxLines = 2
			height += interruptedSecondLine
		}
		first := tall(height, dot, kit.Hspace(theme.Pad), layout.Flexed(1, count.Layout))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(first),
			layout.Rigid(bar(under...)),
		)
	}
	return u.Area("agents:interrupted", func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: theme.PadSmall, Right: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Background{}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					kit.FillRoundRect(gtx, gtx.Constraints.Min, theme.SurfaceRaised, gtx.Dp(theme.RadiusTip))
					return layout.Dimensions{Size: gtx.Constraints.Min}
				},
				lines,
			)
		})
	})(gtx)
}

type RowState struct {
	Asked                                   uint64
	lines                                   agentLinesDraw
	Click                                   widget.Clickable
	Extra                                   widget.Clickable
	files                                   widget.Clickable
	pr                                      uiview.PRMarks
	dirtyMark, freshMark                    RowMark
	fileMark                                RowMark
	pushTip                                 kit.Tooltip
	stayedTip                               kit.Tooltip
	Menu                                    menus.Menu
	Middle, MiddleDown                      bool
	MiddleSize                              image.Point
	Tip                                     kit.Tooltip
	ageTip                                  kit.Tooltip
	startTip                                kit.Tooltip
	asleepTip                               kit.Tooltip
	waitTip                                 kit.Tooltip
	shellsTip, subsTip, shareTip, remEnvTip kit.Tooltip
	cpuMark                                 cpu.CpuMarkState
	Resume                                  widget.Clickable
	ResumeTip                               kit.Tooltip
	fresh                                   FreshLinks
	dirty                                   DirtyLinks
	agentMenu                               func() []menus.MenuItem
	agentMenuOf                             core.ID
	ids                                     agentRowIDs
}

type agentRowIDs struct {
	of                                      core.ID
	age, running, subs, shells, outbox, cpu string
	share, limit, row, place, starting      string
	ageText                                 string
	ageOf                                   time.Duration
	dot                                     string
	dotOf                                   core.Status
	dotSet                                  bool
	asleep                                  string
	remEnv, remEnvOf, remEnvMark            string
}

func (x *agentRowIDs) remEnvLabel(name, mark string) string {
	if x.remEnv == "" || x.remEnvOf != name || x.remEnvMark != mark {
		x.remEnv, x.remEnvOf, x.remEnvMark = "agent-remenv:"+string(x.of)+":"+name, name, mark
		if mark != "" {
			x.remEnv += ":" + mark
		}
	}
	return x.remEnv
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
		*x = agentRowIDs{of: id, age: "agent-age:" + a, running: "agent-running:" + a, starting: "agent-starting:" + a, subs: "agent-subagents:" + a,
			shells: "agent-shells:" + a, outbox: "agent-outbox:" + a, cpu: "cpu:agent:" + a, share: "usage:agent-share:" + a,
			limit: "usage:agent-limit:" + a,
			row:   "agent:" + a, place: "agent-place:" + a}
	}
	return &st.ids
}

func (st *RowState) partTip(now time.Time) bool {
	for _, t := range []*kit.Tooltip{&st.ageTip, &st.startTip, &st.asleepTip, &st.subsTip, &st.shellsTip, &st.shareTip, &st.ResumeTip, &st.pushTip, &st.stayedTip, &st.cpuMark.Tip} {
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
