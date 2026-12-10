package core

import (
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

const RemEnvChoreKind = "remote-environment-chore"

const ChoreStopsAfter = 10 * time.Second

const ChoreCantStop = "can't be stopped once begun"

type RemEnvChoreStep struct {
	Kind, Doing, Done, Who string
}

type RemEnvChore struct {
	RemEnvID ID
	Title    string
	Stops    bool
	Started  time.Time
	Plan     []RemEnvChoreStep
	Steps    []ProgressStep
}

func NewRemEnvChore(remEnvID ID, title string, stops bool, plan []RemEnvChoreStep, usual UsualOf, now time.Time) RemEnvChore {
	c := RemEnvChore{RemEnvID: remEnvID, Title: title, Stops: stops, Started: now, Plan: slices.Clone(plan)}
	for _, p := range plan {
		st := ProgressStep{Kind: p.Kind, Name: p.Doing}
		if usual != nil {
			st.Typical, st.Forecast = usual(p.Kind)
		}
		c.Steps = append(c.Steps, st)
	}
	if len(plan) > 0 {
		c.Begin(plan[0].Kind, now)
	}
	return c
}

func (c *RemEnvChore) Begin(kind string, at time.Time) {
	i := c.step(kind)
	if i < 0 || c.Steps[i].State != StepTodo {
		return
	}
	for j := 0; j < i; j++ {
		if c.Steps[j].State == StepNow || c.Steps[j].State == StepTodo {
			c.end(j, StepDone, at)
		}
	}
	c.Steps[i].State, c.Steps[i].Start, c.Steps[i].Spoke = StepNow, at, at
}

func (c *RemEnvChore) First(step RemEnvChoreStep, at time.Time) {
	i := c.current()
	if i < 0 || c.step(step.Kind) >= 0 {
		return
	}
	c.Steps[i].State, c.Steps[i].Start, c.Steps[i].Spoke, c.Steps[i].Line = StepTodo, time.Time{}, time.Time{}, ""
	c.Plan = slices.Insert(c.Plan, i, step)
	c.Steps = slices.Insert(c.Steps, i, ProgressStep{Kind: step.Kind, Name: step.Doing, State: StepNow, Start: at, Spoke: at})
}

func (c *RemEnvChore) Said(line string, at time.Time) {
	line = strings.TrimSpace(line)
	if i := c.current(); i >= 0 && line != "" {
		c.Steps[i].Line, c.Steps[i].Spoke = remenv.Line(line, remenv.MaxDetail), at
	}
}

func (c RemEnvChore) Took() map[string]time.Duration { return stepsTook(c.Steps) }

func stepsTook(steps []ProgressStep) map[string]time.Duration {
	out := map[string]time.Duration{}
	for _, s := range steps {
		if s.State == StepDone && !s.Start.IsZero() && !s.End.IsZero() {
			out[s.Kind] = s.End.Sub(s.Start)
		}
	}
	return out
}

func (c RemEnvChore) Live() remenv.Chore {
	out := remenv.Chore{Began: c.Started, Stops: c.Stops}
	if i := c.current(); i >= 0 {
		s := c.Steps[i]
		out.Who, out.Since, out.Typical, out.Forecast, out.Line = c.Plan[i].Who, s.Start, s.Typical, s.Forecast, s.Line
	}
	return out
}

func (c RemEnvChore) Shown(now time.Time) bool {
	return now.Sub(c.Started) >= WaitShownAfter
}

func (c RemEnvChore) Running(now time.Time) Notice {
	steps := slices.Clone(c.Steps)
	p := &NoticeProgress{Running: true, Steps: steps, Started: c.Started}
	if now.Sub(c.Started) >= ChoreStopsAfter {
		if c.Stops {
			p.Cancel = CancelRemEnvChore{ID: c.RemEnvID}
		} else if i := c.current(); i >= 0 {
			steps[i].Sub = ChoreCantStop
		}
	}
	return Notice{Kind: RemEnvChoreKind, RemEnvID: c.RemEnvID, Info: true, Title: c.Title, Progress: p}
}

func (c *RemEnvChore) Done(title, body string, at time.Time) Notice {
	c.finish(StepDone, at)
	return Notice{Kind: RemEnvChoreKind, RemEnvID: c.RemEnvID, Info: true, Title: title, Body: body,
		Progress: &NoticeProgress{Steps: slices.Clone(c.Steps), Started: c.Started, Ended: at}}
}

func (c *RemEnvChore) Failed(title string, err error, name string, at time.Time) Notice {
	c.finish(StepFailed, at)
	why, out := said.Of(err), err.Error()
	var f *remenv.Failed
	if errors.As(err, &f) && f.Output != "" {
		out = f.Output
	} else if w := said.Why(err.Error()); w != "" && strings.Contains(err.Error(), "\n") {
		why = w
	}
	return Notice{Kind: RemEnvChoreKind, RemEnvID: c.RemEnvID, Title: title, Body: remenv.Line(why, remenv.MaxDetail),
		Open: OpenRemEnv{ID: c.RemEnvID}, OpenLabel: "Open " + name + "'s Page",
		Progress: &NoticeProgress{Steps: slices.Clone(c.Steps), Started: c.Started, Ended: at, Output: out}}
}

func ChoreLine(doing string, c remenv.Chore, now time.Time) string {
	if doing == "" {
		return ""
	}
	w := StepWait{What: c.Who, Since: c.Since, Typical: c.Typical, Forecast: c.Forecast, Done: c.Done, Total: c.Total, Rate: c.Rate, Moved: c.Moved}
	if c.Total > 0 {
		w.Unit = WaitBytes
	}
	waits := ShownWaits([]StepWait{w}, now)
	if c.Who == "" || c.Since.IsZero() || len(waits) == 0 {
		return doing
	}
	what, clock := WaitWords(waits[0], now)
	parts := []string{what, clock}
	if c.Line != "" {
		parts = append(parts, c.Line)
	}
	if !c.Stops && !c.Began.IsZero() && now.Sub(c.Began) >= ChoreStopsAfter {
		parts = append(parts, ChoreCantStop)
	}
	return strings.Join(parts, " · ")
}

func (c RemEnvChore) step(kind string) int {
	for i, s := range c.Steps {
		if s.Kind == kind {
			return i
		}
	}
	return -1
}

func (c RemEnvChore) current() int {
	for i, s := range c.Steps {
		if s.State == StepNow {
			return i
		}
	}
	return -1
}

func (c *RemEnvChore) end(i int, state StepState, at time.Time) {
	s := &c.Steps[i]
	s.State, s.End, s.Sub = state, at, ""
	if s.Start.IsZero() {
		s.Start = at
	}
	if state == StepDone && i < len(c.Plan) {
		s.Name = c.Plan[i].Done
	}
}

func (c *RemEnvChore) finish(state StepState, at time.Time) {
	last := len(c.Steps) - 1
	if state != StepDone {
		last = max(c.current(), 0)
	}
	for i := 0; i <= last && i < len(c.Steps); i++ {
		switch {
		case i == last:
			c.end(i, state, at)
		case c.Steps[i].State != StepDone:
			c.end(i, StepDone, at)
		}
	}
}

type CancelRemEnvChore struct{ ID ID }

func (CancelRemEnvChore) isCommand() {}

type RemEnvChoreCancelled struct{ ID ID }

func (RemEnvChoreCancelled) isEvent() {}
