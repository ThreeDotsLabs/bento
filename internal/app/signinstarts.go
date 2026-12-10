package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type signInStarts struct {
	waits       map[core.ID]*signInWait
	homes       map[core.ID]composedHome
	pass        map[core.ID]bool
	refused     map[core.ID]string
	sandboxes   sandboxSignIns
	runs        map[core.ID]*planRun
	asked       map[signInKey]time.Time
	remEnvsRead map[core.ID]bool
}

type signInKey struct {
	account core.ID
	place   core.SignInPlace
}

type signInWait struct {
	w     core.StartSignIn
	goOn  func()
	drop  func()
	shown bool
}

type composedHome struct {
	dir string
	err error
}

func (a *App) passiveSignIn(paneID core.ID, acc core.Account, kind core.AgentKind) (core.StartSignIn, bool) {
	if !bindsPassively(acc, kind, a.paneRunsIn(paneID)) {
		return core.StartSignIn{}, false
	}
	place, ok := a.State.SignInPlaceOfPane(paneID)
	if !ok {
		return core.StartSignIn{}, false
	}
	return core.StartSignIn{Account: acc.ID, Place: place}, true
}

func (a *App) awaitSignIn(now time.Time, paneID core.ID, acc core.Account, kind core.AgentKind, goOn, drop func()) bool {
	w, ok := a.passiveSignIn(paneID, acc, kind)
	passed := a.signIns.pass[paneID]
	delete(a.signIns.refused, paneID)
	delete(a.signIns.pass, paneID)
	if !ok || passed || a.ClaudeSignIns == nil || a.State.SignedIn(w.Account, w.Place) {
		a.signInStepDone(now, paneID)
		return true
	}
	wait := &signInWait{w: w, goOn: goOn, drop: drop}
	if a.signIns.waits == nil {
		a.signIns.waits = map[core.ID]*signInWait{}
	}
	if old := a.signIns.waits[paneID]; old != nil && old.drop != nil {
		old.drop()
	}
	a.signIns.waits[paneID] = wait
	if a.State.SignInKnownOut(w.Account, w.Place) {
		a.showSignInWait(now, paneID, wait)
	}
	a.readSignInAs(acc, w.Place, signInReason{runner: a.sandboxClaudeFor(paneID)}, func(err error) {
		if a.signIns.waits[paneID] != wait {
			return
		}
		switch {
		case err != nil:
			a.goOnSignedIn(a.now(), paneID)
		case a.State.SignedIn(w.Account, w.Place):
			a.goOnSignedIn(a.now(), paneID)
		default:
			a.showSignInWait(a.now(), paneID, wait)
		}
	})
	return false
}

func (a *App) showSignInWait(now time.Time, paneID core.ID, wait *signInWait) {
	if wait.shown {
		return
	}
	wait.shown = true
	st, ok := a.startOf(paneID)
	if !ok {
		return
	}
	if !st.Active() {
		st = core.AgentStart{Began: now}
	}
	a.setStart(now, paneID, st.WaitForSignIn(wait.w, now))
}

func (a *App) signInStepDone(now time.Time, paneID core.ID) {
	st, ok := a.startOf(paneID)
	if !ok || !st.Active() || (!st.ListsSignIn() && !st.WaitsForSignIn()) {
		return
	}
	a.setStart(now, paneID, st.SignInCame(now))
}

func (a *App) goOnSignedIn(now time.Time, paneID core.ID) {
	wait := a.signIns.waits[paneID]
	if wait == nil {
		return
	}
	delete(a.signIns.waits, paneID)
	a.forgetSandboxClaude(paneID)
	a.signInStepDone(now, paneID)
	if a.signIns.pass == nil {
		a.signIns.pass = map[core.ID]bool{}
	}
	a.signIns.pass[paneID] = true
	if why := a.State.SignInStartRefused(paneID, now); why != "" {
		if a.signIns.refused == nil {
			a.signIns.refused = map[core.ID]string{}
		}
		a.signIns.refused[paneID] = why
	}
	wait.goOn()
	delete(a.signIns.pass, paneID)
}

