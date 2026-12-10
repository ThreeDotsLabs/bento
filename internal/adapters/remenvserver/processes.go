package remenvserver

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
)

var topColumns = []string{"-eo", "pid,ppid,etime,args"}

func (s *Server) agentProcesses(ctx context.Context, id string) ([]*remenvv1.ContainerProcess, error) {
	c, ok := s.containerOf(id)
	if !ok {
		return nil, errors.New("no agent's container for that terminal")
	}
	out, err := s.dockerCmd(ctx, c.docker, append([]string{"top", c.name}, topColumns...)...).Output()
	if err != nil {
		return nil, fmt.Errorf("listing the container's processes: %w", err)
	}
	return topRows(string(out)), nil
}

func topRows(out string) []*remenvv1.ContainerProcess {
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	var procs []*remenvv1.ContainerProcess
	for _, line := range lines[min(1, len(lines)):] {
		pid, rest := nextField(line)
		parent, rest := nextField(rest)
		elapsed, rest := nextField(rest)
		args := strings.TrimSpace(rest)
		p, err1 := strconv.Atoi(pid)
		pp, err2 := strconv.Atoi(parent)
		if err1 != nil || err2 != nil || args == "" {
			continue
		}
		procs = append(procs, &remenvv1.ContainerProcess{Pid: int32(p), Parent: int32(pp), ElapsedSeconds: etimeSeconds(elapsed), Args: args})
	}
	return procs
}

func nextField(s string) (field, rest string) {
	s = strings.TrimLeft(s, " \t")
	if i := strings.IndexAny(s, " \t"); i >= 0 {
		return s[:i], s[i:]
	}
	return s, ""
}

func etimeSeconds(s string) int64 {
	var days int64
	if d, rest, ok := strings.Cut(s, "-"); ok {
		n, err := strconv.ParseInt(d, 10, 64)
		if err != nil {
			return 0
		}
		days, s = n, rest
	}
	var total int64
	for _, part := range strings.Split(s, ":") {
		n, err := strconv.ParseInt(part, 10, 64)
		if err != nil {
			return 0
		}
		total = total*60 + n
	}
	return total + days*24*3600
}

func (x agentsService) Processes(ctx context.Context, r *remenvv1.ProcessesRequest) (*remenvv1.ProcessesReply, error) {
	procs, err := x.s.agentProcesses(ctx, r.GetTerminalId())
	if err != nil {
		return nil, status.Error(codes.NotFound, err.Error())
	}
	return &remenvv1.ProcessesReply{Processes: procs}, nil
}
