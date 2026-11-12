package sandbox

import (
	"context"
	"time"
)

type Monitor interface {
	Stats(ctx context.Context, id string, each func(ContainerStats)) error
	Top(ctx context.Context, id string) ([]Proc, error)
	Events(ctx context.Context, labels map[string]string, each func(ContainerEvent)) error
	Ping(ctx context.Context) (time.Duration, error)
}

type ContainerStats struct {
	Read                time.Time
	CPU                 time.Duration
	Memory, MemoryLimit uint64
	Pids, PidsLimit     uint64
	Periods, Throttled  uint64
	NetRx, NetTx        uint64
	DiskRead, DiskWrite uint64
}

type Proc struct {
	Pid    int
	Parent int
	Name   string
	RSS    uint64
	CPU    time.Duration
}

type ContainerEvent struct {
	At       time.Time
	Action   string
	ID       string
	Labels   map[string]string
	ExitCode string
}

func MonitorOf(e Engine) (Monitor, bool) {
	if u, ok := e.(interface{ Unwrap() Engine }); ok {
		e = u.Unwrap()
	}
	m, ok := e.(Monitor)
	return m, ok
}

type RunningProc struct {
	Pid, Parent int
	Args        string
	Started     time.Time
}

type ProcessLister interface {
	Running(ctx context.Context, id string) ([]RunningProc, error)
}

func ListerOf(e Engine) (ProcessLister, bool) {
	if u, ok := e.(interface{ Unwrap() Engine }); ok {
		e = u.Unwrap()
	}
	l, ok := e.(ProcessLister)
	return l, ok
}
