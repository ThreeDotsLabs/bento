package remenvserver

import (
	"bufio"
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/creack/pty"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
	"github.com/ThreeDotsLabs/bento/internal/shellinteg"
)

const ringSize = 512 << 10

const readChunk = 64 << 10

type termSize struct {
	pos        uint64
	cols, rows uint32
}

type terminal struct {
	sizeMu          sync.Mutex
	size            [2]uint32
	id              string
	proc            *os.Process
	reaped          atomic.Bool
	reapedElsewhere bool
	exitsDir        string
	exitsTo         atomic.Pointer[string]
	pty             *os.File
	tty             *os.File
	pause           *pumpPause
	mu              sync.Mutex
	ring            []byte
	total           uint64
	gone            *termModes
	startSize       [2]uint32
	sizes           []termSize
	unseen          bool
	modes           *termModes
	subs            map[chan struct{}]struct{}
	done            chan struct{}
	code            int
	removeContainer func() bool
	removeLimit     time.Duration
	stillRuns       bool
	retryEvery      time.Duration
	retryMax        time.Duration
	removing        sync.Mutex
	finished        bool
	typing          sync.Mutex
	typed           typedItems
	keysOut         atomic.Int64
	appKept         []byte
	ended           func(code int)
	beforeDone      []func(code int)
}

func (t *terminal) onFinish(f func(code int)) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.finished {
		return false
	}
	t.beforeDone = append(t.beforeDone, f)
	return true
}

func (s *Server) sayEnd(t *terminal, since string) {
	began := time.Now()
	t.ended = func(code int) {
		s.logf("terminal %s ended: exit %d, %s after %s", t.id, code, time.Since(began).Round(100*time.Millisecond), since)
	}
}

type terminals struct {
	mu      sync.Mutex
	m       map[string]*terminal
	closing map[string]*terminal
	ended   map[string]int
}

func (s *Server) rememberEnd(t *terminal) {
	ts := s.terms()
	t.onFinish(func(code int) {
		ts.mu.Lock()
		defer ts.mu.Unlock()
		if ts.ended == nil {
			ts.ended = map[string]int{}
		}
		ts.ended[t.id] = code
	})
}

func (s *Server) endedTerminal(id string) (int, bool) {
	ts := s.terms()
	ts.mu.Lock()
	defer ts.mu.Unlock()
	code, ok := ts.ended[id]
	return code, ok
}

func (s *Server) terms() *terminals {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.terminals == nil {
		s.terminals = &terminals{m: map[string]*terminal{}}
	}
	return s.terminals
}

func (s *Server) startTerminal(cwd string, argv, env []string, cols, rows uint16) (*terminal, error) {
	return s.startTerminalWith(cwd, argv, env, false, cols, rows)
}

func (s *Server) startTerminalWith(cwd string, argv, env []string, exact bool, cols, rows uint16) (*terminal, error) {
	dir := s.Home
	if cwd != "" {
		d, err := s.expandDir(cwd)
		if err != nil {
			return nil, err
		}
		dir = d
	}
	var cmd *exec.Cmd
	if len(argv) == 0 {
		shell := loginShell()
		cmd = exec.Command(shell)
		cmd.Args = []string{"-" + filepath.Base(shell)}
	} else {
		cmd = exec.Command(argv[0], argv[1:]...)
	}
	cmd.Dir = dir
	cmd.Env = append(append(os.Environ(), "TERM=xterm-256color", "HOME="+s.Home), env...)
	if exact {
		cmd.Env = slices.Clone(env)
	}
	if err := startable(cmd); err != nil {
		return nil, err
	}
	f, tty, err := startInPty(cmd, &pty.Winsize{Cols: max(cols, 1), Rows: max(rows, 1)})
	if errors.Is(err, syscall.E2BIG) {
		return nil, tooBigToStart(cmd.Args, cmd.Env)
	}
	if err != nil {
		return nil, err
	}
	if f, err = pollable(f); err != nil {
		_ = cmd.Process.Kill()
		_ = tty.Close()
		return nil, err
	}
	sz := [2]uint32{uint32(max(cols, 1)), uint32(max(rows, 1))}
	t := newTerminal(newTermID())
	t.size, t.startSize = sz, sz
	t.proc, t.pty, t.tty = cmd.Process, f, tty
	s.sayEnd(t, "its start")
	s.rememberEnd(t)
	go t.pump(s)
	ts := s.terms()
	ts.mu.Lock()
	ts.m[t.id] = t
	ts.mu.Unlock()
	return t, nil
}

func newTerminal(id string) *terminal {
	return &terminal{id: id, unseen: true, subs: map[chan struct{}]struct{}{}, done: make(chan struct{}), gone: newTermModes(), modes: newTermModes()}
}

