package codeview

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
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/editor/buffer"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type blameSource interface {
	Blame(wt core.ID, rev, path string) (b *gitdiff.Blame, ok, failed bool)
	RevText(wt core.ID, rev, path string) (text string, ok, missing bool)
}

func (u *CodeView) blameSrc() blameSource {
	s, _ := u.EditorSrc().(blameSource)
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
	tip                         kit.Tooltip
	menu                        menus.Menu
	menuLine, cardLine          int
	showDiff, copyHash, openWeb widget.Clickable
	src                         *gitdiff.Blame
	bufVer                      uint64
	gen                         uint64
	lines                       []int
	heat                        []int
}

func (st *EditorState) Shown() *EditorState {
	if st.past != nil {
		return st.past
	}
	return st
}

func (v *EditorPane) canBlame(u *CodeView, st *EditorState) bool {
	if u.blameSrc() == nil || v.hosted || st.theirs {
		return false
	}
	if st.rev != "" {
		return true
	}
	if _, _, pane, ok := u.State().Pane(st.paneID); ok && pane.Scratch {
		return false
	}
	return !u.EditorSrc().Untracked(st.Wt, st.Path)
}

func (v *EditorPane) toggleBlame(u *CodeView, st *EditorState) {
	if !st.blame.on && !v.canBlame(u, st) {
		if why := v.blameWhy(u, st); why != "" {
			u.saidAtCaret(st, st.Caret(), why, "")
		}
		return
	}
	st.blame.on = !st.blame.on
	if st.blame.on {
		u.CountUse(func(c *reportpb.Usage) { c.Editor.BlameShown++ })
	}
}

func (v *EditorPane) blameWidth(u *CodeView, gtx layout.Context, st *EditorState, size image.Point) int {
	if !st.blame.on || !v.canBlame(u, st) {
		return 0
	}
	return min(gtx.Dp(blameColumn), size.X/2)
}

func (v *EditorPane) blameLines(u *CodeView, st *EditorState) (b *gitdiff.Blame, ok, failed bool) {
	src := u.blameSrc()
	if src == nil || st.Buf == nil {
		return nil, false, true
	}
	b, ok, failed = src.Blame(st.Wt, st.rev, st.Path)
	if !ok || b == nil {
		return nil, false, failed
	}
	bv := &st.blame
	if bv.src == b && bv.bufVer == st.Buf.Version() && bv.gen == st.vcs.gen && bv.lines != nil {
		return b, true, false
	}
	bv.src, bv.bufVer, bv.gen = b, st.Buf.Version(), st.vcs.gen
	n := gitLineCount(st.Buf)
	switch {
	case st.rev != "":
		bv.lines = BlameMap(nil, n)
	case st.vcs.ok:
		bv.lines = BlameMap(st.vcs.changes, n)
	default:
		bv.lines = make([]int, n)
		for i := range bv.lines {
			bv.lines[i] = -1
		}
	}
	bv.heat = blameHeat(b)
	return b, true, false
}

