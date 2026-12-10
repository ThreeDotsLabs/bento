package sandbox

import (
	"context"
	"strings"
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
	for {
		if w, ok := e.(interface{ Monitor() (Monitor, bool) }); ok {
			return w.Monitor()
		}
		if m, ok := e.(Monitor); ok {
			return m, true
		}
		u, ok := e.(interface{ Unwrap() Engine })
		if !ok {
			return nil, false
		}
		e = u.Unwrap()
	}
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
	for {
		if w, ok := e.(interface{ Lister() (ProcessLister, bool) }); ok {
			return w.Lister()
		}
		if l, ok := e.(ProcessLister); ok {
			return l, true
		}
		u, ok := e.(interface{ Unwrap() Engine })
		if !ok {
			return nil, false
		}
		e = u.Unwrap()
	}
}

func LeftRunning(procs []RunningProc) []RunningProc {
	listed := map[int]bool{}
	for _, p := range procs {
		listed[p.Pid] = true
	}
	first := func(of []RunningProc) (RunningProc, bool) {
		var out RunningProc
		found := false
		for _, p := range of {
			if !found || p.Started.Before(out.Started) || p.Started.Equal(out.Started) && p.Pid < out.Pid {
				out, found = p, true
			}
		}
		return out, found
	}
	var roots []RunningProc
	for _, p := range procs {
		if !listed[p.Parent] {
			roots = append(roots, p)
		}
	}
	init, ok := first(roots)
	if !ok {
		return nil
	}
	var children, agents []RunningProc
	for _, p := range procs {
		if p.Parent == init.Pid && p.Pid != init.Pid {
			children = append(children, p)
			if !strings.HasPrefix(p.Args, HelperDir+"/bento-agent forward") {
				agents = append(agents, p)
			}
		}
	}
	program, _ := first(agents)
	var out []RunningProc
	for _, p := range children {
		if p.Pid == program.Pid || strings.HasPrefix(p.Args, HelperDir+"/") {
			continue
		}
		out = append(out, p)
	}
	return out
}
