package ui

import (
	"strings"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const cardDiffRows = 40

type cardDiff struct {
	v     diffPane
	split bool
}

func (u *UI) cardDiffOf(id string) *cardDiff {
	if u.cardDiffs == nil {
		u.cardDiffs = map[string]*cardDiff{}
	}
	d, ok := u.cardDiffs[id]
	if !ok {
		d = &cardDiff{}
		d.v.seg, d.v.quiet, d.v.noTicks = "card:"+id, true, true
		d.v.hover, d.v.menuRow = -1, -1
		d.v.list.Axis = layout.Vertical
		u.cardDiffs[id] = d
	}
	return d
}

func (d *cardDiff) layout(u *UI, gtx layout.Context, id, path string, fd gitdiff.FileDiff, text string) layout.Dimensions {
	v := &d.v
	v.measure(u, gtx)
	v.wrap = true
	v.unified = !d.split
	v.md.on, v.md.shown = false, false
	v.highlightFor(path)
	v.styled = false
	v.lines.newFrame(diffLinesStamp{size: v.fontSize, family: v.fontFamily, weight: v.fontWeight, metric: v.metric, palette: theme.Current(), shaper: u.th.Shaper})
	v.handleFolds(gtx)
	v.text, v.textOK = gitdiff.SplitLines(text), text != ""
	v.diff = fd
	v.frame++
	v.build("", path, fd)
	if len(v.rows) == 0 {
		return u.area(id, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "no change: the text is the same").Layout)(gtx)
	}
	n := min(len(v.rows), cardDiffRows)
	rows := make([]layout.FlexChild, 0, n+1)
	for i := range n {
		i := i
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return v.layoutRow(u, gtx, core.Worktree{}, path, i)
		}))
	}
	if rest := len(v.rows) - n; rest > 0 {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 2}.Layout(gtx, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "and "+plural(rest, "more line", "more lines")+" of the change").Layout)
		}))
	}
	return u.area(id, func(gtx layout.Context) layout.Dimensions {
		return u.box(gtx, theme.BorderLight, theme.Bg, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
		})
	})(gtx)
}

func textDiffStat(fd gitdiff.FileDiff) string {
	added, removed := 0, 0
	for _, h := range fd.Hunks {
		for _, l := range h.Lines {
			switch l.Kind {
			case gitdiff.AddedLine:
				added++
			case gitdiff.Removed:
				removed++
			}
		}
	}
	return "+" + itoa(added) + " −" + itoa(removed) + " " + strings.TrimPrefix(plural(added+removed, "line", "lines"), itoa(added+removed)+" ")
}
