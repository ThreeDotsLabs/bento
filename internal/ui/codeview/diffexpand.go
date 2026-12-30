package codeview

import (
	"fmt"
	"image"
	"slices"

	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type TextSource interface {
	DiffText(wt core.ID, pr int, branch bool, scope core.CommitScope, path, version string) ([]string, bool)
}

func (u *CodeView) SetTextSource(s TextSource) { u.Texts = s }

const revealStep = 20

type gapReveal struct {
	top, bottom int
	all         bool
}

type foldButtons struct {
	up, down, text widget.Clickable
}

func hunkFirst(start, count int) int {
	if count == 0 {
		return start + 1
	}
	return start
}

type gap struct {
	start, end int
	offset     int
	header     string
	first      bool
	last       bool
}

func gapOf(d gitdiff.FileDiff, i, total int) gap {
	g := gap{first: i == 0, last: i == len(d.Hunks), start: 1}
	if i > 0 {
		p := d.Hunks[i-1]
		g.start = hunkFirst(p.NewStart, p.NewLines) + p.NewLines
		g.offset = hunkFirst(p.OldStart, p.OldLines) + p.OldLines - g.start
	}
	if i < len(d.Hunks) {
		h := d.Hunks[i]
		g.end = hunkFirst(h.NewStart, h.NewLines) - 1
		g.offset = hunkFirst(h.OldStart, h.OldLines) - hunkFirst(h.NewStart, h.NewLines)
		g.header = h.Header
		return g
	}
	g.end = total
	if total < 0 {
		g.end = g.start - 1
	}
	return g
}

func (g gap) size() int { return max(g.end-g.start+1, 0) }

func (v *DiffPane) gapRows(d gitdiff.FileDiff, i int) []DiffRow {
	total := -1
	if v.TextOK {
		total = len(v.Text)
	}
	g := gapOf(d, i, total)
	rv := v.reveal[i]
	size := g.size()
	top, bottom := min(rv.top, size), min(rv.bottom, size)
	if rv.all || top+bottom >= size {
		top, bottom = size, 0
	}
	if !v.TextOK {
		top, bottom = 0, 0
	}
	hunk := min(i, len(d.Hunks)-1)
	var rows []DiffRow
	lines := func(from, to int) {
		if from > to {
			return
		}
		ls := make([]gitdiff.Line, 0, to-from+1)
		for n := from; n <= to && n-1 < len(v.Text); n++ {
			ls = append(ls, gitdiff.Line{Kind: gitdiff.Context, Text: v.Text[n-1], OldNo: n + g.offset, NewNo: n})
		}
		for j := range ls {
			l := &ls[j]
			r := DiffRow{Kind: DiffLine, hunk: hunk, Line: l, expanded: true}
			if !v.Unified {
				r.Line, r.Left, r.Right = nil, l, l
			}
			rows = append(rows, r)
		}
	}
	var shown [][2]int
	add := func(from, to int) {
		if from > to {
			return
		}
		if n := len(shown); n > 0 && from <= shown[n-1][1]+1 {
			shown[n-1][1] = max(shown[n-1][1], to)
			return
		}
		shown = append(shown, [2]int{from, to})
	}
	add(g.start, g.start+top-1)
	if v.TextOK && len(v.places.islands[i]) > 0 {
		islands := slices.Clone(v.places.islands[i])
		slices.SortFunc(islands, func(a, b [2]int) int { return a[0] - b[0] })
		for _, is := range islands {
			add(max(is[0], g.start+top), min(is[1], g.end-bottom))
		}
	}
	add(g.end-bottom+1, g.end)
	var folds []int
	next := g.start
	fold := func(to int) {
		if next <= to {
			folds = append(folds, len(rows))
			rows = append(rows, DiffRow{Kind: DiffFold, hunk: hunk, gap: i, hidden: to - next + 1, from: next, to: to})
		}
	}
	for _, s := range shown {
		fold(s[0] - 1)
		lines(s[0], s[1])
		next = s[1] + 1
	}
	fold(g.end)
	if len(folds) > 0 {
		rows[folds[0]].down = !g.first
		last := &rows[folds[len(folds)-1]]
		last.up, last.header = !g.last, g.header
	}
	if size == 0 && g.header != "" && !g.last {
		rows = append(rows, DiffRow{Kind: DiffFold, header: g.header, hunk: hunk, gap: i})
	}
	return rows
}

func (v *DiffPane) HandleFolds(gtx layout.Context) {
	for i := range v.foldButtons {
		b := &v.foldButtons[i]
		rv := v.reveal[i]
		switch {
		case b.up.Clicked(gtx):
			rv.bottom += revealStep
		case b.down.Clicked(gtx):
			rv.top += revealStep
		case b.text.Clicked(gtx):
			rv.all = true
		default:
			continue
		}
		if v.reveal == nil {
			v.reveal = map[int]gapReveal{}
		}
		v.reveal[i] = rv
		v.revealGen++
	}
}

func (v *DiffPane) foldWaits(u *CodeView, i int) (up, down bool) {
	if v.TextOK || u.Texts == nil {
		return false, false
	}
	rv := v.reveal[i]
	return rv.bottom > 0 || rv.all, rv.top > 0 || rv.all
}

func (v *DiffPane) expandAll() {
	if v.reveal == nil {
		v.reveal = map[int]gapReveal{}
	}
	for i := 0; i <= len(v.Diff.Hunks); i++ {
		v.reveal[i] = gapReveal{all: true}
	}
	v.revealGen++
}

func (v *DiffPane) layoutFold(u *CodeView, gtx layout.Context, r DiffRow, width int) layout.Dimensions {
	h := gtx.Dp(theme.DiffFoldHeight)
	if r.hidden > 0 {
		h = max(h, gtx.Dp(22))
	}
	kit.FillRectAt(gtx, image.Rect(0, 0, width, h), theme.Surface)
	kit.FillRectAt(gtx, image.Rect(0, 0, width, 1), theme.BorderLight)
	kit.FillRectAt(gtx, image.Rect(0, h-1, width, h), theme.BorderLight)
	gtx.Constraints = layout.Exact(image.Pt(width, h))
	for len(v.foldButtons) <= r.gap {
		v.foldButtons = append(v.foldButtons, foldButtons{})
	}
	b := &v.foldButtons[r.gap]
	if r.reviewedHunk {
		return v.layoutReviewedHunk(u, gtx, r, width, h)
	}
	count := ""
	if r.hidden > 0 {
		count = "⋯ " + kit.Plural(r.hidden, "unchanged line", "unchanged lines")
	}
	words := u.foldWords(count, r.header, theme.TextDim)
	upWaits, downWaits := v.foldWaits(u, r.gap)
	arrow := func(c *widget.Clickable, id string, ic *widget.Icon, waits bool) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			size := gtx.Dp(22)
			return u.Ringed(gtx, c, 0, func(gtx layout.Context) layout.Dimensions {
				return c.Layout(gtx, kit.Labelled(id, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints = layout.Exact(image.Pt(size, h))
					if c.Hovered() {
						kit.FillRectAt(gtx, image.Rect(0, 0, size, h), theme.Selected)
					}
					return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						if waits {
							return kit.LabelledBox(id+":busy", u.Loader(theme.Accent, uiview.LoaderSmall))(gtx)
						}
						return kit.SmallIconColour(gtx, ic, theme.IconInline, theme.Accent)
					})
				}))
			})
		})
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(theme.DiffLineNoWidth+theme.DiffGutterWidth), h))
			if r.hidden == 0 {
				return layout.Dimensions{Size: gtx.Constraints.Min}
			}
			var arrows []layout.FlexChild
			if r.up {
				arrows = append(arrows, arrow(&b.up, fmt.Sprintf("fold-up:%d", r.gap), u.Icons().Up, upWaits))
			}
			if r.down {
				arrows = append(arrows, arrow(&b.down, fmt.Sprintf("fold-down:%d", r.gap), u.Icons().Down, downWaits))
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Spacing: layout.SpaceSides}.Layout(gtx, arrows...)
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if r.hidden == 0 {
				return layout.W.Layout(gtx, words)
			}
			return b.text.Layout(gtx, kit.Labelled(fmt.Sprintf("fold:%d", r.gap), func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = 0
				return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.RingedLine(gtx, &b.text, words)
				})
			}))
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if fresh, _ := v.hunkFresh(r.gap); !fresh || r.gap >= len(v.Diff.Hunks) {
				return layout.Dimensions{}
			}
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.freshChip(gtx, r.gap)
			})
		}),
	)
}

