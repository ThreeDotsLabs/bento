package agent

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/crash"
)

type OpencodeRemote struct {
	Dial       func(ctx context.Context) (io.ReadWriteCloser, error)
	Password   string
	FromRemEnv func(Event) Event
	Up         time.Duration
	Ended      <-chan struct{}
	Asked      func(OpencodeAsk)
	Replied    func(id string)
}

type OpencodeAsk struct {
	ID, Session string
	Event       Event
}

func (s *OpencodeServer) ReplyPermission(ctx context.Context, session, id string, allow bool) error {
	body := map[string]any{"decision": "once"}
	if !allow {
		body = map[string]any{"decision": "reject"}
	}
	return s.call(ctx, http.MethodPost, "/api/session/"+url.PathEscape(session)+"/permission/"+url.PathEscape(id)+"/reply", body, nil)
}

const (
	localExport    = 256 << 20
	remoteResponse = 8 << 20
	remoteExport   = localExport
	remoteEvent    = 1 << 20
	remoteAskInput = 64 << 10
)

func (s *OpencodeServer) responseLimit(path string) int64 {
	switch {
	case s.remote == nil:
		return localExport
	case strings.HasSuffix(strings.SplitN(path, "?", 2)[0], "/export"):
		return remoteExport
	}
	return remoteResponse
}

func (s *OpencodeServer) eventLimit() int {
	if s.remote == nil {
		return 0
	}
	return remoteEvent
}

func StartRemoteOpencode(ctx context.Context, l Launch, r OpencodeRemote, onEvent func(Event)) (*OpencodeServer, error) {
	if r.Dial == nil || r.Password == "" {
		return nil, errors.New("OpenCode's server elsewhere needs a way there and its password")
	}
	l = l.withOpencodeCommand()
	s := &OpencodeServer{
		base:      "http://opencode",
		password:  r.Password,
		launch:    l,
		wait:      make(chan error, 1),
		reaped:    make(chan struct{}),
		done:      make(chan struct{}),
		listening: make(chan struct{}),
		onEvent:   onEvent,
		snapshot:  SessionSnapshot{ContextUsed: -1},
		remote:    &r,
		events:    newOpencodeEvents(l.PaneID),
	}
	s.life, s.end = context.WithCancel(context.Background())
	s.client = &http.Client{
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				c, err := r.Dial(ctx)
				if err != nil {
					return nil, err
				}
				return streamConn{c}, nil
			},
			DisableKeepAlives:      true,
			ResponseHeaderTimeout:  30 * time.Second,
			MaxResponseHeaderBytes: 64 << 10,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	s.events.window = func(model string) int { return s.models[model].Limit.Context }
	if err := s.awaitUp(ctx, r.Up); err != nil {
		_ = s.Close()
		return nil, err
	}
	if err := s.openSession(ctx); err != nil {
		_ = s.Close()
		return nil, err
	}
	crash.Go("reading OpenCode's events", s.stream)
	if err := s.listen(ctx); err != nil {
		_ = s.Close()
		return nil, err
	}
	if err := s.nameScreen(ctx); err != nil {
		_ = s.Close()
		return nil, err
	}
	return s, nil
}

var errOpencodeContainerEnded = errors.New("its container ended")

func (s *OpencodeServer) awaitUp(ctx context.Context, wait time.Duration) error {
	if wait <= 0 {
		wait = 90 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	if s.remote.Ended != nil {
		var gone context.CancelCauseFunc
		ctx, gone = context.WithCancelCause(ctx)
		defer gone(nil)
		stop := make(chan struct{})
		defer close(stop)
		ended := s.remote.Ended
		crash.Go("waiting for OpenCode's container", func() {
			select {
			case <-ended:
				gone(errOpencodeContainerEnded)
			case <-stop:
			}
		})
	}
	for {
		var models []opencodeModelInfo
		err := s.call(ctx, http.MethodGet, "/api/model", nil, &opencodeData{Data: &models})
		if err == nil {
			return nil
		}
		var refused *opencodeError
		if errors.As(err, &refused) && refused.Status == http.StatusUnauthorized {
			return errors.New("OpenCode's server there refused bento's password")
		}
		select {
		case <-ctx.Done():
			if errors.Is(context.Cause(ctx), errOpencodeContainerEnded) {
				return &StartFailed{Name: "OpenCode", Program: "opencode", Err: errOpencodeContainerEnded}
			}
			return &StartFailed{Name: "OpenCode", Program: "opencode", Err: fmt.Errorf("%w (%w)", ctx.Err(), err)}
		case <-time.After(time.Second):
		}
	}
}

func (s *OpencodeServer) nameScreen(ctx context.Context) error {
	s.mu.Lock()
	id := s.snapshot.ThreadID
	s.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	c, err := s.remote.Dial(ctx)
	if err != nil {
		return err
	}
	defer c.Close()
	stop := context.AfterFunc(ctx, func() { _ = c.Close() })
	defer stop()
	if _, err := io.WriteString(c, "bento-session "+id+"\n"); err != nil {
		return err
	}
	reply, err := bufio.NewReader(io.LimitReader(c, 16)).ReadString('\n')
	if reply != "ok\n" {
		return fmt.Errorf("OpenCode's screen there didn't take the conversation %s (%q, %v)", id, strings.TrimSpace(reply), err)
	}
	return nil
}

type streamConn struct{ io.ReadWriteCloser }

func (streamConn) LocalAddr() net.Addr              { return streamAddr{} }
func (streamConn) RemoteAddr() net.Addr             { return streamAddr{} }
func (streamConn) SetDeadline(time.Time) error      { return nil }
func (streamConn) SetReadDeadline(time.Time) error  { return nil }
func (streamConn) SetWriteDeadline(time.Time) error { return nil }

type streamAddr struct{}

func (streamAddr) Network() string { return "stream" }
func (streamAddr) String() string  { return "opencode" }
