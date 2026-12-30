package app

import (
	"cmp"
	"fmt"
	"strings"
	"sync/atomic"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type quitHeld struct {
	a    *App
	id   core.ID
	left atomic.Bool
}

func (a *App) quitHold(id core.ID) *quitHeld { return &quitHeld{a: a, id: id} }

func (q *quitHeld) join(h core.QuitHold) {
	if q == nil {
		return
	}
	h.ID = q.id
	q.a.seeHold(core.JoinQuitHold{Hold: h})
	q.a.post(func() { q.apply(core.JoinQuitHold{Hold: h}) })
	q.a.panicIfAsked(q.id)
}

func (q *quitHeld) joinNow(h core.QuitHold) {
	if q == nil {
		return
	}
	h.ID = q.id
	q.a.seeHold(core.JoinQuitHold{Hold: h})
	q.apply(core.JoinQuitHold{Hold: h})
	q.a.panicIfAsked(q.id)
}

func (q *quitHeld) leave(failed string) {
	if q == nil || q.left.Swap(true) {
		return
	}
	leave := core.LeaveQuitHold{ID: q.id, Failed: failed}
	q.a.seeHold(leave)
	q.a.post(func() { q.a.apply(q.a.now(), leave) })
}

func (q *quitHeld) leaveNow(failed string) {
	if q == nil || q.left.Swap(true) {
		return
	}
	leave := core.LeaveQuitHold{ID: q.id, Failed: failed}
	q.a.seeHold(leave)
	q.a.apply(q.a.now(), leave)
}

func (q *quitHeld) leaveErr(err error) {
	q.leaveNow(holdFailedWords(err))
}

func (q *quitHeld) panics() {
	if r := recover(); r != nil {
		q.panicked(r)
	}
}

func (q *quitHeld) panicked(r any) {
	q.leave(fmt.Sprintf("bento stopped on an error of its own (%v)", r))
	panic(r)
}

func (q *quitHeld) apply(cmd core.Command) {
	if q.left.Load() {
		return
	}
	q.a.apply(q.a.now(), cmd)
}

func (a *App) seeHold(cmd core.Command) {
	if a.holdsSeen != nil {
		a.holdsSeen(cmd)
	}
}

func (a *App) panicIfAsked(id core.ID) {
	a.lookMu.Lock()
	var prefix string
	for p := range a.holdPanics {
		if strings.HasPrefix(string(id), p) {
			prefix = p
		}
	}
	delete(a.holdPanics, prefix)
	a.lookMu.Unlock()
	if prefix != "" {
		panic("a test asked " + prefix + " to panic")
	}
}

func holdFailedWords(err error) string {
	if err == nil {
		return ""
	}
	first, _, _ := strings.Cut(strings.TrimSpace(err.Error()), "\n")
	return cmp.Or(strings.TrimSpace(first), "it failed")
}

func updateHold(name, from string) core.QuitHold {
	return core.QuitHold{
		Name: name, What: "updating from " + from,
		Sentence: name + " is updating from " + from,
		Of:       "the update of " + name + " from " + from,
		NowLine:  openRebaseNowLine(name),
		Cut:      "Can leave a rebase open",
		Tier:     core.TierQuiet,
	}
}

func openRebaseNowLine(name string) string {
	return "git can stop in the middle of " + possessive(name) + " rebase or merge; when bento opens again it offers Abort, which puts " + name + " back as it was"
}

func (a *App) updateHeld(wtID core.ID, wt core.Worktree, facts updateFacts) (*quitHeld, core.QuitHold) {
	if facts.how != core.UpdateMergeIntoBase {
		return a.quitHold(core.ID("update:" + string(wtID))), updateHold(wt.DisplayName(), facts.ref)
	}
	name := facts.ref
	if _, from, ok := a.worktreeOf(facts.from); ok {
		name = from.DisplayName()
	}
	held := facts.held
	if held == nil {
		held = a.quitHold(core.ID("land:" + string(facts.from)))
	}
	return held, landHold(name, facts.branch)
}

func createHold(name, place string) core.QuitHold {
	return core.QuitHold{
		Name: name, What: "being created on " + place,
		Sentence: name + " is being created on " + place,
		Of:       "the creation of " + name,
		NowLine:  "git may still finish creating " + name + " after bento closes; when bento opens again it says whether the worktree is there",
		Cut:      "May still be created",
		Tier:     core.TierQuiet,
	}
}

func hookHold(name, kind, place string) core.QuitHold {
	return core.QuitHold{
		Name: name, What: "running the " + kind + " script on " + place,
		Sentence: "The " + kind + " script of " + name + " is running on " + place,
		Of:       "the " + kind + " script of " + name,
		NowLine:  "the script is cut; the next start says so",
		Cut:      "Stops part-way",
		Tier:     core.TierAsk, Limit: core.MoveHoldLimit,
	}
}

func removeHold(name, place string, keep bool) core.QuitHold {
	h := core.QuitHold{
		Name: name, What: "being set aside on " + place,
		Sentence: name + " is being set aside on " + place,
		Of:       "setting " + name + " aside",
		NowLine:  "the removal is undone at the next start, and says so",
		Cut:      "Undone at the next start",
		Tier:     core.TierQuiet,
	}
	if !keep {
		h.What, h.Sentence = "being removed on "+place, name+" is being removed on "+place
		h.Of, h.NowLine = "the removal of "+name, "git can stop part way through removing "+name+"; when bento opens again it says what is left of it"
	}
	return h
}

func deleteHold(name string) core.QuitHold {
	return core.QuitHold{
		Name: name, What: "being deleted",
		Sentence: name + " is being deleted",
		Of:       "the deletion of " + name,
		NowLine:  "what isn't deleted yet stays in bento's trash until Delete Now again, or 7 days after " + name + " went there",
		Cut:      "The rest stays in the trash",
		Tier:     core.TierQuiet,
	}
}

func (a *App) HoldQuitWhileBrewInstalls() (leave func(failed string)) {
	q := a.quitHold(core.ID("brew:install"))
	q.join(core.QuitHold{
		Name: "bento", What: "installing its update",
		Sentence: "bento is installing its update",
		Of:       "the install of bento's update",
		NowLine:  "brew is stopped in the middle: the app can be left half replaced",
		Cut:      "Can leave the app half replaced",
		Tier:     core.TierAsk, Limit: core.MoveHoldLimit,
	})
	return q.leave
}

func (a *App) HoldQuitWhileAppSwaps() (leave func(failed string)) {
	q := a.quitHold(core.ID("appswap:install"))
	q.join(core.QuitHold{
		Name: "bento", What: "installing its update",
		Sentence: "bento is installing its update",
		Of:       "the install of bento's update",
		NowLine:  "the app is stopped in the middle of being replaced: it can be left missing",
		Cut:      "Can leave the app missing",
		Tier:     core.TierAsk, Limit: core.MoveHoldLimit,
	})
	return q.leave
}

func serverRemovalHold(place string) core.QuitHold {
	return core.QuitHold{
		Name: "bento's server", What: "being removed from " + place,
		Sentence: "bento is removing its server from " + place,
		Of:       "the removal of bento's server from " + place,
		NowLine:  "the agents there are already ended; the next start says how far it got",
		Cut:      "Stops part-way",
		Tier:     core.TierAsk, Limit: core.MoveHoldLimit,
	}
}

func (a *App) serverHold(id core.ID) *quitHeld {
	st := a.remEnvsState()
	if st.serverHeld == nil {
		st.serverHeld = map[core.ID]*quitHeld{}
	}
	q := a.quitHold(core.ID("server-removal:" + string(id)))
	st.serverHeld[id] = q
	return q
}

func (a *App) serverHoldLeft(id core.ID, err error) {
	st := a.remEnvsState()
	q := st.serverHeld[id]
	delete(st.serverHeld, id)
	q.leaveErr(err)
}

func bringMainHold(branch, place string) core.QuitHold {
	return core.QuitHold{
		Name: branch, What: "coming from " + place + " to " + core.ThisMac,
		Sentence: branch + " on " + place + " is coming to " + core.ThisMac,
		Of:       "bringing " + branch + " on " + place + " to " + core.ThisMac,
		NowLine:  mainCutNowLine(branch, core.ThisMac),
		Cut:      "Stops part-way",
		Tier:     core.TierQuiet,
	}
}

func useMacMainHold(branch, place string) core.QuitHold {
	return core.QuitHold{
		Name: branch + " on " + place, What: "moving to " + core.ThisMac + "'s " + branch,
		Sentence: branch + " on " + place + " is moving to " + core.ThisMac + "'s " + branch,
		Of:       "moving " + branch + " on " + place + " to " + core.ThisMac + "'s",
		NowLine:  mainCutNowLine(branch, place),
		Cut:      "Stops part-way",
		Tier:     core.TierQuiet,
	}
}

func mainCutNowLine(branch, place string) string {
	return "git can stop part way through updating " + possessive(branch) + " folder on " + place + "; when bento opens again it says what state the folder is in"
}

func (a *App) mainHeld(s remEnvMainSync, bring bool) (*quitHeld, core.QuitHold) {
	branch := "main"
	if d, ok := a.State.RemEnvMainDiffOf(s.space, s.remEnv); ok && d.Branch != "" {
		branch = d.Branch
	}
	q := a.quitHold(core.ID("main:" + string(s.space) + ":" + string(s.remEnv)))
	h := useMacMainHold(branch, s.place)
	if bring {
		h = bringMainHold(branch, s.place)
	}
	return q, h
}

func changesHold(from, to string) core.QuitHold {
	return core.QuitHold{
		Name: from, What: "moving changes to " + to,
		Sentence: "Changes are moving from " + from + " to " + to,
		Of:       "the move of changes from " + from + " to " + to,
		NowLine:  "they can be in both worktrees after: nothing is lost",
		Cut:      "Can be in both worktrees",
		Tier:     core.TierQuiet,
	}
}

func cardRowHold(who string, agent core.ID, row string) core.QuitHold {
	return core.QuitHold{
		Agent: agent, Name: possessive(who) + " card", What: "running " + row,
		Sentence: possessive(who) + " card is running " + row,
		Of:       possessive(who) + " " + row,
		NowLine:  "it may have gone through: the card comes back as Interrupted and you check",
		Cut:      "May have gone through",
		Tier:     core.TierQuiet,
	}
}

func heldRow(k core.ApprovalKind) bool {
	switch k {
	case core.KindReply, core.KindComment, core.KindReview, core.KindMergePR, core.KindRequestReview,
		core.KindUpdatePR, core.KindRunCI, core.KindUpdateIssue, core.KindOpenIssue, core.KindStarBento, core.KindMCPCall:
		return true
	}
	return false
}

func rowHoldWords(it core.ApprovalItem) string {
	if it.Kind == core.KindMCPCall {
		return it.Param(paramTool) + " on " + it.Param(paramServer)
	}
	t, _, _ := strings.Cut(cmp.Or(it.Title, core.ItemWord(it)), " · ")
	if t == "" {
		return "a row"
	}
	return strings.ToLower(t[:1]) + t[1:]
}

func landHold(name, base string) core.QuitHold {
	return core.QuitHold{
		Name: name, What: "landing on " + base,
		Sentence: name + " is landing on " + base,
		Of:       "the landing of " + name + " on " + base,
		NowLine:  openRebaseNowLine(name),
		Cut:      "Can leave a rebase open",
		Tier:     core.TierQuiet,
	}
}
