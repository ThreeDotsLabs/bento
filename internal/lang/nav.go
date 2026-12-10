package lang

import "time"

type Status struct {
	Language    string
	Server      string
	Version     string
	Install     string
	Title       string
	Group       string
	State       string
	Since       time.Time
	Typical     time.Duration
	Forecast    time.Duration
	Needs       *Needs
	Declined    bool
	Failed      string
	Again       bool
	RemEnv      string
	NotInImage  bool
	Space       string
	SpaceID     string
	AddTool     string
	AddOff      string
	Where       string
	Detail      string
	Output      string
	ServerOlder string
	Pinned      string
	Newer       string
	Folders     int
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
}

type Arrow struct {
	Down bool
	Up   bool
	Col  int
	Name string
}

type Ladder [][4]int
