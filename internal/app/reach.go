package app

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/notify"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

const (
	reachFirstWait = time.Second
	reachMostWait  = time.Minute
	reachTryLimit  = 30 * time.Second
	reachFrontLead = 2 * time.Second
)

type reachRuns struct {
	mu sync.Mutex
	m  map[core.ID]*machineReach
}

type machineReach struct {
	h        core.RemEnv
	waiters  map[core.ID]*reachWaiter
	now      chan struct{}
	closes   []string
	tries    int
	rows     bool
	stop     chan struct{}
	stopOnce sync.Once
	over     chan struct{}
	overOnce sync.Once
}

func (mr *machineReach) end() { mr.overOnce.Do(func() { close(mr.over) }) }

type reachWaiter struct {
	go_      chan struct{}
	attached chan struct{}
	front    bool
}

func (a *App) reachState() *reachRuns {
	r := a.remEnvsState()
	r.reachOnce.Do(func() { r.reach = &reachRuns{m: map[core.ID]*machineReach{}} })
	return r.reach
}

func (a *App) reachKnownDown(id core.ID) bool {
	rs := a.reachState()
	rs.mu.Lock()
	defer rs.mu.Unlock()
	_, ok := rs.m[id]
	return ok
}

func (a *App) reachOver(id core.ID) <-chan struct{} {
	rs := a.reachState()
	rs.mu.Lock()
	defer rs.mu.Unlock()
	if mr := rs.m[id]; mr != nil {
		return mr.over
	}
	return nil
}

var errReachKnownDown = reachDown{}

type reachDown struct{}

func (reachDown) Error() string { return "its remote environment doesn't answer: its check tries it" }

func (a *App) reachWait(ctx context.Context, h core.RemEnv, pane core.ID, err error) (attached func(), werr error) {
	rs := a.reachState()
	rs.mu.Lock()
	mr, running := rs.m[h.ID]
	if !running {
		mr = &machineReach{h: h, waiters: map[core.ID]*reachWaiter{}, now: make(chan struct{}, 1), stop: make(chan struct{}), over: make(chan struct{})}
		rs.m[h.ID] = mr
	}
	w := &reachWaiter{go_: make(chan struct{}), attached: make(chan struct{})}
	mr.waiters[pane] = w
	if !running {
		mr.tries = 1
	}
	tries := mr.tries
	rs.mu.Unlock()
	if !running {
		why, refused := remenv.ReachWhy(err)
		next := a.now().Add(reachFirstWait)
		a.post(func() {
			a.apply(a.now(), core.RemEnvNotReached{RemEnv: h.ID, At: a.now(), Why: why, Error: reachErrorWords(err), NextTry: next, Refused: refused})
		})
		a.logLink(h.Name, "", "not reached", err, tries)
		crash.Go("reach check", func() { a.reachCheck(mr, refused) })
	}
	once := sync.OnceFunc(func() { close(w.attached) })
	select {
	case <-w.go_:
		return once, nil
	case <-ctx.Done():
	case <-tabClosing(ctx):
	case <-a.closing.Done():
	case <-mr.stop:
	}
	rs.mu.Lock()
	if mr.waiters[pane] == w {
		delete(mr.waiters, pane)
	}
	rs.mu.Unlock()
	return once, context.Canceled
}

func reachErrorWords(err error) string {
	if err == nil {
		return ""
	}
	var ce *remenv.ConnectError
	if errors.As(err, &ce) && strings.TrimSpace(ce.Output) != "" {
		return strings.TrimSpace(ce.Output)
	}
	words := err.Error()
	if i := strings.LastIndex(words, "desc = "); i >= 0 {
		words = strings.Trim(words[i+len("desc = "):], `" `)
		words = strings.TrimPrefix(words, "transport: Error while dialing: ")
	}
	return words
}

