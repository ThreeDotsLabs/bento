package core

import (
	"reflect"
	"slices"
	"strings"
	"time"
)

type TryFrom string

const (
	TryByCard TryFrom = "card"
	TryByHand TryFrom = "hand"
	TryByTool TryFrom = "tool"
)

type TryEnd string

const (
	TryGoing  TryEnd = ""
	TryWorks  TryEnd = "works"
	TryFailed TryEnd = "failed"
)

type TrySignIn string

const (
	TrySignInNone   TrySignIn = ""
	TrySignInThere  TrySignIn = "there"
	TrySignInUnread TrySignIn = "unread"
)

type SandboxTry struct {
	SpaceID     ID
	WorktreeID  ID
	From        TryFrom
	CardID      ID
	Sandbox     Sandbox
	Was         *Sandbox
	Project     bool
	Set         Sandbox
	Agent       string
	Began, Over time.Time
	End         TryEnd
	SignIn      TrySignIn
	Problem     string
	Drew        bool
	tab         Tab
	tail        []StartStep
}

func (t *SandboxTry) Pane() *Pane { return &t.tab.Panes[0] }

func (t *SandboxTry) PaneID() ID { return t.tab.Panes[0].ID }

func (t *SandboxTry) Log() string {
	p := t.Pane()
	for _, log := range []string{p.Sandbox.Log, p.Starting.Log, p.LastStart.Log, p.StartErrorOutput} {
		if strings.TrimSpace(log) != "" {
			return log
		}
	}
	return ""
}

func (t *SandboxTry) Going() bool { return t.End == TryGoing }

func (t *SandboxTry) Waits() bool {
	p := t.Pane()
	return t.Going() && (p.Starting.WaitsForSignIn() || p.Sandbox.Phase == PhaseNeedsGrant)
}

func (t *SandboxTry) Steps() []StartStep {
	p := t.Pane()
	own := p.Starting.Steps
	if !p.Starting.Active() {
		own = t.tail
	}
	out := slices.Clone(p.Sandbox.Steps)
	for _, st := range own {
		if st.Name != StepWaiting {
			out = append(out, st)
		}
	}
	switch t.End {
	case TryWorks:
		return stepsDone(out, t.Over)
	case TryFailed:
		if t.Drew {
			out = stepsBeforeProgram(out)
		}
		return stepsFailed(out, t.Over)
	}
	return out
}

func stepsDone(steps []StartStep, at time.Time) []StartStep {
	for i := range steps {
		switch st := &steps[i]; st.State {
		case StepNow:
			st.State, st.Took = StepDone, max(at.Sub(st.Began), 0)
		case StepTodo:
			st.State = StepDone
		}
	}
	return steps
}

func stepsBeforeProgram(steps []StartStep) []StartStep {
	i := slices.IndexFunc(steps, func(st StartStep) bool { return st.Name == StepClaudeStarting })
	if i < 0 {
		return steps
	}
	for j := range steps[:i] {
		switch st := &steps[j]; st.State {
		case StepNow:
			st.State, st.Waits = StepDone, nil
			if steps[i].State == StepTodo {
				steps[i].State, steps[i].Began = StepNow, st.Began
			}
		case StepTodo:
			st.State = StepDone
		}
	}
	return steps
}

func stepsFailed(steps []StartStep, at time.Time) []StartStep {
	if slices.ContainsFunc(steps, func(st StartStep) bool { return st.State == StepFailed }) {
		return steps
	}
	for i := range steps {
		if st := &steps[i]; st.State == StepNow || st.State == StepWaitsForYou {
			st.State, st.Took, st.Waits = StepFailed, max(at.Sub(st.Began), 0), nil
			return steps
		}
	}
	for i := range steps {
		if steps[i].State == StepTodo {
			steps[i].State = StepFailed
			return steps
		}
	}
	return steps
}

