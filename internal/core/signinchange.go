package core

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

type SignInCause int

const (
	SignInLooked SignInCause = iota
	SignInAfterPrompt
	SignInAfterRefusal
	SignInFromSheet
	SignInFromSignOut
)

const (
	SignInChangedKind = "plan-sign-in-changed"
	SignedOutKind     = "plan-signed-out"
)

type KeepSignInEmail struct {
	Account ID
	Place   SignInPlace
}

type SplitSignIn struct {
	Account ID
	Place   SignInPlace
}

type PaneSignInHanded struct{ PaneID ID }

func (KeepSignInEmail) isCommand() {}
func (SplitSignIn) isCommand()     {}
func (PaneSignInHanded) isEvent()  {}

func (a *applier) applySignInChanges(cmd Command) error {
	switch c := cmd.(type) {
	case KeepSignInEmail:
		return a.keepSignInEmail(c)
	case SplitSignIn:
		return a.splitSignIn(c)
	case ReportSignInTrouble:
		a.reportSignInTrouble(c)
		return nil
	case ReportSandboxSignIn:
		if a.s.SandboxSignIn != c.Where {
			a.s.SandboxSignIn = c.Where
			a.emit(SandboxSignInChanged{})
		}
		return nil
	}
	return ErrUnknownCommand
}

func (a *applier) signInChanged(acc Account, c ReportSignIn, old SignInReading, had bool) {
	r := c.Reading
	if r.SignedIn {
		a.dropSignInNotices(acc.ID, c.Place, SignedOutKind)
	}
	switch c.Cause {
	case SignInFromSheet, SignInFromSignOut:
		return
	}
	switch {
	case r.SignedIn && r.Email != "":
		a.emailSignedIn(acc, c, old)
	case !r.SignedIn && had && old.SignedIn:
		a.signedOut(acc, c)
	}
}

func (a *applier) emailSignedIn(acc Account, c ReportSignIn, old SignInReading) {
	email := c.Reading.Email
	was := a.s.accountEmail(acc)
	if was == "" || sameEmail(was, email) {
		if acc.SignedInAs == "" {
			acc.SignedInAs = email
			a.putAccount(acc)
		}
		return
	}
	if old.SignedIn && sameEmail(old.Email, email) {
		return
	}
	n := Notice{Kind: SignInChangedKind, AccountID: acc.ID, SignInPlace: c.Place}
	where := a.s.SignInPlaceWords(c.Place)
	typed := a.s.typedIn(c)
	agents := a.s.PanesOnIn(acc.ID, c.Place)
	if acc.ID == TerminalAccountID(acc.Agent) {
		acc.SignedInAs = email
		a.putAccount(acc)
		n.Info = true
		n.Title = acc.Name + " is now signed in as " + email + " " + where
		n.Body = "It was " + was + "." + typed
		a.putSignInNotice(n)
		return
	}
	if known, ok := a.s.accountSignedInAs(email, acc.ID); ok {
		n.Title = acc.Name + " is now signed in as " + email + ", the account of " + known.Name
		n.Body = "It was " + was + "." + typed
		move := NoticeAction{Label: "Move Its " + agentWord(len(agents)) + " to " + known.Name, Cmd: RestartOnAccount{PaneIDs: agents, AccountID: known.ID},
			Line: forCount(len(agents), "It restarts; its conversation resumes.", "Each restarts; its conversation resumes.")}
		if len(agents) == 0 {
			move.Off = acc.Name + " has no agent " + where
		}
		n.Actions = []NoticeAction{move, {Label: "Sign In to " + acc.Name + " Again…", Cmd: SignInPlan{Account: acc.ID, Place: c.Place, Asker: AskedFromBalloon}, Plain: true}}
		a.putSignInNotice(n)
		return
	}
	n.Title = acc.Name + " is now signed in as " + email + " " + where
	n.Body = "It was " + was + "." + typed
	if len(agents) > 0 {
		n.Body += " " + acc.Name + "'s " + agentsCount(len(agents)) + " " + a.s.agentsPlaceWords(c.Place) + " run as " + email + " from their next request."
	}
	update := acc.Name + " is " + email + " " + where + "."
	for _, other := range a.s.signInPlacesOf(acc.ID) {
		if r, _ := a.s.SignInAt(acc.ID, other); other != c.Place && r.SignedIn && sameEmail(r.Email, was) {
			update += " " + a.s.signInPlaceName(other) + " it stays " + was + " until you sign in there."
		}
	}
	split := email + " gets this sign-in"
	switch len(agents) {
	case 0:
	case 1:
		split += " and this agent"
	default:
		split += " and these " + fmt.Sprint(len(agents)) + " agents"
	}
	split += ". " + acc.Name + " stays in the list, signed out " + where + "."
	n.Actions = []NoticeAction{
		{Label: "Update " + acc.Name, Cmd: KeepSignInEmail{Account: acc.ID, Place: c.Place}, Line: update},
		{Label: "Add as a New Account", Cmd: SplitSignIn{Account: acc.ID, Place: c.Place}, Line: split, Plain: true},
	}
	n.NoNotNow = true
	a.putSignInNotice(n)
}

