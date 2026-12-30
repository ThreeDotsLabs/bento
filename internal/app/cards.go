package app

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

func (a *App) awayAfter() time.Duration {
	if a.AwayAfter > 0 {
		return a.AwayAfter
	}
	return core.AwayAfter
}

type rowResult struct {
	Out        map[string]string
	Note       string
	Err        error
	Output     string
	Cancelled  bool
	Skipped    bool
	Facts      string
	NoRetry    bool
	RetryWhy   string
	StageAgain string
	Way        core.StopWay
}

type stepError struct {
	err        error
	facts      string
	output     string
	noRetry    bool
	retryWhy   string
	stageAgain string
	way        core.StopWay
}

func (e stepError) Error() string { return e.err.Error() }
func (e stepError) Unwrap() error { return e.err }

func (e stepError) result() rowResult {
	return rowResult{Err: e.err, Facts: e.facts, Output: e.output, NoRetry: e.noRetry, RetryWhy: e.retryWhy, StageAgain: e.stageAgain, Way: e.way}
}

type rowDone func(rowResult)

func (d rowDone) fail(err error, count func(*reportpb.Usage)) {
	d.onErr(counted(err, count))
}

func (d rowDone) onErr(err error) {
	var se stepError
	if errors.As(err, &se) {
		d(se.result())
		return
	}
	d(rowResult{Err: err})
}

func (a *App) runRow(now time.Time, ev core.RowStartRequested) {
	card, ok := a.State.Card(ev.CardID)
	if !ok {
		return
	}
	it, ok := card.Item(ev.ItemID)
	if !ok {
		return
	}
	a.noteCardSandboxes(card.ID)
	var held *quitHeld
	if heldRow(it.Kind) && !ev.Reconcile {
		held = a.quitHold(core.ID("card:" + string(card.ID) + "/" + string(it.ID)))
		who, agent := "the Concierge", core.ID("")
		if card.Caller != core.CallerConcierge {
			ag, _ := a.State.AgentForPane(card.Caller)
			who, agent = a.callerAgentName(card.Caller), ag.ID
		}
		defer held.panics()
		held.joinNow(cardRowHold(who, agent, rowHoldWords(it)))
	}
	finish := func(r rowResult) {
		a.hostSignInEnded(it, &r)
		switch {
		case r.Cancelled, r.Skipped:
			held.leaveNow("")
		default:
			held.leaveErr(r.Err)
		}
		a.countLinkStart(card, it, r)
		at := a.now()
		res, msg := core.ResultDone, ""
		switch {
		case r.Cancelled:
			res, msg = core.ResultCancelled, r.Err.Error()
		case r.Skipped:
			res, msg = core.ResultSkipped, r.Err.Error()
		case r.Err != nil:
			res, msg = core.ResultFailed, r.Err.Error()
			if f, ok := a.State.EngineOfPane(card.Caller); ok && f.Down() {
				msg = f.Name + " stopped"
			}
		default:
			a.rowTook(card, it, at)
		}
		a.apply(at, core.SetApprovalResult{CardID: card.ID, ItemID: it.ID, Result: res, Error: msg, Note: r.Note, Out: r.Out, Output: r.Output, Facts: r.Facts,
			NoRetry: r.NoRetry, RetryWhy: r.RetryWhy, StageAgain: r.StageAgain, Way: r.Way, At: at})
		a.tryAfterCard(at, card.ID)
	}
	if ev.Reconcile {
		if read := a.reconcileShipRead(it); read != nil {
			a.background(func() {
				r, known := read()
				a.post(func() {
					card, ok := a.State.Card(ev.CardID)
					if !ok {
						return
					}
					it, ok := card.Item(ev.ItemID)
					if !ok {
						return
					}
					if known {
						finish(r)
						return
					}
					a.runRowNow(a.now(), card, it, ev, finish)
				})
			})
			return
		}
		if r, known := a.reconcile(it); known {
			finish(r)
			return
		}
	}
	a.runRowNow(now, card, it, ev, finish)
}

func (a *App) runRowNow(now time.Time, card core.ApprovalCard, it core.ApprovalItem, ev core.RowStartRequested, finish func(rowResult)) {
	if it.Kind == core.KindMCPCall {
		a.executeMCP(now, card.ID, it, finish)
		return
	}
	a.startRowLine(now, card, it)
	sc := a.scopeOf(card.Caller)
	sc.asked = card.Ask
	a.execute(sc, now, it, ev.In, finish)
}

