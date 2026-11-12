package fswatch

import (
	"errors"
	"path/filepath"
	"strings"
	"time"
)

var ErrUnsupported = errors.New("fswatch: file watching is not supported on this system")

var ErrClosed = errors.New("fswatch: watcher is closed")

type Op uint8

const (
	Create Op = 1 << iota
	Remove
	Modify
	Rename
	IsDir
	MustRescan
)

func (o Op) String() string {
	if o == 0 {
		return "0"
	}
	names := []string{"Create", "Remove", "Modify", "Rename", "IsDir", "MustRescan"}
	var parts []string
	for i, n := range names {
		if o&(1<<i) != 0 {
			parts = append(parts, n)
		}
	}
	return strings.Join(parts, "|")
}

type Event struct {
	Path string
	Op   Op
}

type Options struct {
	Latency  time.Duration
	Coalesce time.Duration
	Ignore   func(path string) bool
}

const (
	defaultLatency  = 50 * time.Millisecond
	defaultCoalesce = 100 * time.Millisecond
)

func (o Options) withDefaults() Options {
	if o.Latency <= 0 {
		o.Latency = defaultLatency
	}
	if o.Coalesce <= 0 {
		o.Coalesce = defaultCoalesce
	}
	if o.Ignore == nil {
		o.Ignore = DefaultIgnore
	}
	return o
}

type Source interface {
	Events() <-chan []Event
	SetRoots(roots []string) error
	Close() error
}

var (
	_ Source = (*Watcher)(nil)
	_ Source = (*Fake)(nil)
)

func DefaultIgnore(path string) bool {
	if filepath.Base(path) == ".DS_Store" {
		return true
	}
	slashed := filepath.ToSlash(path)
	i := strings.LastIndex(slashed, "/.git/")
	if i < 0 {
		return false
	}
	rest := slashed[i+len("/.git/"):]
	if after, ok := strings.CutPrefix(rest, "worktrees/"); ok {
		j := strings.IndexByte(after, '/')
		if j < 0 {
			return false
		}
		rest = after[j+1:]
	}
	switch rest {
	case "index", "index.lock", "ORIG_HEAD", "objects", "logs", "lfs":
		return true
	}
	for _, dir := range []string{"objects/", "logs/", "lfs/"} {
		if strings.HasPrefix(rest, dir) {
			return true
		}
	}
	return false
}
