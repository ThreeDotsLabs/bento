package term

import (
	"io"
	"sync"

	"github.com/ThreeDotsLabs/bento/internal/crash"
)

func StartPipe(emu Emulator, opts Options, prog Program) (*Session, error) {
	if opts.Cols <= 0 || opts.Rows <= 0 {
		opts.Cols, opts.Rows = 80, 24
	}
	emu.Resize(opts.Cols, opts.Rows)
	if len(opts.Preload) > 0 {
		_, _ = emu.Write(opts.Preload)
	}
	s := &Session{emu: emu, progDone: make(chan struct{}), done: make(chan struct{}), waited: make(chan struct{}), onOutput: opts.OnOutput, cols: opts.Cols, rows: opts.Rows, resized: opts.Resized, foreground: opts.Foreground, passwordPrompt: opts.PasswordPrompt}
	s.in.wake = make(chan struct{}, 1)
	p := &pipeTTY{s: s, cols: opts.Cols, rows: opts.Rows, waiting: opts.Waiting, deliver: opts.Deliver, closing: make(chan struct{})}
	p.cond = sync.NewCond(&p.mu)
	s.pipe = p
	crash.Go("running a terminal's program", func() {
		err := prog(p)
		s.mu.Lock()
		s.progErr = err
		s.mu.Unlock()
		p.close()
		close(s.done)
		close(s.progDone)
		s.wait()
		if opts.Ended != nil {
			opts.Ended()
		}
	})
	return s, nil
}

type Replayer interface {
	Replay(b []byte) (int, error)
	ReplaySize(cols, rows int)
	ReplayDone()
}

type pipeTTY struct {
	s       *Session
	waiting func(bool)
	deliver func(func())

	mu        sync.Mutex
	cond      *sync.Cond
	in        []byte
	closed    bool
	parked    bool
	cols      int
	rows      int
	closing   chan struct{}
	closeOnce sync.Once
}

func (p *pipeTTY) Closing() <-chan struct{} { return p.closing }

func (p *pipeTTY) askedToClose() { p.closeOnce.Do(func() { close(p.closing) }) }

func (p *pipeTTY) Read(b []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.in) == 0 && !p.closed {
		if p.waiting != nil {
			p.parked = true
			p.waiting(true)
		}
		for len(p.in) == 0 && !p.closed {
			p.cond.Wait()
		}
		p.unpark()
	}
	if len(p.in) == 0 {
		return 0, io.EOF
	}
	n := copy(b, p.in)
	p.in = p.in[n:]
	return n, nil
}

func (p *pipeTTY) Write(b []byte) (int, error) {
	p.mu.Lock()
	closed := p.closed
	p.mu.Unlock()
	if closed {
		return 0, io.ErrClosedPipe
	}
	p.s.consume(b)
	return len(b), nil
}

func (p *pipeTTY) Replay(b []byte) (int, error) {
	p.mu.Lock()
	closed := p.closed
	p.mu.Unlock()
	if closed {
		return 0, io.ErrClosedPipe
	}
	p.s.consumeOld(b, true)
	return len(b), nil
}

func (p *pipeTTY) ReplaySize(cols, rows int) {
	p.mu.Lock()
	closed := p.closed
	p.mu.Unlock()
	if closed {
		return
	}
	p.s.replaySize(cols, rows)
}

func (p *pipeTTY) ReplayDone() {
	p.mu.Lock()
	closed := p.closed
	p.mu.Unlock()
	if closed {
		return
	}
	p.s.replayDone()
}

func (p *pipeTTY) Size() (int, int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.cols, p.rows
}

func (p *pipeTTY) setSize(cols, rows int) {
	p.mu.Lock()
	p.cols, p.rows = cols, rows
	p.mu.Unlock()
}

func (p *pipeTTY) input(b []byte) error {
	p.mu.Lock()
	closed := p.closed
	p.mu.Unlock()
	if closed {
		return errEnded
	}
	b = append([]byte(nil), b...)
	give := func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.closed {
			return
		}
		p.in = append(p.in, b...)
		p.unpark()
		p.cond.Broadcast()
	}
	if p.deliver != nil {
		p.deliver(give)
		return nil
	}
	give()
	return nil
}

func (p *pipeTTY) unpark() {
	if p.parked {
		p.parked = false
		p.waiting(false)
	}
}

func (p *pipeTTY) close() {
	p.mu.Lock()
	p.closed = true
	p.unpark()
	p.cond.Broadcast()
	p.mu.Unlock()
}
