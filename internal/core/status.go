package core

type Status int

const (
	Idle Status = iota
	Done
	Working
	Blocked
	Interrupted
)

func (s Status) rank() int {
	switch s {
	case Blocked:
		return 4
	case Interrupted:
		return 3
	}
	return int(s)
}

func (s Status) String() string {
	switch s {
	case Idle:
		return "idle"
	case Done:
		return "done"
	case Working:
		return "working"
	case Blocked:
		return "blocked"
	case Interrupted:
		return "interrupted"
	}
	return "unknown"
}

func Worst(statuses ...Status) Status {
	worst := Idle
	for _, s := range statuses {
		if s.rank() > worst.rank() {
			worst = s
		}
	}
	return worst
}
