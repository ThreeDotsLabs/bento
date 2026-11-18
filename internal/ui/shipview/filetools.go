package shipview

import (
	"strings"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type FileTools struct {
	refresh, rollback, expandAll, collapseAll, search widget.Clickable
	sortPath, sortImportance                          widget.Clickable
	more                                              widget.Clickable
	moreMenu                                          menus.Menu
	backToChanges                                     widget.Clickable
	hideChip                                          hiddenChip
	of, hidden                                        uiview.HiddenFiles
	shown, total                                      int
	byImp                                             bool
	id                                                string
	Filter                                            *uiview.TreeFilter
	fold                                              func(fold bool)
}

type fileToolsAt struct {
	id     string
	wt     core.Worktree
	ok     bool
	step   bool
	filter *uiview.TreeFilter
	area   uiview.FocusArea
	of     uiview.HiddenFiles
	hidden uiview.HiddenFiles
	byImp  bool
	fold   func(fold bool)
}

func (v *CommitView) windowTools(u *ShipView, wt core.Worktree, ok bool) fileToolsAt {
	at := fileToolsAt{id: "commit", wt: wt, ok: ok, area: uiview.AreaCommit, of: v.hideOf, hidden: v.hidden, byImp: v.byImp,
		fold: func(fold bool) { v.FoldAll(wt.ID, fold) }}
	if ok {
		at.filter = u.CommitFilter(wt.ID)
	}
	return at
}

func (v *CommitView) toolIcons(u *ShipView, gtx layout.Context, ft *FileTools, at fileToolsAt) layout.Dimensions {
	id := at.id
	var children []layout.FlexChild
	if !at.step {
		children = append(children,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.ActionTip(gtx, id+":refresh", "", keymap.RefreshChanges, kit.TipBelow, func(gtx layout.Context) layout.Dimensions {
					return u.RefreshButton(gtx, &ft.refresh, id+":refresh", at.ok && u.changesLoading(at.wt.ID))
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.ActionTip(gtx, id+":rollback", "", keymap.RollbackSelected, kit.TipBelow, func(gtx layout.Context) layout.Dimensions {
					return u.IconButton(gtx, &ft.rollback, id+":rollback", u.Icons().Undo, false, 22)
				})
			}))
	}
	children = append(children,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.ActionTip(gtx, id+":expand-all", "", keymap.ExpandAll, kit.TipBelow, func(gtx layout.Context) layout.Dimensions {
				return u.IconButton(gtx, &ft.expandAll, id+":expand-all", u.Icons().ExpandAll, false, 22)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.ActionTip(gtx, id+":collapse-all", "", keymap.CollapseAll, kit.TipBelow, func(gtx layout.Context) layout.Dimensions {
				return u.IconButton(gtx, &ft.collapseAll, id+":collapse-all", u.Icons().CollapseAll, false, 22)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			on := at.ok && at.filter != nil && at.filter.Open
			return u.ActionTip(gtx, id+":filter", "Filter Files", keymap.FilterFiles, kit.TipBelow, func(gtx layout.Context) layout.Dimensions {
				return u.IconButton(gtx, &ft.search, id+":filter", u.Icons().Search, on, 22)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return v.viewOptions(u, gtx, ft, at)
		}),
	)
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
}

func (v *CommitView) viewOptions(u *ShipView, gtx layout.Context, ft *FileTools, at fileToolsAt) layout.Dimensions {
	ft.moreMenu.Area.Activation = pointer.ButtonPrimary
	ft.moreMenu.Area.AbsolutePosition = true
	ft.more.Clicked(gtx)
	staged, preview := u.State().Settings.ChangesStaged, !u.State().Settings.ChangesPreviewOff
	return ft.moreMenu.LayoutLazy(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
		return u.Tipped(gtx, "tooltip:"+at.id+":more", "View Options", func(gtx layout.Context) layout.Dimensions {
			return u.IconButton(gtx, &ft.more, at.id+":more", u.Icons().More, ft.moreMenu.Area.Active(), 22)
		})
	}, func() []menus.MenuItem {
		items := []menus.MenuItem{
			{Id: "commit-view-list", Label: "Show Changes", Radio: true, Ticked: !staged, Action: func() { u.Sink().Push(core.SetChangesView{Staged: false}) }},
			{Id: "commit-view-staged", Label: "Show Staged / Unstaged", Radio: true, Ticked: staged, Action: func() { u.Sink().Push(core.SetChangesView{Staged: true}) }},
			menus.Separator(),
			{Id: "commit-preview", Label: "Open the Diff on a Click", Ticked: preview, Action: func() { u.Sink().Push(core.SetChangesPreview{On: !preview}) }},
			menus.Separator(),
			{Id: "commit-locate", Label: "Select Opened File", Disabled: !at.ok, Action: func() { v.selectOpened(u, gtx, at.wt) }},
		}
		if at.step {
			why := []string{"A step commits its own files, never the index", "A step commits its own files, never the index", "",
				"A step shows a file's diff on every click", "", "The file on screen is the lit row"}
			for i := range items {
				if items[i].Id != "" {
					items[i].Disabled, items[i].Line, items[i].Action = true, why[i], nil
				}
			}
		}
		return items
	})
}

func (v *CommitView) sortRow(u *ShipView, ft *FileTools, at fileToolsAt, trailing layout.Widget) layout.Widget {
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
						return layout.Inset{Right: theme.PadSmall}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Sort:").Layout)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Chip(gtx, &ft.sortPath, at.id+":sort-path", "Path", !importance)
					}),
					kit.Hspace(theme.PadSmall),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Chip(gtx, &ft.sortImportance, at.id+":sort-importance", "Importance", importance)
					}),
					kit.Hspace(theme.PadSmall),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						return layout.E.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return ft.hideChip.layout(u, gtx, at.id, u.State().Settings.ChangesHide(), at.of, at.hidden, u.setCommitHide)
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
			if u.State().Settings.ChangesStaged && !at.step {
				rows = append(rows, kit.Vspace(theme.PadSmall), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
						layout.Rigid(kit.LabelledBox("commit:index-note", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Showing the index").Layout)),
						layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, " · ").Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.Link(gtx, &ft.backToChanges, "commit:back-to-changes", "Back to Changes")
						}),
					)
				}))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
		})
	}
}

