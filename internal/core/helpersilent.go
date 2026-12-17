package core

import (
	"fmt"
	"slices"
	"time"
)

type HelperSilent struct {
	Since          time.Time
	Trying, Ending bool
	DidntEnd       bool
	PID            int
	Asking         bool
}

const HelperSilentKind = "helper-silent"

const HelperSilentTitle = "Bento's daemon doesn't answer"

type SetHelperSilent struct {
	On             bool
	Trying, Ending bool
	DidntEnd       bool
	PID            int
}

func (SetHelperSilent) isCommand() {}

type RetryHelper struct{}

func (RetryHelper) isCommand() {}

type HelperRetryAsked struct{}

func (HelperRetryAsked) isEvent() {}

type AskEndHelper struct{ Open bool }

func (AskEndHelper) isCommand() {}

type EndHelper struct{}

func (EndHelper) isCommand() {}

type HelperEndAsked struct{}

func (HelperEndAsked) isEvent() {}

var errHelperAnswers = ValidationError{"Bento's daemon is responding; nothing to retry or end"}

func (a *applier) applyHelperSilent(cmd Command) error {
	switch c := cmd.(type) {
	case SetHelperSilent:
		if !c.On {
			if a.s.HelperSilent == nil {
				return nil
			}
			a.s.HelperSilent = nil
			a.dropHelperSilentNotice()
			a.emit(HelperSilentChanged{})
			return nil
		}
		first := a.s.HelperSilent == nil
		if first {
			a.s.HelperSilent = &HelperSilent{Since: a.now}
		}
		hs := a.s.HelperSilent
		hs.Trying, hs.Ending, hs.DidntEnd, hs.PID = c.Trying, c.Ending, c.DidntEnd, c.PID
		if hs.Ending {
			hs.Asking = false
		}
		if first && !a.s.agentsWindowOpen() {
			a.helperSilentNotice()
		}
		a.emit(HelperSilentChanged{})
		return nil
	case RetryHelper:
		if a.s.HelperSilent == nil {
			return errHelperAnswers
		}
		if a.s.HelperSilent.Trying || a.s.HelperSilent.Ending {
			return nil
		}
		a.s.HelperSilent.Trying = true
		a.emit(HelperRetryAsked{})
		a.emit(HelperSilentChanged{})
		return nil
	case AskEndHelper:
		if a.s.HelperSilent == nil {
			if !c.Open {
				return nil
			}
			return errHelperAnswers
		}
		a.s.HelperSilent.Asking = c.Open && !a.s.HelperSilent.Ending
		a.emit(HelperSilentChanged{})
		return nil
	case EndHelper:
		if a.s.HelperSilent == nil {
			return errHelperAnswers
		}
		if a.s.HelperSilent.Ending {
			return nil
		}
		hs := a.s.HelperSilent
		hs.Ending, hs.Trying, hs.Asking, hs.DidntEnd = true, false, false, false
		a.dropHelperSilentNotice()
		a.emit(HelperEndAsked{})
		a.emit(HelperSilentChanged{})
		return nil
	}
	return ErrUnknownCommand
}

type HelperSilentChanged struct{}

func (HelperSilentChanged) isEvent() {}

func (a *applier) helperSilentNotice() {
	a.dropHelperSilentNotice()
	agents, shells := a.s.HelperKeeps()
	n := Notice{
		Kind:  HelperSilentKind,
		Title: HelperSilentTitle,
		Body:  HelperSilentBody(agents, shells),
		Actions: []NoticeAction{
			{Label: "Try Again", Cmd: RetryHelper{}},
			{Label: "End Daemon…", Cmd: AskEndHelper{Open: true}, Plain: true},
		},
	}
	n.ID = a.s.newID("notice")
	a.s.Notices = append(a.s.Notices, n)
	a.emit(NoticesChanged{})
}

func (a *applier) dropHelperSilentNotice() {
	before := len(a.s.Notices)
	a.s.Notices = slices.DeleteFunc(a.s.Notices, func(n Notice) bool { return n.Kind == HelperSilentKind })
	if len(a.s.Notices) != before {
		a.emit(NoticesChanged{})
	}
}

func (s *State) HelperKeeps() (agents, shells int) {
	kept := s.KeptPanes()
	for i := range kept {
		if _, ok := s.AgentForPane(kept[i].ID); ok {
			agents++
		} else {
			shells++
		}
	}
	return agents, shells
}

func KeptWords(agents, shells int) string { return keptCount(agents, shells) }

func keptCount(agents, shells int) string {
	ag := fmt.Sprintf("%d agents", agents)
	if agents == 1 {
		ag = "1 agent"
	}
	sh := fmt.Sprintf("%d shell tabs", shells)
	if shells == 1 {
		sh = "1 shell tab"
	}
	switch {
	case agents > 0 && shells > 0:
		return ag + " and " + sh
	case shells > 0:
		return sh
	}
	return ag
}

func HelperSilentBody(agents, shells int) string {
	if agents+shells == 0 {
		return "New tabs start inside Bento in the meantime."
	}
	if agents+shells == 1 {
		return keptCount(agents, shells) + " waits for it and may still run there."
	}
	return keptCount(agents, shells) + " wait for it and may still run there."
}

func HelperDidntEndWords(pid int) string {
	if pid > 0 {
		return fmt.Sprintf("Bento's daemon (process %d) didn't end. End it in Activity Monitor, then press Try Again.", pid)
	}
	return "Bento's daemon didn't end. End the process \"bento daemon\" in Activity Monitor, then press Try Again."
}

func EndHelperLabel(agents, shells int) string {
	switch {
	case agents == 1:
		return "End Daemon and 1 Agent"
	case agents > 1:
		return fmt.Sprintf("End Daemon and %d Agents", agents)
	case shells == 1:
		return "End Daemon and 1 Shell Tab"
	case shells > 1:
		return fmt.Sprintf("End Daemon and %d Shell Tabs", shells)
	}
	return "End Daemon"
}

func EndHelperTitle(agents, shells int) string {
	if agents+shells == 0 {
		return "End Bento's daemon?"
	}
	return "End Bento's daemon and " + keptCount(agents, shells) + "?"
}

func EndHelperMessage(agents, shells, working int, afterRestart string) string {
	msg := "They run in the background, in Bento's daemon, which doesn't answer."
	if agents+shells == 1 {
		msg = "It runs in the background, in Bento's daemon, which doesn't answer."
	}
	if agents+shells == 0 {
		return "It isn't responding and isn't keeping any tabs Bento knows of. A new daemon starts with the next tab. This can't be undone."
	}
	if working > 0 {
		msg += " A turn in progress ends with them and can't be brought back."
	}
	if agents > 0 && shells > 0 {
		if shells == 1 {
			msg += " 1 shell tab and what runs in it end too."
		} else {
			msg += fmt.Sprintf(" %d shell tabs and what runs in them end too.", shells)
		}
	}
	if agents > 0 {
		switch afterRestart {
		case AfterRestartResume:
			msg += " The agents start again in bento with their conversations and get the Resume prompt."
		case AfterRestartIdle:
			msg += " The agents keep their conversations and wait at their prompts."
		default:
			msg += " The agents keep their conversations; Resume All starts them again."
		}
	}
	return msg + " This can't be undone."
}

func HelperWaitingWords(agent bool) string {
	if agent {
		return "Waiting for Bento's daemon, which doesn't answer. The agent may still run there."
	}
	return "Waiting for Bento's daemon, which doesn't answer. What runs in this tab may still run there."
}

const InBentoMeanwhile = "Bento's daemon doesn't answer; it ends when Bento quits"
