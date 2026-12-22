package remenvserver

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

const handVersion = 1

const HandVersion = handVersion

type handState struct {
	Version     int               `json:"version"`
	InstallID   string            `json:"installId"`
	BootID      string            `json:"bootId"`
	Started     time.Time         `json:"started"`
	Listener    int               `json:"listener"`
	Terminals   []handTerm        `json:"terminals"`
	Agents      []handAgent       `json:"agents"`
	EndedTold   []endedTold       `json:"endedTold,omitempty"`
	Secrets     handSecrets       `json:"-"`
	Starts      map[string]string `json:"starts,omitempty"`
	DeviceNames map[string]string `json:"deviceNames,omitempty"`
	TakenBack   map[string]string `json:"takenBack,omitempty"`
	TakenBy     map[string]string `json:"takenBy,omitempty"`
	Usage       *handUsage        `json:"usage,omitempty"`
	Part        json.RawMessage   `json:"part,omitempty"`
}

type handSecrets struct {
	Keys []handKey         `json:"keys,omitempty"`
	Kept map[string][]byte `json:"kept,omitempty"`
	Part json.RawMessage   `json:"part,omitempty"`
}

type handTerm struct {
	ID              string         `json:"id"`
	FD              int            `json:"fd"`
	PID             int            `json:"pid"`
	Ring            []byte         `json:"ring"`
	Total           uint64         `json:"total"`
	Modes           []byte         `json:"modes,omitempty"`
	Exited          bool           `json:"exited,omitempty"`
	Code            int            `json:"code,omitempty"`
	Typed           []string       `json:"typed,omitempty"`
	ReapedElsewhere bool           `json:"reapedElsewhere,omitempty"`
	Unseen          bool           `json:"unseen,omitempty"`
	StartSize       [2]uint32      `json:"startSize,omitempty"`
	Sizes           []handTermSize `json:"sizes,omitempty"`
	Size            [2]uint32      `json:"size,omitempty"`
}

type handTermSize struct {
	Pos  uint64 `json:"pos"`
	Cols uint32 `json:"cols"`
	Rows uint32 `json:"rows"`
}

type handAgent struct {
	Term      string             `json:"term"`
	Name      string             `json:"name"`
	Docker    string             `json:"docker"`
	Cfg       string             `json:"cfg"`
	ModelPort uint32             `json:"modelPort"`
	NetPort   uint32             `json:"netPort,omitempty"`
	ToolsPort uint32             `json:"toolsPort,omitempty"`
	Agent     string             `json:"agent,omitempty"`
	Device    string             `json:"device,omitempty"`
	Status    string             `json:"status,omitempty"`
	Followed  bool               `json:"followed,omitempty"`
	Asks      *remenv.RelayState `json:"asks,omitempty"`
	Told      [][]byte           `json:"told,omitempty"`
	SignIn    string             `json:"signIn,omitempty"`
	UID       uint32             `json:"uid"`
	Wt        string             `json:"wt"`
	Common    string             `json:"common"`
	Image     string             `json:"image"`
	Socks     []handSock         `json:"socks"`
	Files     string             `json:"files,omitempty"`
	Shell     bool               `json:"shell,omitempty"`
}

type handSock struct {
	Kind   string          `json:"kind"`
	FD     int             `json:"fd"`
	Path   string          `json:"path"`
	Dir    string          `json:"dir"`
	UID    uint32          `json:"uid"`
	Device string          `json:"device,omitempty"`
	Extra  json.RawMessage `json:"extra,omitempty"`
}

type sockKind struct {
	hand  func(s *Server, ls *liveSock) (json.RawMessage, error)
	serve func(s *Server, ln net.Listener, hs handSock, a *handedAgent) (stop func(), state any, err error)
}

type handedAgent struct {
	term string
	hub  *agentHooks
}

