package term

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/noio"

	"gioui.org/io/key"
	"github.com/creack/pty"

	"github.com/ThreeDotsLabs/bento/internal/crash"
)

type Session struct {
	mu             sync.Mutex
	emu            Emulator
	resized        func(cols, rows int)
	foreground     func() (pgrp, program int, ok bool)
	passwordPrompt func() (on, known bool)
	pty            *os.File
	cmd            *exec.Cmd
	started        chan struct{}
	startErr       error
	done           chan struct{}
	waited         chan struct{}
	exitErr        error
	err            error
	onOutput       func()
	watched        atomic.Bool
	watchEvery     atomic.Int64
	announcing     atomic.Bool
	emuNanos       atomic.Int64
	outBytes       atomic.Uint64
	entered        atomic.Bool
	input          atomic.Bool
	in             inputQueue
	fg             foregroundMemo
	placeholder    atomic.Bool
	typeahead      []byte
	scan           visibleScan
	drew           atomic.Bool
	kept           *Screen
	at             uint64
	counted        bool
	still          bool
	source         *Screen
	tty            *os.File
	pipe           *pipeTTY
	progDone       chan struct{}
	progErr        error
	typed          []byte
	cols, rows     int
	replaying      bool
	cellW, cellH   int
	cmds           commandTracker
	launcher       launcherNotes
	watcher        atomic.Pointer[outputWatcher]
	closeOnce      sync.Once
	closeErr       error
	closed         bool
}

type OutputWatcher interface{ Feed(b []byte) }

type outputWatcher struct{ w OutputWatcher }

func (s *Session) Watch(w OutputWatcher) {
	if w == nil {
		s.watcher.Store(nil)
		return
	}
	s.watcher.Store(&outputWatcher{w})
}

type Screen struct {
	Cols, Rows           int
	VT                   []byte
	CursorRow, CursorCol int
	HasCursor            bool
	At                   uint64
	Counted              bool
}

const placeholderClear = "\x1b[0m\x1b[H\x1b[2J\x1b[3J\x1b[?25h"

type Options struct {
	Command        string
	Args           []string
	Dir            string
	Environ        []string
	Env            []string
	Cols           int
	Rows           int
	OnOutput       func()
	Preload        []byte
	OnlyEnv        bool
	Placeholder    *Screen
	Agent          bool
	Waiting        func(waiting bool)
	Ended          func()
	Deliver        func(deliver func())
	Resized        func(cols, rows int)
	Foreground     func() (pgrp, program int, ok bool)
	PasswordPrompt func() (on, known bool)
	Typeahead      []byte
}

func Start(emu Emulator, opts Options) (*Session, error) {
	noio.Check("pty")
	argv, env := ProgramLine(opts)
	opts.Command = argv[0]
	if opts.Cols <= 0 || opts.Rows <= 0 {
		opts.Cols, opts.Rows = 80, 24
	}
	cmd := exec.Command(opts.Command, opts.Args...)
	if cmd.Err != nil {
		return nil, fmt.Errorf("starting %s in a pty: %w", opts.Command, cmd.Err)
	}
	cmd.Dir = opts.Dir
	cmd.Env = env
	f, tty, err := openPTY(opts.Cols, opts.Rows)
	if err != nil {
		return nil, fmt.Errorf("starting %s in a pty: %w", opts.Command, err)
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = tty, tty, tty
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
	emu.Resize(opts.Cols, opts.Rows)
	if len(opts.Preload) > 0 {
		_, _ = emu.Write(opts.Preload)
	}
	s := &Session{emu: emu, pty: f, cmd: cmd, started: make(chan struct{}), done: make(chan struct{}), waited: make(chan struct{}), onOutput: opts.OnOutput, cols: opts.Cols, rows: opts.Rows}
	s.launcher.holds = opts.Agent
	s.in.wake = make(chan struct{}, 1)
	s.in.now = newPtyNow(f)
	if opts.Placeholder != nil {
		drawPlaceholder(emu, *opts.Placeholder, opts.Cols, opts.Rows)
		s.placeholder.Store(true)
		s.typeahead = opts.Typeahead
	}
	crash.Go("starting a terminal's program", func() { s.start(tty) })
	crash.Go("reading a terminal", s.readLoop)
	crash.Go("writing to a terminal", s.writeLoop)
	crash.Go("waiting for a terminal's program", s.wait)
	return s, nil
}

func ProgramLine(opts Options) (argv, env []string) {
	command := opts.Command
	if command == "" {
		command = lookup(opts.Environ, "SHELL")
		if command == "" {
			command = "/bin/sh"
		}
	}
	base := childEnv(opts.Environ)
	if opts.OnlyEnv {
		base = nil
	}
	env = append(base, "TERM=xterm-256color", "COLORTERM=truecolor", "TERM_PROGRAM=bento")
	env = append(env, opts.Env...)
	return append([]string{command}, opts.Args...), env
}

var startProgram = (*exec.Cmd).Start

func (s *Session) start(tty *os.File) {
	s.startErr = startProgram(s.cmd)
	tty.Close()
	close(s.started)
}

func openPTY(cols, rows int) (ptmx, tty *os.File, err error) {
	ptmx, tty, err = pty.Open()
	if err != nil {
		return nil, nil, err
	}
	if err := pty.Setsize(ptmx, &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows)}); err != nil {
		ptmx.Close()
		tty.Close()
		return nil, nil, err
	}
	if ptmx, err = pollMaster(ptmx); err != nil {
		tty.Close()
		return nil, nil, err
	}
	return ptmx, tty, nil
}

