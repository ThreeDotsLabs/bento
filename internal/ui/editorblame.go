package ui

import (
	"fmt"
	"image"
	"image/color"
	"path"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/editor/buffer"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type blameSource interface {
	Blame(wt core.ID, rev, path string) (b *gitdiff.Blame, ok, failed bool)
	RevText(wt core.ID, rev, path string) (text string, ok, missing bool)
}

func (u *UI) blameSrc() blameSource {
	s, _ := u.editorSrc.(blameSource)
	return s
}

const (
	blameColumn    unit.Dp = 300
	blameHeatW     unit.Dp = 3
	blameDateW     unit.Dp = 70
	blameWhoW      unit.Dp = 72
	blameInlinePad         = 7
)

type blameView struct {
	on                          bool
	tag                         int
	tip                         tooltip
	menu                        menu
	menuLine, cardLine          int
	showDiff, copyHash, openWeb widget.Clickable
	src                         *gitdiff.Blame
	bufVer                      uint64
	gen                         uint64
	lines                       []int
	heat                        []int
}

func (st *editorState) shown() *editorState {
	if st.past != nil {
		return st.past
	}
	return st
}

func (v *editorPane) canBlame(u *UI, st *editorState) bool {
	if u.blameSrc() == nil || v.hosted || st.theirs {
		return false
	}
	if st.rev != "" {
		return true
	}
	if _, _, pane, ok := u.state.Pane(st.paneID); ok && pane.Scratch {
		return false
	}
	return !u.editorSrc.Untracked(st.wt, st.path)
}

func (v *editorPane) toggleBlame(u *UI, st *editorState) {
	if !st.blame.on && !v.canBlame(u, st) {
		return
	}
	st.blame.on = !st.blame.on
}

func (v *editorPane) blameWidth(u *UI, gtx layout.Context, st *editorState, size image.Point) int {
	if !st.blame.on || !v.canBlame(u, st) {
		return 0
	}
	return min(gtx.Dp(blameColumn), size.X/2)
}

func (v *editorPane) blameLines(u *UI, st *editorState) (b *gitdiff.Blame, ok, failed bool) {
	src := u.blameSrc()
	if src == nil || st.buf == nil {
		return nil, false, true
	}
	b, ok, failed = src.Blame(st.wt, st.rev, st.path)
	if !ok || b == nil {
		return nil, false, failed
	}
	bv := &st.blame
	if bv.src == b && bv.bufVer == st.buf.Version() && bv.gen == st.vcs.gen && bv.lines != nil {
		return b, true, false
	}
	bv.src, bv.bufVer, bv.gen = b, st.buf.Version(), st.vcs.gen
	n := gitLineCount(st.buf)
	switch {
	case st.rev != "":
		bv.lines = blameMap(nil, n)
	case st.vcs.ok:
		bv.lines = blameMap(st.vcs.changes, n)
	default:
		bv.lines = make([]int, n)
		for i := range bv.lines {
			bv.lines[i] = -1
		}
	}
	bv.heat = blameHeat(b)
	return b, true, false
}

func blameMap(changes []buffer.LineChange, n int) []int {
	lines := make([]int, n)
	old, cur := 0, 0
	for _, c := range changes {
		for ; cur < c.New0 && cur < n; cur, old = cur+1, old+1 {
			lines[cur] = old
		}
		for ; cur < c.New1 && cur < n; cur++ {
			lines[cur] = -1
		}
		old = c.Old1
	}
	for ; cur < n; cur, old = cur+1, old+1 {
		lines[cur] = old
	}
	return lines
}

func blameHeat(b *gitdiff.Blame) []int {
	oldest, newest := b.Span()
	span := newest.Sub(oldest)
	heat := make([]int, len(b.Commits))
	for i, c := range b.Commits {
		if span <= 0 {
			heat[i] = len(theme.BlameHeat) / 2
			continue
		}
		heat[i] = int(float64(c.Time.Sub(oldest)) / float64(span) * float64(len(theme.BlameHeat)-1))
	}
	return heat
}

func (bv *blameView) commitOf(b *gitdiff.Blame, line int) (commit, at int) {
	if b == nil || line < 0 || line >= len(bv.lines) {
		return -1, -1
	}
	at = bv.lines[line]
	if at < 0 || at >= len(b.Lines) {
		return -1, -1
	}
	return b.Lines[at], at
}

