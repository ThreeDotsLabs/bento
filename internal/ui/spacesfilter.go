package ui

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
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const spacesNamesKey = "spaces-names"

const treeFilterHeight unit.Dp = 34

var spacesChipKinds = [...]struct {
	kind            core.WorktreeKind
	id, menu, short string
}{
	{core.WorktreeMerged, "merged", "Merged", "merged"},
	{core.WorktreeNoAgents, "no-agents", "Without Agents", "without agents"},
}

type spacesFilterView struct {
	hide     widget.Clickable
	hideMenu menu
	hideTip  tooltip
	search   widget.Clickable
}

func hiddenSel(space core.ID) string { return "hidden:" + string(space) }

func isHiddenSel(sel string) bool { return strings.HasPrefix(sel, "hidden:") }

func (u *UI) toggleHidden(space core.ID, open bool) {
	if u.hiddenOpen == nil {
		u.hiddenOpen = map[core.ID]bool{}
	}
	u.hiddenOpen[space] = open
}

func (u *UI) namesFilter() *treeFilter {
	f := u.treeFilterFor(spacesNamesKey)
	f.hint, f.noun = "Filter worktrees", "worktree"
	return f
}

func (u *UI) worktreeKind(kinds *core.WorktreeKinds, id core.ID) core.WorktreeKind {
	f, ok := u.freshnessOf(id)
	return kinds.Kind(id, ok && f.State() == core.FreshMerged)
}

func (u *UI) spacesHides(k core.WorktreeKind) bool {
	f := u.state.Settings.Freshness
	return k == core.WorktreeMerged && f.HideMerged || k == core.WorktreeNoAgents && f.HideNoAgents
}

func worktreePath(sp *core.Space, wt *core.Worktree) string {
	return sp.Name + "/" + wt.DisplayName()
}

func (f *treeFilter) spaceMarks(path, space string) []int {
	if !f.active() || !f.match(path) {
		return nil
	}
	var out []int
	for _, p := range f.hits[path] {
		if p < len(space) {
			out = append(out, p)
		}
	}
	return out
}