func BlameMap(changes []buffer.LineChange, n int) []int {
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

func BlameRow(c gitdiff.BlameCommit) (date, who, subject string) {
	return c.Time.Format("02/01/2006"), surname(c.Author), c.Summary
}

func surname(author string) string {
	f := strings.Fields(author)
	if len(f) == 0 {
		return author
	}
	return f[len(f)-1]
}

func BlameAge(now, t time.Time) string {
	d := now.Sub(t)
	day := 24 * time.Hour
	switch {
	case d < time.Hour:
		return "just now"
	case d < day:
		return kit.Plural(int(d/time.Hour), "hour ago", "hours ago")
	case d < 30*day:
		return kit.Plural(int(d/day), "day ago", "days ago")
	case d < 365*day:
		return kit.Plural(int(d/(30*day)), "month ago", "months ago")
	}
	return kit.Plural(int(d/(365*day)), "year ago", "years ago")
}

func ShortHash(hash string) string {
	return hash[:min(len(hash), 7)]
}

func (v *EditorPane) layoutBlame(u *CodeView, gtx layout.Context, st *EditorState, wt core.Worktree, size image.Point) {
	bv := &st.blame
	b, ok, failed := v.blameLines(u, st)
	if failed {
		bv.on = false
		u.editorSaid("No blame for "+path.Base(st.Path), "Git has no history of this file yet.")
		return
	}
	if ci, at := bv.commitOf(b, bv.cardLine); ci >= 0 {
		c := b.Commits[ci]
		if bv.showDiff.Clicked(gtx) {
			v.showCommit(u, st, c, b.Orig[at])
			return
		}
		if bv.copyHash.Clicked(gtx) {
			u.SetPendingCopy(c.Hash)
		}
		if bv.openWeb.Clicked(gtx) {
			u.openCommitOnWeb(wt, c.Hash)
		}
	}
	gtx.Constraints = layout.Exact(size)
	clicked := -1
	bv.menu.LayoutLazy(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
		return u.HoverArea(gtx, &bv.tip, func(gtx layout.Context) layout.Dimensions {
			clicked = v.blameInput(gtx, st, size)
			if bv.tip.Hovering && !bv.menu.Area.Active() {
				under := v.lineAt(st, int(bv.tip.Pos.Y)+st.ScrollY)
				shown, _ := bv.commitOf(b, bv.cardLine)
				now, _ := bv.commitOf(b, under)
				bv.cardLine = bv.tip.Follow(gtx, bv.cardLine, under, now == shown)
			}
			v.drawBlame(u, gtx, st, b, ok, size)
			return layout.Dimensions{Size: size}
		})
	}, func() []menus.MenuItem { return v.blameMenu(u, st, wt, b) })
	if ci, at := bv.commitOf(b, clicked); ci >= 0 {
		v.showCommit(u, st, b.Commits[ci], b.Orig[at])
		return
	}
	ci, _ := bv.commitOf(b, bv.cardLine)
	if ci < 0 || !bv.tip.Showing(gtx.Now) || u.Modal() != "" || bv.menu.Area.Active() {
		return
	}
	v.blameCard(u, gtx, st, wt, b.Commits[ci], size)
}

