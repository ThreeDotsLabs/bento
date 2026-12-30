package core

import (
	"slices"
	"strings"
	"time"
)

type SignInAsker int

const (
	AskedInSettings SignInAsker = iota
	AskedForStart
	AskedFromBalloon
)

type PlanSignInEnd int

const (
	PlanSignInRuns PlanSignInEnd = iota
	PlanSignedIn
	PlanSignInCancelled
	PlanSignInFailed
	PlanSignInTimedOut
	PlanSignInOtherEmail
	PlanSignInKnown
	PlanSignInNoSandbox
)

const PlanSignInTimeout = 10 * time.Minute

type PlanSignIn struct {
	ID       ID
	Account  ID
	New      bool
	Place    SignInPlace
	Asker    SignInAsker
	Panes    []ID
	SignOut  bool
	Began    time.Time
	Runs     int
	End      PlanSignInEnd
	Checking bool
	Reading  SignInReading
	Why      string
	Was      string
	Known    ID
}

func (p PlanSignIn) Running() bool { return p.End == PlanSignInRuns }

type SignInPlan struct {
	Account ID
	Place   SignInPlace
	Asker   SignInAsker
	Pane    ID
}

type SignInNewPlan struct {
	Place SignInPlace
	Asker SignInAsker
}

type SignInForStart struct{ PaneID ID }

type SignOutPlan struct {
	Account ID
	Place   SignInPlace
}

type CancelPlanSignIn struct{ ID ID }

type StartPlanSignInAgain struct{ ID ID }

type ClosePlanSignIn struct{ ID ID }

type PlanSignInSucceeded struct{ ID ID }

type PlanSignInEnded struct {
	ID        ID
	Read      bool
	Reading   SignInReading
	Why       string
	TimedOut  bool
	NoSandbox string
}

type AddSignedInPlan struct {
	ID           ID
	Name         string
	NewAgentsUse bool
}

type ReadPlanSignIn struct {
	Account ID
	Place   SignInPlace
}

type PlanSignInStarted struct{ ID ID }

type PlanSignInStopped struct {
	ID   ID
	Drop bool
}

type PlanSignInChanged struct{ ID ID }

type PlanSignInReadAsked struct {
	Account ID
	Place   SignInPlace
}

func (SignInPlan) isCommand()           {}
func (SignInNewPlan) isCommand()        {}
func (SignInForStart) isCommand()       {}
func (SignOutPlan) isCommand()          {}
func (CancelPlanSignIn) isCommand()     {}
func (StartPlanSignInAgain) isCommand() {}
func (ClosePlanSignIn) isCommand()      {}
func (PlanSignInSucceeded) isCommand()  {}
func (PlanSignInEnded) isCommand()      {}
func (AddSignedInPlan) isCommand()      {}
func (ReadPlanSignIn) isCommand()       {}
func (PlanSignInStarted) isEvent()      {}
func (PlanSignInStopped) isEvent()      {}
func (PlanSignInChanged) isEvent()      {}
func (PlanSignInReadAsked) isEvent()    {}

