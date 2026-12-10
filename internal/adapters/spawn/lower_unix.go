//go:build unix

package spawn

import "syscall"

func lower(pid int) {
	own, err := syscall.Getpriority(syscall.PRIO_PROCESS, 0)
	if err != nil {
		return
	}
	_ = syscall.Setpriority(syscall.PRIO_PROCESS, pid, niceOf(own)+LowNice)
}
