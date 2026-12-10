package app

import (
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/perf"
)

type moveReadRun struct {
	core.MoveRead
	place core.ID
	name  string
	down  time.Time
	rate  core.CountRate
	apart bool
}

type moveReadTell func(step, steps int, words string, done, total int64, unit core.WaitUnit)

func noTell(int, int, string, int64, int64, core.WaitUnit) {}

func moveReadOp(of core.MoveReadOf) string { return "move-read-" + string(of) }

func usualPlaceOf(place core.ID) string {
	if place == "" {
		return perf.ThisMac
	}
	return string(place)
}

func (a *App) startMoveRead(m *moveFactsRead, of core.MoveReadOf, what string, place core.ID, apart bool) *moveReadRun {
	now := a.now()
	name := a.State.PlaceName(place)
	who := "git"
	if place != "" {
		who = name
	}
	up, op := usualPlaceOf(place), moveReadOp(of)
	r := &moveReadRun{place: place, name: name, apart: apart}
	r.MoveRead = core.MoveRead{Of: of, What: what, Wait: core.StepWait{What: "starting", Since: now, Who: who,
		Typical: a.usual().Typical(up, op), Forecast: a.usual().Forecast(up, op, now)}}
	m.runs = append(m.runs, r)
	return r
}

func (a *App) moveReadTeller(key moveFactsKey, m *moveFactsRead, r *moveReadRun) moveReadTell {
	var told time.Time
	last := 0
	return func(step, steps int, words string, done, total int64, unit core.WaitUnit) {
		now := a.now()
		if step == last && now.Sub(told) < ignoredToldEvery {
			return
		}
		changed := step != last
		told, last = now, step
		said := core.MoveReadStep(step, steps, words)
		apply := func() {
			if a.moveFacts[key] != m || r.Done {
				return
			}
			r.Wait.What = said
			if unit == "" {
				r.Wait.Done, r.Wait.Total, r.Wait.Unit, r.Wait.Moved, r.Wait.Rate = 0, 0, "", time.Time{}, 0
				r.rate = core.CountRate{}
				return
			}
			r.rate.Count(&r.Wait, done, total, unit, now)
		}
		if changed {
			a.post(apply)
			return
		}
		a.postIfRoom(apply)
	}
}

func (a *App) endRead(m *moveFactsRead, r *moveReadRun, ok bool) {
	now := a.now()
	r.Done, r.Wait.Ended = true, now
	if ok && now.After(r.Wait.Since) {
		a.usual().Add(usualPlaceOf(r.place), moveReadOp(r.Of), now.Sub(r.Wait.Since), now)
	}
	for _, o := range m.runs {
		if !o.Done && !o.apart {
			return
		}
	}
	m.Ready, m.at, m.reading = true, now, false
}

func (a *App) factsOf(m *moveFactsRead, remote bool) core.MoveFacts {
	f := m.facts(remote)
	if !m.first {
		return f
	}
	now := a.now()
	f.Reads = make([]core.MoveRead, 0, len(m.runs))
	for _, r := range m.runs {
		if r.apart && !remote {
			continue
		}
		if !r.Done && r.place != "" {
			switch {
			case !a.reachKnownDown(r.place):
				r.down = time.Time{}
			case r.down.IsZero():
				r.down = now
			}
			r.Wait.Down, r.Wait.Machine = r.down, r.name
		}
		f.Reads = append(f.Reads, r.MoveRead)
	}
	return f
}