func (s *Session) process() *os.Process {
	if s.still || s.cmd == nil {
		return nil
	}
	select {
	case <-s.started:
		return s.cmd.Process
	default:
		return nil
	}
}

type Program func(tty TTY) error

type ExitCode int

func (e ExitCode) Error() string { return fmt.Sprintf("exit status %d", int(e)) }

type NotRun struct{ Err error }

func (e NotRun) Error() string { return e.Err.Error() }

func (e NotRun) Unwrap() error { return e.Err }

const NeverRan = -2

type TTY interface {
	io.Reader
	io.Writer
	Size() (cols, rows int)
}

type Closing interface {
	Closing() <-chan struct{}
}

type fileTTY struct{ *os.File }

func (f fileTTY) Size() (int, int) {
	rows, cols, err := pty.Getsize(f.File)
	if err != nil {
		return 80, 24
	}
	return cols, rows
}

func StartFunc(emu Emulator, opts Options, prog Program) (*Session, error) {
	noio.Check("pty")
	if opts.Cols <= 0 || opts.Rows <= 0 {
		opts.Cols, opts.Rows = 80, 24
	}
	ptmx, tty, err := pty.Open()
	if err != nil {
		return nil, fmt.Errorf("opening a pty: %w", err)
	}
	if err := pty.Setsize(ptmx, &pty.Winsize{Cols: uint16(opts.Cols), Rows: uint16(opts.Rows)}); err != nil {
		ptmx.Close()
		tty.Close()
		return nil, err
	}
	if err := makeRaw(tty); err != nil {
		ptmx.Close()
		tty.Close()
		return nil, fmt.Errorf("making the pty raw: %w", err)
	}
	tty, err = pollable(tty)
	if err != nil {
		ptmx.Close()
		return nil, fmt.Errorf("polling the pty: %w", err)
	}
	if ptmx, err = pollMaster(ptmx); err != nil {
		tty.Close()
		return nil, fmt.Errorf("polling the pty: %w", err)
	}
	emu.Resize(opts.Cols, opts.Rows)
	if len(opts.Preload) > 0 {
		_, _ = emu.Write(opts.Preload)
	}
	s := &Session{emu: emu, pty: ptmx, tty: tty, progDone: make(chan struct{}), done: make(chan struct{}), waited: make(chan struct{}), onOutput: opts.OnOutput, cols: opts.Cols, rows: opts.Rows}
	s.launcher.holds = opts.Agent
	s.in.wake = make(chan struct{}, 1)
	s.in.now = newPtyNow(ptmx)
	crash.Go("reading a terminal", s.readLoop)
	crash.Go("writing to a terminal", s.writeLoop)
	crash.Go("running a terminal's program", func() {
		err := prog(fileTTY{tty})
		s.mu.Lock()
		s.progErr = err
		s.mu.Unlock()
		_ = tty.Close()
		close(s.progDone)
	})
	crash.Go("waiting for a terminal's program", s.wait)
	return s, nil
}

