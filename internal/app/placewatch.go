package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/fswatch"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

type placeWatch struct {
	open func(place string, roots []string) (fswatch.Source, error)

	out  chan []fswatch.Event
	done chan struct{}

	mu      sync.Mutex
	sources map[string]fswatch.Source
	roots   map[string][]string
	closed  bool
	wg      sync.WaitGroup
}

var _ fswatch.Source = (*placeWatch)(nil)

func newPlaceWatch(open func(place string, roots []string) (fswatch.Source, error), roots []string) (*placeWatch, error) {
	w := &placeWatch{open: open, out: make(chan []fswatch.Event, 16), done: make(chan struct{}), sources: map[string]fswatch.Source{}, roots: map[string][]string{}}
	return w, w.SetRoots(roots)
}

func placesOf(roots []string) map[string][]string {
	by := map[string][]string{}
	for _, r := range roots {
		place, _, _, err := remenv.RemEnvPathOf(r)
		if err != nil {
			continue
		}
		by[place] = append(by[place], r)
	}
	return by
}

func (w *placeWatch) Events() <-chan []fswatch.Event { return w.out }

func (w *placeWatch) SetRoots(roots []string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return fswatch.ErrClosed
	}
	want := placesOf(roots)
	for place, src := range w.sources {
		if _, ok := want[place]; !ok {
			_ = src.Close()
			delete(w.sources, place)
			delete(w.roots, place)
		}
	}
	var errs []error
	for place, rs := range want {
		if slices.Equal(w.roots[place], rs) {
			continue
		}
		if src, ok := w.sources[place]; ok {
			if err := src.SetRoots(rs); err != nil {
				errs = append(errs, placeErr(place, err))
				continue
			}
			w.roots[place] = rs
			continue
		}
		src, err := w.open(place, rs)
		if err != nil {
			errs = append(errs, placeErr(place, err))
			continue
		}
		w.sources[place], w.roots[place] = src, rs
		w.wg.Go(func() {
			for batch := range src.Events() {
				select {
				case w.out <- batch:
				case <-w.done:
					return
				}
			}
		})
	}
	return errors.Join(errs...)
}

func placeErr(place string, err error) error {
	if place == "" {
		return err
	}
	return fmt.Errorf("remote environment %s: %w", place, err)
}

func (w *placeWatch) Roots() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	var out []string
	for _, rs := range w.roots {
		out = append(out, rs...)
	}
	slices.Sort(out)
	return out
}

func (w *placeWatch) Close() error {
	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		return nil
	}
	w.closed = true
	close(w.done)
	for _, src := range w.sources {
		_ = src.Close()
	}
	w.mu.Unlock()
	w.wg.Wait()
	close(w.out)
	return nil
}

func (a *App) openWatch(place string, roots []string) (fswatch.Source, error) {
	if place == "" {
		return a.NewWatcher(roots)
	}
	if a.remEnvFiles == nil {
		return nil, fswatch.ErrUnsupported
	}
	files := a.remEnvFiles
	return newRemEnvWatch(place, roots, func(ctx context.Context, roots []string, batch func([]remenv.WatchEvent)) error {
		h, ok := files.dir.get(core.ID(place))
		if !ok {
			return fmt.Errorf("remote environment %s is no longer in bento", place)
		}
		api, release, err := files.clients.use(h)
		if err != nil {
			return err
		}
		defer release()
		return api.Watch(ctx, roots, batch)
	}, func() <-chan struct{} { return a.watchWakes.of(core.ID(place)) }), nil
}