func (a *applier) applyPlanSignIns(cmd Command) error {
	switch c := cmd.(type) {
	case SignInPlan:
		return a.signInPlan(c)
	case SignInNewPlan:
		return a.signInNewPlan(c)
	case SignInForStart:
		w, ok := a.s.SignInWaitOf(c.PaneID)
		if ag := a.s.agentByPane(c.PaneID); !ok && ag != nil && a.s.refusedSignIn(ag) {
			w, ok = StartSignIn{Account: ag.Refused.Account, Place: ag.Refused.Place}, true
		}
		if !ok {
			return ValidationError{"this start waits for no sign-in"}
		}
		if acc, known := a.s.Account(w.Account); known && !acc.SignsInItself() {
			return a.signInAgain(SignInAgain{AccountID: acc.ID})
		}
		return a.signInPlan(SignInPlan{Account: w.Account, Place: w.Place, Asker: AskedForStart, Pane: c.PaneID})
	case SignOutPlan:
		return a.signOutPlan(c)
	case CancelPlanSignIn:
		p := a.s.planSignIn(c.ID)
		if p == nil {
			return NotFoundError{"sign-in", c.ID}
		}
		if p.Running() {
			p.End = PlanSignInCancelled
			a.emit(PlanSignInStopped{ID: p.ID, Drop: p.New})
			a.emit(PlanSignInChanged{ID: p.ID})
		}
		return nil
	case StartPlanSignInAgain:
		p := a.s.planSignIn(c.ID)
		if p == nil {
			return NotFoundError{"sign-in", c.ID}
		}
		if p.Running() {
			a.emit(PlanSignInStopped{ID: p.ID})
		}
		a.runPlanSignIn(p)
		return nil
	case ClosePlanSignIn:
		i := slices.IndexFunc(a.s.PlanSignIns, func(p PlanSignIn) bool { return p.ID == c.ID })
		if i < 0 {
			return nil
		}
		p := a.s.PlanSignIns[i]
		if _, added := a.s.Account(p.Account); p.Running() || p.New && !added {
			a.emit(PlanSignInStopped{ID: p.ID, Drop: p.New && !added})
		}
		a.s.PlanSignIns = slices.Delete(slices.Clone(a.s.PlanSignIns), i, i+1)
		a.emit(PlanSignInChanged{ID: p.ID})
		return nil
	case PlanSignInSucceeded:
		if p := a.s.planSignIn(c.ID); p != nil && p.Running() && !p.Checking {
			p.Checking = true
			a.emit(PlanSignInChanged{ID: p.ID})
		}
		return nil
	case PlanSignInEnded:
		return a.planSignInEnded(c)
	case AddSignedInPlan:
		return a.addSignedInPlan(c)
	case ReadPlanSignIn:
		if acc, ok := a.s.Account(c.Account); !ok || !acc.SignsInItself() {
			return NotFoundError{"Claude plan", c.Account}
		}
		a.emit(PlanSignInReadAsked{Account: c.Account, Place: c.Place})
		return nil
	}
	return ErrUnknownCommand
}

func (s *State) planSignIn(id ID) *PlanSignIn {
	for i := range s.PlanSignIns {
		if s.PlanSignIns[i].ID == id {
			return &s.PlanSignIns[i]
		}
	}
	return nil
}

func (s *State) PlanSignInOf(id ID) (PlanSignIn, bool) {
	if p := s.planSignIn(id); p != nil {
		return *p, true
	}
	return PlanSignIn{}, false
}

func (s *State) PlanSignInAt(account ID, place SignInPlace) (PlanSignIn, bool) {
	for _, p := range s.PlanSignIns {
		if p.Account == account && p.Place == place && !p.SignOut {
			return p, true
		}
	}
	return PlanSignIn{}, false
}

func (s *State) signInPlaceRefused(place SignInPlace) string {
	switch place {
	case SignInThisMac, SignInSandboxes:
		return ""
	}
	id, ok := place.RemEnv()
	if !ok {
		return "there is no such place to sign in"
	}
	h, found := s.RemEnv(id)
	if !found {
		return "that remote environment is no longer in bento (Settings › Remote Environments)"
	}
	if why := s.PlaceIn(id).PlanSignInOff(); why != "" {
		return why
	}
	if s.signInUnreached(id) {
		return "bento can't reach " + h.Name + " now, and a Claude plan signs in there on its server"
	}
	return ""
}

func (s *State) signInUnreached(id ID) bool {
	f, ok := s.Reached(id)
	return ok && f.Down()
}

func (a *applier) signInPlan(c SignInPlan) error {
	acc, ok := a.s.Account(c.Account)
	if !ok {
		return NotFoundError{"account", c.Account}
	}
	if !acc.SignsInItself() {
		return ValidationError{acc.Name + " isn't a Claude plan: " + acc.Name + " needs no sign-in, bento hands its key over"}
	}
	if why := a.s.signInPlaceRefused(c.Place); why != "" {
		return ValidationError{why}
	}
	if p := a.planSignInAt(c.Account, c.Place); p != nil {
		if c.Pane != "" && !slices.Contains(p.Panes, c.Pane) {
			p.Panes = append(slices.Clone(p.Panes), c.Pane)
		}
		if !p.Running() && p.End != PlanSignedIn {
			a.runPlanSignIn(p)
		}
		a.emit(PlanSignInChanged{ID: p.ID})
		return nil
	}
	p := PlanSignIn{ID: a.s.newID("signin"), Account: acc.ID, Place: c.Place, Asker: c.Asker}
	if c.Pane != "" {
		p.Panes = []ID{c.Pane}
	}
	a.s.PlanSignIns = append(slices.Clone(a.s.PlanSignIns), p)
	a.runPlanSignIn(a.s.planSignIn(p.ID))
	return nil
}

