package core

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"
)

const InterruptedNoticeKind = "interrupted"

const agentsWindow = "agents"

func (s *State) agentsWindowOpen() bool {
	return s.OpenToolWindows == nil || slices.Contains(s.OpenToolWindows, agentsWindow)
}

const DefaultResumePrompt = "A restart cut your turn off: go on where you stopped. If you were waiting on me, ask again."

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

type ProgramExited struct {
	PaneID ID
	Code   int
}

func (ProgramExited) isCommand() {}

const HelperStopsResumed = 2

func (s *State) HelperKeepsStopping(now time.Time) bool {
	return len(recentTimes(s.HelperStops, now)) > HelperStopsResumed
}

type HelperStopped struct {
	PaneIDs []ID
	ByHand  bool
}

func (HelperStopped) isCommand() {}

type RepliesCut struct{ PaneIDs []ID }

func (RepliesCut) isCommand() {}

type AgentInterruptLogged struct {
	AgentID      ID
	Title        string
	Event, Cause string
}

func (AgentInterruptLogged) isEvent() {}

func (a *applier) interrupt(ag *Agent, cause string) {
	if ag.Status != Interrupted {
		a.logInterrupt(ag, cause)
	}
	a.setStatus(ag, Interrupted)
}

func (a *applier) logInterrupt(ag *Agent, cause string) {
	a.emit(AgentInterruptLogged{AgentID: ag.ID, Title: a.s.agentTitle(ag), Event: "interrupted", Cause: cause})
}

func (a *applier) cutTurnEnded(ag *Agent) {
	ag.CutReply = false
	mode := a.s.Settings.AfterRestart
	if mode == AfterRestartIdle {
		a.setStatus(ag, Idle)
		return
	}
	a.interrupt(ag, "Bento's daemon cut its model answer and its turn ended with an API error")
	ag.CutReply = true
	if mode == AfterRestartResume {
		a.resumeInterrupted(ag.ID)
	}
	if !a.s.agentsWindowOpen() {
		a.interruptedNotice(mode == AfterRestartResume)
	}
}

type UpdateHelper struct {
	WhenIdle bool
	To       string
}

func (UpdateHelper) isCommand() {}

type HelperWaitsDone struct{}

func (HelperWaitsDone) isCommand() {}

type HelperUpdateAsked struct{ WhenIdle bool }

func (HelperUpdateAsked) isEvent() {}

type QuitBento struct {
	EndAgents  bool
	Everywhere bool
	EndHelper  bool
}

func (QuitBento) isCommand() {}

type QuitBentoAsked struct{ EndAgents, Everywhere, EndHelper bool }

func (QuitBentoAsked) isEvent() {}

const HelperUpdateKind = "helper-update"

func HelperUpdateNotice(to, from string, agents, shells int, ends []string) Notice {
	build := to
	to, from = BuildWords(to), BuildWords(from)
	if from == "" {
		from = "an older Bento"
	}
	if agents == 0 {
		what := fmt.Sprintf("%d shell tabs", shells)
		end := fmt.Sprintf("End %d Shell Tabs and Update", shells)
		if shells == 1 {
			what, end = "1 shell tab", "End 1 Shell Tab and Update"
		}
		return Notice{
			Kind:    HelperUpdateKind,
			Title:   to + " can't take over from the daemon that runs",
			Body:    "What runs in " + what + " is in " + from + "'s daemon.",
			Ends:    "Replacing it ends that.",
			Actions: []NoticeAction{{Label: end, Cmd: UpdateHelper{}, Danger: true}},
			Remind:  &Reminder{Kind: RemindHelperUpdate, To: build},
		}
	}
	end := fmt.Sprintf("End %d Agents and Update", agents)
	if agents == 1 {
		end = "End 1 Agent and Update"
	}
	return Notice{
		Kind:  HelperUpdateKind,
		Title: to + " can't take over from the daemon that runs",
		Body:  "Tabs running in " + from + "'s daemon can't be handed over to this version. When Idle waits until no agent is active.",
		Ends:  RestartAllWords("that runs in the background", agents, shells, ends),
		Actions: []NoticeAction{
			{Label: "When Idle", Cmd: UpdateHelper{WhenIdle: true, To: build}},
			{Label: end, Cmd: UpdateHelper{}, Danger: true},
		},
		Remind: &Reminder{Kind: RemindHelperUpdate, To: build},
	}
}

