package perf

import (
	"path/filepath"
	"slices"
	"strings"
)

func CommandText(argv []string, root, home string) string {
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

type CpuProgram struct {
	Text string
	N    int
	Cpu  float64
}

func FoldPrograms(procs []Process, argv func(pid int) []string, root, home string, max int) []CpuProgram {
	var out []CpuProgram
	for _, p := range procs {
		if p.CPU < 1 {
			break
		}
		text := CommandText(argv(p.Pid), root, home)
		if text == "" {
			text = p.Name
		}
		if i := slices.IndexFunc(out, func(c CpuProgram) bool { return c.Text == text }); i >= 0 {
			out[i].N++
			out[i].Cpu += p.CPU
			continue
		}
		out = append(out, CpuProgram{Text: text, N: 1, Cpu: p.CPU})
	}
	slices.SortStableFunc(out, func(a, b CpuProgram) int {
		switch {
		case a.Cpu > b.Cpu:
			return -1
		case a.Cpu < b.Cpu:
			return 1
		}
		return 0
	})
	return out[:min(max, len(out))]
}
