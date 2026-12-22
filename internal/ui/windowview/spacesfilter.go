package windowview

import (
	"fmt"
	"image/color"
	"strings"

	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const TreeFilterHeight unit.Dp = 34

var spacesChipKinds = [...]struct {
	kind            core.WorktreeKind
	id, menu, short string
}{
	{core.WorktreeMerged, "merged", "Merged", "merged"},
	{core.WorktreeNoAgents, "no-agents", "Without Agents", "without agents"},
}

type spacesFilterView struct {
	hide     widget.Clickable
	hideMenu menus.Menu
	hideTip  kit.Tooltip
	search   kit.ActionClick
}

func HiddenSel(space core.ID) string { return "hidden:" + string(space) }

const ScratchSelPrefix = "scratch:"

const ScratchesSel = "scratches:"

func IsHiddenSel(sel string) bool { return strings.HasPrefix(sel, "hidden:") }

func (u *WindowView) ToggleHidden(space core.ID, open bool) {
	if u.HiddenOpen == nil {
		u.HiddenOpen = map[core.ID]bool{}
	}
	u.HiddenOpen[space] = open
}

func (u *WindowView) NamesFilter() *uiview.TreeFilter {
	f := u.TreeFilterFor(uiview.SpacesNamesKey)
	f.Hint, f.Noun = "Filter worktrees", "worktree"
	return f
}

func (u *WindowView) worktreeKind(kinds *core.WorktreeKinds, id core.ID) core.WorktreeKind {
	f, ok := u.FreshnessOf(id)
	return kinds.Kind(id, ok && f.State() == core.FreshMerged)
}

func (u *WindowView) spacesHides(k core.WorktreeKind) bool {
	f := u.State().Settings.Freshness
	return k == core.WorktreeMerged && f.HideMerged || k == core.WorktreeNoAgents && f.HideNoAgents
}

func (u *WindowView) spacesChipCounts() (n [2]int) {
	kinds := &u.Spaces.kinds
	kinds.Build(u.State())
	for _, sp := range u.State().Spaces {
		for _, wt := range sp.Worktrees {
			switch u.worktreeKind(kinds, wt.ID) {
			case core.WorktreeMerged:
				n[0]++
			case core.WorktreeNoAgents:
				n[1]++
			}
		}
	}
	return n
}

func (v *spacesFilterView) update(u *WindowView, gtx layout.Context) {
	if v.search.Clicked(gtx) {
		u.ShareClick(keymap.FilterFiles)
		f := u.NamesFilter()
		if f.Open {
			f.Close()
		} else {
			f.Show()
			u.FocusToolWindow(gtx, uiview.TwSpaces)
		}
	}
}

func (v *spacesFilterView) hideButton(u *WindowView, gtx layout.Context, size unit.Dp) layout.Dimensions {
	v.hideMenu.Area.Activation = pointer.ButtonPrimary
	v.hideMenu.Area.AbsolutePosition = true
	v.hide.Clicked(gtx)
	lit := false
	for _, k := range spacesChipKinds {
		lit = lit || u.spacesHides(k.kind)
	}
	items := func() []menus.MenuItem {
		counts := u.spacesChipCounts()
		var items []menus.MenuItem
		for i, k := range spacesChipKinds {
			on := u.spacesHides(k.kind)
			items = append(items, menus.MenuItem{Id: "spaces-hide-" + k.id, Label: "Hide " + k.menu, Hint: kit.Plural(counts[i], "worktree", "worktrees"), Ticked: on, Action: func() {
				if k.kind == core.WorktreeMerged {
					u.Sink().Push(core.SetHideMergedWorktrees{On: !on})
				} else {
					u.Sink().Push(core.SetHideIdleWorktrees{On: !on})
				}
			}})
		}
		return items
	}
	return v.hideMenu.LayoutLazy(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
		dims := u.HoverArea(gtx, &v.hideTip, func(gtx layout.Context) layout.Dimensions {
			return u.IconButton(gtx, &v.hide, "spaces:hide", u.Icons().Filter, lit || v.hideMenu.Area.Active(), size)
		})
		if v.hideTip.Showing(gtx.Now) && !v.hideMenu.Area.Active() && u.Modal() == "" {
			u.TooltipBox(gtx, "tooltip:spaces:hide", dims.Size, kit.TipBelow, 260, u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, u.spacesHideTip()).Layout)
		}
		return dims
	}, items)
}

