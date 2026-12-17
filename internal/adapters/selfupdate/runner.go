package selfupdate

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"
)

const maxDownload = 512 << 20

type runner struct {
	Wake  func()
	Force bool

	refresh func(ctx context.Context)
	install func(ctx context.Context) error

	mu        sync.Mutex
	status    Status
	request   chan struct{}
	cancelled bool
	stop      func()
}

func (r *runner) Snapshot() Status { r.mu.Lock(); defer r.mu.Unlock(); return r.status }

func (r *runner) set(f func(*Status)) {
	r.mu.Lock()
	f(&r.status)
	r.mu.Unlock()
	if r.Wake != nil {
		r.Wake()
	}
}

func (r *runner) Start() {
	r.mu.Lock()
	if r.status.Busy || r.status.Ready {
		r.mu.Unlock()
		return
	}
	r.status.Busy = true
	r.status.Error, r.status.Output = "", ""
	r.status.Stage = "Preparing"
	r.status.Since = time.Now()
	r.cancelled = false
	r.mu.Unlock()
	r.request <- struct{}{}
	if r.Wake != nil {
		r.Wake()
	}
}

func (r *runner) StartBuild() { r.Start() }

func (r *runner) Cancel() {
	r.mu.Lock()
	if !r.status.Busy || r.cancelled {
		r.mu.Unlock()
		return
	}
	r.cancelled = true
	r.status.Cancelling = true
	stop := r.stop
	r.mu.Unlock()
	if stop != nil {
		stop()
	}
	if r.Wake != nil {
		r.Wake()
	}
}

func (r *runner) stopped() bool { r.mu.Lock(); defer r.mu.Unlock(); return r.cancelled }

func (r *runner) stoppable(stop func()) {
	r.mu.Lock()
	r.stop = stop
	cancelled := r.cancelled
	r.mu.Unlock()
	if cancelled && stop != nil {
		stop()
	}
}

func (r *runner) Run(ctx context.Context) {
	tick := time.NewTicker(brewCheckEvery)
	defer tick.Stop()
	r.refresh(ctx)
	for {
		select {
		case <-r.request:
			err := r.install(ctx)
			r.set(func(s *Status) {
				s.Busy, s.Cancelling = false, false
				s.Stage, s.Since = "", time.Time{}
				switch {
				case errors.Is(err, errCancelled):
				case err != nil:
					s.Error, s.Output = err.Error(), outputOf(err)
				default:
					s.Ready = true
					s.Available = false
				}
			})
		case <-tick.C:
			if !r.Snapshot().Ready {
				r.refresh(ctx)
			}
		case <-ctx.Done():
			return
		}
	}
}

func fetchBig(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", url, resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxDownload))
}
