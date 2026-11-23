package core

import (
	"fmt"
	"slices"
	"strings"
)

const InterruptedNoticeKind = "interrupted"

const agentsWindow = "agents"

func (s *State) agentsWindowOpen() bool {
	return s.OpenToolWindows == nil || slices.Contains(s.OpenToolWindows, agentsWindow)
}

const DefaultResumePrompt = "continue"

const (
	AfterRestartMark   = ""
	AfterRestartResume = "resume"
	AfterRestartIdle   = "idle"
)

func (st Settings) ResumePromptText() string {
	if st.ResumePrompt == "" {
		return DefaultResumePrompt
	}
	return st.ResumePrompt
}

func (s *State) Interrupted() int {
	n := 0
	for _, ag := range s.Agents {
		if ag.Status == Interrupted {
			n++
		}
	}
	return n
}

func (ag *Agent) waitedInTheBackground() []string {
	if len(ag.Running) == 0 || ag.Shells == 0 {
		return nil
	}
	return slices.Clone(ag.Running)
}

func (ag Agent) InterruptedWhy() string {
	what := make([]string, len(ag.CutWaiting))
	for i, r := range ag.CutWaiting {
		what[i] = strings.TrimRight(r, ". ")
	}
	switch len(what) {
	case 0:
		return "its turn did not finish"
	case 1:
		return "the command it waited for did not finish: " + what[0]
	}
	return fmt.Sprintf("the %d commands it waited for did not finish: %s", len(what), strings.Join(what, "; "))
}

type AgentsRestarted struct{}

type ResumeInterrupted struct{ AgentID ID }

type DismissInterrupted struct{ AgentID ID }

type SetRestartSettings struct {
	After  string
	Prompt string
}

func (AgentsRestarted) isCommand()    {}
func (ResumeInterrupted) isCommand()  {}
func (DismissInterrupted) isCommand() {}
func (SetRestartSettings) isCommand() {}

func (a *applier) applyRestart(cmd Command) error {
	switch c := cmd.(type) {
	case AgentsRestarted:
		a.continuesRestarted()
		a.cardsRestarted()
		a.markOldResults()
		a.asksRestarted()
		a.holdsRestarted()
		mode := a.s.Settings.AfterRestart
		for i := range a.s.Agents {
			ag := &a.s.Agents[i]
			waited := ag.waitedInTheBackground()
			ag.Running, ag.Shells, ag.ShellCommands = nil, 0, nil
			switch {
			case ag.Status == Working || ag.Status == Blocked:
				if mode == AfterRestartIdle {
					a.setStatus(ag, Idle)
					continue
				}
				a.setStatus(ag, Interrupted)
			case waited != nil && (ag.Status == Done || ag.Status == Idle) && mode != AfterRestartIdle:
				a.setStatus(ag, Interrupted)
				ag.CutWaiting = waited
			}
		}
		if a.s.Interrupted() == 0 {
			return nil
		}
		if mode == AfterRestartResume {
			a.resumeInterrupted("")
		}
		if !a.s.agentsWindowOpen() {
			a.interruptedNotice(mode == AfterRestartResume)
		}
		return nil
	case ResumeInterrupted:
		if c.AgentID != "" && a.s.agent(c.AgentID) == nil {
			return NotFoundError{"agent", c.AgentID}
		}
		a.resumeInterrupted(c.AgentID)
		if c.AgentID == "" {
			a.dropInterruptedNotice()
		}
		return nil
	case DismissInterrupted:
		if c.AgentID != "" && a.s.agent(c.AgentID) == nil {
			return NotFoundError{"agent", c.AgentID}
		}
		for i := range a.s.Agents {
			ag := &a.s.Agents[i]
			if ag.Status == Interrupted && !ag.Resuming && (c.AgentID == "" || ag.ID == c.AgentID) {
				a.doneWith(ag)
			}
		}
		return nil
	case SetRestartSettings:
		if !slices.Contains([]string{AfterRestartMark, AfterRestartResume, AfterRestartIdle}, c.After) {
			return ValidationError{fmt.Sprintf("unknown restart setting %q", c.After)}
		}
		prompt := strings.TrimSpace(c.Prompt)
		if prompt == DefaultResumePrompt {
			prompt = ""
		}
		a.s.Settings.AfterRestart, a.s.Settings.ResumePrompt = c.After, prompt
		a.emit(SettingsChanged{})
		return nil
	}
	return ErrUnknownCommand
}

func (a *applier) resumeInterrupted(id ID) {
	for i := range a.s.Agents {
		ag := &a.s.Agents[i]
		if ag.Status != Interrupted || ag.Resuming || (id != "" && ag.ID != id) {
			continue
		}
		ag.Resuming = true
		ag.Outbox = append(ag.Outbox, OutboxItem{ID: a.s.newID("ob"), WorktreeID: ag.WorktreeID, Text: a.s.Settings.ResumePromptText(), Created: a.now})
		a.emit(OutboxChanged{ag.ID})
		a.emit(PaneChanged{ag.PaneID})
	}
}

func (a *applier) interruptedNotice(resumed bool) {
	a.dropInterruptedNotice()
	var names []string
	var first ID
	for i := range a.s.Agents {
		ag := &a.s.Agents[i]
		if ag.Status != Interrupted {
			continue
		}
		if first == "" {
			first = ag.ID
		}
		names = append(names, a.s.agentTitle(ag))
	}
	if len(names) == 0 {
		return
	}
	n := Notice{Kind: InterruptedNoticeKind, Info: true}
	prompt := fmt.Sprintf("%q", a.s.Settings.ResumePromptText())
	show := NoticeAction{Label: "Show", Plain: true, Cmd: FocusAgent{ID: first}}
	if len(names) == 1 {
		n.Title = names[0] + " was interrupted by the restart"
		n.Body = "Resume types " + prompt + " into its session."
		n.Actions = []NoticeAction{{Label: "Resume", Cmd: ResumeInterrupted{}}, show}
	} else {
		n.Title = fmt.Sprintf("%d agents were interrupted by the restart", len(names))
		n.Body = strings.Join(names, "\n") + "\nResume All types " + prompt + " into each session."
		n.Actions = []NoticeAction{{Label: "Resume All", Cmd: ResumeInterrupted{}}, show}
	}
	if resumed {
		n.Title += " and resumed"
		n.Body = strings.Replace(strings.Replace(n.Body, "Resume All types ", "bento typed ", 1), "Resume types ", "bento typed ", 1)
		n.Actions = []NoticeAction{show}
	}
	n.ID = a.s.newID("notice")
	a.s.Notices = append(a.s.Notices, n)
	a.emit(NoticesChanged{})
}

func (a *applier) dropInterruptedNotice() {
	before := len(a.s.Notices)
	a.s.Notices = slices.DeleteFunc(a.s.Notices, func(n Notice) bool { return n.Kind == InterruptedNoticeKind })
	if len(a.s.Notices) != before {
		a.emit(NoticesChanged{})
	}
}
