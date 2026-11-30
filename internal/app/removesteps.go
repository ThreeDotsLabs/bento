package app

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

func removeStepName(kind string, state core.StepState, it *removeItem) string {
	switch kind {
	case core.RemoveStepCheck:
		switch state {
		case core.StepNow:
			return "Checking for uncommitted files"
		case core.StepDone:
			return "No uncommitted files"
		case core.StepFailed:
			return plural(len(it.dirty), "uncommitted file", "uncommitted files")
		}
		return "Check for uncommitted files"
	case core.RemoveStepClose:
		switch state {
		case core.StepNow:
			return "Closing " + it.closed
		case core.StepDone:
			return "Closed " + it.closed
		}
		return "Close " + it.closed
	case core.RemoveStepHook:
		if state == core.StepFailed {
			return "on-remove failed"
		}
		return "on-remove"
	case core.RemoveStepRemove:
		what := "the checkout"
		if it.deleteBranch {
			what += " and the branch"
		}
		switch state {
		case core.StepNow:
			return "Removing " + what
		case core.StepDone:
			return "Removed " + what
		case core.StepFailed:
			return "Could not remove " + what
		}
		return "Remove " + what
	}
	return kind
}

func plannedRemoveSteps(it *removeItem, tabs int, what string) []core.ProgressStep {
	it.tabs, it.closed = tabs, what
	kinds := []string{core.RemoveStepRemove}
	if tabs > 0 {
		kinds = slices.Insert(kinds, 0, core.RemoveStepClose)
	}
	if !it.force {
		kinds = slices.Insert(kinds, 0, core.RemoveStepCheck)
	}
	steps := make([]core.ProgressStep, 0, len(kinds)+1)
	for _, k := range kinds {
		steps = append(steps, it.newStep(k))
	}
	return steps
}

func (it *removeItem) newStep(kind string) core.ProgressStep {
	s := core.ProgressStep{Kind: kind, Name: removeStepName(kind, core.StepTodo, it)}
	switch kind {
	case core.RemoveStepHook:
		s.QuietAfter = core.RemoveHookQuiet
		s.QuietText = "Nothing printed for 30 s. A hook that asks a question needs a terminal."
		s.QuietAction = &core.NoticeAction{Label: "Run in Terminal", Cmd: core.RemoveInTerminal{ID: it.wt, Force: it.force, DeleteBranch: it.deleteBranch}, Quiet: true}
	case core.RemoveStepRemove:
		if it.foreground {
			s.QuietAfter = core.RemoveDeleteQuiet
			s.QuietText = "Deleting a large checkout takes a while."
		}
	}
	return s
}

func (it *removeItem) stepIndex(kind string) int {
	return slices.IndexFunc(it.steps, func(s core.ProgressStep) bool { return s.Kind == kind })
}

func (it *removeItem) running() int {
	return slices.IndexFunc(it.steps, func(s core.ProgressStep) bool { return s.State == core.StepNow })
}

func (it *removeItem) begin(kind string, at time.Time) {
	i := it.stepIndex(kind)
	if i < 0 || it.steps[i].State != core.StepTodo {
		return
	}
	if j := it.running(); j >= 0 {
		it.steps[j].State, it.steps[j].End = core.StepDone, at
		it.steps[j].Name = removeStepName(it.steps[j].Kind, core.StepDone, it)
	}
	it.steps[i].State, it.steps[i].Start = core.StepNow, at
	it.steps[i].Name = removeStepName(kind, core.StepNow, it)
}

func (it *removeItem) hookBegan(name string, at time.Time) {
	i := it.stepIndex(core.RemoveStepHook)
	if i < 0 {
		r := it.stepIndex(core.RemoveStepRemove)
		if r < 0 {
			return
		}
		if it.steps[r].State == core.StepNow {
			it.steps[r] = it.newStep(core.RemoveStepRemove)
		}
		it.steps = slices.Insert(it.steps, r, it.newStep(core.RemoveStepHook))
		i = r
		it.begin(core.RemoveStepHook, at)
	}
	it.steps[i].Sub, it.steps[i].Line, it.steps[i].Spoke = name, "", at
}

