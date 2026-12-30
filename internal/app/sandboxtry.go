package app

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/launchnote"
)

const tryStepLimit = 2 * time.Minute

type tryTrack struct {
	heard  bool
	drewAt time.Time
	waited bool
}

type tryAsk struct {
	from    core.TryFrom
	card    core.ID
	was     *core.Sandbox
	set     *core.Sandbox
	project bool
}

func (a *App) trying(pane core.ID) bool {
	_, ok := a.State.SandboxTryOfPane(pane)
	return ok
}

func (a *App) trySandbox(now time.Time, space core.ID, ask tryAsk) error {
	sp, ok := a.State.Space(space)
	if !ok {
		return errors.New("the space is gone")
	}
	wt, why := a.State.SandboxTryPlace(space, now)
	if why != "" {
		return errors.New(why)
	}
	command := ""
	if cfg, err := a.agentConfig(sp); err == nil {
		command = cfg.Command
	}
	_, _, kind := a.containedAgent(sp.Sandbox, command)
	return a.Dispatch(now, core.TrySandbox{SpaceID: sp.ID, WorktreeID: wt.ID, From: ask.from, CardID: ask.card, Was: ask.was, Set: ask.set, Project: ask.project, Agent: kind.Name()})
}

func (a *App) sandboxTryRequested(now time.Time, space core.ID) {
	if err := a.trySandbox(now, space, a.tryAgainAsk(space, core.TryByHand)); err != nil {
		a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Couldn't try the sandbox", Body: sentenceCase(said.Of(err))}})
	}
}

func (a *App) tryAgainAsk(space core.ID, by core.TryFrom) tryAsk {
	if t, ok := a.State.SandboxTryOf(space); ok {
		return tryAsk{from: t.From, card: t.CardID, was: t.Was, set: &t.Set, project: t.Project}
	}
	return tryAsk{from: by}
}

func (a *App) startTry(now time.Time, pane core.ID) {
	if a.tries == nil {
		a.tries = map[core.ID]*tryTrack{}
	}
	a.tries[pane] = &tryTrack{}
	a.helperRun.startInBento(pane)
	a.startAgent(now, pane, false)
}

func (a *App) tryHeard(ev agent.Event) {
	track := a.tries[ev.PaneID]
	try, ok := a.State.SandboxTryOfPane(ev.PaneID)
	if track == nil || !ok {
		return
	}
	switch {
	case ev.Hook == agent.HookSessionStart, ev.Hook == agent.HookTitle && ev.Up:
		track.heard = true
	case ev.Hook != agent.HookTitle && !drivenByBento(try.Agent):
		track.heard = true
	}
}

func drivenByBento(name string) bool {
	f, _ := core.FactsOf(core.AgentKind(name))
	return f.SessionControls
}

func (a *App) tickTries(now time.Time) {
	for _, t := range slices.Clone(a.State.Tries) {
		if t.Going() {
			a.tickTry(now, t)
		}
	}
}

func (a *App) tickTry(now time.Time, t core.SandboxTry) {
	pane := t.PaneID()
	sp, _, p, ok := a.State.Pane(pane)
	track := a.tries[pane]
	if !ok || track == nil {
		a.apply(now, core.DropSandboxTry{SpaceID: t.SpaceID})
		return
	}
	switch {
	case p.StartError != "":
		a.endTry(now, pane, core.TryFailed, p.StartError)
	case p.Sandbox.Phase == core.PhaseBlocked:
		a.endTry(now, pane, core.TryFailed, p.Sandbox.Problem)
	case p.HeldCommand != "":
		a.endTry(now, pane, core.TryFailed, sp.Name+"'s files name a command for its agent that you haven't allowed yet: "+p.HeldCommand+"\nOpen an agent tab in "+sp.Name+" to answer.")
	case t.Waits():
		if !track.waited {
			track.waited = true
			a.countTry(t.Sandbox.Type, func(u *reportpb.SandboxesTried) *reportpb.SandboxesTriedIn { return u.Waits })
		}
	case p.Starting.Active():
		if at, ok := tryLimitOf(p.Starting); ok && !now.Before(at) {
			step, _ := p.Starting.Now()
			a.endTry(now, pane, core.TryFailed, tryTooLong(t.Agent, step.Name)+a.tryNext(t))
		}
	default:
		a.tickTryDrawn(now, t, track)
	}
}

func (a *App) tickTryDrawn(now time.Time, t core.SandboxTry, track *tryTrack) {
	pane := t.PaneID()
	s := a.sessions.get(pane)
	if s == nil || s.exited {
		return
	}
	if track.drewAt.IsZero() {
		track.drewAt = now
	}
	if track.heard || !core.AgentKind(t.Agent).BuiltIn() || startQuestionOn(s) {
		a.endTry(now, pane, core.TryWorks, "")
		return
	}
	if !now.Before(track.drewAt.Add(tryStepLimit)) {
		a.endTry(now, pane, core.TryFailed, t.Agent+" opened, but after "+limitWords(tryStepLimit)+" it still hadn't finished starting."+a.tryNext(t))
	}
}

