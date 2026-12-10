package app

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
)

type pullFailed struct {
	why       string
	said      bool
	output    string
	conflicts bool
}

func (e pullFailed) Error() string {
	if e.said {
		return e.why
	}
	return "the pull did not go through: " + e.why
}
func (e pullFailed) Is(target error) bool { return target == errPullFailed }

func (a *App) pullThenPush(now time.Time, wtID core.ID, opts pushOptions, then, failed func(now time.Time)) {
	actor := a.actor
	retry := core.ConfirmPush{WorktreeID: wtID, PullFirst: true}
	if _, wt, ok := a.worktreeOf(wtID); ok {
		if _, running := a.State.RunningUpdate(wtID); running {
			why := "An update of " + wt.DisplayName() + " runs already: wait for its balloon to end, then push again."
			if opts.ended != nil {
				opts.ended(now, gitdiff.PushResult{Err: pullFailed{why: lowerFirst(strings.TrimSuffix(why, "."))}, Output: why}, nil, opts.sha)
			} else {
				a.apply(now, core.AddNotice{Notice: core.Notice{Kind: core.PushKind, WorktreeID: wtID,
					Title: "Could not push to " + opts.target.Remote, Body: why, Retry: retry}})
			}
			failed(now)
			return
		}
	}
	onto := updateOnto{target: opts.target, retry: retry}
	a.autoUpdateOn(now, wtID, onto, opts.ended != nil, func(end updateEnd) {
		defer a.acting(actor)()
		now := a.now()
		if err := pullEndErr(end); err != nil {
			a.readOutgoing(wtID)
			if opts.ended != nil {
				opts.ended(now, gitdiff.PushResult{Err: err, Output: end.res.Output}, nil, opts.sha)
			}
			failed(now)
			return
		}
		a.makeWayForPush(now, wtID, end.res)
		next := pushOptions{forPR: opts.forPR, target: opts.target, by: opts.by, ended: opts.ended, sha: "HEAD"}
		_, wt, ok := a.worktreeOf(wtID)
		if !ok {
			a.runPush(now, wtID, next, then, failed)
			return
		}
		dir := expandHome(a.Files, wt.Path)
		a.background(func() {
			out, err := gitdiff.ReadOutgoing(context.Background(), a.gitAt(dir), opts.target)
			a.post(func() {
				defer a.acting(actor)()
				if err == nil {
					a.pushes.mu.Lock()
					e := a.pushes.get(wtID)
					e.out, e.loaded, e.err = out, true, ""
					a.pushes.mu.Unlock()
					next.sha = out.Head
				}
				a.runPush(a.now(), wtID, next, then, failed)
			})
		})
	})
}

func pullEndErr(end updateEnd) error {
	res := end.res
	switch {
	case end.err != nil:
		return pullFailed{why: end.err.Error(), conflicts: len(end.conflicts) > 0}
	case res.Err == nil:
		return nil
	case len(res.Conflicts) > 0:
		f := end.facts
		why := fmt.Sprintf("the %s of %s onto %s stopped on conflicts in %s; it is open in the worktree until they are resolved",
			f.verb(), f.branch, f.ref, strings.Join(res.Conflicts, ", "))
		if w := mergedByIDWords(f, res.Onto); w != "" {
			why += "; " + strings.TrimSuffix(w, ".")
		}
		return pullFailed{conflicts: true, why: why}
	case res.Open != "":
		return pullFailed{why: res.Err.Error()}
	case len(res.InTheWay) > 0:
		return pullFailed{why: ignoredInTheWayWords(res.InTheWay, res.InTheWayOwn, end.facts.branch, end.facts.place, end.facts.ref, res.Branch, "push again")}
	case res.Stopped == gitdiff.UpdateFetch:
		return pullFailed{said: true, output: res.Output, why: gitSentence("Could not fetch "+end.facts.ref+" before the push", res.Output, res.Err)}
	}
	return pullFailed{said: true, output: res.Output, why: gitSentence(end.facts.failed()+" before the push", res.Output, res.Err)}
}

func (a *App) makeWayForPush(now time.Time, wtID core.ID, res gitdiff.UpdateResult) {
	a.dismissUpdateNotice(now, wtID)
	a.updatesDone = slices.DeleteFunc(a.updatesDone, func(u doneUpdate) bool {
		return u.undo.WorktreeID == wtID && u.undo.Before == res.Before && u.undo.After == res.After
	})
}

func outgoingCheckKey(out gitdiff.Outgoing) string { return out.Head + "\x00" + out.RemoteHead }

func (a *App) checkOutgoing(wtID core.ID, out gitdiff.Outgoing, dir, check string) {
	a.pushes.mu.Lock()
	e := a.pushes.get(wtID)
	if out.Behind == 0 || len(out.Commits) == 0 || out.Stopped.What != "" || out.RemoteHead == "" {
		e.check, e.checkKey, e.dirty = nil, "", nil
		a.pushes.mu.Unlock()
		return
	}
	key := outgoingCheckKey(out)
	kept := e.checkKey == key && e.check != nil && e.check.Verdict != core.PullChecking
	verdict := e.check
	if !kept {
		e.check, e.checkKey = &core.PullCheck{Verdict: core.PullChecking}, key
	}
	a.pushes.mu.Unlock()
	a.background(func() {
		ctx := context.Background()
		if !kept {
			v, err := a.checkerAt(check).RebaseCheck(ctx, git.RebaseCheck{Onto: git.Oid(out.RemoteHead), Upstream: git.Oid(out.RemoteHead), Tip: git.Oid(out.Head)})
			verdict = checkVerdict(out.RemoteHead, v.Conflicts, err)
		}
		dirty := trackedChanges(ctx, a.gitAt(dir), nil)
		a.post(func() {
			a.pushes.mu.Lock()
			defer a.pushes.mu.Unlock()
			if e := a.pushes.get(wtID); e.checkKey == key {
				e.check, e.dirty = verdict, dirty
			}
		})
	})
}

func (a *App) OutgoingCheck(wtID core.ID) (*core.PullCheck, []string) {
	a.pushes.mu.Lock()
	defer a.pushes.mu.Unlock()
	e := a.pushes.get(wtID)
	return e.check, slices.Clone(e.dirty)
}

func (a *App) rejectedCheck(ctx context.Context, dir string, r git.Facts, sha string, target gitdiff.Target, incoming []gitdiff.OutCommit) *core.PullCheck {
	remote := target.Head(ctx, r)
	if len(incoming) == 0 || remote == "" || sha == "" {
		return nil
	}
	v, err := a.checkerAt(dir).RebaseCheck(ctx, git.RebaseCheck{Onto: git.Oid(remote), Upstream: git.Oid(remote), Tip: git.Oid(sha)})
	return checkVerdict(remote, v.Conflicts, err)
}

func (a *App) pushFixConflicts(wtID core.ID, upstream string) core.NoticeAction {
	a.fresh.mu.Lock()
	kept := a.fresh.wt(wtID).f
	a.fresh.mu.Unlock()
	return core.NoticeAction{Label: "Fix Conflicts with " + a.agentWord(wtID) + "…", Cmd: core.AskMergeWithAgent{WorktreeID: wtID, Rebase: true, Ref: core.PushPin(kept, upstream)}}
}