var sockKinds = map[string]sockKind{
	"hooks": {serve: func(s *Server, ln net.Listener, hs handSock, a *handedAgent) (func(), any, error) {
		go s.acceptHooks(ln, hs.UID, a.hub)
		return func() {}, nil, nil
	}},
	"model": {
		hand: func(_ *Server, ls *liveSock) (json.RawMessage, error) {
			route, _ := ls.state.(modelRoute)
			return handOfRoute(route)
		},
		serve: func(s *Server, ln net.Listener, hs handSock, _ *handedAgent) (func(), any, error) {
			route, err := routeOf(hs.Extra)
			if err != nil {
				return nil, nil, err
			}
			return s.serveModel(ln, hs.UID, hs.Device, route), route, nil
		},
	},
	"tools": {serve: func(s *Server, ln net.Listener, hs handSock, a *handedAgent) (func(), any, error) {
		hub := &agentTools{conns: make(chan net.Conn), done: make(chan struct{})}
		go s.acceptTools(ln, hs.UID, hub)
		s.mu.Lock()
		if s.tools == nil {
			s.tools = map[string]*agentTools{}
		}
		s.tools[a.term] = hub
		s.mu.Unlock()
		return func() {
			hub.end()
			s.mu.Lock()
			delete(s.tools, a.term)
			s.mu.Unlock()
		}, hub, nil
	}},
	"control": {serve: func(s *Server, ln net.Listener, hs handSock, a *handedAgent) (func(), any, error) {
		hub := &agentTools{conns: make(chan net.Conn), done: make(chan struct{})}
		go s.acceptTools(ln, hs.UID, hub)
		s.mu.Lock()
		if s.control == nil {
			s.control = map[string]*agentTools{}
		}
		s.control[a.term] = hub
		s.mu.Unlock()
		return func() {
			hub.end()
			s.mu.Lock()
			delete(s.control, a.term)
			s.mu.Unlock()
		}, hub, nil
	}},
	"net": {
		hand: func(_ *Server, ls *liveSock) (json.RawMessage, error) {
			p, ok := ls.state.(*netProxy)
			if !ok {
				return nil, errors.New("its gate isn't known")
			}
			if p.opened == nil && p.opencode == nil {
				return json.Marshal(p.gate)
			}
			gate, err := json.Marshal(p.gate)
			if err != nil {
				return nil, err
			}
			hn := handNet{Gate: gate}
			if p.opened != nil {
				route, err := handOfRoute(p.opened.route)
				if err != nil {
					return nil, err
				}
				hn.Anthropic = &handOpened{Device: p.opened.device, Route: route}
			}
			if p.opencode != nil {
				hn.Opencode = &handOpencode{Device: p.opencode.device, Account: p.opencode.account}
			}
			return json.Marshal(hn)
		},
		serve: func(s *Server, ln net.Listener, hs handSock, a *handedAgent) (func(), any, error) {
			var hn handNet
			if err := json.Unmarshal(hs.Extra, &hn); err != nil || len(hn.Gate) == 0 {
				hn = handNet{Gate: hs.Extra}
			}
			var g remenv.NetGate
			if err := json.Unmarshal(hn.Gate, &g); err != nil {
				return nil, nil, fmt.Errorf("its network rule: %w", err)
			}
			report := newBlockedReport(a.hub)
			p := newNetProxy(g, report.add)
			if hn.Anthropic != nil {
				route, err := routeOf(hn.Anthropic.Route)
				if err != nil {
					return nil, nil, err
				}
				ca, _, err := s.agentCA()
				if err != nil {
					return nil, nil, err
				}
				p.ca, p.opened = ca, s.openedFor(hn.Anthropic.Device, route)
			}
			if hn.Opencode != nil {
				ca, _, err := s.agentCA()
				if err != nil {
					return nil, nil, err
				}
				p.ca, p.opencode = ca, &opencodeOpened{s: s, device: hn.Opencode.Device, account: hn.Opencode.Account}
			}
			stop := p.serveOn(s, ln, hs.UID)
			return func() { report.stop(); stop() }, p, nil
		},
	},
}

type handNet struct {
	Gate      json.RawMessage `json:"gate"`
	Anthropic *handOpened     `json:"anthropic,omitempty"`
	Opencode  *handOpencode   `json:"opencode,omitempty"`
}

type handOpencode struct {
	Device  string `json:"device"`
	Account string `json:"account"`
}

