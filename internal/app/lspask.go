package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
)

const askReady = 100 * time.Millisecond

func (a *App) askContext(id int, s *langSession, within time.Duration) (ctx context.Context, done func()) {
	ctx, cancel := context.WithCancelCause(context.Background())
	a.lang.mu.Lock()
	if a.lang.cancels == nil {
		a.lang.cancels = map[int]context.CancelCauseFunc{}
	}
	a.lang.cancels[id] = cancel
	a.lang.mu.Unlock()
	crash.Go("waiting for "+s.adapter.Name(), func() {
		t := time.NewTicker(askReady)
		defer t.Stop()
		var ready time.Duration
		last := time.Now()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-t.C:
				a.lang.mu.Lock()
				on := s.state == "ready"
				a.lang.mu.Unlock()
				if on {
					ready += now.Sub(last)
				}
				last = now
				if ready >= within {
					cancel(context.DeadlineExceeded)
					return
				}
			}
		}
	})
	return ctx, func() {
		cancel(context.Canceled)
		a.lang.mu.Lock()
		delete(a.lang.cancels, id)
		a.lang.mu.Unlock()
	}
}

func (a *App) CancelAsk(id int) {
	a.lang.mu.Lock()
	cancel := a.lang.cancels[id]
	delete(a.lang.cancels, id)
	delete(a.lang.results, id)
	delete(a.lang.hovers, id)
	delete(a.lang.formats, id)
	a.lang.mu.Unlock()
	if cancel != nil {
		cancel(context.Canceled)
	}
}

func askFailed(ctx context.Context, err error, server string, within time.Duration) string {
	if errors.Is(context.Cause(ctx), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) {
		return fmt.Sprintf("%s didn't answer within %d s", server, int(within/time.Second))
	}
	if errors.Is(context.Cause(ctx), context.Canceled) {
		return ""
	}
	return server + " said: " + serverWords(err.Error())
}

func serverWords(msg string) string {
	for {
		head, rest, ok := strings.Cut(msg, ": ")
		if !ok || strings.ContainsAny(head, " \t") && head != "lsp" {
			return msg
		}
		if head != "lsp" && !strings.Contains(head, "/") {
			return msg
		}
		msg = rest
	}
}

const (
	usualKept = 9
	usualFew  = 5
)

func (a *App) noteTook(s *langSession, what string, took time.Duration) {
	key := s.adapter.Name() + "\x00" + what
	a.lang.mu.Lock()
	defer a.lang.mu.Unlock()
	if a.lang.took == nil {
		a.lang.took = map[string][]time.Duration{}
	}
	list := append(a.lang.took[key], took)
	if len(list) > usualKept {
		list = list[len(list)-usualKept:]
	}
	a.lang.took[key] = list
}

func (a *App) UsualAnswer(wt core.ID, path, what string) time.Duration {
	s, _, _, _ := a.docOf(wt, path)
	if s == nil {
		return 0
	}
	a.lang.mu.Lock()
	list := slices.Clone(a.lang.took[s.adapter.Name()+"\x00"+what])
	a.lang.mu.Unlock()
	if len(list) < usualFew {
		return 0
	}
	slices.Sort(list)
	return list[len(list)/2]
}
