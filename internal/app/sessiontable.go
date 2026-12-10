package app

import (
	"iter"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type sessionTable struct {
	m map[core.ID]*session
}

func (t *sessionTable) put(pane core.ID, s *session) {
	if t.m == nil {
		t.m = map[core.ID]*session{}
	}
	t.m[pane] = s
}

func (t *sessionTable) get(pane core.ID) *session { return t.m[pane] }

func (t *sessionTable) lookup(pane core.ID) (*session, bool) {
	s, ok := t.m[pane]
	return s, ok
}

func (t *sessionTable) take(pane core.ID) (*session, bool) {
	s, ok := t.m[pane]
	if ok {
		delete(t.m, pane)
	}
	return s, ok
}

func (t *sessionTable) each() iter.Seq2[core.ID, *session] {
	return func(yield func(core.ID, *session) bool) {
		for pane, s := range t.m {
			if !yield(pane, s) {
				return
			}
		}
	}
}

func (t *sessionTable) len() int { return len(t.m) }