func (v *EditorPane) blameInput(gtx layout.Context, st *EditorState, size image.Point) (clicked int) {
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
			st.ScrollY = max(0, st.ScrollY+int(e.Scroll.Y))
			v.clampScroll(st)
		case pointer.Press:
			line := v.lineAt(st, int(e.Position.Y)+st.ScrollY)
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

func (v *EditorPane) drawBlame(u *CodeView, gtx layout.Context, st *EditorState, b *gitdiff.Blame, ok bool, size image.Point) {
	bv := &st.blame
	kit.FillRectAt(gtx, image.Rectangle{Max: size}, theme.Surface)
	kit.FillRectAt(gtx, image.Rect(size.X-1, 0, size.X, size.Y), theme.Border)
	if !ok {
		v.drawBlameLoading(gtx, st, size)
		return
	}
	hover := -1
	if bv.tip.Hovering || bv.tip.InBox {
		hover, _ = bv.commitOf(b, bv.cardLine)
	}
	heatW := gtx.Dp(blameHeatW)
	n := gitLineCount(st.Buf)
	first := v.lineAt(st, st.ScrollY)
	prev := -2
	for line := first; line < n; line++ {
		y := v.LineTop(st, line) - st.ScrollY
		if y >= size.Y {
			break
		}
		next := v.LineTop(st, line+1) - st.ScrollY
		ci, _ := bv.commitOf(b, line)
		row := image.Rect(0, y, size.X-1, next)
		if ci >= 0 && ci == hover {
			kit.FillRectAt(gtx, row, theme.Hover)
		}
		hash := "none"
		if ci >= 0 {
			kit.FillRectAt(gtx, image.Rect(0, y, heatW, next), theme.BlameHeat[bv.heat[ci]])
			hash = ShortHash(b.Commits[ci].Hash)
		}
		starts := ci != prev
		if starts && prev != -2 {
			kit.FillRectAt(gtx, image.Rect(0, y, size.X-1, y+1), theme.BorderLight)
		}
		label := fmt.Sprintf("editor:blame:%d:%s", line+1, hash)
		if starts {
			label += ":label"
			if ci >= 0 {
				u.blameLabel(gtx, b.Commits[ci], y, size.X, v.CellH, ci == hover)
			} else {
				x := gtx.Dp(blameHeatW) + gtx.Dp(theme.PadSmall)
				u.blameText(gtx, x, y, size.X-x, v.CellH, theme.TextDim, "Not committed")
			}
		}
		area := clip.Rect(row).Push(gtx.Ops)
		kit.SemanticArea(gtx, label)
		area.Pop()
		prev = ci
	}
}

func (v *EditorPane) drawBlameLoading(gtx layout.Context, st *EditorState, size image.Point) {
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	kit.SemanticArea(gtx, "editor:blame:loading")
	area.Pop()
	x0, h := gtx.Dp(blameHeatW)+gtx.Dp(theme.PadSmall), gtx.Dp(6)
	first := v.lineAt(st, st.ScrollY)
	for line := first; line < st.Buf.LineCount(); line++ {
		y := v.LineTop(st, line) - st.ScrollY
		if y >= size.Y {
			break
		}
		if line%4 != 0 {
			continue
		}
		cy := y + (v.CellH-h)/2
		x := x0
		for _, w := range []unit.Dp{52, 44, 90} {
			wpx := min(gtx.Dp(w), size.X-x-gtx.Dp(theme.PadSmall))
			if wpx <= 0 {
				break
			}
			kit.FillRoundRectAt(gtx, image.Rect(x, cy, x+wpx, cy+h), theme.Border, h/2)
			x += gtx.Dp(w) + gtx.Dp(theme.Pad)
		}
	}
}

func (u *CodeView) blameLabel(gtx layout.Context, c gitdiff.BlameCommit, y, w, h int, lit bool) {
	date, who, subject := BlameRow(c)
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

func (u *CodeView) blameText(gtx layout.Context, x, y, w, h int, c color.NRGBA, s string) {
	if w <= 0 {
		return
	}
	defer op.Offset(image.Pt(x, y)).Push(gtx.Ops).Pop()
	defer clip.Rect{Max: image.Pt(w, h)}.Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Exact(image.Pt(w, h))
	layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Point{}
		gtx.Constraints.Max.X = w - gtx.Dp(theme.PadSmall)
		l := u.Label(theme.FontUI, theme.TextSizeSmall, c, s)
		l.MaxLines = 1
		return l.Layout(gtx)
	})
}

func (v *EditorPane) blameCard(u *CodeView, gtx layout.Context, st *EditorState, wt core.Worktree, c gitdiff.BlameCommit, size image.Point) {
	bv := &st.blame
	y := min(max(v.LineTop(st, bv.cardLine)-st.ScrollY, 0), max(size.Y-gtx.Dp(130), 0))
	defer op.Offset(image.Pt(0, y)).Push(gtx.Ops).Pop()
	u.commitCard(gtx, &bv.tip, wt, c, image.Pt(size.X, v.CellH), commitLinks{&bv.showDiff, &bv.copyHash, &bv.openWeb})
}

type commitLinks struct{ showDiff, copyHash, openWeb *widget.Clickable }

