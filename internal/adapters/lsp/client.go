package lsp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

type Handlers struct {
	Diagnostics      func(uri string, version *int, diags []Diagnostic)
	Progress         func(token, kind, title, message string, percentage *int)
	ShowMessage      func(typ int, message string)
	LogMessage       func(typ int, message string)
	RegisterWatchers func(globs []string)
	Notify           func(method string, params json.RawMessage)
	Ask              func(typ int, message string, actions []string, answer func(title string))
	Stderr           func(line string)
}

var ErrClosed = errClosed

const ShutdownGrace = 3 * time.Second

type Client struct {
	h   Handlers
	out *outbox
	cmd *exec.Cmd

	mu       sync.Mutex
	nextID   int
	pending  map[int]chan *message
	settings any
	folders  []WorkspaceFolder
	legend   SemanticTokensLegend

	readerDone chan struct{}
	done       chan struct{}
	doneOnce   sync.Once
	errMu      sync.Mutex
	err        error

	stopping atomic.Bool
	grace    time.Duration
	stderr   *ring
}

func Start(ctx context.Context, cmd *exec.Cmd, h Handlers) (*Client, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	inR, inW, err := os.Pipe()
	if err != nil {
		return nil, fmt.Errorf("lsp: stdin pipe: %w", err)
	}
	outR, outW, err := os.Pipe()
	if err != nil {
		inR.Close()
		inW.Close()
		return nil, fmt.Errorf("lsp: stdout pipe: %w", err)
	}
	cmd.Stdin, cmd.Stdout = inR, outW
	var stderr *ring
	var lines *LineWriter
	if cmd.Stderr == nil {
		stderr = &ring{}
		cmd.Stderr = stderr
		if h.Stderr != nil {
			lines = &LineWriter{Line: h.Stderr}
			cmd.Stderr = io.MultiWriter(stderr, lines)
		}
	}
	if err := cmd.Start(); err != nil {
		for _, f := range []*os.File{inR, inW, outR, outW} {
			f.Close()
		}
		return nil, fmt.Errorf("lsp: starting %s: %w", cmd.Path, err)
	}
	inR.Close()
	outW.Close()
	c := newClient(outR, inW, h, cmd)
	c.stderr = stderr
	crash.Go("lsp: waiting for "+cmd.Path, func() {
		err := cmd.Wait()
		if lines != nil {
			lines.Flush()
		}
		if c.stopping.Load() {
			err = nil
		}
		if err != nil {
			stopped := &Stopped{Program: filepath.Base(cmd.Path), Err: err}
			if stderr != nil {
				stopped.Output = stderr.String()
			}
			c.errMu.Lock()
			c.err = stopped
			c.errMu.Unlock()
		}
		c.finish(err)
	})
	crash.Go("lsp: watching the context of "+cmd.Path, func() {
		select {
		case <-ctx.Done():
			_ = cmd.Process.Kill()
		case <-c.done:
		}
	})
	return c, nil
}

func StartConn(ctx context.Context, conn io.ReadWriteCloser, h Handlers) *Client {
	c := newClient(conn, conn, h, nil)
	crash.Go("lsp: watching the context of a connection", func() {
		select {
		case <-ctx.Done():
			_ = conn.Close()
		case <-c.done:
		}
	})
	return c
}

func newClient(r io.Reader, w io.WriteCloser, h Handlers, cmd *exec.Cmd) *Client {
	c := &Client{
		h:          h,
		cmd:        cmd,
		out:        newOutbox(),
		pending:    map[int]chan *message{},
		readerDone: make(chan struct{}),
		done:       make(chan struct{}),
		grace:      ShutdownGrace,
	}
	crash.Go("lsp: writing to the server", func() {
		if err := c.out.run(w); err != nil && !c.stopping.Load() {
			c.setErr(fmt.Errorf("lsp: writing: %w", err))
		}
	})
	crash.Go("lsp: reading from the server", func() { c.read(r) })
	return c
}

const MaxStderr = 16 << 10

type ring struct {
	mu sync.Mutex
	b  []byte
}

func (r *ring) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.b = append(r.b, p...)
	if over := len(r.b) - MaxStderr; over > 0 {
		r.b = append(r.b[:0], r.b[over:]...)
	}
	return len(p), nil
}

func (r *ring) String() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return string(r.b)
}

const MaxStderrLine = 16 << 10

type LineWriter struct {
	Line func(string)
	buf  []byte
}

func (w *LineWriter) Flush() {
	if w != nil && len(w.buf) > 0 {
		w.Line(strings.TrimRight(string(w.buf), "\r"))
		w.buf = nil
	}
}

func (w *LineWriter) Write(p []byte) (int, error) {
	w.buf = append(w.buf, p...)
	for {
		i := bytes.IndexByte(w.buf, '\n')
		if i < 0 && len(w.buf) < MaxStderrLine {
			break
		}
		if i < 0 || i > MaxStderrLine {
			i = MaxStderrLine
		}
		w.Line(strings.TrimRight(string(w.buf[:i]), "\r"))
		if i < len(w.buf) && w.buf[i] == '\n' {
			i++
		}
		w.buf = append(w.buf[:0], w.buf[i:]...)
	}
	return len(p), nil
}

type Stopped struct {
	Program string
	Err     error
	Output  string
}

func (e *Stopped) Error() string {
	s := e.Program + " stopped"
	var exit interface{ ExitCode() int }
	if errors.As(e.Err, &exit) && exit.ExitCode() >= 0 {
		s += " (exit " + strconv.Itoa(exit.ExitCode()) + ")"
	} else if sig, ok := strings.CutPrefix(said.Of(e.Err), "it was stopped ("); ok {
		s += " (" + sig
	}
	if why := said.Why(e.Output); why != "" {
		return s + ". " + e.Program + " said: " + why
	}
	return s + " and said nothing."
}

