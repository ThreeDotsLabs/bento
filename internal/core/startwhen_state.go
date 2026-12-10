package core

import (
	"slices"
	"time"
)

const othersWaitFrom = 3 * time.Second

func (p Pane) StartStepNow() (StartStep, bool) {
	for _, steps := range [][]StartStep{p.Sandbox.Steps, p.Starting.Steps} {
		for _, st := range steps {
			if st.State == StepNow {
				return st, true
			}
		}
	}
	return StartStep{}, false
}

func (p Pane) StartSteps() []StartStep {
	return append(slices.Clone(p.Sandbox.Steps), p.Starting.Steps...)
}

func HeldWait(st StartStep, now time.Time) (StepWait, bool) {
	waits := slices.Clone(st.Waits)
	slices.SortStableFunc(waits, func(x, y StepWait) int { return x.Since.Compare(y.Since) })
	for _, w := range waits {
		if WaitHeld(w, now) {
			return w, true
		}
	}
	return StepWait{}, false
}

func (s *State) OtherStartsWaiting(pane ID, who string, now time.Time) (int, time.Time) {
	_, mine, _, ok := s.Pane(pane)
	if !ok || who == "" {
		return 0, time.Time{}
	}
	n := 0
	var oldest time.Time
	for i := range s.Spaces {
		for j := range s.Spaces[i].Worktrees {
			wt := &s.Spaces[i].Worktrees[j]
			if wt.RemEnv != mine.RemEnv {
				continue
			}
			for k := range wt.Tabs {
				for i := range wt.Tabs[k].Panes {
					p := &wt.Tabs[k].Panes[i]
					if p.ID == pane {
						continue
					}
					st, ok := p.StartStepNow()
					if !ok {
						continue
					}
					var first time.Time
					for _, w := range st.Waits {
						if w.Who == who && w.Ended.IsZero() && since(w.Since, now) >= othersWaitFrom && (first.IsZero() || w.Since.Before(first)) {
							first = w.Since
						}
					}
					if first.IsZero() {
						continue
					}
					n++
					if oldest.IsZero() || first.Before(oldest) {
						oldest = first
					}
				}
			}
		}
	}
	return n, oldest
}
