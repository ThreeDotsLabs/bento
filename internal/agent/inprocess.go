package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
)

const inProcessAddr = "127.0.0.1:1"

var inProcessCount atomic.Int64

func InProcess(onEvent func(), now func() time.Time) *Receiver {
	if now == nil {
		now = time.Now
	}
	n := inProcessCount.Add(1)
	addr := fmt.Sprintf("127.0.0.1:%d", 1+(n-1)%1000)
	return &Receiver{inAddr: addr, onEvent: onEvent, now: now, hooks: map[string]core.ID{}, tools: map[string]core.ID{}, panes: map[core.ID]Tokens{}, boots: map[string]boot{}}
}

func Heard(kind core.AgentKind, message []byte) (heard []Event) {
	switch kind {
	case core.AgentClaude:
		var hook struct {
			Name string `json:"hook_event_name"`
		}
		if json.Unmarshal(message, &hook) != nil {
			return nil
		}
		if ev, err := ParseHook(hook.Name, message); err == nil {
			heard = append(heard, ev)
		}
	case core.AgentCodex:
		var msg codexRPC
		if json.Unmarshal(message, &msg) != nil {
			return nil
		}
		b := &CodexBackend{onEvent: func(ev Event) { heard = append(heard, ev) }}
		b.observe(msg)
	}
	return heard
}

func (r *Receiver) Transport() http.RoundTripper { return inProcessTransport{r} }

type inProcessTransport struct{ r *Receiver }

func (t inProcessTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Host != t.r.Addr() {
		if req.Body != nil {
			req.Body.Close()
		}
		return nil, fmt.Errorf("this world has no network: %s", req.URL)
	}
	ctx, cancel := context.WithCancel(req.Context())
	in := req.Clone(ctx)
	if in.Body == nil {
		in.Body = http.NoBody
	}
	in.RemoteAddr = "127.0.0.1:2"
	in.RequestURI = req.URL.RequestURI()
	if in.Host == "" {
		in.Host = req.URL.Host
	}
	pr, pw := io.Pipe()
	stop := context.AfterFunc(t.r.closing(), func() {
		cancel()
		pw.CloseWithError(errors.New("bento closed"))
	})
	w := &pipeResponse{header: http.Header{}, body: pw, started: make(chan struct{})}
	c := t.r.counter
	if c != nil {
		c.Begin()
		in = in.WithContext(context.WithValue(in.Context(), countKey{}, c))
	}
	crash.Go("serving an in-process request", func() {
		defer func() {
			stop()
			w.WriteHeader(http.StatusOK)
			pw.Close()
			if c != nil {
				c.End()
			}
		}()
		t.r.serve(w, in)
	})
	select {
	case <-w.started:
	case <-ctx.Done():
		cancel()
		return nil, ctx.Err()
	}
	return &http.Response{
		Status:     fmt.Sprintf("%d %s", w.status, http.StatusText(w.status)),
		StatusCode: w.status,
		Proto:      "HTTP/1.1", ProtoMajor: 1, ProtoMinor: 1,
		Header:        w.header.Clone(),
		Body:          &cancelBody{ReadCloser: pr, cancel: cancel},
		ContentLength: -1,
		Request:       req,
	}, nil
}

type pipeResponse struct {
	header  http.Header
	body    *io.PipeWriter
	once    sync.Once
	status  int
	started chan struct{}
}

func (w *pipeResponse) Header() http.Header { return w.header }

func (w *pipeResponse) WriteHeader(code int) {
	w.once.Do(func() {
		w.status = code
		close(w.started)
	})
}

func (w *pipeResponse) Write(b []byte) (int, error) {
	w.WriteHeader(http.StatusOK)
	return w.body.Write(b)
}

func (w *pipeResponse) Flush() { w.WriteHeader(http.StatusOK) }

type cancelBody struct {
	io.ReadCloser
	cancel func()
}

func (b *cancelBody) Close() error {
	b.cancel()
	return b.ReadCloser.Close()
}

type Counter interface {
	Begin()
	End()
	Park()
	Unpark()
}

func (r *Receiver) Count(c Counter) { r.counter = c }

type countKey struct{}

func Wait(ctx context.Context) (resume func()) {
	c, ok := ctx.Value(countKey{}).(Counter)
	if !ok {
		return func() {}
	}
	c.Park()
	var once sync.Once
	return func() { once.Do(c.Unpark) }
}

func Turn(ctx context.Context, key string) {
	if c, ok := ctx.Value(countKey{}).(interface{ YieldKey(string) }); ok {
		c.YieldKey(key)
	}
}

func (r *Receiver) closing() context.Context {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed == nil {
		r.closed, r.close = context.WithCancel(context.Background())
	}
	return r.closed
}
