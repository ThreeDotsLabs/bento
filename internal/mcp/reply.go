package mcp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/crash"
)

const ProgressEvery = 30 * time.Second

const ForwardLimit = 11 * time.Minute

type Waiting func(words string)

type reply struct {
	w      http.ResponseWriter
	id     json.RawMessage
	token  json.RawMessage
	stream bool
	every  time.Duration

	mu      sync.Mutex
	open    bool
	waiting bool
	words   string
	sent    int
	ended   bool
	stop    chan struct{}
}

func newReply(w http.ResponseWriter, req *http.Request, m message, every time.Duration) *reply {
	var p struct {
		Meta struct {
			Token json.RawMessage `json:"progressToken"`
		} `json:"_meta"`
	}
	_ = json.Unmarshal(m.Params, &p)
	token := p.Meta.Token
	if len(token) == 0 || string(token) == "null" {
		token = nil
	}
	return &reply{w: w, id: m.ID, token: token, every: every,
		stream: strings.Contains(req.Header.Get("Accept"), "text/event-stream")}
}

func (r *reply) wait(words string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ended || !r.stream {
		return
	}
	changed := !r.waiting || words != r.words
	r.waiting, r.words = true, words
	if !r.open {
		h := r.w.Header()
		h.Set("Content-Type", "text/event-stream")
		h.Set("Cache-Control", "no-store")
		r.w.WriteHeader(http.StatusOK)
		r.open, r.stop = true, make(chan struct{})
		crash.Go("an MCP call's progress", r.beat)
	}
	if changed {
		r.progressLocked()
	}
}

func (r *reply) answered() {
	r.mu.Lock()
	r.waiting = false
	r.mu.Unlock()
}

func (r *reply) beat() {
	t := time.NewTicker(r.every)
	defer t.Stop()
	for {
		select {
		case <-t.C:
			r.mu.Lock()
			if r.waiting && !r.ended {
				r.progressLocked()
			}
			r.mu.Unlock()
		case <-r.stop:
			return
		}
	}
}

func (r *reply) progressLocked() {
	if r.token == nil {
		fmt.Fprintf(r.w, ": %s\n\n", r.words)
	} else {
		r.sent++
		params, _ := json.Marshal(map[string]any{"progressToken": r.token, "progress": r.sent, "message": r.words})
		writeEvent(r.w, message{Method: "notifications/progress", Params: params})
	}
	flush(r.w)
}

func (r *reply) send(m message) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ended {
		return
	}
	if r.open {
		writeEvent(r.w, m)
		flush(r.w)
	} else {
		writeMessage(r.w, m)
	}
	r.endLocked()
}

func (r *reply) result(result any) {
	b, _ := json.Marshal(result)
	r.send(message{ID: r.id, Result: b})
}

func (r *reply) fail(code int, text string) {
	r.send(message{ID: r.id, Error: &rpcError{Code: code, Message: text}})
}

func (r *reply) end() {
	r.mu.Lock()
	r.endLocked()
	r.mu.Unlock()
}

func (r *reply) endLocked() {
	if r.ended {
		return
	}
	r.ended, r.waiting = true, false
	if r.stop != nil {
		close(r.stop)
	}
}

func (r *reply) streaming() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.open
}

func (r *reply) relayInto(resp *http.Response, name string, seen func(message), failed func(error) string) {
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		r.fail(-32000, name+" answered "+resp.Status)
		return
	}
	got := false
	each := func(b []byte) bool {
		var m message
		if json.Unmarshal(b, &m) != nil {
			return true
		}
		if m.Method == "" {
			if seen != nil {
				seen(m)
			}
			got = got || bytes.Equal(m.ID, r.id)
		}
		var out bytes.Buffer
		if json.Compact(&out, b) != nil {
			return true
		}
		r.mu.Lock()
		if !r.ended {
			fmt.Fprintf(r.w, "event: message\ndata: %s\n\n", out.Bytes())
			flush(r.w)
		}
		r.mu.Unlock()
		return true
	}
	var err error
	if strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		err = scanEvents(resp.Body, nil, each)
	} else {
		var b []byte
		b, err = io.ReadAll(io.LimitReader(resp.Body, 16<<20))
		each(bytes.TrimSpace(b))
	}
	if !got {
		why := name + " ended its answer without a result."
		if err != nil {
			why = failed(err)
		}
		r.fail(-32000, why)
		return
	}
	r.end()
}

func writeEvent(w io.Writer, m message) {
	if m.JSONRPC == "" {
		m.JSONRPC = "2.0"
	}
	b, _ := json.Marshal(m)
	fmt.Fprintf(w, "event: message\ndata: %s\n\n", b)
}

type Reply struct{ r *reply }

func NewReply(w http.ResponseWriter, req *http.Request, id, params json.RawMessage, every time.Duration) *Reply {
	return &Reply{r: newReply(w, req, message{ID: id, Params: params}, every)}
}

func (x *Reply) Holds() bool { return x.r.stream && x.r.token != nil }

func (x *Reply) Wait(words string) { x.r.wait(words) }

func (x *Reply) Send(v any) {
	b, _ := json.Marshal(v)
	r := x.r
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ended {
		return
	}
	if r.open {
		fmt.Fprintf(r.w, "event: message\ndata: %s\n\n", b)
		flush(r.w)
	} else {
		r.w.Header().Set("Content-Type", "application/json")
		_, _ = r.w.Write(append(b, '\n'))
	}
	r.endLocked()
}

func (x *Reply) End() { x.r.end() }
