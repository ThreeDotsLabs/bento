package ui

import (
	"image"
	"time"
	"unsafe"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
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

func (v *diffPane) readSetup(wt core.Worktree, path, content string, quiet, reviewed bool) {
	t := &v.read
	if t.built != v.key || t.path != path {
		t.built, t.path = v.key, path
		t.keys = gitdiff.ChangeKeys(v.diff)
		if t.lineAt == nil {
			t.lineAt = map[*gitdiff.Line]int32{}
		}
		clear(t.lineAt)
		t.blockOf, t.done = t.blockOf[:0], t.done[:0]
		t.left = t.left[:0]
		t.sideOf, t.noOf, t.pairsOf = t.sideOf[:0], t.noOf[:0], ""
		b := int32(0)
		for hi := range v.diff.Hunks {
			lines := v.diff.Hunks[hi].Lines
			for i := 0; i < len(lines); {
				if lines[i].Kind == gitdiff.Context {
					i++
					continue
				}
				n := int32(0)
				for i < len(lines) && lines[i].Kind == gitdiff.Removed {
					t.lineAt[&lines[i]] = int32(len(t.done))
					t.blockOf, t.done = append(t.blockOf, b), append(t.done, false)
					t.sideOf, t.noOf = append(t.sideOf, true), append(t.noOf, int32(lines[i].OldNo))
					i, n = i+1, n+1
				}
				for i < len(lines) && lines[i].Kind == gitdiff.AddedLine {
					t.lineAt[&lines[i]] = int32(len(t.done))
					t.blockOf, t.done = append(t.blockOf, b), append(t.done, false)
					t.sideOf, t.noOf = append(t.sideOf, false), append(t.noOf, int32(lines[i].NewNo))
					i, n = i+1, n+1
				}
				t.left = append(t.left, n)
				b++
			}
		}
		clear(t.since)
		t.seen = t.seen[:0]
	}
	t.quiet, t.reviewed = quiet, reviewed
	if at := mapAt(wt.Review.Seen); at != t.marks || t.content != content || len(t.seen) != len(t.keys) {
		t.marks, t.content = at, content
		t.all = wt.Review.Seen.Has(path, content)
		t.seen = t.seen[:0]
		for _, k := range t.keys {
			t.seen = append(t.seen, t.all || wt.Review.Seen.HasChange(path, k))
		}
		if !t.all && len(t.keys) > 0 {
			t.all = true
			for _, s := range t.seen {
				t.all = t.all && s
			}
		}
	}
}

func (t *readTrack) lineUnread(l *gitdiff.Line) bool {
	if l == nil || t.all || t.quiet || t.reviewed {
		return false
	}
	i, ok := t.lineAt[l]
	return ok && !t.done[i] && !t.seen[t.blockOf[i]]
}

func (v *diffPane) rowUnread(r diffRow) bool {
	if r.kind != diffLine || v.read.all || v.read.quiet || v.read.reviewed {
		return false
	}
	return v.read.lineUnread(r.left) || v.read.lineUnread(r.right) || v.read.lineUnread(r.line)
}

func (v *diffPane) decorateUnread(gtx layout.Context, r diffRow, height int) {
	if v.rowUnread(r) {
		fillRectAt(gtx, image.Rect(0, 0, gtx.Dp(2), height), theme.Accent)
	}
}

func (u *UI) readable() bool {
	return u.windowFocused && u.modal() == ""
}

func (v *diffPane) readRows(u *UI, gtx layout.Context, wt core.Worktree, rows []int) {
	t := &v.read
	if !t.readStart(u) {
		return
	}
	for _, ri := range rows {
		if ri < 0 || ri >= len(v.rows) {
			continue
		}
		r := v.rows[ri]
		if r.kind != diffLine {
			continue
		}
		t.stamp(gtx, r.left)
		t.stamp(gtx, r.right)
		t.stamp(gtx, r.line)
	}
	v.readSettle(u, gtx, wt)
}

func (t *readTrack) readStart(u *UI) bool {
	t.frame++
	if t.all || t.reviewed || len(t.done) == 0 || !u.readable() {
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

func (v *diffPane) readSettle(u *UI, gtx layout.Context, wt core.Worktree) {
	t := &v.read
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
		u.wakeAt(wake)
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
	u.sink.Push(cmd)
}

type listShown struct {
	items []shownItem
}

type shownItem struct{ i, h int }

func (s *listShown) reset()       { s.items = s.items[:0] }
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

func (v *diffPane) readShown(u *UI, gtx layout.Context, wt core.Worktree, height int) {
	rows := v.read.onRows[:0]
	v.read.shown.onScreen(v.list.List.Position, 0, height, func(_, h int) int {
		if v.cellH > 0 {
			return min(h, v.cellH)
		}
		return h
	}, func(i int) { rows = append(rows, i) })
	v.read.onRows = rows
	v.readRows(u, gtx, wt, rows)
}

func (u *UI) diffContent(wt core.Worktree, v *diffPane, sel string) string {
	var ch gitdiff.Changes
	ok := false
	src := srcScope
	switch {
	case !v.scope.All() && u.history != nil:
		ch, ok = u.history.ScopeChanges(wt.ID, v.pr, v.scope)
	case v.branch && u.branches != nil:
		ch, ok = u.branches.BranchChanges(wt.ID)
	case v.pr > 0 && u.pulls != nil:
		ch, ok = u.pulls.PRChanges(wt.ID, v.pr)
	case u.changes != nil:
		ch, ok = u.changes.Changes(wt.ID)
		src = srcDraft
	}
	if !ok {
		return ""
	}
	c := &v.read.contentOf
	if c.path == sel && c.files == sliceAt(ch.Files) && c.pins == sliceAt(wt.Changes.Pinned) {
		return c.key
	}
	c.path, c.files, c.pins, c.key = sel, sliceAt(ch.Files), sliceAt(wt.Changes.Pinned), ""
	for _, f := range ch.Files {
		if f.Path != sel {
			continue
		}
		var hashes map[string]string
		if src == srcDraft {
			if ins, ok := u.changes.Insights(wt.ID); ok {
				hashes = ins.Hashes
			}
		}
		c.key = shipContent(wt, f, src, v.scope, ch.Base, hashes)
		if c.key == "" {
			c.path = ""
		}
		break
	}
	return c.key
}

func (v *diffPane) readRenderedShown(u *UI, gtx layout.Context, wt core.Worktree, height int) {
	t := &v.read
	if !t.readStart(u) {
		return
	}
	if t.pairsOf != v.md.key+"\x00"+t.built {
		t.pairsOf = v.md.key + "\x00" + t.built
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
	t.shown.onScreen(v.md.list.List.Position, 0, height, func(_, h int) int { return min(h, height/2) }, func(i int) {
		if i >= len(v.md.lines) {
			return
		}
		l := v.md.lines[i]
		for p := l.pair; p < l.pair+max(l.fold, 1); p++ {
			pairs = append(pairs, p)
		}
		if l.zipped {
			pairs = append(pairs, l.beside)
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

func (v *diffPane) readWhole(u *UI, gtx layout.Context, wt core.Worktree) {
	t := &v.read
	if t.all || t.reviewed || len(t.done) > 0 || t.content == "" || !u.readable() {
		t.wholeSince = time.Time{}
		return
	}
	if t.wholeSince.IsZero() || t.wholeFor != t.content {
		t.wholeSince, t.wholeFor = gtx.Now, t.content
		u.wakeAt(gtx.Now.Add(readAfter))
		return
	}
	if at := t.wholeSince.Add(readAfter); gtx.Now.Before(at) {
		u.wakeAt(at)
		return
	}
	t.all, t.wholeSince = true, time.Time{}
	u.sink.Push(core.SeeChanges{WorktreeID: wt.ID, Path: t.path, Content: t.content})
}
