package codeview

import (
	"fmt"
	"image"
	"slices"
	"strings"

	"gioui.org/layout"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (v *DiffPane) markKey(wt core.Worktree, sel string, carry bool) string {
	switch {
	case v.Commit != "":
		return uiview.CommitFileKey(v.Commit, sel)
	case v.Branch:
		return uiview.BranchFileKey(sel)
	case v.Pr > 0:
		key := uiview.PrFileKey(v.Pr, sel)
		if _, ok := wt.Review.MarkFor(key); !ok && carry {
			return uiview.BranchFileKey(sel)
		}
		return key
	}
	return sel
}

func (v *DiffPane) ownMarkKey(sel string) string {
	switch {
	case v.Commit != "":
		return uiview.CommitFileKey(v.Commit, sel)
	case v.Branch:
		return uiview.BranchFileKey(sel)
	case v.Pr > 0:
		return uiview.PrFileKey(v.Pr, sel)
	}
	return sel
}

func (v *DiffPane) HunksFor(wt core.ID, key string) []string {
	if v.Wt != wt || v.Path == "" || v.ownMarkKey(v.Path) != key || len(v.Diff.Hunks) == 0 {
		return nil
	}
	ids := make([]string, len(v.Diff.Hunks))
	for i, h := range v.Diff.Hunks {
		ids[i] = h.ID
	}
	return ids
}

func (v *DiffPane) updateFresh(u *CodeView, wt core.Worktree, sel string, mark core.MarkState) {
	v.fresh, v.freshCount = nil, 0
	if mark != core.Stale {
		return
	}
	carry := false
	if v.Pr > 0 && u.Pulls() != nil {
		if pr, ok := u.Pulls().PRForBranch(wt.ID); ok && pr.Number == v.Pr {
			carry = true
		}
	}
	m, ok := wt.Review.MarkFor(v.markKey(wt, sel, carry))
	if !ok || len(m.Hunks) == 0 {
		return
	}
	v.fresh = make([]bool, len(v.Diff.Hunks))
	for i, h := range v.Diff.Hunks {
		if !slices.Contains(m.Hunks, h.ID) {
			v.fresh[i] = true
			v.freshCount++
		}
	}
}

func (v *DiffPane) freshKey() string {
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

func (v *DiffPane) hunkFresh(i int) (fresh, known bool) {
	if v.fresh == nil || i < 0 || i >= len(v.fresh) {
		return false, false
	}
	return v.fresh[i], true
}

func (v *DiffPane) folded(i int) bool {
	fresh, known := v.hunkFresh(i)
	return v.onlyNew && known && !fresh
}

func (v *DiffPane) decorateFresh(gtx layout.Context, r DiffRow, width, height int) {
	if r.Kind != DiffLine || r.expanded {
		return
	}
	fresh, known := v.hunkFresh(r.hunk)
	switch {
	case !known:
	case fresh:
		kit.FillRectAt(gtx, image.Rect(0, 0, gtx.Dp(3), height), theme.StatusColor(core.Working))
	default:
		dim := theme.Bg
		dim.A = 0x70
		kit.FillRectAt(gtx, image.Rect(0, 0, width, height), dim)
	}
}

func (u *CodeView) freshChip(gtx layout.Context, hunk int) layout.Dimensions {
	return layout.Inset{Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.OutlineTag(gtx, fmt.Sprintf("hunk-new:%d", hunk), "New since review", theme.StatusColor(core.Working))
	})
}

func (v *DiffPane) staleLabel() string {
	if v.fresh == nil {
		return "Changed since reviewed"
	}
	return "Changed since reviewed · " + kit.Plural(v.freshCount, "new hunk", "new hunks")
}