func (e *Stopped) Unwrap() error { return e.Err }

func (c *Client) Stderr() string {
	if c.stderr == nil {
		return ""
	}
	return c.stderr.String()
}

func (c *Client) Done() <-chan struct{} { return c.done }

func (c *Client) Err() error {
	c.errMu.Lock()
	defer c.errMu.Unlock()
	return c.err
}

func (c *Client) setErr(err error) {
	c.errMu.Lock()
	if c.err == nil {
		c.err = err
	}
	c.errMu.Unlock()
}

func (c *Client) finish(err error) {
	if err != nil {
		c.setErr(err)
	}
	c.doneOnce.Do(func() { close(c.done) })
}

func (c *Client) read(r io.Reader) {
	br := bufio.NewReaderSize(r, 1<<20)
	defer func() {
		c.out.close()
		close(c.readerDone)
		if c.cmd == nil {
			c.finish(nil)
		}
	}()
	for {
		body, err := readMessage(br)
		if err != nil {
			if !errors.Is(err, io.EOF) && !c.stopping.Load() {
				c.setErr(fmt.Errorf("lsp: reading: %w", err))
			}
			return
		}
		var m message
		if err := json.Unmarshal(body, &m); err != nil {
			c.log(fmt.Sprintf("bento: unreadable message from the server: %v", err))
			continue
		}
		switch {
		case m.ID != nil && m.Method != "":
			c.answer(&m)
		case m.ID != nil:
			c.deliver(&m)
		case m.Method != "":
			c.notification(&m)
		}
	}
}

func (c *Client) log(s string) {
	if c.h.LogMessage != nil {
		c.h.LogMessage(3, s)
	}
}

func (c *Client) deliver(m *message) {
	id, err := strconv.Atoi(string(*m.ID))
	if err != nil {
		return
	}
	c.mu.Lock()
	ch := c.pending[id]
	delete(c.pending, id)
	c.mu.Unlock()
	if ch != nil {
		ch <- m
	}
}

func (c *Client) call(ctx context.Context, method string, params, result any) error {
	body, err := json.Marshal(params)
	if err != nil {
		return fmt.Errorf("lsp: encoding %s: %w", method, err)
	}
	c.mu.Lock()
	c.nextID++
	id := c.nextID
	ch := make(chan *message, 1)
	c.pending[id] = ch
	c.mu.Unlock()
	raw := json.RawMessage(strconv.Itoa(id))
	msg, _ := json.Marshal(message{JSONRPC: "2.0", ID: &raw, Method: method, Params: body})
	if err := c.out.put(frame(msg)); err != nil {
		c.forget(id)
		return fmt.Errorf("lsp: %s: %w", method, err)
	}
	select {
	case m := <-ch:
		return decodeResult(method, m, result)
	case <-ctx.Done():
		c.forget(id)
		c.Cancel(id)
		return ctx.Err()
	case <-c.readerDone:
		select {
		case m := <-ch:
			return decodeResult(method, m, result)
		default:
		}
		return fmt.Errorf("lsp: %s: %w", method, ErrClosed)
	}
}

func decodeResult(method string, m *message, result any) error {
	if m.Error != nil {
		return fmt.Errorf("lsp: %s: %w", method, m.Error)
	}
	if result == nil || len(m.Result) == 0 || string(m.Result) == "null" {
		return nil
	}
	if err := json.Unmarshal(m.Result, result); err != nil {
		return fmt.Errorf("lsp: decoding the %s result: %w", method, err)
	}
	return nil
}

func (c *Client) forget(id int) {
	c.mu.Lock()
	delete(c.pending, id)
	c.mu.Unlock()
}

func (c *Client) Cancel(id int) {
	_ = c.notify("$/cancelRequest", map[string]int{"id": id})
}

func (c *Client) notify(method string, params any) error {
	body, err := json.Marshal(params)
	if err != nil {
		return fmt.Errorf("lsp: encoding %s: %w", method, err)
	}
	msg, _ := json.Marshal(message{JSONRPC: "2.0", Method: method, Params: body})
	if err := c.out.put(frame(msg)); err != nil {
		return fmt.Errorf("lsp: %s: %w", method, err)
	}
	return nil
}

func (c *Client) reply(id json.RawMessage, result any) {
	body, err := json.Marshal(result)
	if err != nil {
		body = []byte("null")
	}
	msg, _ := json.Marshal(response{JSONRPC: "2.0", ID: id, Result: body})
	_ = c.out.put(frame(msg))
}

func (c *Client) replyError(id json.RawMessage, code int, text string) {
	msg, _ := json.Marshal(errorResponse{JSONRPC: "2.0", ID: id, Error: ResponseError{Code: code, Message: text}})
	_ = c.out.put(frame(msg))
}

func (c *Client) Shutdown(ctx context.Context) error {
	c.stopping.Store(true)
	reqCtx, cancel := context.WithTimeout(ctx, c.grace)
	callErr := c.call(reqCtx, "shutdown", nil, nil)
	cancel()
	_ = c.notify("exit", nil)
	c.out.close()
	timer := time.NewTimer(c.grace)
	defer timer.Stop()
	select {
	case <-c.done:
		return nil
	case <-timer.C:
	case <-ctx.Done():
	}
	if c.cmd == nil || c.cmd.Process == nil {
		return fmt.Errorf("lsp: the server did not stop: %w", errors.Join(callErr, ctx.Err()))
	}
	_ = c.cmd.Process.Kill()
	<-c.done
	return nil
}
