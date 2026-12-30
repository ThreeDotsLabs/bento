package core

import (
	"fmt"
	"math"
	"slices"
	"time"
)

type AgentRow struct {
	Status            string `json:"status"`
	Title             string `json:"title"`
	Space             string `json:"space"`
	Branch            string `json:"branch"`
	Subagents         int    `json:"subagents,omitempty"`
	Shells            int    `json:"shells,omitempty"`
	Queued            int    `json:"queued,omitempty"`
	Held              bool   `json:"queued_held,omitempty"`
	Kept              int    `json:"kept,omitempty"`
	RemoteEnvironment string `json:"remote_environment,omitempty"`
	RemoteLinkDown    bool   `json:"remote_link_down,omitempty"`
	NotReached        string `json:"not_reached,omitempty"`
	UsageShare        int    `json:"usage_share_percent,omitempty"`
	Age               string `json:"age,omitempty"`
	Working           bool   `json:"working,omitempty"`
	Under             string `json:"line,omitempty"`
}

func (s *State) AgentRowOf(ag *Agent, now time.Time) AgentRow {
	t := s.withoutAsks()
	shown := t.AgentStatus(ag)
	return t.RowOf(ag, now, shown, t.UnderOf(ag, now, shown, t.SaidOf(ag), t.AccountWords(ag)))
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
	row := AgentRow{Status: shown.String(), Title: s.RowTitle(ag), Space: sp.Name, Branch: AgentBranch(wt), Shells: ag.Shells, Queued: len(ag.waiting())}
	if SubagentsShown(*ag, shown) {
		row.Subagents = ag.Subagents
	}
	row.Held, row.Kept = row.Queued > 0 && ag.Held(), len(ag.Outbox)-row.Queued
	if h, down, ok := s.AgentRemEnvOf(ag); ok {
		row.RemoteEnvironment, row.RemoteLinkDown = h.Name, down
		if f, ok := s.NotReached(ag); ok {
			row.NotReached = ReachToolWords(f)
		}
	}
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
	if p := s.AgentShare(ag.ID, now).Percent; p >= UsageShareNotable {
		return int(math.Round(p))
	}
	return 0
}

func (s *State) worktreeOfAgent(ag *Agent) (Space, Worktree, bool) {
	sp, wt := s.worktree(ag.WorktreeID)
	if wt == nil {
		return Space{}, Worktree{}, false
	}
	return *sp, *wt, true
}

type UnderKind uint8

const (
	UnderNone UnderKind = iota
	UnderWait
	UnderPreparing
	UnderAccount
	UnderSaid
	UnderHold
	UnderFrom
	UnderTrouble
	UnderStuck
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

func (s *State) UnderOf(ag *Agent, now time.Time, shown Status, said Said, account string) RowUnder {
	if shown == Blocked {
		if w := s.WaitingFor(ag); w.Kind != WaitNone {
			return RowUnder{Kind: UnderWait, Wait: w, Word: WaitingWord(w), Text: w.Detail}
		}
	}
	if words := s.StuckWords(ag); words != "" {
		return RowUnder{Kind: UnderStuck, Word: words}
	}
	if text := s.HoldUnder(ag); text != "" {
		return RowUnder{Kind: UnderHold, Text: text}
	}
	if shown == Working && ag.API.Lasting(now) {
		return RowUnder{Kind: UnderTrouble, Text: ag.API.Words(now)}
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
	if p := s.spacePane(ag.PaneID); p != nil && p.JoinedFrom != "" {
		return RowUnder{Kind: UnderFrom, Text: "from " + p.JoinedFrom}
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
	pane := s.spacePane(ag.PaneID)
	if pane == nil {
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

const HandWord = "to start"

func WaitingWord(w Waiting) string {
	if w.Kind == WaitCard && w.Hand {
		return HandWord
	}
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
	_, _, tab := s.tab(ag.TabID)
	if tab == nil {
		return ag.Name
	}
	p := tab.pane(ag.PaneID)
	hasPane := p != nil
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

func AgentBranch(wt Worktree) string { return AgentBranchOf(&wt) }

func AgentBranchOf(wt *Worktree) string {
	if wt.Branch == "" || wt.Branch == "HEAD" {
		return wt.DisplayName()
	}
	return wt.Branch
}

func SubagentsShown(ag Agent, shown Status) bool {
	return ag.Subagents > 0 && (shown == Working || shown == Blocked)
}

func ShowsAge(ag Agent) bool {
	return !ag.OrderAt().IsZero() && !(ag.Status == Interrupted && !ag.Resuming && ag.CutByEngine == "")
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