func startQuestionOn(s *session) bool {
	term := s.terminal()
	if term == nil {
		return false
	}
	text, above := term.ReadText()
	screen, _, _ := splitScreen(text, above, 0)
	return agent.StartQuestion(screen) != ""
}

func tryLimitOf(st core.AgentStart) (time.Time, bool) {
	step, ok := st.Now()
	if !ok || step.SignIn {
		return time.Time{}, false
	}
	return step.Began.Add(tryStepLimit), true
}

func tryTooLong(name, step string) string {
	limit := limitWords(tryStepLimit)
	switch step {
	case core.StepContainerStarting:
		return "The sandbox didn't start in " + limit + "."
	case core.StepFirstScreen, core.StepOpening:
		return name + " started, but its screen was still empty after " + limit + "."
	}
	return name + " didn't start in " + limit + "."
}

func (a *App) tryNext(t core.SandboxTry) string {
	sp, ok := a.State.Space(t.SpaceID)
	if !ok {
		return ""
	}
	return " Try again, or open an agent tab in " + sp.Name + " to see where it stops."
}

func limitWords(d time.Duration) string {
	return plural(int(d/time.Minute), "minute", "minutes")
}

func (a *App) triesWake() (time.Time, bool) {
	var at time.Time
	for i := range a.State.Tries {
		t := &a.State.Tries[i]
		if !t.Going() || t.Waits() {
			continue
		}
		due, ok := tryLimitOf(t.Pane().Starting)
		if track := a.tries[t.PaneID()]; !ok && track != nil && !track.drewAt.IsZero() {
			due, ok = track.drewAt.Add(tryStepLimit), true
		}
		if ok && (at.IsZero() || due.Before(at)) {
			at = due
		}
	}
	return at, !at.IsZero()
}

func (a *App) endTriesIn(now time.Time, engine string, panes []core.ID) []core.ID {
	var rest []core.ID
	for _, id := range panes {
		t, ok := a.State.SandboxTryOfPane(id)
		if !ok {
			rest = append(rest, id)
			continue
		}
		ps := t.Pane().Sandbox
		ps.EngineDown = engine
		a.apply(now, core.SetPaneSandbox{PaneID: id, Sandbox: ps})
		a.endTry(now, id, core.TryFailed, engine+" stopped while "+t.Agent+" was starting.")
	}
	return rest
}

func (a *App) tryProgramEnded(now time.Time, pane core.ID, s *session, code int) {
	t, ok := a.State.SandboxTryOfPane(pane)
	if !ok {
		return
	}
	if n, failed := launchnote.Failed(s.launcherNotes()); failed {
		a.launcherFailed(now, pane, s, n, a.startBy(pane), false, false)
		return
	}
	why := t.Agent + " exited with code " + strconv.Itoa(code) + " before it was up."
	switch {
	case exitedMissing(code, s):
		why = a.notInstalledWords(pane, core.AgentKind(t.Agent))
	default:
		if line := said.Why(s.screen()); line != "" {
			why += "\n" + line
		}
	}
	a.endTry(now, pane, core.TryFailed, why)
}

func (a *App) endTry(now time.Time, pane core.ID, end core.TryEnd, problem string) {
	signIn := core.TrySignInNone
	if end == core.TryWorks {
		signIn = a.trySignIn(pane)
	}
	track := a.tries[pane]
	drew := track != nil && !track.drewAt.IsZero()
	a.apply(now, core.EndSandboxTry{PaneID: pane, End: end, SignIn: signIn, Problem: problem, Drew: drew})
}

func (a *App) trySignIn(pane core.ID) core.TrySignIn {
	t, _ := a.State.SandboxTryOfPane(pane)
	kind := core.AgentKind(t.Agent)
	acc, ok := a.startsOn(pane, kind, false)
	if !ok {
		return core.TrySignInNone
	}
	w, own := a.passiveSignIn(pane, acc, kind)
	switch {
	case !own:
		return core.TrySignInNone
	case a.State.SignedIn(w.Account, w.Place):
		return core.TrySignInThere
	}
	return core.TrySignInUnread
}

