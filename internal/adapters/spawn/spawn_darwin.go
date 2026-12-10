//go:build darwin && cgo

package spawn

//#include <fcntl.h>
//#include <signal.h>
//#include <spawn.h>
//#include <stdlib.h>
//static int bento_spawn(pid_t *pid, const char *path, char **argv, char **envp, const char *dir, int in, int out, int err) {
//	posix_spawn_file_actions_t actions;
//	posix_spawnattr_t attr;
//	int rc = posix_spawn_file_actions_init(&actions);
//	if (rc != 0) {
//		return rc;
//	}
//	rc = posix_spawnattr_init(&attr);
//	if (rc != 0) {
//		posix_spawn_file_actions_destroy(&actions);
//		return rc;
//	}
//	sigset_t none, all;
//	sigemptyset(&none);
//	sigfillset(&all);
//	rc = posix_spawnattr_setsigmask(&attr, &none);
//	if (rc == 0) rc = posix_spawnattr_setsigdefault(&attr, &all);
//	if (rc == 0) rc = posix_spawnattr_setflags(&attr, POSIX_SPAWN_SETSIGMASK | POSIX_SPAWN_SETSIGDEF | POSIX_SPAWN_CLOEXEC_DEFAULT);
//	if (rc == 0 && in < 0) rc = posix_spawn_file_actions_addopen(&actions, 0, "/dev/null", O_RDONLY, 0);
//	if (rc == 0 && in >= 0) rc = posix_spawn_file_actions_adddup2(&actions, in, 0);
//	if (rc == 0) rc = posix_spawn_file_actions_adddup2(&actions, out, 1);
//	if (rc == 0) rc = posix_spawn_file_actions_adddup2(&actions, err, 2);
//#pragma clang diagnostic push
//#pragma clang diagnostic ignored "-Wdeprecated-declarations"
//	if (rc == 0 && dir != NULL) rc = posix_spawn_file_actions_addchdir_np(&actions, dir);
//#pragma clang diagnostic pop
//	if (rc == 0) rc = posix_spawn(pid, path, &actions, &attr, argv, envp);
//	posix_spawnattr_destroy(&attr);
//	posix_spawn_file_actions_destroy(&actions);
//	return rc;
//}
import "C"

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
	"unsafe"

	"github.com/ThreeDotsLabs/bento/internal/crash"
)

func (c Cmd) output(ctx context.Context, path string, env []string) ([]byte, []byte, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, nil, err
	}
	outR, outW, err := os.Pipe()
	if err != nil {
		return nil, nil, err
	}
	defer outR.Close()
	errR, errW, err := os.Pipe()
	if err != nil {
		outW.Close()
		return nil, nil, err
	}
	defer errR.Close()
	var inR, inW *os.File
	if c.Stdin != nil {
		if inR, inW, err = os.Pipe(); err != nil {
			outW.Close()
			errW.Close()
			return nil, nil, err
		}
		defer inW.Close()
	}

	pid, err := c.start(path, env, inR, outW, errW)
	outW.Close()
	errW.Close()
	if inR != nil {
		inR.Close()
	}
	if err != nil {
		return nil, nil, err
	}
	if c.Low {
		lower(pid)
	}

	wrote := make(chan struct{})
	if inW != nil {
		crash.Go("spawn: write input", func() {
			defer close(wrote)
			io.Copy(inW, c.Stdin)
			inW.Close()
		})
	} else {
		close(wrote)
	}

	var stdout, stderr bytes.Buffer
	read := make(chan struct{}, 2)
	for _, p := range []struct {
		from *os.File
		to   *bytes.Buffer
	}{{outR, &stdout}, {errR, &stderr}} {
		crash.Go("spawn: read output", func() {
			defer func() { read <- struct{}{} }()
			io.Copy(p.to, p.from)
		})
	}

	proc, err := os.FindProcess(pid)
	if err != nil {
		return nil, nil, err
	}
	stop := context.AfterFunc(ctx, func() { proc.Kill() })
	state, err := proc.Wait()
	stop()
	if err != nil {
		return nil, nil, fmt.Errorf("wait for %s: %w", c.Path, err)
	}

	var late <-chan time.Time
	if c.PipeWait > 0 {
		timer := time.NewTimer(c.PipeWait)
		defer timer.Stop()
		late = timer.C
	}
	for range 2 {
		select {
		case <-read:
		case <-late:
			outR.Close()
			errR.Close()
			late = nil
			<-read
		}
	}
	if inW != nil {
		inW.Close()
	}
	<-wrote
	if !state.Success() {
		if err := ctx.Err(); err != nil {
			return stdout.Bytes(), stderr.Bytes(), err
		}
		return stdout.Bytes(), stderr.Bytes(), &exec.ExitError{ProcessState: state, Stderr: stderr.Bytes()}
	}
	return stdout.Bytes(), stderr.Bytes(), nil
}

func (c Cmd) startProcess(path string, env []string, stdin, stdout, stderr *os.File) (*os.Process, error) {
	pid, err := c.start(path, env, stdin, stdout, stderr)
	if err != nil {
		return nil, err
	}
	return os.FindProcess(pid)
}

func (c Cmd) start(path string, env []string, stdin, stdout, stderr *os.File) (int, error) {
	cPath := C.CString(path)
	defer C.free(unsafe.Pointer(cPath))
	argv := cStrings(append([]string{c.Path}, c.Args...))
	defer freeStrings(argv)
	envp := cStrings(env)
	defer freeStrings(envp)
	var cDir *C.char
	if c.Dir != "" {
		cDir = C.CString(c.Dir)
		defer C.free(unsafe.Pointer(cDir))
	}
	in := C.int(-1)
	if stdin != nil {
		in = C.int(stdin.Fd())
	}
	var pid C.pid_t
	rc := C.bento_spawn(&pid, cPath, &argv[0], &envp[0], cDir, in, C.int(stdout.Fd()), C.int(stderr.Fd()))
	if rc != 0 {
		if c.Dir != "" {
			if _, err := os.Stat(c.Dir); err != nil {
				return 0, &os.PathError{Op: "chdir", Path: c.Dir, Err: errors.Unwrap(err)}
			}
		}
		return 0, &os.PathError{Op: "posix_spawn", Path: path, Err: syscall.Errno(rc)}
	}
	return int(pid), nil
}

func cStrings(s []string) []*C.char {
	out := make([]*C.char, len(s)+1)
	for i, v := range s {
		out[i] = C.CString(v)
	}
	return out
}

func freeStrings(s []*C.char) {
	for _, p := range s {
		if p != nil {
			C.free(unsafe.Pointer(p))
		}
	}
}
