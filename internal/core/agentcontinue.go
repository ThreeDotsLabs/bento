package core

import (
	"cmp"
	"slices"
	"strings"
	"time"
)

type PendingContinue struct {
	WorktreeID ID            `json:"worktreeId"`
	Name       string        `json:"name"`
	Goes       bool          `json:"goes,omitempty"`
	Files      []string      `json:"files,omitempty"`
	Open       bool          `json:"open,omitempty"`
	Part       string        `json:"part,omitempty"`
	Message    string        `json:"message,omitempty"`
	Images     []PromptImage `json:"images,omitempty"`
	Effort     string        `json:"effort,omitempty"`
	CardID     ID            `json:"cardId,omitempty"`
	RowID      ID            `json:"rowId,omitempty"`
	Since      time.Time     `json:"since"`
	Starting   bool          `json:"starting,omitempty"`
	Session    string        `json:"session,omitempty"`
	Pane       ID            `json:"pane,omitempty"`
	Fork       bool          `json:"fork,omitempty"`
}

func (c PendingContinue) ByHand() bool { return c.CardID == "" }

type ForkOf struct {
	Session string `json:"session"`
	Dir     string `json:"dir,omitempty"`
}

func (f *ForkOf) clone() *ForkOf {
	if f == nil {
		return nil
	}
	c := *f
	return &c
}

func (c PendingContinue) clone() PendingContinue {
	c.Files = slices.Clone(c.Files)
	return c
}

type WaitToContinue struct {
	PaneID   ID
	Continue PendingContinue
}

type CancelContinue struct{ PaneID ID }

type ContinueEnded struct{ PaneID ID }

type AgentWentOn struct{ PaneID ID }

type OpenContinue struct {
	PaneID         ID
	Dir            string
	Message, Title string
	Images         []PromptImage
}

type ForgetFork struct{ PaneID ID }

type ClaudeChecked struct {
	NoFork  bool
	Version string
}

type ClaudeVersion struct{ Version string }

func (WaitToContinue) isCommand() {}
func (ForgetFork) isCommand()     {}
func (CancelContinue) isCommand() {}
func (ContinueEnded) isCommand()  {}
func (AgentWentOn) isCommand()    {}
func (OpenContinue) isCommand()   {}
func (ClaudeChecked) isCommand()  {}

type ContinueRequested struct {
	PaneID   ID
	Continue PendingContinue
}

type ContinueCancelled struct {
	PaneID   ID
	Continue PendingContinue
}

type ContinueDidntRun struct {
	PaneID   ID
	Agent    string
	Continue PendingContinue
}

func (ContinueRequested) isEvent() {}
func (ContinueCancelled) isEvent() {}
func (ContinueDidntRun) isEvent()  {}

func (s *State) ContinueRefused(paneID ID) string {
	return s.ContinueRefusedFor(paneID, "", "")
}

func (s *State) ContinueRefusedFor(paneID, cardID, rowID ID) string {
	_, _, p, ok := s.Pane(paneID)
	_, found := s.AgentForPane(paneID)
	if !ok || !found || p.Kind != PaneAgent {
		return "only an agent's conversation goes on in another worktree"
	}
	if why := s.conversationRefused(paneID, cardID, rowID); why != "" {
		return why
	}
	return s.ContinueApart(paneID)
}

func (s *State) conversationRefused(paneID, cardID, rowID ID) string {
	_, _, p, _ := s.Pane(paneID)
	ag, _ := s.AgentForPane(paneID)
	card, row, running := s.continueRowRunning(paneID)
	running = running && (card.ID != cardID || row.ID != rowID)
	making, made := s.continueMaking(paneID)
	switch {
	case p.ContinueNext != nil && p.ContinueNext.Fork && p.ContinueNext.Starting:
		return "a fork of it is starting already"
	case p.ContinueNext != nil && p.ContinueNext.Fork:
		return ForkWaitsWords
	case p.ContinueNext != nil && p.ContinueNext.Starting:
		return "it is starting in " + p.ContinueNext.Name + " already"
	case p.ContinueNext != nil:
		return OneWaitsWords(p.ContinueNext.Name)
	case running:
		return OneWaitsWords(strings.TrimSpace(row.Param("branch")))
	case made:
		return OneWaitsWords(making)
	case s.ContinueCantFork(paneID) != "":
		return s.ContinueCantFork(paneID) + "; update Claude Code"
	case p.StartUnderway():
		return cmpOr(ag.Name, string(AgentClaude)) + " is starting: there is no conversation to take along yet"
	case !p.Saved:
		return "the conversation isn't saved yet: there was no turn in it"
	case !PlainSessionID(p.SessionID):
		return "the session id isn't a plain id, so bento makes no file name or argument of it"
	}
	return ""
}

