package app

import (
	"math"
	"reflect"
	"slices"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/perf"
)

const holdFactsEvery = time.Second

const (
	holdTimes = 10
	holdFrom  = 10 * time.Second
)

func (a *App) tickStartHolds(now time.Time) {
	if now.Before(a.holdsAt) {
		return
	}
	a.holdsAt = now.Add(holdFactsEvery)
	type held struct {
		pane  core.ID
		place core.ID
		wait  core.StepWait
	}
	var helds []held
	var clear []core.ID
	for i := range a.State.Spaces {
		for j := range a.State.Spaces[i].Worktrees {
			wt := &a.State.Spaces[i].Worktrees[j]
			for k := range wt.Tabs {
				for _, p := range wt.Tabs[k].Panes {
					st, ok := p.StartStepNow()
					w, isHeld := core.HeldWait(st, now)
					if ok && isHeld {
						helds = append(helds, held{pane: p.ID, place: wt.RemEnv, wait: w})
					} else if !reflect.DeepEqual(p.StartHold, core.HoldFacts{}) {
						clear = append(clear, p.ID)
					}
				}
			}
		}
	}
	for _, id := range clear {
		a.apply(now, core.SetStartHold{PaneID: id})
	}
	if len(helds) == 0 {
		return
	}
	var starts []perf.StartTrace
	if st := a.perfStore(); st != nil {
		starts = st.Starts()
	}
	for _, h := range helds {
		f := a.holdFacts(h.pane, h.place, h.wait, starts, now)
		if _, _, p, ok := a.State.Pane(h.pane); ok && !reflect.DeepEqual(p.StartHold, f) {
			a.apply(now, core.SetStartHold{PaneID: h.pane, Facts: f})
		}
	}
}

func (a *App) holdFacts(pane, place core.ID, w core.StepWait, starts []perf.StartTrace, now time.Time) core.HoldFacts {
	f := core.HoldFacts{Who: w.Who}
	f.Others, f.OthersSince = a.State.OtherStartsWaiting(pane, w.Who, now)
	if place == "" && w.Who == "Docker" {
		f.Calls = callsNow(a.perfStore().EngineCallsUnderWay(), now)
	}
	if st := a.perfStore(); st != nil {
		if load, warm := st.MacLoad(); warm && load.Cores > 0 {
			f.CoresUsed, f.Cores = int(math.Round(load.CPU/100)), load.Cores
		}
	}
	if a.World.MemoryPressure != nil && a.World.MemoryPressure() == "critical" {
		f.MemoryShort = true
	}
	f.HoldsToday = holdsToday(startsIn(starts, string(place)), now)
	return f
}

func callsNow(calls []perf.CallUnderWay, now time.Time) []core.EngineCallNow {
	var out []core.EngineCallNow
	for _, c := range calls {
		if c.By.Start || now.Sub(c.Began) < perf.SlowEngineCall {
			continue
		}
		i := slices.IndexFunc(out, func(o core.EngineCallNow) bool { return o.Call == c.Call && o.For == c.By.Space })
		if i < 0 {
			out = append(out, core.EngineCallNow{Call: c.Call, Since: c.Began, For: c.By.Space})
			i = len(out) - 1
		}
		out[i].N++
	}
	return out
}

func holdsToday(starts []perf.StartTrace, now time.Time) []time.Duration {
	took := map[string][]time.Duration{}
	for _, t := range starts {
		for i, st := range t.Steps {
			if !st.End.IsZero() {
				k := waitKey(topOf(t.Steps, i), st.Name)
				took[k] = append(took[k], st.End.Sub(st.Start))
			}
		}
	}
	usual := map[string]time.Duration{}
	for k, ds := range took {
		usual[k] = middle(ds)
	}
	y, m, d := now.Local().Date()
	var out []time.Duration
	for _, t := range starts {
		for i, st := range t.Steps {
			if st.End.IsZero() || !(st.Parent != -1 || st.Name == core.StepContainerStarting) {
				continue
			}
			if y2, m2, d2 := st.End.Local().Date(); y2 != y || m2 != m || d2 != d {
				continue
			}
			took := st.End.Sub(st.Start)
			u := usual[waitKey(topOf(t.Steps, i), st.Name)]
			if took >= holdFrom && u > 0 && took >= holdTimes*u {
				out = append(out, took)
			}
		}
	}
	return out
}

func (a *App) startWhenWords(pane core.ID) (string, []string) {
	_, _, p, ok := a.State.Pane(pane)
	if !ok || p.Sandbox.Phase == core.PhaseBlocked {
		return "", nil
	}
	began := p.Sandbox.Began
	if p.Starting.Active() {
		began = p.Starting.Began
	}
	if began.IsZero() {
		return "", nil
	}
	now := a.clock()
	right := core.StartWhenOf(p.StartSteps(), began, now).Right
	st, ok := p.StartStepNow()
	if !ok {
		return right, nil
	}
	w, held := core.HeldWait(st, now)
	if !held || len(core.ShownWaits(st.Waits, now)) == 0 {
		return right, nil
	}
	return right, core.HoldFactLines(p.StartHold, core.HeldFor(w, now), now)
}
