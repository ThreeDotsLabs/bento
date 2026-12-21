package app

import (
	"context"
	"fmt"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
)

const changesWait = 20 * time.Second

type errChangesSlow struct{ name string }

func (e errChangesSlow) Error() string {
	return fmt.Sprintf("git hasn't said %s's status within %d s; the read goes on: call get_changes again", e.name, int(changesWait/time.Second))
}

func (a *App) awaitChanges(ctx context.Context, wt core.Worktree) (gitdiff.Changes, error) {
	var ch gitdiff.Changes
	var err error
	var done chan struct{}
	if lerr := a.onLoop(ctx, func() {
		ch, err, done = a.changesOrWait(wt.ID)
	}); lerr != nil {
		return gitdiff.Changes{}, lerr
	}
	if done == nil {
		return ch, err
	}
	timer := time.NewTimer(changesWait)
	defer timer.Stop()
	resume := agent.Wait(ctx)
	select {
	case <-done:
	case <-timer.C:
		resume()
		return gitdiff.Changes{}, errChangesSlow{wt.DisplayName()}
	case <-ctx.Done():
		resume()
		return gitdiff.Changes{}, ctx.Err()
	case <-a.closing.Done():
		resume()
		return gitdiff.Changes{}, errClosing
	}
	resume()
	if lerr := a.onLoop(ctx, func() {
		ch, err = a.changesRead(wt.ID)
	}); lerr != nil {
		return gitdiff.Changes{}, lerr
	}
	return ch, err
}

func (a *App) changesOrWait(wt core.ID) (gitdiff.Changes, error, chan struct{}) {
	a.changes.mu.Lock()
	w := a.changes.get(wt)
	ready := w.loaded && !w.failed
	ch, loading := w.changes, w.loading
	done := make(chan struct{})
	if !ready && loading {
		w.then = append(w.then, func() { close(done) })
	}
	a.changes.mu.Unlock()
	switch {
	case ready:
		return ch, nil, nil
	case loading:
		return gitdiff.Changes{}, nil, done
	}
	a.refreshThen(wt, func() { close(done) })
	return gitdiff.Changes{}, nil, done
}

func (a *App) changesRead(wt core.ID) (gitdiff.Changes, error) {
	a.changes.mu.Lock()
	defer a.changes.mu.Unlock()
	w := a.changes.get(wt)
	if w.failed && w.err != nil {
		return gitdiff.Changes{}, fmt.Errorf("git couldn't read the worktree's status: %w", w.err)
	}
	return w.changes, nil
}
