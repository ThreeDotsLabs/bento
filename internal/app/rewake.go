package app

import (
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type rewakes struct {
	mu sync.Mutex
	by map[core.ID]rewakeWords
}

type rewakeWords struct {
	agent core.ID
	text  string
}

func (a *App) syncRewake(agentID core.ID) {
	ag, ok := a.State.Agent(agentID)
	if !ok {
		return
	}
	r := &a.rewakes
	r.mu.Lock()
	defer r.mu.Unlock()
	if ag.Rewake == nil || ag.Rewake.Told {
		delete(r.by, ag.PaneID)
		return
	}
	if r.by == nil {
		r.by = map[core.ID]rewakeWords{}
	}
	r.by[ag.PaneID] = rewakeWords{agent: ag.ID, text: ag.Rewake.Text}
}

func (a *App) takeRewake(pane core.ID) string {
	r := &a.rewakes
	r.mu.Lock()
	defer r.mu.Unlock()
	w, ok := r.by[pane]
	if !ok {
		return ""
	}
	if !a.postIfRoom(func() { a.apply(a.clock(), core.RewakeTold{AgentID: w.agent}) }) {
		return ""
	}
	delete(r.by, pane)
	return w.text
}

func (a *App) tickRewakes(now time.Time) {
	for _, ag := range a.State.Agents {
		if due, ok := ag.RewakeDue(); ok && !now.Before(due) {
			a.apply(now, core.RewakeMissed{AgentID: ag.ID})
		}
	}
}

func (a *App) rewakeWake() (t time.Time, ok bool) {
	for _, ag := range a.State.Agents {
		if due, has := ag.RewakeDue(); has && (!ok || due.Before(t)) {
			t, ok = due, true
		}
	}
	return t, ok
}
