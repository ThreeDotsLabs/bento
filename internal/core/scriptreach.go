package core

import (
	"slices"
	"strings"
	"time"
)

func PendingKey(items []GrantItem) string {
	keys := make([]string, 0, len(items))
	for _, g := range items {
		keys = append(keys, string(g.Kind)+"\x00"+strings.TrimSpace(g.Value)+"\x00"+g.Where)
	}
	slices.Sort(keys)
	keys = slices.Compact(keys)
	return strings.Join(keys, "\x01")
}

type ScriptBatch struct {
	SpaceID ID
	Key     string
	Answer  ScriptAnswer
	At      time.Time
}

type PaneScriptsSettled struct{ PaneIDs []ID }

func (PaneScriptsSettled) isEvent() {}

func (s *State) PanesAskingAlike(pane ID) []ID {
	p := s.pane(pane)
	sp := s.spaceOfPane(pane)
	if p == nil || sp == nil || p.Sandbox.Phase != PhaseNeedsGrant || len(p.Sandbox.Pending) == 0 {
		return nil
	}
	key := PendingKey(p.Sandbox.Pending)
	out := []ID{pane}
	s.eachPaneOrTry(sp, func(q *Pane) {
		if q.ID != pane && q.Sandbox.Phase == PhaseNeedsGrant && len(q.Sandbox.Pending) > 0 && PendingKey(q.Sandbox.Pending) == key {
			out = append(out, q.ID)
		}
	})
	return out
}

func eachPane(sp *Space, f func(*Pane)) {
	for i := range sp.Worktrees {
		for j := range sp.Worktrees[i].Tabs {
			t := &sp.Worktrees[i].Tabs[j]
			for k := range t.Panes {
				f(&t.Panes[k])
			}
		}
	}
}

func (s *State) eachPaneOrTry(sp *Space, f func(*Pane)) {
	eachPane(sp, f)
	if t, ok := s.SandboxTryOf(sp.ID); ok && t.Going() {
		f(t.Pane())
	}
}

func (s *State) decided(sp *Space, g GrantItem) bool {
	if s.Sandboxing.Granted(g.Kind, sp.ID, sp.Repo(), g.Value) {
		return true
	}
	return g.Kind == GrantCommand && s.Sandboxing.Refusal(sp.Repo(), ScriptSandbox, g.Value).Never
}

func (s *State) settledPending(sp *Space, pending []GrantItem) []GrantItem {
	return slices.DeleteFunc(slices.Clone(pending), func(g GrantItem) bool { return s.decided(sp, g) })
}

func (s *State) batchFor(sp ID, key string, began time.Time) (ScriptBatch, bool) {
	if began.IsZero() {
		return ScriptBatch{}, false
	}
	for _, b := range s.ScriptBatches {
		if b.SpaceID == sp && b.Key == key && began.Before(b.At) {
			return b, true
		}
	}
	return ScriptBatch{}, false
}

func (a *applier) keepBatch(b ScriptBatch) {
	a.s.ScriptBatches = slices.DeleteFunc(slices.Clone(a.s.ScriptBatches), func(x ScriptBatch) bool { return x.SpaceID == b.SpaceID && x.Key == b.Key })
	a.s.ScriptBatches = append(a.s.ScriptBatches, b)
}

func commandTexts(pending []GrantItem) []string {
	var texts []string
	for _, g := range pending {
		if g.Kind == GrantCommand {
			texts = append(texts, strings.TrimSpace(g.Value))
		}
	}
	return texts
}

func (a *applier) arriveAtApprovals(p *Pane) Event {
	sp := a.s.spaceOfPane(p.ID)
	if sp == nil || len(p.Sandbox.Pending) == 0 {
		return nil
	}
	left := a.s.settledPending(sp, p.Sandbox.Pending)
	if len(left) == 0 {
		return PaneScriptsSettled{PaneIDs: []ID{p.ID}}
	}
	p.Sandbox.Pending = left
	if b, ok := a.s.batchFor(sp.ID, PendingKey(left), p.Sandbox.Began); ok {
		return PaneScriptsAnswered{PaneID: p.ID, PaneIDs: []ID{p.ID}, Texts: commandTexts(left), Answer: b.Answer}
	}
	return nil
}

func (a *applier) settleWaitingStarts(skip []ID) {
	var settled []ID
	for i := range a.s.Spaces {
		sp := &a.s.Spaces[i]
		a.s.eachPaneOrTry(sp, func(p *Pane) {
			if p.Sandbox.Phase != PhaseNeedsGrant || len(p.Sandbox.Pending) == 0 || slices.Contains(skip, p.ID) {
				return
			}
			left := a.s.settledPending(sp, p.Sandbox.Pending)
			switch {
			case len(left) == 0:
				settled = append(settled, p.ID)
			case len(left) < len(p.Sandbox.Pending):
				p.Sandbox.Pending = left
				a.emit(PaneSandboxChanged{p.ID})
			}
		})
	}
	if len(settled) > 0 {
		a.emit(PaneScriptsSettled{PaneIDs: settled})
	}
}
