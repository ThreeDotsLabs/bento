package core

import (
	"slices"
	"strings"
	"time"
)

type HoldTier int

const (
	TierAsk HoldTier = iota
	TierQuiet
)

type QuitHold struct {
	ID         ID
	Agent      ID
	Name, What string
	Sentence   string
	Of         string
	NowLine    string
	Cut        string
	Noun       string
	Tier       HoldTier
	Waits      bool
	Limit      time.Duration
	Since      time.Time
	Cancel     func()
}

func (h QuitHold) Runs() bool { return !h.Waits }

const MoveHoldLimit = 5 * time.Minute

const QuietHoldLimit = 15 * time.Second

const moveNowLine = "undone or finished at the next start; nothing is lost"

const movesLeftThen = ": the move waits for Finish the Move, now or after bento opens again."

type JoinQuitHold struct{ Hold QuitHold }

func (JoinQuitHold) isCommand() {}

type LeaveQuitHold struct {
	ID     ID
	Failed string
}

func (LeaveQuitHold) isCommand() {}

type HoldFailure struct {
	ID, Why string
}

const holdFailuresKept = 16

type HoldJoiner interface {
	JoinHold(h QuitHold)
}

type HoldLeaver interface {
	LeaveHold(id ID, failed string)
}

type HoldReader interface {
	QuitHolds() []QuitHold
	HoldFailed(id ID) (why string, failed bool)
}

type CommandHolds struct {
	Push func(Command)
}

func (c CommandHolds) JoinHold(h QuitHold) { c.Push(JoinQuitHold{Hold: h}) }

func (c CommandHolds) LeaveHold(id ID, failed string) {
	c.Push(LeaveQuitHold{ID: id, Failed: failed})
}

var (
	_ HoldJoiner = CommandHolds{}
	_ HoldLeaver = CommandHolds{}
	_ HoldReader = (*State)(nil)
)

func (a *applier) applyQuitHold(cmd Command) error {
	switch c := cmd.(type) {
	case JoinQuitHold:
		h := c.Hold
		if h.ID == "" {
			return ValidationError{"a hold on Quit needs an id"}
		}
		if h.Since.IsZero() {
			h.Since = a.now
		}
		if h.Limit <= 0 && h.Tier == TierQuiet {
			h.Limit = QuietHoldLimit
		}
		a.s.JoinedHolds = slices.DeleteFunc(a.s.JoinedHolds, func(o QuitHold) bool { return o.ID == h.ID })
		a.s.JoinedHolds = append(a.s.JoinedHolds, h)
		a.s.HoldFailures = slices.DeleteFunc(a.s.HoldFailures, func(f HoldFailure) bool { return f.ID == string(h.ID) })
		return nil
	case LeaveQuitHold:
		i := slices.IndexFunc(a.s.JoinedHolds, func(o QuitHold) bool { return o.ID == c.ID })
		if i < 0 {
			return nil
		}
		a.s.JoinedHolds = slices.Delete(a.s.JoinedHolds, i, i+1)
		if c.Failed != "" {
			a.s.HoldFailures = append(a.s.HoldFailures, HoldFailure{ID: string(c.ID), Why: c.Failed})
			if n := len(a.s.HoldFailures); n > holdFailuresKept {
				a.s.HoldFailures = slices.Delete(a.s.HoldFailures, 0, n-holdFailuresKept)
			}
		}
		return nil
	}
	return ErrUnknownCommand
}

func (s *State) QuitHolds() []QuitHold {
	moves := s.moveQuitHolds()
	if len(s.JoinedHolds) == 0 {
		return moves
	}
	return append(slices.Clone(s.JoinedHolds), moves...)
}

func (s *State) HoldFailed(id ID) (string, bool) {
	for i := len(s.HoldFailures) - 1; i >= 0; i-- {
		if f := s.HoldFailures[i]; f.ID == string(id) {
			return f.Why, true
		}
	}
	return s.moveHoldFailed(id)
}

const (
	holdMovePane   = "move:pane:"
	holdMoveRecord = "move:worktree:"
	holdAside      = "move:aside:"
	holdMoveLeft   = "move:left:"
)

