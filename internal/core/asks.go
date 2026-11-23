package core

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	"time"
)

const AskedAnswer = "sent to the user: if they have a space or a repository by that name, it is on their card"

const ByHandShort = "you start it: Open New Worktree… below opens it with the prompt"

const ByHandTail = "an agent from there can't start one here. You can: Open New Worktree… opens it with the prompt filled in."

func ByHand(it ApprovalItem) bool {
	return it.Kind == KindCreateWorktree && (it.Param(ParamByHand) != "" || it.Result == ResultFailed && strings.HasSuffix(it.Error, ByHandTail))
}

const AskRowsWaiting = 3

const (
	ParamAskedFor    = "asked_for"
	ParamAskedHidden = "asked_hidden"
	ParamByHand      = "by_hand"
	ParamByHandWhy   = "by_hand_why"
	ParamAskedBy     = "asked_by"
)

type StageAsk struct {
	Caller     ID
	CallerName string
	WorktreeID ID
	Items      []ApprovalItem
	At         time.Time
}

type HandOverRow struct{ CardID, ItemID ID }

func (s *State) AskCardOf(caller ID) (ApprovalCard, bool) {
	if c := s.askCard(caller); c != nil {
		return *c, true
	}
	return ApprovalCard{}, false
}

func (s *State) askCard(caller ID) *ApprovalCard {
	for i := len(s.Approvals) - 1; i >= 0; i-- {
		if c := &s.Approvals[i]; c.Caller == caller && c.Ask && c.Open() {
			return c
		}
	}
	return nil
}

func (a *applier) stageAsk(c StageAsk) error {
	if c.Caller == "" || len(c.Items) == 0 {
		return ValidationError{"nothing to ask for"}
	}
	card := a.s.askCard(c.Caller)
	if card == nil {
		a.s.Approvals = append(a.s.Approvals, ApprovalCard{ID: a.s.newID("card"), Caller: c.Caller, CallerName: c.CallerName, WorktreeID: c.WorktreeID,
			State: CardPending, Created: c.At, Proposal: 1, Ask: true, Waiting: true, WaitingSince: c.At, Away: true})
		card = &a.s.Approvals[len(a.s.Approvals)-1]
	}
	dropped := map[string]bool{}
	kept := 0
	waiting := card.waitingRows()
	for k, it := range c.Items {
		if it.Kind != KindCreateWorktree {
			continue
		}
		dup := card.waitsFor(it) || slices.ContainsFunc(c.Items[:k], func(x ApprovalItem) bool {
			return x.Kind == KindCreateWorktree && !dropped[itemKey(x, k)] && sameTarget(x, it)
		})
		over := !dup && waiting+kept >= AskRowsWaiting
		if dup || over {
			if over {
				card.AskedMore++
			}
			dropped[itemKey(it, k)] = true
			for _, n := range it.Needs {
				dropped[n.Ref] = true
			}
			continue
		}
		kept++
	}
	for k, it := range c.Items {
		if dropped[it.RefOf()] && it.Kind != KindCreateWorktree || it.Kind == KindCreateWorktree && dropped[itemKey(it, k)] {
			continue
		}
		if it.Param(ParamByHand) != "" {
			it.TickWhy = ByHandShort
		}
		card.Items = append(card.Items, a.newItem(card, it))
	}
	if len(card.Items) == 0 {
		a.s.Approvals = slices.DeleteFunc(a.s.Approvals, func(x ApprovalCard) bool { return x.ID == card.ID })
		return nil
	}
	a.emit(ApprovalsChanged{card.ID})
	return nil
}

func itemKey(it ApprovalItem, k int) string { return "#" + strconv.Itoa(k) }

func sameTarget(a, b ApprovalItem) bool {
	if sp := a.Param("space"); sp != "" && b.Param("space") == sp {
		return true
	}
	r := strings.ToLower(a.Param(ParamSpaceRepo))
	return r != "" && strings.ToLower(b.Param(ParamSpaceRepo)) == r
}

func (c *ApprovalCard) waitsFor(it ApprovalItem) bool {
	for _, x := range c.Items {
		if x.Kind == KindCreateWorktree && x.Result == ResultPending && sameTarget(x, it) {
			return true
		}
	}
	return false
}

func (c *ApprovalCard) waitingRows() int {
	n := 0
	for _, it := range c.Items {
		if it.Kind == KindCreateWorktree && it.Result == ResultPending {
			n++
		}
	}
	return n
}

func (a *applier) handOverRow(c HandOverRow) error {
	card := a.s.card(c.CardID)
	if card == nil {
		return NotFoundError{"approval card", c.CardID}
	}
	i := slices.IndexFunc(card.Items, func(it ApprovalItem) bool { return it.ID == c.ItemID })
	if i < 0 {
		return NotFoundError{"approval item", c.ItemID}
	}
	it := &card.Items[i]
	if it.Result != ResultPending && it.Result != ResultFailed {
		return ValidationError{"the row was handled already"}
	}
	it.Result, it.Error, it.Note = ResultDone, "", "Started by you from New Worktree in "+it.Param(ParamAskedFor)
	if card.Open() && !slices.ContainsFunc(card.Items, func(x ApprovalItem) bool { return x.Result == ResultPending && !x.Off }) {
		card.State, card.Decided, card.Until, card.Delivered = CardDone, a.now, a.now.Add(CardRejectedFor), true
	}
	a.emit(ApprovalsChanged{card.ID})
	return nil
}

