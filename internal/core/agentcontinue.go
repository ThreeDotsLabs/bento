package core

import (
	"cmp"
	"slices"
	"strings"
	"time"
)

type PendingContinue struct {
	WorktreeID    ID            `json:"worktreeId"`
	Name          string        `json:"name"`
	Goes          bool          `json:"goes,omitempty"`
	Files         []string      `json:"files,omitempty"`
	Open          bool          `json:"open,omitempty"`
	Part          string        `json:"part,omitempty"`
	Message       string        `json:"message,omitempty"`
	Images        []PromptImage `json:"images,omitempty"`
	Effort        string        `json:"effort,omitempty"`
	CardID        ID            `json:"cardId,omitempty"`
	RowID         ID            `json:"rowId,omitempty"`
	Since         time.Time     `json:"since"`
	Starting      bool          `json:"starting,omitempty"`
	Session       string        `json:"session,omitempty"`
	Took          bool          `json:"took,omitempty"`
	Pane          ID            `json:"pane,omitempty"`
	Going         string        `json:"going,omitempty"`
	Steps         []StartStep   `json:"steps,omitempty"`
	Waits         string        `json:"-"`
	Fork          bool          `json:"fork,omitempty"`
	Moves         bool          `json:"moves,omitempty"`
	OwnBranch     bool          `json:"ownBranch,omitempty"`
	RemoveThere   bool          `json:"removeThere,omitempty"`
	KeepIfIgnored bool          `json:"keepIfIgnored,omitempty"`
	From          ID            `json:"from,omitempty"`
	Ignored       []string      `json:"ignored,omitempty"`
	Shells        bool          `json:"shells,omitempty"`
	Restart       []MoveRestart `json:"restart,omitempty"`
	Replace       bool          `json:"replace,omitempty"`
	Along         ID            `json:"along,omitempty"`
	Now           bool          `json:"now,omitempty"`
	NowSince      time.Time     `json:"nowSince,omitzero"`
	Readying      bool          `json:"-"`
	Ended         bool          `json:"ended,omitempty"`
	Unconfirmed   bool          `json:"unconfirmed,omitempty"`
	Cut           bool          `json:"cut,omitempty"`
	EscUnheard    bool          `json:"escUnheard,omitempty"`
	EscAgain      time.Time     `json:"-"`
	Background    int           `json:"background,omitempty"`
	Asked         WaitKind      `json:"asked,omitempty"`
	AskedTool     string        `json:"askedTool,omitempty"`
	CardRows      int           `json:"cardRows,omitempty"`
	Phase         MovePhase     `json:"phase,omitempty"`
	Finishing     bool          `json:"-"`
	Running       bool          `json:"-"`
	Settling      bool          `json:"settling,omitempty"`
	CutCounted    bool          `json:"cutCounted,omitempty"`
	To            ID            `json:"to,omitempty"`
	ToPath        string        `json:"toPath,omitempty"`
	ID            ID            `json:"id,omitempty"`
	Copied        []string      `json:"copied,omitempty"`
	Differ        []string      `json:"differ,omitempty"`
	Keys          []string      `json:"keys,omitempty"`
	Head          string        `json:"head,omitempty"`
	Cancelled     bool          `json:"cancelled,omitempty"`
	RunsAgain     bool          `json:"runsAgain,omitempty"`
	AsksAgain     bool          `json:"asksAgain,omitempty"`
	AskedBy       string        `json:"askedBy,omitempty"`
}

func (c PendingContinue) movesAlong() bool { return c.Along != "" && c.Moves }

func (c PendingContinue) Fresh() bool { return c.Moves && c.Starting && c.Session == "" }

func (c PendingContinue) ClockSince() time.Time {
	if len(c.Steps) > 0 && !c.Steps[0].Began.IsZero() {
		return c.Steps[0].Began
	}
	return c.Since
}

func (c PendingContinue) ByHand() bool { return c.CardID == "" }

type ForkOf struct {
	Session string `json:"session"`
	Dir     string `json:"dir,omitempty"`
	From    string `json:"from,omitempty"`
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
	c.Ignored = slices.Clone(c.Ignored)
	c.Restart = slices.Clone(c.Restart)
	c.Steps = slices.Clone(c.Steps)
	c.Copied = slices.Clone(c.Copied)
	c.Differ = slices.Clone(c.Differ)
	c.Keys = slices.Clone(c.Keys)
	return c
}

type WaitToContinue struct {
	PaneID   ID
	Continue PendingContinue
}

type CancelContinue struct{ PaneID ID }

type ContinueEnded struct{ PaneID ID }

type ForkTook struct{ PaneID ID }

