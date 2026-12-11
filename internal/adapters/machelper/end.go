package machelper

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"syscall"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"

	"github.com/ThreeDotsLabs/bento/internal/adapters/remenvserver"
	"github.com/ThreeDotsLabs/bento/internal/helper"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
)

func (l Link) Answers(ctx context.Context) error {
	c, err := l.dial(ctx)
	if errors.Is(err, helper.ErrNotOwn) {
		return err
	}
	if err != nil {
		if liveTaken(l.Dir) {
			return fmt.Errorf("%w on %s: %v", helper.ErrNoAnswer, SocketPath(l.Dir), err)
		}
		return fmt.Errorf("%w: %v", helper.ErrNotRunning, err)
	}
	_ = c.Close()
	cc, err := grpc.NewClient("passthrough:///helper", grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return l.dial(ctx) }))
	if err != nil {
		return err
	}
	defer cc.Close()
	_, err = remenvv1.NewSessionClient(cc).Hello(ctx, &remenvv1.HelloRequest{Major: remenvapi.Major, Client: l.Client, Build: l.build()})
	switch status.Code(err) {
	case codes.DeadlineExceeded, codes.Canceled, codes.Unavailable:
		return fmt.Errorf("%w on %s: %v", helper.ErrNoAnswer, SocketPath(l.Dir), err)
	}
	return nil
}

var (
	endTermWait = 5 * time.Second
	endKillWait = 5 * time.Second
)

func (l Link) End(ctx context.Context) error {
	pid := l.helperPID(ctx)
	if pid <= 1 || pid == os.Getpid() {
		if !liveTaken(l.Dir) {
			return nil
		}
		return helper.DidntEnd{}
	}
	gone := func() bool {
		if syscall.Kill(pid, 0) != nil {
			return true
		}
		if liveTaken(l.Dir) {
			return false
		}
		c, err := l.dial(ctx)
		if err == nil {
			_ = c.Close()
		}
		return err != nil
	}
	for _, step := range []struct {
		sig  syscall.Signal
		wait time.Duration
	}{{syscall.SIGTERM, endTermWait}, {syscall.SIGKILL, endKillWait}} {
		if err := syscall.Kill(pid, step.sig); err != nil && !errors.Is(err, syscall.ESRCH) {
			return fmt.Errorf("ending Bento's daemon (process %d): %w", pid, err)
		}
		limit := time.After(step.wait)
	waiting:
		for {
			if gone() {
				return nil
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-limit:
				break waiting
			case <-time.After(50 * time.Millisecond):
			}
		}
	}
	return helper.DidntEnd{PID: pid}
}

func (l Link) helperPID(ctx context.Context) int {
	if c, err := l.dial(ctx); err == nil {
		defer c.Close()
		if uc, ok := c.(*net.UnixConn); ok {
			if pid, err := remenvserver.PeerPID(uc); err == nil && pid > 1 {
				return pid
			}
		}
	}
	return livePID(l.Dir)
}
