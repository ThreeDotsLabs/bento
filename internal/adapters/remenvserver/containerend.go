package remenvserver

import (
	"context"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

const containerRemoveIn = 10 * time.Second

const containerRemoveDelay = 500 * time.Millisecond

func (s *Server) containerRemoveTime() time.Duration {
	if s.containerRemoveLimit > 0 {
		return s.containerRemoveLimit
	}
	return containerRemoveIn
}

func (s *Server) endsWithContainer(t *terminal, which, name string) {
	limit := s.containerRemoveTime()
	t.mu.Lock()
	defer t.mu.Unlock()
	t.removeLimit = limit
	t.retryEvery = s.containerRetryEvery
	t.removeContainer = func() bool { return s.removeContainer(which, name, limit) }
}

func (s *Server) removeContainer(which, name string, limit time.Duration) bool {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	c := s.dockerCmd(ctx, which, "rm", "-f", name)
	c.WaitDelay = containerRemoveDelay
	out, err := c.CombinedOutput()
	if err == nil || strings.Contains(strings.ToLower(string(out)), "no such container") {
		return true
	}
	if strings.Contains(strings.ToLower(string(out)), "is already in progress") && s.endsWhileRemoved(ctx, which, name) {
		return true
	}
	if ctx.Err() != nil {
		s.logf("container %s of an ended agent: not removed in %s; it may still run", name, limit)
		return false
	}
	s.logf("container %s of an ended agent: not removed, it may still run: %s", name, remenv.Line(strings.TrimSpace(string(out))+" "+err.Error(), remenv.MaxDetail))
	return false
}

const inspectEvery = 100 * time.Millisecond

func (s *Server) endsWhileRemoved(ctx context.Context, which, name string) bool {
	for {
		out, err := s.dockerCmd(ctx, which, "inspect", "--type", "container", "--format", "{{.State.Running}}", name).CombinedOutput()
		said := strings.ToLower(strings.TrimSpace(string(out)))
		if err == nil && said == "false" || err != nil && strings.Contains(said, "no such") {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(inspectEvery):
		}
	}
}
