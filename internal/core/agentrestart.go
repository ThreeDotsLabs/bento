package core

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

type RestartSandbox uint8

const (
	RestartKeepsSandbox RestartSandbox = iota
	RestartWithoutSandbox
	RestartInItsSandbox
)

const RestartNoticeKind = "restart"

const RestartUndoFor = 10 * time.Second

type PendingRestart struct {
	Fresh   bool
	Sandbox RestartSandbox
	Wake    bool
	From    RestartFrom
	Resumed bool
}

type RestartAgents struct {
	PaneIDs []ID
	Fresh   bool
	Sandbox RestartSandbox
	Later   bool
	Wake    bool
	From    RestartFrom
}

const SelfRestartWakeWords = "you are back after the restart you asked for with restart_agents: go on from where you were."

const RestartCutWakeWords = "I restarted your program in the middle of your turn, for a restart or a switch to another account, " +
	"and resumed this conversation in the same folder, with the same files. The processes you started ended with it. " +
	CutTurnGoOn + " If you were waiting on the user's answer, ask again."

type CancelRestart struct{ PaneID ID }

type ResumeConversation struct {
	PaneID    ID
	SessionID string
	Saved     bool
	Repick    bool
	Pick      *SandboxType
	Left      *LeftConversation
}

type ConversationCarry struct {
	Move    RestartSandbox
	Sandbox Sandbox
	Kind    AgentKind
	Back    ResumeConversation
}

type CarryFailed struct {
	PaneID ID
	Move   RestartSandbox
	Why    string
	Back   ResumeConversation
}

func (CarryFailed) isCommand() {}

type LeftConversation struct {
	SessionID string `json:"sessionId"`
	Saved     bool   `json:"saved,omitempty"`
}

func (l *LeftConversation) clone() *LeftConversation {
	if l == nil {
		return nil
	}
	c := *l
	return &c
}

func (s *State) ConversationSaved(paneID ID) bool {
	_, _, p, ok := s.Pane(paneID)
	return ok && p.Saved
}

func (a *applier) conversationSaved(ag *Agent) {
	if p := a.s.pane(ag.PaneID); p != nil && !p.Saved {
		p.Saved, p.Fork = true, nil
	}
}

func (s *State) RestartCrossing(paneID ID, move RestartSandbox) (Sandbox, AgentKind) {
	sp, _, p, ok := s.Pane(paneID)
	ag, found := s.AgentForPane(paneID)
	if !ok || !found {
		return Sandbox{}, AgentClaude
	}
	kind := AgentKindOfName(ag.Name)
	switch move {
	case RestartInItsSandbox:
		return sp.Sandbox, kind
	case RestartWithoutSandbox:
		if p.SandboxPick == nil || *p.SandboxPick == sp.Sandbox.Type {
			return sp.Sandbox, kind
		}
		if !sp.Sandbox.On() {
			return Sandbox{Type: *p.SandboxPick}, kind
		}
		sb := sp.Sandbox
		sb.Type = *p.SandboxPick
		return sb, kind
	}
	return Sandbox{}, kind
}

type OpenAgentInfo struct{ PaneID ID }

func (RestartAgents) isCommand()      {}
func (CancelRestart) isCommand()      {}
func (ResumeConversation) isCommand() {}
func (OpenAgentInfo) isCommand()      {}

func (ag Agent) InTurn() bool { return ag.Status == Working || ag.Status == Blocked }

func (p Pane) StartUnderway() bool {
	return p.Sandbox.Phase == PhasePreparing || p.Sandbox.Phase == PhaseBuilding
}

func (s *State) RunsUnsandboxed(paneID ID) bool {
	sp, wt, p, ok := s.Pane(paneID)
	if !ok || !sp.Sandbox.On() || s.WorktreePlace(wt).SandboxFixedWhy() != "" {
		return false
	}
	return p.SandboxPick != nil && *p.SandboxPick == SandboxNone || p.Sandbox.Unsandboxed
}

