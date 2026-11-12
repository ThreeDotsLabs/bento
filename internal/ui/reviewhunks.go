package ui

import (
	"fmt"
	"image"
	"slices"
	"strings"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (v *diffPane) markKey(wt core.Worktree, sel string, carry bool) string {
	switch {
	case v.branch:
		return branchFileKey(sel)
	case v.pr > 0:
		key := prFileKey(v.pr, sel)
		if _, ok := wt.Review.MarkFor(key); !ok && carry {
			return branchFileKey(sel)
		}
		return key
	}
	return sel
}

func (v *diffPane) ownMarkKey(sel string) string {
	switch {
	case v.branch:
		return branchFileKey(sel)
	case v.pr > 0:
		return prFileKey(v.pr, sel)
	}
	return sel
}

func (v *diffPane) hunksFor(wt core.ID, key string) []string {
	if v.wt != wt || v.path == "" || v.ownMarkKey(v.path) != key || len(v.diff.Hunks) == 0 {
		return nil
	}
	ids := make([]string, len(v.diff.Hunks))
	for i, h := range v.diff.Hunks {
		ids[i] = h.ID
	}
	return ids
}

func (v *diffPane) updateFresh(u *UI, wt core.Worktree, sel string, mark core.MarkState) {
	v.fresh, v.freshCount = nil, 0
	if mark != core.Stale {
		return
	}
	carry := false
	if v.pr > 0 && u.pulls != nil {
		if pr, ok := u.pulls.PRForBranch(wt.ID); ok && pr.Number == v.pr {
			carry = true
		}
	}
	m, ok := wt.Review.MarkFor(v.markKey(wt, sel, carry))
	if !ok || len(m.Hunks) == 0 {
		return
	}
	v.fresh = make([]bool, len(v.diff.Hunks))
	for i, h := range v.diff.Hunks {
		if !slices.Contains(m.Hunks, h.ID) {
			v.fresh[i] = true
			v.freshCount++
		}
	}
}

func (v *diffPane) freshKey() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%t:", v.onlyNew)
	for _, f := range v.fresh {
		if f {
			b.WriteByte('1')
		} else {
			b.WriteByte('0')
		}
	}
	return b.String()
}

func (v *diffPane) hunkFresh(i int) (fresh, known bool) {
	if v.fresh == nil || i < 0 || i >= len(v.fresh) {
		return false, false
	}
	return v.fresh[i], true
}

func (v *diffPane) folded(i int) bool {
	fresh, known := v.hunkFresh(i)
	return v.onlyNew && known && !fresh
}

func (v *diffPane) decorateFresh(gtx layout.Context, r diffRow, width, height int) {
	if r.kind != diffLine || r.expanded {
		return
	}
	fresh, known := v.hunkFresh(r.hunk)
	switch {
	case !known:
	case fresh:
		fillRectAt(gtx, image.Rect(0, 0, gtx.Dp(3), height), theme.StatusColor(core.Working))
	default:
		dim := theme.Bg
		dim.A = 0x70
		fillRectAt(gtx, image.Rect(0, 0, width, height), dim)
	}
}

func (u *UI) freshChip(gtx layout.Context, hunk int) layout.Dimensions {
	return layout.Inset{Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.outlineTag(gtx, fmt.Sprintf("hunk-new:%d", hunk), "New since review", theme.StatusColor(core.Working))
	})
}

func (v *diffPane) staleLabel() string {
	if v.fresh == nil {
		return "Changed since reviewed"
	}
	return "Changed since reviewed · " + plural(v.freshCount, "new hunk", "new hunks")
}
