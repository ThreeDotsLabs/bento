package attempt

import (
	"fmt"
	"os"
)

func environOf(pid int) ([]byte, error) {
	return os.ReadFile(fmt.Sprintf("/proc/%d/environ", pid))
}
