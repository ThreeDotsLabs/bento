package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

func (a *App) executeShip(now time.Time, it core.ApprovalItem, in map[string]string, done rowDone) {
	if it.Step == nil {
		done.onErr(errors.New("the step lost what it showed: Retry From Here after Read Again"))
		return
	}
	sp, wt, ok := a.worktreeOf(it.Step.Worktree)
	if !ok {
		done.onErr(errors.New("the worktree is gone"))
		return
	}
	if card, ok := a.cardOfItem(it.ID); ok && firstToRun(card, it.ID) {
		if id, why := a.shipRecheck(card); id != "" && a.Dispatch(now, core.RowRefused{CardID: card.ID, ItemID: id, Problem: why}) == nil {
			return
		}
	}
	switch it.Kind {
	case core.KindShipReply:
		a.shipReplies(it, in["pushed"], postDone(it, done))
	case core.KindNewBranch:
		a.shipNewBranch(wt, it, done)
	case core.KindCommit:
		a.shipCommit(now, wt, it, done)
	case core.KindPush:
		if a.recheckPush(now, wt, it, in, done) {
			return
		}
		sha := cmp.Or(in["commit"], it.Step.Sha)
		target := gitdiff.Target{Remote: cmp.Or(it.Param("remote"), it.Step.Target.Remote), Branch: cmp.Or(it.Param("branch"), it.Step.Target.Branch)}
		opts := pushOptions{sha: sha, target: target, force: it.Step.Force, lease: it.Step.RemoteHead, by: cmp.Or(wt.Changes.By, "an agent"),
			pullFirst: it.Param("pull_first") == "true" && !it.Step.Force}
		if card, ok := a.cardOfItem(it.ID); ok && hasPull(card) {
			opts.pullFirst = false
		}
		if card, ok := a.cardOfItem(it.ID); ok && card.CallerName != "" {
			opts.by = card.CallerName
		}
		if rewords := shipRewords(it); len(rewords) > 0 {
			dir, head := expandHome(a.Files, wt.Path), cmp.Or(in["commit"], it.Step.Sha)
			actor := a.actor
			a.background(func() {
				err := rewordFrom(a.gitAt(dir), head, rewords)
				sha, _ := gitdiff.Head(context.Background(), a.gitAt(dir))
				a.post(func() {
					defer a.acting(actor)()
					if err != nil {
						done.fail(err, func(u *reportpb.Usage) { u.Shipping.CommitsRewritten.Failed++ })
						return
					}
					a.countRewords(len(rewords))
					step := *it.Step
					step.Commits = nil
					it.Step = &step
					a.executeShip(a.now(), it, map[string]string{"commit": sha}, done)
				})
			})
			return
		}
		opts.ended = func(now time.Time, res gitdiff.PushResult, incoming []gitdiff.OutCommit, sha string) {
			if pf := (pullFailed{}); errors.As(res.Err, &pf) && !pf.conflicts {
				done.fail(stepError{err: res.Err, output: pf.output}, pushFailed(res))
				return
			}
			if errors.Is(res.Err, errPullFailed) {
				dir := expandHome(a.Files, wt.Path)
				a.background(func() {
					e := pullStopped(a.gitAt(dir), target, res.Err)
					a.post(func() { done.fail(e, pushFailed(res)) })
				})
				return
			}
			if res.Err == nil && it.Step.HeadRef != "" && target.Remote == it.Step.Target.Remote {
				a.apply(now, core.RecordPush{WorktreeID: wt.ID, Push: core.PushRecord{Repo: it.Step.HeadRef, Branch: target.Branch, Sha: sha}})
			}
			r := shipPushResult(res, incoming, target, sha, a.currentToken() != "")
			if r.Way == core.StopWaySignIn {
				a.recheckGitHub()
			}
			if r.Err != nil {
				r.Err = counted(r.Err, pushFailed(res))
			}
			done(r)
			if res.Rejected && !it.Step.Force {
				a.recheckRun(now, it, wt, target)
			}
		}
		a.runPush(now, wt.ID, opts, nil, nil)
	case core.KindPull:
		a.shipPull(now, wt, it, done)
	case core.KindOpenPR:
		draft, _ := strconv.ParseBool(it.Param("draft"))
		target := gitdiff.Target{Remote: cmp.Or(in["remote"], it.Step.Target.Remote), Branch: cmp.Or(in["branch"], it.Step.Target.Branch)}
		req := core.CreatePR{WorktreeID: wt.ID, Base: it.Param("base"), Title: it.Param("title"), Body: it.Param("body"), Draft: draft,
			Head: target.Branch, HeadRepoID: it.Step.HeadRepoID, Reviewers: core.Logins(it.Param("reviewers")), Attachments: core.AttachmentsOf(it)}
		if it.Param("stack") == "true" {
			if list, ok := a.PullRequests(wt.ID); ok {
				for _, pr := range list.PRs {
					if pr.HeadRef == req.Base && pr.Open() {
						req.StackOn = pr.Number
					}
				}
			}
		}
		a.createPRThen(now, req, func(number int, url, left string, err error) {
			if err != nil {
				done.onErr(err)
				return
			}
			if it.Step.BaseRef != "" {
				a.apply(a.now(), core.RecordOpenedPR{WorktreeID: wt.ID, PR: core.PRRecord{Repo: it.Step.BaseRef, Number: number}})
			}
			res := rowResult{Out: map[string]string{"pr": strconv.Itoa(number), "url": url}}
			if left != "" {
				res.Note = "opened " + it.PRWords().Ref(number) + "; " + left
			}
			done(res)
		})
	case core.KindMergeOn:
		number := it.Step.Existing
		if n, err := strconv.Atoi(in["pr"]); err == nil && n > 0 {
			number = n
		}
		w := it.PRWords()
		if number <= 0 {
			done.onErr(errors.New("no " + w.PR() + " to merge: the step that opens it did not run"))
			return
		}
		head := cmp.Or(in["pushed"], it.Step.PRHead)
		kind := core.PRAutoMerge
		word := "auto-merge enabled"
		switch core.MergeWhen(it.Param("when")) {
		case core.MergeNow:
			kind, word = core.PRMerge, "merged"
		case core.MergeReady:
		default:
			done(rowResult{Note: "left open"})
			return
		}
		a.whenPRLoaded(sp, number, func(err error) {
			if err != nil {
				done.onErr(err)
				return
			}
			if d, ok := a.PRDetail(sp.Worktrees[0].ID, number); ok && d.PR.Number == number {
				switch d.PR.State {
				case "MERGED":
					done(rowResult{Note: "merged on " + w.SiteName() + byWhom(d, "MergedEvent") + " before this ran: nothing to merge"})
					return
				case "CLOSED":
					done.onErr(fmt.Errorf("%s was closed on %s%s: reopen it there, then Retry From Here", w.Ref(number), w.SiteName(), byWhom(d, "ClosedEvent")))
					return
				}
			}
			act := core.PRAction{WorktreeID: sp.Worktrees[0].ID, Number: number, Kind: kind, Method: cmp.Or(it.Param("method"), "SQUASH"), Head: head}
			if it.MergeTextEdited() {
				act.Title, act.Body = it.Param("title"), it.Param("body")
				if it.Step.Existing == 0 {
					act.Title = strings.ReplaceAll(act.Title, "#N", "#"+strconv.Itoa(number))
				}
			}
			var merged func(err error)
			merged = func(err error) {
				if err != nil && act.Kind == core.PRAutoMerge && readyNow(err) {
					act.Kind, word = core.PRMerge, "merged"
					a.prActionThen(a.now(), act, merged)
					return
				}
				if err != nil {
					d, _ := a.PRDetail(sp.Worktrees[0].ID, number)
					dir := expandHome(a.Files, wt.Path)
					a.background(func() {
						e := mergeFailure(a.spaceWords(sp.ID), err, d, head, a.realAt(dir), it.Step.Target.Remote)
						a.post(func() { done.onErr(e) })
					})
					return
				}
				r := rowResult{Note: word, Out: map[string]string{"merge": word}}
				if d, ok := a.PRDetail(sp.Worktrees[0].ID, number); ok && d.PR.URL != "" {
					r.Out["url"] = d.PR.URL
				}
				done(r)
			}
			a.prActionThen(a.now(), act, merged)
		})
	default:
		done.onErr(fmt.Errorf("cannot run %s", it.Kind))
	}
}