func (it *removeItem) finish(at time.Time) {
	if it.res.Err == nil {
		it.state = core.StepDone
		if i := it.running(); i >= 0 {
			it.steps[i].State, it.steps[i].End = core.StepDone, at
			it.steps[i].Name = removeStepName(it.steps[i].Kind, core.StepDone, it)
			it.steps[i].Sub = it.res.Deleted
		}
		return
	}
	it.state = core.StepFailed
	i := it.running()
	if i < 0 {
		return
	}
	s := &it.steps[i]
	s.State, s.End = core.StepFailed, at
	s.Name = removeStepName(s.Kind, core.StepFailed, it)
	switch it.stop {
	case worktree.StopCancelled:
		s.Name = "Cancelled"
		if s.Kind == core.RemoveStepHook {
			s.Name = "Cancelled in on-remove"
		}
	case worktree.StopHook:
		if it.res.ExitCode != 0 {
			s.Sub = strings.TrimPrefix(s.Sub+" · ", " · ") + fmt.Sprintf("exit %d", it.res.ExitCode)
		}
	case worktree.StopDirty:
		if !it.checked {
			s.Name = "It has uncommitted files"
		}
	case worktree.StopUnread:
		s.Name = "Could not check for uncommitted files"
	}
	it.steps = it.steps[:i+1]
}

func (it *removeItem) failure() error {
	if it.res.Err == nil {
		return nil
	}
	if it.asked != "" {
		return stepError{err: fmt.Errorf("bento asks the user first (%s): nothing is removed until they answer", it.asked),
			noRetry: true, retryWhy: "the user answers the question",
			stageAgain: "nothing: the user decides in bento's question; commit or move the files first if they should stay"}
	}
	switch it.stop {
	case worktree.StopDirty:
		e := stepError{err: errors.New("the worktree has uncommitted files; nothing was removed"),
			noRetry: true, retryWhy: "the files are still uncommitted",
			stageAgain: "commit or move the files first (a commit step, or move_changes), then the removal"}
		if len(it.res.Dirty) > 0 {
			e.facts = "uncommitted files: " + strings.Join(it.res.Dirty, ", ")
		}
		return counted(e, func(u *reportpb.Usage) { u.Worktrees.Removed.Failed++ })
	case worktree.StopUnread:
		return counted(fmt.Errorf("the worktree could not be checked for uncommitted files (%s); nothing was removed", lastGitLine(it.res.Err.Error())), func(u *reportpb.Usage) { u.Worktrees.Removed.Failed++ })
	case worktree.StopCancelled:
		return errors.New("the removal was cancelled; the checkout is still there")
	case worktree.StopHook:
		return counted(fmt.Errorf("the on-remove script failed (%s); the checkout is still there", lastGitLine(it.res.Output)), func(u *reportpb.Usage) { u.Worktrees.Removed.Failed++ })
	}
	return counted(fmt.Errorf("removing the worktree failed: %s", lastGitLine(it.res.Output)), func(u *reportpb.Usage) { u.Worktrees.Removed.Failed++ })
}

func (it *removeItem) summary() string {
	switch it.state {
	case core.StepNow:
		if i := it.running(); i >= 0 {
			s := lowerFirst(it.steps[i].Name)
			if it.steps[i].Sub != "" {
				s += " · " + it.steps[i].Sub
			}
			return s
		}
	case core.StepDone:
		switch it.res.Branch {
		case worktree.BranchDeleted:
			return "branch deleted"
		case worktree.BranchUnmerged:
			return "branch kept: not merged"
		}
		return "branch kept"
	case core.StepFailed:
		switch it.stop {
		case worktree.StopDirty:
			if len(it.dirty) > 0 {
				return plural(len(it.dirty), "uncommitted file", "uncommitted files")
			}
			return "uncommitted files"
		case worktree.StopUnread:
			return "could not be checked"
		case worktree.StopHook:
			return "on-remove failed"
		case worktree.StopCancelled:
			return "cancelled"
		}
		return "could not be removed"
	}
	return ""
}