func BuildWords(build string) string {
	if rest, ok := strings.CutPrefix(build, "bento"); ok && (rest == "" || rest[0] == ' ') {
		return "Bento" + rest
	}
	return build
}

func (ag Agent) InterruptedBy() string {
	if ag.CutByEngine != "" {
		return ": " + ag.CutByEngine + " stopped"
	}
	if ag.CutByHelper {
		return ": Bento's daemon stopped"
	}
	if ag.CutByExit {
		return ""
	}
	return " by the restart"
}

func (s *State) CutByRestart() []Agent {
	var out []Agent
	for _, ag := range s.Agents {
		if ag.Status == Working && !s.goesOnThroughRestart(&ag) {
			out = append(out, ag)
		}
	}
	return out
}

func (s *State) WorkingInHelper() int {
	n := 0
	for _, ag := range s.Agents {
		if ag.Status == Working && s.keptByHelper(&ag) {
			n++
		}
	}
	return n
}

func (s *State) keptByHelper(ag *Agent) bool {
	_, _, p, ok := s.Pane(ag.PaneID)
	return ok && p.HelperTerm != ""
}

func (s *State) WorkingOnRemEnvs() int {
	n := 0
	for _, ag := range s.Agents {
		if ag.Status == Working && s.RunsOnRemEnv(ag) {
			n++
		}
	}
	return n
}

func (s *State) RunsOnRemEnv(ag Agent) bool {
	_, wt, p, ok := s.Pane(ag.PaneID)
	return ok && s.WorktreePlace(wt).ServerKeepsItsPrograms() && p.RemEnvTerm != "" && p.Ended == nil && !p.RemEnvEnded
}

func (s *State) GoesOnThroughRestart(pane ID) bool {
	ag := s.agentByPane(pane)
	return ag != nil && s.goesOnThroughRestart(ag)
}

