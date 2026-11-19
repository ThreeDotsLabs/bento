package codeview

import (
	"slices"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/editor/buffer"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
)

type tickAnchors struct {
	path  string
	key   string
	off   []string
	hunks []tickAnchor
}

type tickAnchor struct {
	id       string
	from, to buffer.AnchorID
}

func (e *diffEdit) followTicks(u *CodeView, git gitdiff.FileDiff) {
	st := e.St
	ws, ok := u.State().Worktree(st.Wt)
	if !ok {
		return
	}
	off := ws.Changes.UntickedHunks[st.Path]
	t := &e.ticks
	if t.path == st.Path && t.key == e.gitKey && slices.Equal(t.off, off) {
		return
	}
	if t.path == st.Path && t.key != e.gitKey && e.touched {
		e.carryTicks(u, git, off)
	}
	for _, a := range t.hunks {
		st.Buf.RemoveAnchor(a.from)
		st.Buf.RemoveAnchor(a.to)
	}
	*t = tickAnchors{path: st.Path, key: e.gitKey, off: slices.Clone(off)}
	for _, h := range git.Hunks {
		if !slices.Contains(off, h.ID) {
			continue
		}
		from, to := newSideLines(h)
		t.hunks = append(t.hunks, tickAnchor{id: h.ID,
			from: st.Buf.AddAnchor(buffer.Pos{Line: from}, buffer.Left),
			to:   st.Buf.AddAnchor(buffer.Pos{Line: to}, buffer.Right)})
	}
}

func (e *diffEdit) carryTicks(u *CodeView, git gitdiff.FileDiff, off []string) {
	st := e.St
	for _, a := range e.ticks.hunks {
		if slices.ContainsFunc(git.Hunks, func(h gitdiff.Hunk) bool { return h.ID == a.id }) {
			continue
		}
		from, _ := st.Buf.Anchor(a.from)
		to, _ := st.Buf.Anchor(a.to)
		for _, h := range git.Hunks {
			s, t := newSideLines(h)
			if s <= to.Line && t >= from.Line && !slices.Contains(off, h.ID) {
				u.Sink().Push(core.TickHunk{WorktreeID: st.Wt, Path: st.Path, HunkID: h.ID, On: false})
			}
		}
		if slices.Contains(off, a.id) {
			u.Sink().Push(core.TickHunk{WorktreeID: st.Wt, Path: st.Path, HunkID: a.id, On: true})
		}
	}
}

func newSideLines(h gitdiff.Hunk) (from, to int) {
	from = max(h.NewStart-1, 0)
	if h.NewLines == 0 {
		from = h.NewStart
	}
	return from, from + max(h.NewLines, 1) - 1
}