type ContinueStopped struct {
	PaneID    ID
	Why       string
	Cancelled bool
}

type DismissContinueStopped struct{ PaneID ID }

type ContinueGoing struct {
	PaneID     ID
	Words      string
	Plan       []string
	Step       string
	Detail     string
	Sent, Size int64
	Wait, Who  string
}

type ContinueWaits struct {
	PaneID ID
	RemEnv string
}

type AgentWentOn struct{ PaneID ID }

type OpenContinue struct {
	PaneID               ID
	Dir                  string
	Message, Note, Title string
	GoOn, Wake           string
	Images               []PromptImage
}

type ForgetFork struct{ PaneID ID }

type ClaudeChecked struct {
	NoFork  bool
	Version string
}

type ClaudeVersion struct{ Version string }

func (WaitToContinue) isCommand()         {}
func (ForgetFork) isCommand()             {}
func (CancelContinue) isCommand()         {}
func (ContinueEnded) isCommand()          {}
func (ForkTook) isCommand()               {}
func (ContinueGoing) isCommand()          {}
func (ContinueStopped) isCommand()        {}
func (ContinueWaits) isCommand()          {}
func (DismissContinueStopped) isCommand() {}
func (AgentWentOn) isCommand()            {}
func (OpenContinue) isCommand()           {}
func (ClaudeChecked) isCommand()          {}

type ContinueRequested struct {
	PaneID   ID
	Continue PendingContinue
}

type ContinueCancelled struct {
	PaneID   ID
	Continue PendingContinue
	Begun    bool
}

type ContinueDidntRun struct {
	PaneID   ID
	Agent    string
	Continue PendingContinue
	Stop     *MoveStop
}

func (ContinueRequested) isEvent() {}
func (ContinueCancelled) isEvent() {}
func (ContinueDidntRun) isEvent()  {}

func (s *State) ContinueRefused(paneID ID, now time.Time) string {
	if why := s.moveBegunWhy(paneID); why != "" {
		return why
	}
	return s.ContinueRefusedFor(paneID, "", "", now)
}

func (s *State) ContinueRefusedFor(paneID, cardID, rowID ID, now time.Time) string {
	_, wt, p, ok := s.Pane(paneID)
	_, found := s.AgentForPane(paneID)
	if !ok || !found || p.Kind != PaneAgent {
		return "only an agent's conversation goes on in another worktree"
	}
	if why := s.WorktreePlace(wt).ContinueRefusedWhy(s.paneKind(paneID)); why != "" {
		return why
	}
	if why := s.conversationRefused(paneID, cardID, rowID, now); why != "" {
		return why
	}
	return s.ContinueApart(paneID)
}

func (s *State) conversationRefused(paneID, cardID, rowID ID, now time.Time) string {
	if why, kind := s.entryRefused(paneID, now, ""); kind == refusesMayStillRun {
		return why
	}
	if why := s.continueWaitsWhy(paneID, cardID, rowID, now); why != "" {
		return why
	}
	_, wt, p, _ := s.Pane(paneID)
	ag, _ := s.AgentForPane(paneID)
	switch {
	case s.ContinueCantFork(paneID) != "":
		return s.ContinueCantFork(paneID) + "; update Claude Code"
	case p.StartUnderway() || s.WorktreePlace(wt).StartIsItsServers() && p.Starting.Active():
		return cmpOr(ag.Name, string(AgentClaude)) + " is starting: there is no conversation to take along yet"
	case !p.Saved:
		return "the conversation isn't saved yet: there was no turn in it"
	case !PlainSessionID(p.SessionID):
		return "the session id isn't a plain id, so bento makes no file name or argument of it"
	}
	return ""
}

func (s *State) continueWaitsWhy(paneID, cardID, rowID ID, now time.Time) string {
	_, _, p, _ := s.Pane(paneID)
	card, row, running := s.continueRowRunning(paneID)
	running = running && (card.ID != cardID || row.ID != rowID)
	making, made := s.continueMaking(paneID)
	if why, kind := s.entryRefused(paneID, now, ""); kind != refusesNone && kind != refusesWaits && kind != refusesBegun && kind != refusesBegunTo && kind != refusesMayStillRun && (kind != refusesRunning || p.ContinueNext.Moves) {
		return why
	}
	switch {
	case p.ContinueNext != nil && p.ContinueNext.Fork && p.ContinueNext.Starting:
		return "a fork of it is starting already"
	case p.ContinueNext != nil && p.ContinueNext.Fork:
		return ForkWaitsWords
	case p.ContinueNext != nil && p.ContinueNext.Starting:
		return "it is starting in " + p.ContinueNext.Name + " already"
	case p.ContinueNext != nil && p.ContinueNext.Moves:
		return s.MoveWaitsSentence(paneID, now)
	case p.ContinueNext != nil:
		return OneWaitsWords(p.ContinueNext.Name)
	case running:
		return OneWaitsWords(strings.TrimSpace(row.Param("branch")))
	case made:
		return OneWaitsWords(making)
	}
	return ""
}

