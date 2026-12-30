package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
)

const PRSuggestKind = "pr-suggest"

const PRSuggestWait = 2 * time.Minute

type suggestState struct {
	by      map[core.ID]string
	pending map[core.ID]*pendingPush
}

type pendingPush struct {
	by      string
	agentID core.ID
	paneID  core.ID
	waiting bool
	ended   time.Time
}

func (a *App) PRWant(wtID core.ID) (core.PRWant, bool) {
	if !a.State.Settings.Freshness.PRSuggest.Mark() {
		return core.PRWant{}, false
	}
	return a.prWant(wtID)
}

func (a *App) prWant(wtID core.ID) (core.PRWant, bool) {
	sp, wt, ok := a.worktreeOf(wtID)
	if !ok || wt.PR.NoSuggest || a.HostState(wtID).NoPRs() {
		return core.PRWant{}, false
	}
	if def, known := a.defaults.get(sp.ID); known && wt.Branch == def {
		return core.PRWant{}, false
	}
	a.fresh.mu.Lock()
	e, seen := a.fresh.byWT[wtID]
	var f core.Freshness
	if seen {
		f = e.f
	}
	a.fresh.mu.Unlock()
	open, known, _ := a.openPR(sp.ID, wt)
	if !known || !core.WantsPR(f, open) {
		return core.PRWant{}, false
	}
	return core.PRWant{Branch: wt.Branch, Base: f.Base, Ahead: f.PushedAhead, PushedAt: f.PushedAt, By: a.suggest.by[wtID], LastPR: f.PR}, true
}

func (a *App) openPR(spaceID core.ID, wt core.Worktree) (open, known bool, readAt time.Time) {
	a.pulls.mu.Lock()
	defer a.pulls.mu.Unlock()
	s, ok := a.pulls.bySpace[spaceID]
	if !ok || !s.loaded || s.list.Err != "" {
		return false, false, time.Time{}
	}
	_, open = s.list.OfWork(wt.Branch, wt.PushTo().Here())
	return open, true, s.list.ReadAt
}

func (a *App) PushedBy(wtID core.ID) (string, bool) {
	by, ok := a.suggest.by[wtID]
	return by, ok
}

func (a *App) notePush(now time.Time, wtID core.ID, p pendingPush) {
	if a.suggest.by == nil {
		a.suggest.by, a.suggest.pending = map[core.ID]string{}, map[core.ID]*pendingPush{}
	}
	a.suggest.by[wtID] = p.by
	if !p.waiting {
		p.ended = now
	}
	a.suggest.pending[wtID] = &p
	a.readFreshness(wtID)
}

func (a *App) endPushes(now time.Time, paneID core.ID) {
	for wtID, p := range a.suggest.pending {
		if p.paneID != paneID || !p.waiting {
			continue
		}
		p.waiting, p.ended = false, now
		a.readFreshness(wtID)
		if sp, _, ok := a.worktreeOf(wtID); ok {
			a.refreshPulls(sp.ID)
		}
	}
}

func (a *App) agentTurnEnded(now time.Time, ev core.AgentStatusChanged) {
	if ev.To != core.Done && ev.To != core.Idle {
		return
	}
	if ag, ok := a.State.Agent(ev.AgentID); ok {
		a.endPushes(now, ag.PaneID)
		if a.shipAsks.turnEnds == nil {
			a.shipAsks.turnEnds = map[core.ID]time.Time{}
		}
		a.shipAsks.turnEnds[ag.ID] = a.now()
	}
}

func (a *App) tickPRSuggest(now time.Time) {
	for wtID, p := range a.suggest.pending {
		if p.waiting {
			continue
		}
		if now.Sub(p.ended) > PRSuggestWait {
			delete(a.suggest.pending, wtID)
			continue
		}
		if !a.readAfter(wtID, p.ended) {
			continue
		}
		delete(a.suggest.pending, wtID)
		a.suggestPR(now, wtID, p)
	}
	a.dropAnsweredSuggestions(now)
}

func (a *App) readAfter(wtID core.ID, t time.Time) bool {
	sp, _, ok := a.worktreeOf(wtID)
	if !ok {
		return false
	}
	a.fresh.mu.Lock()
	e, seen := a.fresh.byWT[wtID]
	freshOK := seen && !e.busy && !e.again && !e.readAt.Before(t)
	a.fresh.mu.Unlock()
	if !freshOK {
		return false
	}
	a.pulls.mu.Lock()
	s, seen := a.pulls.bySpace[sp.ID]
	listOK := seen && s.loaded && !s.loading && !s.again && !s.list.ReadAt.Before(t)
	a.pulls.mu.Unlock()
	return listOK
}