func (u *WindowView) spacesHideTip() string {
	counts := u.spacesChipCounts()
	tip := ""
	for i, k := range spacesChipKinds {
		if !u.spacesHides(k.kind) {
			continue
		}
		if tip != "" {
			tip += ", "
		}
		tip += fmt.Sprintf("%d %s", counts[i], k.short)
	}
	if tip == "" {
		return "Hide worktrees"
	}
	return "Hidden: " + tip
}

func (u *WindowView) spacesKindIcon(k core.WorktreeKind) *widget.Icon {
	if k == core.WorktreeMerged {
		return u.Icons().Pr
	}
	return u.Icons().Agents
}

func (v *SpacesView) toolbar(u *WindowView, gtx layout.Context) layout.Dimensions {
	fv := &v.filter
	fv.update(u, gtx)
	const button = 24
	if v.expandAll.Clicked(gtx) {
		u.ShareClick(keymap.ExpandAll)
		u.Sink().Push(core.SetSpacesCollapsed{Collapsed: false})
	}
	if v.collapseAll.Clicked(gtx) {
		u.ShareClick(keymap.CollapseAll)
		u.Sink().Push(core.SetSpacesCollapsed{Collapsed: true})
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if len(u.State().Spaces) == 0 {
				return layout.Dimensions{}
			}
			return u.FoldAllButtons(gtx, u.Icons(), "spaces", &v.expandAll, &v.collapseAll, button)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if len(u.State().Spaces) == 0 {
				return layout.Dimensions{}
			}
			return fv.hideButton(u, gtx, button)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if len(u.State().Spaces) == 0 {
				return layout.Dimensions{}
			}
			return v.locateButton(u, gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.ButtonTip(gtx, "spaces:filter", "Filter Worktrees", &fv.search, keymap.FilterFiles, kit.TipBelow, func(gtx layout.Context) layout.Dimensions {
				return u.IconButton(gtx, &fv.search.Clickable, "spaces:filter", u.Icons().Search, u.NamesFilter().Open, button)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.ButtonTip(gtx, "spaces:new", "", &v.newSpace, keymap.NewSpace, kit.TipBelow, func(gtx layout.Context) layout.Dimensions {
				return u.IconButton(gtx, &v.newSpace.Clickable, "spaces:new", u.Icons().Add, false, button)
			})
		}),
	)
}

func (u *WindowView) namesFilterInput(gtx layout.Context) {
	f := u.NamesFilter()
	u.TreeFilterInput(gtx, f, uiview.TreeFilterNav{
		Step: func(n int) { u.stepWorktreeMatch(n) },
		Open: func() {
			if !u.stepWorktreeMatch(0) {
				return
			}
			if u.OverviewOpen() {
				if sp, wt := u.SpacesChosen(); sp != nil {
					u.SpacesGo(sp, wt)
				}
			}
			f.Close()
			f.Blur = false
			u.SetFocusArea(uiview.AreaPane)
			u.SetRefocus()
		},
	})
}

func (u *WindowView) stepWorktreeMatch(step int) bool {
	rows := u.Spaces.Rows(u)
	var at []int
	cur := -1
	_, chosen := u.SpacesAt()
	for i, r := range rows {
		if r.Worktree == nil || r.File != nil || r.Said || r.Worktree.Removing {
			continue
		}
		if r.Worktree.ID == chosen {
			cur = len(at)
		}
		at = append(at, i)
	}
	if len(at) == 0 {
		return false
	}
	next := cur + step
	if cur < 0 {
		next = 0
		if step < 0 {
			next = len(at) - 1
		}
	}
	next = min(max(next, 0), len(at)-1)
	if next != cur || !u.SpacesSelWorktree {
		u.SelectTreeRow(rows[at[next]])
	}
	return true
}

func (u *WindowView) namesCount(f *uiview.TreeFilter) (text string, none bool) {
	if !f.Active() {
		return "", false
	}
	shown, total := 0, 0
	for i := range u.State().Spaces {
		sp := &u.State().Spaces[i]
		for j := range sp.Worktrees {
			total++
			if f.Match(uiview.WorktreePath(sp, &sp.Worktrees[j])) {
				shown++
			}
		}
	}
	return uiview.FilterCount(shown, total, "worktrees"), shown == 0
}

const (
	hiddenEye     unit.Dp = 12
	hiddenEyeLeft         = treeChildDotLeft + theme.Dot/2 - hiddenEye/2
)

func (v *SpacesView) layoutHiddenRow(u *WindowView, gtx layout.Context, r uiview.TreeRow) layout.Dimensions {
	st := u.Row(r.Space.ID + ":hidden")
	if st.Click.Clicked(gtx) {
		u.ToggleHidden(r.Space.ID, !r.HiddenOpen)
		u.SpacesSelFile = HiddenSel(r.Space.ID)
		u.FocusToolWindow(gtx, uiview.TwSpaces)
	}
	selected := u.SpacesSelFile == HiddenSel(r.Space.ID)
	chevron := u.Icons().Collapsed
	if r.HiddenOpen {
		chevron = u.Icons().Expanded
	}
	count := uiview.HiddenLabel(int(r.N), int(r.Of), r.Filtered, "worktree", "worktrees")
	return u.ClickRowInAt(gtx, &st.Click, "spaces-hidden:"+r.Space.Name, selected, u.FocusArea() == uiview.AreaSpaces, theme.RowHeight, func(gtx layout.Context) layout.Dimensions {
		semantic.SelectedOp(selected).Add(gtx.Ops)
		return layout.Inset{Left: hiddenEyeLeft, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return kit.SmallIconColour(gtx, u.Icons().EyeOff, hiddenEye, theme.TextFaint)
				}),
				kit.Hspace(treeNameLeft-hiddenEyeLeft-hiddenEye),
				layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSize, kit.RowInk(gtx, theme.TextDim), "Hidden").Layout),
				kit.Hspace(theme.PadSmall),
				layout.Flexed(1, kit.LabelledBox(fmt.Sprintf("spaces-hidden:%s:%s", r.Space.Name, hiddenID(int(r.N), int(r.Of), r.Filtered)), u.Label(theme.FontUI, theme.TextSize, kit.RowInk(gtx, theme.TextDim), count).Layout)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if r.HiddenOpen || r.Dirty == 0 {
						return layout.Dimensions{}
					}
					return u.DirtyCountTip(gtx, "dirty-hidden:"+r.Space.Name, kit.Plural(int(r.Dirty), "file", "files")+" not committed in the hidden worktrees")
				}),
				kit.Hspace(theme.PadSmall),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return uiview.SmallIcon(gtx, chevron, theme.IconChevron) }),
			)
		})
	})
}

