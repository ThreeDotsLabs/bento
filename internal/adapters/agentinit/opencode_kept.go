package agentinit

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
)

type KeptServer struct {
	Server      *exec.Cmd
	Screen      string
	ScreenArgv  []string
	ScreenEnv   []string
	Dir, Socket string
	Wait        time.Duration
	Run         func(path string, argv, env []string) error
	Said        io.Writer
}

func (k KeptServer) Start() error {
	if err := os.MkdirAll(k.Dir, 0o700); err != nil {
		return err
	}
	if err := os.Chmod(k.Dir, 0o700); err != nil {
		return fmt.Errorf("OpenCode's control folder: %w", err)
	}
	sock := filepath.Join(k.Dir, k.Socket)
	if err := os.Remove(sock); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	srv := k.Server
	stderr := &tail{max: maxStderr}
	srv.Stderr = stderr
	srv.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	stdin, err := srv.StdinPipe()
	if err != nil {
		return err
	}
	out, err := srv.StdoutPipe()
	if err != nil {
		return err
	}
	if err := srv.Start(); err != nil {
		return fmt.Errorf("OpenCode's server didn't start: %w", err)
	}
	stop := func() {
		_ = stdin.Close()
		_ = syscall.Kill(-srv.Process.Pid, syscall.SIGTERM)
	}
	ended := make(chan struct{})
	wait := k.Wait
	if wait <= 0 {
		wait = time.Minute
	}
	base, err := address(out, wait, ended)
	if err != nil {
		stop()
		exit := srv.Wait()
		return ServeFailed{Sentence: err.Error(), Stderr: stderr.String(), Exit: exit, Ended: errors.Is(err, errEnded)}
	}
	gone := make(chan error, 1)
	go func() { gone <- srv.Wait() }()
	ln, err := net.Listen("unix", sock)
	if err != nil {
		stop()
		return fmt.Errorf("OpenCode's control socket: %w", err)
	}
	defer func() {
		_ = ln.Close()
		_ = os.Remove(sock)
	}()
	sessions := make(chan string, 1)
	go ServeControl(ln, base.Host, sessions)
	var id string
	select {
	case id = <-sessions:
	case exit := <-gone:
		_ = ln.Close()
		return ServeFailed{Sentence: "OpenCode's server ended before bento opened its conversation", Stderr: stderr.String(), Exit: exit, Ended: true}
	}
	run := k.Run
	if run == nil {
		run = RunChild
	}
	argv := append([]string(nil), k.ScreenArgv...)
	if len(argv) == 0 {
		argv = []string{"opencode"}
	}
	err = run(k.Screen, append(argv, "--server", base.String(), "--session", id), k.ScreenEnv)
	stop()
	return err
}
