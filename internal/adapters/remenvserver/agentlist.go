package remenvserver

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/adapters/gitcmd"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
)

const maxListed = 256

func (x agentsService) List(ctx context.Context, _ *remenvv1.ListAgentsRequest) (*remenvv1.ListAgentsReply, error) {
	return &remenvv1.ListAgentsReply{Agents: x.s.listAgents(ctx)}, nil
}

func (s *Server) listAgents(ctx context.Context) []*remenvv1.RemEnvAgent {
	s.mu.Lock()
	ids := make([]string, 0, len(s.containers))
	for id, c := range s.containers {
		if c.shell {
			continue
		}
		ids = append(ids, id)
	}
	slices.SortFunc(ids, func(a, b string) int {
		if c := strings.Compare(s.deviceNames[s.containers[a].device], s.deviceNames[s.containers[b].device]); c != 0 {
			return c
		}
		return strings.Compare(a, b)
	})
	if len(ids) > maxListed {
		ids = ids[:maxListed]
	}
	out := make([]*remenvv1.RemEnvAgent, 0, len(ids))
	type look struct{ wt string }
	looks := make([]look, 0, len(ids))
	for _, id := range ids {
		c := s.containers[id]
		a := &remenvv1.RemEnvAgent{TerminalId: id, Agent: cmp.Or(c.agent, "claude"), WorktreeDir: c.wt, SignIn: c.signIn}
		if c.device != "" {
			a.Device = &remenvv1.Device{Id: c.device, Name: s.deviceNames[c.device]}
		}
		if h := s.hooks[id]; h != nil {
			var away bool
			a.Status, away = h.stateNow()
			if h.relayed {
				a.StateFrom, a.StateAway = s.deviceNames[c.device], away
			}
		}
		out = append(out, a)
		looks = append(looks, look{wt: c.wt})
	}
	s.mu.Unlock()
	for i, l := range looks {
		if l.wt == "" {
			continue
		}
		out[i].Branch = gitWord(ctx, l.wt, "symbolic-ref", "--quiet", "--short", "HEAD")
		out[i].Origin = gitWord(ctx, l.wt, "config", "--get", "remote.origin.url")
	}
	return out
}

func gitWord(ctx context.Context, dir string, args ...string) string {
	out, err := gitcmd.CommandContext(osFiles, ctx, dir, args...).Output()
	if err != nil {
		return ""
	}
	line, _, _ := strings.Cut(strings.TrimSpace(string(out)), "\n")
	return line
}
