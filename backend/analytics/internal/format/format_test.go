package format_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ThreeDotsLabs/bento/backend/analytics/internal/format"
	"github.com/ThreeDotsLabs/bento/backend/analytics/internal/formattest"
)

type countingFetcher struct {
	mu       sync.Mutex
	fetches  map[string]int
	err      error
	format   []byte
	gate     chan struct{}
	inFlight atomic.Int32
}

func (f *countingFetcher) Fetch(_ context.Context, version string) ([]byte, error) {
	f.inFlight.Add(1)
	defer f.inFlight.Add(-1)
	if f.gate != nil {
		<-f.gate
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.fetches[version]++
	return f.format, f.err
}

func (f *countingFetcher) count(version string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.fetches[version]
}

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) add(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

func newFetcher() *countingFetcher {
	return &countingFetcher{fetches: map[string]int{}, format: formattest.Binary}
}

func TestParse_FindsTheReport(t *testing.T) {
	f, err := format.Parse(formattest.Binary)

	require.NoError(t, err)
	assert.Equal(t, format.ReportName, f.Report.FullName())
}

func TestParse_GarbageIsAnError(t *testing.T) {
	_, err := format.Parse([]byte("not a descriptor set"))

	assert.Error(t, err)
}

func TestCache_FetchesEachVersionOnce(t *testing.T) {
	fetcher := newFetcher()
	c := format.NewCache(fetcher, (&clock{}).now)

	first, err1 := c.Get(t.Context(), "0.15.0")
	second, err2 := c.Get(t.Context(), "0.15.0")
	_, err3 := c.Get(t.Context(), "0.16.0")

	require.NoError(t, errors.Join(err1, err2, err3))
	assert.Same(t, first, second)
	assert.Equal(t, 1, fetcher.count("0.15.0"))
	assert.Equal(t, 1, fetcher.count("0.16.0"))
}

func TestCache_ReportsArrivingTogetherShareOneFetch(t *testing.T) {
	fetcher := newFetcher()
	fetcher.gate = make(chan struct{})
	c := format.NewCache(fetcher, (&clock{}).now)

	var wg sync.WaitGroup
	errs := make([]error, 10)
	for i := range errs {
		wg.Go(func() { _, errs[i] = c.Get(t.Context(), "0.15.0") })
	}
	require.Eventually(t, func() bool { return fetcher.inFlight.Load() == 1 }, time.Second, time.Millisecond)
	close(fetcher.gate)
	wg.Wait()

	require.NoError(t, errors.Join(errs...))
	assert.Equal(t, 1, fetcher.count("0.15.0"))
}

func TestCache_RemembersAFailedFetchForAMinute(t *testing.T) {
	fetcher := newFetcher()
	fetcher.err = errors.New("github is down")
	clk := &clock{t: time.Unix(0, 0)}
	c := format.NewCache(fetcher, clk.now)

	_, err1 := c.Get(t.Context(), "0.15.0")
	clk.add(59 * time.Second)
	_, err2 := c.Get(t.Context(), "0.15.0")

	assert.ErrorContains(t, err1, "github is down")
	assert.ErrorContains(t, err2, "github is down")
	assert.NotErrorIs(t, err1, format.ErrMissing)
	assert.Equal(t, 1, fetcher.count("0.15.0"))
}

func TestCache_TriesAgainAfterAMinute(t *testing.T) {
	fetcher := newFetcher()
	fetcher.err = errors.New("github is down")
	clk := &clock{t: time.Unix(0, 0)}
	c := format.NewCache(fetcher, clk.now)
	_, _ = c.Get(t.Context(), "0.15.0")

	fetcher.err = nil
	clk.add(time.Minute)
	f, err := c.Get(t.Context(), "0.15.0")

	require.NoError(t, err)
	assert.NotNil(t, f)
	assert.Equal(t, 2, fetcher.count("0.15.0"))
}

func TestCache_RemembersAMissingFormatForAnHour(t *testing.T) {
	fetcher := newFetcher()
	fetcher.err = fmt.Errorf("404: %w", format.ErrMissing)
	clk := &clock{t: time.Unix(0, 0)}
	c := format.NewCache(fetcher, clk.now)

	_, _ = c.Get(t.Context(), "0.99.0")
	clk.add(59 * time.Minute)
	_, err := c.Get(t.Context(), "0.99.0")

	assert.ErrorIs(t, err, format.ErrMissing)
	assert.Equal(t, 1, fetcher.count("0.99.0"))
}

func TestCache_FetchesAtMostTenVersionsAMinute(t *testing.T) {
	fetcher := newFetcher()
	fetcher.err = fmt.Errorf("%w: 404", format.ErrMissing)
	clk := &clock{t: time.Unix(0, 0)}
	c := format.NewCache(fetcher, clk.now)
	for i := range format.FetchesAMinute {
		_, _ = c.Get(t.Context(), fmt.Sprintf("9.9.%d", i))
	}

	_, busy := c.Get(t.Context(), "9.9.100")
	clk.add(time.Minute)
	_, later := c.Get(t.Context(), "9.9.100")

	assert.ErrorIs(t, busy, format.ErrBusy)
	assert.NotErrorIs(t, busy, format.ErrMissing, "a busy minute is a 503: the report comes again")
	assert.ErrorIs(t, later, format.ErrMissing)
	assert.Equal(t, 1, fetcher.count("9.9.100"))
}

func TestCache_UnreadableFormatIsMissing(t *testing.T) {
	fetcher := newFetcher()
	fetcher.format = []byte("not a descriptor set")
	c := format.NewCache(fetcher, (&clock{}).now)

	_, err := c.Get(t.Context(), "0.15.0")

	assert.ErrorIs(t, err, format.ErrMissing)
}

func TestHTTPFetcher_PutsTheVersionInTheURL(t *testing.T) {
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		w.Write([]byte("format"))
	}))
	defer srv.Close()
	f := format.HTTPFetcher{URL: srv.URL + "/v{version}/report-format.binpb", Client: srv.Client()}

	b, err := f.Fetch(t.Context(), "0.15.0")

	require.NoError(t, err)
	assert.Equal(t, "format", string(b))
	assert.Equal(t, "/v0.15.0/report-format.binpb", path)
}

func TestHTTPFetcher_NotFoundIsMissing(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()
	f := format.HTTPFetcher{URL: srv.URL + "/{version}", Client: srv.Client()}

	_, err := f.Fetch(t.Context(), "0.15.0")

	assert.ErrorIs(t, err, format.ErrMissing)
}

func TestHTTPFetcher_ServerErrorIsNotMissing(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer srv.Close()
	f := format.HTTPFetcher{URL: srv.URL + "/{version}", Client: srv.Client()}

	_, err := f.Fetch(t.Context(), "0.15.0")

	require.Error(t, err)
	assert.NotErrorIs(t, err, format.ErrMissing)
}
