package agentinit

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/said"
)

const SessionLine = "bento-session "

var SessionRe = regexp.MustCompile(`^ses_[A-Za-z0-9]{1,64}$`)

type Served struct {
	Cmd   *exec.Cmd
	Input io.WriteCloser
	Base  *url.URL
}

func Serve(program string, env []string, wait time.Duration) (*Served, error) {
	srv := exec.Command(program, "serve", "--stdio", "--port", "0")
	stderr := &tail{max: maxStderr}
	srv.Env, srv.Stderr = env, stderr
	stdin, err := srv.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := srv.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := srv.Start(); err != nil {
		return nil, fmt.Errorf("OpenCode's server didn't start: %w", err)
	}
	ended := make(chan struct{})
	base, err := address(out, wait, ended)
	if err != nil {
		_ = srv.Process.Kill()
		exit := srv.Wait()
		return nil, ServeFailed{Sentence: err.Error(), Stderr: stderr.String(), Exit: exit, Ended: errors.Is(err, errEnded)}
	}
	return &Served{Cmd: srv, Input: stdin, Base: base}, nil
}

type ServeFailed struct {
	Sentence string
	Stderr   string
	Exit     error
	Ended    bool
}

func (e ServeFailed) Error() string {
	if why := said.Why(e.Stderr); why != "" {
		return e.Sentence + " opencode said: " + why
	}
	if !e.Ended {
		return e.Sentence + " opencode said nothing."
	}
	if how := said.Of(e.Exit); strings.HasPrefix(how, "it ") {
		return e.Sentence + " opencode" + strings.TrimPrefix(how, "it") + " and said nothing."
	}
	return e.Sentence + " opencode said nothing."
}

const maxStderr = 16 << 10

type tail struct {
	mu  sync.Mutex
	b   []byte
	max int
}

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.b = append(t.b, p...)
	if len(t.b) > t.max {
		t.b = append([]byte(nil), t.b[len(t.b)-t.max:]...)
	}
	return len(p), nil
}

func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return string(t.b)
}

var errEnded = errors.New("OpenCode's server ended before it said where it listens.")

func Address(stdout io.Reader, wait time.Duration) (*url.URL, error) {
	return address(stdout, wait, nil)
}

func address(stdout io.Reader, wait time.Duration, ended chan struct{}) (*url.URL, error) {
	found := make(chan string, 1)
	go func() {
		r := bufio.NewReader(stdout)
		sent := false
		for {
			line, err := r.ReadString('\n')
			if !sent {
				var o struct {
					URL string `json:"url"`
				}
				if json.Unmarshal([]byte(strings.TrimSpace(line)), &o) == nil && o.URL != "" {
					found <- o.URL
					sent = true
				}
			}
			if err != nil {
				if !sent && ended != nil {
					close(ended)
				}
				return
			}
		}
	}()
	select {
	case u := <-found:
		p, err := url.Parse(u)
		if err != nil || p.Scheme != "http" || p.Hostname() != "127.0.0.1" && p.Hostname() != "localhost" {
			return nil, errors.New("OpenCode's server gave an address that isn't the container's own.")
		}
		return &url.URL{Scheme: "http", Host: p.Host}, nil
	case <-ended:
		return nil, errEnded
	case <-time.After(wait):
		return nil, fmt.Errorf("OpenCode's server didn't say where it listens in %s.", waitWords(wait))
	}
}

func waitWords(d time.Duration) string {
	d = d.Round(time.Second)
	switch {
	case d == time.Second:
		return "a second"
	case d == time.Minute:
		return "a minute"
	case d%time.Minute == 0:
		return fmt.Sprintf("%d minutes", int(d/time.Minute))
	}
	return fmt.Sprintf("%d seconds", int(d/time.Second))
}

func ControlConn(c net.Conn, br *bufio.Reader, target string, sessions chan<- string) {
	if head, _ := br.Peek(len(SessionLine)); bytes.Equal(head, []byte(SessionLine)) {
		line, err := br.ReadString('\n')
		id := strings.TrimSpace(strings.TrimPrefix(line, SessionLine))
		if err != nil || !SessionRe.MatchString(id) {
			_, _ = io.WriteString(c, "refused\n")
			return
		}
		select {
		case sessions <- id:
		default:
		}
		_, _ = io.WriteString(c, "ok\n")
		return
	}
	up, err := net.DialTimeout("tcp", target, 10*time.Second)
	if err != nil {
		return
	}
	defer up.Close()
	done := make(chan struct{})
	go func() {
		_, _ = io.Copy(up, br)
		if tc, ok := up.(*net.TCPConn); ok {
			_ = tc.CloseWrite()
		}
		close(done)
	}()
	_, _ = io.Copy(c, up)
	_ = c.Close()
	<-done
}

func ServeControl(ln net.Listener, target string, sessions chan<- string) {
	for {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		go func() {
			defer c.Close()
			ControlConn(c, bufio.NewReader(c), target, sessions)
		}()
	}
}

func Pipe(c net.Conn, in io.Reader, out io.Writer) {
	done := make(chan struct{})
	go func() {
		_, _ = io.Copy(out, c)
		close(done)
	}()
	_, _ = io.Copy(c, in)
	if uc, ok := c.(interface{ CloseWrite() error }); ok {
		_ = uc.CloseWrite()
	}
	<-done
}
