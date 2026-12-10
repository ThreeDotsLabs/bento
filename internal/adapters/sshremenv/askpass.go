package sshremenv

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/remenvserver"
	"github.com/ThreeDotsLabs/bento/internal/crash"
)

const (
	AskpassSocketEnv = "BENTO_ASKPASS_SOCKET"
	AskpassTokenEnv  = "BENTO_ASKPASS_TOKEN"
)

type askRequest struct {
	Token  string `json:"token"`
	Prompt string `json:"prompt"`
}

type askReply struct {
	Answer    string `json:"answer,omitempty"`
	Cancelled bool   `json:"cancelled,omitempty"`
}

type askpassServer struct {
	path string
	dir  string
	l    net.Listener
	peer func(net.Conn) bool
	mu   sync.Mutex
	runs map[string]askRun
}

type askRun struct {
	remEnv string
	asker  Asker
	ctx    context.Context
	stop   context.CancelFunc
}

func (s *SSH) askpass() (*askpassServer, error) {
	s.askMu.Lock()
	defer s.askMu.Unlock()
	if s.ask != nil {
		return s.ask, nil
	}
	dir, err := makePrivate(s.Files, s.ControlBase, "bento-ask-")
	if err != nil {
		if dir, err = makePrivate(s.Files, s.Files.TempDir(), "bento-ask-"); err != nil {
			return nil, err
		}
	}
	p := filepath.Join(dir.path, "a.sock")
	l, err := net.Listen("unix", p)
	if err != nil {
		return nil, err
	}
	if err := s.Files.Chmod(p, 0o600); err != nil {
		_ = l.Close()
		return nil, err
	}
	peer := s.peer
	if peer == nil {
		peer = peerIsUs
	}
	a := &askpassServer{path: p, dir: dir.path, l: l, peer: peer, runs: map[string]askRun{}}
	crash.Go("askpass", func() { a.serve() })
	s.ask = a
	return a, nil
}

func (a *askpassServer) open(remEnv string, asker Asker) (string, func()) {
	token := randomHex(16)
	ctx, stop := context.WithCancel(context.Background())
	a.mu.Lock()
	a.runs[token] = askRun{remEnv: remEnv, asker: asker, ctx: ctx, stop: stop}
	a.mu.Unlock()
	return token, func() {
		stop()
		a.mu.Lock()
		delete(a.runs, token)
		a.mu.Unlock()
	}
}

func (a *askpassServer) serve() {
	for {
		c, err := a.l.Accept()
		if err != nil {
			return
		}
		crash.Go("askpass", func() { a.answer(c) })
	}
}

func peerIsUs(c net.Conn) bool {
	uc, ok := c.(*net.UnixConn)
	if !ok {
		return false
	}
	uid, err := remenvserver.PeerUID(uc)
	return err == nil && uid == os.Getuid()
}

func (a *askpassServer) answer(c net.Conn) {
	defer c.Close()
	if !a.peer(c) {
		return
	}
	var req askRequest
	_ = c.SetReadDeadline(time.Now().Add(10 * time.Second))
	if err := json.NewDecoder(io.LimitReader(c, 64<<10)).Decode(&req); err != nil {
		return
	}
	_ = c.SetReadDeadline(time.Time{})
	a.mu.Lock()
	run, ok := a.runs[req.Token]
	a.mu.Unlock()
	reply := askReply{Cancelled: true}
	if ok {
		ans, err := run.asker.Ask(run.ctx, run.remEnv, req.Prompt)
		if err == nil {
			reply = askReply{Answer: ans}
		}
	}
	_ = json.NewEncoder(c).Encode(reply)
}

func (s *SSH) CloseAskpass() {
	s.askMu.Lock()
	defer s.askMu.Unlock()
	if s.ask != nil {
		_ = s.ask.l.Close()
		_ = s.Files.Remove(s.ask.path)
		_ = s.Files.Remove(s.ask.dir)
		s.ask = nil
	}
}

func AskpassMain(args []string, env func(string) string, out io.Writer) int {
	return askpassMain(args, env, out, peerIsUs)
}

func askpassMain(args []string, env func(string) string, out io.Writer, peer func(net.Conn) bool) int {
	sock, token := env(AskpassSocketEnv), env(AskpassTokenEnv)
	if sock == "" || token == "" {
		return 1
	}
	prompt := ""
	if len(args) > 0 {
		prompt = args[0]
	}
	c, err := net.Dial("unix", sock)
	if err != nil {
		return 1
	}
	defer c.Close()
	if !peer(c) {
		return 1
	}
	if err := json.NewEncoder(c).Encode(askRequest{Token: token, Prompt: prompt}); err != nil {
		return 1
	}
	var reply askReply
	if err := json.NewDecoder(bufio.NewReader(c)).Decode(&reply); err != nil || reply.Cancelled {
		return 1
	}
	fmt.Fprintln(out, reply.Answer)
	return 0
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
