package term

import (
	"time"

	"golang.org/x/sys/unix"
)

func descendants(pid int) []int {
	procs, err := unix.SysctlKinfoProcSlice("kern.proc.all")
	if err != nil {
		return nil
	}
	kids := make(map[int][]int, len(procs))
	for _, p := range procs {
		if child, parent := int(p.Proc.P_pid), int(p.Eproc.Ppid); child > 0 && parent > 0 {
			kids[parent] = append(kids[parent], child)
		}
	}
	return walk(pid, kids)
}

func groupChildren(pgrp, parent int) int {
	procs, err := unix.SysctlKinfoProcSlice("kern.proc.pgrp", pgrp)
	if err != nil {
		return 0
	}
	n := 0
	for _, p := range procs {
		if int(p.Eproc.Ppid) == parent {
			n++
		}
	}
	return n
}

func table() map[int]procEntry {
	procs, err := unix.SysctlKinfoProcSlice("kern.proc.all")
	if err != nil {
		return nil
	}
	out := make(map[int]procEntry, len(procs))
	for _, p := range procs {
		if pid := int(p.Proc.P_pid); pid > 0 {
			st := p.Proc.P_starttime
			out[pid] = procEntry{parent: int(p.Eproc.Ppid), started: time.Unix(st.Sec, int64(st.Usec)*1000)}
		}
	}
	return out
}
