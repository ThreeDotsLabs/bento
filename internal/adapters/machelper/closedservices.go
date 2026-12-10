package machelper

import (
	"slices"
	"syscall"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/helper"
	"github.com/ThreeDotsLabs/bento/internal/procargs"
)

const serviceGrace = 2 * time.Second

func (r *relay) holdServices(svcs []helper.KeptService) {
	r.mu.Lock()
	r.servicesGen++
	gen := r.servicesGen
	r.services = slices.Clone(svcs)
	r.mu.Unlock()
	if r.log != nil && len(svcs) > 0 {
		r.log("the helper watches %d spaces' services until their agents end", len(svcs))
	}
	for _, s := range svcs {
		go r.watchService(gen, s)
	}
}

func (r *relay) takeServicesBack() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.servicesGen++
	r.services = nil
}

func (r *relay) keptServices() []helper.KeptService {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.services)
}

func (r *relay) watchService(gen int, s helper.KeptService) {
	if r.termDone != nil {
		for _, t := range s.Terms {
			<-r.termDone(t)
		}
	}
	r.mu.Lock()
	mine := r.servicesGen == gen && r.target == ""
	if mine {
		r.services = slices.DeleteFunc(r.services, func(x helper.KeptService) bool { return x.PID == s.PID && x.Stamp == s.Stamp })
	}
	r.mu.Unlock()
	if !mine {
		return
	}
	if stopKeptService(s) && r.log != nil {
		r.log("the helper stopped a space's service: its agents ended")
	}
}

func stopKeptService(s helper.KeptService) bool {
	same := func() bool {
		st, err := procargs.Stamp(s.PID)
		return err == nil && st == s.Stamp
	}
	if s.PID <= 0 || !same() {
		return false
	}
	_ = syscall.Kill(-s.PID, syscall.SIGTERM)
	deadline := time.Now().Add(serviceGrace)
	for time.Now().Before(deadline) {
		if !same() {
			return true
		}
		time.Sleep(50 * time.Millisecond)
	}
	if same() {
		_ = syscall.Kill(-s.PID, syscall.SIGKILL)
	}
	return true
}
