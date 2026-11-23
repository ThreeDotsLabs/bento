//go:build darwin

package perf

import "golang.org/x/sys/unix"

func TotalMemory() uint64 {
	n, err := unix.SysctlUint64("hw.memsize")
	if err != nil {
		return 0
	}
	return n
}
