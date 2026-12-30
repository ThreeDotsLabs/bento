package core

import (
	"slices"
	"strings"
	"time"
)

const TaskBackFor = 8 * time.Second

func taskSpan(draft, task string) (from, to int, ok bool) {
	const gap = "\n\n"
	if task = strings.TrimSpace(task); task == "" {
		return 0, 0, false
	}
	for at := 0; ; {
		i := strings.Index(draft[at:], task)
		if i < 0 {
			return 0, 0, false
		}
		from, to = at+i, at+i+len(task)
		before, after := draft[:from], draft[to:]
		if (strings.TrimSpace(before) == "" || strings.HasSuffix(before, gap)) && (strings.TrimSpace(after) == "" || strings.HasPrefix(after, gap)) {
			return from, to, true
		}
		at = from + 1
	}
}

func DraftHas(draft, task string) bool {
	_, _, ok := taskSpan(draft, task)
	return ok
}

func (sp *Space) DraftHolds(task string) bool {
	return DraftHas(sp.TaskDraft, task)
}

func (a *applier) tasksToDraft(match func(Agent) bool) {
	for _, ag := range a.s.Agents {
		if !match(ag) {
			continue
		}
		for _, it := range ag.Outbox {
			if it.isTask() {
				a.taskToDraft(ag.SpaceID, it)
			}
		}
	}
}

func (a *applier) waitedFor(match func(Agent) bool) (items []OutboxItem) {
	for _, ag := range a.s.Agents {
		if match(ag) {
			items = append(items, ag.Outbox...)
		}
	}
	return items
}

func (it *OutboxItem) isTask() bool {
	return it.FirstTask && !it.Resume && strings.TrimSpace(it.Text) != ""
}

func (a *applier) taskToDraft(space ID, it OutboxItem) bool {
	sp := a.s.space(space)
	if sp == nil {
		return false
	}
	if sp.DraftHolds(it.Text) {
		return true
	}
	text, images := it.Text, it.Images
	if strings.TrimSpace(sp.TaskDraft) != "" {
		text, images = JoinPrompts(text, images, sp.TaskDraft, sp.TaskDraftImages)
	}
	sp.TaskDraft, sp.TaskDraftImages, sp.TaskDraftAt = text, ImagesIn(text, images), a.now
	return true
}

func movesAway(p *Pane) bool {
	pc := p.ContinueNext
	return pc != nil && pc.Goes && !pc.Fork && (pc.Starting || pc.Moves)
}

func staysWith(t *Tab, paneID ID) bool {
	return slices.ContainsFunc(t.Panes, func(p Pane) bool { return p.ID == paneID && movesAway(&p) })
}