func byWhom(d forge.Detail, kind string) string {
	for i := len(d.Events) - 1; i >= 0; i-- {
		if e := d.Events[i]; e.Kind == kind && e.Actor != "" {
			return " by " + e.Actor
		}
	}
	return ""
}

func firstToRun(card core.ApprovalCard, id core.ID) bool {
	for _, it := range card.Items {
		if it.ID == id {
			continue
		}
		switch it.Result {
		case core.ResultDone, core.ResultFailed, core.ResultCancelled, core.ResultRunning:
			return false
		}
	}
	return true
}

func (a *App) shipRecheck(card core.ApprovalCard) (core.ID, string) {
	for _, it := range card.Items {
		if it.Off || it.Kind != core.KindOpenPR || it.Step == nil {
			continue
		}
		list, _ := a.KnownPullRequests(it.Step.Worktree)
		if pr, ok := list.OfWork(a.shipBranch(it), it.Step.Target.Here()); ok {
			w := it.PRWords()
			return it.ID, fmt.Sprintf("%s %s is open for %s now: untick Open %s, the push updates it", w.PR(), w.Ref(pr.Number), pr.HeadRef, w.Short())
		}
	}
	return "", ""
}

func readyNow(err error) bool {
	msg := err.Error()
	return strings.Contains(msg, "clean status") || strings.Contains(msg, "unstable status") || strings.Contains(msg, "has_hooks status")
}

func (a *App) cardOfItem(id core.ID) (core.ApprovalCard, bool) {
	for _, c := range a.State.Approvals {
		if _, ok := c.Item(id); ok {
			return c, true
		}
	}
	return core.ApprovalCard{}, false
}

func (a *App) shipCommit(now time.Time, wt core.Worktree, it core.ApprovalItem, done rowDone) {
	if it.TeamCommit() {
		a.commitTeamChange(now, wt, it, done)
		return
	}
	rewords := shipRewords(it)
	reword := func(dir string) error { return rewordFrom(a.gitAt(dir), it.Step.Head, rewords) }
	if it.Step.MergeHead != "" {
		ev := core.CommitRequested{WorktreeID: wt.ID, Message: strings.TrimSpace(it.CommitMessage())}
		a.commitWith(now, ev, gitdiff.Selection{}, func(oid string, err error) {
			if err != nil {
				done.onErr(err)
				return
			}
			a.count(func(u *reportpb.Usage) { u.Shipping.CommittedFrom.ShipCard++ })
			done(rowResult{Out: map[string]string{"commit": oid}, Note: "committed as " + short(oid) + ", concluding the merge"})
		})
		return
	}
	sel := stepSelection(it)
	message := strings.TrimSpace(it.CommitMessage())
	if lost := lostFiles(it, sel); len(lost) > 0 {
		done.onErr(stepError{err: fmt.Errorf("%s couldn't be taken into the commit, so nothing was committed", listedFew(lost)), noRetry: true,
			retryWhy: "the step has nothing to commit them with", stageAgain: "the commit"})
		return
	}
	if len(sel) == 0 {
		if len(rewords) == 0 {
			done(rowResult{Note: "nothing to commit"})
			return
		}
		dir := expandHome(a.Files, wt.Path)
		actor := a.actor
		a.background(func() {
			err := reword(dir)
			sha, _ := gitdiff.Head(context.Background(), a.gitAt(dir))
			a.post(func() {
				defer a.acting(actor)()
				a.refreshChanges(wt.ID)
				a.readFreshness(wt.ID)
				if err != nil {
					done.fail(err, func(u *reportpb.Usage) { u.Shipping.CommitsRewritten.Failed++ })
					return
				}
				a.countRewords(len(rewords))
				done(rowResult{Note: "reworded " + plural(len(rewords), "commit", "commits"), Out: map[string]string{"commit": sha}})
			})
		})
		return
	}
	if message == "" {
		done.onErr(stepError{err: analytics.NewFailure("the commit has no message", func(u *reportpb.Usage) { u.Shipping.CommitFailed.NoMessage++ }), stageAgain: "the commit with a message"})
		return
	}
	ev := core.CommitRequested{WorktreeID: wt.ID, Message: message}
	listed := func(dir string) error {
		paths, err := shipUnlisted(a.gitAt(dir), sel)
		if err != nil || len(paths) == 0 {
			return err
		}
		return analytics.NewFailure(unlistedWords(paths), func(u *reportpb.Usage) { u.Shipping.CommitFailed.FilesChangedSince++ })
	}
	a.commitWith(now, ev, sel, func(oid string, err error) {
		if err != nil {
			done.onErr(err)
			return
		}
		a.count(func(u *reportpb.Usage) { u.Shipping.CommittedFrom.ShipCard++ })
		a.countRewords(len(rewords))
		if card, ok := a.cardOfItem(it.ID); ok {
			if ag, ok := a.State.AgentForPane(card.Caller); ok {
				a.apply(a.now(), core.AgentCommitted{AgentID: ag.ID, OIDs: []string{oid}, Approved: card.Decided})
			}
		}
		r := rowResult{Out: map[string]string{"commit": oid}, Note: "committed as " + short(oid)}
		if len(rewords) > 0 {
			r.Note += "; reworded " + plural(len(rewords), "commit", "commits")
		}
		a.readFreshness(wt.ID)
		done(r)
	}, listed, reword)
}

func stepSelection(it core.ApprovalItem) gitdiff.Selection {
	return pinnedSelection(it.CommitDraft())
}

func lostFiles(it core.ApprovalItem, sel gitdiff.Selection) []string {
	if it.Step == nil {
		return nil
	}
	var lost []string
	for _, p := range it.Step.Files {
		if _, ok := sel[p]; !ok && !slices.Contains(it.Step.Unticked, p) {
			lost = append(lost, p)
		}
	}
	return lost
}

func shipRewords(it core.ApprovalItem) map[string]string {
	rewords := map[string]string{}
	if it.Step == nil {
		return rewords
	}
	for _, c := range it.Step.Commits {
		if c.Pushed {
			continue
		}
		if m := strings.TrimSpace(it.Param(core.RewordKey(c.OID))); m != "" && m != strings.TrimSpace(c.Message) {
			rewords[c.OID] = m
		}
	}
	return rewords
}

func rewordFrom(g git.Repo, head string, rewords map[string]string) error {
	if len(rewords) == 0 {
		return nil
	}
	ctx := context.Background()
	now, err := gitdiff.Head(ctx, g)
	if err != nil {
		return gitRowFailed("Could not read the branch's head", err)
	}
	if head != "" && now != head {
		return stepError{err: errors.New("the branch moved since the proposal: Read Again before rewording"), noRetry: true,
			retryWhy: "the rewords are of the commits the card read", stageAgain: "the push, read on the branch as it is now"}
	}
	if _, err = gitdiff.Reword(ctx, g, now, rewords); err != nil {
		return gitRowFailed("Could not reword the commit", err)
	}
	return nil
}

