package app

import (
	"context"
	"sync"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/fswatch"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

const (
	remEnvWatchRetry    = 5 * time.Second
	remEnvWatchRetryMax = 5 * time.Minute
)

type remEnvWatch struct {
	remEnv  string
	watch   func(ctx context.Context, roots []string, batch func([]remenv.WatchEvent)) error
	changed func() <-chan struct{}
	out     chan []fswatch.Event

	mu     sync.Mutex
	cancel context.CancelFunc
	done   chan struct{}
	closed bool
}

var _ fswatch.Source = (*remEnvWatch)(nil)

func newRemEnvWatch(remEnv string, roots []string, watch func(ctx context.Context, roots []string, batch func([]remenv.WatchEvent)) error, changed func() <-chan struct{}) *remEnvWatch {
	w := &remEnvWatch{remEnv: remEnv, watch: watch, changed: changed, out: make(chan []fswatch.Event, 16)}
	_ = w.SetRoots(roots)
	return w
}

func (w *remEnvWatch) Events() <-chan []fswatch.Event { return w.out }

func (w *remEnvWatch) SetRoots(roots []string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return fswatch.ErrClosed
	}
	w.stop()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	w.cancel, w.done = cancel, done
	crash.Go("app: watching a remote worktree's files", func() {
		defer close(done)
		w.run(ctx, roots)
	})
	return nil
}

func (w *remEnvWatch) stop() {
	if w.cancel == nil {
		return
	}
	w.cancel()
	<-w.done
	w.cancel, w.done = nil, nil
}

func (w *remEnvWatch) run(ctx context.Context, roots []string) {
	there := make([]string, 0, len(roots))
	for _, r := range roots {
		if _, remote, ok, err := remenv.RemEnvPathOf(r); ok && err == nil {
			there = append(there, remote)
		}
	}
	dropped := false
	wait := remEnvWatchRetry
	for {
		changed := w.changedNow()
		err := w.watch(ctx, there, func(evs []remenv.WatchEvent) {
			wait = remEnvWatchRetry
			if len(evs) == 0 && dropped {
				dropped = false
				w.send(ctx, rescanOf(roots))
				return
			}
			batch := make([]fswatch.Event, 0, len(evs))
			for _, ev := range evs {
				batch = append(batch, fswatch.Event{Path: remenv.RemEnvPath(w.remEnv, ev.Path), Op: fswatch.Op(ev.Op)})
			}
			w.send(ctx, batch)
		})
		if ctx.Err() != nil {
			return
		}
		dropped = true
		var after <-chan time.Time
		if status.Code(err) != codes.Unimplemented {
			after = time.After(wait)
			wait = min(2*wait, remEnvWatchRetryMax)
		}
		select {
		case <-ctx.Done():
			return
		case <-changed:
		case <-after:
		}
	}
}

func (w *remEnvWatch) changedNow() <-chan struct{} {
	if w.changed == nil {
		return nil
	}
	return w.changed()
}

func rescanOf(roots []string) []fswatch.Event {
	out := make([]fswatch.Event, 0, len(roots))
	for _, r := range roots {
		out = append(out, fswatch.Event{Path: r, Op: fswatch.MustRescan})
	}
	return out
}

func (w *remEnvWatch) send(ctx context.Context, batch []fswatch.Event) {
	if len(batch) == 0 {
		return
	}
	select {
	case w.out <- batch:
	case <-ctx.Done():
	}
}

func (w *remEnvWatch) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return nil
	}
	w.closed = true
	w.stop()
	close(w.out)
	return nil
}

type remEnvWakes struct {
	mu sync.Mutex
	ch map[core.ID]chan struct{}
}

func (w *remEnvWakes) of(remEnv core.ID) <-chan struct{} {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.ch == nil {
		w.ch = map[core.ID]chan struct{}{}
	}
	c, ok := w.ch[remEnv]
	if !ok {
		c = make(chan struct{})
		w.ch[remEnv] = c
	}
	return c
}

func (w *remEnvWakes) wake(remEnv core.ID) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if c, ok := w.ch[remEnv]; ok {
		close(c)
		delete(w.ch, remEnv)
	}
}
