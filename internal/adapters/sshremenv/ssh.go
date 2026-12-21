package sshremenv

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"io"
	"net"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

type SSH struct {
	Program         string
	ControlBase     string
	Asker           Asker
	AskpassProgram  string
	Env             []string
	Files           files.FS
	Delay           time.Duration
	OS              string
	AskLocalNetwork func(addr string)

	once     sync.Once
	ask      *askpassServer
	askMu    sync.Mutex
	peer     func(net.Conn) bool
	logMu    sync.Mutex
	logs     *privateFolder
	shareMu  sync.Mutex
	shared   *privateFolder
	sharedNo bool
}

type Asker interface {
	Ask(ctx context.Context, remEnv, prompt string) (string, error)
}

type (
	ConnectError    = remenv.ConnectError
	ChangedKeyError = remenv.ChangedKeyError
)

var offending = regexp.MustCompile(`Offending [A-Z0-9-]+ key in (\S+):(\d+)`)

func classify(err error, stderr, home string) error {
	if err == nil {
		return nil
	}
	var ee *exec.ExitError
	if !errors.As(err, &ee) || ee.ExitCode() != 255 {
		return err
	}
	stderr = remenv.RemEnvWords(stderr, remenv.MaxOutput, 0)
	if strings.Contains(stderr, "REMOTE HOST IDENTIFICATION HAS CHANGED") {
		e := &ChangedKeyError{Warning: strings.TrimSpace(stderr)}
		if m := offending.FindStringSubmatch(stderr); m != nil {
			e.File = m[1]
			if home != "" && strings.HasPrefix(e.File, home+"/") {
				e.File = "~" + strings.TrimPrefix(e.File, home)
			}
			e.Line, _ = strconv.Atoi(m[2])
			if !strings.HasPrefix(e.File, "~/.ssh/known_hosts") {
				e.File, e.Line = "", 0
			}
		}
		return e
	}
	return &ConnectError{Sentence: remenv.Line(sshWhy(stderr, err), remenv.MaxDetail), Output: strings.TrimSpace(stderr)}
}

func (s *SSH) classified(err error, stderr string) error {
	ce := classify(err, stderr, s.home())
	var connErr *ConnectError
	if !errors.As(ce, &connErr) {
		return ce
	}
	if addr, ok := remenv.LocalNetworkBlocked(cmp.Or(s.OS, runtime.GOOS), remenv.Target{}, connErr.Sentence); ok {
		ask := s.AskLocalNetwork
		if ask == nil {
			ask = askLocalNetwork
		}
		ask(addr)
	}
	return ce
}

func askLocalNetwork(addr string) {
	crash.Go("ask local network", func() {
		if c, err := net.DialTimeout("udp", net.JoinHostPort(addr, "9"), 3*time.Second); err == nil {
			_ = c.Close()
		}
	})
}

func sshWhy(stderr string, err error) string {
	if why := said.Why(stderr); why != "" {
		return why
	}
	return remenv.FailedBy("", "ssh", "", err).Said()
}

func hostSaid(remote []string, out string, err error) error {
	return remenv.FailedBy("", programOf(remote), out, err)
}

func programOf(remote []string) string {
	if len(remote) == 0 {
		return "the host"
	}
	f := strings.Fields(remote[0])
	if len(f) == 0 {
		return "the host"
	}
	return filepath.Base(f[0])
}

func (s *SSH) command(ctx context.Context, remEnv string, t remenv.Target, remote ...string) (*exec.Cmd, func(), error) {
	return s.commandVia(ctx, remEnv, t, true, remote...)
}

func (s *SSH) commandVia(ctx context.Context, remEnv string, t remenv.Target, shared bool, remote ...string) (*exec.Cmd, func(), error) {
	c, done, _, err := s.commandLogged(ctx, remEnv, t, shared, remote...)
	return c, done, err
}

func (s *SSH) commandLogged(ctx context.Context, remEnv string, t remenv.Target, shared bool, remote ...string) (*exec.Cmd, func(), func() string, error) {
	st, err := s.prepared(ctx, remEnv, t, shared, remote...)
	if err != nil {
		return nil, nil, nil, err
	}
	c := exec.CommandContext(ctx, st.prog, st.args...)
	c.Env = st.env
	c.Stdin = nil
	return c, st.done, st.said, nil
}

