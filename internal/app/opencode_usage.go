package app

import (
	"context"
	"log/slog"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
)

const opencodeUsageEvery = 5 * time.Minute

func (a *App) tickOpencodeUsage(now time.Time) {
	if a.accts.opencodeAsking || now.Sub(a.accts.opencodeAsked) < opencodeUsageEvery {
		return
	}
	var reader agent.OpencodeUsageReader
	for _, ag := range a.State.Agents {
		if core.AgentKindOfName(ag.Name) != core.AgentOpencode || !core.OnOpencodeGo(ag.Model) {
			continue
		}
		sess, ok := a.sessions.lookup(ag.PaneID)
		if !ok || sess.exited || sess.codex == nil && sess.control == nil {
			continue
		}
		if r, ok := sess.codex.(agent.OpencodeUsageReader); ok {
			reader = r
			break
		}
		if r, ok := sess.control.(agent.OpencodeUsageReader); ok {
			reader = r
			break
		}
	}
	if reader == nil {
		return
	}
	a.accts.opencodeAsking, a.accts.opencodeAsked = true, now
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		limits, err := reader.UsageLimits(ctx)
		cancel()
		if err != nil {
			slog.Info("reading OpenCode Go's usage", "err", err)
		}
		a.post(func() {
			a.accts.opencodeAsking = false
			if err == nil && len(limits) > 0 {
				at := a.clock()
				a.apply(at, core.ReportAccountUsage{AccountID: core.OpencodeOwnSignIn, Plan: "Go", Limits: limits, At: at})
			}
		})
	})
}