func (v *CommitView) stepToolsOf(u *ShipView, wt core.ID, card core.ID, gid string) *FileTools {
	if v.stepTools == nil {
		v.stepTools = map[string]*FileTools{}
	}
	key := string(card) + "\x00" + gid
	ft, ok := v.stepTools[key]
	if !ok {
		ft = &FileTools{id: "step-tools:" + gid, Filter: u.TreeFilterFor(shipStepFilterKey(card, gid))}
		ft.fold = func(fold bool) { v.foldAllUnder(wt, gid+":", fold) }
		v.stepTools[key] = ft
	}
	return ft
}

func shipStepFilterKey(card core.ID, gid string) string {
	return "ship-step:" + string(card) + ":" + gid
}

func (v *CommitView) stepToolsAt(wt core.Worktree, ft *FileTools) fileToolsAt {
	return fileToolsAt{id: ft.id, wt: wt, ok: true, step: true, area: v.Ship.area, filter: ft.Filter,
		of: ft.of, hidden: ft.hidden, byImp: ft.byImp, fold: ft.fold}
}

func (v *CommitView) stepToolsPass(u *ShipView, wt core.Worktree, gid string, files []gitdiff.File, src uiview.ShipSource, scope core.CommitScope, base, hashes map[string]string) (rows, walk, hidden []gitdiff.File, byImp bool) {
	ft := v.stepToolsOf(u, wt.ID, v.Ship.card.ID, gid)
	ft.of, ft.hidden, ft.shown, ft.total = uiview.HiddenFiles{}, uiview.HiddenFiles{}, 0, 0
	ft.byImp = u.State().Settings.ChangesSort != core.ChangesByPath
	flt := ft.Filter
	hide := u.State().Settings.ChangesHide()
	rows, walk = make([]gitdiff.File, 0, len(files)), make([]gitdiff.File, 0, len(files))
	for _, f := range files {
		mark := wt.Review.MarkIn(shipMarkKeys(src, f.Path), hashes[f.Path], ShipContent(wt, f, src, scope, base, hashes))
		sc := v.Insights.Scores[f.Path]
		ft.of.Add(uiview.KindOf(mark, false, sc))
		k := uiview.HiddenAs(hide, mark, false, sc, 0)
		if k != uiview.HideNone && gid+"\x00"+f.Path == v.Ship.cur {
			k = uiview.HideNone
		}
		if k == uiview.HideNone {
			ft.total++
		}
		if !flt.Match(f.Path) {
			continue
		}
		walk = append(walk, f)
		if k != uiview.HideNone {
			ft.hidden.Add(k)
			hidden = append(hidden, f)
			v.Ship.hiddenSegs[gid+"\x00"+f.Path] = true
			continue
		}
		ft.shown++
		rows = append(rows, f)
	}
	return rows, walk, hidden, ft.byImp
}