func (t *terminal) pump(s *Server) {
	defer s.recovered("terminal "+t.id+"'s end", nil)
	ended := make(chan int, 1)
	if t.tty != nil {
		go func() {
			ended <- t.wait()
			_ = t.pty.SetReadDeadline(time.Now())
		}()
	}
	code, waited, handed := t.read(s, ended)
	if handed {
		return
	}
	if !waited {
		if t.tty != nil {
			code = <-ended
		} else {
			code = t.wait()
		}
	}
	t.mu.Lock()
	remove := t.removeContainer
	t.mu.Unlock()
	gone := remove == nil || remove()
	t.mu.Lock()
	t.code = code
	t.stillRuns = !gone
	every, most := t.retryEvery, t.retryMax
	t.mu.Unlock()
	if !gone {
		_ = t.pty.Close()
		go t.removeUntilGone(s, every, most)
		return
	}
	t.finish()
}

func (t *terminal) read(s *Server, ended chan int) (code int, waited, handed bool) {
	defer s.recovered("terminal "+t.id+"'s reading", func() {
		if t.proc != nil {
			_ = t.proc.Kill()
		}
		_ = t.pty.Close()
		handed = false
	})
	code = -1
	buf := make([]byte, coalesceMax)
	for {
		n, err := t.pty.Read(buf)
		if err == nil && n >= fullRead {
			n += t.readMore(buf[n:])
		}
		if n > 0 {
			t.feed(buf[:n])
			t.answered(s, time.Now())
		}
		if err != nil && errors.Is(err, os.ErrDeadlineExceeded) {
			t.mu.Lock()
			p := t.pause
			t.mu.Unlock()
			if p != nil {
				close(p.held)
				if !<-p.goOn {
					return code, waited, true
				}
				_ = t.pty.SetReadDeadline(time.Time{})
			}
			if !waited && t.tty != nil {
				select {
				case code = <-ended:
					waited = true
					t.drain(buf)
					_ = t.tty.Close()
					_ = t.pty.SetReadDeadline(time.Time{})
				default:
				}
			}
			continue
		}
		if err != nil {
			break
		}
	}
	return code, waited, false
}

func (t *terminal) finish() {
	t.mu.Lock()
	if t.finished {
		t.mu.Unlock()
		return
	}
	t.finished = true
	hooks, code := t.beforeDone, t.code
	t.beforeDone = nil
	t.mu.Unlock()
	for _, f := range hooks {
		f(code)
	}
	t.mu.Lock()
	t.stillRuns = false
	close(t.done)
	t.mu.Unlock()
	_ = t.pty.Close()
	if t.ended != nil {
		t.ended(code)
	}
}

func (t *terminal) removalPending() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.stillRuns && !t.finished
}

func (t *terminal) removeAgain() bool {
	t.removing.Lock()
	defer t.removing.Unlock()
	if !t.removalPending() {
		return t.over()
	}
	t.mu.Lock()
	remove := t.removeContainer
	t.mu.Unlock()
	if remove == nil || !remove() {
		return false
	}
	t.finish()
	return true
}

const (
	containerRetryIn  = 30 * time.Second
	containerRetryMax = time.Minute
)

func (t *terminal) removeUntilGone(s *Server, every, most time.Duration) {
	defer s.recovered("terminal "+t.id+"'s removal", nil)
	if every <= 0 {
		every = containerRetryIn
	}
	if most <= 0 {
		most = containerRetryMax
	}
	for d := every; ; d = min(2*d, most) {
		select {
		case <-t.done:
			return
		case <-time.After(d):
		}
		if t.removeAgain() {
			return
		}
	}
}

func (t *terminal) wait() int {
	if t.reapedElsewhere {
		code := t.waitElsewhere()
		t.reaped.Store(true)
		return code
	}
	st, err := t.proc.Wait()
	t.reaped.Store(true)
	code := -1
	if err == nil {
		code = st.ExitCode()
	}
	if dir := t.exitsTo.Load(); dir != nil {
		_ = writeExit(*dir, t.id, code)
	}
	return code
}

func (t *terminal) leaderGone() bool { return t.reaped.Load() }

func (t *terminal) drain(buf []byte) {
	rc, err := t.pty.SyscallConn()
	if err != nil {
		return
	}
	for {
		n := 0
		if rc.Read(func(fd uintptr) bool {
			n, _ = unix.Read(int(fd), buf)
			return true
		}) != nil || n <= 0 {
			return
		}
		t.feed(buf[:n])
	}
}

type pumpPause struct {
	held chan struct{}
	goOn chan bool
}