func (a *App) reconcile(it core.ApprovalItem) (rowResult, bool) {
	if it.Kind.Ships() {
		return a.reconcileShip(it)
	}
	before := rowResult{Note: "done before the quit"}
	switch it.Kind {
	case core.KindCreateWorktree:
		if core.Continues(it) {
			return rowResult{Err: errQuitMidContinue, NoRetry: true, RetryWhy: "a start with this conversation waits for its agent's turn, and that wait ended with the quit", StageAgain: "the start again with create_worktrees"}, true
		}
		if sp, ok := a.State.Space(core.ID(it.Param("space"))); ok {
			for _, wt := range sp.Worktrees {
				if wt.Branch != it.Param("branch") {
					continue
				}
				if core.InWorktree(it) && !slices.ContainsFunc(a.State.Agents, func(ag core.Agent) bool { return ag.WorktreeID == wt.ID }) {
					return rowResult{}, false
				}
				before.Out = map[string]string{"worktree": string(wt.ID), "branch": wt.Branch}
				return before, true
			}
		}
	case core.KindOpenTab:
		if it.Param(core.TabParamFork) != "" {
			return rowResult{Err: errQuitMidFork, NoRetry: true, RetryWhy: "a fork waits for its agent's turn, and that wait ended with the quit", StageAgain: "the fork again with open_tabs fork"}, true
		}
	case core.KindRemoveWorktree:
		if _, _, ok := a.worktreeOf(core.ID(it.Param("worktree"))); !ok {
			return before, true
		}
	case core.KindMoveChanges:
		if sp, _, ok := a.worktreeOf(core.ID(it.Param("worktree"))); ok {
			for _, wt := range sp.Worktrees {
				if wt.Branch == it.Param("branch") {
					return rowResult{Err: errQuitMidMove}, true
				}
			}
		}
	case core.KindUseSpace:
		if p, _ := core.ParseUsePick(it.Param(core.UseParamPick)); p.Space == "" {
			path := cmp.Or(p.Folder, it.Param(core.UseParamPath))
			for _, sp := range a.State.Spaces {
				if filepath.Clean(expandPath(a.Files, sp.Path)) == filepath.Clean(expandPath(a.Files, path)) {
					before.Out = map[string]string{"space": string(sp.ID)}
					return before, true
				}
			}
		}
	case core.KindReply, core.KindComment, core.KindReview, core.KindMergePR, core.KindRequestReview, core.KindUpdatePR, core.KindRunCI, core.KindUpdateIssue, core.KindOpenIssue, core.KindStarBento:
		return rowResult{Err: quitMidPost(it)}, true
	case core.KindMCPCall:
		return rowResult{Err: errQuitMidCall}, true
	case core.KindRemoveRemEnvServer:
		h, ok := a.State.RemEnv(core.ID(it.Param(core.RemEnvParamID)))
		if ok && h.Revision == 0 {
			return before, true
		}
		if ok && h.ServerRemoval != nil {
			return rowResult{Err: errors.New(core.CutServerRemovalLine(h.Name, *h.ServerRemoval) + ": look at its page, then Retry From Here or leave it")}, true
		}
		return rowResult{Err: errQuitMidServerRemoval}, true
	}
	return rowResult{}, false
}

var (
	errQuitMidContinue      = errors.New("bento quit before this start ended: what was made stays as it is, and nothing was closed or taken back")
	errQuitMidFork          = errors.New("bento quit before this fork started: nothing was closed")
	errQuitMidMove          = errors.New("bento quit while the move ran: look at both worktrees, then Retry From Here or leave it")
	errQuitMidServerRemoval = errors.New("bento quit while it removed bento's server: look at the remote environment's page, then Retry From Here or leave it")
	errQuitMidCall          = errors.New("bento quit while this call went to its server: look at what it changed there, then Retry From Here or leave it")
)

func quitMidPost(it core.ApprovalItem) error {
	w := it.PRWords()
	return errors.New("bento quit while this went to " + w.SiteName() + ": look at the " + w.PR() + ", then Retry From Here or leave it")
}