func pollable(f *os.File) (*os.File, error) {
	fd, err := syscall.Dup(int(f.Fd()))
	f.Close()
	if err != nil {
		return nil, err
	}
	if err := syscall.SetNonblock(fd, true); err != nil {
		syscall.Close(fd)
		return nil, err
	}
	return os.NewFile(uintptr(fd), "tty"), nil
}

func NewStill(emu Emulator, cols, rows int, screen *Screen) *Session {
	if cols <= 0 || rows <= 0 {
		cols, rows = 80, 24
	}
	emu.Resize(cols, rows)
	s := &Session{emu: emu, still: true, done: make(chan struct{}), waited: make(chan struct{}), cols: cols, rows: rows}
	if screen != nil {
		drawPlaceholder(emu, *screen, cols, rows)
		s.at, s.counted = screen.At, screen.Counted
		if screen.Cols == cols && screen.Rows == rows {
			src := *screen
			s.source = &src
		}
	}
	s.placeholder.Store(true)
	return s
}

func drawPlaceholder(emu Emulator, sc Screen, cols, rows int) {
	if sc.Cols > 0 && sc.Rows > 0 {
		emu.Resize(sc.Cols, sc.Rows)
	}
	_, _ = emu.Write([]byte("\x1b[?25l"))
	_, _ = emu.Write(sc.VT)
	emu.Resize(cols, rows)
}

func (s *Session) Placeholder() bool { return s.placeholder.Load() }

func (s *Session) Drew() bool { return s.drew.Load() }

func (s *Session) Still() bool { return s.still }

func (s *Session) HasTyped() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.typed) > 0
}

func (s *Session) TakeTyped() []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	b := s.typed
	s.typed = nil
	return b
}

func (s *Session) endPlaceholder() []byte {
	if !s.placeholder.Load() {
		return nil
	}
	s.placeholder.Store(false)
	s.kept = nil
	_, _ = s.emu.Write([]byte(placeholderClear))
	b := s.typeahead
	s.typeahead = nil
	return b
}

func (s *Session) showHeld() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if held := s.launcher.release(); len(held) > 0 {
		_, _ = s.emu.Write(held)
	}
}

func lookup(env []string, key string) string {
	for i := len(env) - 1; i >= 0; i-- {
		if k, v, ok := strings.Cut(env[i], "="); ok && k == key {
			return v
		}
	}
	return ""
}

func childEnv(env []string) []string {
	out := make([]string, 0, len(env))
	for _, kv := range env {
		switch key, _, _ := strings.Cut(kv, "="); key {
		case "LINES", "COLUMNS", "TERM", "COLORTERM", "TERM_PROGRAM", "TERM_PROGRAM_VERSION", "TERMINFO", "TERM_SESSION_ID", "ITERM_SESSION_ID", "GHOSTTY_RESOURCES_DIR", "GHOSTTY_BIN_DIR":
			continue
		case "CLAUDECODE", "CLAUDE_CODE_CHILD_SESSION", "CLAUDE_CODE_ENTRYPOINT", "CLAUDE_CODE_SSE_PORT":
			continue
		}
		out = append(out, kv)
	}
	return out
}

func (s *Session) readLoop() {
	defer close(s.done)
	buf := make([]byte, 32*1024)
	for {
		n, err := s.pty.Read(buf)
		if n > 0 {
			s.consume(buf[:n])
		}
		if err != nil {
			s.mu.Lock()
			if !errors.Is(err, io.EOF) && !errors.Is(err, syscall.EIO) {
				s.err = err
			}
			s.mu.Unlock()
			return
		}
	}
}

func (s *Session) consume(p []byte) { s.consumeOld(p, false) }

func (s *Session) consumeOld(p []byte, old bool) { s.consumeAt(p, old, nil) }

