package app

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"slices"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

const (
	startWaitFirst = 2 * time.Second
	startWaitMost  = 30 * time.Second
)

var errStartCancelled = errors.New("cancelled: nothing started there")

var errStartReplaced = fmt.Errorf("replaced by a new start: %w", errStartCancelled)

type remEnvWait struct {
	now       chan struct{}
	cancel    chan struct{}
	mu        sync.Mutex
	stops     []context.CancelFunc
	cancelled bool
	replaced  bool
}

func (sw *remEnvWait) onCancel(stop context.CancelFunc) {
	sw.mu.Lock()
	if sw.cancelled {
		sw.mu.Unlock()
		stop()
		return
	}
	sw.stops = append(sw.stops, stop)
	sw.mu.Unlock()
}

func (sw *remEnvWait) cancelStart() {
	sw.mu.Lock()
	if sw.cancelled {
		sw.mu.Unlock()
		return
	}
	sw.cancelled = true
	stops := sw.stops
	sw.stops = nil
	sw.mu.Unlock()
	close(sw.cancel)
	for _, stop := range stops {
		stop()
	}
}

func (sw *remEnvWait) replaceStart() {
	sw.mu.Lock()
	sw.replaced = true
	sw.mu.Unlock()
	sw.cancelStart()
}

func (sw *remEnvWait) stoppedWith() error {
	sw.mu.Lock()
	defer sw.mu.Unlock()
	if sw.replaced {
		return errStartReplaced
	}
	return errStartCancelled
}

type remEnvWaits struct {
	mu sync.Mutex
	by map[core.ID][]*remEnvWait
}

func (w *remEnvWaits) open(pane core.ID) *remEnvWait {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.by == nil {
		w.by = map[core.ID][]*remEnvWait{}
	}
	sw := &remEnvWait{now: make(chan struct{}, 1), cancel: make(chan struct{})}
	w.by[pane] = append(w.by[pane], sw)
	return sw
}

func (w *remEnvWaits) close(pane core.ID, sw *remEnvWait) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.by[pane] = slices.DeleteFunc(w.by[pane], func(o *remEnvWait) bool { return o == sw })
	if len(w.by[pane]) == 0 {
		delete(w.by, pane)
	}
}

func (w *remEnvWaits) of(pane core.ID) []*remEnvWait {
	w.mu.Lock()
	defer w.mu.Unlock()
	return slices.Clone(w.by[pane])
}

func (w *remEnvWaits) cancel(pane core.ID) bool {
	open := w.of(pane)
	for _, sw := range open {
		sw.cancelStart()
	}
	return len(open) > 0
}

func (w *remEnvWaits) replace(pane core.ID) {
	for _, sw := range w.of(pane) {
		sw.replaceStart()
	}
}

func (a *App) remEnvStartAsked(ev core.RemEnvStartAsked) {
	waits := &a.remEnvsState().waits
	if ev.Cancel {
		waits.cancel(ev.PaneID)
		return
	}
	for _, sw := range waits.of(ev.PaneID) {
		select {
		case sw.now <- struct{}{}:
		default:
		}
	}
}

func linkDropped(api remenv.API, err error) bool {
	return err != nil && api != nil && api.Ended()
}

func (a *App) startRetrying(paneID core.ID, h core.RemEnv, create func(ctx context.Context, api remenv.API) (string, error)) func(ctx context.Context, api remenv.API) (string, error) {
	return func(ctx context.Context, api remenv.API) (string, error) {
		waits := &a.remEnvsState().waits
		sw := waits.open(paneID)
		defer waits.close(paneID, sw)
		ctx, stop := context.WithCancel(ctx)
		defer stop()
		sw.onCancel(stop)
		wait := startWaitFirst
		for {
			id, err := create(ctx, api)
			select {
			case <-sw.cancel:
				if errors.Is(err, errStartCancelled) {
					return "", err
				}
				return id, errStartCancelled
			default:
			}
			if !linkDropped(api, err) {
				return id, err
			}
			a.post(func() { a.startWaitsFor(a.now(), paneID, h.Name) })
			down := a.now()
			for {
				try := a.now().Add(wait)
				a.post(func() { a.startLinkDown(paneID, down, try) })
				select {
				case <-sw.cancel:
					a.post(func() { a.startWaitsFor(a.now(), paneID, "") })
					return "", errStartCancelled
				case <-ctx.Done():
					a.post(func() { a.startWaitsFor(a.now(), paneID, "") })
					return "", errStartCancelled
				case <-sw.now:
				case <-time.After(wait):
					wait = min(wait*2, startWaitMost)
				}
				next, release, cerr := a.remEnvAPIAsked(h)
				if cerr != nil {
					continue
				}
				if _, cerr = next.Hello(ctx); cerr != nil {
					release()
					continue
				}
				defer release()
				api = next
				break
			}
			wait = startWaitFirst
			a.post(func() { a.startWaitsFor(a.now(), paneID, "") })
		}
	}
}

