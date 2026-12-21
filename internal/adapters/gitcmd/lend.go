package gitcmd

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

const codeVar = "BENTO_GITHUB_CODE"

const LendCommand = "git-credential-lend"

const codeFor = 10 * time.Minute

var lendProgram struct {
	mu   sync.Mutex
	path string
}

func SetLendProgram(path string) {
	lendProgram.mu.Lock()
	defer lendProgram.mu.Unlock()
	lendProgram.path = path
}

func lendProgramPath() string {
	lendProgram.mu.Lock()
	defer lendProgram.mu.Unlock()
	return lendProgram.path
}

type codes struct {
	mu   sync.Mutex
	open map[string]openCode
}

type openCode struct {
	token string
	until time.Time
}

func (c *codes) issue(token string, now time.Time) string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	code := hex.EncodeToString(b)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.open == nil {
		c.open = map[string]openCode{}
	}
	for k, o := range c.open {
		if now.After(o.until) {
			delete(c.open, k)
		}
	}
	c.open[code] = openCode{token: token, until: now.Add(codeFor)}
	return code
}

func (c *codes) trade(code string, now time.Time) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	o, ok := c.open[code]
	if !ok {
		return "", false
	}
	delete(c.open, code)
	if now.After(o.until) {
		return "", false
	}
	return o.token, true
}

type lendServer struct {
	path  string
	l     net.Listener
	codes codes
}

var lends struct {
	mu sync.Mutex
	s  *lendServer
}

func lendServerOf(fsys files.FS) (*lendServer, error) {
	lends.mu.Lock()
	defer lends.mu.Unlock()
	if lends.s != nil {
		return lends.s, nil
	}
	dir, err := fsys.MkdirTemp(fsys.TempDir(), "bento-lend-")
	if err != nil {
		return nil, err
	}
	if err := fsys.Chmod(dir, 0o700); err != nil {
		_ = fsys.Remove(dir)
		return nil, err
	}
	p := filepath.Join(dir, "s")
	l, err := net.Listen("unix", p)
	if err != nil {
		_ = fsys.Remove(dir)
		return nil, err
	}
	s := &lendServer{path: p, l: l}
	crash.Go("git: lend", s.serve)
	lends.s = s
	return s, nil
}

func (s *lendServer) serve() {
	for {
		c, err := s.l.Accept()
		if err != nil {
			return
		}
		crash.Go("git: lend", func() { s.answer(c) })
	}
}

func (s *lendServer) answer(c net.Conn) {
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(10 * time.Second))
	line, err := bufio.NewReader(io.LimitReader(c, 256)).ReadString('\n')
	if err != nil {
		return
	}
	token, _ := s.codes.trade(strings.TrimSpace(line), time.Now())
	_, _ = io.WriteString(c, token+"\n")
}

var lendHelper = socketHelper

func socketHelper(fsys files.FS, token string) (helper string, env []string, ok bool) {
	program := lendProgramPath()
	if program == "" {
		return "", nil, false
	}
	s, err := lendServerOf(fsys)
	if err != nil {
		return "", nil, false
	}
	code := s.codes.issue(token, time.Now())
	return "!" + shellWord(program) + " " + LendCommand + " " + shellWord(s.path), []string{codeVar + "=" + code}, true
}

func shellWord(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

const spentWords = "bento: bento's GitHub sign-in works once per push, and this push already used it. For Git LFS or a hook to sign in to github.com, give git its own sign-in: run gh auth setup-git."

func LentSpent(out string) bool { return strings.Contains(out, spentWords) }

func LendMain(args []string, env func(string) string, in io.Reader, out, errOut io.Writer) int {
	asked := readCredentialAsk(in)
	if len(args) != 2 || args[1] != "get" {
		return 0
	}
	if asked["protocol"] != "https" || !strings.EqualFold(asked["host"], LentHost) {
		return 0
	}
	code := env(codeVar)
	if code == "" {
		return 0
	}
	c, err := net.DialTimeout("unix", args[0], 10*time.Second)
	if err != nil {
		fmt.Fprintln(errOut, "bento: bento's GitHub sign-in can't be reached; bento may have quit.")
		return 0
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(10 * time.Second))
	if _, err := io.WriteString(c, code+"\n"); err != nil {
		return 0
	}
	line, err := bufio.NewReader(io.LimitReader(c, 64<<10)).ReadString('\n')
	token := strings.TrimSpace(line)
	if err != nil || token == "" {
		fmt.Fprintln(errOut, spentWords)
		return 0
	}
	fmt.Fprintf(out, "username=x-access-token\npassword=%s\n", token)
	return 0
}

func readCredentialAsk(in io.Reader) map[string]string {
	asked := map[string]string{}
	sc := bufio.NewScanner(io.LimitReader(in, 64<<10))
	for sc.Scan() {
		line := sc.Text()
		if line == "" {
			break
		}
		if k, v, ok := strings.Cut(line, "="); ok {
			asked[k] = v
		}
	}
	return asked
}
