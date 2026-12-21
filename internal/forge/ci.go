package forge

import (
	"slices"
	"sort"
	"strings"
	"time"
)

type Workflow struct {
	ID     int64
	Name   string
	Path   string
	Inputs []WorkflowInput
}

func (w Workflow) File() string {
	if i := strings.LastIndex(w.Path, "/"); i >= 0 {
		return w.Path[i+1:]
	}
	return w.Path
}

type WorkflowInput struct {
	Name        string
	Description string
	Type        string
	Required    bool
	Default     string
	Options     []string
}

func MissingInputs(w Workflow, values map[string]string) []string {
	var missing []string
	for _, in := range w.Inputs {
		if in.Required && strings.TrimSpace(values[in.Name]) == "" && in.Default == "" {
			missing = append(missing, in.Name)
		}
	}
	return missing
}

func UnknownInputs(w Workflow, values map[string]string) []string {
	known := map[string]bool{}
	for _, in := range w.Inputs {
		known[in.Name] = true
	}
	var unknown []string
	for k := range values {
		if !known[k] {
			unknown = append(unknown, k)
		}
	}
	sort.Strings(unknown)
	return unknown
}

type Run struct {
	ID                  int64
	Name, Branch, Event string
	Status, Conclusion  string
	URL                 string
	Created             time.Time
	HeadSHA             string
	PRs                 []int
}

func (r Run) Running() bool { return r.Status != "" && r.Status != "completed" }

type Job struct {
	ID, RunID          int64
	Name               string
	Status, Conclusion string
	URL                string
}

func FailedRuns(cs []Check) (runs []int64, names []string) {
	for _, c := range Latest(cs) {
		if c.RunID == 0 || CheckOutcome(c) != "FAILURE" || slices.Contains(runs, c.RunID) {
			continue
		}
		runs = append(runs, c.RunID)
		if c.Workflow != "" && !slices.Contains(names, c.Workflow) {
			names = append(names, c.Workflow)
		}
	}
	return runs, names
}
