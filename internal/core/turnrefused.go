package core

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

type TurnRefused struct {
	Account   ID            `json:"account,omitempty"`
	Place     SignInPlace   `json:"place,omitempty"`
	At        time.Time     `json:"at"`
	Read      SignInReading `json:"read,omitzero"`
	Out       bool          `json:"out,omitempty"`
	Unread    string        `json:"unread,omitempty"`
	Name      string        `json:"name,omitempty"`
	Restarted bool          `json:"restarted,omitempty"`
}

type RefusedOn struct {
	Account ID
	Place   SignInPlace
	Unread  string
}

type RefusedView struct {
	Says    string
	Account Account
	Place   SignInPlace
	SignIn  bool
	Known   bool
	Removed bool
	Restart bool
	Moved   bool
	Seen    bool
	ReadOut bool
}

func (s *State) RefusedTurn(ag *Agent) (RefusedView, bool) {
	if ag.Refused == nil || ag.Asleep || ag.InTurn() || ag.Exited && len(ag.Outbox) == 0 {
		return RefusedView{}, false
	}
	return s.refusedView(ag), true
}

func (s *State) RefusedWhy(ag *Agent) string {
	if ag.Refused == nil {
		return ""
	}
	return s.refusedView(ag).Says
}

func (s *State) refusedView(ag *Agent) RefusedView {
	r := ag.Refused
	acc, known := s.Account(r.Account)
	v := RefusedView{Account: acc, Place: r.Place, Known: known}
	switch {
	case !known && r.Account != "":
		v.Removed, v.Seen, v.Restart = true, true, !r.Restarted
		name := r.Name
		if name == "" {
			name = "its account"
		}
		runs := " runs on, "
		if !v.Restart {
			runs = " ran on, "
		}
		v.Says = "The account " + AgentKindOfName(ag.Name).Name() + runs + name + ", was removed."
		return v
	case !known:
		v.SignIn, v.Seen = true, AgentKindOfName(ag.Name).saysSignedIn()
		v.Says = AgentKindOfName(ag.Name).Display() + " isn't signed in " + s.SignInPlaceWords(r.Place) + "."
	case s.onAnotherAccount(ag, r):
		v.Moved = true
		v.Says = Possessive(AgentKindOfName(ag.Name).Name()) + " last turn was refused on " + acc.Name + "."
		return v
	case acc.SignsInItself():
		v.SignIn, v.Seen = true, r.Out
		v.Says = s.NotSignedInWords(StartSignIn{Account: acc.ID, Place: r.Place}) + "."
	case acc.BrowserSignIn() && acc.Way == WayTerminal:
		v.SignIn, v.Seen = true, r.Out
		v.Says = s.NotSignedInWords(StartSignIn{Account: acc.ID, Place: SignInThisMac}) + "."
	case acc.BrowserSignIn():
		v.SignIn, v.Seen = true, true
		v.Says = acc.SignInName() + " isn't signed in any more."
	default:
		v.Seen = acc.Way == WayPaste
		v.Says = Possessive(acc.Name) + " key was refused. Check it in Settings › Accounts."
	}
	if r.Unread != "" {
		v.Says, v.Seen = r.Unread+".", false
	}
	v.ReadOut = v.Known && v.SignIn && r.Out && r.Unread == ""
	return v
}

func (s *State) refusedSignIn(ag *Agent) bool {
	if ag.Refused == nil {
		return false
	}
	v, ok := s.RefusedTurn(ag)
	return ok && v.SignIn
}

func (s *State) RefusedKeepsWords(ag *Agent) string {
	v, ok := s.RefusedTurn(ag)
	if !ok {
		return ""
	}
	kept, _ := ag.kept()
	when := "."
	if until := v.Until(); until != "" {
		when = " " + until + "."
	}
	switch {
	case len(kept) == 0 && s.typedAgent(*ag):
		return "Send the prompt again" + when
	case len(kept) == 0:
		return ""
	}
	says := isKept(kept) + " " + sendAgain(kept) + when
	if partway(kept) {
		return AgentKindOfName(ag.Name).Name() + " stopped partway. " + says
	}
	return says
}

func (s *State) onAnotherAccount(ag *Agent, r *TurnRefused) bool {
	runs, ok := s.PaneAccount(ag.PaneID)
	return ok && runs.ID != r.Account && r.Restarted
}

func (v RefusedView) Until() string {
	switch {
	case v.Removed && !v.Restart, v.Moved:
		return ""
	case v.Removed:
		return "after the restart"
	case v.SignIn:
		return "once you sign in"
	}
	return "once the key is changed"
}

func (v RefusedView) Word() string {
	switch {
	case v.Removed:
		return "account removed"
	case v.Moved:
		return "turn refused"
	case v.SignIn:
		return WaitWord(WaitSignIn)
	}
	return "key refused"
}