func (t *terminal) hold() (*pumpPause, bool) {
	p := &pumpPause{held: make(chan struct{}), goOn: make(chan bool, 1)}
	t.mu.Lock()
	t.pause = p
	t.wakeAll()
	t.mu.Unlock()
	if err := t.pty.SetReadDeadline(time.Now()); err != nil {
		t.release(p, true)
		return nil, false
	}
	select {
	case <-p.held:
		return p, true
	case <-t.done:
		t.release(p, true)
		return nil, false
	case <-time.After(5 * time.Second):
		t.release(p, true)
		return nil, false
	}
}

func (t *terminal) release(p *pumpPause, goOn bool) {
	t.mu.Lock()
	t.pause = nil
	t.mu.Unlock()
	p.goOn <- goOn
}

func (t *terminal) feed(p []byte) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.ring == nil {
		t.ring = make([]byte, ringSize)
	}
	t.letGo(p)
	t.modes.scan(p)
	t.total += uint64(len(p))
	if len(p) > ringSize {
		p = p[len(p)-ringSize:]
	}
	at := int((t.total - uint64(len(p))) % ringSize)
	k := copy(t.ring[at:], p)
	copy(t.ring, p[k:])
	t.wakeAll()
}

func (t *terminal) wakeAll() {
	for c := range t.subs {
		select {
		case c <- struct{}{}:
		default:
		}
	}
}

func (t *terminal) letGo(p []byte) {
	end := t.total + uint64(len(p))
	if end <= ringSize {
		return
	}
	newStart := end - ringSize
	for pos := t.ringStart(); pos < min(newStart, t.total); {
		from := int(pos % ringSize)
		n := min(int(min(newStart, t.total)-pos), ringSize-from)
		t.gone.scan(t.ring[from : from+n])
		pos += uint64(n)
	}
	if newStart > t.total {
		t.gone.scan(p[:newStart-t.total])
	}
	for len(t.sizes) > 0 && t.sizes[0].pos <= newStart {
		t.startSize = [2]uint32{t.sizes[0].cols, t.sizes[0].rows}
		t.sizes = t.sizes[1:]
	}
	if len(t.sizes) == 0 && cap(t.sizes) > 64 {
		t.sizes = nil
	}
}

func (t *terminal) ringStart() uint64 {
	if t.total > ringSize {
		return t.total - ringSize
	}
	return 0
}

func (t *terminal) readAt(pos uint64, dst []byte) (n int, next, skipped uint64, modes []byte) {
	n, next, skipped, modes, _ = t.readAtSized(pos, dst, false)
	return n, next, skipped, modes
}

func (t *terminal) readAtSized(pos uint64, dst []byte, sized bool) (n int, next, skipped uint64, modes []byte, size [2]uint32) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if start := t.ringStart(); pos < start {
		pos, skipped, modes = start, start-pos, t.gone.replay()
	}
	end := min(t.total, pos+uint64(len(dst)))
	if sized {
		size = t.startSize
		for _, e := range t.sizes {
			if e.pos <= pos {
				size = [2]uint32{e.cols, e.rows}
				continue
			}
			if e.pos < end {
				end = e.pos
			}
			break
		}
	}
	n = int(end - pos)
	from := int(pos % ringSize)
	k := copy(dst[:n], t.ring[from:])
	copy(dst[k:n], t.ring)
	return n, pos + uint64(n), skipped, modes, size
}

func (t *terminal) attach() (wake chan struct{}, pos, old uint64, modes []byte, startSize [2]uint32) {
	return t.attachFrom(nil)
}

func (t *terminal) attachFrom(from *uint64) (wake chan struct{}, pos, old uint64, modes []byte, startSize [2]uint32) {
	c := t.subscribe()
	t.mu.Lock()
	defer t.mu.Unlock()
	pos = t.ringStart()
	old = t.total
	if t.unseen {
		t.unseen, old = false, pos
	}
	modes, startSize = t.gone.replay(), t.startSize
	if from != nil && *from > pos && *from <= t.total {
		pos = *from
		old = max(old, pos)
		modes, startSize = t.modesAt(pos), t.sizeAt(pos)
	}
	return c, pos, old, modes, startSize
}

func (t *terminal) modesAt(pos uint64) []byte {
	m := *t.gone
	for at := t.ringStart(); at < pos; {
		from := int(at % ringSize)
		n := min(int(pos-at), ringSize-from)
		m.scan(t.ring[from : from+n])
		at += uint64(n)
	}
	return m.replay()
}

func (t *terminal) sizeAt(pos uint64) [2]uint32 {
	size := t.startSize
	for _, e := range t.sizes {
		if e.pos > pos {
			break
		}
		size = [2]uint32{e.cols, e.rows}
	}
	return size
}

