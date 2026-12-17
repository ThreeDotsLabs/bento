package ui

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/search"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type popupRowLook struct {
	keyWidth    unit.Dp
	key         string
	iconColumn  bool
	spaceColumn bool
}

func (u *UI) popupRow(gtx layout.Context, click *widget.Clickable, id string, selected bool, look popupRowLook, e uiview.SwitcherEntry) layout.Dimensions {
	labelColor, detailColor := theme.Text, theme.TextDim
	if e.Dim {
		labelColor = theme.TextDim
	}
	if e.Warn {
		detailColor = uiview.SbAmber()
	}
	if e.Menu != nil {
		p := &u.popup
		if p.RowMenus == nil {
			p.RowMenus = map[string]*menus.Menu{}
		}
		m := p.RowMenus[id]
		if m == nil {
			m = &menus.Menu{}
			p.RowMenus[id] = m
		}
		plain := e
		plain.Menu = nil
		return m.LayoutLazy(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
			return u.popupRow(gtx, click, id, selected, look, plain)
		}, e.Menu)
	}
	return u.ClickRowKeyed(gtx, click, id, selected, theme.Popup, theme.MenuRowHeight, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 12, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			row := gtx.Constraints.Max.X
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if look.keyWidth == 0 {
						return layout.Dimensions{}
					}
					gtx.Constraints.Min.X = gtx.Dp(look.keyWidth)
					if look.keyWidth == search.SearchKeyColumn {
						gtx.Constraints.Min.X = u.keyColumn(gtx)
					}
					return kit.LabelledBox("number:"+id, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, look.key).Layout)(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.popupRowIcon(gtx, id, look, e, popupRowGround(click, selected))
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if e.File == "" || look.spaceColumn && !e.Dot {
						return layout.Dimensions{}
					}
					return layout.Inset{Right: theme.PadSmall}.Layout(gtx, u.FileIcon(id, e.File, theme.IconInline))
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return u.popupRowName(gtx, id, e, labelColor)
				}),
				kit.Hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if look.spaceColumn {
						gtx.Constraints.Max.X -= gtx.Dp(kit.SpaceTileSide + theme.Pad)
					}
					gtx.Constraints.Max.X = max(0, min(gtx.Constraints.Max.X, row*detailShare/100))
					gtx.Constraints.Min.X = 0
					return kit.LabelledBox("detail:"+id, uiview.MarkedLabel(u.Label(theme.FontUI, theme.TextSizeSmall, detailColor, e.Detail), e.DetailMarks))(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !look.spaceColumn {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						if e.Space == "" {
							return layout.Dimensions{Size: image.Pt(gtx.Dp(kit.SpaceTileSide), 0)}
						}
						return kit.LabelledBox("space-tile:"+id+":"+e.Space, func(gtx layout.Context) layout.Dimensions { return u.SpaceTile(gtx, e.Space) })(gtx)
					})
				}),
			)
		})
	})
}

const detailShare = 60

func (u *UI) popupRowIcon(gtx layout.Context, id string, look popupRowLook, e uiview.SwitcherEntry, ground color.NRGBA) layout.Dimensions {
	if !e.Dot && e.Tile == nil && e.Glyph == nil && e.Strip == nil && e.Path == "" && !look.iconColumn && !look.spaceColumn {
		return layout.Dimensions{}
	}
	return layout.Inset{Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		side := gtx.Dp(theme.IconInline)
		slot := side
		if look.spaceColumn || look.iconColumn || e.Tile != nil {
			slot = max(slot, gtx.Dp(programTileSide))
		}
		gtx.Constraints = layout.Exact(image.Pt(slot, slot))
		if e.Tile != nil {
			return u.popupRowTile(gtx, id, e, ground)
		}
		return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(image.Pt(side, side))
			switch {
			case e.Strip != nil:
				return kit.LabelledBox("icon:"+id, func(gtx layout.Context) layout.Dimensions {
					return e.Strip(&u.icons, gtx, theme.TextDim)
				})(gtx)
			case e.Glyph != nil:
				return glyphWidget("icon:"+id, *e.Glyph, side)(gtx)
			case e.Path != "":
				return u.FileIcon(id, e.Path, theme.IconInline)(gtx)
			case look.spaceColumn && e.File != "" && !e.Dot:
				return u.FileIcon(id, e.File, theme.IconInline)(gtx)
			case e.Dot:
				return layout.Center.Layout(gtx, kit.LabelledBox("dot:"+id+":"+dotLabel(e), u.DotWidget(e.Status, e.NoAgent)))
			}
			return layout.Dimensions{Size: gtx.Constraints.Min}
		})
	})
}

func (u *UI) popupRowName(gtx layout.Context, id string, e uiview.SwitcherEntry, ink kit.Colour) layout.Dimensions {
	width := gtx.Constraints.Max.X
	gtx.Constraints.Min = image.Point{}
	m := op.Record(gtx.Ops)
	mark := layout.Dimensions{}
	if _, _, _, ok := shellMarkGlyph(e.Shell); ok {
		mark = layout.Inset{Left: theme.PadSmall}.Layout(gtx, u.shellMarkWidget("recent-shell", e.Id, e.Shell))
	}
	markCall := m.Stop()
	ngtx := gtx
	ngtx.Constraints.Max.X = max(width-mark.Size.X, 0)
	m = op.Record(gtx.Ops)
	label := uiview.MarkedLabel(u.Label(theme.FontUI, theme.TextSize, ink, e.Label), e.LabelMarks)
	if e.Path != "" {
		label = u.fileName(id, e.Path, e.LabelMarks)
	}
	name := kit.LabelBox(ngtx, "name:"+id, label)
	nameCall := m.Stop()
	h := max(name.Size.Y, mark.Size.Y)
	place := func(call op.CallOp, y int, x int) {
		defer op.Offset(image.Pt(x, y)).Push(gtx.Ops).Pop()
		call.Add(gtx.Ops)
	}
	place(nameCall, (h-name.Size.Y)/2, 0)
	place(markCall, (h-mark.Size.Y)/2, name.Size.X)
	return layout.Dimensions{Size: image.Pt(width, h), Baseline: name.Baseline + h - name.Size.Y - (h-name.Size.Y)/2}
}

func (u *UI) popupRowTile(gtx layout.Context, id string, e uiview.SwitcherEntry, ground color.NRGBA) layout.Dimensions {
	t := *e.Tile
	return kit.LabelledBox("tile:"+id+":"+t.Name(), func(gtx layout.Context) layout.Dimensions {
		draw := func(gtx layout.Context) layout.Dimensions {
			dot := kit.LabelledBox("dot:"+id+":"+dotLabel(e), u.DotWidget(e.Status, e.NoAgent))
			return u.programTile(gtx, "", t, ground, dot)
		}
		if !e.Dim {
			return draw(gtx)
		}
		defer paint.PushOpacity(gtx.Ops, closedTileOpacity).Pop()
		return draw(gtx)
	})(gtx)
}

const closedTileOpacity = 0.45

func popupRowGround(click *widget.Clickable, selected bool) color.NRGBA {
	switch {
	case selected:
		return kit.ChosenFill(theme.Popup, true)
	case click.Hovered():
		return theme.Hover
	}
	return theme.Popup
}