type AgentRanTool struct{ AgentID ID }

func (AgentRanTool) isCommand() {}

type RefusalOver struct{ AgentID ID }

func (RefusalOver) isCommand() {}

type OwnSignInLooked struct {
	AccountID ID
	In        bool
}

func (OwnSignInLooked) isCommand() {}

func (a *applier) applyRefused(cmd Command) error {
	switch c := cmd.(type) {
	case AgentRanTool:
		ag := a.s.agent(c.AgentID)
		if ag == nil {
			return NotFoundError{"agent", c.AgentID}
		}
		ag.TurnRanTool = true
		return nil
	case RefusalOver:
		ag := a.s.agent(c.AgentID)
		if ag == nil {
			return NotFoundError{"agent", c.AgentID}
		}
		a.refusedEnds(ag)
		return nil
	case OwnSignInLooked:
		a.eachRefused(func(r TurnRefused) (over, out bool) {
			if r.Account != c.AccountID {
				return false, false
			}
			return c.In && r.Out, !c.In
		})
		return nil
	}
	return ErrUnknownCommand
}

func (a *applier) refusedOut(ag *Agent) {
	out := *ag.Refused
	out.Out = true
	ag.Refused = &out
	a.emit(PaneChanged{ag.PaneID})
}

type SentWords struct {
	OutboxItem
	InTurn bool `json:"inTurn,omitempty"`
}

func (a *applier) keepTurnWords(ag *Agent, prompt string, others, newTurn bool) (typed time.Time) {
	if newTurn {
		ag.TurnWords, ag.TurnRanTool = nil, false
	}
	prompt = PlainPrompt(prompt)
	it := OutboxItem{WorktreeID: ag.WorktreeID, Text: prompt, ByOthers: others}
	if i := slices.IndexFunc(ag.Sent, func(w SentWords) bool { return a.took(w.OutboxItem, prompt) }); i >= 0 {
		it = ag.Sent[i].OutboxItem
		typed = it.Typed
		ag.Sent = slices.Delete(slices.Clone(ag.Sent), i, i+1)
	}
	if it.Text != "" || len(it.ThreadIDs) > 0 {
		ag.TurnWords = append(slices.Clone(ag.TurnWords), it)
	}
	return typed
}

func (a *applier) took(it OutboxItem, prompt string) bool {
	if prompt == "" || it.Text != "" && SamePrompt(it.Text, prompt) {
		return true
	}
	if len(it.Images) > 0 {
		return SamePrompt(imageTokens.ReplaceAllString(it.Text, ""), imageTokens.ReplaceAllString(prompt, "")) || strings.TrimSpace(imageTokens.ReplaceAllString(it.Text, "")) == ""
	}
	return it.Text == "" && slices.ContainsFunc(it.ThreadIDs, func(id ID) bool {
		_, t, ok := a.s.Thread(id)
		return ok && len(t.Comments) > 0 && strings.Contains(promptWords(prompt), promptWords(t.Comments[len(t.Comments)-1].Body))
	})
}

func (ag *Agent) turnTook() {
	heard := len(ag.TurnWords) > 0 || ag.HeardPromptAt.After(ag.StartedAt)
	ag.TurnWords = nil
	if !heard {
		ag.Sent = nil
	}
	ag.Sent = slices.DeleteFunc(slices.Clone(ag.Sent), func(w SentWords) bool { return !w.InTurn })
	for i := range ag.Sent {
		ag.Sent[i].InTurn = false
	}
}

func (a *applier) turnRefused(ag *Agent, c RefusedOn) {
	r := TurnRefused{Account: c.Account, Place: c.Place, At: a.now, Unread: c.Unread}
	if acc, ok := a.s.Account(c.Account); ok {
		r.Name = acc.Name
	}
	r.Read, _ = a.s.SignInAt(c.Account, c.Place)
	r.Out = a.s.SignInKnownOut(c.Account, c.Place)
	ag.Refused = &r
	a.deliversNow(ag, func(it OutboxItem) bool { return it.Delivering })
	a.shipAskRefused(ag)
	a.dropNotSure(ag)
	words := slices.Clone(ag.TurnWords)
	for _, w := range ag.Sent {
		words = append(words, w.OutboxItem)
	}
	ag.TurnWords, ag.Sent = nil, nil
	ag.TaskTaken = nil
	words = slices.DeleteFunc(words, func(it OutboxItem) bool { return it.Ship || it.ownLine() })
	if a.s.typedAgent(*ag) {
		words = nil
	}
	for i := range words {
		it := &words[i]
		it.ID, it.Created, it.Now, it.Delivering, it.Offered = a.s.newID("ob"), a.now, false, false, OfferedRefused
		it.Partway = it.Partway || ag.TurnRanTool
		a.setThreadStates(it.WorktreeID, it.ThreadIDs, ThreadOutbox, ag.ID)
	}
	ag.Outbox = append(words, ag.Outbox...)
	for i := range ag.Outbox {
		ag.Outbox[i].untyped()
	}
	if len(ag.Outbox) > 0 {
		a.emit(OutboxChanged{ag.ID})
	}
	a.emit(PaneChanged{ag.PaneID})
}

