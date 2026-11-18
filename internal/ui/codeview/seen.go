package codeview

import (
	"image"
	"time"
	"unsafe"

	"gioui.org/layout"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const readAfter = 1500 * time.Millisecond

type readTrack struct {
	built           string
	path, content   string
	keys            []string
	lineAt          map[*gitdiff.Line]int32
	blockOf         []int32
	done            []bool
	left            []int32
	seen            []bool
	marks           unsafe.Pointer
	all             bool
	quiet, reviewed bool
	since           map[int32]readSince
	frame           int
	sideOf          []bool
	noOf            []int32
	ofPair          map[int][]int32
	pairsOf         string
	pairs           []int
	wholeSince      time.Time
	wholeFor        string
	shown           listShown
	onRows          []int
	contentOf       struct {
		path, key   string
		files, pins unsafe.Pointer
	}
}

type readSince struct {
	at    time.Time
	frame int
}

func (t *readTrack) LineUnread(l *gitdiff.Line) bool {
	if l == nil || t.all || t.quiet || t.reviewed {
		return false
	}
	i, ok := t.lineAt[l]
	return ok && !t.done[i] && !t.seen[t.blockOf[i]]
}

func (v *DiffPane) rowUnread(r DiffRow) bool {
	if r.Kind != DiffLine || v.Read.all || v.Read.quiet || v.Read.reviewed {
		return false
	}
	return v.Read.LineUnread(r.Left) || v.Read.LineUnread(r.Right) || v.Read.LineUnread(r.Line)
}

func (v *DiffPane) decorateUnread(gtx layout.Context, r DiffRow, height int) {
	if v.rowUnread(r) {
		kit.FillRectAt(gtx, image.Rect(0, 0, gtx.Dp(2), height), theme.Accent)
	}
}

func (v *DiffPane) readRows(u *CodeView, gtx layout.Context, wt core.Worktree, rows []int) {
	t := &v.Read
	if !t.readStart(u) {
		return
	}
	for _, ri := range rows {
		if ri < 0 || ri >= len(v.Rows) {
			continue
		}
		r := v.Rows[ri]
		if r.Kind != DiffLine {
			continue
		}
		t.stamp(gtx, r.Left)
		t.stamp(gtx, r.Right)
		t.stamp(gtx, r.Line)
	}
	v.readSettle(u, gtx, wt)
}

func (t *readTrack) readStart(u *CodeView) bool {
	t.frame++
	if t.all || t.reviewed || len(t.done) == 0 || !u.Readable() {
		clear(t.since)
		return false
	}
	if t.since == nil {
		t.since = map[int32]readSince{}
	}
	return true
}

func (t *readTrack) stamp(gtx layout.Context, l *gitdiff.Line) {
	if l == nil || l.Kind == gitdiff.Context {
		return
	}
	if i, ok := t.lineAt[l]; ok {
		t.stampAt(gtx, i)
	}
}

func (t *readTrack) stampAt(gtx layout.Context, i int32) {
	if t.done[i] || t.seen[t.blockOf[i]] {
		return
	}
	s, on := t.since[i]
	if !on {
		s.at = gtx.Now
	}
	s.frame = t.frame
	t.since[i] = s
}

func (v *DiffPane) readSettle(u *CodeView, gtx layout.Context, wt core.Worktree) {
	t := &v.Read
	var newly []string
	wake := time.Time{}
	for i, s := range t.since {
		if s.frame != t.frame {
			delete(t.since, i)
			continue
		}
		if gtx.Now.Sub(s.at) < readAfter {
			if at := s.at.Add(readAfter); wake.IsZero() || at.Before(wake) {
				wake = at
			}
			continue
		}
		delete(t.since, i)
		t.done[i] = true
		b := t.blockOf[i]
		t.left[b]--
		if t.left[b] <= 0 && !t.seen[b] {
			t.seen[b] = true
			newly = append(newly, t.keys[b])
		}
	}
	if !wake.IsZero() {
		u.WakeAt(wake)
	}
	if len(newly) == 0 {
		return
	}
	all := true
	for _, s := range t.seen {
		all = all && s
	}
	cmd := core.SeeChanges{WorktreeID: wt.ID, Path: t.path, Changes: newly}
	if all {
		t.all = true
		cmd.Content = t.content
	}
	u.Sink().Push(cmd)
}

type listShown struct {
	items []shownItem
}

type shownItem struct{ i, h int }

func (s *listShown) reset() { s.items = s.items[:0] }

func (s *listShown) add(i, h int) { s.items = append(s.items, shownItem{i, h}) }

func (s *listShown) onScreen(pos layout.Position, top, bottom int, lineH func(i, h int) int, f func(i int)) {
	height := func(i int) (int, bool) {
		for _, it := range s.items {
			if it.i == i {
				return it.h, true
			}
		}
		return 0, false
	}
	y := -pos.Offset
	for i := pos.First; i < pos.First+pos.Count; i++ {
		h, ok := height(i)
		if !ok {
			break
		}
		if y >= top && y+lineH(i, h) <= bottom {
			f(i)
		}
		y += h
	}
}

func (v *DiffPane) readShown(u *CodeView, gtx layout.Context, wt core.Worktree, height int) {
	rows := v.Read.onRows[:0]
	v.Read.shown.onScreen(v.List.List.Position, 0, height, func(_, h int) int {
		if v.CellH > 0 {
			return min(h, v.CellH)
		}
		return h
	}, func(i int) { rows = append(rows, i) })
	v.Read.onRows = rows
	v.readRows(u, gtx, wt, rows)
}

func (v *DiffPane) readRenderedShown(u *CodeView, gtx layout.Context, wt core.Worktree, height int) {
	t := &v.Read
	if !t.readStart(u) {
		return
	}
	if t.pairsOf != v.Md.key+"\x00"+t.built {
		t.pairsOf = v.Md.key + "\x00" + t.built
		if t.ofPair == nil {
			t.ofPair = map[int][]int32{}
		}
		clear(t.ofPair)
		for i := range t.noOf {
			side := core.SideNew
			if t.sideOf[i] {
				side = core.SideOld
			}
			if p := v.mdPairOf(side, int(t.noOf[i])); p >= 0 {
				t.ofPair[p] = append(t.ofPair[p], int32(i))
			}
		}
	}
	pairs := t.pairs[:0]
	t.shown.onScreen(v.Md.list.List.Position, 0, height, func(_, h int) int { return min(h, height/2) }, func(i int) {
		if i >= len(v.Md.lines) {
			return
		}
		l := v.Md.lines[i]
		for p := l.Pair; p < l.Pair+max(l.Fold, 1); p++ {
			pairs = append(pairs, p)
		}
		if l.Zipped {
			pairs = append(pairs, l.Beside)
		}
	})
	t.pairs = pairs
	for _, p := range pairs {
		for _, i := range t.ofPair[p] {
			t.stampAt(gtx, i)
		}
	}
	v.readSettle(u, gtx, wt)
}

func (v *DiffPane) readWhole(u *CodeView, gtx layout.Context, wt core.Worktree) {
	t := &v.Read
	if t.all || t.reviewed || len(t.done) > 0 || t.content == "" || !u.Readable() {
		t.wholeSince = time.Time{}
		return
	}
	if t.wholeSince.IsZero() || t.wholeFor != t.content {
		t.wholeSince, t.wholeFor = gtx.Now, t.content
		u.WakeAt(gtx.Now.Add(readAfter))
		return
	}
	if at := t.wholeSince.Add(readAfter); gtx.Now.Before(at) {
		u.WakeAt(at)
		return
	}
	t.all, t.wholeSince = true, time.Time{}
	u.Sink().Push(core.SeeChanges{WorktreeID: wt.ID, Path: t.path, Content: t.content})
}
