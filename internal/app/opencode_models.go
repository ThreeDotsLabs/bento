package app

import (
	"context"
	"log/slog"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
)

const opencodeModelsEvery = 2 * time.Minute

const opencodeModelsWait = 20 * time.Second

type opencodeModelList struct {
	models  []agent.OpencodeModel
	at      time.Time
	looking bool
}

func (a *App) OpencodeModels(dir string) ([]agent.OpencodeModel, bool) {
	if a.ListOpencodeModels == nil {
		return nil, false
	}
	if a.opencodeModels == nil {
		a.opencodeModels = map[string]*opencodeModelList{}
	}
	d, ok := a.opencodeModels[dir]
	if !ok {
		d = &opencodeModelList{}
		a.opencodeModels[dir] = d
	}
	if !d.looking && (d.at.IsZero() || a.now().Sub(d.at) >= opencodeModelsEvery) {
		d.looking = true
		l := agent.Launch{Files: a.Files, AgentKind: core.AgentOpencode, Command: "opencode", Dir: expandPath(a.Files, dir), Shell: a.Shell,
			HookURL: "http://127.0.0.1:1/hook/listing"}
		for _, p := range core.Providers {
			if _, ok := a.State.DefaultProviderAccount(p); ok {
				l.Key.Opencode = append(l.Key.Opencode, string(p))
			}
		}
		list := a.ListOpencodeModels
		a.background(func() {
			ctx, cancel := context.WithTimeout(context.Background(), opencodeModelsWait+30*time.Second)
			defer cancel()
			models, err := list(ctx, l, opencodeModelsWait)
			if err != nil {
				slog.Info("listing OpenCode's models", "err", err)
			}
			a.post(func() {
				if err == nil {
					d.models = models
				}
				d.at, d.looking = a.now(), false
			})
		})
	}
	return d.models, !d.at.IsZero()
}