type handOpened struct {
	Device string          `json:"device"`
	Route  json.RawMessage `json:"route,omitempty"`
}

type handAccount struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Agent  string `json:"agent,omitempty"`
	Opus   string `json:"opus,omitempty"`
	Sonnet string `json:"sonnet,omitempty"`
	Haiku  string `json:"haiku,omitempty"`
}

type handKey struct {
	Device      string    `json:"device"`
	Account     string    `json:"account"`
	Kind        string    `json:"kind"`
	Agent       string    `json:"agent,omitempty"`
	Key         string    `json:"key"`
	Gateway     string    `json:"gateway,omitempty"`
	Refresh     string    `json:"refresh,omitempty"`
	IDToken     string    `json:"idToken,omitempty"`
	AccountID   string    `json:"accountId,omitempty"`
	LastRefresh time.Time `json:"lastRefresh,omitzero"`
	Expires     time.Time `json:"expires,omitzero"`
}

type handing struct {
	state   handState
	fds     []int
	pauses  map[*terminal]*pumpPause
	forks   bool
	srv     *Server
	secrets bool
	part    *Frozen
	execMu  sync.Mutex
	gaveUp  bool
	answers *modelAnswers
	exitsTo []*terminal
}

func (h *handing) takeSecrets() error {
	if h.secrets || h.srv == nil {
		return nil
	}
	s := h.srv
	for deadline := time.Now().Add(renewWait); !s.keys.renewing.TryLock(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			return fmt.Errorf("a ChatGPT sign-in's renewal at OpenAI didn't end in %s: the update in place waits for its next try", renewWait)
		}
	}
	s.keys.mu.Lock()
	h.secrets = true
	h.state.Secrets = handSecrets{Kept: h.state.Secrets.Kept}
	for dev, accs := range s.keys.by {
		for acc, k := range accs {
			hk := handKey{Device: dev, Account: acc, Kind: k.kind, Agent: k.agent, Key: k.key,
				Refresh: k.refresh, IDToken: k.idToken, AccountID: k.accountID, LastRefresh: k.lastRefresh, Expires: k.expires}
			if k.gateway != nil {
				hk.Gateway = k.gateway.String()
			}
			h.state.Secrets.Keys = append(h.state.Secrets.Keys, hk)
		}
	}
	if h.part != nil {
		h.state.Secrets.Part = h.part.Secrets
	}
	return nil
}

var renewWait = 35 * time.Second

func (h *handing) letSecrets() {
	if h.secrets {
		h.secrets = false
		h.srv.keys.mu.Unlock()
		h.srv.keys.renewing.Unlock()
	}
}

func (h *handing) resume() {
	if h.answers != nil {
		h.answers.release()
	}
	for _, t := range h.exitsTo {
		t.exitsTo.Store(nil)
	}
	for t, p := range h.pauses {
		t.release(p, true)
	}
	if h.part != nil && h.part.Resume != nil {
		h.part.Resume()
	}
	h.close()
}

func (h *handing) end() {
	for t, p := range h.pauses {
		t.release(p, false)
	}
	h.letForks()
	h.letSecrets()
}

func (h *handing) close() {
	for _, fd := range h.fds {
		_ = unix.Close(fd)
	}
	h.fds = nil
	h.letForks()
	h.letSecrets()
}

func (h *handing) holdForks() {
	syscall.ForkLock.Lock()
	h.forks = true
}

func (h *handing) letForks() {
	if h.forks {
		h.forks = false
		syscall.ForkLock.Unlock()
	}
}

func dupOf(c syscall.Conn) (int, error) {
	rc, err := c.SyscallConn()
	if err != nil {
		return -1, err
	}
	fd := -1
	var derr error
	if err := rc.Control(func(u uintptr) { fd, derr = unix.Dup(int(u)) }); err != nil {
		return -1, err
	}
	return fd, derr
}

var errStarting = errors.New("an agent is starting there: update again in a minute")

func (s *Server) freeze() (*handing, error) { return s.freezeFor(false) }

type SuccessorPart interface {
	FreezeForSuccessor() (Frozen, error)
}

