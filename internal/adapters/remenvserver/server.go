package remenvserver

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/ThreeDotsLabs/bento/internal/fswatch"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
)

type Server struct {
	containerRemoveLimit time.Duration
	containerRetryEvery  time.Duration
	sweepRetryEvery      time.Duration
	handBackFor          time.Duration
	closeGraceFor        time.Duration
	closeReapFor         time.Duration
	shellInteg           sync.Once
	shellIntegErr        error
	probeImages          sync.Mutex
	starts               startIDs
	selinux              selinuxCache
	Home                 string
	Revision             uint64
	Program              string
	Log                  *log.Logger
	Docker               DockerPins
	NewWatcher           func(roots []string) (fswatch.Source, error)

	installID string
	bootID    string
	started   time.Time
	sum       string

	ca          agentCA
	keys        keys
	usage       usageBook
	deviceNames map[string]string
	takenBack   map[string]string
	takenBy     map[string]string
	stop        context.CancelFunc
	answers     modelAnswers

	mu         sync.Mutex
	listener   net.Listener
	grpc       *grpc.Server
	conns      chan net.Conn
	terminals  *terminals
	socks      liveSocks
	dockerRoot dockerRoot
	roots      fileRoots
	hooks      map[string]*agentHooks
	told       *toldKeeper
	tools      map[string]*agentTools
	control    map[string]*agentTools
	containers map[string]agentContainer
	fileOwner  func(path string) (uint32, error)

	Helper                        bool
	Dir                           string
	clients                       atomic.Int64
	Relay                         func(c net.Conn, br *bufio.Reader, at *remenvv1.AttachRelay)
	HandPart                      HandPart
	HelperNext                    HelperNext
	Retired                       func(children map[int]string, exits string)
	retiredTo                     int
	Build                         string
	Serves                        []string
	Serving                       func()
	handedPart, handedPartSecrets json.RawMessage
}

func (s *Server) Open() error {
	if s.Log == nil {
		s.Log = log.New(io.Discard, "", 0)
	}
	dir := s.stateDir()
	if err := privateDir(dir); err != nil {
		return err
	}
	if !s.Helper {
		s.moveOldState()
	}
	id, err := readOrMakeID(filepath.Join(dir, remenv.InstallIDName))
	if err != nil {
		return err
	}
	s.installID = id
	s.bootID = newID()
	s.started = time.Now()
	if s.Helper {
	} else if b, err := os.ReadFile(s.Program); err == nil {
		h := sha256.Sum256(b)
		s.sum = hex.EncodeToString(h[:])
	}
	return nil
}

func (s *Server) writeRunning() {
	if s.bootID == "" {
		return
	}
	rec, _ := json.Marshal(Running{PID: os.Getpid(), Revision: s.Revision, SHA256: s.sum, Started: s.started, Boot: s.bootID})
	if err := writePrivate(filepath.Join(s.stateDir(), remenv.RunningName), rec); err != nil {
		s.logf("writing the running record: %v; serving without it", err)
	}
}

func (s *Server) moveOldState() {
	old := filepath.Join(s.Home, remenv.OldStateDir, remenv.InstallIDName)
	now := filepath.Join(StateDir(s.Home), remenv.InstallIDName)
	if _, err := os.Stat(now); err == nil {
		return
	}
	if b, err := os.ReadFile(old); err == nil && len(b) > 0 && len(b) < 256 {
		if writePrivate(now, b) == nil {
			_ = os.Remove(old)
		}
	}
}

type Running struct {
	PID      int       `json:"pid"`
	Revision uint64    `json:"revision"`
	SHA256   string    `json:"sha256,omitempty"`
	Started  time.Time `json:"started"`
	Boot     string    `json:"boot"`
	Agents   int       `json:"agents"`
}

func (s *Server) Serve(ctx context.Context, l net.Listener) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	s.mu.Lock()
	s.stop = cancel
	s.listener = l
	if pl, ok := l.(*peerListener); ok {
		s.listener = pl.Listener
	}
	s.conns = make(chan net.Conn)
	s.grpc = grpc.NewServer(append(remenvapi.ServerOptions(), grpc.ChainUnaryInterceptor(s.recoverUnary), grpc.ChainStreamInterceptor(s.recoverStream))...)
	remenvv1.RegisterSessionServer(s.grpc, sessionService{s: s})
	remenvv1.RegisterTerminalsServer(s.grpc, terminalService{s: s})
	if !s.Helper {
		remenvv1.RegisterRemEnvServer(s.grpc, remEnvService{s: s})
		remenvv1.RegisterAccountsServer(s.grpc, accountsService{s: s})
		remenvv1.RegisterFilesServer(s.grpc, filesService{s: s})
		remenvv1.RegisterGitServer(s.grpc, gitService{s: s})
		remenvv1.RegisterAgentsServer(s.grpc, agentsService{s: s})
	} else if s.HelperNext != nil {
		remenvv1.RegisterRemEnvServer(s.grpc, helperRemEnvService{s: s})
	}
	g := s.grpc
	s.mu.Unlock()

	cl := &chanListener{conns: s.conns, addr: l.Addr(), done: ctx.Done(), closed: make(chan struct{})}
	go func() { _ = g.Serve(cl) }()
	go func() {
		<-ctx.Done()
		_ = l.Close()
	}()
	s.writeRunning()
	if s.Serving != nil {
		s.Serving()
	}
	var wait time.Duration
	for {
		c, err := l.Accept()
		if err != nil {
			if ctx.Err() == nil && !errors.Is(err, net.ErrClosed) {
				wait = min(max(2*wait, 5*time.Millisecond), time.Second)
				select {
				case <-time.After(wait):
					continue
				case <-ctx.Done():
				}
			}
			g.Stop()
			if s.IsRetired() {
				<-ctx.Done()
				return nil
			}
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		wait = 0
		go s.route(ctx, c)
	}
}