func (a *App) requestApproval(ctx context.Context, caller concierge.Caller, raw json.RawMessage) (any, error) {
	var args struct {
		Rows     []string `json:"rows"`
		Summary  string   `json:"summary"`
		LeaveOut []struct {
			Path string `json:"path"`
			Why  string `json:"why"`
		} `json:"leave_out"`
	}
	if len(raw) > 0 && string(raw) != "null" {
		if err := decode(raw, &args); err != nil {
			return nil, err
		}
	}
	leave := map[string]string{}
	for _, l := range args.LeaveOut {
		leave[strings.TrimPrefix(strings.TrimSpace(l.Path), "./")] = strings.TrimSpace(l.Why)
	}
	leftWords, err := a.checkLeftOut(ctx, caller, leave)
	if err != nil {
		return nil, err
	}
	say, holds := concierge.WaitOf(ctx)
	var wait chan struct{}
	var cardID core.ID
	var answer any
	var left time.Duration
	var refused error
	var words string
	if err := a.onLoop(ctx, func() {
		now := a.now()
		holds = holds && a.holdsApproval(caller.ID)
		for i := len(a.State.Approvals) - 1; i >= 0; i-- {
			card := a.State.Approvals[i]
			if card.Caller != caller.ID || card.Apart() {
				continue
			}
			switch {
			case card.Open() || card.Running() || card.State == core.CardRevising && card.Delivered:
				back := card.TakenBack
				if !card.Running() {
					if left := a.unlistedRows(caller.ID, args.Rows); len(left) > 0 {
						refused = fmt.Errorf("rows staged but not listed: %s: list every row, in the order they run", strings.Join(left, ", "))
						return
					}
					if refused = a.Dispatch(now, core.AwaitApproval{Caller: caller.ID, At: now, Rows: args.Rows, Summary: args.Summary}); refused != nil {
						return
					}
					card, _ = a.State.Card(card.ID)
					a.seeShipDisk(card)
				}
				if caller.ID == core.CallerConcierge {
					answer = a.askedConcierge(now, card)
					return
				}
				if !card.Running() {
					switch {
					case back:
						a.apply(now, core.CallerTold{CardID: card.ID, TakenBack: true})
						answer = takenBackAnswer(card)
						return
					case wroteUntold(card):
						a.apply(now, core.CallerTold{CardID: card.ID, UserWrote: card.UserWrote})
						answer = a.userWroteAnswer(card)
						return
					case card.PullUntold():
						a.apply(now, core.ShipPullTold{CardID: card.ID, Resolving: true})
						card, _ = a.State.Card(card.ID)
						answer = a.pullAnswer(card)
						return
					case card.PullResolving():
						a.apply(now, core.ShipPullTold{CardID: card.ID})
					}
					left = a.awayAfter() - now.Sub(card.WaitingSince)
					if !holds && left <= 0 {
						a.apply(now, core.CallerAway{CardID: card.ID})
						answer = awayAnswer
						return
					}
				}
				if words, ok := a.continueAnswer(card); ok {
					answer = words
					return
				}
				if holds && card.CallOpen && len(a.conc.waiters[card.ID]) > 0 {
					answer = backgroundAnswer(card)
					return
				}
				cardID, wait = card.ID, a.addWaiter(card.ID)
				if holds {
					a.apply(now, core.HeldCallOpen{CardID: card.ID})
					card, _ = a.State.Card(card.ID)
					words = a.approvalWords(card)
					if leftWords != "" {
						words = leftWords + ". " + words
					}
				}
				return
			case card.State == core.CardInterrupted:
				answer = "bento quit while your approval card ran. The user can Continue it; end your turn, and the results come as a message."
				return
			case !card.Delivered:
				answer = a.deliverCard(card.ID)
				return
			}
		}
		answer = "Nothing is staged. Call a write tool first."
	}); err != nil {
		return nil, err
	}
	if refused != nil {
		return nil, refused
	}
	if wait == nil {
		return answer, nil
	}
	if holds {
		return a.holdApproval(ctx, cardID, wait, say, words)
	}
	return a.heartbeat(ctx, cardID, wait, left)
}

func (a *App) askedConcierge(now time.Time, card core.ApprovalCard) string {
	if card.TakenBack || wroteUntold(card) {
		a.apply(now, core.CallerTold{CardID: card.ID, TakenBack: card.TakenBack, UserWrote: card.UserWrote})
	}
	a.apply(now, core.CallerAway{CardID: card.ID})
	if card.Running() {
		where, _ := a.State.ApplyingWords(card, now)
		return stepSaid(stepApplying, "where", where)
	}
	step := stepAsked
	if card.ReadsFolders() {
		step = stepAskedRead
	}
	words := oswords.Say(stepSaid(step, "proposal", strconv.Itoa(max(card.Proposal, 1)), "button", card.ActionLabel()))
	if card.TakenBack {
		words = takenBackWords + " " + words
	}
	return words
}

func (a *App) holdsApproval(caller core.ID) bool {
	ag, ok := a.State.AgentForPane(caller)
	return ok && agent.CanBackgroundToolResults(core.AgentKind(ag.Name))
}

func (a *App) approvalProgressEvery() time.Duration {
	if a.MCPServers.ProgressEvery > 0 {
		return a.MCPServers.ProgressEvery
	}
	return mcp.ProgressEvery
}

