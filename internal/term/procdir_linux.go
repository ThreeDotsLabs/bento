package term

import (
	"fmt"
	"os"
	"strconv"
)

func processDir(pid int) (string, error) {
	dir, err := os.Readlink("/proc/" + strconv.Itoa(pid) + "/cwd")
	if err != nil {
		return "", fmt.Errorf("reading working directory of pid %d: %w", pid, err)
	}
	return dir, nil
}