func (a *App) reachCheck(mr *machineReach, refused bool) {
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	wakes := a.reachWakes(ctx)
	wait := reachFirstWait
	rs := a.reachState()
	for {
		var timer <-chan time.Time
		var woke <-chan struct{}
		if !refused {
			timer, woke = time.After(wait), wakes
		}
		select {
		case <-a.closing.Done():
			return
		case <-mr.stop:
			return
		case <-mr.now:
		case <-woke:
		case <-timer:
		}
		rs.mu.Lock()
		idle := len(mr.waiters) == 0 && len(mr.closes) == 0 && !mr.rows
		rs.mu.Unlock()
		if idle {
			a.reachEnd(mr)
			return
		}
		tctx, cancel := context.WithTimeout(ctx, reachTryLimit)
		api, _, release, err := a.remEnvAPIFresh(tctx, mr.h)
		cancel()
		if err == nil {
			a.reachAnswered(mr, api, release)
			return
		}
		wait = min(wait*2, reachMostWait)
		why, refusedNow := remenv.ReachWhy(err)
		refused = refusedNow
		rs.mu.Lock()
		mr.tries++
		tries := mr.tries
		rs.mu.Unlock()
		next := a.now().Add(wait)
		a.post(func() {
			a.apply(a.now(), core.RemEnvNotReached{RemEnv: mr.h.ID, At: a.now(), Why: why, Error: reachErrorWords(err), NextTry: next, Refused: refusedNow})
		})
		a.logLink(mr.h.Name, "", "try failed", err, tries)
	}
}

func (a *App) reachEnd(mr *machineReach) {
	rs := a.reachState()
	rs.mu.Lock()
	if rs.m[mr.h.ID] == mr {
		delete(rs.m, mr.h.ID)
	}
	rs.mu.Unlock()
	mr.end()
	a.post(func() { a.apply(a.now(), core.RemEnvReached{RemEnv: mr.h.ID, At: a.now()}) })
}

func (a *App) reachAnswered(mr *machineReach, api remenv.API, release func()) {
	rs := a.reachState()
	rs.mu.Lock()
	if rs.m[mr.h.ID] == mr {
		delete(rs.m, mr.h.ID)
	}
	waiters, closes, tries := mr.waiters, mr.closes, mr.tries
	mr.waiters, mr.closes = map[core.ID]*reachWaiter{}, nil
	rs.mu.Unlock()
	mr.end()
	for _, id := range closes {
		_ = api.CloseTerminal(context.Background(), id)
	}
	release()
	a.logLink(mr.h.Name, "", "back", nil, tries+1)
	a.post(func() {
		f, said := a.State.Reached(mr.h.ID)
		a.apply(a.now(), core.RemEnvReached{RemEnv: mr.h.ID, At: a.now()})
		if said && f.Down() {
			a.rereadRemEnvRows(mr.h.ID)
		}
		shown := a.State.ShownTab()
		var lead []chan struct{}
		for id, w := range waiters {
			if tab, ok := a.State.TabOfPane(id); ok && shown != "" && tab.ID == shown {
				w.front = true
				lead = append(lead, w.attached)
				close(w.go_)
			}
		}
		crash.Go("reach release", func() { a.reachRelease(mr, waiters, lead) })
	})
}

func (a *App) reachRelease(mr *machineReach, waiters map[core.ID]*reachWaiter, lead []chan struct{}) {
	if len(lead) > 0 {
		deadline := time.After(reachFrontLead)
	wait:
		for _, c := range lead {
			select {
			case <-c:
			case <-deadline:
				break wait
			case <-mr.stop:
				return
			case <-a.closing.Done():
				return
			}
		}
	}
	for _, w := range waiters {
		if !w.front {
			close(w.go_)
		}
	}
}

func (a *App) reachTryNow(id core.ID) {
	rs := a.reachState()
	rs.mu.Lock()
	mr := rs.m[id]
	rs.mu.Unlock()
	if mr == nil {
		return
	}
	select {
	case mr.now <- struct{}{}:
	default:
	}
}

func (a *App) reachCloseLater(h core.RemEnv, term string) {
	rs := a.reachState()
	rs.mu.Lock()
	mr, running := rs.m[h.ID]
	if !running {
		mr = &machineReach{h: h, waiters: map[core.ID]*reachWaiter{}, now: make(chan struct{}, 1), stop: make(chan struct{}), over: make(chan struct{}), tries: 1}
		rs.m[h.ID] = mr
	}
	if term != "" {
		mr.closes = append(mr.closes, term)
	}
	rs.mu.Unlock()
	if !running {
		crash.Go("reach check", func() { a.reachCheck(mr, false) })
	}
}

func (a *App) reachFromRows(h core.RemEnv, err error) {
	rs := a.reachState()
	rs.mu.Lock()
	mr, running := rs.m[h.ID]
	if !running {
		mr = &machineReach{h: h, waiters: map[core.ID]*reachWaiter{}, now: make(chan struct{}, 1), stop: make(chan struct{}), over: make(chan struct{})}
		rs.m[h.ID] = mr
		mr.tries = 1
	}
	mr.rows = true
	rs.mu.Unlock()
	if !running {
		why, refused := remenv.ReachWhy(err)
		a.apply(a.now(), core.RemEnvNotReached{RemEnv: h.ID, At: a.now(), Why: why, Error: reachErrorWords(err), NextTry: a.now().Add(reachFirstWait), Refused: refused})
		a.logLink(h.Name, "", "not reached", err, 1)
		crash.Go("reach check", func() { a.reachCheck(mr, refused) })
	}
}

