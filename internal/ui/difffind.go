package ui

import (
	"fmt"
	"image"
	"strings"

	"gioui.org/layout"
	"gioui.org/op/clip"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type diffHit struct {
	row     int
	side    core.ThreadSide
	span    runeSpan
	gap     int
	newLine int
}

type diffFind struct {
	bar   findBar
	hits  []diffHit
	byRow map[int][]int
	key   string
	want  *diffHit
}

func (v *diffPane) sideLines(r diffRow) []struct {
	side core.ThreadSide
	line *gitdiff.Line
} {
	type sl = struct {
		side core.ThreadSide
		line *gitdiff.Line
	}
	if r.kind != diffLine {
		return nil
	}
	if v.unified {
		side := core.SideNew
		if r.line.Kind == gitdiff.Removed {
			side = core.SideOld
		}
		return []sl{{side, r.line}}
	}
	var out []sl
	if r.left != nil && r.left != r.right {
		out = append(out, sl{core.SideOld, r.left})
	}
	if r.right != nil {
		out = append(out, sl{core.SideNew, r.right})
	}
	return out
}

func (v *diffPane) findHits() {
	fd := &v.find
	fd.hits, fd.byRow = nil, map[int][]int{}
	f := fd.bar.finder
	if f == nil {
		fd.bar.matches = nil
		return
	}
	for i, r := range v.rows {
		if r.kind == diffFold && r.hidden > 0 && !r.reviewedHunk && v.textOK {
			for n := r.from; n <= r.to && n-1 < len(v.text); n++ {
				for _, sp := range f.line(v.text[n-1]) {
					fd.hits = append(fd.hits, diffHit{row: i, side: core.SideNew, span: sp, gap: r.gap, newLine: n})
				}
			}
			continue
		}
		for _, s := range v.sideLines(r) {
			for _, sp := range f.line(s.line.Text) {
				fd.byRow[i] = append(fd.byRow[i], len(fd.hits))
				fd.hits = append(fd.hits, diffHit{row: i, side: s.side, span: sp, gap: -1})
			}
		}
	}
	fd.bar.matches = make([]findMatch, len(fd.hits))
}

func (v *diffPane) findInput(u *UI, gtx layout.Context) {
	fd := &v.find
	step, changed, closed := u.findBarInput(gtx, &fd.bar)
	if closed || !fd.bar.open {
		fd.hits, fd.byRow = nil, nil
		return
	}
	key := fmt.Sprintf("%s\x00%s\x00%v", v.key, fd.bar.last, fd.bar.lastOpts)
	if key != fd.key {
		fd.key = key
		v.findHits()
		switch {
		case fd.want != nil:
			for i, h := range fd.hits {
				if h.gap < 0 && h.side == core.SideNew && v.lineNo(h) == fd.want.newLine && h.span == fd.want.span {
					fd.bar.cur = i
					break
				}
			}
			fd.want = nil
			v.showHit()
		case changed:
			fd.bar.cur = 0
			step = max(step, 0)
			if fd.bar.step(0) {
				v.showHit()
			}
		}
	}
	if step != 0 && fd.bar.step(step) {
		v.showHit()
	}
}

func (v *diffPane) lineNo(h diffHit) int {
	_, n := v.rows[h.row].lineOn(h.side, v.unified)
	return n
}

func (v *diffPane) showHit() {
	fd := &v.find
	if fd.bar.cur >= len(fd.hits) {
		return
	}
	h := fd.hits[fd.bar.cur]
	if h.gap >= 0 {
		if v.reveal == nil {
			v.reveal = map[int]gapReveal{}
		}
		v.reveal[h.gap] = gapReveal{all: true}
		v.revealGen++
		fd.want = &h
	}
	v.list.List.ScrollTo(max(h.row-3, 0))
}

func (v *diffPane) drawHits(u *UI, gtx layout.Context, i int, side core.ThreadSide, l *gitdiff.Line, height int) {
	fd := &v.find
	if !fd.bar.open {
		return
	}
	for _, hi := range fd.byRow[i] {
		h := fd.hits[hi]
		if hi == fd.bar.cur || !v.hitOn(h, i, side) {
			continue
		}
		u.findFill(gtx, v.hitRect(l, h, height), false)
	}
}

func (v *diffPane) hitOn(h diffHit, i int, side core.ThreadSide) bool {
	return h.side == side || (v.rows[i].left != nil && v.rows[i].left == v.rows[i].right)
}

func (v *diffPane) hitRect(l *gitdiff.Line, h diffHit, height int) image.Rectangle {
	return image.Rect(v.colX(cellsOfRunes(l.Text, h.span.start)), 0, v.colX(cellsOfRunes(l.Text, h.span.end)), height)
}

func (v *diffPane) drawCurrentHit(u *UI, gtx layout.Context, i int, side core.ThreadSide, l *gitdiff.Line, height int) {
	fd := &v.find
	if !fd.bar.open || fd.bar.cur >= len(fd.hits) {
		return
	}
	h := fd.hits[fd.bar.cur]
	if h.gap >= 0 || h.row != i || !v.hitOn(h, i, side) {
		return
	}
	r := v.hitRect(l, h, height)
	u.findFill(gtx, r, true)
	runes := []rune(l.Text)
	v.drawInk(u, gtx, string(runes[min(h.span.start, len(runes)):min(h.span.end, len(runes))]), cellsOfRunes(l.Text, h.span.start), height)
	if side == h.side {
		defer clip.Rect(r).Push(gtx.Ops).Pop()
		semanticArea(gtx, fmt.Sprintf("find-current:%d:%s", i, side))
	}
}

func (v *diffPane) drawInk(u *UI, gtx layout.Context, text string, col, height int) {
	f := u.diffFont(gtx, false)
	v.segs = appendSegments(v.segs[:0], text)
	for _, seg := range v.segs {
		x := v.colX(col)
		col += cells(seg)
		v.drawCells(u, gtx, f, theme.FindCurrentText, strings.ReplaceAll(seg, "\t", "    "), x, 0, height)
	}
}

func cellsOfRunes(text string, n int) int {
	r := []rune(text)
	return cells(string(r[:min(n, len(r))]))
}

func (v *diffPane) findMarks(gtx layout.Context, size image.Point) {
	fd := &v.find
	if !fd.bar.open {
		return
	}
	findTicks(gtx, size, len(fd.hits), fd.bar.cur, len(v.rows), func(i int) int { return fd.hits[i].row })
}

func (v *diffPane) layoutFind(u *UI, gtx layout.Context, size image.Point) {
	if !v.find.bar.open {
		return
	}
	gtx.Constraints = layout.Exact(size)
	layout.NE.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: theme.PadSmall, Right: theme.Pad * 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.layoutFindBar(gtx, &v.find.bar, "diff-find", "Find in diff")
		})
	})
}