func lowerFirst(s string) string {
	r := []rune(s)
	if len(r) > 1 && unicode.IsUpper(r[0]) && unicode.IsLower(r[1]) {
		r[0] = unicode.ToLower(r[0])
	}
	return string(r)
}

func (r *removeRun) title(verb string) string {
	if len(r.items) == 1 {
		return verb + " worktree " + r.items[0].name
	}
	return fmt.Sprintf("%s %d worktrees of %s", verb, len(r.items), r.name)
}

func (r *removeRun) steps() []core.ProgressStep {
	if len(r.items) == 1 {
		return slices.Clone(r.items[0].steps)
	}
	rows := make([]core.ProgressStep, 0, len(r.items))
	for _, it := range r.items {
		row := core.ProgressStep{Kind: string(it.wt), Name: it.name, Sub: it.summary(), State: it.state, Start: it.start, End: it.end}
		if i := it.running(); i >= 0 && it.state == core.StepNow {
			s := it.steps[i]
			row.Line, row.QuietAfter, row.QuietText, row.QuietAction = s.Line, s.QuietAfter, s.QuietText, s.QuietAction
			row.Spoke = s.Start
			if s.Spoke.After(row.Spoke) {
				row.Spoke = s.Spoke
			}
		}
		rows = append(rows, row)
	}
	return rows
}

func (r *removeRun) output() string {
	var b strings.Builder
	for _, it := range r.items {
		b.WriteString(it.output.String())
	}
	return b.String()
}

func (r *removeRun) runningNotice(n core.Notice) core.Notice {
	n.Title = r.title("Removing")
	p := &core.NoticeProgress{Running: true, Started: r.started, Opened: n.Progress.Opened, Output: r.output(), Steps: r.steps()}
	cur := r.current()
	if cur != nil {
		if i := cur.running(); i >= 0 {
			p.Line = cur.steps[i].Name
		}
	}
	waiting := slices.ContainsFunc(r.items, func(it *removeItem) bool { return it.state == core.StepTodo })
	if !r.cancelled && (cur == nil || !cur.removing || waiting) {
		p.Cancel = core.CancelRemoval{SpaceID: r.space}
	}
	n.Progress = p
	return n
}

func (r *removeRun) ended() []*removeRun {
	part := func(items ...*removeItem) *removeRun {
		return &removeRun{space: r.space, words: r.words, name: r.name, main: r.main, started: r.started, items: items}
	}
	var kept []*removeRun
	rest := part()
	for _, it := range r.items {
		if it.state == core.StepDone && it.res.Kept != "" {
			kept = append(kept, part(it))
			continue
		}
		rest.items = append(rest.items, it)
	}
	if len(r.items) < 2 || len(kept) == 0 {
		return []*removeRun{r}
	}
	if len(rest.items) == 0 {
		return kept
	}
	return append([]*removeRun{rest}, kept...)
}