func shipUnlisted(g git.Repo, sel gitdiff.Selection) ([]string, error) {
	ctx := context.Background()
	var fixed []string
	for p, fs := range sel {
		if fs.Blob != "" || fs.Gone {
			fixed = append(fixed, p)
		}
	}
	if len(fixed) == 0 {
		return nil, nil
	}
	ch, err := gitdiff.Status(ctx, g)
	if err != nil {
		return nil, err
	}
	shown := make(map[string]bool, len(ch.Files))
	for _, f := range ch.Files {
		shown[f.Path] = true
		if f.OldPath != "" {
			shown[f.OldPath] = true
		}
	}
	var check []string
	for _, p := range fixed {
		if !shown[p] {
			check = append(check, p)
		}
	}
	if len(check) == 0 {
		return nil, nil
	}
	heads, err := gitdiff.HeadBlobs(ctx, g, check)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, p := range check {
		fs := sel[p]
		head, inHead := heads[p]
		if fs.Gone && !inHead || !fs.Gone && head == fs.Blob {
			continue
		}
		out = append(out, p)
	}
	slices.Sort(out)
	return out, nil
}

func unlistedWords(paths []string) string {
	names, them := paths[0], "it"
	if len(paths) > 1 {
		names, them = strings.Join(paths[:len(paths)-1], ", ")+" and "+paths[len(paths)-1], "them"
	}
	if len(paths) > 5 {
		names = strings.Join(paths[:4], ", ") + " and " + strconv.Itoa(len(paths)-4) + " more files"
	}
	return names + " changed on disk after the proposal and the card no longer lists " + them +
		": the commit would take what was proposed unseen. Take Newer leaves " + them + " out, then Retry From Here"
}

func shipPushResult(res gitdiff.PushResult, incoming []gitdiff.OutCommit, t gitdiff.Target, sha string, signedIn bool) rowResult {
	if res.Err == nil {
		return rowResult{Out: map[string]string{"pushed": sha, "remote": t.Remote, "branch": t.Branch}}
	}
	var elsewhere pushElsewhere
	if errors.As(res.Err, &elsewhere) {
		return rowResult{Err: elsewhere}
	}
	var stopped pushStoppedError
	if errors.As(res.Err, &stopped) {
		return rowResult{Err: stopped}
	}
	if res.Secret != nil {
		p := *res.Secret
		r := stepError{err: errors.New(p.Words()), noRetry: true, retryWhy: "the secret is in commit " + p.Commit + ", and the push sends it again",
			stageAgain: "rewrite commit " + p.Commit + " without the secret in your worktree (an amend or a rebase), then the push"}.result()
		r.Out = map[string]string{"refused_commit": p.Commit, "refused_path": p.Path, "refused_line": strconv.Itoa(p.Line)}
		return r
	}
	switch {
	case res.Cancelled:
		return rowResult{Err: errors.New("the push was cancelled: " + t.String() + " did not move")}
	case res.Stale:
		return stepError{err: fmt.Errorf("the lease went stale: %s is no longer at the commit the card read", t), facts: incomingFacts(t, incoming),
			noRetry: true, retryWhy: "the lease is on the head the card read, and " + t.Remote + " moved past it",
			stageAgain: "read " + t.String() + " again and decide again: stage the forced push again only if you still mean to overwrite what arrived; pulling first would undo the overwrite"}.result()
	case res.Rejected:
		return stepError{err: fmt.Errorf("%s moved: %s not on this branch", t, plural(len(incoming), "commit", "commits")), facts: incomingFacts(t, incoming),
			noRetry: true, retryWhy: t.Remote + " moved; Retry would fail the same way",
			stageAgain: "the push with pull_first: true (bento rebases onto " + t.String() + " first), or rebase or merge onto " + t.String() + " in your worktree; then the push and the steps after it"}.result()
	case res.Stopped == gitdiff.PushHook:
		_, code, _ := hookOf(res.Err)
		return stepError{err: errors.New(hookSentence("pre-push", "the push", code, res.Output)), output: res.Output}.result()
	case res.ProtectedBranch:
		return stepError{err: errors.New(gitSentence("Could not push to "+t.Remote, res.Output, res.Err)), output: res.Output,
			noRetry: true, retryWhy: t.String() + " is protected: the same push is refused again",
			stageAgain: "the push to another branch, with a pull request into " + t.Branch}.result()
	case refusedAgain(res, t) != "":
		return stepError{err: errors.New(gitSentence(t.Remote+" refused the push", res.Output, res.Err)), output: res.Output,
			noRetry: true, retryWhy: t.Remote + "'s own check refuses the same push again until what it said is fixed"}.result()
	}
	why := gitSentence("Could not push to "+t.Remote, res.Output, res.Err)
	out := gitText(res.Output, res.Err)
	if next := pushSignInNext(out, signedIn); next != "" {
		why = strings.TrimRight(why, ".") + ". " + next
	}
	e := stepError{err: errors.New(why), output: res.Output, way: pushSignInWay(out)}
	return e.result()
}

func incomingFacts(t gitdiff.Target, incoming []gitdiff.OutCommit) string {
	if len(incoming) == 0 {
		return ""
	}
	var each []string
	for i, c := range incoming {
		if i == 10 {
			each = append(each, fmt.Sprintf("and %d more", len(incoming)-i))
			break
		}
		each = append(each, fmt.Sprintf("%s %s (%s)", c.Short, c.Subject, c.Author))
	}
	return fmt.Sprintf("%s is at %s now; the commits that arrived, newest first: %s. bento fetched them, so %s in your worktree is up to date",
		t, incoming[0].Short, strings.Join(each, "; "), t)
}

func (a *App) shipPull(now time.Time, wt core.Worktree, it core.ApprovalItem, done rowDone) {
	target := gitdiff.Target{Remote: it.Step.Target.Remote, Branch: it.Step.Target.Branch}
	dir := expandHome(a.Files, wt.Path)
	u := typedUpdate{dir: dir, how: git.Rebase, ref: target.String()}
	a.lookThenType(u, func(now time.Time, title, cmd string) { a.shipPullTyped(now, wt, it, done, target, dir, title, cmd) },
		func(_ time.Time, err error) { done(a.typedRefusedRow(wt.ID, u, err)) })
}

func (a *App) shipPullTyped(now time.Time, wt core.Worktree, it core.ApprovalItem, done rowDone, target gitdiff.Target, dir, title, cmd string) {
	a.openTaskOr(now, wt.ID, title, cmd, func(time.Time) {
		a.background(func() {
			head, err := gitdiff.Head(context.Background(), a.gitAt(dir))
			a.post(func() {
				a.readOutgoing(wt.ID)
				if err != nil {
					done.onErr(gitRowFailed("Could not read the branch's head after the pull", err))
					return
				}
				done(rowResult{Out: map[string]string{"commit": head}, Note: "pulled " + plural(len(it.Step.Overwrites), "commit", "commits") + " from " + target.String()})
			})
		})
	}, func(time.Time) {
		a.readOutgoing(wt.ID)
		a.background(func() {
			e := pullStopped(a.gitAt(dir), target, errPullFailed)
			a.post(func() { done.onErr(e) })
		})
	})
}