func (u *CodeView) foldWords(count, header string, ink kit.Colour) layout.Widget {
	if count != "" && header != "" {
		count += " · "
	}
	return kit.OneLine(u.Label(theme.FontUI, theme.TextSizeSmall, ink, count), u.Label(theme.FontMono, theme.TextSizeSmall, ink, header))
}

func (v *DiffPane) layoutReviewedHunk(u *CodeView, gtx layout.Context, r DiffRow, width, h int) layout.Dimensions {
	for len(v.oldHunkBtns) <= r.hunk {
		v.oldHunkBtns = append(v.oldHunkBtns, widget.Clickable{})
	}
	id := fmt.Sprintf("reviewed-hunk:%d", r.hunk)
	words := u.foldWords("Reviewed · "+kit.Plural(r.hidden, "line", "lines"), r.header, theme.StatusColor(core.Done))
	return v.oldHunkBtns[r.hunk].Layout(gtx, kit.Labelled(id, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints = layout.Exact(image.Pt(width, h))
		return layout.Inset{Left: theme.DiffLineNoWidth + theme.DiffGutterWidth}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.StepBefore(gtx, id, kit.StepDone, words)
			})
		})
	}))
}

func (v *DiffPane) rowOfLine(side core.ThreadSide, no int) int {
	for i, r := range v.Rows {
		if r.Kind != DiffLine {
			continue
		}
		if _, n := r.LineOn(side, v.Unified); n == no {
			return i
		}
	}
	return -1
}
