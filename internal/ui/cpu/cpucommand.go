package cpu

import (
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/perf"
)

func CutMiddle(s string, max int) string {
	r := []rune(s)
	if len(r) <= max || max < 8 {
		return s
	}
	head := (max - 1) / 3
	tail := max - 1 - head
	return string(r[:head]) + "…" + string(r[len(r)-tail:])
}

func (u *CPU) cpuPrograms(terminal string, max int) []perf.CpuProgram {
	if u.Perf() == nil {
		return nil
	}
	root := ""
	if _, wt, _, ok := u.State().Pane(core.ID(terminal)); ok {
		root = wt.Path
	}
	home := u.Home()
	return perf.FoldPrograms(u.Perf().Tree(terminal), u.Perf().Command, root, home, max)
}
