package receive

import (
	"context"
	"log/slog"
	"maps"
	"sync"
	"time"
)

const (
	errForbidden   = "forbidden"
	errTooLarge    = "too_large"
	errUnsupported = "unsupported"
	errBadReport   = "bad_report"
	errRateLimited = "rate_limited"
	errOverBudget  = "over_budget"
	errNoFormat    = "no_format"
	errFormatFetch = "format_fetch"
	errDecode      = "decode"
	errWrite       = "write"
	errPathsWrite  = "paths_write"
	errPanic       = "panic"
)

type Stats struct {
	mu        sync.Mutex
	reports   int
	rows      int
	pathRows  int
	errors    map[string]int
	lastError map[string]string
}

func NewStats() *Stats {
	return &Stats{errors: map[string]int{}, lastError: map[string]string{}}
}

func (s *Stats) report() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reports++
}

func (s *Stats) row() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rows++
}

func (s *Stats) paths(n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pathRows += n
}

func (s *Stats) fail(kind string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.errors[kind]++
	if err != nil {
		msg := err.Error()
		if len(msg) > 300 {
			msg = msg[:300]
		}
		s.lastError[kind] = msg
	}
}

type Summary struct {
	Reports   int
	Rows      int
	PathRows  int
	Errors    map[string]int
	LastError map[string]string
}

func (s *Stats) Take() Summary {
	s.mu.Lock()
	defer s.mu.Unlock()
	sum := Summary{
		Reports:   s.reports,
		Rows:      s.rows,
		PathRows:  s.pathRows,
		Errors:    maps.Clone(s.errors),
		LastError: maps.Clone(s.lastError),
	}
	s.reports, s.rows, s.pathRows = 0, 0, 0
	clear(s.errors)
	clear(s.lastError)
	return sum
}

func (s *Stats) Log(ctx context.Context, log *slog.Logger, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			s.logOnce(log)
			return
		case <-t.C:
			s.logOnce(log)
		}
	}
}

func (s *Stats) logOnce(log *slog.Logger) {
	sum := s.Take()
	if sum.Reports == 0 && sum.PathRows == 0 && len(sum.Errors) == 0 {
		return
	}
	log.Info("reports",
		"reports", sum.Reports,
		"rows", sum.Rows,
		"path_rows", sum.PathRows,
		"errors", sum.Errors,
		"last_error", sum.LastError,
	)
}
