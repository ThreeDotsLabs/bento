package remenvserver

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"

	"github.com/ThreeDotsLabs/bento/internal/remenvapi"
	"github.com/ThreeDotsLabs/bento/internal/remenvapi/remenvv1"
)

var handTo = handToServer

var errTookOverAndEnded = errors.New("its terminals and agents there ended; bento's server starts again when this Mac next connects")

var errRefusedStarting = errors.New("an agent is starting there: update again in a minute")

var handWait = 30 * time.Second

var handCallWait = drainWait + handWait

func handToServer(home, program, sum string) (string, error) {
	if sum == "" {
		return "", nil
	}
	cc, err := grpc.NewClient("unix://"+SocketPath(home), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return "", nil
	}
	defer cc.Close()
	hello := func() (*remenvv1.HelloReply, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return remenvv1.NewSessionClient(cc).Hello(ctx, &remenvv1.HelloRequest{Major: remenvapi.Major, Build: "bento-server setup"})
	}
	h, err := hello()
	if err != nil {
		return "", nil
	}
	old, oldSum := h.GetServer().GetRevision(), h.GetServer().GetSha256()
	next := revisionOf(program)
	if !handsTo(old, oldSum, next, sum) || !slices.Contains(h.GetCapabilities(), remenvv1.RemEnv_HandOver_FullMethodName) {
		return "", nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), handCallWait)
	defer cancel()
	_, err = remenvv1.NewRemEnvClient(cc).HandOver(ctx, &remenvv1.HandOverRequest{Program: program, Sha256: sum})
	if status.Code(err) == codes.Aborted {
		return "", errRefusedStarting
	}
	if err != nil && status.Code(err) != codes.Unavailable && status.Code(err) != codes.Canceled {
		return "", errors.New(status.Convert(err).Message())
	}
	deadline := time.Now().Add(handWait)
	for time.Now().Before(deadline) {
		if h, err := hello(); err == nil && h.GetServer().GetRevision() == next && (old != next || h.GetServer().GetSha256() == sum) {
			return strconv.FormatUint(old, 10), nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	return "", fmt.Errorf("revision %d took the server's place and didn't serve: %w", next, errTookOverAndEnded)
}

func handsTo(old uint64, oldSum string, next uint64, sum string) bool {
	switch {
	case old < next:
		return true
	case old > next:
		return false
	}
	return old >= remenvapi.OtherBuildSince && oldSum != "" && oldSum != sum
}