func (s *Server) freezeFor(successor bool) (*handing, error) {
	if s.socks.starting() || s.starts.running() {
		return nil, errStarting
	}
	if streaming, ok := s.answers.drain(drainWait, s.Log); !ok {
		return nil, fmt.Errorf("agents' model answers were still streaming after %s (%s): the server updates later, nothing was cut", drainWait, strings.Join(streaming, ", "))
	}
	if s.socks.starting() || s.starts.running() {
		s.answers.release()
		return nil, errStarting
	}
	s.mu.Lock()
	ln := s.listener
	s.mu.Unlock()
	if ln == nil {
		s.answers.release()
		return nil, errors.New("this server listens on no socket it can hand over")
	}
	h := &handing{pauses: map[*terminal]*pumpPause{}, state: handState{Version: handVersion, InstallID: s.installID, BootID: s.bootID, Started: s.started}, answers: &s.answers}
	fail := func(err error) (*handing, error) {
		h.resume()
		return nil, err
	}
	sc, ok := ln.(syscall.Conn)
	if !ok {
		return fail(errors.New("its socket can't be handed over"))
	}
	h.holdForks()
	fd, err := dupOf(sc)
	if err != nil {
		return fail(fmt.Errorf("its socket: %w", err))
	}
	h.fds = append(h.fds, fd)
	h.state.Listener = fd
	if s.HandPart != nil {
		freeze := s.HandPart.Freeze
		if sp, ok := s.HandPart.(SuccessorPart); ok && successor {
			freeze = sp.FreezeForSuccessor
		}
		part, err := freeze()
		if err != nil {
			return fail(err)
		}
		h.part = &part
		h.fds = append(h.fds, part.FDs...)
		h.state.Part = part.State
	}

	ts := s.terms()
	ts.mu.Lock()
	terms := make([]*terminal, 0, len(ts.m))
	for _, t := range ts.m {
		terms = append(terms, t)
	}
	ts.mu.Unlock()
	for _, t := range terms {
		ht := handTerm{ID: t.id, FD: -1}
		if done, code := t.exited(); done {
			ht.Exited, ht.Code = true, code
		} else if t.removalPending() {
			t.mu.Lock()
			ht.Exited, ht.Code = true, t.code
			t.mu.Unlock()
		} else {
			p, ok := t.hold()
			if !ok {
				return fail(fmt.Errorf("terminal %s couldn't be held for the hand-over", t.id))
			}
			h.pauses[t] = p
			fd, err := dupOf(t.pty)
			if err != nil {
				return fail(fmt.Errorf("terminal %s: %w", t.id, err))
			}
			h.fds = append(h.fds, fd)
			ht.FD, ht.PID = fd, t.proc.Pid
			ht.ReapedElsewhere = t.reapedElsewhere
			if successor && !t.reapedElsewhere {
				ht.ReapedElsewhere = true
				dir := filepath.Join(s.stateDir(), ExitsDirName)
				t.exitsTo.Store(&dir)
				h.exitsTo = append(h.exitsTo, t)
			}
		}
		t.sizeMu.Lock()
		ht.Size = t.size
		t.sizeMu.Unlock()
		t.mu.Lock()
		ht.Total = t.total
		ht.Unseen = t.unseen
		ht.Modes = t.gone.replay()
		ht.StartSize = t.startSize
		if len(t.sizes) > 0 {
			ht.Sizes = make([]handTermSize, len(t.sizes))
			for i, sz := range t.sizes {
				ht.Sizes[i] = handTermSize{Pos: sz.pos, Cols: sz.cols, Rows: sz.rows}
			}
		}
		ring := make([]byte, readChunk)
		var all []byte
		for pos := t.ringStart(); pos < t.total; {
			n := int(min(t.total-pos, uint64(len(ring))))
			from := int(pos % ringSize)
			k := copy(ring[:n], t.ring[from:])
			copy(ring[k:n], t.ring)
			all = append(all, ring[:n]...)
			pos += uint64(n)
		}
		t.mu.Unlock()
		ht.Ring = all
		t.typing.Lock()
		ht.Typed = slices.Clone(t.typed.ids)
		t.typing.Unlock()
		h.state.Terminals = append(h.state.Terminals, ht)
		t.mu.Lock()
		if len(t.appKept) > 0 {
			if h.state.Secrets.Kept == nil {
				h.state.Secrets.Kept = map[string][]byte{}
			}
			h.state.Secrets.Kept[t.id] = slices.Clone(t.appKept)
		}
		t.mu.Unlock()
	}

	s.mu.Lock()
	containers := make(map[string]agentContainer, len(s.containers))
	for id, c := range s.containers {
		containers[id] = c
	}
	hubs := maps.Clone(s.hooks)
	names := make(map[string]string, len(s.deviceNames))
	for k, v := range s.deviceNames {
		names[k] = v
	}
	taken, takenBy := maps.Clone(s.takenBack), maps.Clone(s.takenBy)
	s.mu.Unlock()
	h.state.DeviceNames = names
	h.state.TakenBack, h.state.TakenBy = taken, takenBy
	h.state.Usage = s.usage.hand()
	h.state.EndedTold = s.handEndedTold()
	for id, c := range containers {
		a := handAgent{Term: id, Name: c.name, Docker: c.docker, Cfg: c.cfg, ModelPort: c.modelPort, NetPort: c.netPort, ToolsPort: c.toolsPort, Agent: c.agent,
			Device: c.device, UID: c.uid, Wt: c.wt, Common: c.common, Image: c.image, SignIn: c.signIn, Files: c.files, Shell: c.shell}
		if hub := hubs[id]; hub != nil {
			a.Status = hub.statusNow()
			hub.mu.Lock()
			a.Followed = hub.followed
			hub.mu.Unlock()
			a.Told = hub.handTold()
			if st := hub.relay.State(); len(st.Asks)+len(st.Queued)+len(st.Done) > 0 {
				a.Asks = &st
			}
		}
		for path, ls := range s.socks.of(id) {
			kind, ok := sockKinds[ls.kind]
			if !ok {
				return fail(fmt.Errorf("agent %s's %s socket can't be handed over", id, ls.kind))
			}
			hs := handSock{Kind: ls.kind, Path: path, Dir: ls.dir, UID: ls.uid, Device: ls.device}
			if kind.hand != nil {
				extra, err := kind.hand(s, ls)
				if err != nil {
					return fail(fmt.Errorf("agent %s's %s socket: %w", id, ls.kind, err))
				}
				hs.Extra = extra
			}
			sc, ok := ls.ln.(syscall.Conn)
			if !ok {
				return fail(fmt.Errorf("agent %s's %s socket can't be handed over", id, ls.kind))
			}
			fd, err := dupOf(sc)
			if err != nil {
				return fail(fmt.Errorf("agent %s's %s socket: %w", id, ls.kind, err))
			}
			h.fds = append(h.fds, fd)
			hs.FD = fd
			a.Socks = append(a.Socks, hs)
		}
		h.state.Agents = append(h.state.Agents, a)
	}

	h.srv = s
	h.state.Starts = s.starts.done()
	return h, nil
}

