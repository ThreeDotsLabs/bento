package main

import (
	"context"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/perf"
)

func raiseThreads(ctx context.Context) string {
	if macFiles.Getenv("BENTO_THREADS_DEFAULT") != "" {
		return "BENTO_THREADS_DEFAULT is set"
	}
	if err := perf.RoleInFront(); err != nil {
		return err.Error()
	}
	var raiser perf.Raiser
	go raiser.Keep(ctx, 0)
	go func() {
		t := time.NewTicker(roleAgain)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				_ = perf.RoleInFront()
			}
		}
	}()
	return ""
}

const roleAgain = 30 * time.Second
