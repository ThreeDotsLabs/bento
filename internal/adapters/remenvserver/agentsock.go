package remenvserver

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
)

const agentSocketsName = "sockets"

const agentSocketTail = len("/model-4294967295/m.sock")

func agentSocketsDir(home string) string {
	dir := filepath.Join(StateDir(home), agentSocketsName)
	if len(dir)+agentSocketTail <= maxSocketPath {
		return dir
	}
	if rt := os.Getenv("XDG_RUNTIME_DIR"); rt != "" {
		return filepath.Join(rt, "bento", agentSocketsName)
	}
	return dir
}

func (s *Server) agentSocket(kind, name string, uid uint32) (net.Listener, string, func(), error) {
	root := agentSocketsDir(s.Home)
	if err := privateDir(root); err != nil {
		return nil, "", nil, err
	}
	dir, err := os.MkdirTemp(root, kind+"-")
	if err != nil {
		return nil, "", nil, err
	}
	p := filepath.Join(dir, name)
	ln, err := net.Listen("unix", p)
	if err != nil {
		_ = os.RemoveAll(dir)
		if len(p) > maxSocketPath {
			return nil, "", nil, fmt.Errorf("%s is too long a path for a socket file (%d bytes): the account's home is too deep, and this session has no runtime folder to make it in", p, len(p))
		}
		return nil, "", nil, err
	}
	var once sync.Once
	remove := func() {
		once.Do(func() {
			s.socks.forget(p)
			_ = ln.Close()
			_ = os.RemoveAll(dir)
		})
	}
	s.socks.keep(p, &liveSock{kind: kind, ln: ln, uid: uid, dir: dir})
	if err := os.Chmod(p, 0o600); err != nil {
		remove()
		return nil, "", nil, err
	}
	if err := letUserAt(uid, p, "rw"); err != nil {
		remove()
		return nil, "", nil, err
	}
	return ln, p, remove, nil
}

func sweepAgentSockets(home string) {
	_ = os.RemoveAll(agentSocketsDir(home))
}

var oldAgentFolder = regexp.MustCompile(`^bento-(agent|hooks|model)-[0-9]+$`)

func sweepOldAgentFolders() {
	tmp := os.TempDir()
	entries, err := os.ReadDir(tmp)
	if err != nil {
		return
	}
	me := os.Getuid()
	for _, e := range entries {
		if !e.IsDir() || !oldAgentFolder.MatchString(e.Name()) {
			continue
		}
		p := filepath.Join(tmp, e.Name())
		if info, err := os.Lstat(p); err == nil && info.IsDir() && ownerUID(info) == me {
			_ = os.RemoveAll(p)
		}
	}
}

type liveSock struct {
	kind   string
	ln     net.Listener
	uid    uint32
	dir    string
	term   string
	state  any
	device string
}

type liveSocks struct {
	mu sync.Mutex
	m  map[string]*liveSock
}

func (l *liveSocks) keep(p string, s *liveSock) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.m == nil {
		l.m = map[string]*liveSock{}
	}
	l.m[p] = s
}

func (l *liveSocks) belong(term string, paths ...string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, p := range paths {
		if s := l.m[p]; s != nil {
			s.term = term
		}
	}
}

func (l *liveSocks) of(term string) map[string]*liveSock {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := map[string]*liveSock{}
	for p, s := range l.m {
		if s.term == term {
			out[p] = s
		}
	}
	return out
}

func (l *liveSocks) forget(p string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.m, p)
}

func (l *liveSocks) get(p string) (*liveSock, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	s, ok := l.m[p]
	return s, ok
}

func (l *liveSocks) hold(p string, state any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if s := l.m[p]; s != nil {
		s.state = state
	}
}

func (l *liveSocks) starting() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, s := range l.m {
		if s.kind == "start" {
			return true
		}
	}
	return false
}

func mountSrc(args []string, dst string) string {
	for i, a := range args {
		if a != "--mount" || i+1 == len(args) {
			continue
		}
		var src, to string
		for _, kv := range strings.Split(args[i+1], ",") {
			if v, ok := strings.CutPrefix(kv, "src="); ok {
				src = v
			}
			if v, ok := strings.CutPrefix(kv, "dst="); ok {
				to = v
			}
		}
		if to == dst {
			return src
		}
	}
	return ""
}