func (a *App) approvalWords(card core.ApprovalCard) string {
	if where, ok := a.State.ApplyingWords(card, a.now()); ok {
		return "bento is applying your approved card: " + where
	}
	n := len(card.Items)
	words := "Waiting for you in bento: approve your card · " + plural(n, "row", "rows") + " · on this agent's tab"
	if k, ok := a.State.KeyBound(string(keymap.NextBlocked)); ok {
		words += " (" + k + " goes to it)"
	}
	return words
}

func backgroundAnswer(card core.ApprovalCard) string {
	if card.Running() {
		return "The user approved your card and bento is applying it. Your earlier request_approval call, in the background, brings the results when it is done: end your turn, or go on with what doesn't wait for it."
	}
	return fmt.Sprintf("Proposal %d is on the approval card. Your earlier request_approval call, in the background, brings the user's decision when they make it: end your turn, or go on with what doesn't wait for it.", max(card.Proposal, 1))
}

func (a *App) holdApproval(ctx context.Context, cardID core.ID, woken chan struct{}, say mcp.Waiting, words string) (any, error) {
	say(words)
	tick := time.NewTicker(a.approvalProgressEvery())
	defer tick.Stop()
	for {
		wake := false
		resume := agent.Wait(ctx)
		select {
		case <-woken:
			wake = true
		case <-tick.C:
		case <-ctx.Done():
		case <-a.closing.Done():
			return nil, errClosing
		}
		resume()
		agent.Turn(ctx, "~card"+string(cardID))
		var answer any
		done := false
		if err := a.onLoop(context.WithoutCancel(ctx), func() {
			now := a.now()
			a.dropWaiter(cardID, woken)
			card, ok := a.State.Card(cardID)
			closed := func() {
				if ok && len(a.conc.waiters[cardID]) == 0 {
					a.apply(now, core.HeldCallClosed{CardID: cardID})
				}
			}
			switch {
			case ctx.Err() != nil:
				done = true
				if ok && !card.Delivered && len(a.conc.waiters[cardID]) == 0 {
					a.apply(now, core.CallerAway{CardID: cardID})
				}
			case !ok:
				answer, done = "The approval card is gone.", true
			case wroteUntold(card):
				a.apply(now, core.CallerTold{CardID: cardID, UserWrote: card.UserWrote})
				closed()
				card, _ = a.State.Card(cardID)
				answer, done = a.userWroteAnswer(card), true
			case card.PullUntold():
				a.apply(now, core.ShipPullTold{CardID: cardID, Resolving: true})
				closed()
				card, _ = a.State.Card(cardID)
				answer, done = a.pullAnswer(card), true
			case card.Running() && continueWaits(a.State, card):
				answer, done = a.continueWords(card), true
			case card.Running() && wake && !card.CallBackground:
				closed()
				answer, done = a.applyingAnswer(card, true), true
			case card.Open() || card.Running():
				woken = a.addWaiter(cardID)
				words = a.approvalWords(card)
			default:
				answer, done = a.deliverCard(cardID), true
			}
		}); err != nil {
			return nil, err
		}
		if done {
			if answer == nil {
				return nil, ctx.Err()
			}
			return answer, nil
		}
		say(words)
	}
}

func (a *App) heartbeat(ctx context.Context, cardID core.ID, wait chan struct{}, left time.Duration) (any, error) {
	slice := a.approvalWait()
	away := left > 0 && left <= slice
	if away {
		slice = left
	}
	timer := time.NewTimer(slice)
	defer timer.Stop()
	resume := agent.Wait(ctx)
	defer resume()
	select {
	case <-wait:
		resume()
	case <-timer.C:
		resume()
		var decided bool
		var applying string
		_ = a.onLoop(context.Background(), func() {
			a.dropWaiter(cardID, wait)
			card, ok := a.State.Card(cardID)
			switch {
			case ok && card.Running() && continueWaits(a.State, card):
				applying = a.continueWords(card)
			case ok && card.Running():
				applying = a.applyingAnswer(card, false)
			case ok && !card.Open():
				decided = true
			case ok && wroteUntold(card):
				decided = true
			case away:
				a.apply(a.now(), core.CallerAway{CardID: cardID})
			}
		})
		switch {
		case applying != "":
			return applying, nil
		case decided:
		case away:
			return awayAnswer, nil
		default:
			return heartbeatAnswer, nil
		}
	case <-ctx.Done():
		_ = a.onLoop(context.Background(), func() { a.dropWaiter(cardID, wait) })
		return nil, ctx.Err()
	case <-a.closing.Done():
		return nil, errClosing
	}
	var answer any
	if err := a.onLoop(ctx, func() { answer = a.answerWoken(cardID) }); err != nil {
		return nil, err
	}
	return answer, nil
}

