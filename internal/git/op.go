package git

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/spawn"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/git/internal/opqueue"
)

type op[R any] = opqueue.Op[Event, R]

func newOp[R any]() *op[R] { return opqueue.New[Event, R]() }

type running struct {
	proc   process
	pid    int
	group  bool
	lines  *lineWriter
	traceR *os.File
	traced chan struct{}
}

type process interface {
	Wait() error
	Signal(os.Signal) error
}

type forked struct{ *exec.Cmd }

func (f forked) Signal(sig os.Signal) error { return f.Process.Signal(sig) }

func start(ctx context.Context, cmd *exec.Cmd, line func(string), event func(traceEvent)) (*running, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	r := &running{lines: &lineWriter{onLine: line}, traced: make(chan struct{})}
	cmd.Stdout, cmd.Stderr = r.lines, r.lines
	var traceW *os.File
	if event != nil {
		var err error
		if r.traceR, traceW, err = os.Pipe(); err == nil {
			cmd.ExtraFiles = []*os.File{traceW}
			cmd.Env = append(cmd.Env, "GIT_TRACE2_EVENT=3")
		} else {
			r.traceR = nil
		}
	}
	if err := cmd.Start(); err != nil {
		if r.traceR != nil {
			r.traceR.Close()
			traceW.Close()
		}
		return nil, err
	}
	r.proc, r.pid, r.group = forked{cmd}, cmd.Process.Pid, true
	if r.traceR != nil {
		traceW.Close()
		crash.Go("git: trace", func() {
			defer close(r.traced)
			readTrace(r.traceR, event)
		})
	} else {
		close(r.traced)
	}
	return r, nil
}

func startSpawned(ctx context.Context, c spawn.Cmd, line func(string)) (*running, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	r := &running{lines: &lineWriter{onLine: line}, traced: make(chan struct{})}
	close(r.traced)
	started, err := c.Start(r.lines)
	if err != nil {
		return nil, err
	}
	r.proc, r.pid = started, started.Pid
	return r, nil
}

func (r *running) wait(ctx context.Context) error {
	done := make(chan struct{})
	crash.Go("git: stop", func() {
		select {
		case <-ctx.Done():
			r.signal(syscall.SIGTERM)
			select {
			case <-done:
			case <-time.After(stopWait):
				r.signal(syscall.SIGKILL)
			}
		case <-done:
		}
	})
	err := r.proc.Wait()
	if ctx.Err() != nil && r.group {
		r.waitGroup()
	}
	close(done)
	if errors.Is(err, exec.ErrWaitDelay) {
		err = nil
	}
	if r.traceR != nil {
		if r.traceR.SetReadDeadline(time.Now().Add(traceDrain)) != nil {
			r.traceR.Close()
		}
		<-r.traced
		r.traceR.Close()
	}
	return err
}

func (r *running) signal(sig syscall.Signal) {
	if r.group && syscall.Kill(-r.pid, sig) == nil {
		return
	}
	_ = r.proc.Signal(sig)
}

func (r *running) waitGroup() {
	pid := r.pid
	gone := func(d time.Duration) bool {
		for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
			if syscall.Kill(-pid, 0) != nil {
				return true
			}
		}
		return false
	}
	if !gone(stopWait) {
		_ = syscall.Kill(-pid, syscall.SIGKILL)
		gone(stopWait)
	}
}

const stopWait = 3 * time.Second

const traceDrain = 200 * time.Millisecond

type traceEvent struct {
	Event    string   `json:"event"`
	SID      string   `json:"sid"`
	Time     string   `json:"time"`
	Label    string   `json:"label"`
	Class    string   `json:"child_class"`
	HookName string   `json:"hook_name"`
	ChildID  int      `json:"child_id"`
	Code     int      `json:"code"`
	Argv     []string `json:"argv"`
}

func (e traceEvent) at() time.Time {
	if t, err := time.Parse(time.RFC3339Nano, e.Time); err == nil {
		return t.Local()
	}
	return time.Now()
}

func readTrace(trace io.Reader, event func(traceEvent)) {
	sc := bufio.NewScanner(trace)
	sc.Buffer(make([]byte, 0, 64<<10), 1<<20)
	for sc.Scan() {
		var e traceEvent
		if json.Unmarshal(sc.Bytes(), &e) == nil {
			event(e)
		}
	}
}

type hookTrace struct {
	hooks []string
	emit  func(Event)

	mu      sync.Mutex
	top     string
	running map[int]string
	bad     string
	code    int
}

func (h *hookTrace) event(e traceEvent) {
	h.mu.Lock()
	if h.top == "" {
		h.top = e.SID
	}
	own := e.SID == h.top
	h.mu.Unlock()
	if !own {
		return
	}
	switch e.Event {
	case "child_start":
		if e.Class != "hook" || !slices.Contains(h.hooks, e.HookName) {
			return
		}
		h.mu.Lock()
		if h.running == nil {
			h.running = map[int]string{}
		}
		h.running[e.ChildID] = e.HookName
		h.mu.Unlock()
		h.emit(HookStarted{Hook: e.HookName, At: e.at()})
	case "child_exit":
		h.mu.Lock()
		name, ok := h.running[e.ChildID]
		delete(h.running, e.ChildID)
		if ok && e.Code != 0 && h.bad == "" {
			h.bad, h.code = name, e.Code
		}
		h.mu.Unlock()
		if ok {
			h.emit(HookEnded{Hook: name, Code: e.Code, At: e.at()})
		}
	}
}

func (h *hookTrace) failed() (string, int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.bad, h.code
}

type lineWriter struct {
	mu     sync.Mutex
	part   []byte
	out    strings.Builder
	onLine func(string)
}

func (w *lineWriter) Write(b []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.part = append(w.part, b...)
	for {
		i := slices.IndexFunc(w.part, func(c byte) bool { return c == '\n' || c == '\r' })
		if i < 0 {
			return len(b), nil
		}
		w.line(string(w.part[:i]))
		w.part = w.part[i+1:]
	}
}

func (w *lineWriter) line(s string) {
	s = strings.TrimRight(s, " ")
	if s == "" {
		return
	}
	w.out.WriteString(s)
	w.out.WriteByte('\n')
	if w.onLine != nil {
		w.onLine(s)
	}
}

func (w *lineWriter) output() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.part) > 0 {
		w.line(string(w.part))
		w.part = nil
	}
	return w.out.String()
}
