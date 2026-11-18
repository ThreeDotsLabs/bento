package codeview

import (
	"fmt"
	"image"
	"strings"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/ui/findview"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type diffHit struct {
	row     int
	side    core.ThreadSide
	span    findview.RuneSpan
	gap     int
	newLine int
}

type diffFind struct {
	Bar   findview.FindBar
	hits  []diffHit
	byRow map[int][]int
	key   string
	want  *diffHit
}

func (v *DiffPane) sideLines(r DiffRow) []struct {
	side core.ThreadSide
	line *gitdiff.Line
} {
	type sl = struct {
		side core.ThreadSide
		line *gitdiff.Line
	}
	if r.Kind != DiffLine {
		return nil
	}
	if v.Unified {
		side := core.SideNew
		if r.Line.Kind == gitdiff.Removed {
			side = core.SideOld
		}
		return []sl{{side, r.Line}}
	}
	var out []sl
	if r.Left != nil && r.Left != r.Right {
		out = append(out, sl{core.SideOld, r.Left})
	}
	if r.Right != nil {
		out = append(out, sl{core.SideNew, r.Right})
	}
	return out
}

func (v *DiffPane) findHits() {
	fd := &v.Find
	fd.hits, fd.byRow = nil, map[int][]int{}
	f := fd.Bar.Finder
	if f == nil {
		fd.Bar.Matches = nil
		return
	}
	for i, r := range v.Rows {
		if r.Kind == DiffFold && r.hidden > 0 && !r.reviewedHunk && v.TextOK {
			for n := r.from; n <= r.to && n-1 < len(v.Text); n++ {
				for _, sp := range f.Line(v.Text[n-1]) {
					fd.hits = append(fd.hits, diffHit{row: i, side: core.SideNew, span: sp, gap: r.gap, newLine: n})
				}
			}
			continue
		}
		for _, s := range v.sideLines(r) {
			for _, sp := range f.Line(s.line.Text) {
				fd.byRow[i] = append(fd.byRow[i], len(fd.hits))
				fd.hits = append(fd.hits, diffHit{row: i, side: s.side, span: sp, gap: -1})
			}
		}
	}
	fd.Bar.Matches = make([]findview.FindMatch, len(fd.hits))
}

func (v *DiffPane) findInput(u *CodeView, gtx layout.Context) {
	fd := &v.Find
	step, changed, closed := u.FindBarInput(gtx, &fd.Bar)
	if closed || !fd.Bar.Open {
		fd.hits, fd.byRow = nil, nil
		return
	}
	key := fmt.Sprintf("%s\x00%s\x00%v", v.key, fd.Bar.Last, fd.Bar.LastOpts)
	if key != fd.key {
		fd.key = key
		v.findHits()
		switch {
		case fd.want != nil:
			for i, h := range fd.hits {
				if h.gap < 0 && h.side == core.SideNew && v.lineNo(h) == fd.want.newLine && h.span == fd.want.span {
					fd.Bar.Cur = i
					break
				}
			}
			fd.want = nil
			v.showHit()
		case changed:
			fd.Bar.Cur = 0
			step = max(step, 0)
			if fd.Bar.Step(0) {
				v.showHit()
			}
		}
	}
	if step != 0 && fd.Bar.Step(step) {
		v.showHit()
	}
}

func (v *DiffPane) lineNo(h diffHit) int {
	_, n := v.Rows[h.row].LineOn(h.side, v.Unified)
	return n
}

func (v *DiffPane) showHit() {
	fd := &v.Find
	if fd.Bar.Cur >= len(fd.hits) {
		return
	}
	h := fd.hits[fd.Bar.Cur]
	if h.gap >= 0 {
		if v.reveal == nil {
			v.reveal = map[int]gapReveal{}
		}
		v.reveal[h.gap] = gapReveal{all: true}
		v.revealGen++
		fd.want = &h
	}
	v.List.List.ScrollTo(max(h.row-3, 0))
}

func (v *DiffPane) drawHits(u *CodeView, gtx layout.Context, i int, side core.ThreadSide, l *gitdiff.Line, height int) {
	fd := &v.Find
	if !fd.Bar.Open {
		return
	}
	for _, hi := range fd.byRow[i] {
		h := fd.hits[hi]
		if hi == fd.Bar.Cur || !v.hitOn(h, i, side) {
			continue
		}
		u.FindFill(gtx, v.hitRect(l, h, height), false)
	}
}

func (v *DiffPane) hitOn(h diffHit, i int, side core.ThreadSide) bool {
	return h.side == side || (v.Rows[i].Left != nil && v.Rows[i].Left == v.Rows[i].Right)
}

func (v *DiffPane) hitRect(l *gitdiff.Line, h diffHit, height int) image.Rectangle {
	return image.Rect(v.ColX(cellsOfRunes(l.Text, h.span.Start)), 0, v.ColX(cellsOfRunes(l.Text, h.span.End)), height)
}

func (v *DiffPane) drawCurrentHit(u *CodeView, gtx layout.Context, i int, side core.ThreadSide, l *gitdiff.Line, height int) {
	fd := &v.Find
	if !fd.Bar.Open || fd.Bar.Cur >= len(fd.hits) {
		return
	}
	h := fd.hits[fd.Bar.Cur]
	if h.gap >= 0 || h.row != i || !v.hitOn(h, i, side) {
		return
	}
	r := v.hitRect(l, h, height)
	u.FindFill(gtx, r, true)
	runes := []rune(l.Text)
	v.drawInk(u, gtx, string(runes[min(h.span.Start, len(runes)):min(h.span.End, len(runes))]), cellsOfRunes(l.Text, h.span.Start), height)
	if side == h.side {
		defer clip.Rect(r).Push(gtx.Ops).Pop()
		kit.SemanticArea(gtx, fmt.Sprintf("find-current:%d:%s", i, side))
	}
}

func (v *DiffPane) drawInk(u *CodeView, gtx layout.Context, text string, col, height int) {
	f := u.DiffFont(gtx, false)
	v.segs = uiview.AppendSegments(v.segs[:0], text)
	for _, seg := range v.segs {
		x := v.ColX(col)
		col += uiview.Cells(seg)
		v.drawCells(u, gtx, f, theme.FindCurrentText, strings.ReplaceAll(seg, "\t", "    "), x, 0, height)
	}
}

func cellsOfRunes(text string, n int) int {
	r := []rune(text)
	return uiview.Cells(string(r[:min(n, len(r))]))
}

func (v *DiffPane) findMarks(gtx layout.Context, size image.Point) {
	fd := &v.Find
	if !fd.Bar.Open {
		return
	}
	findview.FindTicks(gtx, size, len(fd.hits), fd.Bar.Cur, len(v.Rows), func(i int) int { return fd.hits[i].row })
}

func (v *DiffPane) layoutFind(u *CodeView, gtx layout.Context, size image.Point) {
	if !v.Find.Bar.Open {
		return
	}
	gtx.Constraints = layout.Exact(size)
	layout.NE.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: theme.PadSmall, Right: theme.Pad * 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.LayoutFindBar(gtx, &v.Find.Bar, "diff-find", "Find in diff")
		})
	})
}
