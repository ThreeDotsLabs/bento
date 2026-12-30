package app

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
)

func rowActs(it core.ApprovalItem) string {
	switch it.Kind {
	case core.KindCreateWorktree:
		return "starts " + cmp.Or(it.Param(core.ParamAgentName), string(core.AgentClaude))
	case core.KindSendPrompt:
		return "types into the agent"
	}
	if where := it.LeavesApp(); where != "" {
		return where + " then"
	}
	return ""
}

func rowWords(it core.ApprovalItem, notes ...string) string {
	s := it.CallerRef() + " " + it.Title
	if acts := rowActs(it); acts != "" {
		notes = append([]string{acts}, notes...)
	}
	if it.ByUser {
		notes = append(notes, addedByUserWords)
	}
	if it.Off {
		notes = append(notes, "unticked: it doesn't run")
	}
	if len(notes) > 0 {
		s += " (" + strings.Join(notes, "; ") + ")"
	}
	return s
}

const addedByUserWords = "added by the user (in Settings, or on the card), not by you: it stays on your card through your next proposals; don't remove it or stage it again unless they ask"

func runOrder(items []core.ApprovalItem) string {
	parts := make([]string, len(items))
	for i, it := range items {
		parts[i] = rowWords(it)
	}
	return strings.Join(parts, "; ")
}

func nextOrder(card core.ApprovalCard) string {
	parts := make([]string, len(card.Next))
	for i, it := range card.Next {
		note := "new"
		if slices.ContainsFunc(card.Items, func(o core.ApprovalItem) bool { return o.ID == it.ID }) {
			note = "in place of " + it.CallerRef() + ": what the user edited of it stays"
		}
		parts[i] = rowWords(it, note)
	}
	return strings.Join(parts, "; ")
}

func stagedWords(before core.ApprovalCard, had bool, card core.ApprovalCard, staged int) string {
	same := had && before.ID == card.ID
	stays := ""
	if slices.ContainsFunc(card.Items, func(it core.ApprovalItem) bool { return it.ByUser }) {
		stays = ", except the rows the user added, which stay"
	}
	switch {
	case card.Revising() && !(same && before.Revising()):
		return fmt.Sprintf("Proposal %d has begun. Stage what changes, then call request_approval with rows: rows of proposal %d you don't name are dropped then%s. What the user edited stays.\n"+
			"Proposal %d, on the card now: %s.\nStaged for proposal %d: %s.",
			card.Proposal+1, card.Proposal, stays, card.Proposal, runOrder(card.Items), card.Proposal+1, nextOrder(card))
	case card.Revising():
		return fmt.Sprintf("Staged for proposal %d so far: %s.\nStage what else changes, then call request_approval with rows: rows of proposal %d you don't name are dropped then%s. What the user edited stays.",
			card.Proposal+1, nextOrder(card), card.Proposal, stays)
	case same && card.Proposal > before.Proposal:
		return fmt.Sprintf("Proposal %d replaces the last one on the approval card; what the user edited stays. On approval, in this order: %s.\nThen call request_approval.",
			card.Proposal, runOrder(card.Items))
	}
	return fmt.Sprintf("Staged %d change(s) on the approval card (%d in total). On approval, in this order: %s.\nStage anything else that belongs to this request, then call request_approval.",
		staged, len(card.Items), runOrder(card.Items))
}

const takenBackWords = "The user took back discarding your proposal; the card waits again."

type cardOut struct {
	State      string       `json:"state"`
	Proposal   int          `json:"proposal"`
	UserWrote  bool         `json:"user_wrote_to_you,omitempty"`
	TakenBack  bool         `json:"rejection_taken_back,omitempty"`
	Note       string       `json:"user_note,omitempty"`
	Summary    string       `json:"your_summary,omitempty"`
	OnApproval string       `json:"on_approval"`
	Rows       []cardRowOut `json:"rows"`
	Next       []cardRowOut `json:"your_next_proposal,omitempty"`
	Dropped    []cardRowOut `json:"dropped_rows_the_user_can_restore,omitempty"`
}

type cardRowOut struct {
	Ref         string     `json:"ref"`
	Change      string     `json:"change"`
	Detail      string     `json:"detail,omitempty"`
	Ticked      bool       `json:"ticked"`
	Unticked    string     `json:"unticked_because,omitempty"`
	Acts        string     `json:"acts,omitempty"`
	Needs       []string   `json:"needs,omitempty"`
	Fields      []fieldOut `json:"fields,omitempty"`
	Suggestion  string     `json:"user_suggestion,omitempty"`
	Problem     string     `json:"problem,omitempty"`
	Uncommitted string     `json:"uncommitted,omitempty"`
	AddedByUser string     `json:"added_by_user,omitempty"`
	Loosens     string     `json:"loosens,omitempty"`
	CloneUnread string     `json:"clone_settings_unread,omitempty"`
	Result      string     `json:"result,omitempty"`
	Error       string     `json:"error,omitempty"`
}

