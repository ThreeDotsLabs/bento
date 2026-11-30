package agentrun

import (
	"context"
	"strings"
	"sync/atomic"
	"time"

	"gioui.org/io/key"

	"github.com/ThreeDotsLabs/bento/internal/agents"
	"github.com/ThreeDotsLabs/bento/internal/blocks"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/term"
)

type Session struct {
	pane   core.ID
	t      *term.Session
	tab    promptTab
	codex  bool
	title  string
	blocks *blocks.Scanner
	sleep  func(time.Duration)
	now    func() time.Time
	ended  atomic.Bool
}

var _ agents.Session = (*Session)(nil)

func newSession(pane core.ID, kind core.AgentKind, t *term.Session) *Session {
	return &Session{pane: pane, t: t, tab: t, codex: kind == core.AgentCodex, sleep: time.Sleep, now: time.Now}
}

func (s *Session) Prompt(_ context.Context, pr agents.Prompt) (agents.Delivered, error) {
	if len(pr.Images) == 0 {
		if err := s.tab.Write([]byte("\x1b[200~" + pr.Text + "\x1b[201~")); err != nil {
			return agents.Delivered{}, err
		}
		return agents.Delivered{}, s.tab.Write([]byte("\r"))
	}
	text, ordered := core.NumberedInOrder(pr.Text, pr.Images)
	pieces := typedPieces(text, ordered, func(im core.PromptImage) string { return im.Path }, s.codex)
	missed, err := typePieces(s.tab, pieces, s.sleep, s.now)
	return agents.Delivered{MissedImages: missed}, err
}

func (s *Session) Draft(text string) error {
	return s.tab.Write([]byte("\x1b[200~" + text + "\x1b[201~"))
}

func (s *Session) PastePictures(_ context.Context, paths []string) ([]int, error) {
	pieces := make([]typedPiece, len(paths))
	for i, p := range paths {
		pieces[i] = typedPiece{path: p, n: i}
	}
	return pastePieces(s.tab, pieces, s.sleep, s.now)
}

func (s *Session) Interrupt() (bool, error) {
	return s.t.SendKey(key.Event{Name: key.NameEscape, State: key.Press}, "")
}

func (s *Session) Exited() (int, bool) { return s.t.ExitCode() }

func (s *Session) LastLine() string {
	lines := strings.Split(strings.TrimRight(s.t.Text(false), " \n"), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if l := strings.TrimSpace(lines[i]); l != "" {
			return l
		}
	}
	return ""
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

func (s *Session) Blocks() []blocks.Hit {
	if s.blocks == nil {
		s.blocks = &blocks.Scanner{}
		s.t.Watch(s.blocks)
	}
	return s.blocks.Take()
}

func (s *Session) Cost() agents.Cost {
	c := agents.Cost{Pid: s.t.Pid()}
	c.Emulation, c.Output = s.t.Cost()
	c.ScrollbackLines, c.Cols = s.t.Scrollback()
	return c
}
