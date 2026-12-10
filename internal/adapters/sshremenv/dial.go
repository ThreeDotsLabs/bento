package sshremenv

import (
	"context"
	"errors"
	"io"
	"net"
	"os/exec"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/remenvserver"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

func (s *SSH) Dial(ctx context.Context, remEnv string, t remenv.Target, rev uint64) (net.Conn, error) {
	conn, err := s.dial(ctx, remEnv, t, rev, true)
	var refused *sessionRefusedError
	if errors.As(err, &refused) {
		return s.dial(ctx, remEnv, t, rev, false)
	}
	return conn, err
}

type sessionRefusedError struct{ words string }

func (e *sessionRefusedError) Error() string { return "sshd refused another session: " + e.words }

func (s *SSH) dial(ctx context.Context, remEnv string, t remenv.Target, rev uint64, shared bool) (net.Conn, error) {
	c, done, said, err := s.commandLogged(context.WithoutCancel(ctx), remEnv, t, shared, "~/"+remenv.ProgramPath(rev), "connect")
	if err != nil {
		return nil, err
	}
	in, err := c.StdinPipe()
	if err != nil {
		done()
		return nil, err
	}
	out, err := c.StdoutPipe()
	if err != nil {
		done()
		return nil, err
	}
	errb := &tailBuffer{max: 64 << 10}
	c.Stderr = errb
	c.WaitDelay = pipesWait
	if err := c.Start(); err != nil {
		done()
		return nil, err
	}
	conn := &sshConn{cmd: c, in: in, out: out, done: done, remEnv: remEnv}
	joined := make(chan error, 1)
	crash.Go("dial", func() { joined <- remenvserver.ReadConnected(out) })
	select {
	case err := <-joined:
		if err != nil {
			waited := conn.end()
			own := said()
			if shared && sessionRefused(own) {
				return nil, &sessionRefusedError{words: sshWhy(own, nil)}
			}
			if ce := s.classified(waited, own); ce != nil {
				var connErr *ConnectError
				var keyErr *ChangedKeyError
				if errors.As(ce, &connErr) || errors.As(ce, &keyErr) {
					return nil, ce
				}
			}
			return nil, remenvserver.EndedSaying(err, errb.String())
		}
		if s.Delay > 0 {
			conn.out = delayed(out, s.Delay)
		}
		return conn, nil
	case <-ctx.Done():
		_ = conn.Close()
		return nil, ctx.Err()
	}
}

type sshConn struct {
	cmd    *exec.Cmd
	in     io.WriteCloser
	out    io.ReadCloser
	done   func()
	remEnv string
	once   sync.Once
	waited error
}

func (c *sshConn) Read(p []byte) (int, error)  { return c.out.Read(p) }
func (c *sshConn) Write(p []byte) (int, error) { return c.in.Write(p) }

func (c *sshConn) Close() error {
	c.end()
	return nil
}

func (c *sshConn) end() error {
	c.once.Do(func() {
		_ = c.in.Close()
		exited := make(chan error, 1)
		crash.Go("dial", func() { exited <- c.cmd.Wait() })
		select {
		case c.waited = <-exited:
		case <-time.After(2 * time.Second):
			_ = c.cmd.Process.Kill()
			c.waited = <-exited
		}
		c.done()
	})
	return c.waited
}

func (c *sshConn) LocalAddr() net.Addr              { return sshAddr(c.remEnv) }
func (c *sshConn) RemoteAddr() net.Addr             { return sshAddr(c.remEnv) }
func (c *sshConn) SetDeadline(time.Time) error      { return nil }
func (c *sshConn) SetReadDeadline(time.Time) error  { return nil }
func (c *sshConn) SetWriteDeadline(time.Time) error { return nil }

type sshAddr string

func (a sshAddr) Network() string { return "ssh" }
func (a sshAddr) String() string  { return string(a) }

type tailBuffer struct {
	mu  sync.Mutex
	b   []byte
	max int
}

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.b = append(t.b, p...)
	if over := len(t.b) - t.max; over > 0 {
		t.b = append([]byte(nil), t.b[over:]...)
	}
	return len(p), nil
}

func (t *tailBuffer) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return string(t.b)
}

func delayed(r io.ReadCloser, d time.Duration) io.ReadCloser {
	dr := &delayReader{r: r, d: d, ch: make(chan delayChunk, 256)}
	crash.Go("dial", func() { dr.pump() })
	return dr
}

type delayChunk struct {
	data []byte
	at   time.Time
	err  error
}

type delayReader struct {
	r    io.ReadCloser
	d    time.Duration
	ch   chan delayChunk
	left []byte
	err  error
}

func (d *delayReader) pump() {
	for {
		buf := make([]byte, 32<<10)
		n, err := d.r.Read(buf)
		if n > 0 {
			d.ch <- delayChunk{data: buf[:n], at: time.Now()}
		}
		if err != nil {
			d.ch <- delayChunk{err: err, at: time.Now()}
			close(d.ch)
			return
		}
	}
}

func (d *delayReader) Read(p []byte) (int, error) {
	if len(d.left) == 0 {
		if d.err != nil {
			return 0, d.err
		}
		c, ok := <-d.ch
		if !ok {
			return 0, io.EOF
		}
		time.Sleep(time.Until(c.at.Add(d.d)))
		if c.err != nil {
			d.err = c.err
			return 0, c.err
		}
		d.left = c.data
	}
	n := copy(p, d.left)
	d.left = d.left[n:]
	return n, nil
}

func (d *delayReader) Close() error { return d.r.Close() }