type fieldOut struct {
	Field        string `json:"field"`
	Text         string `json:"text"`
	EditedByUser bool   `json:"edited_by_user,omitempty"`
	YouProposed  string `json:"you_proposed,omitempty"`
}

func (a *App) cardStateWords(card core.ApprovalCard) string {
	switch card.State {
	case core.CardPending:
		switch {
		case card.Revising():
			return fmt.Sprintf("revising: your proposal %d has begun; the user sees proposal %d and can't approve it until you call request_approval", card.Proposal+1, card.Proposal)
		case !card.Waiting:
			return "preparing: you haven't called request_approval yet, and the user can already approve what is on it"
		case card.TakenBack:
			return "waiting for the user's decision: they took back discarding it"
		case len(card.ChangedAfter) > 0:
			return fmt.Sprintf("waiting for the user's decision; %s changed after proposal %d: the card names them, and approving runs proposal %d as it was, without them. If they belong in it, stage what changes and call request_approval",
				strings.Join(card.ChangedAfter, ", "), card.Proposal, card.Proposal)
		}
		return "waiting for the user's decision"
	case core.CardRevising:
		return "sent back by the user: change what they ask, stage what changes and call request_approval with rows"
	case core.CardApplying:
		where, _ := a.State.ApplyingWords(card, a.now())
		return "approved; bento is applying it: " + where + ". Nothing waits on the user"
	case core.CardInterrupted:
		return "interrupted: bento quit while it applied; the user can Continue it or Stop Here"
	case core.CardDone:
		done, failed, rejected := card.Counts()
		return fmt.Sprintf("done: %d done, %d failed or not run, %d unticked by the user", done, failed, rejected)
	case core.CardRejected:
		if card.HeldCall() {
			return "not allowed by the user: the call did not run"
		}
		return "discarded by the user: nothing was changed"
	case core.CardWithdrawn:
		if card.Note != "" {
			return "withdrawn (" + card.Note + "): nothing was changed"
		}
		return "withdrawn: nothing was changed"
	}
	return string(card.State)
}

func rowOut(s *core.State, card core.ApprovalCard, it core.ApprovalItem) cardRowOut {
	r := cardRowOut{Ref: it.CallerRef(), Change: it.Title, Detail: it.Detail, Ticked: !it.Off, Unticked: it.OffWhy,
		Acts: rowActs(it), Suggestion: it.Suggestion, Problem: it.Problem, Error: it.Error}
	if it.ByUser {
		r.AddedByUser = addedByUserWords
	}
	if ch, standing := spacesettings.ChangeOnCard(s, card, it); ch.Looser() || standing {
		r.Loosens = ch.Lets
	}
	if it.Result != core.ResultPending {
		r.Result = string(it.Result)
	}
	if why := it.Param(core.UseParamGuardUnread); why != "" && it.Kind == core.KindUseSpace && it.Param(core.UseParamGuard) == "" {
		if pick, _ := core.ParseUsePick(it.Param(core.UseParamPick)); pick.Clone {
			r.CloneUnread = core.GuardUnreadWords(why) + " " + oswords.Say(core.GuardUnreadAsks)
		}
	}
	for _, n := range it.Needs {
		if n.Met {
			continue
		}
		for _, list := range [][]core.ApprovalItem{card.Next, card.Items} {
			if j := slices.IndexFunc(list, func(o core.ApprovalItem) bool { return o.RefOf() == n.Ref }); j >= 0 {
				r.Needs = append(r.Needs, list[j].CallerRef())
				break
			}
		}
	}
	for _, key := range it.Editable {
		text, set := it.Params[key]
		proposed, edited := it.Proposed[key]
		if !set && !edited {
			continue
		}
		f := fieldOut{Field: key, Text: text}
		if edited {
			f.EditedByUser, f.YouProposed = true, proposed
		}
		r.Fields = append(r.Fields, f)
	}
	return r
}

func (a *App) cardOf(card core.ApprovalCard) cardOut {
	out := cardOut{State: a.cardStateWords(card), Proposal: max(card.Proposal, 1), Summary: card.CallerSaid, Rows: []cardRowOut{},
		UserWrote: !card.UserWrote.IsZero(), TakenBack: card.TakenBack, OnApproval: runOrder(card.Items)}
	if card.State == core.CardRevising {
		out.Note = card.Note
	}
	for _, it := range card.Items {
		r := rowOut(a.State, card, it)
		if it.Kind == core.KindRemoveWorktree && card.Open() {
			if ch, ok := a.Changes(core.ID(it.Param("worktree"))); ok && len(ch.Files) > 0 {
				files := make([]string, 0, len(ch.Files))
				for _, f := range ch.Files {
					files = append(files, f.Path)
				}
				r.Uncommitted = core.UncommittedWords(card.UncommittedAfter(it.ID, files))
			}
		}
		out.Rows = append(out.Rows, r)
	}
	for _, it := range card.Next {
		out.Next = append(out.Next, rowOut(a.State, card, it))
	}
	for _, d := range card.Dropped {
		out.Dropped = append(out.Dropped, rowOut(a.State, card, d.Item))
	}
	return out
}

