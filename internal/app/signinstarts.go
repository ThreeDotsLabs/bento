package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
)

type signInStarts struct {
	waits       map[core.ID]*signInWait
	homes       map[core.ID]composedHome
	pass        map[core.ID]bool
	looked      map[core.ID]int
	ownOut      map[core.ID]bool
	refused     map[core.ID]string
	sandboxes   sandboxSignIns
	runs        map[core.ID]*planRun
	asked       map[signInKey]time.Time
	remEnvsRead map[core.ID]bool
	looks       map[signInKey]*waitedLook
}

type waitedLook struct {
	at      time.Time
	looking bool
}

const (
	signInWaitLook     = 5 * time.Second
	signInWaitLookFar  = 30 * time.Second
	signInWaitLookLate = time.Minute
	signInWaitLateFrom = 15 * time.Minute
)

type signInKey struct {
	account core.ID
	place   core.SignInPlace
}

type signInWait struct {
	w                    core.StartSignIn
	name                 string
	goOn                 func()
	drop                 func()
	shown                bool
	since                time.Time
	reading, wasIn, said bool
}

const (
	signInReadSaid = time.Second
	signInReadHeld = 5 * time.Second
)

func (w *signInWait) readUntil() time.Time {
	if w.wasIn {
		return w.since.Add(signInReadHeld)
	}
	return w.since.Add(core.SilentAfter)
}