const OpencodeHostEdgeWords = "OpenCode's conversation doesn't go to or from a remote environment: it crosses a sandbox's edge only with a restart of its tab"

func (s *State) ContinueToRemEnvRefused(paneID ID) string {
	if s.paneKind(paneID) == AgentOpencode {
		return OpencodeHostEdgeWords
	}
	return ""
}

func (s *State) paneKind(paneID ID) AgentKind {
	_, _, p, _ := s.Pane(paneID)
	ag, _ := s.AgentForPane(paneID)
	return cmp.Or(p.AgentRan, AgentKindOfName(ag.Name))
}

func (s *State) PaneAgentKind(paneID ID) AgentKind {
	_, _, p, _ := s.Pane(paneID)
	switch {
	case p.AgentRan != "":
		return p.AgentRan
	case p.AgentPick != "":
		return s.AgentWordKind(p.AgentPick)
	}
	ag, _ := s.AgentForPane(paneID)
	return s.AgentTypeOf(ag.Name)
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
	if p == nil || p.ContinueNext == nil || !p.ContinueNext.Starting || p.ContinueNext.Took {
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

const OpencodeCrossWhy = "OpenCode's conversation crosses a sandbox's edge only with a restart of its tab"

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
		return OpencodeCrossWhy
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

func (s *State) MoveWaits(paneID ID) (to string, since time.Time, ok bool) {
	p := s.pane(paneID)
	if p == nil || p.ContinueNext == nil || !p.ContinueNext.Moves || p.ContinueNext.Starting {
		return "", time.Time{}, false
	}
	to = p.ContinueNext.Name
	if _, wt := s.worktree(p.ContinueNext.WorktreeID); wt != nil {
		to = s.placeName(wt.RemEnv)
	}
	return to, p.ContinueNext.Since, true
}

func MoveWaitsWords(agent, to string) string {
	return agent + " already waits to move to " + to + " when its turn ends: Cancel or Move Now on its tab's bar"
}

func (s *State) agentNameOfPane(pane ID) string {
	if ag := s.agentByPane(pane); ag != nil {
		return ag.Name
	}
	return ""
}

func (a *applier) applyContinue(cmd Command) error {
	switch c := cmd.(type) {
	case WaitToContinue:
		return a.waitToContinue(c)
	case ForkConversation:
		return a.forkConversation(c)
	case ContinueByHand:
		return a.continueByHand(c)
	case MoveAgent:
		return a.moveAgent(c)
	case MoveNow:
		return a.moveNow(c)
	case AskStaleMoves:
		return a.askStaleMoves()
	case StopForMove:
		return a.stopForMoveAsked(c)
	case HoldMoveStop:
		if p := a.s.pane(c.PaneID); p != nil && p.MoveStop != nil && p.MoveStop.Failed == "" {
			p.MoveStop.Held = c.Why
			a.emit(PaneChanged{p.ID})
		}
		return nil
	case SendMoveStop:
		if p := a.s.pane(c.PaneID); p != nil && p.MoveStop != nil && p.MoveStop.Held != "" {
			p.MoveStop.Held, p.MoveStop.Since = "", a.now
			a.emit(PaneChanged{p.ID})
		}
		return nil
	case DropMoveStop:
		if p := a.s.pane(c.PaneID); p != nil && p.MoveStop != nil && p.MoveStop.Held != "" {
			p.MoveStop = nil
			a.emit(PaneChanged{p.ID})
		}
		return nil
	case MoveEscNotSent:
		if p := a.s.pane(c.PaneID); p != nil && !p.MoveNoEsc {
			p.MoveNoEsc, p.MoveNoEscWhy = true, c.Why
			a.emit(PaneChanged{p.ID})
		}
		return nil
	case MoveStopEnded:
		return a.moveStopAnswered(c)
	case MoveConvWatched:
		return a.moveConvWatched(c)
	case TryMoveLink:
		p := a.s.pane(c.PaneID)
		if p == nil {
			return NotFoundError{"pane", c.PaneID}
		}
		if p.ContinueNext == nil || !p.ContinueNext.Moves || !p.RemEnvLinkDown {
			return ValidationError{"no move waits for a remote environment here"}
		}
		a.emit(MoveLinkTryAsked{PaneID: c.PaneID})
		return nil
	case GoOnAfterMove:
		return a.goOnAfterMove(c)
	case MoveNowOver:
		a.endBegunRecord(c.PaneID)
		if p := a.s.pane(c.PaneID); p != nil {
			p.MoveNow, p.MoveCut, p.MoveNoEsc = false, false, false
			if p.MoveBegun != nil {
				p.MoveBegun = nil
				a.emit(PaneChanged{p.ID})
			}
		}
		return nil
	case MoveEmptyWorktree:
		return a.moveEmptyWorktree(c)
	case RememberIgnoredChoice:
		return a.rememberIgnored(c.SpaceID, c.Choice)
	case SetPaneCarry:
		return a.setPaneCarry(c)
	case MoveEmptyWorktreeEnded:
		if _, wt := a.s.worktree(c.Gone); wt != nil && c.Gone != "" {
			wt.Gone = true
		}
		a.s.MovingWorktrees = slices.DeleteFunc(a.s.MovingWorktrees, func(id ID) bool { return id == c.WorktreeID })
		a.s.WorktreeMoves = slices.DeleteFunc(a.s.WorktreeMoves, func(m WorktreeMove) bool { return m.WorktreeID == c.WorktreeID })
		return nil
	case LeaveFolder:
		return a.leaveFolder(c)
	case UndoReplace:
		return a.undoReplace(c)
	case TakePlace:
		return a.takePlace(c)
	case MarkStayed:
		return a.markStayed(c)
	case JoinStayed:
		return a.joinStayed(c)
	case CancelContinue:
		p := a.s.pane(c.PaneID)
		if p == nil {
			return NotFoundError{"pane", c.PaneID}
		}
		if p.ContinueNext == nil && p.MoveBegun != nil {
			if _, running := a.s.begunCreate(p); !running {
				was := p.MoveBegun.clone()
				p.MoveBegun = nil
				p.MoveNow, p.MoveCut, p.MoveNoEsc = false, false, false
				a.emit(PaneChanged{p.ID})
				a.emit(ContinueCancelled{PaneID: p.ID, Continue: was, Begun: true})
				return nil
			}
			sp, _, _, _ := a.s.Pane(p.ID)
			return a.apply(CancelCreate{SpaceID: sp.ID, Branch: p.MoveBegun.Name})
		}
		if p.ContinueNext == nil {
			return nil
		}
		if p.ContinueNext.Settling {
			return a.settleCutMove(p.ContinueNext.ID, MoveSettleUndo)
		}
		if pc := p.ContinueNext; pc.Starting && pc.Moves {
			if m, ok := a.s.LeftMoveOn(pc.From); ok && pc.Phase.Left() {
				return m.Refused(m.CancelWords())
			}
			if pc.Phase.Left() {
				return ValidationError{MoveLeavingWords(a.s.moveFrom(*pc))}
			}
			a.emit(MoveCancelAsked{PaneID: p.ID})
			return nil
		}
		if p.ContinueNext.Starting {
			return ValidationError{"it is starting in " + p.ContinueNext.Name + " already: nothing waits to cancel"}
		}
		was := p.ContinueNext.clone()
		p.ContinueNext = nil
		p.MoveNow, p.MoveCut, p.MoveNoEsc = false, false, false
		a.moveStopCancelled(p)
		a.emit(PaneChanged{p.ID})
		a.emit(ContinueCancelled{PaneID: p.ID, Continue: was})
		return nil
	case ContinueGoing:
		p := a.s.pane(c.PaneID)
		if p == nil {
			return NotFoundError{"pane", c.PaneID}
		}
		if p.ContinueNext == nil {
			return nil
		}
		pc := p.ContinueNext.clone()
		pc.Going = c.Words
		if c.Plan != nil {
			steps := slices.DeleteFunc(pc.Steps, func(s StartStep) bool { return slices.Contains(c.Plan, s.Name) })
			for _, name := range c.Plan {
				steps = append(steps, StartStep{Name: name})
			}
			pc.Steps = steps
		}
		if c.Step != "" {
			pc.Steps = continueStep(pc.Steps, c.Step, c.Detail, a.now)
			i := slices.IndexFunc(pc.Steps, func(s StartStep) bool { return s.Name == c.Step })
			pc.Steps[i].Sent, pc.Steps[i].Size = c.Sent, c.Size
			pc.Steps[i].Waits = stepWaits(pc.Steps[i], c.Wait, c.Who)
		}
		p.ContinueNext = &pc
		a.emit(PaneChanged{p.ID})
		return nil
	case ContinueStopped:
		p := a.s.pane(c.PaneID)
		if p == nil {
			return NotFoundError{"pane", c.PaneID}
		}
		if p.ContinueNext == nil && p.MoveBegun != nil {
			was := p.MoveBegun.clone()
			name := a.begunWorktreeStep(&was)
			for i := range was.Steps {
				st := &was.Steps[i]
				switch {
				case st.State != StepNow:
				case st.Name == name:
					st.State, st.Took, st.Detail, st.Output, st.Done, st.Total = StepFailed, a.now.Sub(st.Began), c.Why, "", 0, 0
				default:
					st.State = StepTodo
				}
			}
			p.ContinueStopped, p.MoveBegun = &was, nil
			a.emit(PaneChanged{p.ID})
			return nil
		}
		if p.ContinueNext == nil || !p.ContinueNext.Starting || p.ContinueNext.Fork {
			return nil
		}
		was := p.ContinueNext.clone()
		was.Cancelled = c.Cancelled
		for i := range was.Steps {
			switch {
			case was.Steps[i].State != StepNow:
			case c.Cancelled:
				was.Steps[i].State, was.Steps[i].Detail, was.Steps[i].Waits = StepTodo, "", nil
			default:
				was.Steps[i].State, was.Steps[i].Took, was.Steps[i].Detail = StepFailed, a.now.Sub(was.Steps[i].Began), c.Why
			}
		}
		p.ContinueStopped = &was
		return a.apply(ContinueEnded{PaneID: c.PaneID})
	case DismissContinueStopped:
		if p := a.s.pane(c.PaneID); p != nil && p.ContinueStopped != nil {
			p.ContinueStopped = nil
			a.emit(PaneChanged{p.ID})
		}
		return nil
	case ContinueWaits:
		p := a.s.pane(c.PaneID)
		if p == nil {
			return NotFoundError{"pane", c.PaneID}
		}
		if p.ContinueNext != nil && p.ContinueNext.Waits != c.RemEnv {
			pc := *p.ContinueNext
			pc.Waits = c.RemEnv
			p.ContinueNext = &pc
			a.emit(PaneChanged{p.ID})
		}
		return nil
	case ContinueEnded:
		p := a.s.pane(c.PaneID)
		if p == nil {
			return NotFoundError{"pane", c.PaneID}
		}
		p.MoveNow, p.MoveCut, p.MoveNoEsc = false, false, false
		if p.ContinueNext != nil {
			p.ContinueNext = nil
			a.emit(PaneChanged{p.ID})
			if ag := a.s.agentByPane(p.ID); ag != nil && len(ag.Outbox) > 0 {
				a.emit(OutboxChanged{ag.ID})
			}
		}
		return nil
	case ForkTook:
		a.forkTook(c)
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
	if m := a.agentMove(c.PaneID); m != nil && c.Continue.Moves && a.s.pane(c.PaneID) == nil {
		return a.waitOnRecord(m, c)
	}
	why := a.s.ContinueRefusedFor(c.PaneID, c.Continue.CardID, c.Continue.RowID, a.now)
	if gate, kind := a.s.entryRefused(c.PaneID, a.now, ""); !c.Continue.Moves && kind != refusesNone && kind != refusesWaits {
		why = gate
	}
	if c.Continue.Moves {
		why = a.s.MoveWaitRefused(c.PaneID, c.Continue.CardID, c.Continue.RowID, a.now)
	}
	if why != "" {
		return a.s.refusedWith(c.PaneID, a.now, "", why)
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
		if ag := &a.s.Agents[i]; ag.WorktreeID == target.ID && !c.Continue.movesAlong() {
			return ValidationError{"an agent works in " + target.DisplayName() + " already (" + cmpOr(ag.Name, string(AgentClaude)) + ", " + ag.Status.String() + ")"}
		}
	}
	a.putContinue(c.PaneID, c.Continue.clone(), target.DisplayName())
	return nil
}

func (a *applier) waitOnRecord(m *WorktreeMove, c WaitToContinue) error {
	if !m.Agent.Begun {
		return ValidationError{OneWaitsWords(m.Agent.Continue.Name)}
	}
	_, target := a.s.worktree(c.Continue.WorktreeID)
	switch {
	case target == nil:
		return NotFoundError{"worktree", c.Continue.WorktreeID}
	case target.Removing:
		return ValidationError{target.DisplayName() + " is being removed"}
	case target.Gone:
		return ValidationError{target.DisplayName() + " was removed outside bento"}
	}
	next := c.Continue.clone()
	a.onHeld(m, func(p *Pane) {
		a.putContinueOn(p, next, target.DisplayName())
		if p.ContinueNext != nil && !p.ContinueNext.Starting && !moveStopCurrent(p) {
			a.startContinue(p)
		}
	})
	m.ID, m.Target, m.RemEnv = m.Agent.Continue.ID, target.ID, target.RemEnv
	return nil
}

func (a *applier) putContinue(paneID ID, next PendingContinue, name string) {
	a.putContinueOn(a.s.pane(paneID), next, name)
}

func (a *applier) putContinueOn(p *Pane, next PendingContinue, name string) {
	paneID := p.ID
	if next.Moves && p.RestartNext != nil {
		p.RestartNext = nil
	}
	if next.Moves && p.AccountNext != "" {
		p.AccountNext, p.AccountNextFrom = "", ChoiceFromOther
		a.emit(PaneAccountChanged{PaneID: paneID})
	}
	next.Name, next.Since = name, a.now
	next.Starting, next.Session, next.Pane = false, "", ""
	if begun := p.MoveBegun; begun != nil && next.ByHand() && !next.Fork {
		next.Since, next.To = begun.Since, begun.To
		if next.AskedBy == "" {
			next.AskedBy = begun.AskedBy
		}
		next.Steps = append(slices.Clone(begun.Steps), next.Steps...)
		if next.ID == "" {
			next.ID = begun.ID
		}
		if begun.Now {
			next.Now, next.NowSince = true, begun.NowSince
		}
		p.MoveBegun = nil
	}
	if next.Moves && p.MoveNow {
		next.Now, next.Cut = true, next.Cut || p.MoveCut
	}
	nowHeld := next.Moves && next.Now && next.NowSince.IsZero()
	p.MoveNow, p.MoveCut = false, false
	if next.Moves && next.ID == "" {
		next.ID = a.s.newID("mv")
	}
	next.Running = next.Moves
	left := p.StopLeft
	stopAgain := next.Moves && left != nil && left.Silent
	if stopAgain {
		if next.ID == "" {
			next.ID = a.s.newID("mv")
		}
		next.Now, next.NowSince = true, a.now
		p.MoveStop = &MoveStop{Move: next.ID, Since: a.now, Helper: left.Place == HelperPlace}
		p.StopLeft = nil
		p.StartError, p.StartErrorStopped = "", false
	}
	p.ContinueNext = &next
	if stopAgain {
		a.moveEndBegins(p)
	}
	p.ContinueStopped = nil
	if next.ByHand() {
		p.ContinueWords = ""
	}
	a.emit(PaneChanged{p.ID})
	if next.Moves {
		a.emit(MoveWaitPut{PaneID: p.ID})
	}
	if stopAgain {
		a.emit(MoveStopAsked{PaneID: p.ID})
	}
	if nowHeld && !a.s.moveNowHeld(p) && a.s.carriedHolds(p.ContinueNext) {
		a.emit(MoveInterruptAsked{Panes: a.s.carriedPanes(next.From, a.s.moveTo(&next), true)})
	}
	a.continueMayGo(p)
}

func (a *applier) continueMayGo(p *Pane) {
	next := p.ContinueNext
	if next == nil || next.Starting {
		return
	}
	if next.Moves && p.RemEnvLinkDown {
		return
	}
	if moveStopCurrent(p) {
		return
	}
	if a.s.carriedHolds(next) {
		return
	}
	ag := a.s.agentByPane(p.ID)
	switch {
	case ag == nil:
	case !a.s.turnHeld(p, ag), next.Moves && a.s.moveAsks(ag) != WaitNone:
		if a.holdStaleMove(p, "its turn ended") {
			return
		}
		if a.moveEndsItsProgramFirst(p, ag) {
			return
		}
		a.startContinue(p)
	case next.Fork:
		a.startContinue(p)
	case next.Now:
		if a.s.moveNowHeld(p) {
			return
		}
		if next.NowSince.IsZero() {
			n := next.clone()
			n.NowSince = a.now
			p.ContinueNext = &n
		}
		a.moveStopBegins(p)
		a.emit(MoveInterruptAsked{Panes: []ID{p.ID}})
	}
}

func (a *applier) startContinue(p *Pane) {
	session := p.SessionID
	if pc := p.ContinueNext; pc.Moves {
		if !p.Saved {
			session = ""
			if p.Fork != nil && PlainSessionID(p.Fork.Session) {
				session = p.Fork.Session
			}
		}
		if ag := a.s.agentByPane(p.ID); ag != nil {
			p.ContinueNext.Background = ag.Subagents
			p.ContinueNext.Asked = a.s.moveAsks(ag)
			p.ContinueNext.AskedTool = ""
			if p.ContinueNext.Asked == WaitPermission {
				p.ContinueNext.AskedTool = ag.Waiting.Tool
			}
		}
		p.ContinueNext.CardRows, _ = a.s.MoveCard(p.ID)
		p.MoveNoEsc = false
		a.stopStartForMove(p)
	}
	p.ContinueNext.Starting, p.ContinueNext.Session = true, session
	a.emit(PaneChanged{p.ID})
	a.emit(ContinueRequested{PaneID: p.ID, Continue: p.ContinueNext.clone()})
}

func (a *applier) stopStartForMove(p *Pane) {
	switch p.Sandbox.Phase {
	case PhasePreparing, PhaseBuilding, PhaseNeedsGrant:
		_ = a.apply(CancelSandboxStart{PaneID: p.ID})
		return
	}
	if _, wt, _, ok := a.s.Pane(p.ID); ok && a.s.WorktreePlace(wt).StartIsItsServers() && p.Starting.Active() {
		a.emit(RemEnvStartAsked{PaneID: p.ID, Cancel: true})
	}
}

func (a *applier) continueTurnEnded(ag *Agent, from, to Status) {
	p := a.s.pane(ag.PaneID)
	if p == nil || p.ContinueNext == nil || p.ContinueNext.Starting {
		return
	}
	if p.ContinueNext.Moves && p.ContinueNext.EscUnheard {
		return
	}
	if moveStopCurrent(p) {
		return
	}
	if to == Blocked && p.ContinueNext.Moves {
		a.continueMayGo(p)
		return
	}
	ended := to == Done || to == Idle || to == Interrupted && p.ContinueNext.Moves
	if !ended || from != Working && from != Blocked {
		return
	}
	if p.ContinueNext.Moves && p.RemEnvLinkDown {
		return
	}
	if p.ContinueNext.Moves && a.holdStaleMove(p, "its turn ended: "+to.String()) {
		return
	}
	if to != Interrupted && a.moveEndsItsProgramFirst(p, ag) {
		return
	}
	a.startContinue(p)
}

func (a *applier) moveMayGoOnAsk(ag *Agent) {
	p := a.s.pane(ag.PaneID)
	if p == nil || p.ContinueNext == nil || !p.ContinueNext.Moves || p.ContinueNext.Starting || a.s.moveAsks(ag) == WaitNone {
		return
	}
	a.continueMayGo(p)
}

func (a *applier) continuesRestarted() {
	for i := range a.s.Agents {
		ag := &a.s.Agents[i]
		p := a.s.pane(ag.PaneID)
		if p == nil {
			continue
		}
		stop := p.MoveStop
		if stop != nil && stop.Held != "" {
			stop = nil
			p.MoveStop = nil
			a.emit(PaneChanged{p.ID})
		}
		if stop != nil {
			p.MoveStop = nil
			a.emit(PaneChanged{p.ID})
		}
		if p.ContinueNext == nil {
			continue
		}
		c := *p.ContinueNext
		if c.Moves && c.Phase.Left() {
			a.emit(ContinueDidntRun{PaneID: p.ID, Agent: cmpOr(ag.Name, string(AgentClaude)), Continue: c})
			continue
		}
		if a.settles(c) {
			if c.ID == "" {
				c.ID = a.s.newID("mv")
			}
			c.Settling, c.Running, c.Finishing = true, false, true
			pc := c.clone()
			p.ContinueNext = &pc
			a.emit(PaneChanged{p.ID})
			a.emit(MoveSettleAsked{Move: c.ID, PaneID: p.ID, Agent: cmpOr(ag.Name, string(AgentClaude)), Continue: c.clone()})
			continue
		}
		p.ContinueNext = nil
		a.emit(PaneChanged{p.ID})
		if c.ByHand() || c.Starting || c.Fork || c.Moves {
			a.emit(ContinueDidntRun{PaneID: p.ID, Agent: cmpOr(ag.Name, string(AgentClaude)), Continue: c, Stop: stop})
			continue
		}
		a.noteAgent(ag, continueDidntRun(c), "", a.now)
	}
}

func (a *applier) settles(c PendingContinue) bool {
	return c.Moves && c.Phase == MoveStarted && c.Along == "" && c.Pane != "" && a.s.pane(c.Pane) != nil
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
	if next.Moves && next.Pane != "" {
		if nag := a.s.agentByPane(next.Pane); nag != nil {
			var kept []OutboxItem
			for _, it := range ag.Outbox {
				if it.CardID != "" || it.Note {
					kept = append(kept, it)
					continue
				}
				it.WorktreeID = nag.WorktreeID
				nag.Outbox = append(nag.Outbox, it)
			}
			ag.Outbox = kept
		}
	}
	if nag := a.s.agentByPane(next.Pane); nag != nil && !ag.WakeDraft.Empty() && nag.WakeDraft.Empty() {
		nag.WakeDraft, ag.WakeDraft = ag.WakeDraft, WakeDraft{}
		nag.WakeDraft.Moved = true
		a.emit(OutboxChanged{nag.ID})
	}
	if next.Moves && next.Pane != "" && a.s.pane(next.Pane) != nil {
		a.keepMovedPlace(c.PaneID, next.Pane, a.movedInFront(c.PaneID))
	}
	p.ContinueNext = nil
	if err := a.closePane(ClosePane{PaneID: c.PaneID, Now: true}); err != nil {
		p.ContinueNext = next
		return err
	}
	if i := slices.IndexFunc(a.s.Recent, func(r RecentTab) bool { return r.Closed && r.PaneID == c.PaneID }); i >= 0 {
		a.s.Recent[i].WentOnIn = name
		if next.Moves {
			a.s.Recent = slices.Delete(a.s.Recent, i, i+1)
		}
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
	if p == nil {
		if m := a.agentMove(c.PaneID); m != nil && m.Agent.WasAgent != nil {
			var err error
			was := *m.Agent.WasAgent
			a.onHeld(m, func(held *Pane) { err = a.openContinueOn(c, held, &was) })
			return err
		}
	}
	if p == nil || ag == nil {
		return NotFoundError{"agent", c.PaneID}
	}
	return a.openContinueOn(c, p, ag)
}

func (a *applier) openContinueOn(c OpenContinue, p *Pane, ag *Agent) error {
	next := p.ContinueNext
	switch {
	case next == nil || !next.Starting:
		return ValidationError{a.s.agentTitle(ag) + "'s conversation goes on nowhere now: its continue doesn't run"}
	case next.Pane != "":
		return ValidationError{"it is starting in " + next.Name + " already"}
	case !PlainSessionID(next.Session) && !next.Fresh():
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
		if o := &a.s.Agents[i]; o.WorktreeID == target.ID && !next.movesAlong() {
			return ValidationError{"an agent works in " + target.DisplayName() + " already (" + cmpOr(o.Name, string(AgentClaude)) + ", " + o.Status.String() + "): nothing started there"}
		}
	}
	kind := cmp.Or(p.AgentRan, AgentKindOfName(ag.Name))
	before := len(a.s.Agents)
	a.openTab(a.s.homeOf(target), strings.TrimSpace(c.Title), PaneAgent, "", true)
	if len(a.s.Agents) <= before || len(target.Tabs) == 0 {
		return ValidationError{"no tab opened in " + target.DisplayName()}
	}
	np := target.Tabs[len(target.Tabs)-1].only()
	if !next.Fresh() {
		np.Fork = &ForkOf{Session: next.Session, Dir: c.Dir, From: a.s.agentTitle(ag)}
	}
	np.AgentRan, np.AgentPick, np.Effort = kind, p.AgentPick, cmp.Or(next.Effort, p.Effort)
	if next.Moves {
		np.MovingFrom = p.ID
	}
	nag := &a.s.Agents[len(a.s.Agents)-1]
	a.noteAgent(nag, strings.TrimSpace(c.Note), "", a.now)
	if msg := strings.TrimSpace(c.Message); msg != "" {
		nag.Outbox = append(nag.Outbox, OutboxItem{ID: a.s.newID("ob"), WorktreeID: target.ID, Text: msg, Images: ImagesIn(msg, c.Images), Created: a.now})
		a.emit(OutboxChanged{nag.ID})
	}
	wake, goOn := carriedWake(ag.Rewake, target.DisplayName()+" on "+a.s.placeName(target.RemEnv), strings.TrimSpace(c.Wake), strings.TrimSpace(c.GoOn))
	a.rewakeAgent(nag, kind, wake, goOn)
	next.Pane = np.ID
	a.emit(PaneChanged{p.ID})
	return nil
}

func stepWaits(st StartStep, what, who string) []StepWait {
	if what == "" {
		return nil
	}
	if len(st.Waits) == 1 && st.Waits[0].What == what {
		return st.Waits
	}
	return []StepWait{{What: what, Who: who, Since: st.Began}}
}

func continueStep(steps []StartStep, name, detail string, now time.Time) []StartStep {
	i := slices.IndexFunc(steps, func(s StartStep) bool { return s.Name == name })
	if i < 0 {
		steps = append(steps, StartStep{Name: name})
		i = len(steps) - 1
	}
	for j := range i {
		if IsMoveStopStep(steps[j].Name) {
			continue
		}
		if steps[j].State == StepNow {
			steps[j].State, steps[j].Took = StepDone, now.Sub(steps[j].Began)
		}
		if steps[j].State == StepTodo {
			steps[j].State = StepDone
		}
	}
	if steps[i].State != StepNow {
		steps[i].State, steps[i].Began = StepNow, now
	}
	steps[i].Detail = detail
	return steps
}
