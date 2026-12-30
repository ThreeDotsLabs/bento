package shipview

import (
	"fmt"
	"image"
	"image/color"

	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (v *PullsView) layoutReview(u *ShipView, gtx layout.Context, wt core.Worktree, src uiview.FileSource, d forge.Detail, head, body, foot layout.Widget) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(head),
		layout.Rigid(kit.Hline(theme.Border)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if src.Branch && !v.hasCommitsRow() {
				return layout.Dimensions{}
			}
			return v.layoutCommits(u, gtx, wt, src, d)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !src.Branch {
				return layout.Dimensions{}
			}
			return v.listSwitch(u, gtx, wt)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.filesRow(u, gtx) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.progress(u, gtx) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.filterRow(u, gtx) }),
		layout.Rigid(kit.Hline(theme.Border)),
		layout.Flexed(1, body),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.filterFoot(u, gtx) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			row := &u.ShipBatchWidgets().PullsRow
			if v.Branch {
				row = &u.ShipBatchWidgets().BranchRow
			}
			return u.BatchRow(gtx, wt, row, v.id()+":batch")
		}),
		layout.Rigid(foot),
	)
}

func gridLead(gtx layout.Context, id string, chevron layout.Widget, icon layout.Widget) layout.Dimensions {
	cell := func(label string, w layout.Widget) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			side := gtx.Dp(theme.IconToolbar)
			gtx.Constraints = layout.Exact(image.Pt(side, side))
			if w == nil {
				return layout.Dimensions{Size: gtx.Constraints.Min}
			}
			if label != "" {
				return kit.LabelledBox(label, func(gtx layout.Context) layout.Dimensions { return layout.Center.Layout(gtx, w) })(gtx)
			}
			return layout.Center.Layout(gtx, w)
		})
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		cell("chevron:"+id, chevron), cell("", icon), kit.Hspace(theme.PadSmall))
}

func gridInset(depth int) unit.Dp { return theme.PadSmall + unit.Dp(depth)*theme.Indent }

func (v *PullsView) filesRow(u *ShipView, gtx layout.Context) layout.Dimensions {
	if v.total == 0 {
		return layout.Dimensions{}
	}
	id := v.id()
	return layout.Inset{Left: theme.Pad, Right: theme.Pad, Top: theme.PadSmall, Bottom: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.sortSegments(gtx, &v.sortImportance, &v.sortPath, id+":sort-importance", id+":sort-path", "Importance", "Path", v.byImportance(u))
			}),
			layout.Flexed(1, layout.Spacer{}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				on := u.State().Settings.PRTree
				kind := kit.ButtonPlain
				if on {
					kind = kit.ButtonTintOpen
				}
				return u.ButtonWith(gtx, &v.tree, id+":tree", kind, kit.ButtonSmall, func(ink color.NRGBA) layout.Widget {
					label := u.ButtonLabel(kit.ButtonSmall, "Tree")(ink)
					return func(gtx layout.Context) layout.Dimensions {
						semantic.SelectedOp(on).Add(gtx.Ops)
						return label(gtx)
					}
				})
			}),
			kit.Hspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.hideButton(u, gtx) }),
		)
	})
}

type hideMenu struct {
	click widget.Clickable
	menu  menus.Menu
}

func (v *PullsView) hideButton(u *ShipView, gtx layout.Context) layout.Dimensions {
	m := &v.hideMenu
	m.menu.Area.Activation = pointer.ButtonPrimary
	m.menu.Area.AbsolutePosition = true
	m.click.Clicked(gtx)
	h := u.State().Settings.PRHide()
	n := v.hidden.Total()
	label := "Hide"
	if n > 0 {
		label = fmt.Sprintf("Hide %d", n)
	}
	id := v.id() + ":hide"
	return m.menu.LayoutLazy(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
		button := func(gtx layout.Context) layout.Dimensions {
			return u.ButtonWith(gtx, &m.click, id, kit.ButtonPlain, kit.ButtonSmall, func(ink color.NRGBA) layout.Widget {
				return func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(kit.LabelledBox(fmt.Sprintf("%s:%d", id, n), u.ButtonLabel(kit.ButtonSmall, label)(ink))),
						kit.Hspace(2),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return kit.SmallIconColour(gtx, u.Icons().Expanded, theme.IconChevron, ink)
						}),
					)
				}
			})
		}
		if n == 0 {
			return button(gtx)
		}
		return u.TextTip(gtx, id, kit.Plural(n, "hidden file", "hidden files"), button)
	}, func() []menus.MenuItem {
		var items []menus.MenuItem
		for _, k := range uiview.HideChipKinds {
			on := uiview.Hides(h, k.Kind)
			items = append(items, menus.MenuItem{Id: "hide-" + k.ID, Label: k.Name, Hint: kit.Plural(v.hideOf[k.Kind], "file", "files"), Ticked: on, Action: func() { u.setPRHide(k.Kind, !on) }})
		}
		return items
	})
}
