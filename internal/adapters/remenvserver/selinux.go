package remenvserver

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"time"
)

var labelDisable = []string{"--security-opt", "label=disable"}

const selinuxFor = time.Minute

const selinuxAsk = 10 * time.Second

type selinuxCache struct {
	mu   sync.Mutex
	read map[string]selinuxRead
}

type selinuxRead struct {
	on bool
	at time.Time
}

func (s *Server) selinuxOn(ctx context.Context, which string) bool {
	if s.Helper {
		return false
	}
	s.selinux.mu.Lock()
	r, ok := s.selinux.read[which]
	s.selinux.mu.Unlock()
	if ok && time.Since(r.at) < selinuxFor {
		return r.on
	}
	actx, cancel := context.WithTimeout(ctx, selinuxAsk)
	defer cancel()
	out, err := s.dockerCmd(actx, which, "info", "--format", "{{json .SecurityOptions}}").Output()
	if err != nil {
		return false
	}
	on, known := selinuxIn(out)
	if !known {
		return false
	}
	s.selinux.mu.Lock()
	if s.selinux.read == nil {
		s.selinux.read = map[string]selinuxRead{}
	}
	s.selinux.read[which] = selinuxRead{on: on, at: time.Now()}
	s.selinux.mu.Unlock()
	return on
}

func selinuxIn(out []byte) (on, known bool) {
	var opts []string
	if err := json.Unmarshal(out, &opts); err != nil {
		return false, false
	}
	for _, o := range opts {
		name, _, _ := strings.Cut(o, ",")
		if strings.TrimSpace(name) == "name=selinux" {
			return true, true
		}
	}
	return false, true
}

func (s *Server) withSELinux(ctx context.Context, which string, args []string) []string {
	if len(args) == 0 || args[0] != runArgs()[0] || !s.selinuxOn(ctx, which) {
		return args
	}
	full := append([]string{args[0]}, labelDisable...)
	return append(full, args[1:]...)
}