var handExec = execHandOver

var errHandedInProcess = errors.New("handed over in this process")

func (s *Server) handOver(program, sum string) error {
	f, err := s.checkNext(program, sum)
	if err != nil {
		return err
	}
	defer f.Close()
	h, err := s.freeze()
	if err != nil {
		return err
	}
	s.Log.Printf("handing over to %s (revision %d)", program, revisionOf(program))
	err = s.execWithin(h, program, func() error { return handExec(f, program, h) })
	if errors.Is(err, errHandedInProcess) {
		return nil
	}
	h.resume()
	s.Log.Printf("the hand-over failed, serving on: %v", err)
	return fmt.Errorf("revision %d didn't take over, revision %d serves on: %w", revisionOf(program), s.Revision, err)
}

func (s *Server) checkNext(program, sum string) (*os.File, error) {
	if !sha256Re.MatchString(sum) {
		return nil, errors.New("the next program's SHA-256 is 64 hex digits")
	}
	clean := filepath.Clean(program)
	rev := revisionOf(clean)
	own := clean == program && (clean == filepath.Join(s.Home, remenv.ProgramPath(rev)) ||
		clean == filepath.Join(sessionServerRoot(), "r"+strconv.FormatUint(rev, 10), remenv.ProgramName))
	if !own || rev == 0 {
		return nil, fmt.Errorf("%s is no program of bento's server in this account", program)
	}
	switch {
	case rev < s.Revision:
		return nil, fmt.Errorf("%s is no revision after %d", program, s.Revision)
	case rev == s.Revision && (s.sum == "" || s.sum == sum):
		return nil, fmt.Errorf("%s is no revision after %d, nor another build of it", program, s.Revision)
	}
	f, err := os.Open(clean)
	if err != nil {
		return nil, err
	}
	fi, err := f.Stat()
	if err != nil || !fi.Mode().IsRegular() || fi.Mode().Perm()&0o022 != 0 {
		_ = f.Close()
		return nil, fmt.Errorf("%s is no program of the account's alone", program)
	}
	if st, ok := fi.Sys().(*syscall.Stat_t); !ok || int(st.Uid) != os.Getuid() {
		_ = f.Close()
		return nil, fmt.Errorf("%s isn't this account's", program)
	}
	hash := sha256.New()
	if _, err := io.Copy(hash, f); err != nil {
		_ = f.Close()
		return nil, err
	}
	if hex.EncodeToString(hash.Sum(nil)) != sum {
		_ = f.Close()
		return nil, fmt.Errorf("%s has another sum than the one this Mac sent: nothing was handed over", program)
	}
	return f, nil
}

