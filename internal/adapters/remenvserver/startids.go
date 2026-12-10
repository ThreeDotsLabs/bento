package remenvserver

import (
	"errors"
	"regexp"
	"sync"
)

var startIDRe = regexp.MustCompile(`^[0-9a-f]{32}$`)

type startIDs struct {
	mu      sync.Mutex
	by      map[string]*startOnce
	unnamed int
}

type startOnce struct {
	done chan struct{}
	term string
	err  error
}

func (s *startIDs) run(id string, start func() (string, error)) (string, error) {
	if id == "" {
		s.mu.Lock()
		s.unnamed++
		s.mu.Unlock()
		defer func() {
			s.mu.Lock()
			s.unnamed--
			s.mu.Unlock()
		}()
		return start()
	}
	if !startIDRe.MatchString(id) {
		return "", errors.New("a start's id is 32 hex digits")
	}
	for {
		s.mu.Lock()
		if s.by == nil {
			s.by = map[string]*startOnce{}
		}
		o, known := s.by[id]
		if !known {
			o = &startOnce{done: make(chan struct{})}
			s.by[id] = o
		}
		s.mu.Unlock()
		if known {
			<-o.done
			if o.err == nil {
				return o.term, nil
			}
			continue
		}
		o.term, o.err = start()
		if o.err != nil {
			s.mu.Lock()
			delete(s.by, id)
			s.mu.Unlock()
		}
		close(o.done)
		return o.term, o.err
	}
}

func (s *startIDs) ended(term string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, o := range s.by {
		select {
		case <-o.done:
			if o.term == term {
				delete(s.by, id)
			}
		default:
		}
	}
}

func (s *startIDs) running() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.unnamed > 0 {
		return true
	}
	for _, o := range s.by {
		select {
		case <-o.done:
		default:
			return true
		}
	}
	return false
}

func (s *startIDs) done() map[string]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]string{}
	for id, o := range s.by {
		select {
		case <-o.done:
			if o.err == nil {
				out[id] = o.term
			}
		default:
		}
	}
	return out
}

func (s *startIDs) took(by map[string]string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, term := range by {
		if !startIDRe.MatchString(id) {
			continue
		}
		if s.by == nil {
			s.by = map[string]*startOnce{}
		}
		o := &startOnce{done: make(chan struct{}), term: term}
		close(o.done)
		s.by[id] = o
	}
}
