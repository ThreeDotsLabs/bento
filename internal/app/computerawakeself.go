package app

import (
	"path/filepath"
	"slices"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/computerawake"
	"github.com/ThreeDotsLabs/bento/internal/core"
)

type selfAwake struct {
	names   []string
	looked  time.Time
	looking bool
}

func (a *App) tickSelfAwake(now time.Time) {
	r := &a.awake
	s := &r.bySelf
	if a.State.LocalOS != "darwin" || s.looking || now.Sub(s.looked) < computerawake.Every {
		return
	}
	s.looked = now
	type read struct {
		name, program string
		list          func() ([]agent.ShellProc, error)
	}
	var reads []read
	for i := range a.State.Agents {
		ag := &a.State.Agents[i]
		program := agent.KeepsMacAwakeWith(core.AgentKindOfName(ag.Name))
		if program == "" || r.got.Holds() || ag.Status != core.Working {
			continue
		}
		if place, ok := a.State.PlaceOfPane(ag.PaneID); ok && place.ReachedThroughItsServer() {
			continue
		}
		if se, ok := a.sessions.lookup(ag.PaneID); ok && !se.exited && se.live() && a.containerProcs(ag.PaneID) == nil {
			reads = append(reads, read{a.State.AgentTitle(ag.ID), program, a.shellProcs(se)})
		}
	}
	if len(reads) == 0 {
		a.sayBySelf(nil)
		return
	}
	s.looking = true
	a.background(func() {
		var names []string
		for _, r := range reads {
			if procs, err := r.list(); err == nil && runs(procs, r.program) {
				names = append(names, r.name)
			}
		}
		a.post(func() {
			s.looking = false
			a.sayBySelf(names)
		})
	})
}

func (a *App) sayBySelf(names []string) {
	if s := &a.awake.bySelf; !slices.Equal(names, s.names) {
		s.names = names
		a.awake.owed, a.awake.looked = true, time.Time{}
	}
}

func runs(procs []agent.ShellProc, program string) bool {
	return slices.ContainsFunc(procs, func(p agent.ShellProc) bool {
		return len(p.Argv) > 0 && filepath.Base(p.Argv[0]) == program
	})
}
