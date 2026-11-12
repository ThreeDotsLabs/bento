//go:build !(darwin && cgo)

package spawn

import (
	"bytes"
	"errors"
	"os/exec"
)

func (c Cmd) output(path string, env []string) ([]byte, []byte, error) {
	cmd := exec.Command(path, c.Args...)
	cmd.Dir = c.Dir
	cmd.Env = env
	cmd.WaitDelay = c.PipeWait
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if errors.Is(err, exec.ErrWaitDelay) {
		err = nil
	}
	return stdout.Bytes(), stderr.Bytes(), err
}