func (t *terminal) subscribe() chan struct{} {
	t.mu.Lock()
	defer t.mu.Unlock()
	c := make(chan struct{}, 1)
	t.subs[c] = struct{}{}
	return c
}

func (t *terminal) detach(c chan struct{}) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.subs, c)
}

func (t *terminal) exited() (bool, int) {
	select {
	case <-t.done:
		t.mu.Lock()
		defer t.mu.Unlock()
		return true, t.code
	default:
		return false, 0
	}
}

func (s *Server) terminal(id string) (*terminal, bool) {
	ts := s.terms()
	ts.mu.Lock()
	defer ts.mu.Unlock()
	t, ok := ts.m[id]
	return t, ok
}

func (s *Server) CloseTerminal(id string) { s.closeTerminal(id) }

const closeGrace = 2 * time.Second

func (s *Server) closeGraceTime() time.Duration {
	if s.closeGraceFor > 0 {
		return s.closeGraceFor
	}
	return closeGrace
}

func (s *Server) closeReapTime() time.Duration {
	if s.closeReapFor > 0 {
		return s.closeReapFor
	}
	return closeReap
}

func (s *Server) closeTerminal(id string) {
	ts := s.terms()
	ts.mu.Lock()
	t, ok := ts.m[id]
	delete(ts.m, id)
	if ok && t.proc != nil {
		if ts.closing == nil {
			ts.closing = map[string]*terminal{}
		}
		ts.closing[id] = t
	}
	ts.mu.Unlock()
	s.forgetEndedHub(id)
	if !ok {
		return
	}
	if t.proc == nil {
		return
	}
	pid := t.proc.Pid
	grace := s.closeGraceTime()
	_ = syscall.Kill(-pid, syscall.SIGHUP)
	_ = t.proc.Signal(syscall.SIGHUP)
	go func() {
		time.Sleep(grace)
		killGroup(pid, t.leaderGone(), syscall.Getpgid, syscall.Kill)
		_ = t.proc.Signal(syscall.SIGKILL)
	}()
	go func() {
		t.reapedWithin(context.Background(), grace+closeKeep)
		if t.removalPending() {
			<-t.done
		}
		s.forgetClosed(id, t)
	}()
}

func (s *Server) forgetClosed(id string, t *terminal) {
	ts := s.terms()
	ts.mu.Lock()
	defer ts.mu.Unlock()
	if ts.closing[id] == t {
		delete(ts.closing, id)
	}
}

const closeKeep = time.Minute

func (s *Server) closingTerminal(id string) (*terminal, bool) {
	ts := s.terms()
	ts.mu.Lock()
	defer ts.mu.Unlock()
	t, ok := ts.closing[id]
	return t, ok
}

func killGroup(pid int, leaderGone bool, pgidOf func(int) (int, error), kill func(int, syscall.Signal) error) {
	if leaderGone {
		if _, err := pgidOf(pid); !errors.Is(err, syscall.ESRCH) {
			return
		}
	}
	_ = kill(-pid, syscall.SIGKILL)
}