func (a *App) recheckRun(now time.Time, push core.ApprovalItem, wt core.Worktree, t gitdiff.Target) {
	card, ok := a.cardOfItem(push.ID)
	if !ok {
		return
	}
	cardID := card.ID
	a.apply(now, core.ShipRunMoved{CardID: cardID, ItemID: push.ID, Check: core.PullCheck{Verdict: core.PullChecking, DuringRun: true, Since: now}})
	dir := expandHome(a.Files, wt.Path)
	a.background(func() {
		ctx := context.Background()
		g := a.gitAt(dir)
		_ = gitdiff.FetchBranch(ctx, g, t)
		head, _ := gitdiff.Head(ctx, g)
		r := shipRead{git: g, target: t, branch: t.Branch, head: head}
		r.remoteHead = t.Head(ctx, g)
		r.incoming, r.rewritten, _ = gitdiff.Apart(ctx, g, t.Branch, head, r.remoteHead)
		if len(r.incoming) > 0 && !r.rewritten {
			r.pull = a.checkPull(ctx, dir, head, r.remoteHead, nil)
			r.pull.DuringRun = true
		}
		a.post(func() {
			now := a.now()
			card, ok := a.State.Card(cardID)
			if !ok || r.pull == nil {
				return
			}
			if r.pull.Verdict == core.PullConflicts {
				a.apply(now, core.ShipRunMoved{CardID: cardID, ItemID: push.ID, Check: *r.pull})
				if ag, ok := a.State.AgentForPane(card.Caller); ok {
					row := pullRow(wt, r, true, false, card.CallerName)
					a.apply(now, core.QueuePrompt{AgentID: ag.ID, Text: pullConflictsNext(row, a.agentWord(wt.ID)), At: now, ByOthers: true, Bentos: true})
				}
				return
			}
			reopen := func() {
				now := a.now()
				a.apply(now, core.ShipPullAfterRun{CardID: cardID, Pull: pullRow(wt, r, true, false, card.CallerName), At: now})
			}
			if card.CallOpen && !card.Delivered {
				if a.afterDelivery == nil {
					a.afterDelivery = map[core.ID]func(){}
				}
				a.afterDelivery[cardID] = reopen
				return
			}
			reopen()
		})
	})
}

func (a *App) pullInTerminal(now time.Time, ev core.PullInTerminalRequested) {
	if a.pullTabs == nil {
		a.pullTabs = map[core.ID]bool{}
	}
	a.pullTabs[ev.CardID] = true
	t := gitdiff.Target{Remote: ev.Target.Remote, Branch: ev.Target.Branch}
	_, wt, ok := a.worktreeOf(ev.WorktreeID)
	if !ok {
		a.openPullTab(now, ev, "", typedUpdate{how: git.Rebase, ref: t.String(), autostash: true}.line())
		return
	}
	dir := expandHome(a.Files, wt.Path)
	u := typedUpdate{dir: dir, how: git.Rebase, ref: t.String(), autostash: true}
	a.background(func() {
		ctx := context.Background()
		start, serr := gitdiff.StartOfPull(ctx, a.gitAt(dir))
		u.how = gitdiff.RebaseRunsAs(ctx, a.gitAt(dir), u.ref, u.how)
		err := a.lookBefore(ctx, a.gitAt(dir), u.ref, u.how)
		a.post(func() {
			now := a.now()
			if err != nil {
				delete(a.pullTabs, ev.CardID)
				a.apply(now, core.AddNotice{Notice: a.typedRefusedNotice(ev.WorktreeID, u, err)})
				a.pullTabCheck(ev.CardID, ev.WorktreeID)
				return
			}
			if serr == nil {
				if a.pullStarts == nil {
					a.pullStarts = map[core.ID]pullStart{}
				}
				a.pullStarts[ev.CardID] = pullStart{dir: dir, start: start}
			}
			a.openPullTab(now, ev, dir, u.line())
		})
	})
}

type pullStart struct {
	dir   string
	start gitdiff.PullStart
}

func (a *App) openPullTab(now time.Time, ev core.PullInTerminalRequested, dir, cmd string) {
	ended := func(now time.Time) {
		delete(a.pullTabs, ev.CardID)
		a.readOutgoing(ev.WorktreeID)
		a.pullTabCheck(ev.CardID, ev.WorktreeID)
	}
	a.openTaskHeld(now, ev.WorktreeID, cmp.Or(ev.Command, cmd), cmd, func(now time.Time, closeTab func()) {
		a.lookForKeptStash(ev.CardID, ev.WorktreeID, false, func(found bool) {
			ended(a.now())
			if !found {
				closeTab()
			}
		})
	}, func(now time.Time) {
		a.lookForKeptStash(ev.CardID, ev.WorktreeID, false, func(bool) { ended(a.now()) })
	})
}

func (a *App) lookForKeptStash(cardID, wtID core.ID, last bool, then func(found bool)) {
	ps, ok := a.pullStarts[cardID]
	if !ok {
		then(false)
		return
	}
	a.background(func() {
		kept, found, _ := gitdiff.KeptAutostash(context.Background(), a.gitAt(ps.dir), ps.start)
		a.post(func() {
			if _, still := a.pullStarts[cardID]; still && (found || last) {
				delete(a.pullStarts, cardID)
				if found {
					a.apply(a.now(), core.AddNotice{Notice: keptStashNotice(wtID, kept)})
				}
			}
			then(found)
		})
	})
}

func keptStashNotice(wtID core.ID, k gitdiff.KeptStash) core.Notice {
	short := string(k.Oid)
	if len(short) > 7 {
		short = short[:7]
	}
	n := core.Notice{Title: "git kept your uncommitted changes in a stash (" + short + ")", WorktreeID: wtID}
	keeps := "your changes as they were: git stash apply " + string(k.Oid) + " brings them back."
	switch c := len(k.Conflicts); {
	case c == 1:
		n.Body = "1 file has conflicts: " + k.Conflicts[0] + ". Resolve it in the tab; the stash keeps " + keeps
	case c > 1:
		n.Body = fmt.Sprintf("%d files have conflicts: %s. Resolve them in the tab; the stash keeps ", c, conflictNames(k.Conflicts)) + keeps
	default:
		n.Body = "They didn't go back on cleanly: the tab says what git did. The stash keeps " + keeps
	}
	return n
}

func (a *App) pullTabCheck(cardID, wtID core.ID) {
	if a.pullTabs[cardID] {
		return
	}
	_, wt, ok := a.worktreeOf(wtID)
	if !ok {
		return
	}
	dir := expandHome(a.Files, wt.Path)
	a.background(func() {
		ch, err := gitdiff.Status(context.Background(), a.gitAt(dir))
		open := err == nil && ch.Open == gitdiff.OpenRebase
		a.post(func() {
			if open {
				return
			}
			a.lookForKeptStash(cardID, wtID, true, func(bool) {})
			now := a.now()
			a.apply(now, core.ShipPullTabEnded{CardID: cardID})
			a.readShipAgain(now, cardID)
		})
	})
}

func pullStopped(g git.Repo, t gitdiff.Target, err error) stepError {
	e := stepError{err: err, noRetry: true, retryWhy: "the rebase onto " + t.String() + " stops at the same conflicts",
		stageAgain: "resolve the conflicts in your worktree (or abort the rebase), then the push and the steps after it"}
	var facts []string
	ch, err := gitdiff.Status(context.Background(), g)
	if files := conflicted(ch); err == nil && len(files) > 0 {
		facts = append(facts, "the rebase onto "+t.String()+" stopped on conflicts in "+strings.Join(files, ", "))
	}
	if err == nil && ch.Open == gitdiff.OpenRebase {
		facts = append(facts, "the rebase is still in progress in your worktree: finish it with git rebase --continue, or take it back with git rebase --abort")
	} else if err == nil {
		facts = append(facts, "no rebase is left in progress in your worktree")
	}
	e.facts = strings.Join(facts, "; ")
	return e
}

