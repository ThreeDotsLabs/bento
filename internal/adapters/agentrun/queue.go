package agentrun

import (
	"sync"

	"github.com/ThreeDotsLabs/bento/internal/crash"
)

type typeQueue struct {
	mu   sync.Mutex
	jobs []func()
	busy bool
}

func (q *typeQueue) run() {
	for {
		q.mu.Lock()
		if len(q.jobs) == 0 {
			q.busy = false
			q.mu.Unlock()
			return
		}
		job := q.jobs[0]
		q.jobs = q.jobs[1:]
		q.mu.Unlock()
		job()
	}
}

func (q *typeQueue) add(job func()) {
	q.mu.Lock()
	q.jobs = append(q.jobs, job)
	start := !q.busy
	q.busy = true
	q.mu.Unlock()
	if start {
		crash.Go("agentrun: typing into a tab", q.run)
	}
}

func (q *typeQueue) wait(job func()) {
	done := make(chan struct{})
	q.add(func() {
		defer close(done)
		job()
	})
	<-done
}