func (s *Server) serveStream(c net.Conn, br *bufio.Reader) {
	defer c.Close()
	var first remenvv1.ClientFrame
	if err := remenvapi.ReadFrame(br, &first); err != nil {
		return
	}
	if rl := first.GetOpen().GetRelay(); rl != nil && s.Helper && s.Relay != nil {
		s.Relay(c, br, rl)
		return
	}
	if s.Helper && first.GetOpen().GetTerminal() == nil {
		_ = remenvapi.WriteFrame(c, &remenvv1.ServerFrame{Kind: &remenvv1.ServerFrame_Error{Error: &remenvv1.StreamError{Message: "Bento's daemon keeps terminals only"}}})
		return
	}
	if hk := first.GetOpen().GetHooks(); hk != nil {
		s.serveHooks(c, br, hk)
		return
	}
	if pg := first.GetOpen().GetProgram(); pg != nil {
		s.serveProgram(c, br, pg)
		return
	}
	if tl := first.GetOpen().GetTools(); tl != nil {
		s.serveTools(c, br, tl.GetTerminalId())
		return
	}
	if ct := first.GetOpen().GetControl(); ct != nil {
		s.serveControl(c, br, ct.GetTerminalId())
		return
	}
	if p := first.GetOpen().GetPort(); p != nil {
		s.serveTunnel(c, br, p.GetTerminalId(), p.GetPort())
		return
	}
	at := first.GetOpen().GetTerminal()
	t, ok := s.terminal(at.GetTerminalId())
	if at == nil || !ok {
		_ = remenvapi.WriteFrame(c, &remenvv1.ServerFrame{Kind: &remenvv1.ServerFrame_Error{Error: &remenvv1.StreamError{Message: "no such terminal"}}})
		return
	}
	var wmu sync.Mutex
	write := func(f *remenvv1.ServerFrame) error {
		wmu.Lock()
		defer wmu.Unlock()
		return remenvapi.WriteFrame(c, f)
	}
	var from *uint64
	if at.From != nil {
		v := at.GetFrom()
		from = &v
	}
	wake, pos, old, modes, startSize := t.attachFrom(from)
	defer t.detach(wake)
	modesFrame := func(m []byte) *remenvv1.ServerFrame {
		if at.GetPositions() {
			return &remenvv1.ServerFrame{Kind: &remenvv1.ServerFrame_Modes{Modes: m}}
		}
		return &remenvv1.ServerFrame{Kind: &remenvv1.ServerFrame_Output{Output: m}}
	}
	printedBefore := t.printed() > 0
	replay := old > pos
	opened := &remenvv1.Opened{TerminalId: t.id, Replay: replay}
	if at.GetPositions() {
		start := pos
		opened.Start = &start
	}
	if err := write(&remenvv1.ServerFrame{Kind: &remenvv1.ServerFrame_Opened{Opened: opened}}); err != nil {
		return
	}
	var lastReplaySize [2]uint32
	if replay && startSize[0] > 0 && startSize[1] > 0 {
		lastReplaySize = startSize
		if err := write(&remenvv1.ServerFrame{Kind: &remenvv1.ServerFrame_ReplaySize{ReplaySize: &remenvv1.Size{Cols: startSize[0], Rows: startSize[1]}}}); err != nil {
			return
		}
	}
	if len(modes) > 0 {
		if err := write(modesFrame(modes)); err != nil {
			return
		}
	}
	stop := make(chan struct{})
	if at.GetForeground() {
		go func() {
			defer s.recovered("telling the program in front of a terminal", nil)
			t.tellForeground(stop, write)
		}()
	}
	go func() {
		defer s.recovered("a terminal's keys", nil)
		defer close(stop)
		defer c.Close()
		var mine [2]uint32
		sized := false
		for {
			var f remenvv1.ClientFrame
			if err := remenvapi.ReadFrame(br, &f); err != nil {
				return
			}
			switch k := f.Kind.(type) {
			case *remenvv1.ClientFrame_Input:
				if mine != [2]uint32{} && !onlyReplies(k.Input) && t.sizeNow() != mine {
					t.sizeTo(mine[0], mine[1])
				}
				if err := t.typeKeys(s, k.Input); err != nil {
					return
				}
			case *remenvv1.ClientFrame_Resize:
				mine = [2]uint32{max(k.Resize.GetCols(), 1), max(k.Resize.GetRows(), 1)}
				t.sizeTo(mine[0], mine[1])
				if !sized && printedBefore {
					size := mine
					go func() {
						defer s.recovered("repainting a terminal", nil)
						t.repaint(size[0], size[1], stop)
					}()
				}
				sized = true
			case *remenvv1.ClientFrame_Close:
				return
			}
		}
	}()
	buf := make([]byte, readChunk)
	for {
		if replay && pos >= old {
			replay = false
			if err := write(&remenvv1.ServerFrame{Kind: &remenvv1.ServerFrame_ReplayEnded{ReplayEnded: &remenvv1.ReplayEnded{}}}); err != nil {
				return
			}
		}
		ended, code := t.exited()
		dst := buf
		if replay {
			dst = buf[:min(uint64(len(buf)), old-pos)]
		}
		n, next, skipped, modes, sz := t.readAtSized(pos, dst, replay)
		passed := false
		if replay && skipped > 0 {
			if from := next - uint64(n); from >= old {
				passed = true
			} else if next > old {
				n, next = int(old-from), old
			}
		}
		if skipped > 0 {
			if !at.GetMovedOn() {
				return
			}
			if err := write(&remenvv1.ServerFrame{Kind: &remenvv1.ServerFrame_MovedOn{MovedOn: &remenvv1.TerminalMovedOn{Skipped: skipped}}}); err != nil {
				return
			}
			if replay && !passed && sz[0] > 0 && sz[1] > 0 && sz != lastReplaySize {
				lastReplaySize = sz
				if err := write(&remenvv1.ServerFrame{Kind: &remenvv1.ServerFrame_ReplaySize{ReplaySize: &remenvv1.Size{Cols: sz[0], Rows: sz[1]}}}); err != nil {
					return
				}
			}
			if len(modes) > 0 {
				if err := write(modesFrame(modes)); err != nil {
					return
				}
			}
		}
		if passed {
			replay = false
			if err := write(&remenvv1.ServerFrame{Kind: &remenvv1.ServerFrame_ReplayEnded{ReplayEnded: &remenvv1.ReplayEnded{}}}); err != nil {
				return
			}
		}
		pos = next
		if n > 0 {
			if replay && sz[0] > 0 && sz[1] > 0 && sz != lastReplaySize {
				lastReplaySize = sz
				if err := write(&remenvv1.ServerFrame{Kind: &remenvv1.ServerFrame_ReplaySize{ReplaySize: &remenvv1.Size{Cols: sz[0], Rows: sz[1]}}}); err != nil {
					return
				}
			}
			if err := write(&remenvv1.ServerFrame{Kind: &remenvv1.ServerFrame_Output{Output: buf[:n]}}); err != nil {
				return
			}
			continue
		}
		if ended {
			_ = write(&remenvv1.ServerFrame{Kind: &remenvv1.ServerFrame_Exited{Exited: &remenvv1.Exited{Code: int32(code)}}})
			return
		}
		select {
		case <-wake:
		case <-t.done:
		case <-stop:
			return
		}
	}
}

