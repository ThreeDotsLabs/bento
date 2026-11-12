package core

import (
	"slices"
)

const ShipMovedWhy = "bento now shows each commit as a step of its own and could not read this proposal's commit: stage it again with commit, push and open_pr, then request_approval"

func (s *State) upgradeCommitSteps() {
	for ci := range s.Approvals {
		card := &s.Approvals[ci]
		live := card.Open() || card.State == CardRevising || card.State == CardInterrupted || card.State == CardApplying
		i := card.itemByRef(RefCommit)
		if !live || i < 0 {
			continue
		}
		it := &card.Items[i]
		if it.Kind != KindCommit || it.Step == nil {
			continue
		}
		if _, moved := it.Params[ParamMessage]; moved {
			continue
		}
		step := *it.Step
		message := step.Message
		_, wt := s.worktree(step.Worktree)
		switch {
		case it.Result == ResultDone:
		case wt != nil && wt.Changes.From == card.ID:
			ch := &wt.Changes
			step.Pins, step.Unticked, message = sortedPins(ch.Pinned), slices.Clone(ch.Unticked), ch.Message
			ch.Pinned, ch.From, ch.By, ch.ProposedMessage, ch.UserPinned = nil, "", "", "", false
			ch.Unticked, ch.UntickedHunks, ch.Message = nil, nil, ""
		case wt != nil && wt.Changes.Offer != nil && wt.Changes.Offer.From == card.ID:
			step.Pins, message = sortedPins(wt.Changes.Offer.Pinned), wt.Changes.Offer.Message
			wt.Changes.Offer = nil
		case len(step.Files) > 0 && len(step.Pins) == 0:
			s.withdrawMoved(card)
			continue
		}
		it.Facts = slices.DeleteFunc(it.Facts, func(f RowFact) bool { return f.Kind == FactDraftOffer })
		if it.Problem != "" && wt != nil && wt.Changes.Offer == nil {
			it.Problem = ""
		}
		if it.Params == nil {
			it.Params = map[string]string{}
		}
		it.Params[ParamMessage] = message
		it.Editable = add(it.Editable, ParamMessage)
		if p := card.itemByRef(RefPush); p >= 0 && card.Items[p].Step != nil && len(step.Commits) > 0 {
			push := &card.Items[p]
			ps := *push.Step
			ps.Commits, ps.CommitsBase, ps.CommitsOn = step.Commits, step.CommitsBase, step.CommitsOn
			push.Step = &ps
			for _, c := range step.Commits {
				key := RewordKey(c.OID)
				if v, ok := it.Params[key]; ok {
					if push.Params == nil {
						push.Params = map[string]string{}
					}
					push.Params[key] = v
					push.Editable = add(push.Editable, key)
					delete(it.Params, key)
					it.Editable = remove(it.Editable, key)
				}
			}
			step.Commits = nil
		}
		it.Step = &step
	}
}

func (s *State) withdrawMoved(card *ApprovalCard) {
	at := Now()
	card.State, card.Decided, card.Until, card.Note = CardWithdrawn, at, at.Add(CardRejectedFor), ShipMovedWhy
	card.Delivered, card.Away = true, true
	if ag := s.agentByPane(card.Caller); ag != nil {
		ag.Outbox = append(ag.Outbox, OutboxItem{ID: s.newID("ob"), WorktreeID: ag.WorktreeID, CardID: card.ID, Created: at,
			Text: "Your approval card was withdrawn: " + ShipMovedWhy + "."})
	}
}