func (a *App) getCard(caller core.ID) (any, error) {
	card, ok := a.State.ProposalOf(caller)
	if !ok {
		return "You have no approval card. Stage changes with bento's write tools first.", nil
	}
	out := a.cardOf(card)
	if card.TakenBack {
		a.apply(a.now(), core.CallerTold{CardID: card.ID, TakenBack: true})
	}
	return out, nil
}

func (a *App) withdrawCard(now time.Time, caller concierge.Caller, raw json.RawMessage) (any, error) {
	var args struct {
		Why string `json:"why"`
	}
	if err := decode(raw, &args); err != nil {
		return nil, err
	}
	why := strings.TrimSpace(args.Why)
	if why == "" {
		return nil, errors.New("why is required: one sentence the user reads, as \"you asked for a review instead\"")
	}
	card, ok := a.State.ProposalOf(caller.ID)
	switch {
	case !ok:
		return nil, errors.New("you have no approval card to withdraw")
	case card.Running() || card.State == core.CardInterrupted:
		return nil, errors.New("the user approved your card and bento is applying it: it can't be withdrawn; get_card says where it is")
	case !card.Open() && card.State != core.CardRevising:
		return nil, fmt.Errorf("your card was %s already: nothing to withdraw", card.State)
	}
	if err := a.Dispatch(now, core.WithdrawCard{Caller: caller.ID, Why: why, At: now, ByCaller: true}); err != nil {
		return nil, err
	}
	return fmt.Sprintf("Withdrawn: nothing on your card runs, and the user reads why: %s.", why), nil
}

const userWroteNext = "Read the user's message that follows. If it changes your proposal, stage what changes (with refs) and call request_approval with rows and summary. If it doesn't, answer them and call request_approval to wait for their decision."

type wroteAnswer struct {
	Decision string  `json:"decision"`
	Proposal int     `json:"proposal"`
	Card     cardOut `json:"card"`
	Next     string  `json:"next"`
}

func (a *App) pullAnswer(card core.ApprovalCard) any {
	it, _ := card.ItemByRef(core.RefPull)
	ag, _ := a.State.AgentForPane(card.Caller)
	return wroteAnswer{Decision: "pull_conflicts", Proposal: max(card.Proposal, 1), Card: a.cardOf(card), Next: pullConflictsNext(it, a.agentWord(ag.WorktreeID))}
}

func pullConflictsNext(it core.ApprovalItem, word string) string {
	t := it.Step.Target.Remote + "/" + it.Step.Target.Branch
	flat := flatIncoming(it.Step.Overwrites)
	var each []string
	for i, c := range flat {
		if i == 10 {
			each = append(each, fmt.Sprintf("and %d more", len(flat)-i))
			break
		}
		each = append(each, fmt.Sprintf("%s %s (%s)", c.Short, c.Subject, c.Author))
	}
	return fmt.Sprintf("%s moved while your card waited: %s arrived (newest first: %s), and git expects conflicts with your work in %s. "+
		"bento fetched them, so %s in your worktree is up to date. "+
		"To resolve them yourself: commit your uncommitted changes, git rebase %s in your worktree (it doesn't stop before a file git ignores would be written over: read git status --ignored first), resolve the conflicts, run what checks your change, then stage your steps again and call request_approval: the user sees your next proposal, and the card says you resolve them meanwhile. "+
		"update_worktree won't do this rebase: its update brings your base, and where that conflicts it stages %q, a new %s tab. "+
		"To leave them to the user instead, call request_approval as it is.",
		t, plural(len(flat), "commit", "commits"), strings.Join(each, "; "), strings.Join(it.Step.Pull.Files, ", "), t, t,
		"Fix conflicts in "+it.Step.Target.Branch+" with "+word, word)
}

func (a *App) userWroteAnswer(card core.ApprovalCard) any {
	return wroteAnswer{Decision: "user_wrote", Proposal: max(card.Proposal, 1), Card: a.cardOf(card), Next: userWroteNext}
}

func takenBackAnswer(card core.ApprovalCard) any {
	return cardAnswer{Decision: "taken_back", Proposal: max(card.Proposal, 1),
		Next: takenBackWords + " Call request_approval to wait for their decision."}
}

func actsOnRejection(ev agent.Event) bool {
	switch ev.Hook {
	case agent.HookPreToolUse, agent.HookStop, agent.HookUserPromptSubmit, agent.HookSessionEnd:
		return true
	case agent.HookPostToolUse:
		return !strings.HasSuffix(ev.ToolName, "request_approval")
	}
	return false
}