func (a *App) signedInNow(now time.Time, ev core.SignInChanged) {
	if !a.State.SignedIn(ev.AccountID, ev.Place) {
		return
	}
	for _, id := range a.State.PanesWaitingForSignIn(ev.AccountID, ev.Place) {
		a.goOnSignedIn(now, id)
	}
	for id, wait := range a.signIns.waits {
		if wait.w.Account == ev.AccountID && wait.w.Place == ev.Place {
			a.goOnSignedIn(now, id)
		}
	}
}

func (a *App) endSignInWait(paneID core.ID) {
	wait := a.signIns.waits[paneID]
	delete(a.signIns.waits, paneID)
	a.forgetSandboxClaude(paneID)
	delete(a.signIns.homes, paneID)
	delete(a.signIns.pass, paneID)
	if wait != nil && wait.drop != nil {
		wait.drop()
	}
}

func (a *App) endGoneSignInWaits() {
	for id := range a.signIns.waits {
		if _, _, _, ok := a.State.Pane(id); !ok {
			a.endSignInWait(id)
		}
	}
}

func (a *App) planHome(paneID core.ID, acc core.Account, kind core.AgentKind, goOn func()) (string, bool, error) {
	w, ok := a.passiveSignIn(paneID, acc, kind)
	if !ok || w.Place != core.SignInThisMac || acc.ID == core.TerminalAccountID(core.AgentClaude) || a.Accounts.ClaudeHomes == "" {
		return "", true, nil
	}
	if h, made := a.signIns.homes[paneID]; made {
		delete(a.signIns.homes, paneID)
		return h.dir, true, h.err
	}
	a.background(func() {
		dir, err := a.claudeHomeOf(acc.SignInFolder(core.SignInThisMac))
		a.post(func() {
			if a.signIns.homes == nil {
				a.signIns.homes = map[core.ID]composedHome{}
			}
			if err != nil {
				err = errors.New(acc.Name + "'s Claude config folder on this Mac couldn't be made: " + err.Error())
			}
			a.signIns.homes[paneID] = composedHome{dir: dir, err: err}
			goOn()
		})
	})
	return "", false, nil
}

func (a *App) readPlanSignIns() {
	if a.ClaudeSignIns == nil {
		return
	}
	for _, acc := range a.State.Settings.Accounts {
		if !acc.SignsInItself() {
			continue
		}
		a.readSignIn(acc, core.SignInThisMac, nil)
	}
}

func (a *App) listSignInStep(now time.Time, paneID core.ID, acc core.Account, kind core.AgentKind) {
	w, ok := a.passiveSignIn(paneID, acc, kind)
	if !ok || a.ClaudeSignIns == nil || w.Place != core.SignInSandboxes || a.State.SignedIn(w.Account, w.Place) {
		return
	}
	st, ok := a.startOf(paneID)
	if !ok || !st.Active() || st.ListsSignIn() {
		return
	}
	at := len(st.Steps)
	for i, step := range st.Steps {
		if step.State == core.StepTodo && (step.Name == core.StepContainerStarting || step.Name == core.StepClaudeStarting) {
			at = i
			break
		}
	}
	st.Steps = slices.Insert(slices.Clone(st.Steps), at, a.State.SignInStep(w))
	a.setStart(now, paneID, st)
}

func (a *App) planSessions(acc core.Account) (string, error) {
	if a.Accounts.ClaudeSessions == "" {
		return "", nil
	}
	dir, err := a.claudeSessionsOf(acc.SignInFolder(core.SignInSandboxes))
	if err != nil {
		return "", fmt.Errorf("%s: %w", acc.Name, err)
	}
	return dir, nil
}

func seedSignIn(keys string, r core.SignInReading, read bool) string {
	if !read {
		return keys
	}
	b, err := withSignIn([]byte(keys), r)
	if err != nil {
		return keys
	}
	return string(b)
}

func (a *App) reseedBoot(s *sandboxStart, bootTok string) {
	r, ok := a.State.SignInAt(s.account.ID, core.SignInSandboxes)
	if !ok || a.hooks == nil || bootTok == "" {
		return
	}
	b := s.boot
	b.Home.ClaudeJSON = seedSignIn(b.Home.ClaudeJSON, r, true)
	payload, _ := json.Marshal(b)
	a.hooks.ReplaceBoot(bootTok, payload)
}

func (a *App) signInRefused(paneID core.ID) string {
	why := a.signIns.refused[paneID]
	delete(a.signIns.refused, paneID)
	return why
}