const heartbeatAnswer = "Still waiting for the user's decision on the approval card. Call request_approval again."

func wroteUntold(card core.ApprovalCard) bool {
	return card.Open() && !card.UserWrote.IsZero() && !card.UserWrote.Equal(card.WroteTold)
}

func (a *App) answerWoken(id core.ID) any {
	card, ok := a.State.Card(id)
	switch {
	case ok && wroteUntold(card):
		a.apply(a.now(), core.CallerTold{CardID: id, UserWrote: card.UserWrote})
		card, _ = a.State.Card(id)
		return a.userWroteAnswer(card)
	case ok && card.PullUntold():
		a.apply(a.now(), core.ShipPullTold{CardID: id, Resolving: true})
		card, _ = a.State.Card(id)
		return a.pullAnswer(card)
	case ok && card.Open():
		return heartbeatAnswer
	case ok && card.Running() && continueWaits(a.State, card):
		return a.continueWords(card)
	case ok && card.Running():
		return a.applyingAnswer(card, true)
	}
	return a.deliverCard(id)
}

func (a *App) applyingAnswer(card core.ApprovalCard, wrote bool) string {
	where, _ := a.State.ApplyingWords(card, a.now())
	if wrote {
		return "approved; bento is applying it: " + where + ". Nothing waits on the user. The user wrote to you while it applies: read their message. " +
			"You can't stop a card that applies; its Cancel is on the card, for the user: say so if they ask you to stop it. Call request_approval to wait for the results."
	}
	return "approved; bento is applying it: " + where + ". Nothing waits on the user. " + heartbeatApplying
}

const heartbeatApplying = "Call request_approval again for the results."

const awayAnswer = "The user is away. End your turn now, without waiting in request_approval: their decision on the approval card comes to you as a message when they make it."

type cardAnswer struct {
	Decision         string       `json:"decision"`
	Proposal         int          `json:"proposal"`
	Results          []itemResult `json:"results,omitempty"`
	Edits            []itemEdit   `json:"edits,omitempty"`
	UserChanged      []string     `json:"user_changed,omitempty"`
	Note             string       `json:"note,omitempty"`
	Suggestions      []itemNote   `json:"suggestions,omitempty"`
	Comments         string       `json:"comments,omitempty"`
	Card             []itemAsLeft `json:"card,omitempty"`
	NotExplained     []string     `json:"left_out_not_explained,omitempty"`
	NotExplainedMore int          `json:"left_out_not_explained_more,omitempty"`
	Failed           *failedOut   `json:"failed,omitempty"`
	Next             string       `json:"next"`
}

type failedOut struct {
	Row        string   `json:"row"`
	Change     string   `json:"change"`
	Of         string   `json:"of"`
	Error      string   `json:"error"`
	Facts      string   `json:"facts,omitempty"`
	Output     string   `json:"output_tail,omitempty"`
	RetryHelps bool     `json:"retry_helps"`
	StageAgain string   `json:"stage_again,omitempty"`
	Done       []string `json:"done_and_stays_done,omitempty"`
	NotRun     []string `json:"not_run,omitempty"`
}

func failedOutputTold(out string) string {
	why := said.Why(out)
	lines := []string{}
	if why != "" {
		lines = append(lines, why)
	}
	for _, l := range strings.Split(said.Tail(out, failedOutputLines), "\n") {
		if l != "" && (why == "" || !strings.Contains(l, why)) {
			lines = append(lines, l)
		}
	}
	return said.Scrub(strings.Join(lines, "\n"))
}

const failedOutputLines = 8

type itemResult struct {
	Change      string            `json:"change"`
	Result      string            `json:"result"`
	Error       string            `json:"error,omitempty"`
	Note        string            `json:"note,omitempty"`
	Made        map[string]string `json:"made,omitempty"`
	AddedByUser bool              `json:"added_by_user,omitempty"`
	Output      string            `json:"output,omitempty"`
}

type itemEdit struct {
	Change   string `json:"change"`
	Field    string `json:"field"`
	Proposed string `json:"you_proposed"`
	Approved string `json:"user_approved"`
}

type itemNote struct {
	Change string `json:"change"`
	Text   string `json:"text"`
}

type itemAsLeft struct {
	Change      string            `json:"change"`
	Ticked      bool              `json:"ticked"`
	Params      map[string]string `json:"params,omitempty"`
	Edited      []string          `json:"edited_by_user,omitempty"`
	AddedByUser bool              `json:"added_by_user,omitempty"`
}

