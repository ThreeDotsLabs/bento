package ui

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/perf"
)

func commandText(argv []string, root, home string) string {
	if len(argv) == 0 {
		return ""
	}
	out := make([]string, len(argv))
	out[0] = filepath.Base(argv[0])
	for i, arg := range argv[1:] {
		out[i+1] = shortArg(arg, root, home)
	}
	return strings.Join(out, " ")
}

func shortArg(arg, root, home string) string {
	if key, val, ok := strings.Cut(arg, "="); ok && strings.HasPrefix(key, "-") {
		return key + "=" + shortArg(val, root, home)
	}
	if !filepath.IsAbs(arg) {
		return arg
	}
	for _, base := range []struct{ dir, as string }{{root, "."}, {home, "~"}} {
		if base.dir == "" {
			continue
		}
		if rel, err := filepath.Rel(base.dir, arg); err == nil && rel != ".." && !strings.HasPrefix(rel, "../") {
			if rel == "." {
				return base.as
			}
			return base.as + "/" + rel
		}
	}
	return arg
}

func cutMiddle(s string, max int) string {
	r := []rune(s)
	if len(r) <= max || max < 8 {
		return s
	}
	head := (max - 1) / 3
	tail := max - 1 - head
	return string(r[:head]) + "…" + string(r[len(r)-tail:])
}

type cpuProgram struct {
	text string
	n    int
	cpu  float64
}

func (u *UI) cpuPrograms(terminal string, max int) []cpuProgram {
	if u.perf == nil {
		return nil
	}
	root := ""
	if _, wt, _, ok := u.state.Pane(core.ID(terminal)); ok {
		root = wt.Path
	}
	home := u.home()
	return foldPrograms(u.perf.Tree(terminal), u.perf.Command, root, home, max)
}

func foldPrograms(procs []perf.Process, argv func(pid int) []string, root, home string, max int) []cpuProgram {
	var out []cpuProgram
	for _, p := range procs {
		if p.CPU < 1 {
			break
		}
		text := commandText(argv(p.Pid), root, home)
		if text == "" {
			text = p.Name
		}
		if i := slices.IndexFunc(out, func(c cpuProgram) bool { return c.text == text }); i >= 0 {
			out[i].n++
			out[i].cpu += p.CPU
			continue
		}
		out = append(out, cpuProgram{text: text, n: 1, cpu: p.CPU})
	}
	slices.SortStableFunc(out, func(a, b cpuProgram) int {
		switch {
		case a.cpu > b.cpu:
			return -1
		case a.cpu < b.cpu:
			return 1
		}
		return 0
	})
	return out[:min(max, len(out))]
}