func (u *CodeView) commitCard(gtx layout.Context, tip *kit.Tooltip, wt core.Worktree, c gitdiff.BlameCommit, anchor image.Point, links commitLinks) {
	web := u.commitURL(wt, c.Hash) != ""
	u.StickyTooltipBox(gtx, tip, "tooltip:blame", anchor, kit.TipRight, 420, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(u.Label(theme.FontUIBold, theme.TextSizeNote, theme.Text, c.Summary).Layout),
			kit.Vspace(4),
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim,
				fmt.Sprintf("%s · %s · %s", c.Author, c.Time.Format("02/01/2006, 15:04"), BlameAge(gtx.Now, c.Time))).Layout),
			kit.Vspace(2),
			layout.Rigid(u.Area("blame-card:"+ShortHash(c.Hash), u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, ShortHash(c.Hash)).Layout)),
			kit.Vspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Link(gtx, links.showDiff, "blame-card:show-diff", "Show Diff")
					}),
					kit.Hspace(16),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Link(gtx, links.copyHash, "blame-card:copy-hash", "Copy Hash")
					}),
					kit.Hspace(16),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !web {
							return layout.Dimensions{}
						}
						return u.Link(gtx, links.openWeb, "blame-card:open-web", uiview.OpenOn(uiview.WordsOf(u.Pulls(), wt.ID)))
					}),
				)
			}),
		)
	})
}

func (v *EditorPane) blameMenu(u *CodeView, st *EditorState, wt core.Worktree, b *gitdiff.Blame) []menus.MenuItem {
	bv := &st.blame
	ci, at := bv.commitOf(b, bv.menuLine)
	why := noCommitWhy(ci >= 0, b != nil)
	var c gitdiff.BlameCommit
	orig := 0
	if ci >= 0 {
		c, orig = b.Commits[ci], b.Orig[at]
	}
	noEarlier := why
	if why == "" && c.Previous == "" {
		noEarlier = "no earlier revision"
	}
	items := []menus.MenuItem{
		menus.MenuItem{Id: "blame-show-diff", Label: "Show Commit Diff", Action: func() { v.showCommit(u, st, c, orig) }}.Unless(why),
		menus.MenuItem{Id: "blame-copy-hash", Label: "Copy Commit Hash", Action: func() { u.SetPendingCopy(c.Hash) }}.Unless(why),
	}
	if u.commitURL(wt, "x") != "" {
		items = append(items, menus.MenuItem{Id: "blame-open-web", Label: uiview.OpenOn(uiview.WordsOf(u.Pulls(), wt.ID)), Action: func() { u.openCommitOnWeb(wt, c.Hash) }}.Unless(why))
	}
	return append(items,
		menus.Separator(),
		menus.MenuItem{Id: "blame-previous", Label: "Annotate Previous Revision", Action: func() { v.annotatePrevious(u, st, c, orig) }}.Unless(noEarlier),
		menus.Separator(),
		menus.MenuItem{Id: "blame-close", Label: "Close Annotations", Action: func() { bv.on = false }},
	)
}

func (u *CodeView) commitURL(wt core.Worktree, hash string) string {
	if u.Pulls() == nil {
		return ""
	}
	list, loaded := u.Pulls().PullRequests(wt.ID)
	if !loaded || list.Repo.Name == "" {
		return ""
	}
	return list.Repo.URL() + "/commit/" + hash
}

func (u *CodeView) openCommitOnWeb(wt core.Worktree, hash string) {
	if url := u.commitURL(wt, hash); url != "" {
		u.Pulls().OpenURL(url)
	}
}

func (v *EditorPane) inlineBlameLine(u *CodeView, st *EditorState) int {
	if !u.State().Settings.Editor.InlineBlame || !st.Focused || len(st.Sels) != 1 || !st.Sels[0].Range().Empty() || !v.canBlame(u, st) {
		return -1
	}
	return st.Caret().Line
}

func (v *EditorPane) inlineBlame(u *CodeView, st *EditorState, line int, now time.Time) (text, hash string) {
	b, ok, _ := v.blameLines(u, st)
	if !ok {
		return "", ""
	}
	ci, _ := st.blame.commitOf(b, line)
	if ci < 0 {
		return "", ""
	}
	c := b.Commits[ci]
	return c.Author + ", " + BlameAge(now, c.Time), ShortHash(c.Hash)
}