func (s *Server) Stop() {
	s.mu.Lock()
	stop := s.stop
	s.mu.Unlock()
	if stop != nil {
		stop()
	}
}

const grpcPreface = "PRI "

func (s *Server) route(ctx context.Context, c net.Conn) {
	c = s.counted(s.withPeerPID(c))
	defer s.recovered("a connection", func() { _ = c.Close() })
	_ = c.SetReadDeadline(time.Now().Add(30 * time.Second))
	br := bufio.NewReader(c)
	head, err := br.Peek(len(grpcPreface))
	if err == nil && string(head) != grpcPreface {
		if magic, err := br.Peek(len(remenvapi.StreamMagic)); err == nil && string(magic) == remenvapi.StreamMagic {
			_, _ = br.Discard(len(remenvapi.StreamMagic))
			_ = c.SetReadDeadline(time.Time{})
			s.serveStream(c, br)
			return
		}
	}
	_ = c.SetReadDeadline(time.Time{})
	if err != nil || string(head) != grpcPreface {
		_ = c.Close()
		return
	}
	select {
	case s.conns <- &bufConn{Conn: c, r: br}:
	case <-ctx.Done():
		_ = c.Close()
	}
}

type bufConn struct {
	net.Conn
	r *bufio.Reader
}

func (c *bufConn) Read(p []byte) (int, error) { return c.r.Read(p) }

type chanListener struct {
	conns  chan net.Conn
	addr   net.Addr
	done   <-chan struct{}
	once   sync.Once
	closed chan struct{}
}

func (l *chanListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.conns:
		return c, nil
	case <-l.done:
		return nil, net.ErrClosed
	case <-l.closed:
		return nil, net.ErrClosed
	}
}

func (l *chanListener) Close() error {
	l.once.Do(func() { close(l.closed) })
	return nil
}
func (l *chanListener) Addr() net.Addr { return l.addr }

func (s *Server) hello() *remenvv1.HelloReply {
	name := ""
	if u, err := user.Current(); err == nil {
		name = u.Username
	}
	return &remenvv1.HelloReply{
		Majors:       []uint32{remenvapi.Major},
		Build:        cmpOr(s.Build, "bento-server r"+strconv.FormatUint(s.Revision, 10)+" "+runtime.GOOS+"/"+runtime.GOARCH),
		Capabilities: s.capabilities(),
		InstallId:    s.installID,
		BootId:       s.bootID,
		Server:       remenvapi.BuildOf(s.Revision, s.sum),
		Started:      timestamppb.New(s.started),
		Uid:          uint32(os.Getuid()),
		Account:      name,
	}
}

func (s *Server) capabilities() []string {
	all := remenvapi.Capabilities()
	if !s.Helper {
		return all
	}
	var out []string
	for _, c := range all {
		if c == remenvapi.StreamTerminals || c == remenvv1.RemEnv_HandOver_FullMethodName && s.HelperNext != nil ||
			strings.HasPrefix(c, "/"+remenvv1.Session_ServiceDesc.ServiceName+"/") ||
			strings.HasPrefix(c, "/"+remenvv1.Terminals_ServiceDesc.ServiceName+"/") {
			out = append(out, c)
		}
	}
	return append(out, s.Serves...)
}

type sessionService struct {
	remenvv1.UnimplementedSessionServer
	s *Server
}

func (x sessionService) Hello(_ context.Context, r *remenvv1.HelloRequest) (*remenvv1.HelloReply, error) {
	x.s.Log.Printf("hello from %q (%s), major %d", r.GetClient(), r.GetBuild(), r.GetMajor())
	return x.s.hello(), nil
}

func readOrMakeID(p string) (string, error) {
	if b, err := os.ReadFile(p); err == nil {
		if id := strings.TrimSpace(string(b)); len(id) == 32 {
			return id, nil
		}
	} else if !isNotExist(err) {
		return "", err
	}
	id := newID()
	if err := writePrivate(p, []byte(id+"\n")); err != nil {
		return "", err
	}
	return id, nil
}

func newID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func writePrivate(p string, b []byte) error {
	tmp := p + ".tmp" + strconv.Itoa(os.Getpid())
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, p); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

var errStopped = errors.New("stopped")