func (s *State) goesOnThroughRestart(ag *Agent) bool {
	return s.keptByHelper(ag) || s.RunsOnRemEnv(*ag)
}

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
		a.remindersRestarted()
		a.continuesRestarted()
		a.worktreeMovesRestarted()
		a.cardsRestarted()
		a.markOldResults()
		a.asksRestarted()
		a.holdsRestarted()
		mode := a.s.Settings.AfterRestart
		for i := range a.s.Agents {
			ag := &a.s.Agents[i]
			if a.s.goesOnThroughRestart(ag) {
				continue
			}
			ag.CutByHelper = false
			waited := ag.waitedInTheBackground()
			ag.Running, ag.Shells, ag.ShellCommands = nil, 0, nil
			switch {
			case ag.Status == Working || ag.Status == Blocked:
				if mode == AfterRestartIdle {
					a.setStatus(ag, Idle)
					continue
				}
				a.interrupt(ag, "bento started again while it worked, its process gone")
			case waited != nil && (ag.Status == Done || ag.Status == Idle) && mode != AfterRestartIdle:
				a.interrupt(ag, "bento started again while it waited on work in the background")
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
	case RepliesCut:
		for i := range a.s.Agents {
			ag := &a.s.Agents[i]
			if !slices.Contains(c.PaneIDs, ag.PaneID) {
				continue
			}
			if p := a.s.pane(ag.PaneID); p != nil && p.ContinueNext != nil && p.ContinueNext.Moves && !p.ContinueNext.Starting {
				continue
			}
			a.emit(AgentInterruptLogged{AgentID: ag.ID, Title: a.s.agentTitle(ag), Event: "answer-cut", Cause: "Bento's daemon cut a model answer of its"})
			switch {
			case ag.Status == Working || ag.Status == Blocked:
				ag.CutReply = true
			case (ag.Status == Done || ag.Status == Idle) && ag.TurnEndFailed:
				a.cutTurnEnded(ag)
			}
		}
		return nil
	case UpdateHelper:
		waits := ""
		if c.WhenIdle {
			waits = cmp.Or(c.To, "this bento")
		}
		if a.s.HelperWaits != waits {
			a.s.HelperWaits = waits
			a.emit(SettingsChanged{})
		}
		a.dropReminder(Reminder{Kind: RemindHelperUpdate}.KeyOf())
		a.emit(HelperUpdateAsked{WhenIdle: c.WhenIdle})
		return nil
	case HelperWaitsDone:
		if a.s.HelperWaits != "" {
			a.s.HelperWaits = ""
			a.emit(SettingsChanged{})
		}
		a.dropReminder(Reminder{Kind: RemindHelperUpdate}.KeyOf())
		return nil
	case SetStoppingAll:
		a.setStoppingAll(c)
		return nil
	case QuitBento:
		a.emit(QuitBentoAsked{EndAgents: c.EndAgents, Everywhere: c.Everywhere, EndHelper: c.EndHelper})
		return nil
	case ProgramExited:
		ag := a.s.agentByPane(c.PaneID)
		if ag == nil {
			return NotFoundError{"pane", c.PaneID}
		}
		cut := c.Code > 0 && (ag.Status == Working || ag.Status == Blocked)
		to := Idle
		if cut {
			to = Interrupted
		}
		if err := a.apply(AgentSetStatus{AgentID: ag.ID, Status: to}); err != nil {
			return err
		}
		if cut && ag.Status == Interrupted {
			ag.CutByExit = true
			a.logInterrupt(ag, fmt.Sprintf("its program ended with exit %d while it worked", c.Code))
		}
		return nil
	case HelperStopped:
		mode := a.s.Settings.AfterRestart
		if len(c.PaneIDs) > 0 && !c.ByHand {
			a.s.HelperStops = append(recentTimes(a.s.HelperStops, a.now), a.now)
		}
		var slept []ID
		for i := range a.s.Agents {
			ag := &a.s.Agents[i]
			if !slices.Contains(c.PaneIDs, ag.PaneID) {
				continue
			}
			if move, ok := a.helperStopOf(ag.PaneID); ok {
				if err := a.apply(MoveStopEnded{PaneID: ag.PaneID, Move: move}); err != nil {
					return err
				}
				continue
			}
			ag.Running, ag.Shells, ag.ShellCommands = nil, 0, nil
			if _, wt, _, ok := a.s.Pane(ag.PaneID); ok && !a.s.WorktreePlace(wt).ServerKeepsItsPrograms() && !ag.Asleep {
				ag.Asleep, ag.AsleepAt, ag.Ready = true, a.now, false
				ag.SleptByHelper = true
				slept = append(slept, ag.PaneID)
				a.emit(PaneChanged{ag.PaneID})
			}
			if ag.Status != Working && ag.Status != Blocked {
				continue
			}
			if mode == AfterRestartIdle {
				a.setStatus(ag, Idle)
				continue
			}
			why := "Bento's daemon stopped while it worked"
			if c.ByHand {
				why = "its agents were ended by hand while bento was closed"
			}
			a.interrupt(ag, why)
			ag.CutByHelper = !c.ByHand
		}
		if len(slept) > 0 {
			a.emit(AgentsSlept{PaneIDs: slept})
		}
		if a.s.Interrupted() == 0 {
			return nil
		}
		resume := mode == AfterRestartResume && len(a.s.HelperStops) <= HelperStopsResumed
		if resume {
			a.resumeInterrupted("")
		}
		if !a.s.agentsWindowOpen() {
			a.interruptedNotice(resume)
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
		if ag := a.s.agent(c.AgentID); ag != nil && a.s.MayBeDone(ag) {
			a.markStillIdle(ag)
			return nil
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
		if id == "" && a.s.paneEngineWaits(ag.PaneID) {
			continue
		}
		if p := a.s.pane(ag.PaneID); p != nil && p.ContinueNext != nil && p.ContinueNext.Moves {
			continue
		}
		if p := a.s.pane(ag.PaneID); p != nil && p.DidntStart() {
			continue
		}
		a.resumeAgent(ag, a.s.startsBeforeResume(ag))
	}
}

func (a *applier) resumeAgent(ag *Agent, starts bool) {
	ag.Resuming = true
	a.emit(PaneChanged{ag.PaneID})
	a.dropResumePrompts(ag)
	if r := ag.Rewake; r != nil && (!r.Told || !starts) {
		return
	}
	prompt := a.s.Settings.ResumePromptText()
	if f, _ := FactsOf(a.s.paneKind(ag.PaneID)); starts && f.WakesByHook && len(ag.Outbox) == 0 {
		a.wakeToResume(ag, prompt)
		return
	}
	ag.Outbox = append(ag.Outbox, OutboxItem{ID: a.s.newID("ob"), WorktreeID: ag.WorktreeID, Text: prompt, Resume: true, Created: a.now})
	a.emit(OutboxChanged{ag.ID})
}

func (s *State) startsBeforeResume(ag *Agent) bool {
	switch {
	case ag.Asleep:
		return true
	case ag.Ready:
		return false
	}
	return s.paneEngineWaits(ag.PaneID) || !s.goesOnThroughRestart(ag)
}

func (a *applier) dropResumePrompts(ag *Agent) {
	n, prompt := len(ag.Outbox), a.s.Settings.ResumePromptText()
	ag.Outbox = slices.DeleteFunc(ag.Outbox, func(it OutboxItem) bool { return it.isResume(prompt) })
	if len(ag.Outbox) != n {
		a.emit(OutboxChanged{ag.ID})
	}
}

const legacyResumePrompt = "continue"

func (it OutboxItem) isResume(prompt string) bool {
	if it.Resume {
		return true
	}
	plain := len(it.ThreadIDs) == 0 && it.CardID == "" && !it.Note && !it.Late
	return plain && (it.Text == prompt || it.Text == legacyResumePrompt)
}

func (a *applier) endResume(ag *Agent) {
	if ag.Status != Interrupted || !ag.Resuming {
		return
	}
	ag.Resuming = false
	a.dropResumePrompts(ag)
	a.dropResumeWake(ag)
	a.emit(PaneChanged{ag.PaneID})
}

func (a *applier) interruptedNotice(resumed bool) {
	a.dropInterruptedNotice()
	var names []string
	var first ID
	by := ": Bento's daemon stopped"
	for i := range a.s.Agents {
		ag := &a.s.Agents[i]
		if ag.Status != Interrupted {
			continue
		}
		if ag.CutByEngine != "" || ag.CutByExit {
			by = ag.InterruptedBy()
		} else if !ag.CutByHelper {
			by = " by the restart"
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
	show := NoticeAction{Label: "Show Tab", Plain: true, Cmd: FocusAgent{ID: first}}
	if len(names) == 1 {
		n.Title = names[0] + " was interrupted" + by
		n.Body = "Resume sends " + prompt + " to its session."
		n.Actions = []NoticeAction{{Label: "Resume", Cmd: ResumeInterrupted{}}, show}
	} else {
		n.Title = fmt.Sprintf("%d agents were interrupted", len(names)) + by
		n.Body = strings.Join(names, "\n") + "\nResume All sends " + prompt + " to each session."
		n.Actions = []NoticeAction{{Label: "Resume All", Cmd: ResumeInterrupted{}}, show}
	}
	if resumed {
		n.Title += " and resumed"
		n.Body = "Bento sent " + prompt + " to its session."
		if len(names) > 1 {
			n.Body = strings.Join(names, "\n") + "\nBento sent " + prompt + " to each session."
		}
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

func (a *applier) helperStopOf(paneID ID) (ID, bool) {
	p := a.s.pane(paneID)
	if p == nil {
		return "", false
	}
	if moveStopCurrent(p) && p.MoveStop.Helper && p.MoveStop.Failed == "" && p.MoveStop.Held == "" {
		return p.MoveStop.Move, true
	}
	if left := p.StopLeft; left != nil && !left.Silent && left.Place == HelperPlace {
		return left.Move, true
	}
	return "", false
}
