package remenvserver

import (
	"context"
	"os/exec"
	"strings"
	"time"
)

const oneShotLabel = "bento.oneshot=1"

func runArgs(args ...string) []string {
	return append([]string{"run", "--pull", "never"}, args...)
}

func (s *Server) oneShotCmd(ctx context.Context, which string, args ...string) (*exec.Cmd, func(error)) {
	name := "bento-oneshot-" + randomHex(8)
	extra := []string{"--name", name, "--label", oneShotLabel, "--label", "bento.boot=" + s.bootID}
	if s.installID != "" {
		extra = append(extra, "--label", s.installLabel())
	}
	full := append([]string{args[0]}, extra...)
	full = append(full, args[1:]...)
	return s.dockerCmd(ctx, which, full...), func(err error) {
		if err == nil {
			return
		}
		rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		_ = s.dockerCmd(rctx, which, "rm", "-f", name).Run()
	}
}

func (s *Server) sweepNeverStarted(ctx context.Context) {
	out, err := s.dockerCmd(ctx, "account", "ps", "-a", "--filter", "status=created", "--format", "{{.ID}}\t{{.Image}}\t{{.CreatedAt}}").Output()
	if err != nil {
		return
	}
	for _, id := range neverStarted(string(out), time.Now()) {
		_ = s.dockerCmd(ctx, "account", "rm", "-f", id).Run()
	}
}

func neverStarted(out string, now time.Time) []string {
	var ids []string
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		f := strings.SplitN(line, "\t", 3)
		if len(f) != 3 || !strings.HasPrefix(f[1], "bento-probe:") {
			continue
		}
		at, err := time.Parse("2006-01-02 15:04:05 -0700 MST", strings.TrimSpace(f[2]))
		if err != nil || now.Sub(at) < time.Minute {
			continue
		}
		ids = append(ids, f[0])
	}
	return ids
}
