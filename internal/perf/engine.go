package perf

import (
	"strings"
	"sync"
	"time"
)

var vmProcesses = map[string][]string{
	"OrbStack":        {"OrbStack Helper"},
	"Docker Desktop":  {"com.docker.virtualization", "com.docker.krun", "com.docker.hyperkit", "qemu-system-aarch64"},
	"Colima":          {"limactl", "qemu-system-aarch64"},
	"Lima":            {"limactl", "qemu-system-aarch64"},
	"Rancher Desktop": {"limactl", "qemu-system-aarch64"},
}

func VMProcesses(engine string) []string { return vmProcesses[engine] }

type ProcessFinder interface {
	FindProcess(names []string) (pid int, ok bool)
}

type engineState struct {
	mu      sync.Mutex
	name    string
	names   []string
	latency time.Duration
	silent  time.Duration
}

func (s *Sampler) SetEngine(name string) {
	s.engine.mu.Lock()
	defer s.engine.mu.Unlock()
	s.engine.name, s.engine.names = name, VMProcesses(name)
}

func (s *Sampler) SetEngineLatency(d time.Duration) {
	s.engine.mu.Lock()
	s.engine.latency = d
	s.engine.mu.Unlock()
}

func (s *Sampler) SetEngineSilent(d time.Duration) {
	s.engine.mu.Lock()
	s.engine.silent = d
	s.engine.mu.Unlock()
}

func matchesProcess(comm, name string) bool {
	if len(name) > 15 {
		name = name[:15]
	}
	return comm == name || strings.HasPrefix(comm, name)
}
