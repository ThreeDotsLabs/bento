//go:build !(darwin && cgo)

package spawn

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
)

func (c Cmd) startProcess(path string, env []string, stdin, stdout, stderr *os.File) (*os.Process, error) {
	if stdin == nil {
		null, err := os.Open(os.DevNull)
		if err != nil {
			return nil, err
		}
		defer null.Close()
		stdin = null
	}
	if env == nil {
		env = []string{}
	}
	return os.StartProcess(path, append([]string{c.Path}, c.Args...), &os.ProcAttr{Dir: c.Dir, Env: env, Files: []*os.File{stdin, stdout, stderr}})
}

func (c Cmd) output(ctx context.Context, path string, env []string) ([]byte, []byte, error) {
	cmd := exec.CommandContext(ctx, path, c.Args...)
	cmd.Dir = c.Dir
	cmd.Env = env
	cmd.Stdin = c.Stdin
	cmd.WaitDelay = c.PipeWait
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Start()
	if err == nil {
		if c.Low {
			lower(cmd.Process.Pid)
		}
		err = cmd.Wait()
	}
	if err != nil && ctx.Err() != nil {
		return stdout.Bytes(), stderr.Bytes(), ctx.Err()
	}
	if errors.Is(err, exec.ErrWaitDelay) {
		err = nil
	}
	return stdout.Bytes(), stderr.Bytes(), err
}
