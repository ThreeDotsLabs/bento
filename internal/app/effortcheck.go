package app

import (
	"log/slog"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
)

type effortCheck struct {
	known, noEffort, noFork, running bool
	version                          string
	waiting                          map[core.ID]bool
	then                             []func()
}

func (a *App) claudeEffort(paneID core.ID, resume bool, command, effort string) (keep string, ok bool) {
	if effort == "" || !agent.IsClaudeCommand(command) {
		return effort, true
	}
	c := &a.effort
	if c.known {
		if c.noEffort {
			return "", true
		}
		return effort, true
	}
	if c.waiting == nil {
		c.waiting = map[core.ID]bool{}
	}
	c.waiting[paneID] = resume
	a.readClaude(command)
	return "", false
}

func (a *App) claudeHelp(command string, then func()) (forks, known bool) {
	c := &a.effort
	if c.known {
		return !c.noFork, true
	}
	c.then = append(c.then, then)
	a.readClaude(command)
	return false, false
}

func (a *App) readClaude(command string) {
	c := &a.effort
	if c.running {
		return
	}
	c.running = true
	check := a.CheckClaude
	if check == nil {
		check = func(cmd string) agent.CheckResult { return agent.CheckClaude(a.Files, cmd) }
	}
	a.background(func() {
		res := check(command)
		a.post(func() {
			c.running, c.known = false, true
			c.noEffort = res.Found && res.NoEffort
			c.noFork = res.Found && res.NoFork
			c.version = res.Version
			if c.noEffort {
				slog.Info("claude has no --effort: agents start without it", "version", res.Version)
			}
			a.apply(a.now(), core.ClaudeChecked{NoFork: c.noFork, Version: c.version})
			waiting, then := c.waiting, c.then
			c.waiting, c.then = nil, nil
			for id, resume := range waiting {
				a.startAgent(a.now(), id, resume)
			}
			for _, f := range then {
				f()
			}
		})
	})
}
