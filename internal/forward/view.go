package forward

type State int

const (
	NotForwarded State = iota
	Forwarded
	Cant
	Stopped
	NothingListens
	LinkDown
	Published
	Asleep
)

func (s State) String() string {
	switch s {
	case Forwarded:
		return "forwarded"
	case Cant:
		return "can't"
	case Stopped:
		return "stopped"
	case NothingListens:
		return "nothing listens"
	case LinkDown:
		return "link down"
	case Published:
		return "published at start"
	case Asleep:
		return "asleep"
	}
	return "not forwarded"
}

type Why int

const (
	Taken Why = iota + 1
	Privileged
	BadPort
	NoAddress
	OldSandbox
	NoSandbox
	Failed
	OwnPort
)

type CantWhy struct {
	Why       Why
	Address   string
	MacPort   int
	ByPane    string
	ByProgram string
	Offer     int
	Detail    string
	Port      int
}

type Row struct {
	Port               int
	Program            string
	Kind               Kind
	Name               string
	Listed, Rule, Hand bool
	Listens            bool
	State              State
	Address            string
	MacPort            int
	Cant               *CantWhy
	Waits              bool
	Restore            bool
}

func (r Row) Dormant() bool { return r.State == LinkDown || r.State == Asleep }

func (v View) Down() bool { return v.LinkDown || v.Asleep }

func (v View) DownWords(machine string) string {
	if v.Asleep {
		return AsleepWords
	}
	return LinkDownWords(machine)
}

func (r Row) IsForwarded() bool {
	return r.State == Forwarded || r.State == NothingListens || r.State == LinkDown || r.State == Published || r.State == Asleep
}

type View struct {
	Available bool
	Remote    bool
	LinkDown  bool
	Asleep    bool
	Read      bool
	Rows      []Row
}

func (v View) Row(port int) (Row, bool) {
	for _, r := range v.Rows {
		if r.Port == port {
			return r, true
		}
	}
	return Row{}, false
}