func (a *applier) planSignInAt(account ID, place SignInPlace) *PlanSignIn {
	for i := range a.s.PlanSignIns {
		if p := &a.s.PlanSignIns[i]; p.Account == account && p.Place == place && !p.SignOut {
			return p
		}
	}
	return nil
}

func (a *applier) signInNewPlan(c SignInNewPlan) error {
	if why := a.s.signInPlaceRefused(c.Place); why != "" {
		return ValidationError{why}
	}
	p := PlanSignIn{ID: a.s.newID("signin"), Account: a.s.newID("acct"), New: true, Place: c.Place, Asker: c.Asker}
	a.s.PlanSignIns = append(slices.Clone(a.s.PlanSignIns), p)
	a.runPlanSignIn(a.s.planSignIn(p.ID))
	return nil
}

func (a *applier) signOutPlan(c SignOutPlan) error {
	acc, ok := a.s.Account(c.Account)
	if !ok || !acc.SignsInItself() {
		return NotFoundError{"Claude plan", c.Account}
	}
	if why := a.s.signInPlaceRefused(c.Place); why != "" {
		return ValidationError{why}
	}
	for _, p := range a.s.PlanSignIns {
		if p.Account == c.Account && p.Place == c.Place && p.SignOut && p.Running() {
			return nil
		}
	}
	p := PlanSignIn{ID: a.s.newID("signout"), Account: acc.ID, Place: c.Place, Asker: AskedInSettings, SignOut: true}
	a.s.PlanSignIns = append(slices.Clone(a.s.PlanSignIns), p)
	a.runPlanSignIn(a.s.planSignIn(p.ID))
	return nil
}

func (a *applier) runPlanSignIn(p *PlanSignIn) {
	p.End, p.Began, p.Reading, p.Why, p.Was, p.Known = PlanSignInRuns, a.now, SignInReading{}, "", "", ""
	p.Checking = false
	p.Runs++
	a.emit(PlanSignInStarted{ID: p.ID})
	a.emit(PlanSignInChanged{ID: p.ID})
}

func (a *applier) planSignInEnded(c PlanSignInEnded) error {
	p := a.s.planSignIn(c.ID)
	if p == nil || !p.Running() {
		return nil
	}
	defer a.emit(PlanSignInChanged{ID: p.ID})
	p.Checking = false
	switch {
	case c.NoSandbox != "":
		p.End, p.Why = PlanSignInNoSandbox, c.NoSandbox
		return nil
	case c.TimedOut:
		p.End, p.Why = PlanSignInTimedOut, "Nothing came in 10 minutes."
		a.emit(PlanSignInStopped{ID: p.ID})
		return nil
	case !c.Read:
		p.End, p.Why = PlanSignInFailed, firstNonEmptyWords(c.Why, "bento couldn't read who is signed in")
		return nil
	}
	c.Reading.At = a.now
	if p.SignOut {
		_ = a.apply(ReportSignIn{AccountID: p.Account, Place: p.Place, Reading: c.Reading, Cause: SignInFromSignOut})
		a.s.PlanSignIns = slices.DeleteFunc(slices.Clone(a.s.PlanSignIns), func(x PlanSignIn) bool { return x.ID == c.ID })
		return nil
	}
	if !c.Reading.SignedIn {
		p.End, p.Why = PlanSignInFailed, firstNonEmptyWords(c.Why, "claude's sign-in ended without signing in")
		if !p.New {
			_ = a.apply(ReportSignIn{AccountID: p.Account, Place: p.Place, Reading: c.Reading, Cause: SignInFromSheet})
		}
		return nil
	}
	p.Reading = c.Reading
	if p.New {
		if known, ok := a.s.accountSignedInAs(c.Reading.Email, ""); ok {
			p.End, p.Known = PlanSignInKnown, known.ID
			a.emit(PlanSignInStopped{ID: p.ID, Drop: true})
			return nil
		}
		p.End = PlanSignedIn
		return nil
	}
	acc, ok := a.s.Account(p.Account)
	if !ok {
		p.End, p.Why = PlanSignInFailed, "the account went while it signed in"
		return nil
	}
	was := a.s.accountEmail(acc)
	_ = a.apply(ReportSignIn{AccountID: p.Account, Place: p.Place, Reading: c.Reading, Cause: SignInFromSheet})
	if was != "" && !sameEmail(was, c.Reading.Email) && acc.ID != TerminalAccountID(acc.Agent) {
		p.End, p.Was = PlanSignInOtherEmail, was
		return nil
	}
	p.End = PlanSignedIn
	if acc.SignedInAs == "" || acc.ID == TerminalAccountID(acc.Agent) {
		acc.SignedInAs = c.Reading.Email
		a.putAccount(acc)
	}
	return nil
}