func (s *State) RunsSandboxed(paneID ID) bool {
	sp, _, p, ok := s.Pane(paneID)
	if !ok || p.Sandbox.Unsandboxed {
		return false
	}
	if p.SandboxPick != nil {
		return *p.SandboxPick != SandboxNone
	}
	return sp.Sandbox.On()
}

func (s *State) CanRestartWithoutSandbox(paneID ID) bool {
	pl, ok := s.PlaceOfPane(paneID)
	return ok && pl.SandboxFixedWhy() == "" && s.RunsSandboxed(paneID)
}

func (a *applier) applyAgentRestart(cmd Command) error {
	switch c := cmd.(type) {
	case RestartAgents:
		return a.restartAgents(c)
	case CancelRestart:
		p := a.s.pane(c.PaneID)
		if p == nil {
			return NotFoundError{"pane", c.PaneID}
		}
		if p.RestartNext != nil {
			p.RestartNext = nil
			a.emit(PaneChanged{p.ID})
		}
		return nil
	case ResumeConversation:
		p := a.s.pane(c.PaneID)
		ag := a.s.agentByPane(c.PaneID)
		if p == nil || ag == nil {
			return NotFoundError{"agent", c.PaneID}
		}
		if why := a.s.MoveRefusesRestart(c.PaneID, a.now); why != "" {
			return a.s.refusedWith(c.PaneID, a.now, "", why)
		}
		p.SessionID, p.Saved = c.SessionID, c.Saved
		if c.Repick {
			p.SandboxPick, p.LeftInSandbox = c.Pick, c.Left
		}
		a.restartNow(p, ag, PendingRestart{})
		return nil
	case CarryFailed:
		p := a.s.pane(c.PaneID)
		ag := a.s.agentByPane(c.PaneID)
		if p == nil || ag == nil {
			return NotFoundError{"agent", c.PaneID}
		}
		p.SessionID, p.Saved = c.Back.SessionID, c.Back.Saved
		p.SandboxPick, p.LeftInSandbox = c.Back.Pick, c.Back.Left
		a.restartNow(p, ag, PendingRestart{})
		title := "Restart without a sandbox stopped"
		if c.Move == RestartInItsSandbox {
			title = "Restart in its sandbox stopped"
		}
		a.s.Notices = slices.DeleteFunc(a.s.Notices, func(o Notice) bool { return o.Kind == RestartNoticeKind })
		return a.apply(AddNotice{Notice: Notice{Kind: RestartNoticeKind, Title: title, Body: a.s.agentTitle(ag) + ": its conversation couldn't be copied across, so it resumed where it was. " + c.Why}})
	case OpenAgentInfo:
		return nil
	}
	return ErrUnknownCommand
}

