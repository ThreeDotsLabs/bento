package procargs

import (
	"bytes"
	"fmt"
	"os"
	"strconv"
	"strings"
)

func Of(pid int) ([]string, error) {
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

func Exec(pid int) (string, error) {
	p, err := os.Readlink("/proc/" + strconv.Itoa(pid) + "/exe")
	if err != nil {
		return "", fmt.Errorf("reading the program of pid %d: %w", pid, err)
	}
	return p, nil
}

func Stamp(pid int) (int64, error) {
	buf, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return 0, fmt.Errorf("reading the start of pid %d: %w", pid, err)
	}
	i := bytes.LastIndexByte(buf, ')')
	if i < 0 {
		return 0, fmt.Errorf("the start of pid %d: no name in its stat", pid)
	}
	fields := strings.Fields(string(buf[i+1:]))
	if len(fields) < 20 {
		return 0, fmt.Errorf("the start of pid %d: short stat", pid)
	}
	return strconv.ParseInt(fields[19], 10, 64)
}

func Dir(pid int) (string, error) {
	p, err := os.Readlink("/proc/" + strconv.Itoa(pid) + "/cwd")
	if err != nil {
		return "", fmt.Errorf("reading the folder of pid %d: %w", pid, err)
	}
	return p, nil
}
