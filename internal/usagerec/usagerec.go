package usagerec

import (
	"fmt"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type Kind = core.UsageRecordKind

const (
	KindReading = core.UsageReadingRow
	KindAgent   = core.UsageAgentRow
)

type Row = core.UsageRecordRow

func HourOf(at time.Time) time.Time { return core.UsageHourOf(at) }

func check(rows []Row) error {
	for i, row := range rows {
		if row.When().IsZero() {
			return fmt.Errorf("row %d of %d has the kind %q and no hour", i+1, len(rows), row.Kind)
		}
	}
	return nil
}

type Loaded struct {
	Rows       []Row
	Skipped    int
	RewriteErr error
}

type Record interface {
	Append(rows []Row) error
	Load() (Loaded, error)
	Path() string
}

type Memory struct {
	Err  error
	Name string

	mu   sync.Mutex
	rows []Row
}

var _ Record = (*Memory)(nil)

func (m *Memory) Append(rows []Row) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Err != nil {
		return m.Err
	}
	if err := check(rows); err != nil {
		return fmt.Errorf("usage record in memory: %w", err)
	}
	m.rows = append(m.rows, rows...)
	return nil
}

func (m *Memory) Path() string { return m.Name }

func (m *Memory) Load() (Loaded, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Err != nil {
		return Loaded{}, m.Err
	}
	return Loaded{Rows: append([]Row(nil), m.rows...)}, nil
}
