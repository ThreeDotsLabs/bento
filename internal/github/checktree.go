package github

import (
	"fmt"
	"strings"
)

type CheckNode struct {
	Name     string
	Path     string
	Check    *Check
	Children []CheckNode
}

func (n CheckNode) Leaves() []Check {
	if n.Check != nil {
		return []Check{*n.Check}
	}
	var out []Check
	for _, c := range n.Children {
		out = append(out, c.Leaves()...)
	}
	return out
}

var outcomeRank = map[string]int{"FAILURE": 0, "PENDING": 1, "CANCELLED": 2, "SUCCESS": 3, "": 4}

func (n CheckNode) Outcome() string {
	if n.Check != nil {
		return CheckOutcome(*n.Check)
	}
	worst := ""
	for _, c := range n.Children {
		if o := c.Outcome(); outcomeRank[o] < outcomeRank[worst] {
			worst = o
		}
	}
	return worst
}

func splitCheckName(name string) (group, job, entry string) {
	job = name
	if g, rest, ok := strings.Cut(name, " / "); ok {
		group, job = g, rest
	}
	if strings.HasSuffix(job, ")") {
		if i := strings.Index(job, " ("); i > 0 {
			job, entry = job[:i], job[i+2:len(job)-1]
		}
	}
	return group, job, entry
}

func CheckTree(cs []Check) []CheckNode {
	type job struct {
		name    string
		entries []string
		checks  []Check
	}
	type top struct {
		group string
		jobs  []*job
	}
	var tops []*top
	byGroup := map[string]*top{}
	jobOf := func(t *top, name string) *job {
		for _, j := range t.jobs {
			if j.name == name {
				return j
			}
		}
		j := &job{name: name}
		t.jobs = append(t.jobs, j)
		return j
	}
	for _, c := range cs {
		group, name, entry := splitCheckName(c.Name)
		key := group
		if group == "" {
			key = " " + name
		}
		t := byGroup[key]
		if t == nil {
			t = &top{group: group}
			byGroup[key] = t
			tops = append(tops, t)
		}
		j := jobOf(t, name)
		j.entries = append(j.entries, entry)
		j.checks = append(j.checks, c)
	}

	jobNodes := func(j *job, parent string) []CheckNode {
		matrix := len(j.checks) > 1
		for _, e := range j.entries {
			matrix = matrix && e != ""
		}
		if matrix {
			g := CheckNode{Name: j.name, Path: join2(parent, j.name)}
			for i := range j.checks {
				g.Children = append(g.Children, CheckNode{Name: j.entries[i], Path: join2(g.Path, j.entries[i]), Check: &j.checks[i]})
			}
			return []CheckNode{g}
		}
		var out []CheckNode
		for i := range j.checks {
			name := j.name
			if j.entries[i] != "" {
				name += " (" + j.entries[i] + ")"
			}
			out = append(out, CheckNode{Name: name, Path: join2(parent, name), Check: &j.checks[i]})
		}
		return out
	}

	var out []CheckNode
	for _, t := range tops {
		if t.group == "" {
			for _, j := range t.jobs {
				out = append(out, jobNodes(j, "")...)
			}
			continue
		}
		g := CheckNode{Name: t.group, Path: t.group}
		for _, j := range t.jobs {
			g.Children = append(g.Children, jobNodes(j, g.Path)...)
		}
		if len(g.Children) == 1 {
			only := g.Children[0]
			only.Name = t.group + " / " + only.Name
			if only.Check != nil && strings.TrimPrefix(only.Name, t.group+" / ") == t.group {
				only.Name = t.group
			}
			only.Path = t.group
			retag(&only)
			out = append(out, only)
			continue
		}
		out = append(out, g)
	}
	return out
}

func retag(n *CheckNode) {
	for i := range n.Children {
		n.Children[i].Path = join2(n.Path, n.Children[i].Name)
		retag(&n.Children[i])
	}
}

func join2(parent, name string) string {
	if parent == "" {
		return name
	}
	return parent + "/" + name
}

func GroupSummary(leaves []Check) string {
	failed, running := 0, 0
	for _, c := range leaves {
		switch CheckOutcome(c) {
		case "FAILURE":
			failed++
		case "PENDING":
			running++
		}
	}
	switch {
	case failed > 0:
		return fmt.Sprintf("%d of %d jobs failed", failed, len(leaves))
	case running > 0:
		return fmt.Sprintf("%d of %d jobs running", running, len(leaves))
	case len(leaves) == 1:
		return "1 job"
	}
	return fmt.Sprintf("%d jobs", len(leaves))
}
