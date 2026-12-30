package computerawake

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/computerawake"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
)

const Command = "computer-awake"

const answerWait = 15 * time.Second

type fed struct {
	program func() (*exec.Cmd, error)

	mu   sync.Mutex
	proc *fedProc
}

type fedLine struct {
	computerawake.Ask
	Linger bool `json:",omitempty"`
}

type fedProc struct {
	in      io.WriteCloser
	answers chan computerawake.Answer
	kill    func()
}

func newFed(program func() (*exec.Cmd, error)) *fed { return &fed{program: program} }

func ownProgram() (*exec.Cmd, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	return exec.Command(exe, Command), nil
}

func (f *fed) start() error {
	cmd, err := f.program()
	if err != nil {
		return err
	}
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	p := &fedProc{in: in, answers: make(chan computerawake.Answer, 1), kill: func() { _ = cmd.Process.Kill() }}
	crash.Go("computerawake holder", func() {
		defer close(p.answers)
		dec := json.NewDecoder(out)
		for {
			var a computerawake.Answer
			if dec.Decode(&a) != nil {
				break
			}
			p.answers <- a
		}
		_ = cmd.Wait()
	})
	f.proc = p
	return nil
}

func (f *fed) Hold(ctx context.Context, ask computerawake.Ask) computerawake.Answer {
	f.mu.Lock()
	defer f.mu.Unlock()
	line, err := json.Marshal(fedLine{Ask: ask})
	if err != nil {
		return refused(err)
	}
	for range 2 {
		if f.proc == nil {
			if err = f.start(); err != nil {
				return refused(err)
			}
		}
		var a computerawake.Answer
		if a, err = f.proc.say(ctx, line); err == nil {
			return a
		}
		f.stop()
	}
	return refused(err)
}

func refused(err error) computerawake.Answer {
	return computerawake.Answer{Idle: computerawake.Refused, Why: err.Error()}
}

func (p *fedProc) say(ctx context.Context, line []byte) (computerawake.Answer, error) {
	if _, err := p.in.Write(append(line, '\n')); err != nil {
		return computerawake.Answer{}, err
	}
	late := time.NewTimer(answerWait)
	defer late.Stop()
	select {
	case a, ok := <-p.answers:
		if !ok {
			return a, errors.New("the process that holds the computer awake ended")
		}
		return a, nil
	case <-late.C:
		return computerawake.Answer{}, errors.New("the process that holds the computer awake didn't answer")
	case <-ctx.Done():
		return computerawake.Answer{}, ctx.Err()
	}
}

func (f *fed) stop() {
	if f.proc == nil {
		return
	}
	_ = f.proc.in.Close()
	f.proc.kill()
	for range f.proc.answers {
	}
	f.proc = nil
}

func (f *fed) Release(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.stop()
	return nil
}

func (f *fed) HandOver(ctx context.Context) (lid bool, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.proc == nil {
		return false, nil
	}
	line, err := json.Marshal(fedLine{Linger: true})
	if err != nil {
		return false, err
	}
	if _, err := f.proc.say(ctx, line); err != nil {
		return false, err
	}
	_ = f.proc.in.Close()
	f.proc = nil
	return false, nil
}

func (f *fed) TakeLeft() (time.Time, error) { return time.Time{}, nil }

func (f *fed) LidElsewhere() bool { return false }

func (f *fed) LidOutlives() bool { return false }

func (f *fed) Power(ctx context.Context) core.ComputerPower { return readPower(ctx, os.DirFS("/")) }

func (f *fed) Hands() (time.Duration, bool) { return 0, false }

func (f *fed) Sleeps(ctx context.Context) <-chan computerawake.Slept {
	return sleeps(ctx, func() core.ComputerSleepReason { return core.ComputerSleepUnknown })
}

func Serve(in io.Reader, out io.Writer, getenv func(string) string, lease time.Duration) error {
	lines := make(chan fedLine)
	go func() {
		defer close(lines)
		sc := bufio.NewScanner(in)
		for sc.Scan() {
			var a fedLine
			if json.Unmarshal(sc.Bytes(), &a) == nil {
				lines <- a
			}
		}
	}()
	d := newDesktop(getenv)
	defer d.close()
	hungry := time.NewTimer(lease)
	defer hungry.Stop()
	enc := json.NewEncoder(out)
	for {
		select {
		case line, ok := <-lines:
			if !ok {
				return nil
			}
			if line.Linger {
				if err := enc.Encode(computerawake.Answer{}); err != nil {
					return err
				}
				time.Sleep(lease)
				return nil
			}
			if err := enc.Encode(d.hold(line.Ask)); err != nil {
				return err
			}
			hungry.Reset(lease)
		case <-hungry.C:
			return errors.New("bento fed nothing in time")
		}
	}
}