func (a *App) waitFirstLink(paneID core.ID, h core.RemEnv) func(ctx context.Context) (remenv.API, func(), error) {
	return func(ctx context.Context) (remenv.API, func(), error) {
		waits := &a.remEnvsState().waits
		sw := waits.open(paneID)
		defer waits.close(paneID, sw)
		a.post(func() { a.startWaitsFirst(a.now(), paneID, h.Name) })
		defer a.post(func() { a.startWaitsFor(a.now(), paneID, "") })
		wait := startWaitFirst
		for {
			select {
			case <-sw.cancel:
				return nil, nil, errStartCancelled
			case <-ctx.Done():
				return nil, nil, ctx.Err()
			case <-sw.now:
			case <-time.After(wait):
				wait = min(wait*2, startWaitMost)
			}
			api, _, release, err := a.remEnvAPIFresh(ctx, h)
			if err == nil {
				return api, release, nil
			}
		}
	}
}

func (a *App) startWaitsFor(now time.Time, paneID core.ID, remEnv string) {
	st, ok := a.startOf(paneID)
	if !ok || !st.Active() || st.Waits == remEnv && !st.WaitsFirst {
		return
	}
	st.Waits, st.WaitsFirst = remEnv, false
	if remEnv == "" {
		st.Down, st.NextTry = time.Time{}, time.Time{}
	}
	a.setStart(now, paneID, st)
}

func (a *App) startLinkDown(paneID core.ID, down, next time.Time) {
	st, ok := a.startOf(paneID)
	if !ok || !st.Active() || st.Waits == "" {
		return
	}
	st.Down, st.NextTry = down, next
	a.setStart(a.now(), paneID, st)
}

func (a *App) startWaitsFirst(now time.Time, paneID core.ID, remEnv string) {
	st, ok := a.startOf(paneID)
	if !ok || !st.Active() || st.Waits == remEnv && st.WaitsFirst {
		return
	}
	st.Waits, st.WaitsFirst = remEnv, true
	a.setStart(now, paneID, st)
}

func (a *App) stepSent(paneID core.ID, name, detail string, sent, size int64) {
	st, ok := a.startOf(paneID)
	if !ok || !st.Active() {
		return
	}
	st.Steps = slices.Clone(st.Steps)
	for i := range st.Steps {
		if st.Steps[i].Name == name {
			st.Steps[i].Detail, st.Steps[i].Sent, st.Steps[i].Size = detail, sent, size
		}
	}
	a.setStart(a.now(), paneID, st)
}

const convPiece = 4 << 20