func (a *App) reconcileShipRead(it core.ApprovalItem) func() (rowResult, bool) {
	if it.Step == nil || (it.Kind != core.KindNewBranch && it.Kind != core.KindCommit && it.Kind != core.KindPush) {
		return nil
	}
	_, wt, ok := a.worktreeOf(it.Step.Worktree)
	if !ok {
		return nil
	}
	g := a.gitAt(expandHome(a.Files, wt.Path))
	before := rowResult{Note: "done before the quit"}
	if it.Kind == core.KindNewBranch {
		name := it.Param(core.ParamNewBranch)
		return func() (rowResult, bool) {
			h, err := g.Head(context.Background())
			before.Out = map[string]string{"new_branch": name}
			return before, err == nil && h.Branch == name
		}
	}
	if it.Kind == core.KindCommit {
		card, _ := a.cardOfItem(it.ID)
		var made []string
		for _, o := range card.Items {
			if o.ID != it.ID && o.Out["commit"] != "" {
				made = append(made, o.Out["commit"])
			}
		}
		subject := strings.TrimSpace(strings.SplitN(strings.TrimSpace(it.CommitMessage()), "\n", 2)[0])
		return func() (rowResult, bool) {
			head, err := gitdiff.Head(context.Background(), g)
			if err == nil && head != it.Step.Head && !slices.Contains(made, head) && gitdiff.CommitSubject(context.Background(), g, head) == subject {
				before.Out = map[string]string{"commit": head}
				return before, true
			}
			return rowResult{}, false
		}
	}
	t := gitdiff.Target{Remote: cmp.Or(it.Param("remote"), it.Step.Target.Remote), Branch: cmp.Or(it.Param("branch"), it.Step.Target.Branch)}
	return func() (rowResult, bool) {
		head, _ := gitdiff.Head(context.Background(), g)
		remote := t.Head(context.Background(), g)
		if remote != "" && head != "" && remote == head {
			before.Out = map[string]string{"pushed": head, "remote": t.Remote, "branch": t.Branch}
			return before, true
		}
		at := "at nothing yet"
		if remote != "" {
			at = "still at " + short(remote)
		}
		return stepError{err: fmt.Errorf("bento quit during the push · it did not land: %s is %s", t, at),
			facts: "on restart bento looked: " + t.String() + " is " + at + ", the branch at " + short(head)}.result(), true
	}
}

func (a *App) reconcileShip(it core.ApprovalItem) (rowResult, bool) {
	before := rowResult{Note: "done before the quit"}
	if it.Step == nil {
		return rowResult{}, false
	}
	switch it.Kind {
	case core.KindOpenPR:
		if pr, ok := a.openedByStep(it); ok {
			before.Out = map[string]string{"pr": strconv.Itoa(pr.Number), "url": pr.URL}
			return before, true
		}
		return rowResult{}, false
	case core.KindMergeOn, core.KindShipReply:
		return rowResult{Err: quitMidPost(it)}, true
	}
	return rowResult{}, false
}

func (a *App) shipBranch(it core.ApprovalItem) string {
	wt, _ := a.State.Worktree(it.Step.Worktree)
	return cmp.Or(it.Step.Target.Branch, wt.Branch)
}

func (a *App) openedByStep(it core.ApprovalItem) (forge.PR, bool) {
	list, _ := a.KnownPullRequests(it.Step.Worktree)
	owner := ""
	if it.Step.Target.Here() {
		owner = list.Repo.Owner
	}
	for _, pr := range list.PRs {
		if base := it.Param("base"); pr.HeadIs(a.shipBranch(it), owner) && (base == "" || pr.BaseRef == "" || pr.BaseRef == base) {
			return pr, true
		}
	}
	return forge.PR{}, false
}

func hasPull(card core.ApprovalCard) bool {
	_, ok := card.ItemByRef(core.RefPull)
	return ok
}

func (a *App) describeShipEdited(now time.Time, card core.ApprovalCard, it core.ApprovalItem) {
	d := core.DescribeApprovalItem{CardID: card.ID, ItemID: it.ID, Title: it.Title, Detail: it.Detail}
	if it.TeamCommit() {
		d.Detail = firstLine(it.CommitMessage())
		if strings.TrimSpace(it.CommitMessage()) == "" {
			d.Problem = "the commit needs a message"
		}
		a.apply(now, d)
		return
	}
	switch it.Kind {
	case core.KindNewBranch:
		a.describeNewBranch(now, card, it)
		return
	case core.KindPush:
		t := it.Param("remote") + "/" + it.Param("branch")
		d.Title = "Push to " + t
		if it.Step.Force {
			d.Title = "Force push to " + t
		}
		switch {
		case it.Param("remote") == "" || it.Param("branch") == "":
			d.Problem = "the push needs a remote and a branch"
		case it.Param("remote") != it.Step.Target.Remote || it.Param("branch") != it.Step.Target.Branch:
			a.apply(now, core.MarkCardStale{CardID: card.ID, Why: "the push goes to " + t + " now"})
		case it.Step.Moved == core.MovedRemote && !it.Step.Force && it.Param("pull_first") != "true" && !hasPull(card):
			d.Problem = movedRemoteProblem(len(it.Step.Overwrites), t)
		case it.Step.Moved == core.MovedRewritten && !it.Step.Force:
			d.Problem = "history was rewritten here: only a forced push sends it"
		}
		if it.Param("pull_first") == "true" && !it.Step.Force && !hasPull(card) {
			d.Detail = "updates from " + t + " first (your commits go on top of its new ones), then pushes"
		}
	case core.KindOpenPR:
		w := it.PRWords()
		d.Title = "Open " + w.Short() + " into " + it.Param("base") + ": " + it.Param("title")
		switch {
		case strings.TrimSpace(it.Param("title")) == "":
			d.Problem = "a " + w.PR() + " needs a title"
		case strings.TrimSpace(it.Param("base")) == "":
			d.Problem = "a " + w.PR() + " needs a base branch"
		}
		if _, err := strconv.ParseBool(cmp.Or(it.Param("draft"), "false")); err != nil {
			d.Problem = "draft is true or false"
		}
	case core.KindMergeOn:
		describeMerge(&it)
		d.Title, d.Detail, d.Problem, d.Verb = it.Title, it.Detail, it.Problem, it.Verb
		if d.Verb == "" {
			d.Verb = "Leave It Open"
		}
	case core.KindCommit:
		for _, c := range it.Step.Commits {
			if strings.TrimSpace(it.Param(core.RewordKey(c.OID))) == "" && !c.Pushed {
				d.Problem = c.Short + " needs a message"
			}
		}
		if core.IsShipCaller(card.Caller) && it.Ref == core.RefCommit {
			d.Detail = firstLine(it.CommitMessage())
			a.shipTitleFollows(now, card, it, d.Detail)
			if _, wt, ok := a.worktreeOf(it.Step.Worktree); ok {
				a.newBranchFollows(card, wt, d.Detail)
			}
		}
	case core.KindShipReply:
		for _, r := range it.ShipReplies() {
			if !r.Off && strings.TrimSpace(r.Body) == "" {
				d.Problem = r.Title + " is empty: write it, or untick it"
			}
		}
	}
	a.apply(now, d)
}