func (s *State) continueRowRunning(paneID ID) (ApprovalCard, ApprovalItem, bool) {
	for _, card := range s.Approvals {
		if card.Caller != paneID || !card.Running() {
			continue
		}
		for _, it := range card.Items {
			if it.Result == ResultRunning && Continues(it) {
				return card, it, true
			}
		}
	}
	return ApprovalCard{}, ApprovalItem{}, false
}

func (s *State) ContinueHolds(paneID ID) (PendingContinue, bool) {
	p := s.pane(paneID)
	if p == nil || p.ContinueNext == nil || !p.ContinueNext.Starting {
		return PendingContinue{}, false
	}
	return p.ContinueNext.clone(), true
}

func (s *State) ContinueWaitsOn(card ApprovalCard) (PendingContinue, bool) {
	if !card.Running() {
		return PendingContinue{}, false
	}
	p := s.pane(card.Caller)
	if p == nil || p.ContinueNext == nil || p.ContinueNext.Starting || p.ContinueNext.CardID != card.ID {
		return PendingContinue{}, false
	}
	if it, ok := card.Item(p.ContinueNext.RowID); !ok || it.Result != ResultRunning {
		return PendingContinue{}, false
	}
	return p.ContinueNext.clone(), true
}

func (s *State) ContinueEdge(paneID ID) (from, to Sandbox, kind AgentKind, crosses bool) {
	sp, _, _, ok := s.Pane(paneID)
	if !ok {
		return Sandbox{}, Sandbox{}, AgentClaude, false
	}
	from, kind = s.RestartCrossing(paneID, RestartWithoutSandbox)
	if s.RunsUnsandboxed(paneID) {
		from = Sandbox{}
	}
	to = sp.Sandbox
	same := from.Type == to.Type && (!from.On() || from.Home == to.Home)
	return from, to, kind, !same
}

func (s *State) ContinueApart(paneID ID) string {
	if why := s.apartWhy(paneID); why != "" {
		return "can't continue there: " + why
	}
	return ""
}

func (s *State) apartWhy(paneID ID) string {
	from, to, kind, crosses := s.ContinueEdge(paneID)
	if !crosses {
		return ""
	}
	ag, _ := s.AgentForPane(paneID)
	who := cmpOr(ag.Name, string(AgentClaude))
	switch {
	case to.Conversations(kind) == ConversationsApart:
		return "this space's " + to.Type.Name() + " agents start without a saved home, so the conversation can't come along"
	case from.Conversations(kind) == ConversationsApart:
		return who + " runs in " + from.Type.Name() + " without a saved home, so the conversation can't come along"
	case kind == AgentOpencode:
		return "OpenCode's conversation crosses a sandbox's edge only with a restart of its tab"
	}
	return ""
}

func (s *State) ContinueCantFork(paneID ID) string {
	if s.ClaudeCantFork == nil {
		return ""
	}
	_, _, p, ok := s.Pane(paneID)
	ag, found := s.AgentForPane(paneID)
	if !ok || !found || cmp.Or(p.AgentRan, AgentKindOfName(ag.Name)) != AgentClaude {
		return ""
	}
	return NoForkWhy(s.ClaudeCantFork.Version)
}

func NoForkWhy(version string) string {
	version = strings.TrimSuffix(strings.TrimSpace(version), " (Claude Code)")
	return "this Claude Code (" + cmpOr(version, "its version unknown") + ") can't fork a conversation: it has no --fork-session"
}

func LaunchCantForkWhy(kind AgentKind, space, command string) string {
	if kind == AgentCodex || kind == AgentOpencode {
		return "this " + kind.Name() + " (" + command + ") runs without bento's session controls, which fork a conversation"
	}
	return space + "'s agent command (" + command + ") is a wrapper: bento can't tell it to fork a conversation"
}

func NoForkerWhy(kind AgentKind) string {
	return kind.Name() + " can't fork a conversation"
}

func OneWaitsWords(worktree string) string {
	return "one already waits for this turn: " + worktree
}

