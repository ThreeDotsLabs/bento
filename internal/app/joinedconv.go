package app

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"path"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

type joinedConv struct {
	asked, cfg string
}

const joinedConvWait = 10 * time.Second

func (a *App) askJoinedConversation(pane core.ID, sessionID string) {
	s := a.sessions.get(pane)
	_, wt, p, ok := a.State.Pane(pane)
	if s == nil || !ok || p.JoinedFrom == "" || p.Saved || !core.PlainSessionID(sessionID) || s.joined.asked == sessionID {
		return
	}
	h, there := a.State.RemEnv(wt.RemEnv)
	if !there {
		return
	}
	s.joined = joinedConv{asked: sessionID}
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), joinedConvWait)
		defer cancel()
		cfg, err := a.joinedConversationOn(ctx, h, sessionID)
		if err != nil {
			slog.Info("a joined agent's conversation: its server can't say", "pane", pane, "remenv", h.ID, "err", err)
			return
		}
		if cfg == "" {
			return
		}
		a.post(func() {
			_, _, p, ok := a.State.Pane(pane)
			if a.sessions.get(pane) != s || !ok || p.SessionID != sessionID || s.joined.asked != sessionID {
				return
			}
			s.joined.cfg = cfg
			if !p.Saved {
				a.apply(a.now(), core.SetPaneSession{PaneID: pane, SessionID: sessionID, Saved: true})
			}
		})
	})
}

func (a *App) joinedConversationOn(ctx context.Context, h core.RemEnv, sessionID string) (string, error) {
	api, release, err := a.remEnvAPI(h)
	if err != nil {
		return "", err
	}
	defer release()
	return joinedConversationIn(ctx, api, h.Facts.Home, sessionID)
}

func joinedConversationIn(ctx context.Context, api remenv.API, home, sessionID string) (string, error) {
	names, err := api.AgentConfigs(ctx)
	if err != nil {
		return "", err
	}
	root := path.Join(home, remenv.AgentsRoot)
	for _, name := range names {
		cfg := path.Join(root, name)
		_, size, err := remEnvConvTail(ctx, api, cfg, sessionID+".jsonl", -1)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			continue
		case err != nil:
			return "", err
		case size > 0:
			return cfg, nil
		}
	}
	return "", nil
}
