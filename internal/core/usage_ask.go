package core

import "time"

const AskIdlePlanLimits = false

var askLimits = AskIdlePlanLimits

const LimitsAskEvery = 15 * time.Minute

type LimitsAsk struct {
	Place SignInPlace
	At    time.Time
	Runs  bool
}

type LookAtLimits struct{}

type PlanLimitsAnswered struct {
	Account ID
	Failed  string
}

type PlanLimitsAsked struct {
	Account ID
	Place   SignInPlace
}

func (LookAtLimits) isCommand()       {}
func (PlanLimitsAnswered) isCommand() {}
func (PlanLimitsAsked) isEvent()      {}

func (s *State) AskingLimits(account ID) bool {
	return s.LimitsAsks[account].Runs
}

func (s *State) limitsAskPlace(acc Account, on bool, now time.Time) (SignInPlace, bool) {
	if !on || !acc.SignsInItself() {
		return "", false
	}
	if at := s.AccountUsage[acc.ID].At; !at.IsZero() && now.Sub(at) < LimitsAskEvery {
		return "", false
	}
	if last, ok := s.LimitsAsks[acc.ID]; ok && (last.Runs || now.Sub(last.At) < LimitsAskEvery) {
		return "", false
	}
	if !s.SignedIn(acc.ID, SignInThisMac) {
		return "", false
	}
	return SignInThisMac, true
}

func (a *applier) lookAtLimits() {
	for _, acc := range append(a.s.MacAccounts(AgentClaude), a.s.ProjectAccounts(AgentClaude)...) {
		place, ok := a.s.limitsAskPlace(acc, askLimits, a.now)
		if !ok {
			continue
		}
		if a.s.LimitsAsks == nil {
			a.s.LimitsAsks = map[ID]LimitsAsk{}
		}
		a.s.LimitsAsks[acc.ID] = LimitsAsk{Place: place, At: a.now, Runs: true}
		a.emit(PlanLimitsAsked{Account: acc.ID, Place: place})
		a.emit(UsageChanged{})
	}
}

func (a *applier) planLimitsAnswered(c PlanLimitsAnswered) error {
	ask, ok := a.s.LimitsAsks[c.Account]
	if !ok || !ask.Runs {
		return nil
	}
	ask.Runs = false
	a.s.LimitsAsks[c.Account] = ask
	a.emit(UsageChanged{})
	return nil
}

func ReadingAge(at, now time.Time) string {
	if now.Sub(at) < time.Minute {
		return "as of now"
	}
	return "as of " + usageClock(at, now)
}

func ReadingStale(at, now time.Time) bool {
	return !at.IsZero() && now.Sub(at) >= LimitsAskEvery
}

func (s *State) NoReadingWords(acc Account) string {
	if acc.ID == OpencodeOwnSignIn {
		return "No reading yet"
	}
	for _, r := range s.SignIns[acc.ID] {
		if r.SignedIn {
			return "No reading yet"
		}
	}
	if acc.ID == TerminalAccountID(AgentClaude) {
		return "No reading yet"
	}
	return "No reading yet: not signed in anywhere"
}

func LimitsAsked() bool { return askLimits }

func LimitsFoot() string {
	if askLimits {
		return "Usage · read from agent responses. Idle accounts are checked when you view them."
	}
	return "Usage · read from agent responses."
}