func (a *App) sendConversation(ctx context.Context, api remenv.API, paneID core.ID, h core.RemEnv, session, file string, b []byte, at int64) (int64, error) {
	total := int64(len(b))
	if total > remenv.MaxWholeWrite {
		return a.seedConversation(ctx, api, paneID, h, session, file, b, at)
	}
	gz := gzSize(b)
	before := int64(0)
	if total > 0 {
		before = gz * at / total
	}
	sum := sha256.New()
	sum.Write(b[:at])
	var sent int64
	if at == total && total > 0 {
		words := convWords(total, gz) + " · " + remenv.MBOf(gz, gz)
		a.post(func() { a.stepSent(paneID, "Conversation", words, gz, gz) })
		return 0, nil
	}
	if at == 0 {
		if err := keepThereApart(ctx, api, file, b, h.Name); err != nil {
			return 0, err
		}
	}
	for at < total || at == 0 {
		end := min(at+convPiece, total)
		var n int64
		var err error
		if at == 0 {
			n, err = api.WriteFileCompressed(ctx, file, b[:end], 0o600)
		} else {
			n, err = api.AppendFileCompressed(ctx, file, at, b[at:end])
		}
		if err != nil {
			return sent, err
		}
		sum.Write(b[at:end])
		at, sent = end, sent+n
		var c aheadCopy
		copy(c.sum[:], sum.Sum(nil))
		c.n = at
		st := a.remEnvsState()
		st.mu.Lock()
		if st.ahead == nil {
			st.ahead = map[string]aheadCopy{}
		}
		st.ahead[aheadKey(h.ID, session)] = c
		st.mu.Unlock()
		went := min(before+sent, gz)
		if at == total {
			went = gz
		}
		words := convWords(total, gz) + " · " + remenv.MBOf(went, gz)
		a.post(func() { a.stepSent(paneID, "Conversation", words, went, gz) })
		if total == 0 {
			break
		}
	}
	return sent, nil
}

func (a *App) seedConversation(ctx context.Context, api remenv.API, paneID core.ID, h core.RemEnv, session, file string, b []byte, at int64) (int64, error) {
	total := int64(len(b))
	say := func(went int64) {
		words := remenv.MB(total) + " · " + remenv.MBOf(went, total)
		a.post(func() { a.stepSent(paneID, "Conversation", words, went, total) })
	}
	if at == total {
		say(total)
		return 0, nil
	}
	if err := keepThereApart(ctx, api, file, b, h.Name); err != nil {
		return 0, err
	}
	var said int64
	err := writeRemoteWhole(ctx, api, file, b, func(n int64) {
		if n-said >= convPiece || n == total {
			said = n
			say(n)
		}
	})
	if err != nil {
		return 0, err
	}
	sum := sha256.Sum256(b)
	st := a.remEnvsState()
	st.mu.Lock()
	if st.ahead == nil {
		st.ahead = map[string]aheadCopy{}
	}
	st.ahead[aheadKey(h.ID, session)] = aheadCopy{n: total, sum: sum}
	st.mu.Unlock()
	return total, nil
}

type wholeWriter interface {
	WriteFile(ctx context.Context, path string, data []byte, mode fs.FileMode) error
	SeedInto(ctx context.Context, path string, bundle io.Reader, sum string, sent func(int64)) error
}

func writeRemoteWhole(ctx context.Context, api wholeWriter, p string, data []byte, sent func(int64)) error {
	if len(data) <= remenv.MaxWholeWrite {
		return api.WriteFile(ctx, p, data, 0o600)
	}
	if sent == nil {
		sent = func(int64) {}
	}
	sum := sha256.Sum256(data)
	return api.SeedInto(ctx, p, bytes.NewReader(data), hex.EncodeToString(sum[:]), sent)
}

func convWords(size, gz int64) string {
	return remenv.MB(size) + ", sent as " + remenv.MB(gz)
}

func gzSize(b []byte) int64 {
	cw := &countWriter{w: discard{}}
	zw, _ := gzip.NewWriterLevel(cw, gzip.BestSpeed)
	_, _ = zw.Write(b)
	_ = zw.Close()
	return cw.n
}

func newStartID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func (a *App) noteCancel(paneID core.ID, create func(ctx context.Context, api remenv.API, screen io.Writer, cols, rows int) (string, error)) func(ctx context.Context, api remenv.API, screen io.Writer, cols, rows int) (string, error) {
	return func(ctx context.Context, api remenv.API, screen io.Writer, cols, rows int) (string, error) {
		id, err := create(ctx, api, screen, cols, rows)
		var cs *cancelledStart
		if errors.As(err, &cs) {
			a.post(func() {
				h := a.remEnvsState()
				if h.cancelled == nil {
					h.cancelled = map[core.ID]*cancelledStart{}
				}
				h.cancelled[paneID] = cs
			})
		}
		return id, err
	}
}
