package app

import (
	"context"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
)

const answerHoldLimit = 5 * time.Minute

type answerGate struct {
	mu                sync.Mutex
	waiting, quitting bool
	open              chan struct{}
	seq               atomic.Uint64
	unseen            sync.WaitGroup
}

const unseenWait = 5 * time.Second

func (g *answerGate) waitUnseen() bool {
	done := make(chan struct{})
	crash.Go("waiting on answers no quit could see", func() {
		g.unseen.Wait()
		close(done)
	})
	select {
	case <-done:
		return true
	case <-time.After(unseenWait):
		return false
	}
}

func (g *answerGate) shut() bool { return g.waiting || g.quitting }

func (g *answerGate) set(f func()) {
	g.mu.Lock()
	defer g.mu.Unlock()
	f()
	if g.shut() {
		if g.open == nil {
			g.open = make(chan struct{})
		}
		return
	}
	if g.open != nil {
		close(g.open)
		g.open = nil
	}
}

func (g *answerGate) pass(ctx context.Context) bool {
	for {
		g.mu.Lock()
		open := g.open
		g.mu.Unlock()
		if open == nil {
			return true
		}
		select {
		case <-open:
		case <-ctx.Done():
			return false
		}
	}
}

func (a *App) SetQuitWaiting(on bool) {
	a.answers.set(func() { a.answers.waiting = on })
}

func (a *App) shutAnswers() {
	a.answers.set(func() { a.answers.quitting = true })
}

func (a *App) beginAnswer(ctx context.Context, pane core.ID, begun bool) (end func(), ok bool) {
	if !begun && !a.answers.pass(ctx) {
		return func() {}, false
	}
	q := a.quitHold(core.ID("answer:" + string(pane) + ":" + strconv.FormatUint(a.answers.seq.Add(1), 10)))
	var seen sync.Once
	see := func() { seen.Do(a.answers.unseen.Done) }
	a.answers.unseen.Add(1)
	a.post(func() {
		defer see()
		if !a.State.GoesOnThroughRestart(pane) {
			return
		}
		ag, _ := a.State.AgentForPane(pane)
		q.apply(core.JoinQuitHold{Hold: answerHold(q.id, ag.ID, a.State.AgentTitleOfPane(pane))})
	})
	return func() {
		see()
		q.leave("")
	}, true
}

func answerHold(id, agentID core.ID, title string) core.QuitHold {
	if title == "" {
		title = "an agent"
	}
	return core.QuitHold{
		ID: id, Agent: agentID,
		Name: title, What: "getting the model's answer",
		Sentence: title + " is getting the model's answer",
		Of:       possessive(title) + " answer",
		NowLine:  "the answer is cut: the agent stops its turn and waits for you to tell it to go on",
		Cut:      "Its answer is cut",
		Tier:     core.TierQuiet, Limit: answerHoldLimit,
	}
}
