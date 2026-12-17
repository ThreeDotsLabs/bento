package kit

import (
	"image"
	"image/color"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

func (u *Kit) MiddleCutLabel(gtx layout.Context, f font.Font, size unit.Sp, ink color.NRGBA, text string) layout.Dimensions {
	room := gtx.Constraints.Max.X
	measure := func(s string) int {
		m := op.Record(gtx.Ops)
		mg := gtx
		mg.Constraints = layout.Constraints{Max: image.Pt(1<<20, gtx.Constraints.Max.Y)}
		l := u.Label(f, size, ink, s)
		l.MaxLines = 1
		w := l.Layout(mg).Size.X
		m.Stop()
		return w
	}
	shown := text
	if r := []rune(text); measure(text) > room && len(r) > 2 {
		lo, hi := 0, len(r)-1
		for lo < hi {
			mid := (lo + hi + 1) / 2
			if measure(cutMiddle(r, mid)) <= room {
				lo = mid
			} else {
				hi = mid - 1
			}
		}
		shown = cutMiddle(r, lo)
	}
	l := u.Label(f, size, ink, shown)
	l.MaxLines = 1
	return l.Layout(gtx)
}

func cutMiddle(r []rune, n int) string {
	head := (n + 1) / 2
	tail := n - head
	return string(r[:head]) + "…" + string(r[len(r)-tail:])
}
