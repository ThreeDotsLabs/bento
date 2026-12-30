package app

import (
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
)

const modelsLookEvery = 10 * time.Second

type modelDefault struct {
	model, from string
	at          time.Time
	looking     bool
}

func (a *App) DefaultModel(kind core.AgentKind) (model, from string) {
	if a.models == nil {
		a.models = map[core.AgentKind]*modelDefault{}
	}
	d, ok := a.models[kind]
	if !ok {
		d = &modelDefault{}
		a.models[kind] = d
	}
	if !d.looking && (d.at.IsZero() || a.now().Sub(d.at) >= modelsLookEvery) {
		d.looking = true
		fsys := a.Files
		a.background(func() {
			model, from := agent.DefaultModel(fsys, kind)
			a.post(func() {
				d.model, d.from, d.at, d.looking = model, from, a.now(), false
			})
		})
	}
	return d.model, d.from
}

func (a *App) DefaultModelRead(kind core.AgentKind) bool {
	d, ok := a.models[kind]
	return ok && !d.at.IsZero()
}

func (a *App) opencodeStartModel(picked string, goesOn bool) string {
	if picked != "" || goesOn {
		return picked
	}
	model, _ := a.DefaultModel(core.AgentOpencode)
	return model
}
