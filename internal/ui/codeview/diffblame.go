package codeview

import (
	"fmt"
	"image"
	"path"
	"slices"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type diffHeadSource interface {
	DiffHead(wt core.ID, pr int) (rev string, ok bool)
}

type diffBlame struct {
	on                          bool
	tag                         int
	tip                         kit.Tooltip
	menu                        menus.Menu
	menuRow, cardRow            int
	showDiff, copyHash, openWeb widget.Clickable
	heights                     map[int]int
	src                         *gitdiff.Blame
	heat                        []int
}

func (v *DiffPane) blameRev(u *CodeView, wt core.Worktree) (rev string, byOld, ok bool) {
	if v.Quiet || v.doc != nil || u.blameSrc() == nil || v.Diff.Binary {
		return "", false, false
	}
	if v.Commit != "" {
		return v.Commit, false, true
	}
	if !v.scope.All() {
		return v.scope.To, false, true
	}
	if v.Pr == 0 && !v.Branch {
		return "", true, !u.State().Settings.ChangesStaged
	}
	if v.branchOnDisk() && v.loose(u, wt) {
		if v.Listed == core.BranchUncommitted || u.Branches() == nil {
			return "", true, true
		}
		info, ok := u.Branches().BranchInfo(wt.ID)
		return info.Point.MergeBase, true, ok
	}
	heads, has := u.EditorSrc().(diffHeadSource)
	if !has {
		return "", false, false
	}
	pr := 0
	if !v.Branch {
		pr = v.Pr
	}
	rev, ok = heads.DiffHead(wt.ID, pr)
	return rev, false, ok
}

func (v *DiffPane) loose(u *CodeView, wt core.Worktree) bool {
	if v.Listed == core.BranchUncommitted {
		return true
	}
	if u.Changes() == nil {
		return false
	}
	ch, _ := u.Changes().Changes(wt.ID)
	return slices.ContainsFunc(ch.Files, func(f gitdiff.File) bool { return f.Path == v.Path || f.OldPath == v.Path })
}

func (v *DiffPane) canBlame(u *CodeView, wt core.Worktree, sel string) bool {
	return v.blameWhy(u, wt, sel) == ""
}

func (v *DiffPane) blameWhy(u *CodeView, wt core.Worktree, sel string) string {
	_, byOld, ok := v.blameRev(u, wt)
	switch {
	case v.Diff.Binary:
		return "A binary file has no lines to annotate"
	case !ok && v.doc == nil && v.ownChanges() && u.State().Settings.ChangesStaged:
		return "The diff shows staged and unstaged changes apart: choose Show Changes in the Commit window's View Options first"
	case !ok && v.doc == nil && v.Commit == "" && v.scope.All() && (v.Pr != 0 || v.Branch):
		return "The commits of this diff aren't read yet"
	case !ok:
		return "git has no history of what this diff shows"
	case byOld && u.EditorSrc().Untracked(wt.ID, sel):
		return notTracked(sel)
	case byOld && v.branchOnDisk() && newFileDiff(v.Diff):
		return "The branch added this file: its base has no lines to annotate"
	}
	return ""
}

func noCommitWhy(have, read bool) string {
	switch {
	case have:
		return ""
	case !read:
		return "reading the history"
	}
	return "not committed yet"
}

func (v *DiffPane) toggleBlame(u *CodeView) {
	v.blame.on = !v.blame.on
	if v.blame.on {
		u.CountUse(func(c *reportpb.Usage) { c.Editor.BlameShown++ })
	}
}

func (v *DiffPane) blameWidth(u *CodeView, gtx layout.Context, wt core.Worktree, sel string, size image.Point) int {
	if !v.blame.on || !v.canBlame(u, wt, sel) {
		return 0
	}
	return min(gtx.Dp(blameColumn), size.X/3)
}

func (v *DiffPane) blameOf(b *gitdiff.Blame, r DiffRow, byOld bool) (commit, line int) {
	if b == nil || r.Kind != DiffLine {
		return -1, 0
	}
	for _, l := range []*gitdiff.Line{r.Left, r.Right, r.Line} {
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

func (v *DiffPane) layoutBlame(u *CodeView, gtx layout.Context, wt core.Worktree, sel string, size image.Point) {
	bv := &v.blame
	rev, byOld, _ := v.blameRev(u, wt)
	b, ok, failed := u.blameSrc().Blame(wt.ID, rev, sel)
	if failed {
		bv.on = false
		u.editorSaid("No blame for "+path.Base(sel), "Git has no history of this file at that commit.")
		return
	}
	if ok && bv.src != b {
		bv.src, bv.heat = b, blameHeat(b)
	}
	commitAt := func(row int) (gitdiff.BlameCommit, int, bool) {
		if !ok || row < 0 || row >= len(v.Rows) {
			return gitdiff.BlameCommit{}, 0, false
		}
		ci, line := v.blameOf(b, v.Rows[row], byOld)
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
			u.SetPendingCopy(c.Hash)
		}
		if bv.openWeb.Clicked(gtx) {
			u.openCommitOnWeb(wt, c.Hash)
		}
	}
	type span struct{ row, y0, y1 int }
	var spans []span
	pos := v.List.Position
	y := -pos.Offset
	for i := pos.First; i < len(v.Rows) && y < size.Y; i++ {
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
	bv.menu.LayoutLazy(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
		return u.HoverArea(gtx, &bv.tip, func(gtx layout.Context) layout.Dimensions {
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
					v.List.List.ScrollBy(e.Scroll.Y / float32(max(v.CellH, 1)))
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
			if bv.tip.Hovering && !bv.menu.Area.Active() {
				under := rowAt(int(bv.tip.Pos.Y))
				shown, _, _ := commitAt(bv.cardRow)
				now, _, _ := commitAt(under)
				bv.cardRow = bv.tip.Follow(gtx, bv.cardRow, under, now.Hash == shown.Hash)
			}
			kit.FillRectAt(gtx, image.Rectangle{Max: size}, theme.Surface)
			kit.FillRectAt(gtx, image.Rect(size.X-1, 0, size.X, size.Y), theme.Border)
			if !ok {
				a := clip.Rect{Max: size}.Push(gtx.Ops)
				kit.SemanticArea(gtx, "diff:blame:loading")
				a.Pop()
				return layout.Dimensions{Size: size}
			}
			hover := -1
			if bv.tip.Hovering || bv.tip.InBox {
				if bv.cardRow >= 0 && bv.cardRow < len(v.Rows) {
					hover, _ = v.blameOf(b, v.Rows[bv.cardRow], byOld)
				}
			}
			prev := -2
			for _, s := range spans {
				r := v.Rows[s.row]
				if r.Kind != DiffLine {
					prev = -2
					continue
				}
				ci, _ := v.blameOf(b, r, byOld)
				rect := image.Rect(0, s.y0, size.X-1, s.y1)
				if ci >= 0 && ci == hover {
					kit.FillRectAt(gtx, rect, theme.Hover)
				}
				hash := "none"
				if ci >= 0 {
					kit.FillRectAt(gtx, image.Rect(0, s.y0, gtx.Dp(blameHeatW), s.y1), theme.BlameHeat[bv.heat[ci]])
					hash = ShortHash(b.Commits[ci].Hash)
				}
				starts := ci >= 0 && ci != prev
				label := fmt.Sprintf("diff:blame:%d:%s", s.row, hash)
				if starts {
					if prev != -2 {
						kit.FillRectAt(gtx, image.Rect(0, s.y0, size.X-1, s.y0+1), theme.BorderLight)
					}
					label += ":label"
					u.blameLabel(gtx, b.Commits[ci], s.y0, size.X, v.CellH, ci == hover)
				}
				a := clip.Rect(rect).Push(gtx.Ops)
				kit.SemanticArea(gtx, label)
				a.Pop()
				if ci >= 0 {
					prev = ci
				}
			}
			return layout.Dimensions{Size: size}
		})
	}, func() []menus.MenuItem {
		c, line, have := commitAt(bv.menuRow)
		why := noCommitWhy(have, ok)
		items := []menus.MenuItem{
			menus.MenuItem{Id: "blame-show-diff", Label: "Show Commit Diff", Action: func() { u.showCommitOf(wt, sel, c, line) }}.Unless(why),
			menus.MenuItem{Id: "blame-copy-hash", Label: "Copy Commit Hash", Action: func() { u.SetPendingCopy(c.Hash) }}.Unless(why),
		}
		if u.commitURL(wt, "x") != "" {
			items = append(items, menus.MenuItem{Id: "blame-open-web", Label: uiview.OpenOn(uiview.WordsOf(u.Pulls(), wt.ID)), Action: func() { u.openCommitOnWeb(wt, c.Hash) }}.Unless(why))
		}
		return append(items, menus.Separator(), menus.MenuItem{Id: "blame-close", Label: "Close Annotations", Action: func() { bv.on = false }})
	})
	if c, line, have := commitAt(clicked); have {
		u.showCommitOf(wt, sel, c, line)
		return
	}
	c, _, have := commitAt(bv.cardRow)
	if !have || !bv.tip.Showing(gtx.Now) || u.Modal() != "" || bv.menu.Area.Active() {
		return
	}
	for _, s := range spans {
		if s.row == bv.cardRow {
			y := min(max(s.y0, 0), max(size.Y-gtx.Dp(130), 0))
			off := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
			u.commitCard(gtx, &bv.tip, wt, c, image.Pt(size.X, v.CellH), commitLinks{&bv.showDiff, &bv.copyHash, &bv.openWeb})
			off.Pop()
		}
	}
}
