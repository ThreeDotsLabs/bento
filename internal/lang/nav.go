package lang

import (
	"time"

	"github.com/ThreeDotsLabs/bento/internal/lang/docs"
	"github.com/ThreeDotsLabs/bento/internal/lang/server"
)

type Fix struct {
	Title, Label       string
	Note               string
	Busy, Failed, None string
	Command, Tab       string
}

type Severity int

const (
	Error Severity = iota + 1
	Warning
	Info
	Hint
)

func (s Severity) String() string {
	switch s {
	case Error:
		return "error"
	case Warning:
		return "warning"
	case Info:
		return "info"
	}
	return "hint"
}

type Diagnostic struct {
	WorktreeID, Path           string
	Line, Col, EndLine, EndCol int
	Severity                   Severity
	Source, Message            string
}

type DiagnosticCount struct{ Errors, Warnings int }

func (c *DiagnosticCount) Add(s Severity) {
	switch s {
	case Error:
		c.Errors++
	case Warning:
		c.Warnings++
	}
}

type Download struct {
	Runtime         server.Runtime
	Title           string
	Full, For, Size string
}

type Status struct {
	Language      string
	Server        string
	Version       string
	Install       string
	Title         string
	Group         string
	State         string
	Since         time.Time
	Typical       time.Duration
	Forecast      time.Duration
	Needs         *Needs
	Declined      bool
	Failed        string
	Again         bool
	RemEnv        string
	NotInImage    bool
	Space         string
	SpaceID       string
	AddTool       string
	AddOff        string
	Where         string
	Detail        string
	Problem       string
	ProblemAsk    []string
	ProblemSource string
	Code          DiagnosticCount
	Fix           *Fix
	Log           string
	Output        string
	ServerOlder   string
	Pinned        string
	Newer         string
	Managed       bool
	Folders       int
	Can           Can
}

type Can struct {
	Known                     bool
	Hover, Format, FormatPart bool
}

type Hover struct {
	Text  string
	Plain bool
	Docs  docs.Docs
}

type Span struct{ Line, Col, EndLine, EndCol int }

type Edit struct {
	Span
	Text string
}

func (s Status) InASpacesImage() bool { return s.RemEnv != "" }

func (s Status) Who() string {
	if s.InASpacesImage() {
		return s.Server + " on " + s.RemEnv
	}
	return s.Server
}

type Kind int

const (
	Definition Kind = iota
	TypeDefinition
	Implementation
	References
)

func (k Kind) String() string {
	switch k {
	case Definition:
		return "declaration"
	case TypeDefinition:
		return "type declaration"
	case Implementation:
		return "implementation"
	case References:
		return "usage"
	}
	return "target"
}

type Location struct {
	WorktreeID string
	Path       string
	Line, Col  int
	EndLine    int
	EndCol     int
	Text       string
	Name       string
	Detail     string
	OutsideOn  string
	OutsideIn  string
}

type Arrow struct {
	Down bool
	Up   bool
	Col  int
	Name string
}

type Ladder [][4]int
