package machelper

import (
	"context"
	"errors"
	"fmt"
	"net"
	"slices"
	"syscall"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"

	"github.com/ThreeDotsLabs/bento/internal/adapters/remenvserver"
	"github.com/ThreeDotsLabs/bento/internal/helper"
	"github.com/ThreeDotsLabs/bento/internal/procargs"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
)

var handWait = 30 * time.Second

var handCallWait = drainWait + 2*freezeWait + 15*time.Second

func (l Link) build() string { return l.Build }

var programOf = procargs.Exec

func (l Link) runsElsewhere(pid int) bool {
	if !l.Installed || pid <= 0 {
		return false
	}
	program, err := programOf(pid)
	return err == nil && program != "" && program != l.Program
}

func (l Link) peer(ctx context.Context) int {
	c, err := l.dial(ctx)
	if err != nil {
		return -1
	}
	defer c.Close()
	if uc, ok := c.(*net.UnixConn); ok {
		if pid, err := remenvserver.PeerPID(uc); err == nil {
			return pid
		}
	}
	return -1
}

func (l Link) Update(ctx context.Context, busy bool) (helper.Updated, error) {
	up, err := l.update(ctx, busy)
	var cant helper.CantHandOver
	if errors.As(err, &cant) && cant.From == l.build() {
		return helper.Updated{From: cant.From, Stays: cant.Why}, nil
	}
	return up, err
}

func (l Link) update(ctx context.Context, busy bool) (helper.Updated, error) {
	if l.Build == "" {
		return helper.Updated{}, nil
	}
	c, err := l.dial(ctx)
	if err != nil {
		return helper.Updated{}, nil
	}
	pid := -1
	if uc, ok := c.(*net.UnixConn); ok {
		pid, _ = remenvserver.PeerPID(uc)
	}
	_ = c.Close()
	cc, err := grpc.NewClient("passthrough:///helper", grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return l.dial(ctx) }))
	if err != nil {
		return helper.Updated{}, err
	}
	defer cc.Close()
	hello := func() (*remenvv1.HelloReply, wireNames, error) {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		return helloAnyName(ctx, cc, &remenvv1.HelloRequest{Major: remenvapi.Major, Client: l.Client, Build: l.build()})
	}
	h, names, err := hello()
	if status.Code(err) == codes.Unimplemented {
		return helper.Updated{}, helper.CantHandOver{To: l.build(), Why: "it speaks a protocol this bento doesn't"}
	}
	if err != nil {
		return helper.Updated{}, nil
	}
	from := h.GetBuild()
	moved := false
	if from == l.build() {
		if moved = l.runsElsewhere(pid); !moved {
			return helper.Updated{}, nil
		}
	}
	if busy && h.GetServer().GetRevision() < remenvapi.SuccessorSince {
		return helper.Updated{From: from}, helper.ErrWaitsForIdle
	}
	if !slices.Contains(h.GetCapabilities(), names.handOver) {
		return helper.Updated{From: from}, helper.CantHandOver{From: from, To: l.build(), Why: "it was started by a bento that can't hand it over"}
	}
	hctx, cancel := context.WithTimeout(ctx, handCallWait)
	defer cancel()
	asked := time.Now()
	err = cc.Invoke(hctx, names.handOver, &remenvv1.HandOverRequest{Program: l.Program}, &remenvv1.HandOverReply{})
	called := err
	if err != nil && handRefused(status.Code(err)) {
		return helper.Updated{From: from}, helper.CantHandOver{From: from, To: l.build(), Why: status.Convert(err).Message()}
	}
	last := ""
	var silent time.Time
	deadline := time.Now().Add(handWait)
	for time.Now().Before(deadline) {
		if h, _, err := hello(); err == nil {
			if last = h.GetBuild(); last == l.build() && (!moved || !l.runsElsewhere(l.peer(ctx))) {
				return helper.Updated{From: from, Handed: true, To: l.build()}, nil
			}
			silent = time.Time{}
		} else {
			last = ""
			if silent.IsZero() {
				silent = time.Now()
			}
		}
		select {
		case <-ctx.Done():
			return helper.Updated{From: from}, ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
	if last == from {
		return helper.Updated{From: from}, helper.CantHandOver{From: from, To: l.build(), Why: "it didn't hand over in time and serves on"}
	}
	return helper.Updated{From: from}, fmt.Errorf("this Bento's daemon took the place of %s's and didn't serve: what ran there ended (%s)", from, handEndFacts(pid, called, silent.Sub(asked)))
}

func handEndFacts(pid int, called error, after time.Duration) string {
	proc := "its process unknown"
	if pid > 0 {
		proc = fmt.Sprintf("process %d ended", pid)
		if syscall.Kill(pid, 0) == nil {
			proc = fmt.Sprintf("process %d still runs, not answering", pid)
		}
	}
	call := "the hand-over's call answered"
	if called != nil {
		call = "the hand-over's call got " + status.Convert(called).Message()
	}
	return fmt.Sprintf("%s; %s; no answer from %s after it was asked", proc, call, max(after, 0).Round(10*time.Millisecond))
}

type wireNames struct{ hello, handOver string }

var (
	remenvNames = wireNames{hello: remenvv1.Session_Hello_FullMethodName, handOver: remenvv1.RemEnv_HandOver_FullMethodName}
	hostNames   = wireNames{hello: "/bento.host.v1.Session/Hello", handOver: "/bento.host.v1.Host/HandOver"}
)

func helloAnyName(ctx context.Context, cc *grpc.ClientConn, in *remenvv1.HelloRequest) (*remenvv1.HelloReply, wireNames, error) {
	var err error
	for _, n := range []wireNames{remenvNames, hostNames} {
		out := &remenvv1.HelloReply{}
		if err = cc.Invoke(ctx, n.hello, in, out); status.Code(err) != codes.Unimplemented {
			return out, n, err
		}
	}
	return nil, wireNames{}, err
}

func handRefused(c codes.Code) bool {
	switch c {
	case codes.FailedPrecondition, codes.PermissionDenied, codes.Unimplemented, codes.InvalidArgument:
		return true
	}
	return false
}

func (l Link) helperBuild(ctx context.Context) string {
	cc, err := grpc.NewClient("passthrough:///helper", grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return l.dial(ctx) }))
	if err != nil {
		return ""
	}
	defer cc.Close()
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	h, err := remenvv1.NewSessionClient(cc).Hello(ctx, &remenvv1.HelloRequest{Major: remenvapi.Major, Client: l.Client, Build: l.build()})
	if err != nil {
		return ""
	}
	return h.GetBuild()
}

func (l Link) Replace(ctx context.Context) error {
	c, err := l.dial(ctx)
	if err != nil {
		return nil
	}
	uc, ok := c.(*net.UnixConn)
	if !ok {
		_ = c.Close()
		return errors.New("Bento's daemon answers on no socket of this Mac's")
	}
	pid, err := remenvserver.PeerPID(uc)
	_ = c.Close()
	if err != nil || pid <= 0 {
		return fmt.Errorf("Bento's daemon's process: %w", err)
	}
	if err := syscall.Kill(pid, syscall.SIGTERM); err != nil {
		return fmt.Errorf("ending Bento's daemon: %w", err)
	}
	for range 100 {
		c, err := l.dial(ctx)
		if err != nil && !liveTaken(l.Dir) {
			return nil
		}
		if err == nil {
			_ = c.Close()
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
	return errors.New("Bento's daemon didn't end")
}