func (a *applier) addSignedInPlan(c AddSignedInPlan) error {
	p := a.s.planSignIn(c.ID)
	if p == nil || !p.New || p.End != PlanSignedIn {
		return ValidationError{"no new account signed in to add"}
	}
	if _, ok := a.s.Account(p.Account); ok {
		return ValidationError{"it is added already"}
	}
	name := strings.TrimSpace(c.Name)
	if name == "" {
		name = p.Reading.Email
	}
	acc := Account{ID: p.Account, Name: name, Agent: AgentClaude, Kind: AccountPlan, Way: WayBrowser, SignedInAs: p.Reading.Email}
	if err := a.s.ValidateAccount(acc); err != nil {
		return err
	}
	a.s.Settings.Accounts = append(slices.Clone(a.s.Settings.Accounts), acc)
	a.emit(AccountsChanged{})
	_ = a.apply(ReportSignIn{AccountID: acc.ID, Place: p.Place, Reading: p.Reading, Cause: SignInFromSheet})
	if c.NewAgentsUse {
		if err := a.apply(SetDefaultAccount{Agent: AgentClaude, ID: acc.ID}); err != nil {
			return err
		}
	}
	a.s.PlanSignIns = slices.DeleteFunc(slices.Clone(a.s.PlanSignIns), func(x PlanSignIn) bool { return x.ID == c.ID })
	a.emit(PlanSignInChanged{ID: c.ID})
	return nil
}

func (a *applier) putAccount(acc Account) {
	st := &a.s.Settings
	switch i := slices.IndexFunc(st.Accounts, func(x Account) bool { return x.ID == acc.ID }); {
	case i >= 0:
		st.Accounts = slices.Clone(st.Accounts)
		st.Accounts[i] = acc
	case acc.ID == TerminalAccountID(acc.Agent):
		st.Accounts = append(slices.Clone(st.Accounts), acc)
	default:
		return
	}
	a.emit(AccountsChanged{})
}

func (s *State) accountEmail(acc Account) string {
	if acc.SignedInAs != "" {
		return acc.SignedInAs
	}
	for _, place := range s.signInPlacesOf(acc.ID) {
		if r, _ := s.SignInAt(acc.ID, place); r.SignedIn && r.Email != "" {
			return r.Email
		}
	}
	return ""
}

func (s *State) accountSignedInAs(email string, but ID) (Account, bool) {
	if email == "" {
		return Account{}, false
	}
	for _, acc := range s.claudePlans() {
		if acc.ID != but && sameEmail(s.accountEmail(acc), email) {
			return acc, true
		}
	}
	return Account{}, false
}

func (s *State) claudePlans() []Account {
	var out []Account
	for _, acc := range s.MacAccounts(AgentClaude) {
		if acc.SignsInItself() {
			out = append(out, acc)
		}
	}
	return out
}

func (s *State) signInPlacesOf(account ID) []SignInPlace {
	var out []SignInPlace
	for p := range s.SignIns[account] {
		out = append(out, p)
	}
	slices.SortFunc(out, compareSignInPlaces)
	return out
}

func compareSignInPlaces(x, y SignInPlace) int {
	rank := func(p SignInPlace) int {
		switch p {
		case SignInThisMac:
			return 0
		case SignInSandboxes:
			return 1
		}
		return 2
	}
	if d := rank(x) - rank(y); d != 0 {
		return d
	}
	return strings.Compare(string(x), string(y))
}

func sameEmail(x, y string) bool {
	return strings.EqualFold(strings.TrimSpace(x), strings.TrimSpace(y))
}

func firstNonEmptyWords(ws ...string) string {
	for _, w := range ws {
		if strings.TrimSpace(w) != "" {
			return w
		}
	}
	return ""
}
