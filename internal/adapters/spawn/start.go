package spawn

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/noio"
)

type Started struct {
	Pid int

	proc     *os.Process
	name     string
	pipeWait time.Duration
	out      *os.File
	read     chan struct{}
	in       *os.File
	wrote    chan struct{}
}

func (c Cmd) Start(out io.Writer) (*Started, error) {
	path, err := c.startable()
	if err != nil {
		return nil, err
	}
	outR, outW, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	var inR, inW *os.File
	if c.Stdin != nil {
		if inR, inW, err = os.Pipe(); err != nil {
			outR.Close()
			outW.Close()
			return nil, err
		}
	}

	proc, err := c.startProcess(path, lastOfEach(c.Env), inR, outW, outW)
	outW.Close()
	if inR != nil {
		inR.Close()
	}
	if err != nil {
		outR.Close()
		if inW != nil {
			inW.Close()
		}
		return nil, err
	}

	s := &Started{Pid: proc.Pid, proc: proc, name: c.Path, pipeWait: c.PipeWait, out: outR, read: make(chan struct{}), in: inW, wrote: make(chan struct{})}
	crash.Go("spawn: read output", func() {
		defer close(s.read)
		io.Copy(out, outR)
	})
	if inW != nil {
		crash.Go("spawn: write input", func() {
			defer close(s.wrote)
			io.Copy(inW, c.Stdin)
			inW.Close()
		})
	} else {
		close(s.wrote)
	}
	return s, nil
}

func (c Cmd) StartWith(stdin, stdout, stderr *os.File) (*os.Process, error) {
	path, err := c.startable()
	if err != nil {
		return nil, err
	}
	return c.startProcess(path, lastOfEach(c.Env), stdin, stdout, stderr)
}

func (c Cmd) startable() (string, error) {
	if c.Runner != nil {
		return "", fmt.Errorf("start %s: it runs elsewhere, only Output reaches it", c.Path)
	}
	noio.Check("exec")
	path, err := lookPath(c.Path, c.Env)
	if err != nil {
		return "", err
	}
	return filepath.Abs(path)
}

func (s *Started) Signal(sig os.Signal) error { return s.proc.Signal(sig) }

func (s *Started) Wait() error {
	state, err := s.proc.Wait()
	if err != nil {
		return fmt.Errorf("wait for %s: %w", s.name, err)
	}
	var late <-chan time.Time
	if s.pipeWait > 0 {
		timer := time.NewTimer(s.pipeWait)
		defer timer.Stop()
		late = timer.C
	}
	select {
	case <-s.read:
	case <-late:
		s.out.Close()
		<-s.read
	}
	s.out.Close()
	if s.in != nil {
		s.in.Close()
	}
	<-s.wrote
	if !state.Success() {
		return &exec.ExitError{ProcessState: state}
	}
	return nil
}
