package core

import "time"

type StoppingAll struct {
	Total, Done int
	Since       time.Time
}

type SetStoppingAll struct{ Total, Done int }

func (SetStoppingAll) isCommand() {}

func (a *applier) setStoppingAll(c SetStoppingAll) {
	if c.Total == 0 {
		a.s.StoppingAll = nil
		return
	}
	since := a.now
	if a.s.StoppingAll != nil {
		since = a.s.StoppingAll.Since
	}
	a.s.StoppingAll = &StoppingAll{Total: c.Total, Done: min(c.Done, c.Total), Since: since}
}
