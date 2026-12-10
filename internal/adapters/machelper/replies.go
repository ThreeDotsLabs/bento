package machelper

import (
	"bytes"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
)

var drainWait = 45 * time.Second

func (r *relay) waitQuiet(until time.Time) bool {
	wake := time.AfterFunc(time.Until(until), func() {
		r.mu.Lock()
		r.cond.Broadcast()
		r.mu.Unlock()
	})
	defer wake.Stop()
	for len(r.replies) > 0 && time.Now().Before(until) {
		r.cond.Wait()
	}
	return len(r.replies) == 0
}

func (r *relay) drain() (streaming []string, ok bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.draining = true
	if r.waitQuiet(time.Now().Add(drainWait)) {
		return nil, true
	}
	streaming = r.streaming()
	r.draining = false
	r.cond.Broadcast()
	return streaming, false
}

func (r *relay) drainUnless(successor bool) ([]string, bool) {
	if successor {
		return nil, true
	}
	return r.drain()
}

func (r *relay) undrain() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.draining = false
	r.cond.Broadcast()
}

func (r *relay) streaming() []string {
	var terms []string
	for rp := range r.replies {
		t := rp.term
		if t == "" {
			t = "an agent starting"
		}
		if !slices.Contains(terms, t) {
			terms = append(terms, t)
		}
	}
	slices.Sort(terms)
	return terms
}

type reply struct {
	term      string
	answering atomic.Bool
}

func (r *relay) beginReply(term string) (*reply, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for r.draining && !r.frozen {
		r.cond.Wait()
	}
	if r.frozen {
		return nil, false
	}
	if r.replies == nil {
		r.replies = map[*reply]bool{}
	}
	rp := &reply{term: term}
	r.replies[rp] = true
	r.busy++
	return rp, true
}

func (r *relay) endReply(rp *reply) {
	r.mu.Lock()
	delete(r.replies, rp)
	r.mu.Unlock()
	r.done()
}

func (r *relay) noteCut(terms []string) {
	for _, t := range terms {
		if !slices.Contains(r.cut, t) {
			r.cut = append(r.cut, t)
		}
	}
}

func (r *relay) cutOpened() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.pruneHeld()
	return slices.Clone(r.cut)
}

func (r *relay) gaveUp(h *held) {
	if term := r.modelTerm(h); term != "" {
		r.noteCut([]string{term})
	}
}

func (r *relay) waitsAgain(h *held) {
	term := r.modelTerm(h)
	if term == "" {
		return
	}
	r.cut = slices.DeleteFunc(r.cut, func(t string) bool { return t == term })
	if len(r.cut) == 0 {
		r.cut = nil
	}
}

func (r *relay) modelTerm(h *held) string {
	if h.forYou || !isModelRequest(h.pre) {
		return ""
	}
	term, _ := r.keptOf(h.token)
	return term
}

func isModelRequest(pre []byte) bool {
	line, _, _ := bytes.Cut(pre, []byte("\r\n"))
	_, rest, _ := strings.Cut(string(line), " ")
	target, _, _ := strings.Cut(rest, " ")
	rest, ok := strings.CutPrefix(target, "/hook/")
	if !ok {
		return false
	}
	_, path, ok := strings.Cut(rest, "/")
	if !ok {
		return false
	}
	path = "/" + path
	return strings.HasPrefix(path, modelPrefix+"/") || strings.HasPrefix(path, agent.ResponsesPath+"/")
}

func (r *relay) tookCut(terms []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cut = slices.DeleteFunc(r.cut, func(t string) bool { return slices.Contains(terms, t) })
	if len(r.cut) == 0 {
		r.cut = nil
	}
}

func abortReply(w http.ResponseWriter) {
	if cw, ok := w.(*connWriter); ok {
		_ = cw.c.Close()
		return
	}
	panic(http.ErrAbortHandler)
}

type replyWriter struct {
	w  http.ResponseWriter
	rp *reply
}

func (w *replyWriter) Header() http.Header { return w.w.Header() }

func (w *replyWriter) WriteHeader(code int) {
	w.rp.answering.Store(true)
	w.w.WriteHeader(code)
}

func (w *replyWriter) Write(p []byte) (int, error) {
	w.rp.answering.Store(true)
	return w.w.Write(p)
}

func (w *replyWriter) Flush() {
	if f, ok := w.w.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *replyWriter) Unwrap() http.ResponseWriter { return w.w }

func (r *relay) answersEnded(most time.Duration) (bool, []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.waitQuiet(time.Now().Add(most)) {
		return true, nil
	}
	return false, r.streaming()
}

func (r *relay) passingNow() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.busy
}

func (r *relay) waitIdle(most time.Duration) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	until := time.Now().Add(most)
	wake := time.AfterFunc(most, func() {
		r.mu.Lock()
		r.cond.Broadcast()
		r.mu.Unlock()
	})
	defer wake.Stop()
	for r.busy > 0 && time.Now().Before(until) {
		r.cond.Wait()
	}
	return r.busy == 0
}