func (a *App) sandboxTryEnded(now time.Time, ev core.SandboxTryEnded) {
	delete(a.tries, ev.PaneID)
	a.cancelStart(now, ev.PaneID)
	delete(a.starts, ev.PaneID)
	delete(a.startEnds, ev.PaneID)
	a.endForwards(ev.PaneID)
	a.closeOrphans()
	t, ok := a.State.SandboxTryOf(ev.SpaceID)
	if !ok {
		return
	}
	switch ev.End {
	case core.TryWorks:
		a.countTry(t.Sandbox.Type, func(u *reportpb.SandboxesTried) *reportpb.SandboxesTriedIn { return u.Works })
	case core.TryFailed:
		a.countTry(t.Sandbox.Type, func(u *reportpb.SandboxesTried) *reportpb.SandboxesTriedIn { return u.Failed })
	}
}

func (a *App) countTry(kind core.SandboxType, end func(*reportpb.SandboxesTried) *reportpb.SandboxesTriedIn) {
	a.count(func(u *reportpb.Usage) {
		in := end(u.Sandboxes.Tried)
		switch kind {
		case core.SandboxMac:
			in.MacSandbox++
		case core.SandboxDocker:
			in.Docker++
		case core.SandboxVM:
			in.Vm++
		}
	})
}

func (a *App) endRemoteTries(limit time.Duration) {
	for i := range a.State.Tries {
		if t := &a.State.Tries[i]; t.Going() {
			ended := make(chan struct{})
			wait := a.closeRemEnvPaneTerm(t.PaneID())
			a.background(func() { wait(); close(ended) })
			select {
			case <-ended:
			case <-time.After(limit):
			}
		}
	}
}

func (a *App) spaceSandboxChanged(now time.Time, ev core.SpaceSandboxChanged) {
	set, _ := a.State.Space(ev.SpaceID)
	a.saveSpaceSandbox(now, ev)
	if got, ok := a.State.Space(ev.SpaceID); ok && ev.Back && ev.Project && sandbox.Key(got.Sandbox) != sandbox.Key(set.Sandbox) {
		a.apply(now, core.SetSpaceSandbox{SpaceID: ev.SpaceID, Sandbox: set.Sandbox})
		return
	}
	a.restartStopped(now, ev.SpaceID)
	a.dropStaleTry(now, ev.SpaceID)
	if !ev.FromFile && !ev.Back {
		a.tryAfterHand(now, ev.SpaceID, ev.Was, ev.Project)
	}
}

func (a *App) dropStaleTry(now time.Time, space core.ID) {
	t, tried := a.State.SandboxTryOf(space)
	sp, ok := a.State.Space(space)
	if tried && ok && t.Sandbox.Type != sp.Sandbox.Type {
		a.apply(now, core.DropSandboxTry{SpaceID: space})
	}
}

func (a *App) changedByHand() bool { return a.changeByNow().by == core.SetByHand }

func (a *App) tryAfterHand(now time.Time, space core.ID, was core.Sandbox, project bool) {
	sp, ok := a.State.Space(space)
	if ok && space != a.beingAdded && a.changedByHand() && sp.Sandbox.On() && sp.Sandbox.Type != was.Type {
		a.startTryOf(now, space, tryAsk{from: core.TryByHand, was: &was, project: project})
	}
}

func (a *App) startTryOf(now time.Time, space core.ID, ask tryAsk) {
	_ = a.trySandbox(now, space, ask)
}

func (a *App) noteCardSandboxes(card core.ID) {
	if _, ok := a.cardSandboxes[card]; ok {
		return
	}
	if a.cardSandboxes == nil {
		a.cardSandboxes = map[core.ID]map[core.ID]core.Sandbox{}
	}
	was := make(map[core.ID]core.Sandbox, len(a.State.Spaces))
	for i := range a.State.Spaces {
		was[a.State.Spaces[i].ID] = a.State.Spaces[i].Sandbox
	}
	a.cardSandboxes[card] = was
}

func (a *App) tryAfterCard(now time.Time, id core.ID) {
	was, noted := a.cardSandboxes[id]
	card, ok := a.State.Card(id)
	if !noted || ok && card.Running() {
		return
	}
	delete(a.cardSandboxes, id)
	for _, sp := range slices.Clone(a.State.Spaces) {
		before, known := was[sp.ID]
		if !known || !sp.Sandbox.On() || sandbox.Key(before) == sandbox.Key(sp.Sandbox) {
			continue
		}
		a.startTryOf(now, sp.ID, tryAsk{from: core.TryByCard, card: id, was: &before, project: cardChangesTeam(card, sp.ID)})
	}
}

func cardChangesTeam(card core.ApprovalCard, space core.ID) bool {
	return slices.ContainsFunc(card.Items, func(it core.ApprovalItem) bool {
		if it.Result != core.ResultDone {
			return false
		}
		if it.Kind == core.KindSpaceFile {
			return it.Param("space") == string(space) && it.Param("file") == "project"
		}
		ch, ok := core.SettingChangeOf(it)
		return ok && ch.SpaceID == space && ch.Side == core.SideTeam && strings.HasPrefix(ch.Key, "sandbox.")
	})
}
