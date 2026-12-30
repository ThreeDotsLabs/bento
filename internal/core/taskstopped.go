package core

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

type StartTaskAgain struct {
	PaneID ID
	Prompt string
}

func (StartTaskAgain) isCommand() {}

const StartCancelledWords = "You cancelled the start."

func (ps PaneSandbox) StartCancelled() bool {
	return ps.Phase == PhaseBlocked && ps.Problem == StartCancelledWords
}

func (s *State) AgentGone(ag *Agent) (DidntStart, bool) {
	p := s.pane(ag.PaneID)
	if p == nil || ag.Asleep || p.EngineWait != "" || p.StopLeft != nil || p.StartErrorStopped || p.StartErrorAttach {
		return DidntStart{}, false
	}
	kind := AgentKindOfName(ag.Name)
	switch {
	case p.DidntStart():
		return DidntStartWords(kind.Display(), p.StartError), true
	case p.Sandbox.Phase == PhaseBlocked && !p.Sandbox.Unattached && !p.Sandbox.StartCancelled():
		return DidntStartWords(kind.Display(), p.Sandbox.Problem), true
	case p.RemEnvEnded:
		place := "its remote environment"
		if _, wt, _, ok := s.Pane(p.ID); ok {
			if h, ok := s.RemEnv(wt.RemEnv); ok {
				place = h.Name
			}
		}
		return DidntStart{Head: kind.Name() + " ended on " + place}, true
	case ag.Exited:
		return DidntStart{Head: kind.Name() + " exited"}, true
	}
	return DidntStart{}, false
}

func (s *State) TaskStopped(ag *Agent) (why DidntStart, since time.Time, ok bool) {
	for i := range ag.Outbox {
		if it := &ag.Outbox[i]; it.FirstTask {
			why, ok = s.AgentGone(ag)
			if ok && ag.QuitFirst() && !s.pane(ag.PaneID).DidntStart() && why.Why == "" && why.Said == "" {
				why.Head = QuitFirstWords(ag)
			}
			if words := s.KeptWords(ag); ok && ag.Exited && words != "" {
				why.Head = AgentKindOfName(ag.Name).Name() + " " + words
			}
			return why, it.Created, ok
		}
	}
	if ag.TaskTaken != nil && ag.Exited {
		why, ok = s.AgentGone(ag)
		return why, ag.TaskTaken.Created, ok
	}
	return DidntStart{}, time.Time{}, false
}

func (a *applier) taskTyped(ag *Agent, why Offered) {
	if ag.TaskTaken == nil {
		return
	}
	it := *ag.TaskTaken
	it.Offered = why
	it.untyped()
	ag.TaskTaken, ag.Outbox = nil, append([]OutboxItem{it}, ag.Outbox...)
	a.dropNotSure(ag)
	a.emit(OutboxChanged{ag.ID})
}

func (ag *Agent) QuitFirst() bool {
	return ag.Exited && (!ag.Ready && ag.HasTask() || slices.ContainsFunc(ag.Outbox, func(it OutboxItem) bool { return it.FirstTask && !it.Kept() }))
}

func QuitFirstWords(ag *Agent) string {
	return AgentKindOfName(ag.Name).Name() + " quit before it took your task"
}

func ExitWords(prog string, code int) string {
	switch {
	case code == -1:
		return prog + " killed"
	case code != 0:
		return fmt.Sprintf("%s exited with code %d", prog, code)
	}
	return prog + " exited"
}

func AgainLabel(p Pane) string {
	if p.Saved {
		return "Resume"
	}
	return "Try Again"
}

func (a *applier) startTaskAgain(c StartTaskAgain) error {
	p, ag := a.s.pane(c.PaneID), a.s.agentByPane(c.PaneID)
	if p == nil || ag == nil {
		return NotFoundError{"pane", c.PaneID}
	}
	if _, gone := a.s.AgentGone(ag); !gone {
		return nil
	}
	waits := ag.TaskTaken != nil
	for i := range ag.Outbox {
		if it := &ag.Outbox[i]; it.FirstTask {
			waits = true
			it.untyped()
		}
	}
	if text := strings.TrimSpace(c.Prompt); !waits && text != "" {
		if p.Saved {
			text = a.s.Settings.ResumePromptText()
		}
		ag.Outbox = append(ag.Outbox, OutboxItem{ID: a.s.newID("ob"), WorktreeID: ag.WorktreeID, Text: text, Images: ImagesIn(text, nil), FirstTask: true, Resume: p.Saved, Created: a.now})
		a.emit(OutboxChanged{ag.ID})
	}
	return a.apply(RestartPane{PaneID: c.PaneID})
}
