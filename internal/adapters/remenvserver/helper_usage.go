package remenvserver

import (
	"math"
	"net/http"
	"slices"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/intercept"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
)

const helperDevice = "this-mac"

func (s *Server) CountedHelperAnswer(term, account string, responses bool, inner http.Handler) http.Handler {
	owner := &modelOwner{term: term}
	if responses {
		return s.countedAnswers(helperDevice, owner, account, intercept.Responses{}, responsesAnswer, inner)
	}
	return s.countedAnswers(helperDevice, owner, account, intercept.Claude{}, anthropicAnswer, inner)
}

func (s *Server) HasHelperAllowance(term string) bool {
	s.usage.mu.Lock()
	defer s.usage.mu.Unlock()
	return s.usage.allow[term] != nil
}

func (s *Server) SetHelperAllowances(as []*remenvv1.KeptAllowance) {
	in := map[string]bool{}
	for _, a := range as {
		term := a.GetTerminalId()
		if term == "" || math.IsNaN(a.GetLeft()) || math.IsInf(a.GetLeft(), 0) || len(a.GetSentence()) > 500 || len(a.GetAtLimit()) > 500 || len(a.GetEnded()) > 500 {
			continue
		}
		in[term] = true
		left := a.GetLeft() - s.usage.pendingWeight(helperDevice, term)
		s.usage.setAllowance(term, allowance{held: a.GetHeld(), sentence: a.GetSentence(), limitless: a.GetLimitless(), left: left, atLimit: a.GetAtLimit(), ended: a.GetEnded()})
	}
	s.usage.mu.Lock()
	var gone []string
	for term := range s.usage.allow {
		if !in[term] {
			gone = append(gone, term)
		}
	}
	s.usage.mu.Unlock()
	for _, term := range gone {
		if t, ok := s.terminal(term); ok {
			if ended, _ := t.exited(); !ended {
				continue
			}
		}
		s.usage.dropTerminal(term)
	}
}

func (s *Server) HelperUsage() []*remenvv1.UsageReport {
	return s.usage.after(helperDevice, 0, false)
}

func (s *Server) WatchHelperUsage() (changed <-chan struct{}, stop func()) {
	return s.usage.watch(helperDevice)
}

func (s *Server) TookHelperUsage(seq uint64) {
	s.usage.take(helperDevice, seq)
}

func (u *usageBook) pendingWeight(device, term string) float64 {
	u.mu.Lock()
	defer u.mu.Unlock()
	d := u.by[device]
	if d == nil {
		return 0
	}
	w := 0.0
	for _, r := range append(slices.Clone(d.reports), d.totals...) {
		if r.GetTerminalId() == term {
			w += core.TokenWeight(r.GetModel(), core.Tokens{Input: r.GetInput(), Output: r.GetOutput(), CacheRead: r.GetCacheRead(), CacheWrite: r.GetCacheWrite()})
		}
	}
	return w
}
