//go:build !(darwin && cgo)

package spawn

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
)

func (c Cmd) output(ctx context.Context, path string, env []string) ([]byte, []byte, error) {
	cmd := exec.CommandContext(ctx, path, c.Args...)
	cmd.Dir = c.Dir
	cmd.Env = env
	cmd.Stdin = c.Stdin
	cmd.WaitDelay = c.PipeWait
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if errors.Is(err, exec.ErrWaitDelay) {
		err = nil
	}
	return stdout.Bytes(), stderr.Bytes(), err
}
