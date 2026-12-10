package remenvserver

import (
	"log"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/modelroute"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

var drainWait = remenv.HandOverAnswerWait

func streamingTerms(said string) ([]string, bool) {
	_, rest, ok := strings.Cut(said, "still streaming after ")
	if !ok {
		return nil, false
	}
	_, rest, ok = strings.Cut(rest, "(")
	if !ok {
		return nil, false
	}
	list, _, ok := strings.Cut(rest, ")")
	if !ok {
		return nil, false
	}
	var terms []string
	for _, t := range strings.Split(list, ",") {
		if t = strings.TrimSpace(t); t != "" {
			terms = append(terms, t)
		}
	}
	return terms, len(terms) > 0
}

type modelAnswers struct {
	mu   sync.Mutex
	cond *sync.Cond
	by   map[string]int
	n    int
	held bool
}

func (a *modelAnswers) condLocked() *sync.Cond {
	if a.cond == nil {
		a.cond = sync.NewCond(&a.mu)
	}
	return a.cond
}

func (a *modelAnswers) begin(term string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	for a.held {
		a.condLocked().Wait()
	}
	if a.by == nil {
		a.by = map[string]int{}
	}
	a.by[term]++
	a.n++
	return true
}

func (a *modelAnswers) end(term string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.by[term]--; a.by[term] <= 0 {
		delete(a.by, term)
	}
	a.n--
	a.condLocked().Broadcast()
}

func (a *modelAnswers) waitNone(until time.Time) {
	c := a.condLocked()
	wake := time.AfterFunc(time.Until(until), func() {
		a.mu.Lock()
		c.Broadcast()
		a.mu.Unlock()
	})
	defer wake.Stop()
	for a.n > 0 && time.Now().Before(until) {
		c.Wait()
	}
}

func (a *modelAnswers) drain(wait time.Duration, lg *log.Logger) ([]string, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	start := time.Now()
	a.held = true
	a.waitNone(start.Add(wait))
	if a.n == 0 {
		if d := time.Since(start); d >= time.Millisecond && lg != nil {
			lg.Printf("handing over once the model answers ended, after %s", d.Round(time.Millisecond))
		}
		return nil, true
	}
	var streaming []string
	for term := range a.by {
		if term == "" {
			term = "an agent starting"
		}
		streaming = append(streaming, term)
	}
	slices.Sort(streaming)
	a.held = false
	a.condLocked().Broadcast()
	if lg != nil {
		lg.Printf("not handing over: model answers still streaming after %s, terminals %s; nothing cut", wait, strings.Join(streaming, ", "))
	}
	return streaming, false
}

func (a *modelAnswers) release() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.held = false
	a.condLocked().Broadcast()
}

func (s *Server) gatedAnswers(owner *modelOwner, h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if !modelroute.Answer(req.Method, req.URL.Path) {
			h.ServeHTTP(w, req)
			return
		}
		term := owner.get()
		if !s.answers.begin(term) {
			panic(http.ErrAbortHandler)
		}
		defer s.answers.end(term)
		h.ServeHTTP(w, req)
	})
}
