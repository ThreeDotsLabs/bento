package windowview

import (
	"image"

	"gioui.org/layout"
	"gioui.org/unit"
)

const ovRow2 unit.Dp = 24

type OvFit struct {
	Compact, Two bool
	Fixed, Acc   int
	WasCompact   bool
}

func (f *OvFit) Decide(room, words, drop int) (changed bool) {
	whole := f.Fixed
	if f.WasCompact {
		whole += drop
	}
	compact, two := false, false
	switch {
	case f.Fixed == 0 || whole+words <= room:
	case whole-drop+words <= room:
		compact = true
	default:
		compact, two = true, true
	}
	changed = compact != f.Compact || two != f.Two
	f.Compact, f.Two, f.Acc = compact, two, 0
	return changed
}

func (f *OvFit) Done() { f.Fixed, f.WasCompact = f.Acc, f.Compact }

func (f *OvFit) rigid(w layout.Widget) layout.FlexChild {
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = 0
		gtx.Constraints.Max.X = 1 << 20
		dims := w(gtx)
		f.Acc += dims.Size.X
		return dims
	})
}

func (f *OvFit) space(dp unit.Dp) layout.FlexChild {
	return f.rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: image.Pt(gtx.Dp(dp), 0)}
	})
}

func (f *OvFit) height(gtx layout.Context, first unit.Dp) int {
	if f.Two {
		return gtx.Dp(first + ovRow2)
	}
	return gtx.Dp(first)
}
