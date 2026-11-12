package ui

import (
	"image"
	"strings"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/github"
	"github.com/ThreeDotsLabs/bento/internal/markdown"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type prFind struct {
	bar     findBar
	blockOf []int
	inProse []bool
	key     string
}

func itemText(it prItem) (text string, prose []bool) {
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
			add(eventText(*it.event), false)
		}
	}
	return strings.Join(lines, "\n"), prose
}

func (v *prTabView) findInput(u *UI, gtx layout.Context, d github.Detail, texts []string, prose [][]bool) {
	fd := &v.find
	step, changed, closed := u.findBarInput(gtx, &fd.bar)
	if closed || !fd.bar.open {
		u.md.highlight = nil
		return
	}
	u.md.highlight = fd.bar.finder
	key := d.PR.HeadOID + "\x00" + fd.bar.last + "\x00" + strings.Join(texts, "\x01")
	if key != fd.key || changed {
		fd.key = key
		fd.blockOf, fd.inProse, fd.bar.matches = nil, nil, nil
		for i, t := range texts {
			for _, m := range fd.bar.finder.text(t) {
				fd.blockOf = append(fd.blockOf, i)
				fd.inProse = append(fd.inProse, m.row < len(prose[i]) && prose[i][m.row])
				fd.bar.matches = append(fd.bar.matches, m)
			}
		}
		if changed {
			fd.bar.cur = 0
			if fd.bar.step(0) {
				v.list.List.ScrollTo(fd.blockOf[fd.bar.cur])
			}
		}
	}
	if step != 0 && fd.bar.step(step) {
		v.list.List.ScrollTo(fd.blockOf[fd.bar.cur])
	}
}

func (v *prTabView) currentBlock() int {
	fd := &v.find
	if !fd.bar.open || fd.bar.cur >= len(fd.blockOf) {
		return -1
	}
	return fd.blockOf[fd.bar.cur]
}

func (v *prTabView) currentInBlock() int {
	fd := &v.find
	cur := fd.bar.cur
	if !fd.bar.open || cur >= len(fd.blockOf) || !fd.inProse[cur] {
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

func (u *UI) outlineCurrent(gtx layout.Context, size image.Point) {
	u.strokeRoundRect(gtx, size, theme.FindCurrent, gtx.Dp(6))
}

func (v *prTabView) layoutFind(u *UI, gtx layout.Context, size image.Point) {
	if !v.find.bar.open {
		return
	}
	gtx.Constraints = layout.Exact(size)
	layout.NE.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: theme.PadSmall, Right: theme.Pad * 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.layoutFindBar(gtx, &v.find.bar, "pr-find", "Find in conversation")
		})
	})
}
