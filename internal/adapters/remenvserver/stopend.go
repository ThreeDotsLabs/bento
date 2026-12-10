package remenvserver

import (
	"context"
	"strings"
	"time"
)

const StopLimit = 20 * time.Second

func (s *Server) EndBoot(limit time.Duration) {
	if s.Helper || s.bootID == "" {
		return
	}
	defer s.recovered("ending this boot's work", nil)
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	ts := s.terms()
	ts.mu.Lock()
	var ending []*terminal
	for _, t := range ts.m {
		ending = append(ending, t)
	}
	ts.mu.Unlock()
	for _, t := range ending {
		s.closeTerminal(t.id)
	}
	for _, t := range ending {
		select {
		case <-t.done:
		case <-ctx.Done():
		}
	}
	for _, which := range []string{"account", "machine"} {
		out, err := s.dockerCmd(ctx, which, "ps", "-aq", "--filter", "label=bento.boot="+s.bootID).Output()
		if err != nil {
			continue
		}
		for _, id := range strings.Fields(string(out)) {
			_ = s.dockerCmd(ctx, which, "rm", "-f", id).Run()
		}
	}
	s.logf("stopped: %d terminals ended", len(ending))
}
