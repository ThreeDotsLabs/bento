package core

import (
	"fmt"
	"math"
	"slices"
	"time"
)

type AgentRow struct {
	Status     string `json:"status"`
	Title      string `json:"title"`
	Space      string `json:"space"`
	Branch     string `json:"branch"`
	Subagents  int    `json:"subagents,omitempty"`
	Shells     int    `json:"shells,omitempty"`
	Queued     int    `json:"queued,omitempty"`
	Held       bool   `json:"queued_held,omitempty"`
	UsageShare int    `json:"usage_share_percent,omitempty"`
	Age        string `json:"age,omitempty"`
	Working    bool   `json:"working,omitempty"`
	Under      string `json:"line,omitempty"`
}

func (s *State) AgentRowOf(ag *Agent, now time.Time) AgentRow {
	t := s.withoutAsks()
	shown := t.AgentStatus(ag)
	return t.RowOf(ag, now, shown, t.UnderOf(ag, shown, t.SaidOf(ag), t.AccountWords(ag)))
}

func (s *State) withoutAsks() *State {
	if !slices.ContainsFunc(s.Approvals, func(c ApprovalCard) bool { return c.Ask }) {
		return s
	}
	t := *s
	t.Approvals = slices.DeleteFunc(slices.Clone(s.Approvals), func(c ApprovalCard) bool { return c.Ask })
	return &t
}

func (s *State) RowOf(ag *Agent, now time.Time, shown Status, under RowUnder) AgentRow {
	sp, wt, _ := s.worktreeOfAgent(ag)
	row := AgentRow{Status: shown.String(), Title: s.RowTitle(ag), Space: sp.Name, Branch: AgentBranch(wt), Shells: ag.Shells, Queued: len(ag.Outbox)}
	if SubagentsShown(*ag, shown) {
		row.Subagents = ag.Subagents
	}
	row.Held = row.Queued > 0 && ag.Held()
	row.UsageShare = s.RowShare(ag, now)
	if ShowsAge(*ag) {
		row.Age = AgeLabel(max(now.Sub(ag.OrderAt()), 0))
		row.Working = shown == Working
	}
	row.Under = under.Line()
	return row
}

func (s *State) RowShare(ag *Agent, now time.Time) int {
	if !s.Settings.UsagePrefs().Shares {
		return 0
	}
	if p := s.WeeklyShare(UsageByAgent, ag.ID, now).Percent; p >= UsageShareNotable {
		return int(math.Round(p))
	}
	return 0
}

func (s *State) worktreeOfAgent(ag *Agent) (Space, Worktree, bool) {
	for _, sp := range s.Spaces {
		for _, wt := range sp.Worktrees {
			if wt.ID == ag.WorktreeID {
				return sp, wt, true
			}
		}
	}
	return Space{}, Worktree{}, false
}

type UnderKind uint8

const (
	UnderNone UnderKind = iota
	UnderWait
	UnderPreparing
	UnderAccount
	UnderSaid
	UnderHold
)

type Said struct{ Verdict, Line string }

type RowUnder struct {
	Kind       UnderKind
	Wait       Waiting
	Word, Text string
	Verdict    string
}

func (u RowUnder) Line() string {
	switch {
	case u.Word == "":
		return u.Text
	case u.Text == "":
		return u.Word
	case u.Kind == UnderSaid:
		return u.Word + " " + u.Text
	}
	return u.Word + " · " + u.Text
}

func (s *State) UnderOf(ag *Agent, shown Status, said Said, account string) RowUnder {
	if shown == Blocked {
		if w := s.WaitingFor(ag); w.Kind != WaitNone {
			return RowUnder{Kind: UnderWait, Wait: w, Word: WaitingWord(w), Text: w.Detail}
		}
	}
	if text := s.HoldUnder(ag); text != "" {
		return RowUnder{Kind: UnderHold, Text: text}
	}
	if c, ok := s.ProposalOf(ag.PaneID); ok && s.CardPreparing(c) {
		return RowUnder{Kind: UnderPreparing, Text: PreparingWords(c)}
	}
	if account != "" {
		return RowUnder{Kind: UnderAccount, Text: account}
	}
	if said.Line != "" {
		return RowUnder{Kind: UnderSaid, Word: VerdictWord(said.Verdict), Text: said.Line, Verdict: said.Verdict}
	}
	return RowUnder{}
}

func (s *State) SaidOf(ag *Agent) Said {
	if ag.Status != Done || s.Sidebar.AgentsHideSaid || ag.LeftLine == "" {
		return Said{}
	}
	return Said{Verdict: ag.Verdict, Line: ag.LeftLine}
}

func (s *State) AccountWords(ag *Agent) string {
	_, _, pane, ok := s.Pane(ag.PaneID)
	if !ok {
		return ""
	}
	if next, ok := s.Account(pane.AccountNext); ok && next.Name != "" {
		return "restarts on " + next.Name + " when its turn ends"
	}
	return ""
}

func PreparingWords(c ApprovalCard) string {
	if !c.IsShip() {
		return "still preparing"
	}
	if c.CommitsOnly() {
		return "preparing to commit"
	}
	return "preparing to ship"
}

func WaitWord(k WaitKind) string {
	switch k {
	case WaitPermission, WaitRead, WaitStart:
		return "to allow"
	case WaitQuestion:
		return "a question"
	case WaitPlan:
		return "a plan"
	case WaitCard:
		return "to approve"
	case WaitSignIn:
		return "to sign in"
	case WaitHold:
		return "held"
	case WaitPR:
		return "a PR"
	}
	return ""
}

func WaitingWord(w Waiting) string {
	if w.Kind == WaitCard && w.Ship && w.Commit {
		return "to commit"
	}
	if w.Kind == WaitCard && w.Ship {
		return "to ship"
	}
	return WaitWord(w.Kind)
}

func VerdictWord(verdict string) string {
	switch verdict {
	case "asks":
		return "asks:"
	case "failed":
		return "failed:"
	case "partial":
		return "part done ·"
	case "done":
		return "done ·"
	}
	return ""
}

func (s *State) RowTitle(ag *Agent) string {
	tab, ok := s.tabOfAgent(ag)
	if !ok {
		return ag.Name
	}
	p, hasPane := tab.Pane(ag.PaneID)
	switch {
	case hasPane && p.Renamed && p.Name != "":
		return p.Name
	case tab.Title != "" && !isNumber(tab.Title):
		return tab.Title
	case hasPane && p.Name != "":
		return p.Name
	}
	return ag.Name
}

func (s *State) tabOfAgent(ag *Agent) (Tab, bool) {
	for _, sp := range s.Spaces {
		for _, wt := range sp.Worktrees {
			for _, t := range wt.Tabs {
				if t.ID == ag.TabID {
					return t, true
				}
			}
		}
	}
	return Tab{}, false
}

func isNumber(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func AgentBranch(wt Worktree) string {
	if wt.Branch == "" || wt.Branch == "HEAD" {
		return wt.DisplayName()
	}
	return wt.Branch
}

func SubagentsShown(ag Agent, shown Status) bool {
	return ag.Subagents > 0 && (shown == Working || shown == Blocked)
}

func ShowsAge(ag Agent) bool {
	return !ag.OrderAt().IsZero() && !(ag.Status == Interrupted && !ag.Resuming)
}

func AgeLabel(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "now"
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d/time.Minute))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh", int(d/time.Hour))
	}
	return fmt.Sprintf("%dd", int(d/(24*time.Hour)))
}
