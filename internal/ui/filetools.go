package ui

import (
	"strings"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type fileTools struct {
	refresh, rollback, expandAll, collapseAll, search widget.Clickable
	sortPath, sortImportance                          widget.Clickable
	more                                              widget.Clickable
	moreMenu                                          menu
	backToChanges                                     widget.Clickable
	hideChip                                          hiddenChip
	of, hidden                                        hiddenFiles
	shown, total                                      int
	byImp                                             bool
	id                                                string
	filter                                            *treeFilter
	fold                                              func(fold bool)
}

type fileToolsAt struct {
	id     string
	wt     core.Worktree
	ok     bool
	step   bool
	filter *treeFilter
	area   focusArea
	of     hiddenFiles
	hidden hiddenFiles
	byImp  bool
	fold   func(fold bool)
}

func (v *commitView) windowTools(u *UI, wt core.Worktree, ok bool) fileToolsAt {
	at := fileToolsAt{id: "commit", wt: wt, ok: ok, area: areaCommit, of: v.hideOf, hidden: v.hidden, byImp: v.byImp,
		fold: func(fold bool) { v.foldAll(wt.ID, fold) }}
	if ok {
		at.filter = u.commitFilter(wt.ID)
	}
	return at
}

func (v *commitView) fileToolsInput(u *UI, gtx layout.Context, ft *fileTools, at fileToolsAt) {
	if ft.refresh.Clicked(gtx) && at.ok && !at.step {
		u.sink.Push(core.RefreshChanges{WorktreeID: at.wt.ID})
	}
	if ft.rollback.Clicked(gtx) && at.ok && !at.step {
		u.rollbackSelected(at.wt)
	}
	if ft.expandAll.Clicked(gtx) && at.ok {
		at.fold(false)
	}
	if ft.collapseAll.Clicked(gtx) && at.ok {
		at.fold(true)
	}
	if ft.search.Clicked(gtx) && at.ok && at.filter != nil {
		if !at.step {
			u.focusArea, u.lastToolWindow = areaCommit, twCommit
		}
		at.filter.show()
	}
	if ft.sortPath.Clicked(gtx) {
		u.sink.Push(core.SetChangesSort{Sort: core.ChangesByPath})
	}
	if ft.sortImportance.Clicked(gtx) {
		u.sink.Push(core.SetChangesSort{Sort: core.ChangesByImportance})
	}
	if ft.backToChanges.Clicked(gtx) {
		u.sink.Push(core.SetChangesView{Staged: false})
	}
}

func (v *commitView) toolIcons(u *UI, gtx layout.Context, ft *fileTools, at fileToolsAt) layout.Dimensions {
	id := at.id
	var children []layout.FlexChild
	if !at.step {
		children = append(children,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.actionTip(gtx, id+":refresh", "", keymap.RefreshChanges, tipBelow, func(gtx layout.Context) layout.Dimensions {
					return u.refreshButton(gtx, &ft.refresh, id+":refresh", at.ok && u.changesLoading(at.wt.ID))
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.actionTip(gtx, id+":rollback", "", keymap.RollbackSelected, tipBelow, func(gtx layout.Context) layout.Dimensions {
					return u.iconButton(gtx, &ft.rollback, id+":rollback", u.icons.undo, false, 22)
				})
			}))
	}
	children = append(children,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.actionTip(gtx, id+":expand-all", "", keymap.ExpandAll, tipBelow, func(gtx layout.Context) layout.Dimensions {
				return u.iconButton(gtx, &ft.expandAll, id+":expand-all", u.icons.expandAll, false, 22)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.actionTip(gtx, id+":collapse-all", "", keymap.CollapseAll, tipBelow, func(gtx layout.Context) layout.Dimensions {
				return u.iconButton(gtx, &ft.collapseAll, id+":collapse-all", u.icons.collapseAll, false, 22)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			on := at.ok && at.filter != nil && at.filter.open
			return u.actionTip(gtx, id+":filter", "Filter Files", keymap.FilterFiles, tipBelow, func(gtx layout.Context) layout.Dimensions {
				return u.iconButton(gtx, &ft.search, id+":filter", u.icons.search, on, 22)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return v.viewOptions(u, gtx, ft, at)
		}),
	)
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
}

func (v *commitView) viewOptions(u *UI, gtx layout.Context, ft *fileTools, at fileToolsAt) layout.Dimensions {
	ft.moreMenu.area.Activation = pointer.ButtonPrimary
	ft.moreMenu.area.AbsolutePosition = true
	ft.more.Clicked(gtx)
	staged, preview := u.state.Settings.ChangesStaged, !u.state.Settings.ChangesPreviewOff
	return ft.moreMenu.layoutLazy(u, gtx, func(gtx layout.Context) layout.Dimensions {
		return u.tipped(gtx, "tooltip:"+at.id+":more", "View Options", func(gtx layout.Context) layout.Dimensions {
			return u.iconButton(gtx, &ft.more, at.id+":more", u.icons.more, ft.moreMenu.area.Active(), 22)
		})
	}, func() []menuItem {
		items := []menuItem{
			{id: "commit-view-list", label: "Show Changes", ticked: !staged, action: func() { u.sink.Push(core.SetChangesView{Staged: false}) }},
			{id: "commit-view-staged", label: "Show Staged / Unstaged", ticked: staged, action: func() { u.sink.Push(core.SetChangesView{Staged: true}) }},
			separator(),
			{id: "commit-preview", label: "Open the Diff on a Click", ticked: preview, action: func() { u.sink.Push(core.SetChangesPreview{On: !preview}) }},
			separator(),
			{id: "commit-locate", label: "Select Opened File", disabled: !at.ok, action: func() { v.selectOpened(u, gtx, at.wt) }},
		}
		if at.step {
			why := []string{"A step commits its own files, never the index", "A step commits its own files, never the index", "",
				"A step shows a file's diff on every click", "", "The file on screen is the lit row"}
			for i := range items {
				if items[i].id != "" {
					items[i].disabled, items[i].line, items[i].action = true, why[i], nil
				}
			}
		}
		return items
	})
}

func (v *commitView) sortRow(u *UI, ft *fileTools, at fileToolsAt, trailing layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		importance := at.byImp
		left := theme.Pad + theme.PadSmall
		if at.step {
			left = theme.Pad
		}
		return layout.Inset{Left: left, Right: theme.Pad, Top: theme.PadSmall, Bottom: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			rows := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Right: theme.PadSmall}.Layout(gtx, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Sort:").Layout)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.chip(gtx, &ft.sortPath, at.id+":sort-path", "Path", !importance)
					}),
					hspace(theme.PadSmall),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.chip(gtx, &ft.sortImportance, at.id+":sort-importance", "Importance", importance)
					}),
					hspace(theme.PadSmall),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						return layout.E.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return ft.hideChip.layout(u, gtx, at.id, u.state.Settings.ChangesHide(), at.of, at.hidden, u.setCommitHide)
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if trailing == nil {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: theme.PadSmall}.Layout(gtx, trailing)
					}),
				)
			})}
			if u.state.Settings.ChangesStaged && !at.step {
				rows = append(rows, vspace(theme.PadSmall), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
						layout.Rigid(labelledBox("commit:index-note", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Showing the index").Layout)),
						layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, " · ").Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.link(gtx, &ft.backToChanges, "commit:back-to-changes", "Back to Changes")
						}),
					)
				}))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
		})
	}
}