const reviseNext = "Answer each of the user's notes first, in your reply: what you change, or why nothing changes (they read it while the card waits). " +
	"Then stage what changes (with refs; what the user edited stays) and call request_approval with rows and summary; with nothing to change, call it with summary alone."

const conciergeReviseNext = "Stage what the user's notes change (with refs; what the user edited stays), then call request_approval with rows and summary; with nothing to change, call it with summary alone. " +
	"Then end your turn with your message, the last text you write: an answer to each of their notes, what you changed or why nothing changes, and as its last line, in bold, what they press."

func (a *App) deliverCard(id core.ID) any {
	card, ok := a.State.Card(id)
	if !ok {
		return "The approval card is gone."
	}
	out := cardAnswer{Decision: "approved", Proposal: card.Proposal, Next: "Tell the user the results, briefly."}
	for _, r := range card.ShipRolledBackOf() {
		out.UserChanged = append(out.UserChanged, r.AgentWords())
	}
	named, rest := cutLeftOut(card.LeaveOut)
	for _, l := range named {
		if l.Why == "" {
			out.NotExplained = append(out.NotExplained, l.Path)
		}
	}
	out.NotExplainedMore = unexplained(rest)
	switch card.State {
	case core.CardRejected:
		out.Decision, out.Next = "rejected", "The user discarded your proposal: nothing was changed. They may say why in chat; ask them before proposing it again."
	case core.CardWithdrawn:
		out.Decision, out.Next = "withdrawn", "The card was withdrawn: nothing was changed."
		if card.Note != "" {
			out.Next = "The card was withdrawn (" + card.Note + "): nothing was changed."
		}
	case core.CardRevising:
		out.Decision, out.Note = "revise", card.Note
		out.Next = reviseNext
		if card.Caller == core.CallerConcierge {
			out.Next = conciergeReviseNext
		}
		out.Comments = a.cardComments(card)
		for _, it := range card.Items {
			if it.Suggestion != "" {
				out.Suggestions = append(out.Suggestions, itemNote{Change: it.Title, Text: it.Suggestion})
			}
			left := itemAsLeft{Change: it.Title, AddedByUser: it.ByUser, Ticked: !it.Off, Params: it.Params}
			for _, k := range sortedKeys(it.Proposed) {
				left.Edited = append(left.Edited, k)
			}
			out.Card = append(out.Card, left)
		}
	}
	if next, ok := a.approvedStep(card); ok {
		out.Next = next
	}
	if words, ok := card.FailedWords(); ok && card.State == core.CardDone {
		f, _ := card.Failed()
		out.Next = words
		out.Failed = &failedOut{Row: f.Item.CallerRef(), Change: f.Item.Title, Of: fmt.Sprintf("%d of %d", f.N, f.Of), Error: f.Item.Error,
			Facts: f.Item.FailFacts, Output: failedOutputTold(f.Item.Output), RetryHelps: !f.Item.NoRetry, StageAgain: f.Item.StageAgain, Done: f.Done, NotRun: f.NotRun}
	}
	if stopped, _, _, ok := card.Stopped(); ok {
		n, of := card.StepNumber(stopped.ID), card.ShipSteps()
		what := "the user cancelled " + core.RowNoun(stopped)
		if stopped.Result == core.ResultDone {
			what = "the user cancelled after " + core.RowNoun(stopped) + ", which ran to its end"
		}
		out.Next = fmt.Sprintf("Applying stopped at row %d of %d: %s. The rows after it did not run; the user can Retry From Here on the card. Tell them the results, briefly.", n, of, what)
	}
	if card.GaveShow && card.State == core.CardDone {
		out.Next = showGivenWords + " " + out.Next
	}
	if next, ok := a.folderReadNext(card); ok {
		out.Next = next
	}
	if card.State != core.CardRevising {
		for _, it := range card.Items {
			r := itemResult{Change: it.Title, AddedByUser: it.ByUser, Result: string(it.Result), Error: it.Error, Note: it.Note, Made: it.Out}
			if core.IsCommand(it) {
				r.Output = it.Output
			}
			switch it.Result {
			case core.ResultRejected:
				r.Result = "unticked by the user"
				if card.State == core.CardRejected {
					r.Result = "discarded by the user"
				} else if it.Kind == core.KindFolderRead && it.Problem != "" {
					r.Result, r.Error = "not allowed", it.Problem
				}
			case core.ResultNotRun:
				r.Result, r.Error = "not run", it.Error
			case core.ResultCancelled:
				r.Result = "cancelled by the user"
			case core.ResultSkipped:
				r.Result = "skipped by the user"
				if !strings.HasPrefix(it.Error, "skipped by you: ") {
					r.Error = it.Error
				}
			}
			out.Results = append(out.Results, r)
			for _, k := range sortedKeys(it.Proposed) {
				out.Edits = append(out.Edits, itemEdit{Change: it.Title, Field: k, Proposed: it.Proposed[k], Approved: it.Param(k)})
			}
		}
	}
	a.apply(a.now(), core.CardDelivered{CardID: id})
	if reopen := a.afterDelivery[id]; reopen != nil {
		delete(a.afterDelivery, id)
		reopen()
	}
	return out
}

