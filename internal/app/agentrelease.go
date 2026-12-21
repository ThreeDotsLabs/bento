package app

import (
	"context"
	"fmt"
	"path/filepath"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/claudebin"
)

type agentRelease struct {
	name   string
	mac    func(ctx context.Context) (string, error)
	latest func(ctx context.Context, now time.Time) (string, error)
}

func (a *App) agentVersion(ctx context.Context, r agentRelease) (string, error) {
	version, err := r.mac(ctx)
	if err != nil || version != "" {
		return version, err
	}
	version, err = r.latest(ctx, a.now())
	if err != nil {
		return "", fmt.Errorf("%s %w", oswords.Say(r.name+" isn't installed on this Mac, and bento couldn't learn its newest version to download."), err)
	}
	return version, nil
}

func (a *App) claudeStore() claudebin.Store {
	store := a.Sandbox.Claude
	store.Files = a.Files
	if store.Dir == "" {
		store.Dir = filepath.Join(a.sandboxCache(), "claude")
	}
	return store
}

func (a *App) claudeRelease() agentRelease {
	return agentRelease{name: "Claude Code",
		mac: func(ctx context.Context) (string, error) {
			if v := a.Sandbox.ClaudeVersion; v != "" {
				return v, nil
			}
			claude := agent.MacClaude(a.Files)
			return a.macVersion(ctx, claude.Path, func(context.Context) (string, error) {
				return claudebin.ParseVersion(claude.Check().Version), nil
			})
		},
		latest: a.claudeStore().Latest}
}