func (a *App) shipTitleFollows(now time.Time, card core.ApprovalCard, commit core.ApprovalItem, subject string) {
	pr, ok := card.ItemByRef(core.RefOpenPR)
	if !ok {
		return
	}
	drafted := cmp.Or(pr.Proposed["title"], pr.Param("title"))
	if pr.Param("title") != cmp.Or(commit.Detail, drafted) {
		return
	}
	a.apply(now, core.EditApprovalItem{CardID: card.ID, ItemID: pr.ID, Key: "title", Value: cmp.Or(subject, drafted)})
}

func (a *App) readShipAgain(now time.Time, cardID core.ID) {
	card, ok := a.State.Card(cardID)
	if !ok || !card.Open() {
		return
	}
	if _, inTab := card.PullInTab(); inTab {
		return
	}
	args := shipArgsOf(card)
	if called, ok := a.conc.shipArgs[card.ID]; ok {
		args.LeaveOut = called.LeaveOut
		if called.OpenPR != nil && args.OpenPR != nil {
			args.OpenPR.HeadRepo = called.OpenPR.HeadRepo
		}
	}
	for _, it := range card.Items {
		switch it.Kind {
		case core.KindPush:
			if args.Push != nil {
				if args.Push.Remote != it.Param("remote") && args.OpenPR != nil {
					args.OpenPR.HeadRepo = ""
				}
				args.Push.Remote, args.Push.Branch = it.Param("remote"), it.Param("branch")
			}
		case core.KindOpenPR:
			if args.OpenPR != nil {
				args.OpenPR.Base = it.Param("base")
			}
		}
	}
	sp, wt, p, ok := a.State.Pane(card.Caller)
	if core.IsShipCaller(card.Caller) {
		sp, wt, ok = a.worktreeOf(card.ShipFor())
	}
	if !ok {
		return
	}
	_ = p
	seen := shipSeen{sp: sp, wt: wt, dir: expandHome(a.Files, wt.Path), root: expandHome(a.Files, sp.Path), caller: card.Caller, by: card.CallerName,
		notSecrets: wt.Changes.NotSecrets, target: pushTarget(wt, wt.Branch), token: a.currentToken(), userEdited: slices.Clone(wt.UserEdited)}
	seen.made = slices.Clone(wt.Made)
	seen.drafts, seen.branchRow, seen.branches = draftPaths(card), branchRowOf(card), branchesOf(sp)
	if ag, ok := a.State.AgentForPane(card.Caller); ok {
		seen.edited = ag.Edited
		seen.agent = ag.ID
	}
	if args.Push != nil {
		seen.target = gitdiff.Target{Remote: cmp.Or(args.Push.Remote, seen.target.Remote), Branch: cmp.Or(args.Push.Branch, seen.target.Branch)}
	}
	if len(sp.Worktrees) > 0 {
		seen.list, seen.listed = a.PullRequests(sp.Worktrees[0].ID)
	}
	if push, ok := card.ItemByRef(core.RefPush); ok && push.Step != nil && push.Step.Arrived > 0 {
		a.apply(now, core.ShipPullChecking{CardID: cardID})
	}
	commit := args.Commit
	args.Commit, args.Comment = nil, nil
	a.background(func() {
		r, err := a.shipReads(context.Background(), seen, args)
		readAt := a.now()
		a.post(func() {
			card, ok := a.State.Card(cardID)
			if !ok || !card.Open() {
				return
			}
			if err != nil {
				a.apply(a.now(), core.MarkCardStale{CardID: cardID, Why: failWords(err)})
				return
			}
			var rows []core.ApprovalItem
			for _, it := range card.Items {
				if neverStaged(it) {
					continue
				}
				switch it.Kind {
				case core.KindNewBranch:
					if r.newBranch != nil {
						row := newBranchRow(wt, r)
						row.Params, row.Proposed, row.Problem = it.Params, it.Proposed, it.Problem
						row.Step.Target = it.Step.Target
						rows = append(rows, row)
					}
				case core.KindCommit:
					st := *it.Step
					st.Head = r.head
					if len(st.Commits) > 0 {
						st.Commits, st.CommitsBase, st.CommitsOn = shipCommitsOf(r), r.baseRef, r.target.Remote
					}
					it.Step = &st
					rows = append(rows, it)
				case core.KindPush:
					unpushed := 0
					for _, c := range r.commits {
						if !c.Pushed {
							unpushed++
						}
					}
					args.Commit = commit
					row := a.pushRow(wt, r, args, commit != nil, unpushed)
					row.Cannot = r.cannotPush
					if commit == nil {
						row.Step.LeftOut = shipLeftOut(seen, r, args, nil)
					}
					if row.Step.Moved == core.MovedRemote && r.pull != nil {
						byBento := true
						if old, ok := card.ItemByRef(core.RefPull); ok && old.Step != nil && old.Step.Pull != nil {
							byBento = old.Step.Pull.ByBento
						}
						rows = append(rows, pullRow(wt, r, byBento, false, card.CallerName))
					}
					rows = append(rows, row)
				case core.KindOpenPR:
					if core.IsShipCaller(card.Caller) && r.exists {
						continue
					}
					it.Cannot = r.cannotPR
					rows = append(rows, it)
				case core.KindMergeOn:
					if !r.cannotMerge {
						rows = append(rows, a.mergeRow(wt, r, args))
					}
				}
			}
			a.apply(a.now(), core.RefreshShipRows{CardID: cardID, Rows: rows, At: readAt})
			if card, ok := a.State.Card(cardID); ok && card.PullUntold() {
				a.wake(cardID)
			}
		})
	})
}

func neverStaged(it core.ApprovalItem) bool {
	return it.Cannot != "" && it.Step != nil && it.Step.Target == (core.PushTarget{})
}

func shipArgsOf(card core.ApprovalCard) shipArgs {
	var args shipArgs
	for _, it := range card.Items {
		if neverStaged(it) {
			switch it.Kind {
			case core.KindPush:
				args.noPush = it.Cannot
			case core.KindOpenPR:
				args.noPR = it.Cannot
			}
			args.noShort = it.CannotShort
			continue
		}
		switch it.Kind {
		case core.KindPush:
			args.Push = &struct {
				Remote         string `json:"remote"`
				Branch         string `json:"branch"`
				ForceWithLease string `json:"force_with_lease"`
			}{Remote: it.Param("remote"), Branch: it.Param("branch")}
			if it.Step != nil && it.Step.Force {
				args.Push.ForceWithLease = it.Step.RemoteHead
			}
		case core.KindOpenPR:
			draft, _ := strconv.ParseBool(it.Param("draft"))
			args.OpenPR = &openPRArg{Title: it.Param("title"), Body: it.Param("body"), Base: it.Param("base"), Draft: draft, Reviewers: core.Logins(it.Param("reviewers"))}
		case core.KindMergeOn:
			when := ""
			if it.Step != nil && it.Step.Merge != nil {
				when = string(it.Step.Merge.Asked)
			}
			args.Merge = &struct {
				When   string `json:"when"`
				Bypass bool   `json:"bypass"`
				Method string `json:"method"`
			}{When: cmp.Or(when, string(core.MergeReady)), Method: it.Param("method")}
		}
	}
	return args
}