func (v *commitView) stepToolsOf(u *UI, wt core.ID, card core.ID, gid string) *fileTools {
	if v.stepTools == nil {
		v.stepTools = map[string]*fileTools{}
	}
	key := string(card) + "\x00" + gid
	ft, ok := v.stepTools[key]
	if !ok {
		ft = &fileTools{id: "step-tools:" + gid, filter: u.treeFilterFor(shipStepFilterKey(card, gid))}
		ft.fold = func(fold bool) { v.foldAllUnder(wt, gid+":", fold) }
		v.stepTools[key] = ft
	}
	return ft
}

func shipStepFilterKey(card core.ID, gid string) string {
	return "ship-step:" + string(card) + ":" + gid
}

func (v *commitView) stepToolsAt(wt core.Worktree, ft *fileTools) fileToolsAt {
	return fileToolsAt{id: ft.id, wt: wt, ok: true, step: true, area: v.ship.area, filter: ft.filter,
		of: ft.of, hidden: ft.hidden, byImp: ft.byImp, fold: ft.fold}
}

func (v *commitView) stepToolsPass(u *UI, wt core.Worktree, gid string, files []gitdiff.File, src shipSource, scope core.CommitScope, base, hashes map[string]string) (rows, walk, hidden []gitdiff.File, byImp bool) {
	ft := v.stepToolsOf(u, wt.ID, v.ship.card.ID, gid)
	ft.of, ft.hidden, ft.shown, ft.total = hiddenFiles{}, hiddenFiles{}, 0, 0
	ft.byImp = u.state.Settings.ChangesSort != core.ChangesByPath
	flt := ft.filter
	hide := u.state.Settings.ChangesHide()
	rows, walk = make([]gitdiff.File, 0, len(files)), make([]gitdiff.File, 0, len(files))
	for _, f := range files {
		mark := wt.Review.MarkIn(shipMarkKeys(src, f.Path), hashes[f.Path], shipContent(wt, f, src, scope, base, hashes))
		sc := v.insights.Scores[f.Path]
		ft.of.add(kindOf(mark, false, sc))
		k := hiddenAs(hide, mark, false, sc, 0)
		if k != hideNone && gid+"\x00"+f.Path == v.ship.cur {
			k = hideNone
		}
		if k == hideNone {
			ft.total++
		}
		if !flt.match(f.Path) {
			continue
		}
		walk = append(walk, f)
		if k != hideNone {
			ft.hidden.add(k)
			hidden = append(hidden, f)
			v.ship.hiddenSegs[gid+"\x00"+f.Path] = true
			continue
		}
		ft.shown++
		rows = append(rows, f)
	}
	return rows, walk, hidden, ft.byImp
}

