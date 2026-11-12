package term

import "time"

const maxDescendants = 256

func walk(root int, kids map[int][]int) []int {
	var out []int
	queue := append([]int(nil), kids[root]...)
	seen := map[int]bool{root: true}
	for len(queue) > 0 && len(out) < maxDescendants {
		pid := queue[0]
		queue = queue[1:]
		if seen[pid] {
			continue
		}
		seen[pid] = true
		out = append(out, pid)
		queue = append(queue, kids[pid]...)
	}
	return out
}

type procEntry struct {
	parent  int
	started time.Time
}

type Proc struct {
	Pid, Parent int
	Argv        []string
	Started     time.Time
}

func tree(root int) []Proc {
	t := table()
	if t == nil {
		return nil
	}
	kids := make(map[int][]int, len(t))
	for pid, e := range t {
		kids[e.parent] = append(kids[e.parent], pid)
	}
	var out []Proc
	for _, pid := range append([]int{root}, walk(root, kids)...) {
		e, ok := t[pid]
		if !ok {
			continue
		}
		argv, err := processArgs(pid)
		if err != nil || len(argv) == 0 {
			continue
		}
		out = append(out, Proc{Pid: pid, Parent: e.parent, Argv: argv, Started: e.started})
	}
	return out
}
