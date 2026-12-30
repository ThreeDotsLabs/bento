package agents

import (
	"context"
	"time"

	"gioui.org/io/key"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/term"
)

type Runner interface {
	Start(ctx context.Context, s Start) (Session, error)
	Drain() []agent.Event
}

type Attacher interface {
	Attach(pane core.ID, kind core.AgentKind, t *term.Session) Session
}

type Start struct {
	Pane       core.ID
	Kind       core.AgentKind
	Launch     agent.Launch
	Concierge  *agent.ConciergeLaunch
	Attach     *term.Options
	Cols, Rows int
	Still      *term.Screen
	Typeahead  []byte
}

type Session interface {
	Terminal() Terminal
	Prompt(ctx context.Context, p Prompt) (Delivered, error)
	Draft(text string) error
	PastePictures(ctx context.Context, paths []string) (missed []int, err error)
	Interrupt() (bool, error)
	Exited() (code int, ok bool)
	LastLine() string
	Busy() bool
	Shown() bool
	Still() bool
	Processes(ctx context.Context) ([]Proc, error)
	Cost() Cost
	Close() error
}

type Terminal interface {
	Snapshot() term.Snapshot
	SendKey(ev key.Event, text string) (bool, error)
	EncodeKey(ev key.Event, text string) []byte
	Write(p []byte) error
	Resize(cols, rows int) error
	SetMetrics(cellW, cellH, padLeft int)
	Scroll(delta int)
	ScrollToBottom()
	Exited() (bool, error)
	ExitCode() (code int, ok bool)
	Wheel(col, row, lines int)
	Text(vt bool) string
	ScrollToRow(row int)
	SelectRange(startRow, startCol, endRow, endCol int)
	Mouse(ev term.MouseEvent)
	MouseReport(ev term.MouseReport)
	Modes() term.Modes
	TakeCopied() (string, bool)
	ClearScreen() bool
	Reset()
	LinkAt(col, row int) string
	SelectAll()
	ClearSelection()
	SelectionText() (string, bool)
	Paste(text string) error
	Title() string
	Screen() term.Screen
	KeptScreen() term.Screen
	SetColours(c term.Colours)
	ReadText() (text string, above int)
	LauncherNotes() []string
}

type Proc struct {
	Pid, Parent int
	Argv        []string
	Started     time.Time
}

type Cost struct {
	Pid             int
	Emulation       time.Duration
	Output          uint64
	ScrollbackLines int
	Cols            int
}

type Prompt struct {
	Text   string
	Images []core.PromptImage
	Unsent bool
}

type Delivered struct {
	MissedImages []int
}
