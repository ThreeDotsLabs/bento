package agentrun

import (
	"context"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/agents"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/term"
)

type Config struct {
	Start    func(term.Options) (*term.Session, error)
	OnOutput func()
	ExtraEnv []string
	Now      func() time.Time
}

type Runner struct {
	config func() Config

	mu       sync.Mutex
	sessions []*Session
}

var (
	_ agents.Runner   = (*Runner)(nil)
	_ agents.Attacher = (*Runner)(nil)
)

func New(config func() Config) *Runner { return &Runner{config: config} }

func (r *Runner) Start(_ context.Context, st agents.Start) (agents.Session, error) {
	c := r.config()
	var opts term.Options
	switch {
	case st.Attach != nil:
		opts = *st.Attach
	case st.Concierge != nil:
		opts = st.Concierge.Options()
		opts.Env = append(opts.Env, c.ExtraEnv...)
	default:
		opts = st.Launch.Options()
		opts.Env = append(opts.Env, c.ExtraEnv...)
	}
	opts.Cols, opts.Rows, opts.OnOutput, opts.Agent = st.Cols, st.Rows, c.OnOutput, true
	if st.Still != nil {
		opts.Placeholder, opts.Typeahead = st.Still, st.Typeahead
	}
	t, err := c.Start(opts)
	if err != nil {
		return nil, err
	}
	return r.Attach(st.Pane, st.Kind, t), nil
}

func (r *Runner) Attach(pane core.ID, kind core.AgentKind, t *term.Session) agents.Session {
	s := newSession(pane, kind, t)
	r.mu.Lock()
	r.sessions = append(r.sessions, s)
	r.mu.Unlock()
	return s
}

func (r *Runner) Drain() []agent.Event {
	now := time.Now
	if c := r.config(); c.Now != nil {
		now = c.Now
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []agent.Event
	live := r.sessions[:0]
	for _, s := range r.sessions {
		if _, ended := s.t.ExitCode(); ended || s.closed() {
			continue
		}
		live = append(live, s)
		if !s.codex {
			continue
		}
		title := s.t.Title()
		if title == s.title {
			continue
		}
		s.title = title
		name, up := agent.CodexTitle(title)
		out = append(out, agent.Event{PaneID: s.pane, At: now(), Hook: agent.HookTitle, SessionName: name, Up: up, Agent: core.AgentCodex})
	}
	r.sessions = live
	return out
}