func (a *applier) restartAgents(c RestartAgents) error {
	if len(c.PaneIDs) == 0 {
		return ValidationError{"no agent to restart"}
	}
	for _, id := range c.PaneIDs {
		p := a.s.pane(id)
		ag := a.s.agentByPane(id)
		if p == nil || ag == nil || p.Kind != PaneAgent {
			return NotFoundError{"agent", id}
		}
		if p.StartUnderway() && (c.Fresh || c.Sandbox != RestartKeepsSandbox) {
			return ValidationError{a.s.agentTitle(ag) + " is starting: it can only start again as it was"}
		}
		who := ""
		if len(c.PaneIDs) > 1 {
			who = a.s.agentTitle(ag)
		}
		if why := a.s.moveRefusesRestartAs(id, a.now, who); why != "" {
			return a.s.refusedWith(id, a.now, who, why)
		}
		pl, _ := a.s.PlaceOfPane(id)
		fixed := pl.SandboxFixedWhy()
		switch {
		case c.Sandbox == RestartWithoutSandbox && fixed != "":
			return ValidationError{a.s.agentTitle(ag) + " " + strings.TrimPrefix(fixed, "it ") + ", which a restart can't leave"}
		case c.Sandbox == RestartWithoutSandbox && !a.s.RunsSandboxed(id):
			return ValidationError{a.s.agentTitle(ag) + " runs without a sandbox already"}
		case c.Sandbox == RestartInItsSandbox && fixed != "":
			return ValidationError{a.s.agentTitle(ag) + " " + strings.TrimPrefix(fixed, "it ") + " already"}
		case c.Sandbox == RestartInItsSandbox && !a.s.RunsUnsandboxed(id):
			return ValidationError{a.s.agentTitle(ag) + " has no sandbox to go back to"}
		}
	}
	how := PendingRestart{Fresh: c.Fresh, Sandbox: c.Sandbox, Wake: c.Wake, From: c.From}
	var done []restarted
	for _, id := range c.PaneIDs {
		p := a.s.pane(id)
		ag := a.s.agentByPane(id)
		if p.EngineWait != "" {
			if f, ok := a.s.Engine(p.EngineWait); ok && (f.Down() || f.Phase == EnginePhaseBack) && !c.Fresh && c.Sandbox == RestartKeepsSandbox {
				continue
			}
			p.EngineWait = ""
		}
		if p.StartUnderway() {
			if err := a.apply(RestartPane{PaneID: id, Retry: true, From: c.From}); err != nil {
				return err
			}
			continue
		}
		if c.Later && ag.InTurn() {
			p.RestartNext = &how
			a.emit(PaneChanged{id})
			continue
		}
		done = append(done, a.restartNow(p, ag, how))
	}
	if len(done) > 0 {
		a.restartedNotice(done, how)
	}
	return nil
}

type restartOutcome uint8

const (
	resumedConversation restartOutcome = iota
	backInConversation
	newConversation
)

type restarted struct {
	pane ID
	out  restartOutcome
	undo ResumeConversation
}

func (a *applier) restartNow(p *Pane, ag *Agent, how PendingRestart) restarted {
	p.RestartNext = nil
	cut := ag.InTurn()
	r := restarted{pane: p.ID, undo: ResumeConversation{PaneID: p.ID, SessionID: p.SessionID, Saved: p.Saved,
		Repick: how.Sandbox != RestartKeepsSandbox, Pick: p.SandboxPick, Left: p.LeftInSandbox}}
	sb, kind := a.s.RestartCrossing(p.ID, how.Sandbox)
	place := sb.Conversations(kind)
	switch how.Sandbox {
	case RestartWithoutSandbox:
		none := SandboxNone
		p.SandboxPick = &none
	case RestartInItsSandbox:
		p.SandboxPick = nil
	}
	var carry *ConversationCarry
	switch {
	case how.Sandbox == RestartWithoutSandbox && place == ConversationsApart:
		p.LeftInSandbox = &LeftConversation{SessionID: p.SessionID, Saved: p.Saved}
		r.out = newConversation
	case how.Fresh:
		r.out = newConversation
	case how.Sandbox == RestartInItsSandbox && place == ConversationsApart && p.LeftInSandbox != nil:
		p.SessionID, p.Saved = p.LeftInSandbox.SessionID, p.LeftInSandbox.Saved
		r.out = backInConversation
	case how.Sandbox == RestartInItsSandbox && place == ConversationsApart:
		r.out = newConversation
	case how.Sandbox != RestartKeepsSandbox && place == ConversationsCarried:
		carry = &ConversationCarry{Move: how.Sandbox, Sandbox: sb, Kind: kind, Back: r.undo}
	}
	if how.Sandbox == RestartInItsSandbox {
		p.LeftInSandbox = nil
	}
	if r.out == newConversation {
		p.SessionID, p.Saved = NewSessionID(), false
	}
	ag.Ready = false
	if r.out == newConversation {
		ag.Schedule = AgentSchedule{}
	}
	ag.Asleep, ag.AsleepAt, ag.SleptByHelper = false, time.Time{}, false
	a.setStatus(ag, Idle)
	p.stopLeftGone()
	a.stoppedRunsAgain(p)
	switch {
	case r.out == newConversation:
	case how.Resumed:
	case how.Wake:
		a.rewakeAgent(ag, a.s.paneKind(p.ID), SelfRestartWakeWords)
	case cut:
		a.rewakeAgent(ag, a.s.paneKind(p.ID), RestartCutWakeWords)
	}
	a.emit(PaneRestartRequested{PaneID: p.ID, Fresh: r.out == newConversation, Carry: carry, From: how.From})
	return r
}

