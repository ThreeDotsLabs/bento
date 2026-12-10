package remenvserver

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

const ConnectMagic = "\x1bBNTO-CONNECT 1 "

func Connect(home, program string, in io.Reader, out io.Writer) error {
	c, err := dialOrStart(home, program)
	if err != nil {
		fmt.Fprintf(out, "%serror %s\n", ConnectMagic, strings.ReplaceAll(err.Error(), "\n", " "))
		return err
	}
	defer c.Close()
	if _, err := io.WriteString(out, ConnectMagic+"ok\n"); err != nil {
		return err
	}
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		_, _ = io.Copy(c, in)
		if uc, ok := c.(*net.UnixConn); ok {
			_ = uc.CloseWrite()
		}
	}()
	_, err = io.Copy(out, c)
	return err
}

const startLock = "start.lock"

func dialOrStart(home, program string) (net.Conn, error) {
	sock := SocketPath(home)
	if c, err := net.DialTimeout("unix", sock, 2*time.Second); err == nil {
		return c, nil
	}
	if err := privateDir(StateDir(home)); err != nil {
		return nil, err
	}
	unlock, err := lockFile(filepath.Join(StateDir(home), startLock))
	if err != nil {
		return nil, err
	}
	defer unlock()
	if c, err := net.DialTimeout("unix", sock, 2*time.Second); err == nil {
		return c, nil
	}
	logPath := filepath.Join(StateDir(home), remenv.LogName)
	logged := logSize(logPath)
	ended, err := start(home, program)
	if err != nil {
		return nil, err
	}
	for range 100 {
		c, err := net.DialTimeout("unix", sock, time.Second)
		if err == nil {
			return c, nil
		}
		select {
		case <-ended:
			return nil, notStarted(logPath, logged)
		case <-time.After(100 * time.Millisecond):
		}
	}
	return nil, notStarted(logPath, logged)
}

func logSize(p string) int64 {
	if fi, err := os.Stat(p); err == nil {
		return fi.Size()
	}
	return 0
}

func notStarted(logPath string, from int64) error {
	f, err := os.Open(logPath)
	if err != nil {
		return errors.New("bento's server didn't answer.")
	}
	defer f.Close()
	if _, err := f.Seek(from, io.SeekStart); err != nil {
		return errors.New("bento's server didn't answer.")
	}
	b, _ := io.ReadAll(io.LimitReader(f, 4*remenv.MaxOutput))
	if len(bytes.TrimSpace(b)) == 0 {
		return errors.New("bento's server didn't answer.")
	}
	return remenv.FailedBy("bento's server didn't start.", "bento-server", string(b), nil)
}

func start(home, program string) (ended <-chan struct{}, _ error) {
	unit := filepath.Join(home, remenv.UnitDir, remenv.SocketUnit)
	if _, err := os.Stat(unit); err == nil {
		if out, err := exec.Command("systemctl", "--user", "start", remenv.SocketUnit).CombinedOutput(); err == nil {
			return nil, nil
		} else if len(out) > 0 {
			return nil, remenv.FailedBy("bento's server didn't start.", "systemctl", string(out), err)
		}
	}
	logf, err := os.OpenFile(filepath.Join(StateDir(home), remenv.LogName), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	defer logf.Close()
	null, err := os.Open(os.DevNull)
	if err != nil {
		return nil, err
	}
	defer null.Close()
	c := exec.Command(program, "serve")
	c.Dir = home
	c.Stdin, c.Stdout, c.Stderr = null, logf, logf
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := c.Start(); err != nil {
		return nil, err
	}
	done := make(chan struct{})
	go func() { _ = c.Wait(); close(done) }()
	return done, nil
}

func lockFile(p string) (func(), error) {
	f, err := os.OpenFile(p, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		_ = f.Close()
		return nil, err
	}
	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
	}, nil
}

func ReadConnected(r io.Reader) error {
	const limit = 64 << 10
	var seen []byte
	buf := make([]byte, 1)
	for len(seen) < limit {
		if _, err := io.ReadFull(r, buf); err != nil {
			return endedBefore(err, seen)
		}
		seen = append(seen, buf[0])
		if buf[0] != '\n' {
			continue
		}
		i := strings.Index(string(seen), ConnectMagic)
		if i < 0 {
			continue
		}
		line := strings.TrimSuffix(string(seen[i+len(ConnectMagic):]), "\n")
		if line == "ok" {
			return nil
		}
		return errors.New(strings.TrimPrefix(line, "error "))
	}
	return errors.New("bento's server didn't answer: 64 KiB came before it")
}

func endedBefore(err error, seen []byte) error {
	ended := "bento's server didn't answer: the connection ended"
	if !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		ended += " (" + err.Error() + ")"
	}
	if why := said.Why(string(seen)); why != "" {
		ended += ". The shell there said: " + remenv.Line(why, remenv.MaxDetail)
	}
	return &connectionEnded{words: ended, err: err}
}

func EndedSaying(err error, stderr string) error {
	var e *connectionEnded
	if !errors.As(err, &e) || strings.Contains(e.words, "said:") {
		return err
	}
	why := said.Why(stderr)
	if why == "" {
		return err
	}
	return &connectionEnded{words: e.words + ". The shell there said: " + remenv.Line(why, remenv.MaxDetail), err: e.err}
}

type connectionEnded struct {
	words string
	err   error
}

func (e *connectionEnded) Error() string { return e.words }
func (e *connectionEnded) Unwrap() error { return e.err }