func handArgs(program string, stateFD, secretsFD int) []string {
	return []string{program, "serve", "--handover", strconv.Itoa(stateFD), strconv.Itoa(secretsFD)}
}

func handBytes(h *handing) (state, secrets []byte, err error) {
	if err := h.takeSecrets(); err != nil {
		return nil, nil, err
	}
	if state, err = json.Marshal(h.state); err != nil {
		return nil, nil, err
	}
	secrets, err = json.Marshal(h.state.Secrets)
	return state, secrets, err
}

const maxSecrets = 128 << 10

func readSecrets(fd int, limit int64) (handSecrets, error) {
	f := os.NewFile(uintptr(fd), "handover-secrets")
	if f == nil {
		return handSecrets{}, errors.New("no hand-over secrets")
	}
	defer f.Close()
	var sec handSecrets
	if err := json.NewDecoder(io.LimitReader(f, limit)).Decode(&sec); err != nil {
		return handSecrets{}, fmt.Errorf("reading the sign-ins the server before handed over: %w", err)
	}
	return sec, nil
}

func writeAllNow(fd int, b []byte) error {
	if err := unix.SetNonblock(fd, true); err != nil {
		return err
	}
	for off := 0; off < len(b); {
		n, err := unix.Write(fd, b[off:])
		if err != nil {
			return err
		}
		off += n
	}
	return nil
}

func handEnv() []string {
	var out []string
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "LISTEN_") {
			continue
		}
		out = append(out, kv)
	}
	return out
}

func Resume(home string, rev uint64, program string, stateFD, secretsFD int, lg *log.Logger) (*Server, net.Listener, error) {
	st, err := readHanded(stateFD, secretsFD, maxSecrets)
	if err != nil {
		return nil, nil, err
	}
	s := &Server{Home: home, Revision: rev, Program: program, Log: lg}
	l, err := s.resume(st)
	if err != nil {
		return nil, nil, err
	}
	return s, l, nil
}

func ResumeHelper(s *Server, stateFD, secretsFD int) (net.Listener, error) {
	st, err := readHanded(stateFD, secretsFD, maxHelperSecrets)
	if err != nil {
		return nil, err
	}
	return s.resume(st)
}

