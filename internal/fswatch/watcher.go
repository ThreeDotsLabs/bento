package fswatch

import (
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

const maxPending = 1 << 16

type backend interface {
	setRoots(roots []string) error
	close()
}

type Watcher struct {
	fsys files.FS
	opts Options
	out  chan []Event
	wake chan struct{}
	done chan struct{}
	gone chan struct{}

	mu       sync.Mutex
	pending  []Event
	overflow bool
	roots    []string

	setMu  sync.Mutex
	be     backend
	closed bool
}

func New(fsys files.FS, roots []string, opts Options) (*Watcher, error) {
	resolved, err := resolveRoots(fsys, roots)
	if err != nil {
		return nil, err
	}
	w := &Watcher{
		fsys:  fsys,
		opts:  opts.withDefaults(),
		out:   make(chan []Event),
		wake:  make(chan struct{}, 1),
		done:  make(chan struct{}),
		gone:  make(chan struct{}),
		roots: resolved,
	}
	be, err := newBackend(w)
	if err != nil {
		return nil, err
	}
	if err := be.setRoots(resolved); err != nil {
		be.close()
		return nil, err
	}
	w.be = be
	crash.Go("fswatch batches", w.loop)
	return w, nil
}

func (w *Watcher) Events() <-chan []Event { return w.out }

func (w *Watcher) SetRoots(roots []string) error {
	resolved, err := resolveRoots(w.fsys, roots)
	if err != nil {
		return err
	}
	w.setMu.Lock()
	defer w.setMu.Unlock()
	if w.closed {
		return ErrClosed
	}
	w.mu.Lock()
	old := w.roots
	w.roots = resolved
	w.mu.Unlock()
	if err := w.be.setRoots(resolved); err != nil {
		w.mu.Lock()
		w.roots = old
		w.mu.Unlock()
		return err
	}
	return nil
}

func (w *Watcher) Close() error {
	w.setMu.Lock()
	defer w.setMu.Unlock()
	if w.closed {
		return nil
	}
	w.closed = true
	w.be.close()
	close(w.done)
	<-w.gone
	return nil
}

func (w *Watcher) push(events []Event) {
	if len(events) == 0 {
		return
	}
	w.mu.Lock()
	if len(w.pending)+len(events) > maxPending {
		w.overflow = true
		w.pending = w.pending[:0]
	} else if !w.overflow {
		w.pending = append(w.pending, events...)
	}
	w.mu.Unlock()
	select {
	case w.wake <- struct{}{}:
	default:
	}
}

func (w *Watcher) loop() {
	defer close(w.gone)
	defer close(w.out)

	var b batch
	var first time.Time
	ready := false
	timer := time.NewTimer(time.Hour)
	timer.Stop()
	defer timer.Stop()

	for {
		var out chan []Event
		var send []Event
		if ready {
			out = w.out
			send = b.events()
		}
		select {
		case <-w.done:
			return
		case <-w.wake:
			if !w.drain(&b) {
				continue
			}
			now := time.Now()
			if first.IsZero() {
				first = now
			}
			deadline := first.Add(10 * w.opts.Coalesce)
			if now.Before(deadline) {
				ready = false
				timer.Reset(min(w.opts.Coalesce, deadline.Sub(now)))
			} else {
				ready = true
			}
		case <-timer.C:
			ready = b.len() > 0
		case out <- send:
			b = batch{}
			first = time.Time{}
			ready = false
		}
	}
}

func (w *Watcher) drain(b *batch) bool {
	w.mu.Lock()
	pending := w.pending
	w.pending = nil
	overflow := w.overflow
	w.overflow = false
	roots := w.roots
	w.mu.Unlock()

	kept := false
	if overflow {
		kept = true
		for _, r := range roots {
			b.add(r, MustRescan)
		}
	}
	for _, e := range pending {
		switch {
		case e.Op&MustRescan != 0 && e.Path == "":
			for _, r := range roots {
				b.add(r, MustRescan)
			}
		case e.Op&MustRescan != 0:
			b.add(rootOf(roots, e.Path), MustRescan)
		case w.opts.Ignore(e.Path):
			continue
		default:
			b.add(e.Path, e.Op)
		}
		kept = true
	}
	return kept
}

func rootOf(roots []string, path string) string {
	best := ""
	for _, r := range roots {
		if (path == r || strings.HasPrefix(path, r+string(filepath.Separator)) || r == "/") && len(r) > len(best) {
			best = r
		}
	}
	if best == "" {
		return path
	}
	return best
}

type batch struct {
	order []string
	ops   map[string]Op
}

func (b *batch) add(path string, op Op) {
	if b.ops == nil {
		b.ops = map[string]Op{}
	}
	old, seen := b.ops[path]
	if !seen {
		b.order = append(b.order, path)
	}
	b.ops[path] = old | op
}

func (b *batch) len() int { return len(b.order) }

func (b *batch) events() []Event {
	out := make([]Event, len(b.order))
	for i, p := range b.order {
		out[i] = Event{Path: p, Op: b.ops[p]}
	}
	return out
}

func resolveRoots(fsys files.FS, roots []string) ([]string, error) {
	seen := map[string]bool{}
	var out []string
	for _, r := range roots {
		abs, err := files.Abs(fsys, r)
		if err != nil {
			return nil, fmt.Errorf("fswatch: root %q: %w", r, err)
		}
		real, err := fsys.EvalSymlinks(abs)
		if err != nil {
			return nil, fmt.Errorf("fswatch: root %q: %w", r, err)
		}
		if !seen[real] {
			seen[real] = true
			out = append(out, real)
		}
	}
	return out, nil
}