type TrySandbox struct {
	SpaceID    ID
	WorktreeID ID
	From       TryFrom
	CardID     ID
	Was        *Sandbox
	Set        *Sandbox
	Project    bool
	Agent      string
}

type EndSandboxTry struct {
	PaneID  ID
	End     TryEnd
	SignIn  TrySignIn
	Problem string
	Drew    bool
}

type DropSandboxTry struct{ SpaceID ID }

type SandboxTryBack struct{ SpaceID ID }

type SandboxTryOnMac struct{ SpaceID ID }

type RequestSandboxTry struct{ SpaceID ID }

type SandboxTryRequested struct{ SpaceID ID }

type SandboxTryStarted struct{ SpaceID, PaneID ID }

type SandboxTryEnded struct {
	SpaceID, PaneID ID
	End             TryEnd
}

func (TrySandbox) isCommand()        {}
func (EndSandboxTry) isCommand()     {}
func (DropSandboxTry) isCommand()    {}
func (SandboxTryBack) isCommand()    {}
func (SandboxTryOnMac) isCommand()   {}
func (RequestSandboxTry) isCommand() {}

func (SandboxTryRequested) isEvent() {}
func (SandboxTryStarted) isEvent()   {}
func (SandboxTryEnded) isEvent()     {}

func (s *State) SandboxTryOf(space ID) (*SandboxTry, bool) {
	for i := range s.Tries {
		if s.Tries[i].SpaceID == space {
			return &s.Tries[i], true
		}
	}
	return nil, false
}

func (s *State) SandboxTryOfPane(pane ID) (*SandboxTry, bool) {
	for i := range s.Tries {
		if t := &s.Tries[i]; t.Going() && t.PaneID() == pane {
			return t, true
		}
	}
	return nil, false
}

func (s *State) tryTabOfPane(pane ID) (*Space, *Worktree, *Tab) {
	t, ok := s.SandboxTryOfPane(pane)
	if !ok {
		return nil, nil, nil
	}
	sp, wt := s.worktree(t.WorktreeID)
	if wt == nil || sp.ID != t.SpaceID {
		return nil, nil, nil
	}
	return sp, wt, &t.tab
}

func (a *applier) applySandboxTry(cmd Command) error {
	switch c := cmd.(type) {
	case RequestSandboxTry:
		sp := a.s.space(c.SpaceID)
		if sp == nil {
			return NotFoundError{"space", c.SpaceID}
		}
		if !sp.Sandbox.On() {
			return ValidationError{sp.Name + " has no sandbox to try"}
		}
		a.emit(SandboxTryRequested{SpaceID: sp.ID})
		return nil
	case TrySandbox:
		return a.trySandbox(c)
	case EndSandboxTry:
		t, ok := a.s.SandboxTryOfPane(c.PaneID)
		if !ok {
			return NotFoundError{"try of a sandbox in pane", c.PaneID}
		}
		a.keepTryTail(c.PaneID)
		t.End, t.SignIn, t.Problem, t.Drew, t.Over = c.End, c.SignIn, strings.TrimSpace(c.Problem), c.Drew, a.now
		a.emit(SandboxTryEnded{SpaceID: t.SpaceID, PaneID: c.PaneID, End: c.End})
		return nil
	case DropSandboxTry:
		a.dropSandboxTry(c.SpaceID)
		return nil
	case SandboxTryBack:
		t, ok := a.s.SandboxTryOf(c.SpaceID)
		if !ok || t.Was == nil {
			return ValidationError{"this sandbox has nothing to go back to"}
		}
		sp, ok := a.s.Space(c.SpaceID)
		if !ok {
			return NotFoundError{"space", c.SpaceID}
		}
		was, project := backFrom(sp.Sandbox, *t.Was, t.Set), t.Project
		if err := a.applySandbox(SetSpaceSandbox{SpaceID: c.SpaceID, Sandbox: was, Project: project, back: true}); err != nil {
			return err
		}
		a.dropSandboxTry(c.SpaceID)
		return nil
	case SandboxTryOnMac:
		return a.trySandboxOnMac(c.SpaceID)
	}
	return ErrUnknownCommand
}

