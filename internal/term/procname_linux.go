package term

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

func processName(pid int) (string, error) {
	buf, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/comm")
	if err != nil {
		return "", fmt.Errorf("reading name of pid %d: %w", pid, err)
	}
	return strings.TrimSpace(string(buf)), nil
}
