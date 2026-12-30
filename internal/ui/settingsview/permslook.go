package settingsview

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const (
	permsPaneGap    unit.Dp = 16
	permsPaneGutter unit.Dp = 20
)

func permRowPadY(k uiview.PermElemKind) unit.Dp {
	if k == ElemTool {
		return 6
	}
	return lookRowPadY
}

func permFamily(k uiview.PermElemKind) int {
	switch k {
	case ElemDefault, ElemAll, ElemGroup, ElemTool, elemToolsMore:
		return 1
	case elemWho:
		return 2
	case elemList:
		return 3
	case elemGrant:
		return 4
	case elemChangesRow, elemChangesMore:
		return 5
	case elemAlwaysHead, elemAlways:
		return 6
	}
	return 0
}

func permWells(elems []uiview.PermElem) []int {
	wells := make([]int, len(elems))
	n := 0
	for i, e := range elems {
		f := permFamily(e.Kind)
		if f == 0 {
			continue
		}
		fresh := i == 0 || wells[i-1] == 0 || permFamily(elems[i-1].Kind) != f
		if !fresh {
			prev := elems[i-1].Kind
			fresh = e.Kind == ElemAll || e.Kind == ElemGroup && prev == ElemTool
		}
		if fresh {
			n++
		}
		wells[i] = n
	}
	return wells
}

func permTop(elems []uiview.PermElem, wells []int, i int) unit.Dp {
	e := elems[i]
	if i == 0 {
		return 2
	}
	prev := elems[i-1]
	switch {
	case wells[i] != 0 && wells[i] == wells[i-1]:
		return 0
	case wells[i] != 0:
		if prev.Kind == elemHeading || prev.Kind == elemTitle || prev.Kind == elemLead {
			return 10
		}
		return 12
	case e.Kind == elemHeading:
		if prev.Kind == elemTitle {
			return 14
		}
		return 22
	case (e.Kind == elemNote || e.Kind == elemGets) && wells[i-1] != 0:
		return 8
	}
	return e.Top
}

func permRowPad(gtx layout.Context, indent unit.Dp, w layout.Widget) layout.Dimensions {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return layout.Inset{Left: lookRowPadX + indent, Right: lookRowPadX, Top: lookRowPadY, Bottom: lookRowPadY}.Layout(gtx, w)
}

func permNameCol(gtx layout.Context) int {
	return gtx.Dp(LookLabelColumn + lookRowGap - theme.PadSmall)
}

func (u *SettingsView) permsPanesGrouped(gtx layout.Context, list, pane layout.Widget) layout.Dimensions {
	size := gtx.Constraints.Max
	return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.permsListWell(gtx, image.Pt(gtx.Dp(permsListWidth), size.Y), list)
		}),
		kit.Hspace(permsPaneGap),
		layout.Flexed(1, u.permsPaneInMargin(pane)),
	)
}

func (u *SettingsView) permsListWell(gtx layout.Context, size image.Point, list layout.Widget) layout.Dimensions {
	r := gtx.Dp(theme.RadiusGroup)
	gtx.Constraints = layout.Exact(size)
	kit.FillRoundRect(gtx, size, theme.Surface, r)
	defer clip.UniformRRect(image.Rectangle{Max: size}, r).Push(gtx.Ops).Pop()
	return u.Area("perms-list", func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 6, Bottom: 6}.Layout(gtx, list)
	})(gtx)
}

func (u *SettingsView) permsPaneInMargin(pane layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		g := gtx.Dp(permsPaneGutter)
		gtx.Constraints.Max.X += g
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		d := pane(gtx)
		d.Size.X -= g
		return d
	}
}

func (u *SettingsView) permInWell(gtx layout.Context, part wellPart, keyed bool, w layout.Widget) layout.Dimensions {
	return InWell(gtx, part, func(gtx layout.Context) layout.Dimensions {
		m := op.Record(gtx.Ops)
		dims := w(gtx)
		call := m.Stop()
		if keyed {
			kit.FillRoundRectAt(gtx, kit.GroupRowRect(gtx, dims.Size), kit.GroupChosenFill(true), gtx.Dp(6))
			u.RowFilled()
		}
		call.Add(gtx.Ops)
		return dims
	})
}

func inPage(gtx layout.Context, w layout.Widget) layout.Dimensions {
	return layout.Inset{Right: pageSide - pageWall, Bottom: pageUnder}.Layout(gtx, w)
}

const (
	pageSide   unit.Dp = 24
	pageTop    unit.Dp = 18
	pageNameH  unit.Dp = 28
	pageUnder  unit.Dp = 16
	pageEnd    unit.Dp = 24
	pageWall   unit.Dp = 2
	pageGutter unit.Dp = 12
)
