package usagerec

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

const FileName = "usage-record.jsonl"

const DefaultKeep = core.UsageRecordKeep

type Log struct {
	Keep time.Duration
	Now  func() time.Time

	fsys files.FS
	path string
	mu   sync.Mutex
}

var _ Record = (*Log)(nil)

func NewLog(fsys files.FS, path string) *Log {
	return &Log{fsys: fsys, path: path}
}

func (l *Log) Path() string { return l.path }

func (l *Log) Append(rows []Row) error {
	if len(rows) == 0 {
		return nil
	}
	if err := check(rows); err != nil {
		return fmt.Errorf("usage record %s: %w", l.path, err)
	}
	lines, err := encode(rows)
	if err != nil {
		return fmt.Errorf("usage record %s: %w", l.path, err)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.fsys.MkdirAll(filepath.Dir(l.path), 0o755); err != nil {
		return fmt.Errorf("usage record %s: making its folder: %w", l.path, err)
	}
	f, err := l.fsys.OpenFile(l.path, files.O_APPEND|files.O_CREATE|files.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("usage record %s: %w", l.path, err)
	}
	if _, err := f.Write(lines); err != nil {
		f.Close()
		return fmt.Errorf("usage record %s: %w", l.path, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("usage record %s: %w", l.path, err)
	}
	return nil
}

func (l *Log) Load() (Loaded, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	data, err := l.fsys.ReadFile(l.path)
	if errors.Is(err, fs.ErrNotExist) {
		return Loaded{}, nil
	}
	if err != nil {
		return Loaded{}, fmt.Errorf("usage record %s: %w", l.path, err)
	}
	oldest := l.now().Add(-l.keep())
	var out Loaded
	lines, old := 0, 0
	for line := range bytes.SplitSeq(data, []byte("\n")) {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		lines++
		var row Row
		if json.Unmarshal(line, &row) != nil || row.When().IsZero() {
			out.Skipped++
			continue
		}
		if row.When().Before(oldest) {
			old++
			continue
		}
		out.Rows = append(out.Rows, row)
	}
	if (old+out.Skipped)*10 > lines {
		out.RewriteErr = l.rewrite(out.Rows)
	}
	return out, nil
}

func (l *Log) keep() time.Duration {
	if l.Keep > 0 {
		return l.Keep
	}
	return DefaultKeep
}

func (l *Log) now() time.Time {
	if l.Now != nil {
		return l.Now()
	}
	return time.Now()
}

func (l *Log) rewrite(rows []Row) error {
	lines, err := encode(rows)
	if err != nil {
		return fmt.Errorf("usage record %s: %w", l.path, err)
	}
	tmp, err := l.fsys.CreateTemp(filepath.Dir(l.path), ".usage-record-*.jsonl")
	if err != nil {
		return fmt.Errorf("usage record %s: rewriting it: %w", l.path, err)
	}
	defer l.fsys.Remove(tmp.Name())
	if _, err := tmp.Write(lines); err != nil {
		tmp.Close()
		return fmt.Errorf("usage record %s: rewriting it: %w", l.path, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("usage record %s: rewriting it: %w", l.path, err)
	}
	if err := l.fsys.Rename(tmp.Name(), l.path); err != nil {
		return fmt.Errorf("usage record %s: rewriting it: %w", l.path, err)
	}
	return nil
}

func encode(rows []Row) ([]byte, error) {
	var out bytes.Buffer
	for _, row := range rows {
		line, err := json.Marshal(row)
		if err != nil {
			return nil, fmt.Errorf("a row of %s: %w", row.When().Format(time.RFC3339), err)
		}
		out.Write(line)
		out.WriteByte('\n')
	}
	return out.Bytes(), nil
}