func (a *App) pinNow(ev core.PinRequested) {
	_, wt, ok := a.worktreeOf(ev.WorktreeID)
	if !ok {
		return
	}
	dir := expandHome(a.Files, wt.Path)
	a.background(func() {
		pins, err := gitdiff.PinFiles(a.Files, context.Background(), a.gitAt(dir), dir, ev.Paths)
		a.post(func() {
			now := a.now()
			if err != nil {
				n := core.Notice{Title: "Could not read the files", WorktreeID: ev.WorktreeID}
				if isGits(err) {
					gitFailed(&n, n.Title, "", err)
				} else {
					n.Body = sentenceCase(said.Of(err))
				}
				a.apply(now, core.AddNotice{Notice: n})
				return
			}
			var files []core.PinnedFile
			for _, p := range pins {
				files = append(files, core.PinnedFile{Path: p.Path, Blob: p.Blob, Mode: p.Mode, Gone: p.Gone})
			}
			if err := a.Dispatch(now, core.PinFiles{WorktreeID: ev.WorktreeID, Files: files, Newer: ev.Newer, CardID: ev.CardID, ItemID: ev.ItemID}); err != nil {
				return
			}
		})
	})
}

func (a *App) readDiskBlobs(wtID core.ID) {
	_, wt, ok := a.worktreeOf(wtID)
	if !ok {
		return
	}
	pins := slices.Clone(wt.Changes.Pinned)
	for _, card := range a.State.OpenShipCards(wtID) {
		for _, it := range card.CommitSteps() {
			pins = append(pins, it.Step.Pins...)
		}
	}
	var paths []string
	for _, p := range pins {
		if (p.Blob != "" || p.Gone) && !slices.Contains(paths, p.Path) {
			paths = append(paths, p.Path)
		}
	}
	if len(paths) == 0 {
		return
	}
	dir := expandHome(a.Files, wt.Path)
	a.background(func() {
		disk, err := gitdiff.DiskBlobs(a.Files, context.Background(), a.gitAt(dir), dir, paths)
		if err != nil {
			return
		}
		a.post(func() { a.apply(a.now(), core.SetDiskBlobs{WorktreeID: wtID, Disk: disk}) })
	})
}

func (a *App) checkShipStale(now time.Time, wtID core.ID, head, remote string) {
	for _, card := range a.State.OpenShipCards(wtID) {
		if card.Stale == "" {
			a.checkShipCard(now, card, wtID, head, remote)
		}
	}
}

func (a *App) checkShipCard(now time.Time, card core.ApprovalCard, wtID core.ID, head, remote string) {
	if now.Sub(card.Checked) >= shipCheckedEvery {
		a.apply(now, core.ShipChecked{CardID: card.ID, At: now})
	}
	if _, inTab := card.PullInTab(); inTab {
		a.pullTabCheck(card.ID, wtID)
		return
	}
	if from := card.ShipHead(); head != "" && from != "" && head != from {
		a.commitsArrived(card, wtID, from, head)
	}
	for _, it := range card.Items {
		if it.Step == nil {
			continue
		}
		switch {
		case it.Kind == core.KindPush && it.Step.Target == wtPushTo(a, wtID) && remote != cmp.Or(it.Step.RemoteNow, it.Step.RemoteHead):
			if remote == it.Out["pushed"] || it.Result != core.ResultPending {
				continue
			}
			a.remoteMoved(card.ID, it, wtID, remote)
		}
	}
}

func (a *App) commitsArrived(card core.ApprovalCard, wtID core.ID, from, head string) {
	_, wt, ok := a.worktreeOf(wtID)
	if !ok {
		return
	}
	held := map[string]bool{}
	for _, it := range card.CommitSteps() {
		for _, p := range it.Step.Pins {
			held[p.Path] = true
		}
	}
	dir, target := expandHome(a.Files, wt.Path), pushTarget(wt, wt.Branch)
	a.background(func() {
		why := ""
		var commits []gitdiff.AgentCommit
		ctx, g := context.Background(), a.gitAt(dir)
		if !gitdiff.IsAncestor(ctx, g, from, head) {
			why = "the branch was rewritten since the proposal"
		} else {
			touched, err := gitdiff.LogPaths(ctx, g, from, head)
			if err != nil {
				return
			}
			for _, c := range touched {
				if p := slices.IndexFunc(c.Paths, func(p string) bool { return held[p] }); p >= 0 && why == "" {
					why = fmt.Sprintf("%s commits %s, which a commit step holds", c.Short, c.Paths[p])
				}
			}
			if commits, err = gitdiff.BranchCommits(ctx, g, head, from, target); err != nil {
				return
			}
		}
		a.post(func() {
			now := a.now()
			if why != "" {
				a.apply(now, core.MarkCardStale{CardID: card.ID, Why: why})
				return
			}
			_, wt, _ := a.worktreeOf(wtID)
			agent := core.ID("")
			if ag, ok := a.State.AgentForPane(card.Caller); ok {
				agent = ag.ID
			}
			var arrived []core.ShipCommit
			for _, c := range commits {
				sc := core.ShipCommit{OID: c.OID, Short: c.Short, Subject: c.Subject, Message: c.Message, Author: c.Author, Pushed: c.Pushed}
				for _, m := range wt.Made {
					if m.OID == c.OID {
						sc.By, sc.Caller = m.By, m.Agent != "" && m.Agent == agent
					}
				}
				if c.Merge() {
					sc.Merge = &core.ShipMerge{}
				}
				arrived = append(arrived, sc)
			}
			a.apply(now, core.ShipCommitsArrived{CardID: card.ID, From: from, Head: head, Commits: arrived})
		})
	})
}

func (a *App) remoteMoved(cardID core.ID, it core.ApprovalItem, wtID core.ID, remote string) {
	if remote == it.Step.RemoteHead || remote == "" {
		a.apply(a.now(), core.ShipRemoteMoved{CardID: cardID, ItemID: it.ID, Head: remote})
		return
	}
	_, wt, ok := a.worktreeOf(wtID)
	if !ok {
		return
	}
	dir, from := expandHome(a.Files, wt.Path), cmp.Or(it.Step.RemoteHead, "HEAD")
	a.background(func() {
		commits, err := gitdiff.Log(context.Background(), a.gitAt(dir), from, remote)
		if err != nil {
			return
		}
		a.post(func() {
			now := a.now()
			a.apply(now, core.ShipRemoteMoved{CardID: cardID, ItemID: it.ID, Head: remote, Arrived: len(commits)})
			if len(commits) > 0 {
				a.readShipAgain(now, cardID)
			}
		})
	})
}

const shipCheckedEvery = 30 * time.Second

func wtPushTo(a *App, wtID core.ID) core.PushTarget {
	if _, wt, ok := a.worktreeOf(wtID); ok {
		return wt.PushTo()
	}
	return core.PushTarget{}
}

func (a *App) undoCommit(now time.Time, ev core.UndoCommitRequested) {
	a.undoCommitThen(ev, nil)
}

