package term

import (
	"bytes"
	"encoding/binary"
	"fmt"

	"golang.org/x/sys/unix"
)

func processArgs(pid int) ([]string, error) {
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