func (s *Session) consumeAt(p []byte, old bool, end *uint64) {
	s.cmds.feed(p)
	if w := s.watcher.Load(); w != nil {
		w.w.Feed(p)
	}
	s.mu.Lock()
	draw := s.launcher.feed(p)
	first := !s.drew.Load() && s.scan.visible(draw)
	if first {
		s.drew.Store(true)
		draw = append(draw, s.launcher.programDrew()...)
	}
	var typeahead []byte
	if first && s.placeholder.Load() {
		typeahead = s.endPlaceholder()
	}
	start := time.Now()
	_, _ = s.emu.Write(draw)
	if end != nil {
		s.at, s.counted = *end, true
	}
	resp := s.emu.Responses()
	s.mu.Unlock()
	s.emuNanos.Add(int64(time.Since(start)))
	s.outBytes.Add(uint64(len(p)))
	if len(resp) > 0 && !old {
		_ = s.send(resp)
	}
	if len(typeahead) > 0 {
		_ = s.send(typeahead)
	}
	s.announce()
}

func (s *Session) wait() {
	var err error
	if s.tty != nil || s.pipe != nil {
		<-s.progDone
		err = s.progErr
	} else {
		<-s.started
		err = s.startErr
		if err == nil {
			err = s.cmd.Wait()
		}
	}
	s.mu.Lock()
	s.exitErr = err
	s.endPlaceholder()
	s.mu.Unlock()
	s.showHeld()
	close(s.waited)
	if s.onOutput != nil {
		s.onOutput()
	}
}

const HiddenOutputEvery = 250 * time.Millisecond

func (s *Session) SetWatched(on bool) { s.watched.Store(on) }

func (s *Session) SetWatchEvery(d time.Duration) { s.watchEvery.Store(int64(d)) }

func (s *Session) announce() {
	if s.onOutput == nil {
		return
	}
	every := HiddenOutputEvery
	if s.watched.Load() {
		every = time.Duration(s.watchEvery.Load())
		if every <= 0 {
			s.onOutput()
			return
		}
	}
	if s.announcing.CompareAndSwap(false, true) {
		time.AfterFunc(untilBeat(time.Now(), every), func() {
			s.announcing.Store(false)
			s.onOutput()
		})
	}
}

func untilBeat(now time.Time, every time.Duration) time.Duration {
	return every - time.Duration(now.UnixNano()%int64(every))
}

func (s *Session) StartedPid() int {
	if s.still || s.cmd == nil {
		return 0
	}
	<-s.started
	return s.Pid()
}

func (s *Session) Pid() int {
	p := s.process()
	if p == nil {
		return 0
	}
	return p.Pid
}

func (s *Session) Cost() (emulation time.Duration, output uint64) {
	return time.Duration(s.emuNanos.Load()), s.outBytes.Load()
}

func (s *Session) Busy() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.emu.Busy()
}

func (s *Session) Title() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.emu.Title()
}

func (s *Session) TakeCopied() (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.emu.TakeCopied()
}

func (s *Session) Descendants() [][]string {
	pid := s.programPid()
	if pid <= 0 {
		return nil
	}
	var out [][]string
	for _, p := range descendants(pid) {
		if argv, err := processArgs(p); err == nil && len(argv) > 0 {
			out = append(out, argv)
		}
	}
	return out
}

func (s *Session) Running() []Proc {
	pid := s.programPid()
	if pid <= 0 {
		return nil
	}
	return tree(pid)
}

func (s *Session) programPid() int {
	if pid := s.Pid(); pid > 0 {
		return pid
	}
	if s.foreground == nil {
		return 0
	}
	_, program, _ := s.foreground()
	return program
}

func (s *Session) Scrollback() (lines, cols int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.emu.Scrollback()
}

func (s *Session) Write(p []byte) error {
	if bytes.ContainsAny(p, "\r\n") {
		s.entered.Store(true)
	}
	s.cmds.typedInto()
	s.input.Store(true)
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return errClosed
	}
	s.emu.ScrollToBottom()
	if s.still {
		s.typed = append(s.typed, p...)
		s.mu.Unlock()
		return nil
	}
	s.mu.Unlock()
	return s.send(p)
}

func (s *Session) TakeCommands() []CommandEvent { return s.cmds.take() }

