package format

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"
)

var ErrMissing = errors.New("the version has no report format")

type Fetcher interface {
	Fetch(ctx context.Context, version string) ([]byte, error)
}

type Cache struct {
	fetcher    Fetcher
	retryAfter time.Duration
	timeout    time.Duration
	now        func() time.Time

	group singleflight.Group

	mu       sync.Mutex
	formats  map[string]*Format
	failures map[string]failure
	minute   time.Time
	fetches  int
}

type failure struct {
	err   error
	until time.Time
}

const (
	RetryAfter = time.Minute
	MissingFor = time.Hour
)

const FetchesAMinute = 10

var ErrBusy = errors.New("too many formats fetched this minute")

const keepFailures = 1000

const fetchTimeout = 15 * time.Second

func NewCache(fetcher Fetcher, now func() time.Time) *Cache {
	return &Cache{
		fetcher:    fetcher,
		retryAfter: RetryAfter,
		timeout:    fetchTimeout,
		now:        now,
		formats:    map[string]*Format{},
		failures:   map[string]failure{},
	}
}

func (c *Cache) Get(ctx context.Context, version string) (*Format, error) {
	if f, ok, err := c.known(version); ok {
		return f, err
	}
	ch := c.group.DoChan(version, func() (any, error) {
		if f, ok, err := c.known(version); ok {
			return f, err
		}
		if !c.mayFetch() {
			return nil, fmt.Errorf("fetching the format of %s: %w", version, ErrBusy)
		}
		fctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), c.timeout)
		defer cancel()
		f, err := c.fetch(fctx, version)
		c.mu.Lock()
		defer c.mu.Unlock()
		if err != nil {
			c.fail(version, err)
			return nil, err
		}
		delete(c.failures, version)
		c.formats[version] = f
		return f, nil
	})
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case r := <-ch:
		f, _ := r.Val.(*Format)
		return f, r.Err
	}
}

func (c *Cache) known(version string) (*Format, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if f, ok := c.formats[version]; ok {
		return f, true, nil
	}
	if fl, ok := c.failures[version]; ok && c.now().Before(fl.until) {
		return nil, true, fl.err
	}
	return nil, false, nil
}

func (c *Cache) mayFetch() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	if now.Sub(c.minute) >= time.Minute {
		c.minute, c.fetches = now, 0
	}
	if c.fetches >= FetchesAMinute {
		return false
	}
	c.fetches++
	return true
}

func (c *Cache) fail(version string, err error) {
	now := c.now()
	if len(c.failures) >= keepFailures {
		for v, fl := range c.failures {
			if !now.Before(fl.until) {
				delete(c.failures, v)
			}
		}
	}
	wait := c.retryAfter
	if errors.Is(err, ErrMissing) {
		wait = max(wait, MissingFor)
	}
	c.failures[version] = failure{err: err, until: now.Add(wait)}
}

func (c *Cache) fetch(ctx context.Context, version string) (*Format, error) {
	b, err := c.fetcher.Fetch(ctx, version)
	if err != nil {
		return nil, fmt.Errorf("fetching the format of %s: %w", version, err)
	}
	f, err := Parse(b)
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", ErrMissing, version, err)
	}
	return f, nil
}