func (u *UI) spacesChipCounts() (n [2]int) {
	kinds := &u.spaces.kinds
	kinds.Build(u.state)
	for _, sp := range u.state.Spaces {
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

func (v *spacesFilterView) update(u *UI, gtx layout.Context) {
	if v.search.Clicked(gtx) {
		f := u.namesFilter()
		if f.open {
			f.close()
		} else {
			f.show()
			u.focusToolWindow(gtx, twSpaces)
		}
	}
}

func (v *spacesFilterView) hideButton(u *UI, gtx layout.Context, size unit.Dp) layout.Dimensions {
	v.hideMenu.area.Activation = pointer.ButtonPrimary
	v.hideMenu.area.AbsolutePosition = true
	v.hide.Clicked(gtx)
	counts := u.spacesChipCounts()
	var items []menuItem
	lit, tip := false, ""
	for i, k := range spacesChipKinds {
		on := u.spacesHides(k.kind)
		if on {
			lit = true
			if tip != "" {
				tip += ", "
			}
			tip += fmt.Sprintf("%d %s", counts[i], k.short)
		}
		items = append(items, menuItem{id: "spaces-hide-" + k.id, label: "Hide " + k.menu, hint: plural(counts[i], "worktree", "worktrees"), ticked: on, action: func() {
			if k.kind == core.WorktreeMerged {
				u.sink.Push(core.SetHideMergedWorktrees{On: !on})
			} else {
				u.sink.Push(core.SetHideIdleWorktrees{On: !on})
			}
		}})
	}
	if tip == "" {
		tip = "Hide worktrees"
	} else {
		tip = "Hidden: " + tip
	}
	return v.hideMenu.layout(u, gtx, func(gtx layout.Context) layout.Dimensions {
		dims := u.hoverArea(gtx, &v.hideTip, func(gtx layout.Context) layout.Dimensions {
			return u.iconButton(gtx, &v.hide, "spaces:hide", u.icons.filter, lit || v.hideMenu.area.Active(), size)
		})
		if v.hideTip.showing(gtx.Now) && !v.hideMenu.area.Active() && u.modal() == "" {
			u.tooltipBox(gtx, "tooltip:spaces:hide", dims.Size, tipBelow, 260, u.label(theme.FontUI, theme.TextSizeSmall, theme.Text, tip).Layout)
		}
		return dims
	}, items)
}

func (u *UI) spacesKindIcon(k core.WorktreeKind) *widget.Icon {
	if k == core.WorktreeMerged {
		return u.icons.pr
	}
	return u.icons.agents
}

func (v *spacesView) toolbar(u *UI, gtx layout.Context) layout.Dimensions {
	fv := &v.filter
	fv.update(u, gtx)
	const button = 24
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if len(u.state.Spaces) == 0 {
				return layout.Dimensions{}
			}
			return fv.hideButton(u, gtx, button)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.actionTip(gtx, "spaces:filter", "Filter Worktrees", keymap.FilterFiles, tipBelow, func(gtx layout.Context) layout.Dimensions {
				return u.iconButton(gtx, &fv.search, "spaces:filter", u.icons.search, u.namesFilter().open, button)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.actionTip(gtx, "spaces:new", "", keymap.NewSpace, tipBelow, func(gtx layout.Context) layout.Dimensions {
				return u.iconButton(gtx, &v.newSpace, "spaces:new", u.icons.add, false, button)
			})
		}),
	)
}

func (u *UI) namesFilterInput(gtx layout.Context) {
	f := u.namesFilter()
	u.treeFilterInput(gtx, f, treeFilterNav{
		step: func(n int) { u.stepWorktreeMatch(n) },
		open: func() {
			if !u.stepWorktreeMatch(0) {
				return
			}
			if u.overviewOpen() {
				if sp, wt := u.spacesChosen(); sp != nil {
					u.spacesGo(sp, wt)
				}
			}
			f.close()
			f.blur = false
			u.focusArea = areaPane
			u.refocus = true
		},
	})
}

func (u *UI) stepWorktreeMatch(step int) bool {
	rows := u.spaces.rows(u)
	var at []int
	cur := -1
	_, chosen := u.spacesAt()
	for i, r := range rows {
		if r.worktree == nil || r.file != nil || r.worktree.Removing {
			continue
		}
		if r.worktree.ID == chosen {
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
	if next != cur || !u.spacesSelWorktree {
		u.selectTreeRow(rows[at[next]])
	}
	return true
}

func (u *UI) namesCount(f *treeFilter) (text string, none bool) {
	if !f.active() {
		return "", false
	}
	shown, total := 0, 0
	for i := range u.state.Spaces {
		sp := &u.state.Spaces[i]
		for j := range sp.Worktrees {
			total++
			if f.match(worktreePath(sp, &sp.Worktrees[j])) {
				shown++
			}
		}
	}
	return filterCount(shown, total, "worktrees"), shown == 0
}

func (v *spacesView) layoutHiddenRow(u *UI, gtx layout.Context, r treeRow) layout.Dimensions {
	st := u.row(r.space.ID + ":hidden")
	if st.click.Clicked(gtx) {
		u.toggleHidden(r.space.ID, !r.hiddenOpen)
		u.spacesSelFile = hiddenSel(r.space.ID)
		u.focusToolWindow(gtx, twSpaces)
	}
	selected := u.spacesSelFile == hiddenSel(r.space.ID)
	chevron := u.icons.collapsed
	if r.hiddenOpen {
		chevron = u.icons.expanded
	}
	count := hiddenLabel(int(r.n), int(r.of), r.filtered, "worktree", "worktrees")
	return u.clickRowIn(gtx, &st.click, "spaces-hidden:"+r.space.Name, selected, areaSpaces, theme.RowHeight, func(gtx layout.Context) layout.Dimensions {
		semantic.SelectedOp(selected).Add(gtx.Ops)
		return layout.Inset{Left: theme.PadSmall + theme.Indent, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return smallIcon(gtx, chevron, theme.IconChevron) }),
				hspace(theme.PadSmall),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return smallIconColour(gtx, u.icons.eyeOff, 12, theme.TextFaint)
				}),
				hspace(theme.PadSmall),
				layout.Rigid(u.label(theme.FontUIMedium, theme.TextSize, theme.TextDim, "Hidden").Layout),
				hspace(theme.PadSmall),
				layout.Flexed(1, labelledBox(fmt.Sprintf("spaces-hidden:%s:%s", r.space.Name, hiddenID(int(r.n), int(r.of), r.filtered)), u.label(theme.FontUI, theme.TextSize, theme.TextDim, count).Layout)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if r.hiddenOpen || r.dirty == 0 {
						return layout.Dimensions{}
					}
					return u.dirtyCountTip(gtx, "dirty-hidden:"+r.space.Name, core.Dirty{Known: true, Files: int(r.dirty)}.Label(), plural(int(r.dirty), "file", "files")+" not committed in the hidden worktrees")
				}),
			)
		})
	})
}

func (v *spacesView) layoutHiddenReason(u *UI, gtx layout.Context, r treeRow) layout.Dimensions {
	id, name, colour := "no-agents", "No agents", color.NRGBA(theme.TextFaint)
	merged := r.reason == core.WorktreeMerged
	if merged {
		id, name, colour = "merged", "Merged", theme.PRMerged
	}
	st := u.row(r.space.ID + ":hidden:" + core.ID(id))
	if merged && st.extra.Clicked(gtx) {
		u.confirmRemoveMerged(*r.space)
	}
	count := hiddenLabel(int(r.n), int(r.of), r.filtered, "worktree", "worktrees")
	return layout.Inset{Left: theme.Indent*2 + theme.PadSmall, Right: theme.Pad, Top: 2, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return smallIconColour(gtx, u.spacesKindIcon(r.reason), 12, colour)
			}),
			hspace(theme.PadSmall),
			layout.Rigid(u.area(fmt.Sprintf("spaces-hidden:%s:%s", r.space.Name, id), u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, name).Layout)),
			hspace(theme.PadSmall),
			layout.Flexed(1, labelledBox(fmt.Sprintf("spaces-hidden:%s:%s:%s", r.space.Name, id, hiddenID(int(r.n), int(r.of), r.filtered)), u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, count).Layout)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !merged {
					return layout.Dimensions{}
				}
				return u.link(gtx, &st.extra, "fresh:remove-merged:"+r.space.Name, "Remove all…")
			}),
		)
	})
}
