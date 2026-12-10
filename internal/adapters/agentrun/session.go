package agentrun

import (
	"context"
	"log/slog"
	"sync/atomic"
	"time"

	"gioui.org/io/key"

	"github.com/ThreeDotsLabs/bento/internal/agents"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/term"
)

type Session struct {
	pane  core.ID
	t     *term.Session
	tab   promptTab
	codex bool
	queue typeQueue
	title string
	sleep func(time.Duration)
	now   func() time.Time
	ended atomic.Bool
}

var _ agents.Session = (*Session)(nil)

func newSession(pane core.ID, kind core.AgentKind, t *term.Session) *Session {
	return &Session{pane: pane, t: t, tab: t, codex: kind == core.AgentCodex, sleep: time.Sleep, now: time.Now}
}

func (s *Session) Prompt(_ context.Context, pr agents.Prompt) (agents.Delivered, error) {
	var got agents.Delivered
	var err error
	s.queue.wait(func() { got.MissedImages, err = s.typePrompt(pr.Text, pr.Images, !pr.Unsent) })
	return got, err
}

func (s *Session) Draft(text string) error {
	s.queue.add(func() {
		if _, err := s.typePrompt(text, nil, false); err != nil && !s.closed() {
			slog.Warn("words that waited to be typed could not be", "pane", s.pane, "err", err)
		}
	})
	return nil
}

func (s *Session) typePrompt(text string, images []core.PromptImage, send bool) (missed []int, err error) {
	text, ordered := core.NumberedInOrder(text, images)
	pieces := typedPieces(text, ordered, func(im core.PromptImage) string { return im.Path }, s.codex)
	if send {
		return typePieces(s.tab, pieces, s.sleep, s.now)
	}
	return pastePieces(s.tab, pieces, s.sleep, s.now)
}

func (s *Session) PastePictures(_ context.Context, paths []string) (missed []int, err error) {
	pieces := make([]typedPiece, len(paths))
	for i, p := range paths {
		pieces[i] = typedPiece{path: p, n: i}
	}
	s.queue.wait(func() { missed, err = pastePieces(s.tab, pieces, s.sleep, s.now) })
	return missed, err
}

func (s *Session) Interrupt() (bool, error) {
	return s.t.SendKey(key.Event{Name: key.NameEscape, State: key.Press}, "")
}

func (s *Session) Exited() (int, bool) { return s.t.ExitCode() }

func (s *Session) LastLine() string {
	return said.Why(s.t.Text(false))
}

func (s *Session) Busy() bool { return s.t.Busy() }

func (s *Session) Close() error {
	s.ended.Store(true)
	return s.t.Close()
}

func (s *Session) closed() bool { return s.ended.Load() }

func (s *Session) Terminal() agents.Terminal { return s.t }

func (s *Session) Shown() bool { return s.t.Drew() }

func (s *Session) Still() bool { return s.t.Placeholder() }

func (s *Session) Processes(context.Context) ([]agents.Proc, error) {
	procs := s.t.Running()
	out := make([]agents.Proc, 0, len(procs))
	for _, p := range procs {
		out = append(out, agents.Proc{Pid: p.Pid, Parent: p.Parent, Argv: p.Argv, Started: p.Started})
	}
	return out, nil
}

func (s *Session) Cost() agents.Cost {
	c := agents.Cost{Pid: s.t.Pid()}
	c.Emulation, c.Output = s.t.Cost()
	c.ScrollbackLines, c.Cols = s.t.Scrollback()
	return c
}