func (a *applier) signedOut(acc Account, c ReportSignIn) {
	where := a.s.SignInPlaceWords(c.Place)
	n := Notice{Kind: SignedOutKind, AccountID: acc.ID, SignInPlace: c.Place}
	if c.Cause == SignInAfterPrompt {
		n.Title = acc.Name + " was signed out " + where
		if p, ok := a.s.paneWords(c.Pane); ok {
			n.Title += ", with /logout in " + p
		}
	} else {
		n.Title = acc.Name + " isn't signed in any more " + where
	}
	if k := len(a.s.PanesOnIn(acc.ID, c.Place)); k > 0 {
		n.Title += " · " + agentsCount(k) + " " + forCount(k, "waits", "wait")
	}
	n.Actions = []NoticeAction{
		{Label: "Sign In…", Cmd: SignInPlan{Account: acc.ID, Place: c.Place, Asker: AskedFromBalloon}},
		{Label: "Not Now", Cmd: NotNow{}, Plain: true},
	}
	n.NoNotNow = true
	a.putSignInNotice(n)
}

func (a *applier) putSignInNotice(n Notice) {
	a.dropSignInNotices(n.AccountID, n.SignInPlace, n.Kind)
	_ = a.apply(AddNotice{Notice: n})
}

func (a *applier) dropSignInNotices(account ID, place SignInPlace, kinds ...string) {
	n := len(a.s.Notices)
	a.s.Notices = slices.DeleteFunc(slices.Clone(a.s.Notices), func(x Notice) bool {
		return x.AccountID == account && x.SignInPlace == place && slices.Contains(kinds, x.Kind)
	})
	if len(a.s.Notices) != n {
		a.emit(NoticesChanged{})
	}
}

func (s *State) typedIn(c ReportSignIn) string {
	if c.Cause != SignInAfterPrompt {
		return ""
	}
	if p, ok := s.paneWords(c.Pane); ok {
		return " You signed in with /login in " + p + "."
	}
	return ""
}

func (s *State) PaneWords(pane ID) (string, bool) { return s.paneWords(pane) }

func (s *State) AgentTitleOfPane(pane ID) string {
	if ag := s.agentByPane(pane); ag != nil {
		return s.agentTitle(ag)
	}
	return ""
}

func (s *State) paneWords(pane ID) (string, bool) {
	ag := s.agentByPane(pane)
	sp, _, _, ok := s.Pane(pane)
	if ag == nil || !ok {
		return "", false
	}
	return s.agentTitle(ag) + " in " + sp.Name, true
}

func (s *State) agentsPlaceWords(p SignInPlace) string {
	if p == SignInSandboxes {
		return "in sandboxes on this Mac"
	}
	return s.SignInPlaceWords(p)
}

func (s *State) signInPlaceName(p SignInPlace) string {
	switch p {
	case SignInSandboxes:
		return "In sandboxes"
	case SignInThisMac:
		return "On this Mac"
	}
	return "On " + strings.TrimPrefix(s.SignInPlaceWords(p), "on ")
}

func agentWord(n int) string {
	if n == 1 {
		return "Agent"
	}
	return fmt.Sprintf("%d Agents", n)
}