func (s *Session) ShellIntegrated() bool {
	s.cmds.mu.Lock()
	defer s.cmds.mu.Unlock()
	return s.cmds.integrated
}

func (s *Session) ForgetCommand() { s.cmds.forget() }

func (s *Session) PromptEmpty() bool {
	s.cmds.mu.Lock()
	defer s.cmds.mu.Unlock()
	return s.cmds.atPrompt && !s.cmds.typed && !s.cmds.open
}

func (s *Session) TakeInput() bool { return s.input.Swap(false) }

func (s *Session) TakeEntered() bool { return s.entered.Swap(false) }

func (s *Session) SendKey(ev key.Event, text string) (bool, error) {
	s.mu.Lock()
	b := s.emu.EncodeKey(ev, text)
	s.mu.Unlock()
	if len(b) == 0 {
		return false, nil
	}
	if err := s.Write(b); err != nil {
		return false, err
	}
	return true, nil
}

func (s *Session) Resize(cols, rows int) error {
	if cols <= 0 || rows <= 0 {
		return nil
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	if !s.replaying {
		s.emu.Resize(cols, rows)
	}
	if cols != s.cols || rows != s.rows {
		s.source = nil
	}
	s.cols, s.rows = cols, rows
	s.mu.Unlock()
	if s.still {
		return nil
	}
	if s.pipe != nil {
		s.pipe.setSize(cols, rows)
		if s.resized != nil {
			s.resized(cols, rows)
		}
		return nil
	}
	return setPtySize(s.pty, cols, rows)
}

func (s *Session) replaySize(cols, rows int) {
	if cols <= 0 || rows <= 0 {
		return
	}
	s.mu.Lock()
	if !s.closed {
		s.replaying = true
		s.emu.Resize(cols, rows)
	}
	s.mu.Unlock()
}

func (s *Session) replayDone() {
	s.mu.Lock()
	was := !s.closed && s.replaying
	if was {
		s.replaying = false
		s.emu.Resize(s.cols, s.rows)
	}
	s.mu.Unlock()
	if was && s.onOutput != nil {
		s.onOutput()
	}
}

func (s *Session) Paste(text string) error {
	s.mu.Lock()
	err := s.emu.Paste(text)
	resp := s.emu.Responses()
	s.mu.Unlock()
	if err != nil {
		return err
	}
	if len(resp) == 0 {
		return nil
	}
	return s.Write(resp)
}

func (s *Session) Mouse(ev MouseEvent) {
	s.mu.Lock()
	s.emu.Mouse(ev)
	s.mu.Unlock()
}

func (s *Session) MouseReport(ev MouseReport) {
	s.mu.Lock()
	out := s.emu.EncodeMouse(ev)
	s.mu.Unlock()
	if len(out) > 0 && !s.still {
		_ = s.send(out)
	}
}

func (s *Session) ClearScreen() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.source = nil
	return s.emu.ClearScreen()
}

func (s *Session) Reset() {
	s.mu.Lock()
	s.source = nil
	s.emu.Reset()
	s.mu.Unlock()
}

func (s *Session) LinkAt(col, row int) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.emu.LinkAt(col, row)
}

func (s *Session) SelectAll() {
	s.mu.Lock()
	s.emu.SelectAll()
	s.mu.Unlock()
}

func (s *Session) ClearSelection() {
	s.mu.Lock()
	s.emu.ClearSelection()
	s.mu.Unlock()
}

func (s *Session) SelectionText() (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.emu.SelectionText()
}

func (s *Session) SetMetrics(cellW, cellH, padLeft int) {
	s.mu.Lock()
	s.emu.SetMetrics(cellW, cellH, padLeft)
	s.cellW, s.cellH = cellW, cellH
	s.mu.Unlock()
}

func (s *Session) SetColours(c Colours) {
	s.mu.Lock()
	s.emu.SetColours(c)
	resp := s.emu.Responses()
	s.mu.Unlock()
	if len(resp) > 0 && !s.still {
		_ = s.send(resp)
	}
}

func (s *Session) Snapshot() Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.emu.Snapshot()
}

func (s *Session) Scroll(delta int) {
	s.mu.Lock()
	s.emu.Scroll(delta)
	s.mu.Unlock()
}