func (a *applier) applyContinue(cmd Command) error {
	switch c := cmd.(type) {
	case WaitToContinue:
		return a.waitToContinue(c)
	case ForkConversation:
		return a.forkConversation(c)
	case ContinueByHand:
		return a.continueByHand(c)
	case CancelContinue:
		p := a.s.pane(c.PaneID)
		if p == nil {
			return NotFoundError{"pane", c.PaneID}
		}
		if p.ContinueNext == nil {
			return nil
		}
		if p.ContinueNext.Starting {
			return ValidationError{"it is starting in " + p.ContinueNext.Name + " already: nothing waits to cancel"}
		}
		was := p.ContinueNext.clone()
		p.ContinueNext = nil
		a.emit(PaneChanged{p.ID})
		a.emit(ContinueCancelled{PaneID: p.ID, Continue: was})
		return nil
	case ContinueEnded:
		p := a.s.pane(c.PaneID)
		if p == nil {
			return NotFoundError{"pane", c.PaneID}
		}
		if p.ContinueNext != nil {
			p.ContinueNext = nil
			a.emit(PaneChanged{p.ID})
			if ag := a.s.agentByPane(p.ID); ag != nil && len(ag.Outbox) > 0 {
				a.emit(OutboxChanged{ag.ID})
			}
		}
		return nil
	case AgentWentOn:
		return a.agentWentOn(c)
	case ForgetFork:
		a.forgetFork(c)
		return nil
	case OpenContinue:
		return a.openContinue(c)
	case ClaudeChecked:
		a.s.ClaudeCantFork = nil
		if c.NoFork {
			a.s.ClaudeCantFork = &ClaudeVersion{Version: c.Version}
		}
		return nil
	case TakeContinueWords:
		if p := a.s.pane(c.PaneID); p != nil {
			p.ContinueWords = ""
		}
		return nil
	}
	return ErrUnknownCommand
}

func (a *applier) waitToContinue(c WaitToContinue) error {
	if c.Continue.Fork {
		return a.waitToFork(c)
	}
	if why := a.s.ContinueRefusedFor(c.PaneID, c.Continue.CardID, c.Continue.RowID); why != "" {
		return ValidationError{why}
	}
	sp, own, _, _ := a.s.Pane(c.PaneID)
	tsp, target := a.s.worktree(c.Continue.WorktreeID)
	switch {
	case target == nil:
		return NotFoundError{"worktree", c.Continue.WorktreeID}
	case tsp.ID != sp.ID:
		return ValidationError{target.DisplayName() + " is in " + tsp.Name + ": a conversation goes on in a worktree of its own space, " + sp.Name}
	case target.ID == own.ID:
		return ValidationError{"the conversation is in " + own.DisplayName() + " already: it goes on in another worktree"}
	case target.Removing:
		return ValidationError{target.DisplayName() + " is being removed"}
	case target.Gone:
		return ValidationError{target.DisplayName() + " was removed outside bento"}
	}
	for i := range a.s.Agents {
		if ag := &a.s.Agents[i]; ag.WorktreeID == target.ID {
			return ValidationError{"an agent works in " + target.DisplayName() + " already (" + cmpOr(ag.Name, string(AgentClaude)) + ", " + ag.Status.String() + ")"}
		}
	}
	a.putContinue(c.PaneID, c.Continue.clone(), target.DisplayName())
	return nil
}

func (a *applier) putContinue(paneID ID, next PendingContinue, name string) {
	p := a.s.pane(paneID)
	next.Name, next.Since = name, a.now
	next.Starting, next.Session, next.Pane = false, "", ""
	p.ContinueNext = &next
	if next.ByHand() {
		p.ContinueWords = ""
	}
	a.emit(PaneChanged{p.ID})
	if ag := a.s.agentByPane(p.ID); ag != nil && !ag.InTurn() {
		a.startContinue(p)
	}
}

func (a *applier) startContinue(p *Pane) {
	p.ContinueNext.Starting, p.ContinueNext.Session = true, p.SessionID
	a.emit(PaneChanged{p.ID})
	a.emit(ContinueRequested{PaneID: p.ID, Continue: p.ContinueNext.clone()})
}

func (a *applier) continueTurnEnded(ag *Agent, from, to Status) {
	if to != Done && to != Idle || from != Working && from != Blocked {
		return
	}
	p := a.s.pane(ag.PaneID)
	if p == nil || p.ContinueNext == nil || p.ContinueNext.Starting {
		return
	}
	a.startContinue(p)
}

func (a *applier) continuesRestarted() {
	for i := range a.s.Agents {
		ag := &a.s.Agents[i]
		p := a.s.pane(ag.PaneID)
		if p == nil || p.ContinueNext == nil {
			continue
		}
		c := *p.ContinueNext
		p.ContinueNext = nil
		a.emit(PaneChanged{p.ID})
		if c.ByHand() || c.Starting || c.Fork {
			a.emit(ContinueDidntRun{PaneID: p.ID, Agent: cmpOr(ag.Name, string(AgentClaude)), Continue: c})
			continue
		}
		ag.Outbox = append(ag.Outbox, OutboxItem{ID: a.s.newID("ob"), WorktreeID: ag.WorktreeID, Text: continueDidntRun(c), Created: a.now})
		a.emit(OutboxChanged{ag.ID})
	}
}