func (a *applier) tellAsker(card *ApprovalCard, it ApprovalItem) {
	if !card.Ask || it.Param(ParamByHand) != "" {
		return
	}
	var text string
	name := card.askedName(it)
	switch {
	case it.Kind == KindCreateWorktree && it.Result == ResultDone:
		text = "The agent you asked for in " + name + " has started, on branch " + it.Param("branch") + ". It is that space's own agent; you'll hear when it finishes."
	case it.Result == ResultFailed || it.Result == ResultCancelled:
		text = "The agent you asked for in " + name + " couldn't start."
	default:
		return
	}
	a.tellAgent(card.Caller, text)
}

func (a *applier) tellDiscarded(card *ApprovalCard) {
	var names []string
	for _, it := range card.Items {
		if it.Kind == KindCreateWorktree && it.Param(ParamAskedHidden) == "" {
			names = append(names, card.askedName(it))
		}
	}
	if len(names) == 0 {
		return
	}
	ag := a.s.agentByPane(card.Caller)
	if ag == nil {
		return
	}
	ag.Outbox = append(ag.Outbox, OutboxItem{ID: a.s.newID("ob"), WorktreeID: ag.WorktreeID, CardID: card.ID, Note: true, Created: a.now,
		Text: "The user discarded your request for an agent in " + strings.Join(names, ", ") + ": nothing started. Ask them before asking again."})
	a.emit(OutboxChanged{ag.ID})
}

func (c ApprovalCard) AskTellsDiscard() bool {
	return slices.ContainsFunc(c.Items, func(it ApprovalItem) bool {
		return it.Kind == KindCreateWorktree && it.Param(ParamAskedHidden) == ""
	})
}

func (c *ApprovalCard) askedName(it ApprovalItem) string {
	if n := it.Param(ParamAskedFor); n != "" {
		return n
	}
	for _, x := range c.Items {
		if slices.ContainsFunc(x.Needs, func(n RowNeed) bool { return n.Ref == it.RefOf() }) && x.Param(ParamAskedFor) != "" {
			return x.Param(ParamAskedFor)
		}
	}
	return cmp.Or(it.Param(UseParamRepo), it.Param(ParamSpaceRepo), it.Param("space"))
}

func (a *applier) tellAgent(pane ID, text string) {
	ag := a.s.agentByPane(pane)
	if ag == nil {
		return
	}
	ag.Outbox = append(ag.Outbox, OutboxItem{ID: a.s.newID("ob"), WorktreeID: ag.WorktreeID, Text: text, Note: true, Created: a.now})
	a.emit(OutboxChanged{ag.ID})
}

func (a *applier) closedSpaceRows(sp Space) {
	for i := range a.s.Approvals {
		card := &a.s.Approvals[i]
		if !card.Open() {
			continue
		}
		changed := false
		for j := range card.Items {
			it := &card.Items[j]
			if it.Kind == KindCreateWorktree && it.Param("space") == string(sp.ID) && it.Result == ResultPending {
				it.Problem, changed = sp.Name+" is closed", true
			}
		}
		if changed {
			a.emit(ApprovalsChanged{card.ID})
		}
	}
}

type AskedHow struct {
	WorktreeID ID
	PR         int
	URL        string
	PRWords    PRWords
}

func (a *applier) askedHow(c AskedHow) {
	sp, wt := a.s.worktreeByID(c.WorktreeID)
	if wt == nil || wt.AskedBy == "" {
		return
	}
	switch {
	case c.PR > 0:
		link := c.URL
		if link == "" {
			link = c.PRWords.Ref(c.PR)
		}
		a.tellAgent(wt.AskedBy, sp.Name+"'s agent finished: "+c.PRWords.PR()+" "+link+".")
		wt.AskedBy, wt.AskedStopped = "", false
	case !wt.AskedStopped:
		a.tellAgent(wt.AskedBy, sp.Name+"'s agent stopped without a "+c.PRWords.PR()+".")
		wt.AskedStopped = true
	}
}

func (s *State) worktreeByID(id ID) (*Space, *Worktree) {
	for i := range s.Spaces {
		for j := range s.Spaces[i].Worktrees {
			if s.Spaces[i].Worktrees[j].ID == id {
				return &s.Spaces[i], &s.Spaces[i].Worktrees[j]
			}
		}
	}
	return nil, nil
}

func (StageAsk) isCommand()    {}
func (HandOverRow) isCommand() {}
func (AskedHow) isCommand()    {}

type SetAskedBy struct{ WorktreeID, Pane ID }

func (SetAskedBy) isCommand() {}

func (a *applier) setAskedBy(c SetAskedBy) error {
	_, wt := a.s.worktreeByID(c.WorktreeID)
	if wt == nil {
		return NotFoundError{"worktree", c.WorktreeID}
	}
	wt.AskedBy, wt.AskedStopped = c.Pane, false
	return nil
}