type sshStart struct {
	prog      string
	args, env []string
	done      func()
	said      func() string
}

func (s *SSH) prepared(ctx context.Context, remEnv string, t remenv.Target, shared bool, remote ...string) (sshStart, error) {
	if err := t.Validate(); err != nil {
		return sshStart{}, err
	}
	prog := s.Program
	if prog == "" {
		prog = "ssh"
	}
	if p, err := exec.LookPath(prog); err == nil {
		prog = p
	}
	dir := ""
	if shared {
		dir = s.sharedDir()
	}
	args := remenv.Args(t, dir, remote...)
	said := func() string { return "" }
	if log := s.logFile(); log != "" {
		args = append([]string{"-E", log}, args...)
		said = func() string {
			b, _ := s.Files.ReadFile(log)
			_ = s.Files.Remove(log)
			return capWords(string(b), maxSaid)
		}
	}
	if !shared {
		args = append([]string{"-o", "ControlMaster=no", "-o", "ControlPath=none"}, args...)
	}
	quiet := remenv.AsksNothing(ctx)
	if quiet {
		args = append([]string{"-o", "BatchMode=yes"}, args...)
	}
	env := s.Env
	if env == nil {
		env = s.Files.Environ()
	}
	done := func() {}
	if s.Asker != nil && s.AskpassProgram != "" && !quiet {
		ask, err := s.askpass()
		if err != nil {
			return sshStart{}, err
		}
		token, drop := ask.open(remEnv, s.Asker)
		done = drop
		env = append(env,
			"SSH_ASKPASS="+s.AskpassProgram,
			"SSH_ASKPASS_REQUIRE=force",
			"DISPLAY=bento:0",
			AskpassSocketEnv+"="+ask.path,
			AskpassTokenEnv+"="+token,
		)
	}
	return sshStart{prog: prog, args: args, env: env, done: done, said: said}, nil
}

func (s *SSH) BatchArgv(t remenv.Target, remote ...string) (string, []string, []string, error) {
	if err := t.Validate(); err != nil {
		return "", nil, nil, err
	}
	prog := s.Program
	if prog == "" {
		prog = "ssh"
	}
	if p, err := exec.LookPath(prog); err == nil {
		prog = p
	}
	args := append([]string{"-o", "BatchMode=yes"}, remenv.Args(t, s.sharedDir(), remote...)...)
	env := s.Env
	if env == nil {
		env = s.Files.Environ()
	}
	return prog, args, env, nil
}

const (
	maxOut  = 1 << 20
	maxSaid = 64 << 10
)

func (s *SSH) logFile() string {
	s.logMu.Lock()
	defer s.logMu.Unlock()
	if s.logs == nil || !s.logs.still(s.Files) {
		f, err := makePrivate(s.Files, s.ControlBase, "bento-log-")
		if err != nil {
			if f, err = makePrivate(s.Files, s.Files.TempDir(), "bento-log-"); err != nil {
				return ""
			}
		}
		s.logs = f
	}
	return filepath.Join(s.logs.path, randomHex(8)+".log")
}

func capWords(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return "… more came before\n" + s[len(s)-max:]
}

type cappedBuffer struct {
	b    bytes.Buffer
	max  int
	over bool
}

func (c *cappedBuffer) Write(p []byte) (int, error) {
	if room := c.max - c.b.Len(); room > 0 {
		if len(p) > room {
			c.b.Write(p[:room])
			c.over = true
		} else {
			c.b.Write(p)
		}
	} else if len(p) > 0 {
		c.over = true
	}
	return len(p), nil
}

func (c *cappedBuffer) Bytes() []byte {
	if c.over {
		return append(c.b.Bytes(), "\n… more came"...)
	}
	return c.b.Bytes()
}

func (c *cappedBuffer) String() string { return string(c.Bytes()) }