func continueDidntRun(c PendingContinue) string {
	return "bento: the start in " + c.Name + " didn't run: bento quit while it waited for your turn to end. Nothing moved and nothing started; " + c.Name + " stays as it is. To go on there, stage it again with create_worktrees."
}

func (a *applier) agentWentOn(c AgentWentOn) error {
	p := a.s.pane(c.PaneID)
	ag := a.s.agentByPane(c.PaneID)
	if p == nil || ag == nil {
		return NotFoundError{"agent", c.PaneID}
	}
	next := p.ContinueNext
	if next == nil || !next.Goes || !next.Starting {
		return ValidationError{a.s.agentTitle(ag) + " went on nowhere: only an agent whose conversation went on in another worktree closes so"}
	}
	name := next.Name
	if err := a.closePane(ClosePane{PaneID: c.PaneID, Now: true}); err != nil {
		return err
	}
	if i := slices.IndexFunc(a.s.Recent, func(r RecentTab) bool { return r.Closed && r.PaneID == c.PaneID }); i >= 0 {
		a.s.Recent[i].WentOnIn = name
	}
	return nil
}

func (a *applier) forgetFork(c ForgetFork) {
	i := slices.IndexFunc(a.s.Recent, func(r RecentTab) bool { return r.Closed && slices.Contains(r.paneIDs(), c.PaneID) })
	if i < 0 {
		return
	}
	tab := a.s.Recent[i].TabID
	if !a.s.Recent[i].ParkedUntil.IsZero() {
		_ = a.expireParked(ExpireParked{TabIDs: []ID{tab}})
	}
	a.s.Recent = slices.DeleteFunc(a.s.Recent, func(r RecentTab) bool { return r.Closed && r.TabID == tab })
}

func (a *applier) openContinue(c OpenContinue) error {
	p := a.s.pane(c.PaneID)
	ag := a.s.agentByPane(c.PaneID)
	if p == nil || ag == nil {
		return NotFoundError{"agent", c.PaneID}
	}
	next := p.ContinueNext
	switch {
	case next == nil || !next.Starting:
		return ValidationError{a.s.agentTitle(ag) + "'s conversation goes on nowhere now: its continue doesn't run"}
	case next.Pane != "":
		return ValidationError{"it is starting in " + next.Name + " already"}
	case !PlainSessionID(next.Session):
		return ValidationError{"the session id isn't a plain id, so bento makes no file name or argument of it"}
	case next.Fork:
		return a.openFork(c, next)
	}
	_, target := a.s.worktree(next.WorktreeID)
	switch {
	case target == nil:
		return ValidationError{next.Name + " is gone: nothing started there"}
	case target.Removing:
		return ValidationError{target.DisplayName() + " is being removed: nothing started there"}
	case target.Gone:
		return ValidationError{target.DisplayName() + " was removed outside bento: nothing started there"}
	}
	for i := range a.s.Agents {
		if o := &a.s.Agents[i]; o.WorktreeID == target.ID {
			return ValidationError{"an agent works in " + target.DisplayName() + " already (" + cmpOr(o.Name, string(AgentClaude)) + ", " + o.Status.String() + "): nothing started there"}
		}
	}
	kind := cmp.Or(p.AgentRan, AgentKindOfName(ag.Name))
	before := len(a.s.Agents)
	a.openTab(target, strings.TrimSpace(c.Title), PaneAgent, "", true)
	if len(a.s.Agents) <= before || len(target.Tabs) == 0 {
		return ValidationError{"no tab opened in " + target.DisplayName()}
	}
	np := target.Tabs[len(target.Tabs)-1].only()
	np.Fork = &ForkOf{Session: next.Session, Dir: c.Dir}
	np.AgentRan, np.AgentPick, np.Effort = kind, p.AgentPick, cmp.Or(next.Effort, p.Effort)
	nag := &a.s.Agents[len(a.s.Agents)-1]
	if msg := strings.TrimSpace(c.Message); msg != "" {
		nag.Outbox = append(nag.Outbox, OutboxItem{ID: a.s.newID("ob"), WorktreeID: target.ID, Text: msg, Images: ImagesIn(msg, c.Images), Created: a.now})
		a.emit(OutboxChanged{nag.ID})
	}
	next.Pane = np.ID
	a.emit(PaneChanged{p.ID})
	return nil
}