func (a *applier) trySandboxOnMac(space ID) error {
	was, ok := a.s.SandboxTryOf(space)
	if !ok || was.End != TryFailed {
		return ValidationError{"no try of this sandbox failed"}
	}
	t := *was
	sp, wt := a.s.worktree(t.WorktreeID)
	if wt == nil || sp.ID != space {
		return NotFoundError{"worktree", t.WorktreeID}
	}
	if !a.s.WorktreePlace(*wt).HasMacSandbox() {
		return ValidationError{"the Mac sandbox is only on this Mac"}
	}
	set := sp.Sandbox
	set.Type, set.Edits = SandboxMac, EditsAsk
	if err := a.applySandbox(SetSpaceSandbox{SpaceID: space, Sandbox: set, back: true}); err != nil {
		return err
	}
	next := TrySandbox{SpaceID: space, WorktreeID: t.WorktreeID, From: t.From, CardID: t.CardID, Was: t.Was, Set: &t.Set, Agent: t.Agent}
	if t.Project {
		next.Was = nil
	}
	return a.trySandbox(next)
}

func backFrom(now, was, set Sandbox) Sandbox {
	edits := now.Edits
	out, before, after := reflect.ValueOf(&now).Elem(), reflect.ValueOf(was), reflect.ValueOf(set)
	for i := range out.NumField() {
		if !reflect.DeepEqual(before.Field(i).Interface(), after.Field(i).Interface()) {
			out.Field(i).Set(before.Field(i))
		}
	}
	if now.Edits == EditsAllow {
		now.Edits = edits
	}
	return now
}

func (a *applier) dropWorkedTries() {
	a.s.Tries = slices.DeleteFunc(a.s.Tries, func(t SandboxTry) bool { return t.From == TryByCard && t.End == TryWorks })
}

func (a *applier) trySandbox(c TrySandbox) error {
	sp := a.s.space(c.SpaceID)
	if sp == nil {
		return NotFoundError{"space", c.SpaceID}
	}
	if !sp.Sandbox.On() {
		return ValidationError{sp.Name + " has no sandbox to try"}
	}
	if own, wt := a.s.worktree(c.WorktreeID); wt == nil || own.ID != sp.ID {
		return NotFoundError{"worktree", c.WorktreeID}
	}
	a.dropSandboxTry(sp.ID)
	set := sp.Sandbox
	if c.Set != nil {
		set = *c.Set
	}
	pane := Pane{ID: a.s.newID("pane"), Kind: PaneAgent, Name: c.Agent, SessionID: NewSessionID()}
	a.s.Tries = append(a.s.Tries, SandboxTry{
		SpaceID: sp.ID, WorktreeID: c.WorktreeID, From: c.From, CardID: c.CardID, Sandbox: sp.Sandbox, Was: c.Was, Set: set, Project: c.Project,
		Agent: c.Agent, Began: a.now, tab: Tab{ID: a.s.newID("tab"), Title: c.Agent, Panes: []Pane{pane}},
	})
	a.emit(SandboxTryStarted{SpaceID: sp.ID, PaneID: pane.ID})
	return nil
}

func (a *applier) dropSandboxTry(space ID) {
	i := slices.IndexFunc(a.s.Tries, func(t SandboxTry) bool { return t.SpaceID == space })
	if i < 0 {
		return
	}
	t := a.s.Tries[i]
	a.s.Tries = slices.Delete(slices.Clone(a.s.Tries), i, i+1)
	if t.Going() {
		a.emit(SandboxTryEnded{SpaceID: space, PaneID: t.PaneID()})
	}
}

func (a *applier) keepTryTail(pane ID) {
	if t, ok := a.s.SandboxTryOfPane(pane); ok && t.Pane().Starting.Active() {
		t.tail = slices.Clone(t.Pane().Starting.Steps)
	}
}
