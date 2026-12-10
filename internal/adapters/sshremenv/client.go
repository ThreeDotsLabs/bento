package sshremenv

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/ThreeDotsLabs/bento/internal/crash"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/keepalive"
	"google.golang.org/grpc/status"

	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

type api struct {
	cc       *grpc.ClientConn
	client   string
	rev      uint64
	device   string
	ended    atomic.Bool
	probing  atomic.Bool
	remEnv   string
	answered atomic.Bool
}

var probeWait = remenvapi.KeepaliveWait

func ServerAPI(remEnv string, dial func(context.Context) (net.Conn, error), rev uint64, client string) (remenv.API, error) {
	return newAPI(remEnv, dial, rev, client)
}

func newAPI(remEnv string, dial func(context.Context) (net.Conn, error), rev uint64, client string) (*api, error) {
	a := &api{client: client, rev: rev, remEnv: remEnv}
	var dialed atomic.Bool
	opts := []grpc.DialOption{
		grpc.WithTransportCredentials(insecure.NewCredentials()), remenvapi.ClientOptions(),
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			if !dialed.CompareAndSwap(false, true) {
				a.end()
				return nil, errors.New("this client's connection to " + remEnv + " ended")
			}
			c, err := dial(ctx)
			if err != nil {
				a.end()
				return nil, err
			}
			return &endingConn{Conn: c, end: a.end}, nil
		}),
		grpc.WithChainUnaryInterceptor(func(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
			err := invoker(ctx, method, req, reply, cc, opts...)
			a.saw(err)
			return otherWire(a.words(err))
		}),
		grpc.WithChainStreamInterceptor(func(ctx context.Context, desc *grpc.StreamDesc, cc *grpc.ClientConn, method string, streamer grpc.Streamer, opts ...grpc.CallOption) (grpc.ClientStream, error) {
			s, err := streamer(ctx, desc, cc, method, opts...)
			a.saw(err)
			if err != nil {
				return nil, otherWire(a.words(err))
			}
			return &seenStream{ClientStream: s, saw: a.saw, words: a.words}, nil
		}),
	}
	if keepsAlive(rev) {
		opts = append(opts, grpc.WithKeepaliveParams(keepalive.ClientParameters{Time: remenvapi.KeepalivePing, Timeout: remenvapi.KeepaliveWait, PermitWithoutStream: true}))
	}
	cc, err := grpc.NewClient("passthrough:///"+remEnv, opts...)
	if err != nil {
		return nil, err
	}
	a.cc = cc
	return a, nil
}

func keepsAlive(rev uint64) bool { return rev >= remenvapi.KeepaliveSince }

func (a *api) Ended() bool { return a.ended.Load() }

func (a *api) end() { a.ended.Store(true) }

func (a *api) Close() error {
	a.end()
	return a.cc.Close()
}

func otherWire(err error) error {
	if st, ok := status.FromError(err); ok && st.Code() == codes.Unimplemented && strings.HasPrefix(st.Message(), "unknown service ") {
		return fmt.Errorf("%w: %w", remenv.ErrOtherWire, err)
	}
	return err
}

func (a *api) saw(err error) {
	if c := status.Code(err); c != codes.Unavailable && c != codes.Canceled && c != codes.DeadlineExceeded {
		a.answered.Store(true)
	}
	switch status.Code(err) {
	case codes.Unavailable:
		a.end()
	case codes.DeadlineExceeded:
		if !a.probing.CompareAndSwap(false, true) {
			return
		}
		crash.Go("client", func() {
			defer a.probing.Store(false)
			ctx, cancel := context.WithTimeout(context.Background(), probeWait)
			defer cancel()
			if _, err := remenvv1.NewSessionClient(a.cc).Hello(ctx, &remenvv1.HelloRequest{Major: remenvapi.Major, Build: "bento", Client: a.client}); err != nil {
				a.end()
			}
		})
	}
}

type endingConn struct {
	net.Conn
	end  func()
	once sync.Once
}

func (c *endingConn) Close() error {
	c.once.Do(c.end)
	return c.Conn.Close()
}

type seenStream struct {
	grpc.ClientStream
	saw   func(error)
	words func(error) error
}

func (s *seenStream) RecvMsg(m any) error {
	err := s.ClientStream.RecvMsg(m)
	if err != io.EOF {
		s.saw(err)
	}
	return s.words(err)
}

func (s *seenStream) SendMsg(m any) error {
	err := s.ClientStream.SendMsg(m)
	if err != io.EOF {
		s.saw(err)
	}
	return s.words(err)
}

type statusError struct {
	st     *status.Status
	never  bool
	remEnv string
}

func (e *statusError) Error() string {
	msg := e.st.Message()
	switch e.st.Code() {
	case codes.Unavailable:
		if inner, ok := strings.CutPrefix(msg, `connection error: desc = "transport: Error while dialing: `); ok {
			return strings.TrimSuffix(inner, `"`)
		}
		if inner, ok := strings.CutPrefix(msg, "connection error: desc = "); ok {
			return strings.Trim(inner, `"`)
		}
		if e.never {
			return "bento's server on " + cmp.Or(e.remEnv, "it") + " didn't answer"
		}
		return remenv.ErrLinkLost.Error()
	}
	return said.Of(errors.New(msg))
}

func (e *statusError) GRPCStatus() *status.Status { return e.st }

func (e *statusError) Is(target error) bool {
	switch target {
	case remenv.ErrLinkLost:
		return e.st.Code() == codes.Unavailable && !e.never
	case remenv.ErrNotConnected:
		return e.st.Code() == codes.Unavailable && e.never
	case context.DeadlineExceeded:
		return e.st.Code() == codes.DeadlineExceeded
	}
	return false
}

func (a *api) words(err error) error {
	err = statusWords(err)
	var se *statusError
	if errors.As(err, &se) && se.st.Code() == codes.Unavailable && !a.answered.Load() {
		return &statusError{st: se.st, never: true, remEnv: a.remEnv}
	}
	return err
}

func statusWords(err error) error {
	if err == nil {
		return nil
	}
	var se *statusError
	if errors.As(err, &se) {
		return err
	}
	if st, ok := status.FromError(err); ok {
		return &statusError{st: st}
	}
	return err
}

func (a *api) dev() *remenvv1.Device {
	if a.device == "" || a.rev < remenvapi.DeviceSince {
		return nil
	}
	return &remenvv1.Device{Id: a.device, Name: a.client}
}