type terminalService struct {
	remenvv1.UnimplementedTerminalsServer
	s *Server
}

func (x terminalService) Create(_ context.Context, r *remenvv1.CreateTerminalRequest) (*remenvv1.TerminalReply, error) {
	if err := remenv.CheckTermEnv(r.GetEnv()); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	if r.GetEnvExact() && !x.s.Helper {
		return nil, status.Error(codes.InvalidArgument, "only Bento's daemon on a Mac starts a program with an environment of the app's")
	}
	if len(r.GetAppKept()) > 0 && !x.s.Helper {
		return nil, status.Error(codes.InvalidArgument, "only Bento's daemon on a Mac keeps the app's words with a terminal")
	}
	if len(r.GetAppKept()) > maxAppKept {
		return nil, status.Error(codes.InvalidArgument, "app_kept is 4 KiB at most")
	}
	argv := r.GetArgv()
	if c := r.GetCommand(); c != "" {
		if len(argv) > 0 {
			return nil, status.Error(codes.InvalidArgument, "a command or argv, not both")
		}
		argv = []string{loginShell(), "-lc", c}
	}
	env := r.GetEnv()
	if len(argv) == 0 && r.GetShellIntegration() && !r.GetEnvExact() {
		argv, env = x.s.integratedShell(env)
	}
	t, err := x.s.startTerminalWith(r.GetCwd(), argv, env, r.GetEnvExact(), uint16(r.GetCols()), uint16(r.GetRows()))
	if err != nil {
		return nil, status.Error(codes.FailedPrecondition, err.Error())
	}
	if kept := r.GetAppKept(); len(kept) > 0 {
		t.mu.Lock()
		t.appKept = slices.Clone(kept)
		t.mu.Unlock()
	}
	return &remenvv1.TerminalReply{Id: t.id}, nil
}

func (x terminalService) Resize(_ context.Context, r *remenvv1.ResizeTerminalRequest) (*remenvv1.TerminalReply, error) {
	t, ok := x.s.terminal(r.GetId())
	if !ok {
		return nil, status.Error(codes.NotFound, "no such terminal")
	}
	t.sizeTo(r.GetCols(), r.GetRows())
	done, code := t.exited()
	return &remenvv1.TerminalReply{Id: t.id, Exited: done, ExitCode: int32(code)}, nil
}

func (x terminalService) Close(ctx context.Context, r *remenvv1.CloseTerminalRequest) (*remenvv1.TerminalReply, error) {
	t, ok := x.s.terminal(r.GetId())
	x.s.closeTerminal(r.GetId())
	if !ok {
		t, ok = x.s.closingTerminal(r.GetId())
	}
	if !ok {
		if code, was := x.s.endedTerminal(r.GetId()); was {
			return &remenvv1.TerminalReply{Id: r.GetId(), Exited: true, ExitCode: int32(code)}, nil
		}
		return nil, status.Error(codes.NotFound, "no such terminal")
	}
	var ended bool
	if t.removalPending() {
		ended = t.removeAgain()
	} else {
		ended = t.reapedWithin(ctx, x.s.closeGraceTime()+x.s.closeReapTime()+t.containerLimit())
	}
	if ended {
		x.s.forgetClosed(r.GetId(), t)
	}
	_, code := t.exited()
	return &remenvv1.TerminalReply{Id: r.GetId(), Exited: ended, ExitCode: int32(code)}, nil
}

const closeReap = time.Second