func blameRow(c gitdiff.BlameCommit) (date, who, subject string) {
	return c.Time.Format("02/01/2006"), surname(c.Author), c.Summary
}

func surname(author string) string {
	f := strings.Fields(author)
	if len(f) == 0 {
		return author
	}
	return f[len(f)-1]
}

func blameAge(now, t time.Time) string {
	d := now.Sub(t)
	day := 24 * time.Hour
	switch {
	case d < time.Hour:
		return "just now"
	case d < day:
		return plural(int(d/time.Hour), "hour ago", "hours ago")
	case d < 30*day:
		return plural(int(d/day), "day ago", "days ago")
	case d < 365*day:
		return plural(int(d/(30*day)), "month ago", "months ago")
	}
	return plural(int(d/(365*day)), "year ago", "years ago")
}

func shortHash(hash string) string {
	return hash[:min(len(hash), 7)]
}

func (v *editorPane) layoutBlame(u *UI, gtx layout.Context, st *editorState, wt core.Worktree, size image.Point) {
	bv := &st.blame
	b, ok, failed := v.blameLines(u, st)
	if failed {
		bv.on = false
		u.editorNotice("No blame for "+path.Base(st.path), "Git has no history of this file yet.")
		return
	}
	if ci, at := bv.commitOf(b, bv.cardLine); ci >= 0 {
		c := b.Commits[ci]
		if bv.showDiff.Clicked(gtx) {
			v.showCommit(u, st, c, b.Orig[at])
			return
		}
		if bv.copyHash.Clicked(gtx) {
			u.pendingCopy = c.Hash
		}
		if bv.openWeb.Clicked(gtx) {
			u.openCommitOnWeb(wt, c.Hash)
		}
	}
	gtx.Constraints = layout.Exact(size)
	clicked := -1
	bv.menu.layoutLazy(u, gtx, func(gtx layout.Context) layout.Dimensions {
		return u.hoverArea(gtx, &bv.tip, func(gtx layout.Context) layout.Dimensions {
			clicked = v.blameInput(gtx, st, size)
			if bv.tip.hovering && !bv.menu.area.Active() {
				under := v.lineAt(st, int(bv.tip.pos.Y)+st.scrollY)
				shown, _ := bv.commitOf(b, bv.cardLine)
				now, _ := bv.commitOf(b, under)
				bv.cardLine = bv.tip.follow(gtx, bv.cardLine, under, now == shown)
			}
			v.drawBlame(u, gtx, st, b, ok, size)
			return layout.Dimensions{Size: size}
		})
	}, func() []menuItem { return v.blameMenu(u, st, wt, b) })
	if ci, at := bv.commitOf(b, clicked); ci >= 0 {
		v.showCommit(u, st, b.Commits[ci], b.Orig[at])
		return
	}
	ci, _ := bv.commitOf(b, bv.cardLine)
	if ci < 0 || !bv.tip.showing(gtx.Now) || u.modal() != "" || bv.menu.area.Active() {
		return
	}
	v.blameCard(u, gtx, st, wt, b.Commits[ci], size)
}

func (v *editorPane) blameInput(gtx layout.Context, st *editorState, size image.Point) (clicked int) {
	bv := &st.blame
	clicked = -1
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &bv.tag, Kinds: pointer.Press | pointer.Scroll, ScrollY: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20}})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch e.Kind {
		case pointer.Scroll:
			st.scrollY = max(0, st.scrollY+int(e.Scroll.Y))
			v.clampScroll(st)
		case pointer.Press:
			line := v.lineAt(st, int(e.Position.Y)+st.scrollY)
			if e.Buttons == pointer.ButtonPrimary {
				clicked = line
			} else {
				bv.menuLine = line
			}
		}
	}
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	event.Op(gtx.Ops, &bv.tag)
	pointer.CursorDefault.Add(gtx.Ops)
	area.Pop()
	return clicked
}

