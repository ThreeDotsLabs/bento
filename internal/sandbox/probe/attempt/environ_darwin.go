package attempt

import "golang.org/x/sys/unix"

func environOf(pid int) ([]byte, error) {
	return unix.SysctlRaw("kern.procargs2", pid)
}