func (t *terminal) reapedWithin(ctx context.Context, d time.Duration) bool {
	if t.proc == nil {
		select {
		case <-t.done:
			return t.over()
		default:
		}
	}
	deadline := time.NewTimer(d)
	defer deadline.Stop()
	tick := time.NewTicker(20 * time.Millisecond)
	defer tick.Stop()
	for !t.over() {
		select {
		case <-tick.C:
		case <-t.done:
			return t.over()
		case <-deadline.C:
			return t.over()
		case <-ctx.Done():
			return t.over()
		}
	}
	return true
}

func (t *terminal) over() bool {
	t.mu.Lock()
	inContainer := t.removeContainer != nil
	t.mu.Unlock()
	select {
	case <-t.done:
		t.mu.Lock()
		defer t.mu.Unlock()
		return !t.stillRuns
	default:
		return !inContainer && t.leaderGone()
	}
}

func (t *terminal) containerLimit() time.Duration {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.removeContainer == nil {
		return 0
	}
	return t.removeLimit + containerRemoveDelay
}

func (s *Server) integratedShell(env []string) ([]string, []string) {
	dir := filepath.Join(StateDir(s.Home), "shell-integration")
	s.shellInteg.Do(func() { s.shellIntegErr = writeShellIntegration(dir) })
	if s.shellIntegErr != nil {
		return nil, env
	}
	sh := loginShell()
	getenv := func(k string) string {
		for i := len(env) - 1; i >= 0; i-- {
			if v, ok := strings.CutPrefix(env[i], k+"="); ok {
				return v
			}
		}
		if k == "HOME" {
			return s.Home
		}
		return os.Getenv(k)
	}
	st, ok := shellinteg.ForLogin(dir, sh, getenv)
	if !ok {
		return nil, env
	}
	return append([]string{sh}, st.Args...), append(slices.Clone(env), st.Env...)
}

func loginShell() string {
	if sh := os.Getenv("SHELL"); sh != "" {
		return sh
	}
	if u, err := user.Current(); err == nil {
		if sh := shellOf(u.Username); sh != "" {
			return sh
		}
	}
	return "/bin/sh"
}

func shellOf(name string) string {
	b, err := os.ReadFile("/etc/passwd")
	if err != nil {
		return ""
	}
	for _, l := range strings.Split(string(b), "\n") {
		f := strings.Split(l, ":")
		if len(f) == 7 && f[0] == name {
			return f[6]
		}
	}
	return ""
}

func (s *Server) expandDir(p string) (string, error) {
	switch {
	case p == "~":
		return s.Home, nil
	case strings.HasPrefix(p, "~/"):
		return filepath.Join(s.Home, p[2:]), nil
	case filepath.IsAbs(p):
		return filepath.Clean(p), nil
	}
	return "", errors.New(p + " is no folder of this remote environment")
}

func startable(cmd *exec.Cmd) error {
	switch info, err := os.Stat(cmd.Dir); {
	case errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("the folder %s to start it in doesn't exist", cmd.Dir)
	case err == nil && !info.IsDir():
		return fmt.Errorf("%s to start it in isn't a folder", cmd.Dir)
	}
	if filepath.IsAbs(cmd.Path) {
		if _, err := os.Stat(cmd.Path); errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("the program %s doesn't exist", cmd.Path)
		}
	}
	return nil
}

func tooBigToStart(args, env []string) error {
	size := func(s string) int64 { return int64(len(s) + 1) }
	var total int64
	for _, a := range args {
		total += size(a)
	}
	type variable struct {
		name string
		size int64
	}
	vars := make([]variable, 0, len(env))
	for _, kv := range env {
		total += size(kv)
		name, _, _ := strings.Cut(kv, "=")
		vars = append(vars, variable{name, size(kv)})
	}
	slices.SortFunc(vars, func(a, b variable) int { return cmp.Compare(b.size, a.size) })
	var biggest []string
	for _, v := range vars[:min(3, len(vars))] {
		if v.size*10 < total {
			break
		}
		biggest = append(biggest, fmt.Sprintf("%s (%s)", v.name, core.SizeWords(v.size)))
	}
	words := fmt.Sprintf("its environment is more than a program can be started with (%s)", core.SizeWords(total))
	if len(biggest) > 0 {
		words += ": the biggest variables are " + strings.Join(biggest, ", ")
	}
	return errors.New(words)
}

func newTermID() string {
	b := make([]byte, 8)
	_, _ = io.ReadFull(rand.Reader, b)
	return "t" + hex.EncodeToString(b)
}

func pollable(f *os.File) (*os.File, error) {
	fd, err := unix.FcntlInt(f.Fd(), unix.F_DUPFD_CLOEXEC, 0)
	_ = f.Close()
	if err != nil {
		return nil, err
	}
	if err := unix.SetNonblock(fd, true); err != nil {
		_ = unix.Close(fd)
		return nil, err
	}
	return os.NewFile(uintptr(fd), "pty"), nil
}

