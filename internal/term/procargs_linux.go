package term

import (
	"bytes"
	"fmt"
	"os"
	"strconv"
)

func processArgs(pid int) ([]string, error) {
	buf, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/cmdline")
	if err != nil {
		return nil, fmt.Errorf("reading args of pid %d: %w", pid, err)
	}
	var argv []string
	for _, arg := range bytes.Split(bytes.TrimRight(buf, "\x00"), []byte{0}) {
		argv = append(argv, string(arg))
	}
	return argv, nil
}
