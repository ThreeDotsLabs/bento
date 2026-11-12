package ui

import (
	"fmt"
	"image"
	"path"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type diffHeadSource interface {
	DiffHead(wt core.ID, pr int) (rev string, ok bool)
}

type diffBlame struct {
	on                          bool
	tag                         int
	tip                         tooltip
	menu                        menu
	menuRow, cardRow            int
	showDiff, copyHash, openWeb widget.Clickable
	heights                     map[int]int
	src                         *gitdiff.Blame
	heat                        []int
}

func (v *diffPane) blameRev(u *UI, wt core.Worktree) (rev string, byOld, ok bool) {
	if v.quiet || v.doc != nil || u.blameSrc() == nil || v.diff.Binary {
		return "", false, false
	}
	if !v.scope.All() {
		return v.scope.To, false, true
	}
	if v.pr == 0 && !v.branch {
		return "", true, !u.state.Settings.ChangesStaged
	}
	heads, has := u.editorSrc.(diffHeadSource)
	if !has {
		return "", false, false
	}
	pr := 0
	if !v.branch {
		pr = v.pr
	}
	rev, ok = heads.DiffHead(wt.ID, pr)
	return rev, false, ok
}

func (v *diffPane) canBlame(u *UI, wt core.Worktree, sel string) bool {
	_, byOld, ok := v.blameRev(u, wt)
	if !ok {
		return false
	}
	return !byOld || !u.editorSrc.Untracked(wt.ID, sel)
}

func (v *diffPane) blameWidth(u *UI, gtx layout.Context, wt core.Worktree, sel string, size image.Point) int {
	if !v.blame.on || !v.canBlame(u, wt, sel) {
		return 0
	}
	return min(gtx.Dp(blameColumn), size.X/3)
}

func (v *diffPane) blameOf(b *gitdiff.Blame, r diffRow, byOld bool) (commit, line int) {
	if b == nil || r.kind != diffLine {
		return -1, 0
	}
	for _, l := range []*gitdiff.Line{r.left, r.right, r.line} {
		if l == nil {
			continue
		}
		no := l.NewNo
		if byOld {
			no = l.OldNo
		} else if l.Kind == gitdiff.Removed {
			no = 0
		}
		if no > 0 && no <= len(b.Lines) {
			return b.Lines[no-1], b.Orig[no-1]
		}
	}
	return -1, 0
}

func (v *diffPane) layoutBlame(u *UI, gtx layout.Context, wt core.Worktree, sel string, size image.Point) {
	bv := &v.blame
	rev, byOld, _ := v.blameRev(u, wt)
	b, ok, failed := u.blameSrc().Blame(wt.ID, rev, sel)
	if failed {
		bv.on = false
		u.editorNotice("No blame for "+path.Base(sel), "Git has no history of this file at that commit.")
		return
	}
	if ok && bv.src != b {
		bv.src, bv.heat = b, blameHeat(b)
	}
	commitAt := func(row int) (gitdiff.BlameCommit, int, bool) {
		if !ok || row < 0 || row >= len(v.rows) {
			return gitdiff.BlameCommit{}, 0, false
		}
		ci, line := v.blameOf(b, v.rows[row], byOld)
		if ci < 0 {
			return gitdiff.BlameCommit{}, 0, false
		}
		return b.Commits[ci], line, true
	}
	if c, line, have := commitAt(bv.cardRow); have {
		if bv.showDiff.Clicked(gtx) {
			u.showCommitOf(wt, sel, c, line)
		}
		if bv.copyHash.Clicked(gtx) {
			u.pendingCopy = c.Hash
		}
		if bv.openWeb.Clicked(gtx) {
			u.openCommitOnWeb(wt, c.Hash)
		}
	}
	type span struct{ row, y0, y1 int }
	var spans []span
	pos := v.list.Position
	y := -pos.Offset
	for i := pos.First; i < len(v.rows) && y < size.Y; i++ {
		h, laid := bv.heights[i]
		if !laid {
			break
		}
		spans = append(spans, span{i, y, y + h})
		y += h
	}
	rowAt := func(py int) int {
		for _, s := range spans {
			if py >= s.y0 && py < s.y1 {
				return s.row
			}
		}
		return -1
	}
	gtx.Constraints = layout.Exact(size)
	clicked := -1
	bv.menu.layoutLazy(u, gtx, func(gtx layout.Context) layout.Dimensions {
		return u.hoverArea(gtx, &bv.tip, func(gtx layout.Context) layout.Dimensions {
			for {
				ev, more := gtx.Event(pointer.Filter{Target: &bv.tag, Kinds: pointer.Press | pointer.Scroll, ScrollY: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20}})
				if !more {
					break
				}
				e, isPointer := ev.(pointer.Event)
				if !isPointer {
					continue
				}
				switch e.Kind {
				case pointer.Scroll:
					v.list.List.ScrollBy(e.Scroll.Y / float32(max(v.cellH, 1)))
				case pointer.Press:
					if e.Buttons == pointer.ButtonPrimary {
						clicked = rowAt(int(e.Position.Y))
					} else {
						bv.menuRow = rowAt(int(e.Position.Y))
					}
				}
			}
			area := clip.Rect{Max: size}.Push(gtx.Ops)
			event.Op(gtx.Ops, &bv.tag)
			pointer.CursorDefault.Add(gtx.Ops)
			area.Pop()
			if bv.tip.hovering && !bv.menu.area.Active() {
				under := rowAt(int(bv.tip.pos.Y))
				shown, _, _ := commitAt(bv.cardRow)
				now, _, _ := commitAt(under)
				bv.cardRow = bv.tip.follow(gtx, bv.cardRow, under, now.Hash == shown.Hash)
			}
			fillRectAt(gtx, image.Rectangle{Max: size}, theme.Surface)
			fillRectAt(gtx, image.Rect(size.X-1, 0, size.X, size.Y), theme.Border)
			if !ok {
				a := clip.Rect{Max: size}.Push(gtx.Ops)
				semanticArea(gtx, "diff:blame:loading")
				a.Pop()
				return layout.Dimensions{Size: size}
			}
			hover := -1
			if bv.tip.hovering || bv.tip.inBox {
				if bv.cardRow >= 0 && bv.cardRow < len(v.rows) {
					hover, _ = v.blameOf(b, v.rows[bv.cardRow], byOld)
				}
			}
			prev := -2
			for _, s := range spans {
				r := v.rows[s.row]
				if r.kind != diffLine {
					prev = -2
					continue
				}
				ci, _ := v.blameOf(b, r, byOld)
				rect := image.Rect(0, s.y0, size.X-1, s.y1)
				if ci >= 0 && ci == hover {
					fillRectAt(gtx, rect, theme.Hover)
				}
				hash := "none"
				if ci >= 0 {
					fillRectAt(gtx, image.Rect(0, s.y0, gtx.Dp(blameHeatW), s.y1), theme.BlameHeat[bv.heat[ci]])
					hash = shortHash(b.Commits[ci].Hash)
				}
				starts := ci >= 0 && ci != prev
				label := fmt.Sprintf("diff:blame:%d:%s", s.row, hash)
				if starts {
					if prev != -2 {
						fillRectAt(gtx, image.Rect(0, s.y0, size.X-1, s.y0+1), theme.BorderLight)
					}
					label += ":label"
					u.blameLabel(gtx, b.Commits[ci], s.y0, size.X, v.cellH, ci == hover)
				}
				a := clip.Rect(rect).Push(gtx.Ops)
				semanticArea(gtx, label)
				a.Pop()
				if ci >= 0 {
					prev = ci
				}
			}
			return layout.Dimensions{Size: size}
		})
	}, func() []menuItem {
		c, line, have := commitAt(bv.menuRow)
		items := []menuItem{
			{id: "blame-show-diff", label: "Show Commit Diff", disabled: !have, action: func() { u.showCommitOf(wt, sel, c, line) }},
			{id: "blame-copy-hash", label: "Copy Commit Hash", disabled: !have, action: func() { u.pendingCopy = c.Hash }},
		}
		if u.commitURL(wt, "x") != "" {
			items = append(items, menuItem{id: "blame-open-web", label: "Open on GitHub", disabled: !have, action: func() { u.openCommitOnWeb(wt, c.Hash) }})
		}
		return append(items, separator(), menuItem{id: "blame-close", label: "Close Annotations", action: func() { bv.on = false }})
	})
	if c, line, have := commitAt(clicked); have {
		u.showCommitOf(wt, sel, c, line)
		return
	}
	c, _, have := commitAt(bv.cardRow)
	if !have || !bv.tip.showing(gtx.Now) || u.modal() != "" || bv.menu.area.Active() {
		return
	}
	for _, s := range spans {
		if s.row == bv.cardRow {
			y := min(max(s.y0, 0), max(size.Y-gtx.Dp(130), 0))
			off := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
			u.commitCard(gtx, &bv.tip, wt, c, image.Pt(size.X, v.cellH), commitLinks{&bv.showDiff, &bv.copyHash, &bv.openWeb})
			off.Pop()
		}
	}
}