func (a *App) suggestPR(now time.Time, wtID core.ID, p *pendingPush) {
	if !a.State.Settings.Freshness.PRSuggest.Balloon() {
		return
	}
	want, ok := a.prWant(wtID)
	if !ok {
		return
	}
	_, wt, _ := a.worktreeOf(wtID)
	a.fresh.mu.Lock()
	key := core.PRSuggestKey(wt.Branch, a.fresh.wt(wtID).f)
	a.fresh.mu.Unlock()
	if wt.PR.Suggested == key {
		return
	}
	w := a.Host(wtID).Words
	title := wt.Branch + " is on origin, no " + w.PR + " yet"
	if p.agentID != "" {
		title = fmt.Sprintf("%s pushed %s, no %s yet", p.by, wt.Branch, w.PR)
	}
	actions := []core.NoticeAction{{Label: "Create " + w.PRTitle + "…", Cmd: core.OpenCreatePR{WorktreeID: wtID}}}
	actions = append(actions, turnOffForThisBranch(wtID))
	n := core.Notice{Kind: PRSuggestKind, WorktreeID: wtID, Info: true, Asks: true, Title: title, Body: wantBody(w, want), Actions: actions}
	a.apply(now, core.OfferSuggestion{Due: core.SuggestionDue{ID: core.SuggestPR, Notice: &n,
		Then: []core.Command{core.MarkPRSuggested{WorktreeID: wtID, Key: key}}}})
}

func (a *App) offerPRAfterPush(now time.Time, wtID core.ID, what gitdiff.AheadInfo, n *core.Notice) {
	sp, wt, ok := a.worktreeOf(wtID)
	if !ok || wt.PR.NoSuggest || !a.State.Settings.Freshness.PRSuggest.Balloon() || a.HostState(wtID).NoPRs() {
		return
	}
	if a.suggest.by == nil {
		a.suggest.by, a.suggest.pending = map[core.ID]string{}, map[core.ID]*pendingPush{}
	}
	a.suggest.by[wtID] = "you"
	a.fresh.mu.Lock()
	f := a.fresh.wt(wtID).f
	a.fresh.mu.Unlock()
	if !f.Known || f.IsBase || f.Base == wt.Branch {
		return
	}
	ahead := f.Ahead
	if what.Upstream == "" {
		ahead = max(ahead, len(what.Subjects))
		if len(what.Subjects) == 0 {
			return
		}
	} else if open, known, _ := a.openPR(sp.ID, wt); !known || open || f.Ahead <= 0 {
		return
	}
	key := core.PRSuggestKey(wt.Branch, f)
	if wt.PR.Suggested == key {
		return
	}
	loggedIn, _ := a.spaceSignedIn(sp.ID)
	w := a.spaceWords(sp.ID)
	label := "Create " + w.PRTitle + "…"
	var open core.Command = core.OpenCreatePR{WorktreeID: wtID}
	if !loggedIn {
		label = core.GitHubSignInLabel
		if a.forgeForSpace(sp.ID).isOther() {
			label, open = core.GitLabSignInLabel, core.OpenGitLabSettings{}
		}
	}
	n.Body += fmt.Sprintf("\nNo %s yet · %s ahead of %s", w.PR, plural(ahead, "commit", "commits"), f.Base)
	n.Until = time.Time{}
	n.Actions = append(n.Actions, core.NoticeAction{Label: label, Cmd: open})
	a.apply(now, core.MarkPRSuggested{WorktreeID: wtID, Key: key})
}

func turnOffForThisBranch(wtID core.ID) core.NoticeAction {
	return core.NoticeAction{Label: "Turn Off for This Branch", InDots: true, Cmd: core.SetPRSuggestOff{WorktreeID: wtID, Off: true}}
}

func wantBody(words forge.Words, w core.PRWant) string {
	ahead := fmt.Sprintf("%s ahead of %s", plural(w.Ahead, "commit", "commits"), w.Base)
	if w.LastPR != nil {
		return words.Ref(w.LastPR.Number) + " was merged · " + ahead
	}
	return ahead
}

func (a *App) dropAnsweredSuggestions(now time.Time) {
	for _, d := range a.State.SuggestDue {
		if d.ID == core.SuggestPR && d.Notice != nil && a.prOfferAnswered(d.Notice.WorktreeID) {
			a.apply(now, core.RetireSuggestion{ID: core.SuggestPR})
			break
		}
	}
	var done []core.ID
	for _, n := range a.State.Notices {
		if n.WorktreeID == "" || !offersPR(n) {
			continue
		}
		sp, wt, ok := a.worktreeOf(n.WorktreeID)
		if !ok {
			done = append(done, n.ID)
			continue
		}
		if open, _, _ := a.openPR(sp.ID, wt); open {
			done = append(done, n.ID)
		}
	}
	for _, id := range done {
		a.apply(now, core.DismissNotice{ID: id})
	}
}

func (a *App) prOfferAnswered(wtID core.ID) bool {
	sp, wt, ok := a.worktreeOf(wtID)
	if !ok || wt.PR.NoSuggest || !a.State.Settings.Freshness.PRSuggest.Balloon() {
		return true
	}
	open, _, _ := a.openPR(sp.ID, wt)
	return open
}

func offersPR(n core.Notice) bool {
	for _, act := range n.Actions {
		if _, ok := act.Cmd.(core.OpenCreatePR); ok {
			return true
		}
	}
	return false
}

func (a *App) tickShellPushes(now time.Time, paneID core.ID, s *session, argv []string) {
	pushing := len(argv) > 0 && gitPushArgv(argv)
	switch {
	case pushing && !s.pushing:
		s.pushing = true
		if _, wt, _, ok := a.State.Pane(paneID); ok {
			a.notePush(now, wt.ID, pendingPush{by: "you", paneID: paneID, waiting: true})
		}
	case !pushing && s.pushing:
		s.pushing = false
		a.endPushes(now, paneID)
	}
}

func gitPushArgv(argv []string) bool {
	return agent.IsGitPush(strings.Join(argv, " "))
}