func (v *editorPane) drawBlame(u *UI, gtx layout.Context, st *editorState, b *gitdiff.Blame, ok bool, size image.Point) {
	bv := &st.blame
	fillRectAt(gtx, image.Rectangle{Max: size}, theme.Surface)
	fillRectAt(gtx, image.Rect(size.X-1, 0, size.X, size.Y), theme.Border)
	if !ok {
		v.drawBlameLoading(gtx, st, size)
		return
	}
	hover := -1
	if bv.tip.hovering || bv.tip.inBox {
		hover, _ = bv.commitOf(b, bv.cardLine)
	}
	heatW := gtx.Dp(blameHeatW)
	n := gitLineCount(st.buf)
	first := v.lineAt(st, st.scrollY)
	prev := -2
	for line := first; line < n; line++ {
		y := v.lineTop(st, line) - st.scrollY
		if y >= size.Y {
			break
		}
		next := v.lineTop(st, line+1) - st.scrollY
		ci, _ := bv.commitOf(b, line)
		row := image.Rect(0, y, size.X-1, next)
		if ci >= 0 && ci == hover {
			fillRectAt(gtx, row, theme.Hover)
		}
		hash := "none"
		if ci >= 0 {
			fillRectAt(gtx, image.Rect(0, y, heatW, next), theme.BlameHeat[bv.heat[ci]])
			hash = shortHash(b.Commits[ci].Hash)
		}
		starts := ci != prev
		if starts && prev != -2 {
			fillRectAt(gtx, image.Rect(0, y, size.X-1, y+1), theme.BorderLight)
		}
		label := fmt.Sprintf("editor:blame:%d:%s", line+1, hash)
		if starts {
			label += ":label"
			if ci >= 0 {
				u.blameLabel(gtx, b.Commits[ci], y, size.X, v.cellH, ci == hover)
			} else {
				x := gtx.Dp(blameHeatW) + gtx.Dp(theme.PadSmall)
				u.blameText(gtx, x, y, size.X-x, v.cellH, theme.TextDim, "Not committed")
			}
		}
		area := clip.Rect(row).Push(gtx.Ops)
		semanticArea(gtx, label)
		area.Pop()
		prev = ci
	}
}

func (v *editorPane) drawBlameLoading(gtx layout.Context, st *editorState, size image.Point) {
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	semanticArea(gtx, "editor:blame:loading")
	area.Pop()
	x0, h := gtx.Dp(blameHeatW)+gtx.Dp(theme.PadSmall), gtx.Dp(6)
	first := v.lineAt(st, st.scrollY)
	for line := first; line < st.buf.LineCount(); line++ {
		y := v.lineTop(st, line) - st.scrollY
		if y >= size.Y {
			break
		}
		if line%4 != 0 {
			continue
		}
		cy := y + (v.cellH-h)/2
		x := x0
		for _, w := range []unit.Dp{52, 44, 90} {
			wpx := min(gtx.Dp(w), size.X-x-gtx.Dp(theme.PadSmall))
			if wpx <= 0 {
				break
			}
			fillRoundRectAt(gtx, image.Rect(x, cy, x+wpx, cy+h), theme.Border, h/2)
			x += gtx.Dp(w) + gtx.Dp(theme.Pad)
		}
	}
}

func (u *UI) blameLabel(gtx layout.Context, c gitdiff.BlameCommit, y, w, h int, lit bool) {
	date, who, subject := blameRow(c)
	ink, soft := theme.TextDim, theme.TextFaint
	if lit {
		ink, soft = theme.Text, theme.TextDim
	}
	pad, dateW, whoW := gtx.Dp(theme.PadSmall), gtx.Dp(blameDateW), gtx.Dp(blameWhoW)
	x := gtx.Dp(blameHeatW) + pad
	u.blameText(gtx, x, y, dateW, h, ink, date)
	x += dateW
	u.blameText(gtx, x, y, whoW, h, ink, who)
	x += whoW
	u.blameText(gtx, x, y, w-x-pad, h, soft, subject)
}

func (u *UI) blameText(gtx layout.Context, x, y, w, h int, c color.NRGBA, s string) {
	if w <= 0 {
		return
	}
	defer op.Offset(image.Pt(x, y)).Push(gtx.Ops).Pop()
	defer clip.Rect{Max: image.Pt(w, h)}.Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(image.Pt(w, h))
	layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Point{}
		gtx.Constraints.Max.X = w - gtx.Dp(theme.PadSmall)
		l := u.label(theme.FontUI, theme.TextSizeSmall, c, s)
		l.MaxLines = 1
		return l.Layout(gtx)
	})
}

