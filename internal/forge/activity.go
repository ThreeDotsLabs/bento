package forge

import "time"

type Activity struct {
	Items             []ActivityItem
	Approvals, Needed int
}

type ActivityItem struct {
	ID       string
	Review   bool
	State    string
	Author   string
	Bot      bool
	At       time.Time
	Body     string
	Path     string
	Line     int
	Comments int
	ThreadID string
}

type Outcome struct {
	Number   int
	Title    string
	State    string
	BaseRef  string
	MergedBy string
	MergedAt time.Time
	ClosedBy string
	MergeOID string
	Checks   []Check
}

func (o Outcome) Failed() (names []string, pending bool) {
	return failedOf(o.Checks)
}

func failedOf(checks []Check) (names []string, pending bool) {
	for _, c := range checks {
		switch CheckOutcome(c) {
		case "FAILURE":
			names = append(names, c.Name)
		case "PENDING":
			pending = true
		}
	}
	return names, pending
}