func (a *applier) restartTurnEnded(ag *Agent, from, to Status) {
	if to != Done && to != Idle || from != Working && from != Blocked {
		return
	}
	p := a.s.pane(ag.PaneID)
	if p == nil || p.RestartNext == nil {
		return
	}
	how := *p.RestartNext
	a.restartedNotice([]restarted{a.restartNow(p, ag, how)}, how)
}

func (a *applier) restartFoundNoConversation(paneID ID) {
	n := len(a.s.Notices)
	a.s.Notices = slices.DeleteFunc(a.s.Notices, func(o Notice) bool {
		if o.Kind != RestartNoticeKind {
			return false
		}
		for _, act := range o.Actions {
			if info, ok := act.Cmd.(OpenAgentInfo); ok && info.PaneID == paneID {
				return true
			}
		}
		return false
	})
	if len(a.s.Notices) != n {
		a.emit(NoticesChanged{})
	}
}

func (a *applier) restartedNotice(done []restarted, how PendingRestart) {
	n := Notice{Info: true, Kind: RestartNoticeKind, Until: a.now.Add(RestartUndoFor)}
	where := ""
	switch how.Sandbox {
	case RestartWithoutSandbox:
		where = " without a sandbox"
	case RestartInItsSandbox:
		where = " in " + forCount(len(done), "its sandbox", "their sandboxes")
	}
	if len(done) == 1 {
		r := done[0]
		ag := a.s.agentByPane(r.pane)
		n.Body = a.s.agentTitle(ag)
		n.Title = "Restarted" + where + " · conversation resumed"
		n.Actions = []NoticeAction{{Label: "Get Info", Cmd: OpenAgentInfo{PaneID: r.pane}, Quiet: true}}
		switch r.out {
		case newConversation:
			n.Title = "Restarted" + where + " in a new conversation"
			n.Actions = []NoticeAction{{Label: "Undo", Cmd: r.undo}}
		case backInConversation:
			n.Title = "Restarted" + where + " · back in the conversation it had there"
			n.Actions = []NoticeAction{{Label: "Undo", Cmd: r.undo}}
		}
	} else {
		var resumed, back, fresh int
		for _, r := range done {
			switch r.out {
			case resumedConversation:
				resumed++
			case backInConversation:
				back++
			default:
				fresh++
			}
		}
		head := fmt.Sprintf("Restarted %s%s", agentsCount(len(done)), where)
		switch {
		case resumed == len(done):
			n.Title = head + " · conversations resumed"
		case fresh == len(done):
			n.Title = head + " in new conversations"
		default:
			var parts []string
			if resumed > 0 {
				parts = append(parts, fmt.Sprintf("%d resumed", resumed))
			}
			if back > 0 {
				parts = append(parts, fmt.Sprintf("%d back in the one they had there", back))
			}
			if fresh > 0 {
				parts = append(parts, fmt.Sprintf("%d in a new one", fresh))
			}
			n.Title = head + " · conversations: " + strings.Join(parts, ", ")
		}
	}
	a.s.Notices = slices.DeleteFunc(a.s.Notices, func(o Notice) bool { return o.Kind == RestartNoticeKind })
	_ = a.apply(AddNotice{Notice: n})
}