const NotSureNoticeKind = "not-sure"

func (a *applier) dropNotSure(ag *Agent) {
	before := len(a.s.Notices)
	a.s.Notices = slices.DeleteFunc(a.s.Notices, func(n Notice) bool {
		return n.Kind == NotSureNoticeKind && slices.ContainsFunc(n.Actions, func(act NoticeAction) bool { return act.Cmd == FocusAgent{ID: ag.ID} })
	})
	if len(a.s.Notices) != before {
		a.emit(NoticesChanged{})
	}
}

func (a *applier) settleKept() {
	for i := range a.s.Agents {
		ag := &a.s.Agents[i]
		if ag.Refused == nil || len(ag.Outbox) == 0 || a.s.typedAgent(*ag) {
			continue
		}
		if slices.ContainsFunc(ag.Outbox, func(it OutboxItem) bool { return it.Resume }) {
			ag.Outbox = slices.DeleteFunc(slices.Clone(ag.Outbox), func(it OutboxItem) bool { return it.Resume })
			ag.Resuming = false
		}
		for i := range ag.Outbox {
			it := &ag.Outbox[i]
			if it.Offered != "" || it.Ship || it.Note {
				continue
			}
			it.Offered = OfferedRefused
			a.emit(PaneChanged{ag.PaneID})
		}
	}
}

func (a *applier) refusedEnds(ag *Agent) {
	if ag.Refused == nil {
		return
	}
	ag.Refused = nil
	a.emit(PaneChanged{ag.PaneID})
	if len(ag.Outbox) > 0 {
		a.emit(OutboxChanged{ag.ID})
	}
}

func (a *applier) eachRefused(look func(r TurnRefused) (over, out bool)) {
	for i := range a.s.Agents {
		ag := &a.s.Agents[i]
		if ag.Refused == nil {
			continue
		}
		switch over, out := look(*ag.Refused); {
		case over:
			a.refusedEnds(ag)
		case out && !ag.Refused.Out:
			a.refusedOut(ag)
		}
	}
	closed := func(at **TurnRefused) {
		if *at == nil {
			return
		}
		switch over, out := look(**at); {
		case over:
			*at = nil
		case out && !(*at).Out:
			r := **at
			r.Out = true
			*at = &r
		}
	}
	for i := range a.s.Recent {
		r := &a.s.Recent[i]
		for j := range r.Agents {
			closed(&r.Agents[j].Refused)
		}
	}
}

func (a *applier) refusedRead(c ReportSignIn) {
	a.eachRefused(func(r TurnRefused) (over, out bool) {
		if r.Account != c.AccountID || r.Place != c.Place {
			return false, false
		}
		if !c.Reading.SignedIn {
			return false, true
		}
		return r.Out || c.Cause == SignInFromSheet || c.Cause == SignInFromTab || !r.Read.sameAs(c.Reading), false
	})
}

func (a *applier) refusedKeyChanged(account ID) {
	if acc, ok := a.s.Account(account); ok && acc.SignsInItself() {
		return
	}
	a.eachRefused(func(r TurnRefused) (over, out bool) { return r.Account == account, false })
}

func (v RefusedView) name(ag *Agent) string {
	if v.Known {
		return v.Account.SignInName()
	}
	return AgentKindOfName(ag.Name).Display()
}

func (s *State) ResumeOff(ag *Agent) string {
	if s.resumeOnlyStarts(ag) {
		return ""
	}
	return s.RefusedWhy(ag)
}

func (s *State) resumeOnlyStarts(ag *Agent) bool {
	_, gone := s.AgentGone(ag)
	return ag.Refused != nil && (gone || ag.Asleep)
}

func (s *State) ResumeSays(ag *Agent, to string) string {
	if s.resumeOnlyStarts(ag) {
		return "starts " + AgentKindOfName(ag.Name).Name() + " again and sends nothing"
	}
	return fmt.Sprintf("sends %q", s.Settings.ResumePromptText()) + to
}

func (s *State) ResumeAllSays(ags []*Agent) string {
	starts := 0
	for _, ag := range ags {
		if s.resumeOnlyStarts(ag) {
			starts++
		}
	}
	sends := fmt.Sprintf("sends %q to each session.", s.Settings.ResumePromptText())
	switch {
	case starts == 0:
		return sends
	case starts == len(ags):
		return "starts each again and sends nothing."
	}
	return sends + " Refused agents are only started."
}
