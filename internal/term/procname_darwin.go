package term

import (
	"fmt"

	"golang.org/x/sys/unix"
)

func processName(pid int) (string, error) {
	kp, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil {
		return "", fmt.Errorf("reading name of pid %d: %w", pid, err)
	}
	if kp.Proc.P_pid != int32(pid) {
		return "", fmt.Errorf("reading name of pid %d: no such process", pid)
	}
	return unix.ByteSliceToString(kp.Proc.P_comm[:]), nil
}
