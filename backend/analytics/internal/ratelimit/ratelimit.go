package ratelimit

import (
	"sync"
	"time"

	"github.com/hashicorp/golang-lru/v2/simplelru"
)

type Limiter struct {
	limit  int
	window time.Duration
	now    func() time.Time

	mu  sync.Mutex
	ids *simplelru.LRU[[16]byte, *count]
}

type count struct {
	since time.Time
	n     int
}

func New(limit int, window time.Duration, ids int, now func() time.Time) *Limiter {
	lru, err := simplelru.NewLRU[[16]byte, *count](ids, nil)
	if err != nil {
		panic(err)
	}
	return &Limiter{limit: limit, window: window, now: now, ids: lru}
}

func (l *Limiter) Allow(id [16]byte) bool {
	now := l.now()
	l.mu.Lock()
	defer l.mu.Unlock()
	c, ok := l.ids.Get(id)
	if !ok || now.Sub(c.since) >= l.window {
		l.ids.Add(id, &count{since: now, n: 1})
		return true
	}
	if c.n >= l.limit {
		return false
	}
	c.n++
	return true
}

type Ceiling struct {
	limit  int
	window time.Duration
	now    func() time.Time

	mu    sync.Mutex
	since time.Time
	n     int
}

func NewCeiling(limit int, window time.Duration, now func() time.Time) *Ceiling {
	return &Ceiling{limit: limit, window: window, now: now}
}

func (c *Ceiling) Allow() bool {
	now := c.now()
	c.mu.Lock()
	defer c.mu.Unlock()
	if now.Sub(c.since) >= c.window {
		c.since, c.n = now, 0
	}
	if c.n >= c.limit {
		return false
	}
	c.n++
	return true
}

type Window struct {
	Bytes int
	Per   time.Duration
}

type Budget struct {
	now func() time.Time

	mu      sync.Mutex
	windows []budgetWindow
}

type budgetWindow struct {
	Window
	since time.Time
	used  int
}

func NewBudget(now func() time.Time, windows ...Window) *Budget {
	b := &Budget{now: now}
	for _, w := range windows {
		b.windows = append(b.windows, budgetWindow{Window: w})
	}
	return b
}

func (b *Budget) Spend(n int) bool {
	now := b.now()
	b.mu.Lock()
	defer b.mu.Unlock()
	for i := range b.windows {
		w := &b.windows[i]
		if now.Sub(w.since) >= w.Per {
			w.since, w.used = now, 0
		}
		if w.used+n > w.Bytes {
			return false
		}
	}
	for i := range b.windows {
		b.windows[i].used += n
	}
	return true
}
