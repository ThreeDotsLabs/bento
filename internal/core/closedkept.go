package core

import (
	"fmt"
	"slices"
	"strings"
)

func closeParts(items []OutboxItem) (tasks, comments, rest []OutboxItem) {
	for _, it := range items {
		switch {
		case it.ownLine():
		case it.isTask():
			tasks = append(tasks, it)
		case len(it.ThreadIDs) > 0:
			comments = append(comments, it)
		default:
			rest = append(rest, it)
		}
	}
	return tasks, comments, rest
}

func commentsWords(items []OutboxItem) (words string, one bool) {
	n := 0
	for _, it := range items {
		n += len(it.ThreadIDs)
	}
	if n == 1 {
		return "the comment", true
	}
	return fmt.Sprintf("the %d comments", n), false
}

func closeWords(items []OutboxItem, back func(one bool, place string) string, with func(one bool) string) []string {
	tasks, comments, rest := closeParts(items)
	var parts []string
	if len(tasks) > 0 {
		one := len(tasks) == 1
		parts = append(parts, tasksWords(tasks)+" "+back(one, "New Worktree"))
	}
	if len(comments) > 0 {
		words, one := commentsWords(comments)
		parts = append(parts, words+" "+back(one, "the batch"))
	}
	if len(rest) > 0 {
		parts = append(parts, itemsWords(rest)+" "+with(len(rest) == 1))
	}
	return parts
}

func tasksWords(tasks []OutboxItem) string {
	if len(tasks) == 1 {
		return "your task"
	}
	return fmt.Sprintf("your %d tasks", len(tasks))
}

func goes(one bool) string {
	if one {
		return "goes"
	}
	return "go"
}

func TabCloseSays(items []OutboxItem, closes string) []string {
	return closeWords(items,
		func(one bool, place string) string { return goes(one) + " back to " + place },
		func(one bool) string { return goes(one) + " with " + closes })
}

func (a *applier) sayWent(h TabHome, title, closed string, waited []OutboxItem) {
	if a.exit != nil {
		a.exit.went = func() { a.sayWent(h, title, closed, waited) }
		a.exit.waited = waited
		return
	}
	says := closedSays(waited, "went with "+closed)
	if len(says) == 0 {
		return
	}
	_ = a.apply(AddNotice{Notice: Notice{Title: "Closed " + title, Body: h.DisplayName() + " · " + strings.Join(says, " · "), Info: true, Until: a.now.Add(TaskBackFor)}})
}

func closedSays(items []OutboxItem, went string) []string {
	return closeWords(items,
		func(one bool, place string) string {
			if one {
				return "is back in " + place
			}
			return "are back in " + place
		},
		func(bool) string { return went })
}

func TabCloseSplit(items []OutboxItem) (back, with []OutboxItem) {
	tasks, comments, rest := closeParts(items)
	return append(tasks, comments...), rest
}

func waitingWords(items []OutboxItem) (words string, one bool) {
	tasks, comments, rest := closeParts(items)
	var parts []string
	one = len(tasks)+len(rest) == 1
	if len(tasks) > 0 {
		parts = append(parts, tasksWords(tasks))
	}
	if len(comments) > 0 {
		w, single := commentsWords(comments)
		one = single && len(parts)+len(rest) == 0
		parts = append(parts, w)
	}
	if len(rest) > 0 {
		w := itemsWords(rest)
		if slices.ContainsFunc(rest, func(it OutboxItem) bool { return it.CardID == "" && !it.Late }) {
			w += " in its outbox"
		}
		parts = append(parts, w)
	}
	return joinAnd(parts), one
}

func WaitingGoesSays(items []OutboxItem, with string) string {
	words, one := waitingWords(items)
	if words == "" {
		return ""
	}
	return words + " " + goes(one) + " with " + with
}

func WaitingWentSays(items []OutboxItem) string {
	words, _ := waitingWords(items)
	if words == "" {
		return ""
	}
	return words + " went with it"
}

func (s *State) WaitingAt(panes []Pane) (items []OutboxItem) {
	for i := range panes {
		if ag := s.agentByPane(panes[i].ID); ag != nil && !movesAway(&panes[i]) {
			items = append(items, ag.Outbox...)
		}
	}
	return items
}

func (s *State) WaitingIn(wts ...Worktree) (items []OutboxItem) {
	for i := range wts {
		for j := range wts[i].Tabs {
			items = append(items, s.WaitingAt(wts[i].Tabs[j].Panes)...)
		}
	}
	return items
}

func (a *applier) commentsToBatch(match func(Agent) bool) {
	for _, ag := range a.s.Agents {
		if !match(ag) {
			continue
		}
		for _, it := range ag.Outbox {
			a.itemToBatch(it)
		}
	}
}

func (a *applier) itemToBatch(it OutboxItem) {
	if len(it.ThreadIDs) == 0 {
		return
	}
	a.backToBatch(it.WorktreeID, it.ThreadIDs)
	if _, wt := a.s.worktree(it.WorktreeID); wt != nil && wt.Review.BatchInstruction == "" {
		wt.Review.BatchInstruction = it.Instruction
	}
}

func (a *applier) keptBack(h TabHome, entry RecentTab) {
	for i := range a.s.Agents {
		if ag := &a.s.Agents[i]; entry.keptAgent(ag.PaneID) != nil {
			a.outboxBack(h, ag)
		}
	}
}

func (a *applier) outboxBack(h TabHome, ag *Agent) {
	ag.Outbox = slices.Clone(ag.Outbox)
	for i := range ag.Outbox {
		it := &ag.Outbox[i]
		switch {
		case it.isTask() && h.Space != nil:
			a.taskFromDraft(h.Space, it)
		case len(it.ThreadIDs) > 0:
			it.ThreadIDs = a.batchBack(it, ag.ID)
		}
	}
	ag.Outbox = slices.DeleteFunc(ag.Outbox, func(it OutboxItem) bool {
		return len(it.ThreadIDs) == 0 && it.Text == "" && it.CardID == ""
	})
}

func (a *applier) taskFromDraft(sp *Space, it *OutboxItem) {
	from, to, ok := taskSpan(sp.TaskDraft, it.Text)
	if !ok {
		if it.Offered == "" {
			it.Offered = OfferedUndone
		}
		it.untyped()
		return
	}
	rest := strings.TrimSpace(strings.TrimSpace(sp.TaskDraft[:from]) + "\n\n" + strings.TrimSpace(sp.TaskDraft[to:]))
	sp.TaskDraft, sp.TaskDraftImages = rest, ImagesIn(rest, sp.TaskDraftImages)
}

func (a *applier) batchBack(it *OutboxItem, agent ID) []ID {
	_, wt := a.s.worktree(it.WorktreeID)
	if wt == nil {
		return nil
	}
	var still []ID
	for i := range wt.Review.Threads {
		if t := &wt.Review.Threads[i]; t.InBatch() && slices.Contains(it.ThreadIDs, t.ID) {
			still = append(still, t.ID)
		}
	}
	if it.Instruction != "" && wt.Review.BatchInstruction == it.Instruction {
		wt.Review.BatchInstruction = ""
	}
	a.setThreadStates(it.WorktreeID, still, ThreadOutbox, agent)
	return still
}