func (a *App) cardComments(card core.ApprovalCard) string {
	if len(card.Threads) == 0 {
		return ""
	}
	return a.State.RenderOutboxItem(core.OutboxItem{WorktreeID: card.WorktreeID, ThreadIDs: card.Threads})
}

func sortedKeys(m map[string]string) []string { return slices.Sorted(maps.Keys(m)) }

func jsonList(raw string) any {
	var v []any
	_ = json.Unmarshal([]byte(raw), &v)
	return v
}

func (a *App) describeEdited(now time.Time, ev core.ApprovalItemEdited) {
	card, ok := a.State.Card(ev.CardID)
	if !ok || !card.Open() {
		return
	}
	it, ok := card.Item(ev.ItemID)
	if !ok {
		return
	}
	if it.Kind.Ships() && it.Step != nil {
		a.describeShipEdited(now, card, it)
		return
	}
	if core.GitToolKind(it.Kind) {
		problem := ""
		if slices.Contains(it.Editable, core.GitParamMessage) && strings.TrimSpace(it.Param(core.GitParamMessage)) == "" {
			problem = "the commit needs a message"
		}
		a.apply(now, core.DescribeApprovalItem{CardID: card.ID, ItemID: it.ID, Title: it.Title, Detail: it.Detail, Problem: problem})
		return
	}
	if it.Kind == core.KindRequestReview {
		logins := core.ReviewersOf(it)
		problem := ""
		if len(logins) == 0 {
			problem = "name a reviewer to ask"
		}
		a.apply(now, core.DescribeApprovalItem{CardID: card.ID, ItemID: it.ID, Title: core.RequestReviewTitle(logins), Detail: it.Detail, Problem: problem})
		return
	}
	if it.Kind == core.KindUpdateIssue || it.Kind == core.KindOpenIssue {
		title := it.Title
		if it.Kind == core.KindOpenIssue && strings.TrimSpace(it.Param("title")) != "" {
			title = "Open issue: " + strings.TrimSpace(it.Param("title"))
		}
		a.apply(now, core.DescribeApprovalItem{CardID: card.ID, ItemID: it.ID, Title: title, Detail: it.Detail, Problem: describeIssueEdited(it)})
		return
	}
	if it.Kind == core.KindReply || it.Kind == core.KindComment || it.Kind == core.KindReview {
		a.apply(now, core.DescribeApprovalItem{CardID: card.ID, ItemID: it.ID, Title: it.Title, Detail: it.Detail, Problem: describeCommentEdited(it)})
		return
	}
	if it.Kind == core.KindMCPCall {
		detail, _ := argsInFull(argsOf(it))
		a.apply(now, core.DescribeApprovalItem{CardID: card.ID, ItemID: it.ID, Title: it.Title, Detail: detail})
		return
	}
	if it.Kind == core.KindCreateWorktree && !core.NoAgent(it) && core.NeedsFirstMessage(it.Params) {
		a.apply(now, core.DescribeApprovalItem{CardID: card.ID, ItemID: it.ID, Title: it.Title, Detail: it.Detail,
			Problem: core.FirstMessageMissing(cmp.Or(it.Param(core.ParamAgentName), string(core.AgentClaude)))})
		return
	}
	if core.ProposesSpace(it) {
		a.describeProposedSpace(now, card, it)
		return
	}
	if it.Kind == core.KindFolderRead {
		a.lookAtReadFolder(now, card, it)
		return
	}
	m := make(map[string]any, len(it.Params))
	for k, v := range it.Params {
		m[k] = v
	}
	if raw, ok := it.Params["paths"]; ok && it.Kind == core.KindMoveChanges {
		m["paths"] = jsonList(raw)
	}
	if raw := it.Params[core.ParamImages]; raw != "" && it.Kind == core.KindCreateWorktree {
		m[core.ParamImages] = strings.Split(raw, "\n")
	}
	again, err := a.stageRow(a.scopeOf(card.Caller), it.Kind, m)
	if err != nil {
		a.apply(now, core.DescribeApprovalItem{CardID: card.ID, ItemID: it.ID, Detail: it.Detail, Problem: errLine(err)})
		return
	}
	a.apply(now, core.DescribeApprovalItem{CardID: card.ID, ItemID: it.ID, Title: again.Title, Detail: again.Detail, Problem: again.Problem})
	if core.IsCommand(it) {
		a.apply(now, core.SetRowFacts{CardID: card.ID, ItemID: it.ID, Facts: it.Facts, Params: map[string]string{core.RunParamDanger: again.Param(core.RunParamDanger)}})
	}
	if core.IsPRSend(it) {
		a.apply(now, core.SetRowFacts{CardID: card.ID, ItemID: it.ID, Facts: it.Facts, Params: map[string]string{"text": again.Param("text")}})
	}
	if it.Kind == core.KindChangeSetting {
		a.apply(now, core.SetRowFacts{CardID: card.ID, ItemID: it.ID, Facts: it.Facts, Params: again.Params})
	}
	if it.Kind == core.KindUseSpace {
		if it.Param(core.UseParamPick) != "" {
			card, _ = a.State.Card(card.ID)
			a.recheckPicked(card, it.Ref)
		}
		a.checkCloneFolder(card.ID, it.ID)
	}
}

