package app

import (
	"slices"
	"sync"
	"time"
)

type Quitting struct {
	mu      sync.Mutex
	now     func() time.Time
	began   time.Time
	said    []string
	ended   bool
	restart bool
	steps   []quitStep
	step    string
	stepAt  time.Time
	tabs    quitTabs
	held    string
	kept    bool
}

func NewQuitting(now func() time.Time, restart bool) *Quitting {
	return &Quitting{now: now, began: now(), restart: restart, step: quitFirstStep, stepAt: now()}
}

func (a *App) StartQuitting(restart bool) *Quitting {
	a.closeDone()
	a.shutAnswers()
	return NewQuitting(a.now, restart)
}

func (q *Quitting) phase(what string) {
	if q == nil {
		return
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	q.said = append(q.said, what)
}

func (q *Quitting) end() {
	if q == nil {
		return
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	q.ended = true
	q.closeStep(q.now())
}

func (q *Quitting) Ended() bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.ended
}

func (q *Quitting) Said() []string {
	q.mu.Lock()
	defer q.mu.Unlock()
	return slices.Clone(q.said)
}

func (q *Quitting) Took(now time.Time) time.Duration {
	q.mu.Lock()
	defer q.mu.Unlock()
	return now.Sub(q.began)
}

func (a *App) CloseQuitting(q *Quitting) error {
	defer func() {
		q.end()
		a.keepQuit(q)
	}()
	a.closeWith(q)
	q.phase("bento is saving its state")
	q.Step("saveState")
	return a.FlushAndWait()
}
