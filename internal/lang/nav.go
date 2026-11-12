package lang

type Status struct {
	Language string
	Server   string
	Version  string
	Install  string
	State    string
	Detail   string
	Pinned   string
	Folders  int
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
}

type Arrow struct {
	Down bool
	Up   bool
	Col  int
	Name string
}

type Ladder [][4]int