func (a *App) rereadRemEnvRows(id core.ID) {
	var ids []core.ID
	for i := range a.State.Spaces {
		sp := &a.State.Spaces[i]
		for j := range sp.Worktrees {
			if wt := &sp.Worktrees[j]; wt.RemEnv == id {
				ids = append(ids, wt.ID)
			}
		}
	}
	for _, wt := range ids {
		a.readDirty(wt)
		a.readFreshness(wt)
	}
}

func (a *App) rowsMissed(wtID core.ID, err error) bool {
	if !remenv.LinkFailed(err) {
		return false
	}
	_, wt, ok := a.worktreeOf(wtID)
	if !ok || wt.RemEnv == "" || a.State.RemEnvGone(wt) {
		return false
	}
	h, ok := a.State.RemEnv(wt.RemEnv)
	if !ok {
		return false
	}
	a.reachFromRows(h, err)
	return true
}

func (a *App) reachForget(id core.ID) {
	rs := a.reachState()
	rs.mu.Lock()
	mr := rs.m[id]
	delete(rs.m, id)
	rs.mu.Unlock()
	if mr != nil {
		mr.stopOnce.Do(func() { close(mr.stop) })
		mr.end()
	}
}

func (a *App) handleReach(now time.Time, e core.Event) {
	switch ev := e.(type) {
	case core.RemEnvTryAsked:
		a.reachTryNow(ev.RemEnv)
	case core.RemEnvReachRang:
		a.ring(now, ringing{
			ping:  core.Ping{ID: core.ID("reach:" + string(ev.RemEnv)), Kind: core.PingInput, Title: ev.Title, What: ev.Body},
			sound: notify.Input, custom: a.State.Settings.SoundInput,
			toast:   notify.Toast{ID: "reach:" + string(ev.RemEnv), Title: ev.Title, Body: ev.Body},
			balloon: true,
		})
	}
}

func (a *App) reachWakes(ctx context.Context) <-chan struct{} {
	if a.RemEnvs.Wakes != nil {
		return a.RemEnvs.Wakes(ctx)
	}
	return nil
}

const reachTryAction = "try_remote_environment"

func (a *App) reachDownNamed(name string) (core.ReachFact, error) {
	var down []core.ReachFact
	for _, f := range a.State.Reach {
		if f.Down() {
			down = append(down, f)
		}
	}
	if len(down) == 0 {
		return core.ReachFact{}, errors.New("every remote environment answers: there is nothing to try again")
	}
	name = strings.TrimSpace(name)
	if name == "" {
		if len(down) > 1 {
			return core.ReachFact{}, errors.New("several remote environments aren't reached: name one in remote_environment")
		}
		return down[0], nil
	}
	var names []string
	for _, d := range down {
		h, _ := a.State.RemEnv(d.RemEnv)
		names = append(names, h.Name)
		if strings.EqualFold(h.Name, name) || string(d.RemEnv) == name {
			return d, nil
		}
	}
	return core.ReachFact{}, errors.New("no remote environment not reached is called " + name + ": " + strings.Join(names, ", "))
}

func (a *App) reachTryTool(now time.Time, name string) (any, error) {
	f, err := a.reachDownNamed(name)
	if err != nil {
		return nil, err
	}
	if err := a.Dispatch(now, core.TryRemEnvAgain{RemEnv: f.RemEnv}); err != nil {
		return nil, err
	}
	h, _ := a.State.RemEnv(f.RemEnv)
	return "bento tries " + h.Name + " again now. When it answers, every tab of it attaches by itself.", nil
}

func (a *App) reachActionRow(row core.ApprovalItem, p map[string]string) (core.ApprovalItem, error) {
	f, err := a.reachDownNamed(p["remote_environment"])
	if err != nil {
		return row, err
	}
	h, _ := a.State.RemEnv(f.RemEnv)
	p["agent"], p["remote_environment"] = "", string(f.RemEnv)
	agents, shells := a.State.ReachWaiting(f.RemEnv)
	row.Title, row.Verb, row.Detail = "Try "+h.Name+" again", "Try Again", core.ReachRunWords(len(agents), len(shells))+"; they attach by themselves when it answers"
	return row, nil
}