func (v *commitView) stepHiddenRows(u *UI, wt core.Worktree, g changeGroup, gid string, hidden []gitdiff.File) []changeRow {
	if len(hidden) == 0 {
		return nil
	}
	head := changeRow{id: gid + ":hidden", kind: rowDir, group: g, depth: 1, label: "Hidden", files: hidden, openKey: "open:" + gid + ":hidden", tier: true}
	head.count = plural(len(hidden), "file", "files")
	head.added, head.deleted = lineCounts(hidden)
	head.folded = !v.opened(wt.ID, head.openKey)
	*v.shipSet(&head) = shipRowInfo{noTick: true, noMarks: true}
	rows := []changeRow{head}
	if head.folded {
		return rows
	}
	for _, f := range treePathOrder(hidden) {
		fr := v.fileRow(u, wt, g, f, 2, f.Path)
		fr.id = gid + ":hidden:file:" + f.Path
		fr.flat, fr.dim = true, true
		*v.shipSet(&fr) = shipRowInfo{noTick: true, noMarks: true, seg: gid + "\x00" + f.Path}
		rows = append(rows, fr)
	}
	return rows
}

func (v *commitView) stepFilesHead(u *UI, gtx layout.Context, wt core.Worktree, gid string, title layout.Widget, count string) layout.Dimensions {
	ft := v.stepToolsOf(u, wt.ID, v.ship.card.ID, gid)
	at := v.stepToolsAt(wt, ft)
	v.fileToolsInput(u, gtx, ft, at)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.Pad, Right: theme.PadSmall, Top: 6, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, title),
					hspace(theme.PadSmall),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.toolIcons(u, gtx, ft, at) }),
				)
			})
		}),
		layout.Rigid(v.sortRow(u, ft, at, func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, count)
			l.MaxLines = 1
			return u.area(at.id+":count", l.Layout)(gtx)
		})),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.layoutTreeFilter(gtx, at.filter, at.id, at.area, filterCount(ft.shown, ft.total, "files"), at.filter.active() && ft.shown == 0)
		}),
	)
}

func (v *commitView) foldAllUnder(wt core.ID, prefix string, fold bool) {
	if !fold {
		if prefix == "" {
			delete(v.folded, wt)
		}
		for k := range v.folded[wt] {
			if prefix != "" && strings.HasPrefix(k, prefix) {
				v.setFolded(wt, k, false)
			}
		}
		for _, r := range v.rows {
			if r.openKey != "" && strings.HasPrefix(r.id, prefix) && !strings.HasPrefix(r.id, "hidden") && !strings.HasSuffix(r.id, ":hidden") {
				v.setFolded(wt, r.openKey, true)
			}
		}
		return
	}
	for _, r := range v.rows {
		if !strings.HasPrefix(r.id, prefix) {
			continue
		}
		switch {
		case r.openKey != "":
			v.setFolded(wt, r.openKey, false)
		case r.kind == rowDir:
			v.setFolded(wt, r.id, true)
		}
	}
}

func (u *UI) stepToolsKey(wt core.Worktree, steps []*fileTools, cur string) uint64 {
	set := u.state.Settings
	h := strHash(string(set.ChangesSort))
	hide := set.ChangesHide()
	for i, on := range []bool{hide.Reviewed, hide.Generated, hide.Identical} {
		if on {
			h ^= 1 << (60 + i)
		}
	}
	h ^= uint64(len(wt.Review.Marks))<<32 ^ uint64(uintptr(sliceAt(wt.Review.Marks)))
	if hide.Reviewed || hide.Generated || hide.Identical {
		h ^= strHash(cur) * 7
	}
	for _, ft := range steps {
		if ft.filter.active() {
			h ^= strHash(ft.filter.query()) * 31
		}
	}
	return h
}