func (s *State) PanesOnIn(account ID, place SignInPlace) []ID {
	var out []ID
	for _, ag := range s.Agents {
		acc, ok := s.PaneAccount(ag.PaneID)
		if !ok || acc.ID != account {
			continue
		}
		if p, ok := s.SignInPlaceOfPane(ag.PaneID); ok && p == place {
			out = append(out, ag.PaneID)
		}
	}
	return out
}

func (a *applier) keepSignInEmail(c KeepSignInEmail) error {
	acc, ok := a.s.Account(c.Account)
	if !ok {
		return NotFoundError{"account", c.Account}
	}
	r, _ := a.s.SignInAt(acc.ID, c.Place)
	if !r.SignedIn || r.Email == "" {
		return ValidationError{acc.Name + " isn't signed in " + a.s.SignInPlaceWords(c.Place)}
	}
	acc.SignedInAs = r.Email
	a.putAccount(acc)
	a.dropSignInNotices(acc.ID, c.Place, SignInChangedKind)
	a.endOtherEmail(acc.ID, c.Place)
	return nil
}

func (a *applier) splitSignIn(c SplitSignIn) error {
	acc, ok := a.s.Account(c.Account)
	if !ok || !acc.SignsInItself() {
		return NotFoundError{"Claude plan", c.Account}
	}
	r, _ := a.s.SignInAt(acc.ID, c.Place)
	if !r.SignedIn || r.Email == "" {
		return ValidationError{acc.Name + " isn't signed in " + a.s.SignInPlaceWords(c.Place)}
	}
	if acc.ID == TerminalAccountID(acc.Agent) {
		return ValidationError{acc.Name + " is what claude on this Mac is signed in to: it has no sign-in to give away"}
	}
	name := r.Email
	for i := 2; a.s.ValidateAccount(Account{Name: name, Agent: AgentClaude, Kind: AccountPlan, Way: WayBrowser}) != nil; i++ {
		name = fmt.Sprintf("%s %d", r.Email, i)
	}
	added := Account{ID: a.s.newID("acct"), Name: name, Agent: AgentClaude, Kind: AccountPlan, Way: WayBrowser, SignedInAs: r.Email,
		SignInFolders: map[SignInPlace]ID{c.Place: acc.SignInFolder(c.Place)}}
	acc.SignInFolders = maps.Clone(acc.SignInFolders)
	if acc.SignInFolders == nil {
		acc.SignInFolders = map[SignInPlace]ID{}
	}
	acc.SignInFolders[c.Place] = a.s.newID("folder")
	agents := a.s.PanesOnIn(acc.ID, c.Place)
	a.putAccount(acc)
	a.s.Settings.Accounts = append(slices.Clone(a.s.Settings.Accounts), added)
	a.emit(AccountsChanged{})
	out := SignInReading{At: r.At}
	a.keepReading(added.ID, c.Place, r)
	a.keepReading(acc.ID, c.Place, out)
	a.emit(SignInChanged{AccountID: added.ID, Place: c.Place})
	a.emit(SignInChanged{AccountID: acc.ID, Place: c.Place})
	for _, id := range agents {
		p := a.s.pane(id)
		p.AccountFrom = ""
		p.AccountPick, p.AccountRan = a.s.pickFor(p, added.ID), added.ID
		a.emit(PaneAccountChanged{PaneID: id})
		a.emit(PaneSignInHanded{PaneID: id})
	}
	a.dropSignInNotices(acc.ID, c.Place, SignInChangedKind)
	a.endOtherEmail(acc.ID, c.Place)
	return nil
}

func (a *applier) keepReading(account ID, place SignInPlace, r SignInReading) {
	if a.s.SignIns == nil {
		a.s.SignIns = map[ID]map[SignInPlace]SignInReading{}
	}
	if a.s.SignIns[account] == nil {
		a.s.SignIns[account] = map[SignInPlace]SignInReading{}
	}
	a.s.SignIns[account][place] = r
}

func (a *applier) endOtherEmail(account ID, place SignInPlace) {
	if p := a.planSignInAt(account, place); p != nil && p.End == PlanSignInOtherEmail {
		p.End = PlanSignedIn
		a.emit(PlanSignInChanged{ID: p.ID})
	}
}