func (v *SpacesView) layoutHiddenReason(u *WindowView, gtx layout.Context, r uiview.TreeRow) layout.Dimensions {
	id, name, colour := "no-agents", "No agents", color.NRGBA(theme.TextFaint)
	merged := r.Reason == core.WorktreeMerged
	if merged {
		id, name, colour = "merged", "Merged", theme.PRMerged
	}
	st := u.Row(r.Space.ID + ":hidden:" + core.ID(id))
	if merged && st.Extra.Clicked(gtx) {
		u.ConfirmRemoveMerged(*r.Space)
	}
	count := uiview.HiddenLabel(int(r.N), int(r.Of), r.Filtered, "worktree", "worktrees")
	return layout.Inset{Left: hiddenEyeLeft + theme.Indent, Right: theme.Pad, Top: 2, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return kit.SmallIconColour(gtx, u.spacesKindIcon(r.Reason), 12, colour)
			}),
			kit.Hspace(theme.PadSmall),
			layout.Rigid(u.Area(fmt.Sprintf("spaces-hidden:%s:%s", r.Space.Name, id), u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, name).Layout)),
			kit.Hspace(theme.PadSmall),
			layout.Flexed(1, kit.LabelledBox(fmt.Sprintf("spaces-hidden:%s:%s:%s", r.Space.Name, id, hiddenID(int(r.N), int(r.Of), r.Filtered)), u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, count).Layout)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !merged {
					return layout.Dimensions{}
				}
				return u.Link(gtx, &st.Extra, "fresh:remove-merged:"+r.Space.Name, "Remove all…")
			}),
		)
	})
}