func (r *removeRun) endedNotice(n core.Notice, now time.Time) core.Notice {
	done := core.Notice{ID: n.ID, Kind: core.RemoveKind, SpaceID: r.space, Progress: &core.NoticeProgress{
		Output: r.output(), Steps: r.steps(), Started: r.started, Ended: now,
	}}
	var failed, dirty, unmerged []*removeItem
	for _, it := range r.items {
		switch {
		case it.state == core.StepFailed:
			failed = append(failed, it)
			if it.stop == worktree.StopDirty {
				dirty = append(dirty, it)
			}
		case it.res.Branch == worktree.BranchUnmerged:
			unmerged = append(unmerged, it)
		}
	}
	if len(unmerged) == 1 {
		done.Actions = append(done.Actions, core.NoticeAction{Label: "Delete Branch", Cmd: core.DeleteBranch{SpaceID: r.space, Branch: unmerged[0].branch}, Danger: true})
	}
	ids := func(items []*removeItem) []core.ID {
		out := make([]core.ID, 0, len(items))
		for _, it := range items {
			out = append(out, it.wt)
		}
		return out
	}
	switch {
	case len(failed) == 0:
		done.Title, done.Info = r.title("Removed"), true
		done.Body = r.removedBody()
		if len(unmerged) == 0 {
			done.Until = now.Add(DoneRemovalFor)
		}
		if len(r.items) == 1 && r.items[0].res.Kept != "" {
			it := r.items[0]
			done.Body = fmt.Sprintf("Merged into %s, nothing uncommitted. The branch is kept.", it.base)
			if it.confirmed && !it.merged {
				done.Body = "Nothing uncommitted. Its commits stay on the branch " + it.branch + "."
			}
			if it.merged {
				done.Body = "Its " + r.words.PR + " merged, nothing uncommitted. The branch is kept."
				if pr, ok := strings.CutPrefix(it.by, "with "); ok {
					done.Title = fmt.Sprintf("Removed %s: %s merged", it.name, pr)
				}
			}
			done.Actions = []core.NoticeAction{{Label: "Undo", Cmd: core.UndoRemove{ID: it.wt}}}
			if it.orClose != "" {
				agent := cmp.Or(it.agent, "claude")
				done.Title = fmt.Sprintf("Closed %s with its worktree %s", agent, it.name)
				done.Body = fmt.Sprintf("Nothing was said to %s there. Undo brings both back; the branch %s goes once Undo is over.", agent, it.branch)
				break
			}
			if it.branch == it.base {
				done.Body = "Nothing uncommitted. The branch is kept."
			} else if it.branch != "" && it.branch != "HEAD" {
				done.Actions = append(done.Actions, core.NoticeAction{Label: "Delete the Branch Too", Cmd: core.DeleteBranch{SpaceID: r.space, Branch: it.branch}, Quiet: true})
			}
		}
	case len(r.items) == 1:
		r.failedNotice(&done, failed[0])
	default:
		done.Title = fmt.Sprintf("Removed %d of %d worktrees of %s", len(r.items)-len(failed), len(r.items), r.name)
		if len(failed) == len(r.items) {
			done.Title = fmt.Sprintf("Could not remove %d worktrees of %s", len(failed), r.name)
		}
		first := failed[0]
		if len(dirty) > 0 {
			done.Actions = append(done.Actions, core.NoticeAction{Label: "Remove Anyway", Cmd: core.RemoveWorktrees{IDs: ids(dirty), Force: true, DeleteBranch: dirty[0].deleteBranch}, Danger: true})
		}
		done.Retry = core.RemoveWorktrees{IDs: ids(failed), Force: first.force, DeleteBranch: first.deleteBranch}
	}
	return done
}

func (r *removeRun) removedBody() string {
	background := false
	var deleted, kept, unmerged []string
	for _, it := range r.items {
		background = background || it.res.Background
		if it.branch == "" || it.branch == "HEAD" {
			continue
		}
		switch it.res.Branch {
		case worktree.BranchDeleted:
			deleted = append(deleted, it.branch)
		case worktree.BranchUnmerged:
			unmerged = append(unmerged, it.branch)
		default:
			kept = append(kept, it.branch)
		}
	}
	var parts []string
	say := func(names []string, one, many string) {
		switch len(names) {
		case 0:
		case 1:
			parts = append(parts, fmt.Sprintf(one, names[0]))
		default:
			parts = append(parts, fmt.Sprintf(many, strings.Join(names, ", ")))
		}
	}
	say(deleted, "Branch %s deleted.", "Branches deleted: %s.")
	say(kept, "Branch %s kept.", "Branches kept: %s.")
	say(unmerged, "Branch %s kept: it is not merged.", "Kept, because they are not merged: %s.")
	switch {
	case len(r.items) == 1 && r.items[0].res.Deleted != "":
		parts = append(parts, r.items[0].res.Deleted+" deleted.")
	case background && len(r.items) == 1:
		parts = append(parts, "Its files are being deleted in the background.")
	case background:
		parts = append(parts, "The files are being deleted in the background.")
	}
	return strings.Join(parts, " ")
}

