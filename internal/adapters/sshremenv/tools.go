package sshremenv

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
)

const maxToolConns = 16

const (
	toolsHeaderWait = 30 * time.Second
	toolsIdle       = 2 * time.Minute
)

func (l Link) AttachTools(ctx context.Context, name string, t remenv.Target, rev uint64, id string, serve http.Handler) error {
	return serveTools(ctx, func(ctx context.Context) (net.Conn, error) { return l.SSH.Dial(ctx, name, t, rev) }, id, serve)
}

func serveTools(ctx context.Context, dial func(context.Context) (net.Conn, error), id string, serve http.Handler) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	ln := &toolsListener{conns: make(chan net.Conn), done: ctx.Done(), closed: make(chan struct{})}
	srv := &http.Server{Handler: serve, ReadHeaderTimeout: toolsHeaderWait, IdleTimeout: toolsIdle, MaxHeaderBytes: 64 << 10}
	crash.Go("tools", func() { _ = srv.Serve(ln) })
	defer srv.Close()
	slots := make(chan struct{}, maxToolConns)
	for {
		select {
		case slots <- struct{}{}:
		case <-ctx.Done():
			return nil
		}
		c, err := takeTools(ctx, dial, id)
		if err != nil {
			<-slots
			if ctx.Err() != nil || errors.Is(err, errNoTools) {
				return nil
			}
			return err
		}
		c.release = func() { <-slots }
		select {
		case ln.conns <- c:
		case <-ctx.Done():
			_ = c.Close()
			return nil
		}
	}
}

const noToolsWords = "no such agent's tools"

var errNoTools = errors.New(noToolsWords)

func takeTools(ctx context.Context, dial func(context.Context) (net.Conn, error), id string) (*toolsConn, error) {
	c, err := dial(ctx)
	if err != nil {
		return nil, err
	}
	stop := context.AfterFunc(ctx, func() { _ = c.Close() })
	fail := func(err error) (*toolsConn, error) {
		stop()
		_ = c.Close()
		return nil, err
	}
	if _, err := c.Write([]byte(remenvapi.StreamMagic)); err != nil {
		return fail(err)
	}
	open := &remenvv1.ClientFrame{Kind: &remenvv1.ClientFrame_Open{Open: &remenvv1.OpenStream{Target: &remenvv1.OpenStream_Tools{Tools: &remenvv1.AttachTools{TerminalId: id}}}}}
	if err := remenvapi.WriteFrame(c, open); err != nil {
		return fail(err)
	}
	r := bufio.NewReader(c)
	var f remenvv1.ServerFrame
	if err := remenvapi.ReadFrame(r, &f); err != nil {
		return fail(err)
	}
	if e := f.GetError(); e != nil {
		if e.GetMessage() == noToolsWords {
			return fail(errNoTools)
		}
		return fail(errors.New(e.GetMessage()))
	}
	if f.GetOpened() == nil {
		return fail(errors.New("bento's server answered a tools stream with no Opened"))
	}
	return &toolsConn{Conn: c, r: r, stop: stop}, nil
}

type toolsConn struct {
	net.Conn
	r       *bufio.Reader
	stop    func() bool
	release func()
	once    sync.Once
	wmu     sync.Mutex
	left    []byte
}

func (c *toolsConn) Read(b []byte) (int, error) {
	for len(c.left) == 0 {
		var f remenvv1.ServerFrame
		if err := remenvapi.ReadFrame(c.r, &f); err != nil {
			return 0, err
		}
		if f.GetExited() != nil || f.GetError() != nil {
			return 0, io.EOF
		}
		c.left = f.GetOutput()
	}
	n := copy(b, c.left)
	c.left = c.left[n:]
	return n, nil
}

func (c *toolsConn) Write(b []byte) (int, error) {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	if err := remenvapi.WriteFrame(c.Conn, &remenvv1.ClientFrame{Kind: &remenvv1.ClientFrame_Input{Input: b}}); err != nil {
		return 0, err
	}
	return len(b), nil
}

func (c *toolsConn) Close() error {
	c.once.Do(func() {
		c.stop()
		if c.release != nil {
			c.release()
		}
	})
	c.wmu.Lock()
	_ = remenvapi.WriteFrame(c.Conn, &remenvv1.ClientFrame{Kind: &remenvv1.ClientFrame_Close{Close: &remenvv1.CloseStream{}}})
	c.wmu.Unlock()
	return c.Conn.Close()
}

type toolsListener struct {
	conns  chan net.Conn
	done   <-chan struct{}
	closed chan struct{}
	once   sync.Once
}

func (l *toolsListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.conns:
		return c, nil
	case <-l.done:
		return nil, net.ErrClosed
	case <-l.closed:
		return nil, net.ErrClosed
	}
}

func (l *toolsListener) Close() error {
	l.once.Do(func() { close(l.closed) })
	return nil
}
func (l *toolsListener) Addr() net.Addr { return toolsAddr{} }

type toolsAddr struct{}

func (toolsAddr) Network() string { return "bento-tools" }
func (toolsAddr) String() string  { return "bento-tools" }
