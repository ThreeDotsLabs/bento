package ui

import (
	"image"

	"gioui.org/layout"
	"gioui.org/unit"
)

const ovRow2 unit.Dp = 24

type ovFit struct {
	compact, two bool
	fixed, acc   int
	wasCompact   bool
}

func (f *ovFit) decide(room, words, drop int) (changed bool) {
	whole := f.fixed
	if f.wasCompact {
		whole += drop
	}
	compact, two := false, false
	switch {
	case f.fixed == 0 || whole+words <= room:
	case whole-drop+words <= room:
		compact = true
	default:
		compact, two = true, true
	}
	changed = compact != f.compact || two != f.two
	f.compact, f.two, f.acc = compact, two, 0
	return changed
}

func (f *ovFit) done() { f.fixed, f.wasCompact = f.acc, f.compact }

func (f *ovFit) rigid(w layout.Widget) layout.FlexChild {
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = 0
		gtx.Constraints.Max.X = 1 << 20
		dims := w(gtx)
		f.acc += dims.Size.X
		return dims
	})
}

func (f *ovFit) space(dp unit.Dp) layout.FlexChild {
	return f.rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: image.Pt(gtx.Dp(dp), 0)}
	})
}

func (f *ovFit) height(gtx layout.Context, first unit.Dp) int {
	if f.two {
		return gtx.Dp(first + ovRow2)
	}
	return gtx.Dp(first)
}