func (a *App) undoCommitThen(ev core.UndoCommitRequested, then func(error)) {
	hand := then == nil
	if then == nil {
		then = func(error) {}
	}
	_, wt, ok := a.worktreeOf(ev.WorktreeID)
	if !ok {
		then(errors.New("the worktree is gone"))
		return
	}
	dir, target := expandHome(a.Files, wt.Path), pushTarget(wt, wt.Branch)
	actor := a.actor
	a.background(func() {
		var msg string
		var err error
		ctx, g := context.Background(), a.gitAt(dir)
		if remote := target.Head(ctx, g); remote != "" && gitdiff.IsAncestor(ctx, g, ev.OID, remote) {
			err = fmt.Errorf("the commit is on %s already: undoing it here would not take it back there", target)
		} else {
			msg, err = gitdiff.UndoCommit(ctx, g, ev.OID)
		}
		a.post(func() {
			defer a.acting(actor)()
			now := a.now()
			defer a.refreshChanges(wt.ID)
			defer a.readFreshness(wt.ID)
			if err != nil {
				n := core.Notice{Title: "Could not undo the commit", WorktreeID: wt.ID}
				if isGits(err) {
					gitFailed(&n, n.Title, "", err)
				} else {
					n.Body = errSentence(err)
				}
				a.apply(now, core.AddNotice{Notice: n})
				err := counted(err, func(u *reportpb.Usage) { u.Shipping.CommitsRewritten.Failed++ })
				if hand {
					a.Analytics.Error(a.actorCtx(), err)
				}
				then(err)
				return
			}
			a.count(func(u *reportpb.Usage) {
				u.Shipping.Ship.CommitUndone++
				u.Shipping.CommitsRewritten.Ok++
			})
			n := core.Notice{Title: "The commit is back in the draft", Body: subject(msg), Info: true, WorktreeID: wt.ID, Until: now.Add(DoneNoticeFor)}
			if _, cur, ok := a.worktreeOf(wt.ID); ok && strings.TrimSpace(cur.Changes.Message) != "" {
				n.Title, n.Body = "The commit is undone", "Its files are uncommitted again. The draft in the Commit window is as you wrote it."
			}
			a.apply(now, core.CommitUndone{WorktreeID: wt.ID, Message: strings.TrimSpace(msg), Pins: ev.Pins})
			a.apply(now, core.AddNotice{Notice: n})
			then(nil)
		})
	})
}

func (a *App) checkShipMergeHead(spaceID core.ID, number int, d forge.Detail) {
	a.checkShipPRState(spaceID, number, d)
	for _, card := range a.State.Approvals {
		if !card.Open() || card.Stale != "" {
			continue
		}
		it, ok := card.ItemByRef(core.RefMerge)
		if !ok || it.Step == nil || it.Step.Existing != number || it.Step.PRHead == "" || d.PR.HeadOID == "" || d.PR.HeadOID == it.Step.PRHead {
			continue
		}
		if sp, _, ok := a.spaceOfWorktree(it.Step.Worktree); !ok || sp.ID != spaceID {
			continue
		}
		a.apply(a.now(), core.ShipChecked{CardID: card.ID, At: a.now()},
			core.MarkCardStale{CardID: card.ID, Why: fmt.Sprintf("%s moved since the proposal: it is at %s now", d.PR.HeadRef, short7(d.PR.HeadOID))})
	}
}

func (a *App) checkShipPRState(spaceID core.ID, number int, d forge.Detail) {
	if d.PR.Number != number {
		return
	}
	happened := ""
	w := a.spaceWords(spaceID)
	switch d.PR.State {
	case "MERGED":
		happened = w.Ref(number) + " was merged on " + w.Site + byWhom(d, "MergedEvent")
	case "CLOSED":
		happened = w.Ref(number) + " was closed on " + w.Site + byWhom(d, "ClosedEvent")
	}
	for _, card := range a.State.Approvals {
		if !card.Open() {
			continue
		}
		for _, it := range card.Items {
			on := false
			switch it.Kind {
			case core.KindMergeOn:
				on = it.Step != nil && it.Step.Existing == number && a.inSpace(it.Step.Worktree, spaceID)
			case core.KindShipReply:
				on = it.Step != nil && it.ShipReplyNumber() == number && a.inSpace(it.Step.Worktree, spaceID)
			case core.KindReply, core.KindComment, core.KindReview, core.KindRequestReview:
				on = it.Param("number") == strconv.Itoa(number) && it.Param("space") == string(spaceID)
			}
			if !on {
				continue
			}
			words := ""
			switch {
			case happened == "":
			case it.Kind != core.KindMergeOn:
				words = happened + ": it still posts"
			case d.PR.State == "MERGED":
				words = happened + ": nothing to merge"
			default:
				words = happened + ": the merge can't run until it is reopened there"
			}
			if words != it.PRNow {
				a.apply(a.now(), core.ShipPRChanged{CardID: card.ID, ItemID: it.ID, Words: words})
			}
		}
	}
}

func (a *App) inSpace(wtID, spaceID core.ID) bool {
	sp, _, ok := a.spaceOfWorktree(wtID)
	return ok && sp.ID == spaceID
}

func mergeFailure(w forge.Words, err error, d forge.Detail, pinned string, g git.Real, remote string) stepError {
	e := stepError{err: err}
	var facts []string
	pr := d.PR
	if pr.Number == 0 {
		return e
	}
	if pr.HeadOID != "" && pinned != "" && pr.HeadOID != pinned {
		facts = append(facts, fmt.Sprintf("%s's head is %s now, not %s, the head the merge was approved on", w.Ref(pr.Number), short(pr.HeadOID), short(pinned)))
		e.noRetry, e.retryWhy = true, "the merge is pinned to the head the card showed"
		e.stageAgain = "read the " + w.PR + " again (get_pull_request), then the merge on its new head"
	}
	if pr.Mergeable != "" || pr.MergeState != "" {
		facts = append(facts, fmt.Sprintf("%s says mergeable %s, merge state %s", w.Site, cmpOr(pr.Mergeable, "unknown"), cmpOr(pr.MergeState, "unknown")))
	}
	if pr.Mergeable == "CONFLICTING" || pr.MergeState == "DIRTY" {
		base := pr.BaseRef
		if remote != "" && base != "" {
			if files := gitdiff.MergeConflicts(context.Background(), g, "HEAD", "refs/remotes/"+remote+"/"+base); len(files) > 0 {
				facts = append(facts, "merging "+remote+"/"+base+" into the branch conflicts in "+strings.Join(files, ", "))
			}
		}
		e.noRetry, e.retryWhy = true, "the "+w.PR+" has conflicts with "+cmpOr(base, "its base")
		e.stageAgain = "merge " + cmpOr(base, "the base") + " into the branch in your worktree, resolve, commit and push, then the merge"
	}
	var failing, waiting []string
	for _, c := range d.Checks {
		if !c.Required {
			continue
		}
		switch {
		case c.Status != "" && c.Status != "COMPLETED":
			waiting = append(waiting, c.Name)
		case c.Conclusion != "SUCCESS" && c.Conclusion != "SKIPPED" && c.Conclusion != "NEUTRAL" && c.Conclusion != "":
			failing = append(failing, c.Name+" ("+strings.ToLower(c.Conclusion)+")")
		}
	}
	if len(failing) > 0 {
		facts = append(facts, "required checks that failed: "+strings.Join(failing, ", "))
		if e.stageAgain == "" {
			e.stageAgain = "fix what the failed checks say (their logs: mcp__github get_job_logs), push, then the merge, or the merge with when: ready"
		}
	}
	if len(waiting) > 0 {
		facts = append(facts, "required checks still running: "+strings.Join(waiting, ", "))
	}
	e.facts = strings.Join(facts, "; ")
	return e
}

func short(oid string) string {
	if len(oid) > 7 {
		return oid[:7]
	}
	return oid
}

func postDone(it core.ApprovalItem, done rowDone) rowDone {
	w := it.PRWords()
	return func(r rowResult) {
		if r.Err != nil && strings.Contains(r.Err.Error(), "Could not resolve to a node") {
			r.NoRetry, r.RetryWhy = true, "what it answers is gone on "+w.SiteName()
			r.StageAgain = cmpOr(r.StageAgain, "drop this post, or post it on the "+w.PR()+" itself")
		}
		done(r)
	}
}