func (s *Server) resume(st handState) (net.Listener, error) {
	if st.Version != handVersion {
		return nil, fmt.Errorf("the server before handed over in a shape this revision doesn't read (%d)", st.Version)
	}
	if s.Log == nil {
		s.Log = log.New(io.Discard, "", 0)
	}
	if err := s.openHanded(st); err != nil {
		return nil, err
	}
	lf := os.NewFile(uintptr(st.Listener), "bento-server.sock")
	inner, err := net.FileListener(lf)
	_ = lf.Close()
	if err != nil {
		return nil, fmt.Errorf("its socket: %w", err)
	}
	l := &peerListener{Listener: inner, uid: os.Getuid()}

	for _, k := range st.Secrets.Keys {
		h := secret{kind: k.Kind, agent: cmpOr(k.Agent, "claude"), key: k.Key,
			refresh: k.Refresh, idToken: k.IDToken, accountID: k.AccountID, lastRefresh: k.LastRefresh, expires: k.Expires}
		if k.Gateway != "" {
			u, err := remenv.CheckGatewayURL(k.Gateway)
			if err != nil {
				continue
			}
			h.gateway = u
		}
		_ = s.keys.put(k.Device, k.Account, h)
		if h.kind == remenv.KeyChatGPT || h.kind == remenv.KeyOpencode {
			s.startRenewing()
		}
	}
	s.mu.Lock()
	s.deviceNames = st.DeviceNames
	s.takenBack, s.takenBy = st.TakenBack, st.TakenBy
	s.handedPart, s.handedPartSecrets = st.Part, st.Secrets.Part
	s.mu.Unlock()
	s.usage.restore(st.Usage)

	ts := s.terms()
	terms := map[string]*terminal{}
	for _, ht := range st.Terminals {
		t := newTerminal(ht.ID)
		t.typed.ids = slices.Clone(ht.Typed)
		t.appKept = st.Secrets.Kept[ht.ID]
		t.total = ht.Total - uint64(len(ht.Ring))
		t.unseen = ht.Unseen
		t.gone.scan(ht.Modes)
		t.modes.scan(ht.Modes)
		if len(ht.Ring) > 0 {
			t.feed(ht.Ring)
		}
		t.startSize = ht.StartSize
		if len(ht.Sizes) > 0 {
			t.sizes = make([]termSize, len(ht.Sizes))
			for i, sz := range ht.Sizes {
				t.sizes[i] = termSize{pos: sz.Pos, cols: sz.Cols, rows: sz.Rows}
			}
		}
		t.size = ht.Size
		if ht.Exited || ht.FD < 0 {
			t.code = ht.Code
			close(t.done)
		} else {
			unix.CloseOnExec(ht.FD)
			t.pty = os.NewFile(uintptr(ht.FD), "pty")
			if t.startSize == [2]uint32{} {
				if sz := getSize(t.pty); sz != [2]uint32{} {
					t.startSize = sz
					if t.size == [2]uint32{} {
						t.size = sz
					}
				}
			}
			p, err := os.FindProcess(ht.PID)
			if err != nil {
				return nil, err
			}
			t.proc = p
			if ht.ReapedElsewhere {
				t.reapedElsewhere, t.exitsDir = true, filepath.Join(s.stateDir(), ExitsDirName)
			}
			s.sayEnd(t, "this server took it over")
			s.rememberEnd(t)
			go t.pump(s)
		}
		ts.mu.Lock()
		ts.m[t.id] = t
		ts.mu.Unlock()
		terms[t.id] = t
	}

	for _, a := range st.Agents {
		var stops []func()
		c := agentContainer{name: a.Name, docker: a.Docker, cfg: a.Cfg, modelPort: a.ModelPort, netPort: a.NetPort, toolsPort: a.ToolsPort, agent: a.Agent,
			device: a.Device, uid: a.UID, wt: a.Wt, common: a.Common, image: a.Image, signIn: a.SignIn, files: s.ownStartFiles(a.Files), shell: a.Shell}
		ha := &handedAgent{term: a.Term, hub: s.newHub(a.Device)}
		ha.hub.status, ha.hub.relayed, ha.hub.followed = a.Status, a.Agent == agentOpencode, a.Followed
		for _, raw := range a.Told {
			ha.hub.keepRaw(raw)
		}
		if a.Asks != nil {
			ha.hub.relay.Restore(*a.Asks)
		}
		for _, hs := range a.Socks {
			kind, ok := sockKinds[hs.Kind]
			if !ok {
				return nil, fmt.Errorf("the server before handed over a %s socket this revision doesn't serve", hs.Kind)
			}
			ln, err := fileListener(hs.FD, hs.Path)
			if err != nil {
				return nil, err
			}
			stop, state, err := kind.serve(s, ln, hs, ha)
			if err != nil {
				return nil, err
			}
			s.socks.keep(hs.Path, &liveSock{kind: hs.Kind, ln: ln, uid: hs.UID, dir: hs.Dir, device: hs.Device, term: a.Term, state: state})
			path, dir := hs.Path, hs.Dir
			stops = append(stops, func() { stop(); s.socks.forget(path); _ = ln.Close(); _ = os.RemoveAll(dir) })
		}
		s.mu.Lock()
		if s.hooks == nil {
			s.hooks = map[string]*agentHooks{}
		}
		s.hooks[a.Term] = ha.hub
		if s.containers == nil {
			s.containers = map[string]agentContainer{}
		}
		s.containers[a.Term] = c
		s.mu.Unlock()
		if t := terms[a.Term]; t != nil {
			if c.name != "" {
				s.endsWithContainer(t, c.docker, c.name)
			}
			go s.endHanded(t, c, stops)
		}
	}
	s.starts.took(st.Starts)
	s.takeEndedTold(st.EndedTold)
	s.Log.Printf("took over from the server before: %d terminals, %d agents, %d keys", len(st.Terminals), len(st.Agents), len(st.Secrets.Keys))
	return l, nil
}