func (w *signInWait) lookEvery(now time.Time) time.Duration {
	switch {
	case now.Sub(w.since) >= signInWaitLateFrom:
		return signInWaitLookLate
	case w.w.Place == core.SignInThisMac:
		return signInWaitLook
	}
	return signInWaitLookFar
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

func (a *App) startSignIn(paneID core.ID, acc core.Account, kind core.AgentKind) (core.StartSignIn, bool) {
	if acc.Agent.Name() == kind.Name() && startsOnOwnSignIn(acc) {
		if !a.paneRunsIn(paneID).RunsOnThisMacsCodexSignIn() {
			return core.StartSignIn{}, false
		}
		return core.StartSignIn{Account: acc.ID, Place: core.SignInThisMac}, true
	}
	if a.ClaudeSignIns == nil {
		return core.StartSignIn{}, false
	}
	return a.passiveSignIn(paneID, acc, kind)
}

func (a *App) awaitSignIn(now time.Time, paneID core.ID, acc core.Account, kind core.AgentKind, goOn, drop func()) bool {
	w, ok := a.startSignIn(paneID, acc, kind)
	gen, looked := a.signIns.looked[paneID]
	passed := a.signIns.pass[paneID] || looked && gen == a.stopGen[paneID] && a.sessions.get(paneID) == nil
	delete(a.signIns.refused, paneID)
	delete(a.signIns.pass, paneID)
	if !ok || passed {
		a.signInStepDone(now, paneID)
		return true
	}
	wait := &signInWait{w: w, name: acc.Name, goOn: goOn, drop: drop, since: now, reading: true, wasIn: a.State.SignedIn(w.Account, w.Place)}
	reads := a.readsForStart(w)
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
	switch {
	case reads:
	case !acc.SignsInItself():
		a.lookAtOwnSignIn(acc, nil)
	default:
		a.readSignInAs(acc, w.Place, signInReason{runner: a.sandboxClaudeFor(paneID)}, func(err error) { a.startsRead(w, err) })
	}
	return false
}

func (a *App) readsForStart(w core.StartSignIn) bool {
	for _, wait := range a.signIns.waits {
		if wait.w == w && wait.reading {
			return true
		}
	}
	return false
}

func (a *App) startsRead(w core.StartSignIn, err error) {
	now := a.now()
	for _, pane := range slices.Sorted(maps.Keys(a.signIns.waits)) {
		wait := a.signIns.waits[pane]
		if wait == nil || wait.w != w || !wait.reading {
			continue
		}
		wait.reading = false
		switch {
		case err != nil:
			a.goOnSignedIn(now, pane)
		case a.State.SignedIn(w.Account, w.Place):
			a.goOnSignedIn(now, pane)
		default:
			a.showSignInWait(now, pane, wait)
		}
	}
}

func (a *App) signInUsed(paneID core.ID) { delete(a.signIns.looked, paneID) }

func (a *App) saySignInRead(now time.Time, paneID core.ID, wait *signInWait) {
	wait.said = true
	st, ok := a.startOf(paneID)
	if !ok {
		return
	}
	if !st.Active() {
		st = core.AgentStart{Began: wait.since}
	}
	a.setStart(now, paneID, st.ReadSignIn(a.State.SignInReadWords(wait.w.Place), wait.since))
}

func (a *App) signInReadDone(now time.Time, paneID core.ID, wait *signInWait) {
	if !wait.said {
		return
	}
	if st, ok := a.startOf(paneID); ok && st.Active() {
		a.setStart(now, paneID, st.SignInWasRead(a.State.SignInReadWords(wait.w.Place), now))
	}
}

func (a *App) showSignInWait(now time.Time, paneID core.ID, wait *signInWait) {
	if wait.shown {
		return
	}
	wait.shown = true
	a.signInReadDone(now, paneID, wait)
	a.rowWaitsForSignIn(paneID, a.State.NotSignedInWords(wait.w))
	st, ok := a.startOf(paneID)
	if !ok {
		return
	}
	if !st.Active() {
		st = core.AgentStart{Began: now}
	}
	a.setStart(now, paneID, st.WaitForSignIn(wait.w, now))
}

func (a *App) rowWaitsForSignIn(paneID core.ID, words string) {
	waits := "sign in: " + words
	if s := a.sbx.tasks[paneID]; s != nil {
		if held := s.pending.held; held != nil {
			s.pending.held, s.pending.done = nil, func(error) {}
			held(paneID, waits)
		}
		return
	}
	if sp, _, _, ok := a.State.Pane(paneID); ok {
		a.pendingHeld(sp, paneID, waits)
	}
}

func (a *App) startSignedOut(paneID core.ID) string {
	w, waits := a.State.SignInWaitOf(paneID)
	if !waits {
		kind := a.paneAgentKind(paneID)
		acc, ok := a.startsOn(paneID, kind, true)
		if !ok {
			return ""
		}
		if w, ok = a.startSignIn(paneID, acc, kind); !ok || !a.signIns.ownOut[w.Account] && !a.State.SignInKnownOut(w.Account, w.Place) {
			return ""
		}
	}
	return a.State.NotSignedInWords(w) + ": it starts once the user signs in"
}

func (a *App) readOwnSignIns(ctx context.Context) {
	var own []core.Account
	if err := a.onLoop(ctx, func() {
		for _, kind := range core.BuiltInAgents {
			if acc, ok := a.State.Account(core.TerminalAccountID(kind)); ok && startsOnOwnSignIn(acc) {
				own = append(own, acc)
			}
		}
	}); err != nil {
		return
	}
	for _, acc := range own {
		err := a.signInWorks(acc)
		_ = a.onLoop(ctx, func() { a.keepOwnSignIn(acc.ID, err) })
	}
}

func (a *App) signInWaits(yield func(core.ID, *signInWait) bool) {
	for pane, wait := range a.signIns.waits {
		if !yield(pane, wait) {
			return
		}
	}
	for i := range a.State.Agents {
		ag := &a.State.Agents[i]
		if ag.Refused == nil {
			continue
		}
		v, ok := a.State.RefusedTurn(ag)
		if !ok || !v.Known || !v.Account.SignsInItself() && !readsOwnSignIn(v.Account) {
			continue
		}
		w := core.StartSignIn{Account: v.Account.ID, Place: v.Place}
		if !v.Account.SignsInItself() {
			w.Place = core.SignInThisMac
		}
		if !yield(ag.PaneID, &signInWait{w: w, shown: true, since: ag.Refused.At}) {
			return
		}
	}
}

func readsOwnSignIn(acc core.Account) bool {
	return acc.BrowserSignIn() && acc.Way == core.WayTerminal
}

func startsOnOwnSignIn(acc core.Account) bool {
	return readsOwnSignIn(acc) && !acc.SignsInItself()
}

func (a *App) refusedOn(ev agent.Event) *core.RefusedOn {
	if !ev.StopRefused {
		return nil
	}
	r := &core.RefusedOn{}
	r.Place, _ = a.State.SignInPlaceOfPane(ev.PaneID)
	if _, own := a.State.OwnSignIn(ev.PaneID); own {
		return r
	}
	if acc, ok := a.State.PaneAccount(ev.PaneID); ok {
		r.Account, r.Unread = acc.ID, a.SignInUnread(acc.ID)
	}
	a.post(func() {
		if acc, ok := a.State.Account(r.Account); ok && readsOwnSignIn(acc) {
			a.lookAtOwnSignIn(acc, nil)
			return
		}
		a.readPaneSignIn(ev.PaneID, core.SignInAfterRefusal, false)
	})
	return r
}

func (a *App) tickSignInWaits(now time.Time) {
	a.endAccountlessWaits(now)
	var due map[signInKey]core.ID
	for pane, wait := range a.signInWaits {
		if at, ok := a.signInWaitDue(wait); !ok || now.Before(at) {
			continue
		}
		if !wait.shown {
			if now.Before(wait.readUntil()) {
				a.saySignInRead(now, pane, wait)
				continue
			}
			a.goOnSignedIn(now, pane)
			continue
		}
		k := signInKey{account: wait.w.Account, place: wait.w.Place}
		if was, two := due[k]; !two || pane < was {
			if due == nil {
				due = map[signInKey]core.ID{}
			}
			due[k] = pane
		}
	}
	for k, pane := range due {
		a.lookForWaitedSignIn(now, k, pane)
	}
}

func (a *App) endAccountlessWaits(now time.Time) {
	var gone []core.ID
	for pane, wait := range a.signIns.waits {
		if _, ok := a.State.Account(wait.w.Account); !ok {
			gone = append(gone, pane)
		}
	}
	slices.Sort(gone)
	for _, pane := range gone {
		why := "The account it was to start on, " + a.signIns.waits[pane].name + ", was removed."
		a.endSignInWait(pane)
		if next, ok := a.State.PaneAccount(pane); ok {
			why += " Try Again starts it on " + next.Name + "."
		}
		a.setStart(now, pane, core.AgentStart{})
		a.apply(now, core.SetPaneStart{PaneID: pane, Error: why, Cause: core.LauncherSignIn, At: now})
	}
}

func (a *App) signInWaitDue(wait *signInWait) (time.Time, bool) {
	if !wait.shown {
		if !wait.said {
			return wait.since.Add(signInReadSaid), true
		}
		return wait.readUntil(), true
	}
	at := wait.since
	if l := a.signIns.looks[signInKey{account: wait.w.Account, place: wait.w.Place}]; l != nil {
		if l.looking {
			return time.Time{}, false
		}
		if l.at.After(at) {
			at = l.at
		}
	}
	return at.Add(wait.lookEvery(at)), true
}

func (a *App) lookForWaitedSignIn(now time.Time, k signInKey, pane core.ID) {
	if a.signIns.looks == nil {
		a.signIns.looks = map[signInKey]*waitedLook{}
	}
	l := &waitedLook{at: now}
	a.signIns.looks[k] = l
	acc, ok := a.State.Account(k.account)
	if !ok {
		return
	}
	l.looking = true
	if !acc.SignsInItself() {
		a.lookAtOwnSignIn(acc, func() {
			l.at, l.looking = a.now(), false
			if !a.waitedFor(k) {
				delete(a.signIns.looks, k)
			}
		})
		return
	}
	a.readSignInAs(acc, k.place, signInReason{runner: a.sandboxClaudeFor(pane)}, func(error) {
		l.at, l.looking = a.now(), false
		if !a.waitedFor(k) {
			delete(a.signIns.looks, k)
		}
	})
}

func (a *App) lookAtOwnSignIn(acc core.Account, done func()) {
	a.background(func() {
		err := a.signInWorks(acc)
		a.post(func() {
			if done != nil {
				done()
			}
			a.keepOwnSignIn(acc.ID, err)
		})
	})
}

func (a *App) keepOwnSignIn(account core.ID, err error) {
	unread := signInUnread{}
	out := err != nil && !errors.As(err, &unread) && isSignInMissing(err)
	if err == nil || out {
		a.apply(a.now(), core.OwnSignInLooked{AccountID: account, In: err == nil})
	}
	if a.signIns.ownOut == nil {
		a.signIns.ownOut = map[core.ID]bool{}
	}
	a.signIns.ownOut[account] = out
	if acc, ok := a.State.Account(account); ok && startsOnOwnSignIn(acc) {
		a.ownSignInRead(account, out)
	}
}

func (a *App) ownSignInRead(account core.ID, out bool) {
	now := a.now()
	for _, pane := range slices.Sorted(maps.Keys(a.signIns.waits)) {
		wait := a.signIns.waits[pane]
		if wait == nil || wait.w != (core.StartSignIn{Account: account, Place: core.SignInThisMac}) {
			continue
		}
		wait.reading = false
		if out {
			a.showSignInWait(now, pane, wait)
		} else {
			a.goOnSignedIn(now, pane)
		}
	}
}

func (a *App) waitedFor(k signInKey) bool {
	for _, wait := range a.signInWaits {
		if wait.w.Account == k.account && wait.w.Place == k.place {
			return true
		}
	}
	return false
}

func (a *App) lookForWaitedSignIns(now time.Time) {
	for pane, wait := range a.signInWaits {
		k := signInKey{account: wait.w.Account, place: wait.w.Place}
		if l := a.signIns.looks[k]; wait.shown && (l == nil || !l.looking) {
			a.lookForWaitedSignIn(now, k, pane)
		}
	}
}

func (a *App) signInWaitWake() (next time.Time, ok bool) {
	for _, wait := range a.signInWaits {
		if at, due := a.signInWaitDue(wait); due && (!ok || at.Before(next)) {
			next, ok = at, true
		}
	}
	return next, ok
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
	a.signInReadDone(now, paneID, wait)
	a.signInStepDone(now, paneID)
	if a.signIns.looked == nil {
		a.signIns.looked = map[core.ID]int{}
	}
	a.signIns.looked[paneID] = a.stopGen[paneID]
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
	delete(a.signIns.looked, paneID)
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