func (a *App) checkCloneFolder(cardID, itemID core.ID) {
	card, ok := a.State.Card(cardID)
	if !ok {
		return
	}
	it, ok := card.Item(itemID)
	if !ok {
		return
	}
	pick, _ := core.ParseUsePick(it.Param(core.UseParamPick))
	path := strings.TrimSpace(it.Param(core.UseParamPath))
	if !pick.Clone || path == "" {
		return
	}
	if a.folderChecks == nil {
		a.folderChecks = map[core.ID]int{}
	}
	a.folderChecks[itemID]++
	gen, dir := a.folderChecks[itemID], expandPath(a.Files, path)
	a.background(func() {
		_, err := a.Files.Stat(dir)
		taken := err == nil
		a.post(func() {
			if a.folderChecks[itemID] != gen || !taken {
				return
			}
			card, ok := a.State.Card(cardID)
			if !ok || !card.Open() {
				return
			}
			it, ok := card.Item(itemID)
			if !ok || strings.TrimSpace(it.Param(core.UseParamPath)) != path {
				return
			}
			a.apply(a.now(), core.DescribeApprovalItem{CardID: cardID, ItemID: itemID, Title: it.Title, Detail: it.Detail, Problem: core.FolderTaken(path, false)})
		})
	})
}

func (a *App) recheckPicked(card core.ApprovalCard, useRef string) {
	token := a.currentToken()
	a.pulls.mu.Lock()
	viewer := a.pulls.auth.Login
	a.pulls.mu.Unlock()
	sc := a.scopeOf(card.Caller)
	for _, it := range card.Items {
		if it.Kind != core.KindCreateWorktree || !slices.ContainsFunc(it.Needs, func(n core.RowNeed) bool { return n.Ref == useRef }) {
			continue
		}
		m := make(map[string]any, len(it.Params))
		for k, v := range it.Params {
			m[k] = v
		}
		var read []any
		for _, r := range strings.Split(it.Params[core.ParamRead], ",") {
			if r = strings.TrimSpace(r); r != "" {
				read = append(read, r)
			}
		}
		m[core.ParamRead] = read
		seen := a.preflightSnapshot(sc, m)
		if seen == nil {
			continue
		}
		if a.pickChecks == nil {
			a.pickChecks = map[core.ID]int{}
		}
		a.pickChecks[it.ID]++
		gen, cardID, itemID, s := a.pickChecks[it.ID], card.ID, it.ID, *seen
		a.background(func() {
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			r := a.preflight(ctx, token, viewer, s)
			a.post(func() {
				if a.pickChecks[itemID] != gen {
					return
				}
				params := map[string]string{core.ParamFacts: ""}
				for k, v := range r.params {
					params[k] = v
				}
				if c, ok := a.State.Card(cardID); ok && c.Open() {
					a.apply(a.now(), core.SetRowFacts{CardID: cardID, ItemID: itemID, Facts: r.facts, Params: params})
				}
			})
		})
	}
}

const showGivenWords = "The user also allowed you to show commits and pull requests in background tabs without asking, until they close your tab: " +
	"an open_tabs call whose items are all commits or pull requests without open runs at once, with no card; anything else still asks."
