package shipview

import (
	"image"
	"strings"

	"gioui.org/layout"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/markdown"
	"github.com/ThreeDotsLabs/bento/internal/ui/findview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type prFind struct {
	Bar     findview.FindBar
	blockOf []int
	inProse []bool
	key     string
}

func itemText(it prItem, w forge.Words) (text string, prose []bool) {
	var lines []string
	add := func(s string, md bool) {
		for _, l := range strings.Split(s, "\n") {
			lines, prose = append(lines, l), append(prose, md)
		}
	}
	body := func(src string) { add(markdown.Plain(markdown.Parse(src)), true) }
	switch {
	case it.commit != nil:
		add(it.commit.Short+" "+it.commit.Headline+" "+it.commit.Author, false)
	case it.review != nil:
		add(it.review.Author, false)
		body(it.review.Body)
	case it.thread != nil:
		add(it.thread.Path, false)
		for _, c := range it.thread.Comments {
			add(c.Author, false)
			body(c.Body)
		}
	case it.event != nil:
		if it.event.Kind == "IssueComment" {
			add(it.event.Actor, false)
			body(it.event.Body)
		} else {
			add(eventTextIn(*it.event, w), false)
		}
	}
	return strings.Join(lines, "\n"), prose
}

func (v *PrTabView) findInput(u *ShipView, gtx layout.Context, d forge.Detail, texts []string, prose [][]bool) {
	fd := &v.Find
	step, changed, closed := u.FindBarInput(gtx, &fd.Bar)
	if closed || !fd.Bar.Open {
		u.ShipMdHighlight(nil)
		return
	}
	u.ShipMdHighlight(fd.Bar.Finder)
	key := d.PR.HeadOID + "\x00" + fd.Bar.Last + "\x00" + strings.Join(texts, "\x01")
	if key != fd.key || changed {
		fd.key = key
		fd.blockOf, fd.inProse, fd.Bar.Matches = nil, nil, nil
		for i, t := range texts {
			for _, m := range fd.Bar.Finder.Text(t) {
				fd.blockOf = append(fd.blockOf, i)
				fd.inProse = append(fd.inProse, m.Row < len(prose[i]) && prose[i][m.Row])
				fd.Bar.Matches = append(fd.Bar.Matches, m)
			}
		}
		if changed {
			fd.Bar.Cur = 0
			if fd.Bar.Step(0) {
				v.List.List.ScrollTo(fd.blockOf[fd.Bar.Cur])
			}
		}
	}
	if step != 0 && fd.Bar.Step(step) {
		v.List.List.ScrollTo(fd.blockOf[fd.Bar.Cur])
	}
}

func (v *PrTabView) currentBlock() int {
	fd := &v.Find
	if !fd.Bar.Open || fd.Bar.Cur >= len(fd.blockOf) {
		return -1
	}
	return fd.blockOf[fd.Bar.Cur]
}

func (v *PrTabView) currentInBlock() int {
	fd := &v.Find
	cur := fd.Bar.Cur
	if !fd.Bar.Open || cur >= len(fd.blockOf) || !fd.inProse[cur] {
		return -1
	}
	n := 0
	for i := cur - 1; i >= 0 && fd.blockOf[i] == fd.blockOf[cur]; i-- {
		if fd.inProse[i] {
			n++
		}
	}
	return n
}

func (u *ShipView) outlineCurrent(gtx layout.Context, size image.Point) {
	u.StrokeRoundRect(gtx, size, theme.FindCurrent, gtx.Dp(6))
}

func (v *PrTabView) layoutFind(u *ShipView, gtx layout.Context, size image.Point) {
	if !v.Find.Bar.Open {
		return
	}
	gtx.Constraints = layout.Exact(size)
	layout.NE.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: theme.PadSmall, Right: theme.Pad * 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.LayoutFindBar(gtx, &v.Find.Bar, "pr-find", "Find in conversation")
		})
	})
}