func (s *Server) endHanded(t *terminal, c agentContainer, stops []func()) {
	defer s.recovered("agent "+t.id+"'s end", nil)
	<-t.done
	for _, stop := range stops {
		stop()
	}
	s.starts.ended(t.id)
	s.dropHub(t.id)
	s.mu.Lock()
	delete(s.containers, t.id)
	s.mu.Unlock()
	if c.files != "" {
		_ = os.RemoveAll(c.files)
	}
	if c.image == "" {
		return
	}
	ctx := context.Background()
	for _, d := range []string{c.wt, c.common, c.cfg} {
		if d == "" {
			continue
		}
		if err := s.handBack(ctx, c.docker, c.image, d); err != nil {
			s.Log.Printf("handing %s back after an agent: %v", d, err)
		}
	}
}

func fileListener(fd int, name string) (net.Listener, error) {
	f := os.NewFile(uintptr(fd), name)
	defer f.Close()
	return net.FileListener(f)
}

func (s *Server) openHanded(st handState) error {
	dir := s.stateDir()
	if err := privateDir(dir); err != nil {
		return err
	}
	s.installID, s.bootID, s.started = st.InstallID, st.BootID, st.Started
	if s.Helper {
	} else if b, err := os.ReadFile(s.Program); err == nil {
		h := sha256.Sum256(b)
		s.sum = hex.EncodeToString(h[:])
	}
	return nil
}

func readHanded(stateFD, secretsFD int, limit int64) (handState, error) {
	f := os.NewFile(uintptr(stateFD), "handover")
	if f == nil {
		return handState{}, errors.New("no hand-over state")
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 1<<30))
	if err != nil {
		return handState{}, fmt.Errorf("reading what the server before handed over: %w", err)
	}
	var st handState
	if err := json.Unmarshal(b, &st); err != nil {
		return handState{}, fmt.Errorf("reading what the server before handed over: %w", err)
	}
	if secretsFD < 0 {
		if err := json.Unmarshal(b, &st.Secrets); err != nil {
			return handState{}, fmt.Errorf("reading what the server before handed over: %w", err)
		}
		return st, nil
	}
	sec, err := readSecrets(secretsFD, limit)
	if err != nil {
		return handState{}, err
	}
	st.Secrets = sec
	return st, nil
}

const HandedServeLimit = 30 * time.Second

func WatchServing(limit time.Duration, stuck func()) (serving func()) {
	t := time.AfterFunc(limit, stuck)
	return func() { t.Stop() }
}