func (s *State) moveQuitHolds() []QuitHold {
	var out []QuitHold
	for _, ag := range s.Agents {
		if to, ok := s.moveInFlightTo(ag.PaneID); ok {
			name := agentOwnName(ag)
			out = append(out, QuitHold{
				ID: ID(holdMovePane + string(ag.PaneID)), Agent: ag.ID,
				Name: s.agentRowName(ag), What: "moving to " + to,
				Sentence: name + " is moving to " + to,
				Of:       name + "'s move to " + to,
				NowLine:  moveNowLine, Cut: "Undone or finished later", Noun: "move", Tier: TierAsk, Limit: MoveHoldLimit,
			})
		}
	}
	for _, m := range s.WorktreeMoves {
		if m.InFlight() {
			to := s.placeName(m.RemEnv)
			out = append(out, QuitHold{
				ID:   ID(holdMoveRecord + string(m.WorktreeID)),
				Name: m.Name, What: "moving to " + to,
				Sentence: m.Name + " is moving to " + to,
				Of:       m.Name + "'s move to " + to,
				NowLine:  moveNowLine, Cut: "Undone or finished later", Noun: "move", Tier: TierAsk, Limit: MoveHoldLimit,
			})
		}
	}
	for _, id := range s.SettingAside {
		if _, wt := s.worktree(id); wt != nil {
			on := s.placeName(wt.RemEnv)
			out = append(out, QuitHold{
				ID:   ID(holdAside + string(id)),
				Name: "the old folder of " + wt.Branch, What: "being set aside on " + on,
				Sentence: "the old folder of " + wt.Branch + " is being set aside on " + on,
				Of:       "setting the old folder of " + wt.Branch + " aside",
				NowLine:  moveNowLine, Cut: "Undone or finished later", Noun: "move", Tier: TierAsk, Limit: MoveHoldLimit,
			})
		}
	}
	for _, ag := range s.Agents {
		if to, _, left := s.MoveLeft(ag.PaneID); left {
			out = append(out, QuitHold{
				ID:       ID(holdMoveLeft + string(ag.PaneID)),
				Sentence: MoveLeftWords(agentOwnName(ag), to) + movesLeftThen,
				Noun:     "move", Tier: TierAsk, Waits: true,
			})
		}
	}
	for _, m := range s.WorktreeMoves {
		if m.Left() {
			out = append(out, QuitHold{
				ID:       ID(holdMoveLeft + string(m.WorktreeID)),
				Sentence: s.MoveRecordLeftWords(m) + movesLeftThen,
				Noun:     "move", Tier: TierAsk, Waits: true,
			})
		}
	}
	return out
}

func (s *State) moveHoldFailed(id ID) (string, bool) {
	switch {
	case strings.HasPrefix(string(id), holdMovePane):
		pane := ID(string(id)[len(holdMovePane):])
		p := s.pane(pane)
		if p == nil {
			return "", false
		}
		if p.ContinueStopped != nil {
			for _, st := range p.ContinueStopped.Steps {
				if st.State == StepFailed {
					return st.Detail, true
				}
			}
			return "the move stopped", true
		}
		if to, from, left := s.MoveLeft(pane); left {
			agent := cmpOr(s.agentNameOfPane(pane), string(AgentClaude))
			return MoveLeftNote(agent, to, from) + "; Finish the Move on its tab's bar finishes it", true
		}
	case strings.HasPrefix(string(id), holdMoveRecord):
		wt := ID(string(id)[len(holdMoveRecord):])
		for _, m := range s.WorktreeMoves {
			if m.WorktreeID == wt && m.Left() {
				return s.MoveRecordLeftWords(m), true
			}
		}
	}
	return "", false
}

func (s *State) moveInFlightTo(pane ID) (string, bool) {
	p := s.pane(pane)
	if p == nil {
		return "", false
	}
	if _, _, left := s.MoveLeft(pane); left {
		return "", false
	}
	switch {
	case p.MoveBegun != nil && p.MoveBegun.Moves:
		return s.moveGoesTo(*p.MoveBegun), true
	case p.ContinueNext == nil || !p.ContinueNext.Moves:
		return "", false
	case p.ContinueNext.Starting, p.MoveStop != nil && p.MoveStop.Failed == "" && p.MoveStop.Held == "":
		return s.moveGoesTo(*p.ContinueNext), true
	}
	return "", false
}

func (s *State) MoveInFlightTo(pane ID) (string, bool) { return s.moveInFlightTo(pane) }

func (s *State) moveGoesTo(pc PendingContinue) string {
	if _, wt := s.worktree(pc.WorktreeID); wt != nil {
		return s.placeName(wt.RemEnv)
	}
	return s.placeName(pc.To)
}

func agentOwnName(ag Agent) string {
	if ag.Name == "" {
		return string(AgentClaude)
	}
	return ag.Name
}

func JoinNames(names []string) string {
	switch len(names) {
	case 0:
		return ""
	case 1:
		return names[0]
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

func (s *State) agentRowName(ag Agent) string {
	name := s.agentTitle(&ag)
	if _, wt := s.worktree(ag.WorktreeID); wt != nil {
		name += " in " + wt.DisplayName()
	}
	return name
}