const dirtyRowsShown = 5

func dirtyRows(files []string) []core.NoticeRow {
	var rows []core.NoticeRow
	for i, f := range files {
		if i == dirtyRowsShown {
			rows = append(rows, core.NoticeRow{Kind: "And", Value: plural(len(files)-i, "more file", "more files")})
			break
		}
		rows = append(rows, core.NoticeRow{Kind: "Uncommitted", Value: f, Mono: true})
	}
	return rows
}

func (r *removeRun) failedNotice(done *core.Notice, it *removeItem) {
	again := core.RemoveWorktrees{IDs: []core.ID{it.wt}, Force: it.force, DeleteBranch: it.deleteBranch, NoHooks: it.noHooks}
	terminal := core.RemoveInTerminal{ID: it.wt, Force: it.force, DeleteBranch: it.deleteBranch}
	noHooks := again
	noHooks.NoHooks = true
	left := "The checkout is still there."
	switch {
	case it.tabs == 0 || it.checked:
	case it.undoable:
		left += " Its tabs are back: agents resume their sessions."
	default:
		left += " Its " + plural(it.tabs, "tab was", "tabs were") + " closed."
	}
	done.Title, done.Body = "Could not remove worktree "+it.name, left
	done.Progress.Opened = true
	switch it.stop {
	case worktree.StopDirty:
		done.Title = it.name + " wasn't removed: uncommitted files"
		if n := len(it.dirty); n > 0 {
			done.Title = fmt.Sprintf("%s wasn't removed: %s", it.name, plural(n, "uncommitted file", "uncommitted files"))
		}
		done.Rows = dirtyRows(it.dirty)
		done.Progress.Opened = false
		if it.checked {
			done.Body = "Nothing was closed or removed."
			done.Actions = append(done.Actions, core.NoticeAction{Label: "Show Changes", Cmd: core.ShowChanges{WorktreeID: it.wt}, Plain: true})
		}
		done.Actions = append(done.Actions, core.NoticeAction{Label: "Remove Anyway…", Cmd: core.AskRemove{Ask: core.RemoveAsk{WorktreeID: it.wt, Files: slices.Clone(it.dirty),
			DeleteBranch: it.deleteBranch, BranchSet: true}}})
	case worktree.StopUnread:
		done.Title = "Could not check " + it.name + " for uncommitted files"
		if it.checked {
			done.Body = "Nothing was closed or removed."
		}
		force := again
		force.Force = true
		done.Actions = []core.NoticeAction{{Label: "Remove Anyway", Cmd: force, Danger: true}}
		done.Retry = again
	case worktree.StopHook:
		done.Actions = []core.NoticeAction{{Label: "Run in Terminal", Cmd: terminal}, {Label: "Skip Hooks", Cmd: noHooks, Plain: true}}
		done.Retry = again
	case worktree.StopCancelled:
		done.Title = "Removal cancelled"
		done.Progress.Opened = false
		done.Retry = again
	default:
		if it.res.Removing {
			done.Body = strings.Replace(left, "The checkout is still there.", "Part of the checkout may be gone.", 1)
		}
		done.Actions = []core.NoticeAction{{Label: "Run in Terminal", Cmd: terminal, Plain: true}}
		done.Retry = again
	}
}
