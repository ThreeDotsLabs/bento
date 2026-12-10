package app

import "errors"

func (a *App) moveCut(run *continueRun, step string, after bool) bool {
	if run.cut {
		return true
	}
	if a.MoveCutAt == nil || !run.ask.pc.Moves && !run.pc.Moves {
		return false
	}
	run.cut = a.MoveCutAt(step, after)
	return run.cut
}

var errMoveCut = errors.New("the move was cut")

func (a *App) cutOffLoop(cut func() bool) bool {
	if a.MoveCutAt == nil {
		return false
	}
	got := make(chan bool, 1)
	a.post(func() { got <- cut() })
	return <-got
}

func (a *App) moveEmptyCut(step string, after bool) bool {
	return a.MoveCutAt != nil && a.MoveCutAt(step, after)
}
