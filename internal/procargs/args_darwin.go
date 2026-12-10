package procargs

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"

	"golang.org/x/sys/unix"
)

func Of(pid int) ([]string, error) {
	buf, err := unix.SysctlRaw("kern.procargs2", pid)
	if err != nil {
		return nil, fmt.Errorf("reading args of pid %d: %w", pid, err)
	}
	if len(buf) < 4 {
		return nil, fmt.Errorf("args of pid %d: short buffer", pid)
	}
	argc := int(binary.LittleEndian.Uint32(buf))
	rest := buf[4:]
	if i := bytes.IndexByte(rest, 0); i >= 0 {
		rest = rest[i:]
	}
	rest = bytes.TrimLeft(rest, "\x00")
	argv := make([]string, 0, argc)
	for len(argv) < argc && len(rest) > 0 {
		arg, tail, _ := bytes.Cut(rest, []byte{0})
		argv = append(argv, string(arg))
		rest = tail
	}
	return argv, nil
}

func Exec(pid int) (string, error) {
	buf, err := unix.SysctlRaw("kern.procargs2", pid)
	if err != nil {
		return "", fmt.Errorf("reading the program of pid %d: %w", pid, err)
	}
	if len(buf) < 5 {
		return "", fmt.Errorf("the program of pid %d: short buffer", pid)
	}
	path, _, _ := bytes.Cut(buf[4:], []byte{0})
	return string(path), nil
}

func Stamp(pid int) (int64, error) {
	kp, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil {
		return 0, fmt.Errorf("reading the start of pid %d: %w", pid, err)
	}
	if int(kp.Proc.P_pid) != pid {
		return 0, fmt.Errorf("no process %d", pid)
	}
	tv := kp.Proc.P_starttime
	return tv.Sec*1_000_000 + int64(tv.Usec), nil
}

func Dir(int) (string, error) {
	return "", errors.ErrUnsupported
}