func (v *editorPane) blameCard(u *UI, gtx layout.Context, st *editorState, wt core.Worktree, c gitdiff.BlameCommit, size image.Point) {
	bv := &st.blame
	y := min(max(v.lineTop(st, bv.cardLine)-st.scrollY, 0), max(size.Y-gtx.Dp(130), 0))
	defer op.Offset(image.Pt(0, y)).Push(gtx.Ops).Pop()
	u.commitCard(gtx, &bv.tip, wt, c, image.Pt(size.X, v.cellH), commitLinks{&bv.showDiff, &bv.copyHash, &bv.openWeb})
}

type commitLinks struct{ showDiff, copyHash, openWeb *widget.Clickable }

func (u *UI) commitCard(gtx layout.Context, tip *tooltip, wt core.Worktree, c gitdiff.BlameCommit, anchor image.Point, links commitLinks) {
	web := u.commitURL(wt, c.Hash) != ""
	u.stickyTooltipBox(gtx, tip, "tooltip:blame", anchor, tipRight, 420, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(u.label(theme.FontUIBold, theme.TextSizeNote, theme.Text, c.Summary).Layout),
			vspace(4),
			layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim,
				fmt.Sprintf("%s · %s · %s", c.Author, c.Time.Format("02/01/2006, 15:04"), blameAge(gtx.Now, c.Time))).Layout),
			vspace(2),
			layout.Rigid(u.area("blame-card:"+shortHash(c.Hash), u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, shortHash(c.Hash)).Layout)),
			vspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.link(gtx, links.showDiff, "blame-card:show-diff", "Show Diff")
					}),
					hspace(16),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.link(gtx, links.copyHash, "blame-card:copy-hash", "Copy Hash")
					}),
					hspace(16),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !web {
							return layout.Dimensions{}
						}
						return u.link(gtx, links.openWeb, "blame-card:open-web", "Open on GitHub")
					}),
				)
			}),
		)
	})
}

func (v *editorPane) blameMenu(u *UI, st *editorState, wt core.Worktree, b *gitdiff.Blame) []menuItem {
	bv := &st.blame
	ci, at := bv.commitOf(b, bv.menuLine)
	none := ci < 0
	var c gitdiff.BlameCommit
	orig := 0
	if !none {
		c, orig = b.Commits[ci], b.Orig[at]
	}
	items := []menuItem{
		{id: "blame-show-diff", label: "Show Commit Diff", disabled: none, action: func() { v.showCommit(u, st, c, orig) }},
		{id: "blame-copy-hash", label: "Copy Commit Hash", disabled: none, action: func() { u.pendingCopy = c.Hash }},
	}
	if u.commitURL(wt, "x") != "" {
		items = append(items, menuItem{id: "blame-open-web", label: "Open on GitHub", disabled: none, action: func() { u.openCommitOnWeb(wt, c.Hash) }})
	}
	return append(items,
		separator(),
		menuItem{id: "blame-previous", label: "Annotate Previous Revision", disabled: none || c.Previous == "", action: func() { v.annotatePrevious(u, st, c, orig) }},
		separator(),
		menuItem{id: "blame-close", label: "Close Annotations", action: func() { bv.on = false }},
	)
}

func (u *UI) commitURL(wt core.Worktree, hash string) string {
	if u.pulls == nil {
		return ""
	}
	list, loaded := u.pulls.PullRequests(wt.ID)
	if !loaded || list.Repo.Name == "" {
		return ""
	}
	return list.Repo.URL() + "/commit/" + hash
}

func (u *UI) openCommitOnWeb(wt core.Worktree, hash string) {
	if url := u.commitURL(wt, hash); url != "" {
		u.pulls.OpenURL(url)
	}
}

func (v *editorPane) inlineBlameLine(u *UI, st *editorState) int {
	if !u.state.Settings.Editor.InlineBlame || !st.focused || len(st.sels) != 1 || !st.sels[0].Range().Empty() || !v.canBlame(u, st) {
		return -1
	}
	return st.caret().Line
}

func (v *editorPane) inlineBlame(u *UI, st *editorState, line int, now time.Time) (text, hash string) {
	b, ok, _ := v.blameLines(u, st)
	if !ok {
		return "", ""
	}
	ci, _ := st.blame.commitOf(b, line)
	if ci < 0 {
		return "", ""
	}
	c := b.Commits[ci]
	return c.Author + ", " + blameAge(now, c.Time), shortHash(c.Hash)
}