func (t *terminal) sizeTo(cols, rows uint32) {
	cols, rows = max(cols, 1), max(rows, 1)
	t.sizeMu.Lock()
	defer t.sizeMu.Unlock()
	setSize(t.pty, cols, rows)
	t.size = [2]uint32{cols, rows}
	t.recordSize(cols, rows)
}

func (t *terminal) recordSize(cols, rows uint32) {
	t.mu.Lock()
	defer t.mu.Unlock()
	sz := [2]uint32{cols, rows}
	if t.total <= t.ringStart() {
		t.startSize = sz
		t.sizes = t.sizes[:0]
		return
	}
	if n := len(t.sizes); n > 0 && t.sizes[n-1].pos == t.total {
		prev := t.startSize
		if n >= 2 {
			prev = [2]uint32{t.sizes[n-2].cols, t.sizes[n-2].rows}
		}
		if sz == prev {
			t.sizes = t.sizes[:n-1]
		} else {
			t.sizes[n-1].cols, t.sizes[n-1].rows = cols, rows
		}
		return
	}
	last := t.startSize
	if n := len(t.sizes); n > 0 {
		last = [2]uint32{t.sizes[n-1].cols, t.sizes[n-1].rows}
	}
	if sz == last {
		return
	}
	t.sizes = append(t.sizes, termSize{pos: t.total, cols: cols, rows: rows})
}

const repaintHold = 500 * time.Millisecond

func (t *terminal) repaint(cols, rows uint32, stop <-chan struct{}) {
	off := rows - 1
	if rows <= 1 {
		off = rows + 1
	}
	t.sizeTo(cols, off)
	select {
	case <-time.After(repaintHold):
	case <-stop:
	case <-t.done:
	}
	t.sizeMu.Lock()
	defer t.sizeMu.Unlock()
	if t.size == [2]uint32{cols, off} {
		setSize(t.pty, cols, rows)
		t.size = [2]uint32{cols, rows}
		t.recordSize(cols, rows)
	}
}

func (t *terminal) sizeNow() [2]uint32 {
	t.sizeMu.Lock()
	defer t.sizeMu.Unlock()
	return t.size
}

func setSize(f *os.File, cols, rows uint32) {
	if f == nil {
		return
	}
	rc, err := f.SyscallConn()
	if err != nil {
		return
	}
	ws := &unix.Winsize{Col: uint16(max(cols, 1)), Row: uint16(max(rows, 1))}
	_ = rc.Control(func(fd uintptr) { _ = unix.IoctlSetWinsize(int(fd), unix.TIOCSWINSZ, ws) })
}

func getSize(f *os.File) [2]uint32 {
	if f == nil {
		return [2]uint32{}
	}
	rc, err := f.SyscallConn()
	if err != nil {
		return [2]uint32{}
	}
	var sz [2]uint32
	_ = rc.Control(func(fd uintptr) {
		if ws, err := unix.IoctlGetWinsize(int(fd), unix.TIOCGWINSZ); err == nil && ws.Col > 0 && ws.Row > 0 {
			sz = [2]uint32{uint32(ws.Col), uint32(ws.Row)}
		}
	})
	return sz
}

func startInPty(cmd *exec.Cmd, ws *pty.Winsize) (ptmx, tty *os.File, err error) {
	ptmx, tty, err = openPty()
	if err != nil {
		return nil, nil, err
	}
	fail := func(err error) (*os.File, *os.File, error) {
		_ = ptmx.Close()
		_ = tty.Close()
		return nil, nil, err
	}
	if err := pty.Setsize(ptmx, ws); err != nil {
		return fail(err)
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = tty, tty, tty
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setsid, cmd.SysProcAttr.Setctty = true, true
	if err := cmd.Start(); err != nil {
		return fail(err)
	}
	return ptmx, tty, nil
}

func openPty() (ptmx, tty *os.File, err error) {
	for try := range 10 {
		ptmx, tty, err = pty.Open()
		if err == nil || !noPtyNow(err) {
			break
		}
		time.Sleep(time.Duration(try+1) * time.Millisecond)
	}
	if err != nil && noPtyNow(err) {
		return nil, nil, fmt.Errorf("this Mac gave no new terminal to start it in (%v): if it has none left, closing a tab frees one", err)
	}
	return ptmx, tty, err
}

func noPtyNow(err error) bool {
	var e syscall.Errno
	return errors.As(err, &e) && (e == syscall.ENXIO || e == ^syscall.Errno(5))
}
