package app

import (
	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
)

func (a *App) CountKeptAtQuit() {
	agents, shells := len(a.State.KeptAgents()), a.State.KeptShells()
	if agents == 0 && shells == 0 {
		return
	}
	a.Analytics.CountBy(analytics.You, func(u *reportpb.Usage) {
		u.KeepRunning.QuitsWithProgramsKept++
		u.KeepRunning.AgentsKeptAtQuit += uint32(agents)
		u.KeepRunning.ShellTabsKeptAtQuit += uint32(shells)
	})
}