func (s *SSH) Run(ctx context.Context, remEnv string, t remenv.Target, stdin io.Reader, remote ...string) ([]byte, error) {
	out, own, theirs, read, err := s.run(ctx, remEnv, t, true, stdin, remote...)
	if err != nil && sessionRefused(own) && startsOver(stdin, read) {
		out, own, theirs, _, err = s.run(ctx, remEnv, t, false, stdin, remote...)
	}
	if err != nil && ctx.Err() != nil {
		return out, stopped(ctx, own)
	}
	if err != nil {
		if ce := s.classified(err, own); ce != err {
			return out, ce
		}
		words := theirs
		if strings.TrimSpace(words) == "" {
			words = own
		}
		return out, hostSaid(remote, words, err)
	}
	return out, nil
}

func startsOver(stdin io.Reader, read int64) bool {
	if stdin == nil || read == 0 {
		return true
	}
	s, ok := stdin.(io.Seeker)
	if !ok {
		return false
	}
	_, err := s.Seek(0, io.SeekStart)
	return err == nil
}

var sessionRefuses = []string{"Session open refused by peer", "administratively prohibited", "mux_client_request_session"}

func sessionRefused(stderr string) bool {
	for _, w := range sessionRefuses {
		if strings.Contains(stderr, w) {
			return true
		}
	}
	return false
}

func (s *SSH) run(ctx context.Context, remEnv string, t remenv.Target, shared bool, stdin io.Reader, remote ...string) (out []byte, own, theirs string, read int64, err error) {
	c, done, said, err := s.commandLogged(ctx, remEnv, t, shared, remote...)
	if err != nil {
		return nil, "", "", 0, err
	}
	defer done()
	ob := &cappedBuffer{max: maxOut}
	errb := &cappedBuffer{max: maxSaid}
	cr := &countingReader{r: stdin}
	if stdin != nil {
		c.Stdin = cr
	}
	c.Stdout, c.Stderr = ob, errb
	c.WaitDelay = pipesWait
	err = c.Run()
	if errors.Is(err, exec.ErrWaitDelay) {
		err = nil
	}
	return ob.Bytes(), said(), errb.String(), cr.n, err
}

const pipesWait = 2 * time.Second

func stopped(ctx context.Context, own string) *ConnectError {
	e := &ConnectError{Sentence: "bento stopped ssh before it answered", Output: strings.TrimSpace(own)}
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		e.Sentence = "ssh didn't answer in the time bento gives it"
	}
	return e
}

type countingReader struct {
	r io.Reader
	n int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

func (s *SSH) Close(ctx context.Context, t remenv.Target) error {
	if s.sharedDir() == "" || t.Validate() != nil {
		return nil
	}
	prog := s.Program
	if prog == "" {
		prog = "ssh"
	}
	dir := s.sharedDir()
	if dir == "" {
		return nil
	}
	args := append(append([]string{}, remenv.Shared(dir)...), "-O", "exit")
	if t.Port != 0 {
		args = append(args, "-p", strconv.Itoa(t.Port))
	}
	args = append(args, "--", t.Dest)
	_ = exec.CommandContext(ctx, prog, args...).Run()
	return nil
}

func (s *SSH) sharedDir() string {
	s.shareMu.Lock()
	defer s.shareMu.Unlock()
	if s.sharedNo || s.ControlBase == "" || s.Files == nil {
		return ""
	}
	if s.shared == nil {
		f, err := makePrivate(s.Files, s.ControlBase, "bento-h-")
		if err != nil {
			s.sharedNo = true
			return ""
		}
		s.shared = f
	}
	if !s.shared.still(s.Files) || len(s.shared.path) > 104-1-40-17-1 {
		s.sharedNo = true
		return ""
	}
	return s.shared.path
}

func (s *SSH) TerminalArgs(t remenv.Target) ([]string, error) {
	if err := t.Validate(); err != nil {
		return nil, err
	}
	a := remenv.Args(t, s.sharedDir())
	i := len(a) - 2
	return append(append(append([]string{}, a[:i]...), "-t"), a[i:]...), nil
}

func (s *SSH) home() string {
	if s.Files == nil {
		return ""
	}
	h, _ := s.Files.UserHomeDir()
	return h
}