func (v *CommitView) stepHiddenRows(u *ShipView, wt core.Worktree, g changeGroup, gid string, hidden []gitdiff.File) []changeRow {
	if len(hidden) == 0 {
		return nil
	}
	head := changeRow{Id: gid + ":hidden", Kind: rowDir, group: g, depth: 1, label: "Hidden", Files: hidden, openKey: "open:" + gid + ":hidden", tier: true}
	head.count = kit.Plural(len(hidden), "file", "files")
	head.added, head.deleted = lineCounts(hidden)
	head.folded = !v.opened(wt.ID, head.openKey)
	*v.shipSet(&head) = shipRowInfo{noTick: true, noMarks: true}
	rows := []changeRow{head}
	if head.folded {
		return rows
	}
	for _, f := range treePathOrder(hidden) {
		fr := v.fileRow(u, wt, g, f, 2, f.Path)
		fr.Id = gid + ":hidden:file:" + f.Path
		fr.flat, fr.dim = true, true
		*v.shipSet(&fr) = shipRowInfo{noTick: true, noMarks: true, seg: gid + "\x00" + f.Path}
		rows = append(rows, fr)
	}
	return rows
}

func (v *CommitView) stepFilesHead(u *ShipView, gtx layout.Context, wt core.Worktree, gid string, title layout.Widget, count string) layout.Dimensions {
	ft := v.stepToolsOf(u, wt.ID, v.Ship.card.ID, gid)
	at := v.stepToolsAt(wt, ft)
	v.fileToolsInput(u, gtx, ft, at)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.Pad, Right: theme.PadSmall, Top: 6, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, title),
					kit.Hspace(theme.PadSmall),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.toolIcons(u, gtx, ft, at) }),
				)
			})
		}),
		layout.Rigid(v.sortRow(u, ft, at, func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, count)
			l.MaxLines = 1
			return u.Area(at.id+":count", l.Layout)(gtx)
		})),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.LayoutTreeFilter(gtx, at.filter, at.id, at.area, uiview.FilterCount(ft.shown, ft.total, "files"), at.filter.Active() && ft.shown == 0)
		}),
	)
}

func (v *CommitView) foldAllUnder(wt core.ID, prefix string, fold bool) {
	if !fold {
		if prefix == "" {
			delete(v.folded, wt)
		}
		for k := range v.folded[wt] {
			if prefix != "" && strings.HasPrefix(k, prefix) {
				v.setFolded(wt, k, false)
			}
		}
		for _, r := range v.Rows {
			if r.openKey != "" && strings.HasPrefix(r.Id, prefix) && !strings.HasPrefix(r.Id, "hidden") && !strings.HasSuffix(r.Id, ":hidden") {
				v.setFolded(wt, r.openKey, true)
			}
		}
		return
	}
	for _, r := range v.Rows {
		if !strings.HasPrefix(r.Id, prefix) {
			continue
		}
		switch {
		case r.openKey != "":
			v.setFolded(wt, r.openKey, false)
		case r.Kind == rowDir:
			v.setFolded(wt, r.Id, true)
		}
	}
}
