package mcp

import (
	"sync"
	"time"
)

const CachedMissFor = 30 * time.Second

type CachedStore struct {
	Store Store
	Now   func() time.Time

	mu sync.Mutex
	m  map[string]*cachedCred
}

type cachedCred struct {
	ready chan struct{}
	c     Credential
	ok    bool
	err   error
	at    time.Time
}

func NewCachedStore(s Store) *CachedStore { return &CachedStore{Store: s} }

func (s *CachedStore) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *CachedStore) Get(url string) (Credential, bool, error) {
	s.mu.Lock()
	e := s.m[url]
	if e != nil && !s.fresh(e) {
		e = nil
	}
	if e == nil {
		e = &cachedCred{ready: make(chan struct{})}
		if s.m == nil {
			s.m = map[string]*cachedCred{}
		}
		s.m[url] = e
		s.mu.Unlock()
		s.read(url, e)
	} else {
		s.mu.Unlock()
	}
	<-e.ready
	return e.c, e.ok, e.err
}

func (s *CachedStore) fresh(e *cachedCred) bool {
	select {
	case <-e.ready:
	default:
		return true
	}
	return e.ok || s.now().Sub(e.at) < CachedMissFor
}

func (s *CachedStore) read(url string, e *cachedCred) {
	defer close(e.ready)
	e.c, e.ok, e.err = s.Store.Get(url)
	e.at = s.now()
	if e.err != nil {
		s.mu.Lock()
		if s.m[url] == e {
			delete(s.m, url)
		}
		s.mu.Unlock()
	}
}

func (s *CachedStore) Set(url string, c Credential) error {
	err := s.Store.Set(url, c)
	s.mu.Lock()
	defer s.mu.Unlock()
	if err != nil {
		delete(s.m, url)
		return err
	}
	e := &cachedCred{ready: make(chan struct{}), c: c, ok: !c.Zero(), at: s.now()}
	close(e.ready)
	if s.m == nil {
		s.m = map[string]*cachedCred{}
	}
	s.m[url] = e
	return nil
}