func (s *Session) ScrollToBottom() {
	s.mu.Lock()
	s.emu.ScrollToBottom()
	s.mu.Unlock()
}

func (s *Session) Wheel(col, row, lines int) {
	s.mu.Lock()
	out, scroll := WheelBytes(s.emu.Modes(), func(ev key.Event) []byte { return s.emu.EncodeKey(ev, "") }, col, row, lines)
	if scroll {
		s.emu.Scroll(lines)
	}
	s.mu.Unlock()
	if len(out) > 0 && !s.still {
		_ = s.send(out)
	}
}

func (s *Session) Modes() Modes {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.emu.Modes()
}

func (s *Session) Text(vt bool) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.emu.Text(vt)
}

func (s *Session) ReadText() (text string, above int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	above, _ = s.emu.Scrollback()
	return s.emu.Text(false), above
}

func (s *Session) History() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.emu.History()
}

func (s *Session) ScrollToRow(row int) {
	s.mu.Lock()
	s.emu.ScrollToRow(row)
	s.mu.Unlock()
}

func (s *Session) SelectRange(startRow, startCol, endRow, endCol int) {
	s.mu.Lock()
	s.emu.SelectRange(startRow, startCol, endRow, endCol)
	s.mu.Unlock()
}

func (s *Session) Exited() (bool, error) {
	select {
	case <-s.done:
		s.mu.Lock()
		defer s.mu.Unlock()
		return true, s.err
	default:
		return false, nil
	}
}

func (s *Session) ProgramMissing() bool {
	if s.started == nil {
		return false
	}
	select {
	case <-s.started:
		return IsMissingProgram(s.startErr)
	default:
		return false
	}
}

func IsMissingProgram(err error) bool {
	return errors.Is(err, exec.ErrNotFound) || errors.Is(err, fs.ErrNotExist)
}

func (s *Session) ExitCode() (code int, ok bool) {
	select {
	case <-s.waited:
	default:
		return 0, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.exitErr == nil {
		return 0, true
	}
	var ee *exec.ExitError
	if errors.As(s.exitErr, &ee) {
		return ee.ExitCode(), true
	}
	var said ExitCode
	if errors.As(s.exitErr, &said) {
		return int(said), true
	}
	var never NotRun
	if errors.As(s.exitErr, &never) {
		return NeverRan, true
	}
	return -1, true
}

func (s *Session) ExitSignal() (sig int, ok bool) {
	select {
	case <-s.waited:
	default:
		return 0, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var ee *exec.ExitError
	if !errors.As(s.exitErr, &ee) {
		return 0, false
	}
	ws, isWait := ee.Sys().(syscall.WaitStatus)
	if !isWait || !ws.Signaled() {
		return 0, false
	}
	return int(ws.Signal()), true
}

func (s *Session) Done() <-chan struct{} {
	if s.still {
		return nil
	}
	return s.done
}

func (s *Session) Wait() {
	if s.still {
		return
	}
	<-s.done
}

func (s *Session) Kill() {
	if s.still {
		return
	}
	s.killGroup()
	<-s.waited
	<-s.done
}

func (s *Session) killGroup() {
	if s.pipe != nil {
		s.pipe.close()
		return
	}
	if s.tty != nil {
		_ = s.tty.Close()
		return
	}
	if s.still {
		return
	}
	<-s.started
	p := s.cmd.Process
	if p == nil {
		return
	}
	if err := syscall.Kill(-p.Pid, syscall.SIGKILL); err != nil {
		_ = p.Kill()
	}
}

func (s *Session) Close() error {
	s.closeOnce.Do(func() { s.closeErr = s.close() })
	return s.closeErr
}

func (s *Session) close() error {
	var err error
	if !s.still {
		s.killGroup()
		if s.pty != nil {
			err = s.pty.Close()
		}
		if s.pipe != nil {
			s.pipe.askedToClose()
		}
		<-s.done
		<-s.waited
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	last := s.emu.Snapshot()
	err = errors.Join(err, s.emu.Close())
	s.emu = closedEmulator{last: last}
	s.closed = true
	return err
}