func (s *State) SignInDiffers(account ID, place SignInPlace) (want string, differs bool) {
	acc, ok := s.Account(account)
	if !ok {
		return "", false
	}
	r, _ := s.SignInAt(account, place)
	want = s.accountEmail(acc)
	if !r.SignedIn || r.Email == "" || want == "" || sameEmail(r.Email, want) {
		return "", false
	}
	return want, true
}

func (s *State) LimitsCountFrom(account ID, place SignInPlace) bool {
	if _, differs := s.SignInDiffers(account, place); !differs {
		return true
	}
	return slices.ContainsFunc(s.Notices, func(n Notice) bool {
		return n.Kind == SignInChangedKind && n.AccountID == account && n.SignInPlace == place
	})
}

type SignInReadTroubleKind int

const (
	SignInUnreadable SignInReadTroubleKind = iota + 1
	SignInKeychainLocked
	SignInFolderGone
	SignInFolderUnreadable
)

type SignInReadTrouble struct {
	Kind    SignInReadTroubleKind
	Version string
	Path    string
	Line    string
}

func (t SignInReadTrouble) Words() string {
	switch t.Kind {
	case SignInUnreadable:
		if t.Version != "" {
			return "bento can't read who is signed in (claude " + t.Version + ")"
		}
		return "bento can't read who is signed in"
	case SignInKeychainLocked:
		return "claude can't read its sign-in: the login Keychain is locked"
	case SignInFolderGone:
		return "not signed in: its session folder " + t.Path + " is gone"
	case SignInFolderUnreadable:
		return "not signed in: bento can't read its session folder " + t.Path
	}
	return ""
}

type ReportSignInTrouble struct {
	AccountID ID
	Place     SignInPlace
	Trouble   SignInReadTrouble
}

func (ReportSignInTrouble) isCommand() {}

func (a *applier) reportSignInTrouble(c ReportSignInTrouble) {
	if acc, ok := a.s.Account(c.AccountID); !ok || !acc.SignsInItself() {
		return
	}
	if a.s.SignInTroubles == nil {
		a.s.SignInTroubles = map[ID]map[SignInPlace]SignInReadTrouble{}
	}
	if a.s.SignInTroubles[c.AccountID] == nil {
		a.s.SignInTroubles[c.AccountID] = map[SignInPlace]SignInReadTrouble{}
	}
	if a.s.SignInTroubles[c.AccountID][c.Place] == c.Trouble {
		return
	}
	a.s.SignInTroubles[c.AccountID][c.Place] = c.Trouble
	a.emit(SignInChanged{AccountID: c.AccountID, Place: c.Place})
}

func (s *State) SignInTroubleAt(account ID, place SignInPlace) (SignInReadTrouble, bool) {
	t, ok := s.SignInTroubles[account][place]
	return t, ok && t.Kind != 0
}

type SandboxSignInWhere struct {
	Type SandboxType
	Off  string
}

type ReportSandboxSignIn struct{ Where SandboxSignInWhere }

type SandboxSignInChanged struct{}

func (ReportSandboxSignIn) isCommand() {}
func (SandboxSignInChanged) isEvent()  {}

const NoSandboxToSignIn = "Start Docker to sign in for sandboxes on this Mac"

func PickSandboxSignIn(each []SandboxSignInWhere) SandboxSignInWhere {
	order := []SandboxType{SandboxDocker, SandboxVM, SandboxMac}
	for _, t := range order {
		for _, w := range each {
			if w.Type == t && w.Off == "" {
				return w
			}
		}
	}
	for _, t := range order {
		for _, w := range each {
			if w.Type == t && w.Off != "" {
				return SandboxSignInWhere{Off: w.Off}
			}
		}
	}
	return SandboxSignInWhere{Off: NoSandboxToSignIn}
}

func (a Account) TokenWayIgnored() string {
	if !a.SignsInItself() {
		return ""
	}
	switch a.Way {
	case WayPaste, WayEnv, WayFile, WayScript:
		name := strings.TrimSpace(a.Name)
		if name == "" {
			name = "A Claude plan"
		}
		return name + ": a Claude plan signs in with claude; a token from a script, a file or a variable isn't used."
	}
	return ""
}

func (a Account) TokenWayRefused() error {
	if w := a.TokenWayIgnored(); w != "" {
		return ValidationError{w + " Add it with Sign In…"}
	}
	return nil
}
