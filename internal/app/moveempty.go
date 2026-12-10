package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

type emptyMove struct {
	ctx       context.Context
	stop      context.CancelFunc
	cancelled bool
	actor     analytics.Actor
}

func (a *App) emptyRun(wtID core.ID) *continueRun {
	m, _ := a.State.WorktreeMoveOf(wtID)
	return &continueRun{agent: m.Name, pc: core.PendingContinue{ID: m.ID, From: m.WorktreeID, WorktreeID: m.Target, Moves: true, Phase: m.Phase}, keys: m.Keys}
}

func (a *App) setEmptyPhase(wtID, target core.ID, phase core.MovePhase) error {
	err := a.Dispatch(a.now(), core.SetWorktreeMove{WorktreeID: wtID, Target: target, Phase: phase})
	if err != nil {
		err = fmt.Errorf("the move's %s couldn't be saved: %w", phase, err)
	}
	a.logMove(a.emptyRun(wtID), string(phase), err)
	return err
}

func (a *App) endEmptyMove(wtID core.ID) {
	if r := a.emptyMoves[wtID]; r != nil {
		r.stop()
		delete(a.emptyMoves, wtID)
	}
	a.apply(a.now(), core.MoveEmptyWorktreeEnded{WorktreeID: wtID})
}

func (a *App) moveEmptyCancelAsked(wtID core.ID) {
	if r := a.emptyMoves[wtID]; r != nil && !r.cancelled {
		r.cancelled = true
		a.logMove(a.emptyRun(wtID), "cancel asked", nil)
		r.stop()
	}
}

func (a *App) moveEmptyWorktree(now time.Time, ev core.MoveEmptyWorktreeRequested) {
	sp, wt, ok := a.worktreeOf(ev.WorktreeID)
	if !ok || len(sp.Worktrees) == 0 {
		a.apply(now, core.MoveEmptyWorktreeEnded{WorktreeID: ev.WorktreeID})
		return
	}
	rec, _ := a.State.WorktreeMoveOf(ev.WorktreeID)
	moveID := rec.ID
	ctx, stop := moveContext()
	if a.emptyMoves == nil {
		a.emptyMoves = map[core.ID]*emptyMove{}
	}
	a.emptyMoves[ev.WorktreeID] = &emptyMove{ctx: ctx, stop: stop, actor: cmp.Or(a.actor, analytics.Bento)}
	a.logMove(a.emptyRun(ev.WorktreeID), "asked", nil)
	name, to := wt.DisplayName(), a.State.PlaceName(ev.RemEnv)
	fail := func(err error) {
		a.logMove(a.emptyRun(ev.WorktreeID), "failed", err)
		a.endEmptyMove(ev.WorktreeID)
		a.apply(a.now(), core.AddNotice{Notice: core.Notice{Title: "Couldn't move " + name + " to " + to,
			Body: sentenceCase(strings.TrimSuffix(said.Of(err), ".")) + ". " + name + " stays on " + a.State.PlaceName(wt.RemEnv) + " as it was."}})
	}
	main := expandHome(a.Files, sp.Worktrees[0].Path)
	space, branch := sp.ID, ev.Branch
	a.background(func() {
		prior := ""
		var priorErr error
		if !a.State.PlaceIn(ev.RemEnv).ReachedThroughItsServer() {
			if prior, priorErr = a.branchCommit(context.Background(), a.gitAt(main), branch); priorErr != nil {
				priorErr = unreadBranchErr(branch, core.ThisMac, priorErr)
			}
		}
		a.post(func() {
			if priorErr != nil {
				fail(priorErr)
				return
			}
			sp, ok := a.State.Space(space)
			if !ok {
				fail(errors.New("the space is gone"))
				return
			}
			key := createKey(sp.ID, branch)
			if a.conc.worktrees == nil {
				a.conc.worktrees = map[string]pendingWorktree{}
			}
			if _, busy := a.conc.worktrees[key]; busy {
				fail(fmt.Errorf("another change creates %s already", branch))
				return
			}
			a.conc.worktrees[key] = pendingWorktree{
				done: func(err error) {
					if err != nil {
						fail(err)
					}
				},
				made: func(made core.ID, madeBranch bool) {
					mark := core.MadeForMove{From: a.remEnvOfWorktree(ev.WorktreeID), Source: ev.WorktreeID, Move: moveID, MadeBranch: madeBranch}
					a.moveRecordSaid(a.emptyRun(ev.WorktreeID), "mark the folder made", a.Dispatch(a.now(), core.MarkMadeFor{WorktreeID: made, Mark: &mark}))
					a.markEmptyMadeHead(ev, made, func() { a.moveEmptyMade(ev, made, prior, true) })
				},
			}
			if there, open, _, _ := a.State.MoveThere(sp.ID, ev.RemEnv, branch); open {
				delete(a.conc.worktrees, key)
				a.moveEmptyMade(ev, there.ID, prior, there.MadeFor != nil && there.MadeFor.Move == moveID)
				return
			}
			nw := core.NewWorktree{SpaceID: sp.ID, Branch: branch, NoTab: true, Background: true, Moves: true, Base: "", FromDefault: true, RemEnv: ev.RemEnv}
			if err := a.Dispatch(a.now(), nw); err != nil {
				delete(a.conc.worktrees, key)
				fail(err)
			}
		})
	})
}

func (a *App) markEmptyMadeHead(ev core.MoveEmptyWorktreeRequested, made core.ID, then func()) {
	_, w, ok := a.worktreeOf(made)
	if !ok || w.MadeFor == nil || !w.MadeFor.MadeBranch {
		then()
		return
	}
	dir := expandHome(a.Files, w.Path)
	a.background(func() {
		head, err := gitdiff.Head(context.Background(), a.gitAt(dir))
		a.post(func() {
			if _, w, ok := a.worktreeOf(made); ok && err == nil && w.MadeFor != nil && w.MadeFor.Head == "" {
				m := *w.MadeFor
				m.Head = head
				a.moveRecordSaid(a.emptyRun(ev.WorktreeID), "mark the folder's commit", a.Dispatch(a.now(), core.MarkMadeFor{WorktreeID: made, Mark: &m}))
			}
			then()
		})
	})
}

func (a *App) moveEmptyMade(ev core.MoveEmptyWorktreeRequested, made core.ID, prior string, ours bool) {
	_, wt, ok := a.worktreeOf(ev.WorktreeID)
	_, target, found := a.worktreeOf(made)
	name, to := wt.DisplayName(), a.State.PlaceName(ev.RemEnv)
	run := a.emptyMoves[ev.WorktreeID]
	undo := func(err error) {
		if run != nil && run.cancelled {
			err = errStartCancelled
		}
		a.logMove(a.emptyRun(ev.WorktreeID), "failed", err)
		a.endEmptyMove(ev.WorktreeID)
		n := core.Notice{Title: "Couldn't move " + name + " to " + to,
			Body: sentenceCase(strings.TrimSuffix(said.Of(err), ".")) + ". " + name + " stays on " + a.State.PlaceName(wt.RemEnv) + " as it was."}
		var unsaved savedStateErr
		if errors.As(err, &unsaved) {
			n.Body = core.MoveUnsavedWords(said.Of(unsaved.err), name, a.State.PlaceName(wt.RemEnv))
		}
		if errors.Is(err, errStartCancelled) {
			n = core.Notice{Title: core.MoveCancelledTitle(name, to), Info: true,
				Body: "Nothing moved: " + name + " stays on " + a.State.PlaceName(wt.RemEnv) + " as it was."}
		}
		if !found {
			a.apply(a.now(), core.AddNotice{Notice: n})
			return
		}
		a.cleanMoveTarget(made, ev.WorktreeID, ours, "", core.StoppedByMove, func(c cleaned) {
			if c.removed && ours {
				n.Body += " " + rollbackWords(target.DisplayName()+" on "+to, nil)
			}
			if !ours && c.stays == "holds changes" && !c.ownStays() {
				c.stays = ""
			}
			n.Body = c.said(n.Body)
			n = c.shows(n, made)
			a.apply(a.now(), core.AddNotice{Notice: n})
		})
	}
	if !ok || !found {
		undo(errors.New("the worktree is gone"))
		return
	}
	if err := a.setEmptyPhase(ev.WorktreeID, made, core.MovePreparing); err != nil {
		undo(savedStateErr{err})
		return
	}
	if a.moveEmptyCut("empty-preparing", true) {
		return
	}
	side := continueSide{from: wt.DisplayName(), to: target.DisplayName(), branch: wt.Branch, moves: true, fresh: true, prior: prior,
		ignored: ev.Ignored, replace: ev.Replace, asked: "when you started it", existing: !ours, adopted: !ours}
	side.left = ownTips(wt, target.RemEnv, target.Branch, nil)
	h, _ := a.State.RemEnv(wt.RemEnv)
	a.placeLegs(&side, wt, target, h, remEnvCopy{remEnv: h.ID})
	side.toEnv, _ = a.State.RemEnv(target.RemEnv)
	if ours {
		side.movedUp = func(head string) {
			a.post(func() {
				if _, w, ok := a.worktreeOf(made); ok && w.MadeFor != nil {
					m := *w.MadeFor
					m.Head = head
					a.moveRecordSaid(a.emptyRun(ev.WorktreeID), "mark the folder's commit", a.Dispatch(a.now(), core.MarkMadeFor{WorktreeID: made, Mark: &m}))
				}
			})
		}
	}
	if run != nil {
		side.ctx = run.ctx
	}
	rec, _ := a.State.WorktreeMoveOf(ev.WorktreeID)
	moveID := rec.ID
	side.moveID = string(moveID)
	side.record = func(ctx context.Context, wrote []gitdiff.Wrote) error {
		return a.saveMoveWrote(ctx, made, moveID, wrote)
	}
	side.cut = func(step string) bool {
		return a.cutOffLoop(func() bool { return a.moveEmptyCut("empty-"+step, false) })
	}
	a.background(func() {
		prep, err := a.prepareContinue(side)
		a.post(func() {
			if errors.Is(err, errMoveCut) {
				return
			}
			if err == nil && run != nil && run.cancelled {
				err = errStartCancelled
			}
			if err != nil {
				undo(err)
				return
			}
			if _, w, ok := a.worktreeOf(made); ok && ours && w.MadeFor != nil && w.MadeFor.Head == "" && prep.head != "" {
				m := *w.MadeFor
				m.Head = prep.head
				a.moveRecordSaid(a.emptyRun(ev.WorktreeID), "mark the folder's commit", a.Dispatch(a.now(), core.MarkMadeFor{WorktreeID: made, Mark: &m}))
			}
			if err := a.setEmptyPhase(ev.WorktreeID, made, core.MoveStarted); err != nil {
				undo(savedStateErr{err})
				return
			}
			copied := []string{}
			if prep.copied {
				copied = slices.Clone(prep.move.Paths)
			}
			if err := a.Dispatch(a.now(), core.SetWorktreeMove{WorktreeID: ev.WorktreeID, Target: made, Phase: core.MoveStarted, Copied: copied, Differ: append([]string{}, prep.differ...), Keys: slices.Clone(prep.keys)}); err != nil {
				undo(savedStateErr{err})
				return
			}
			if a.moveEmptyCut("empty-started", true) {
				return
			}
			a.moveEmptyLeaves(ev, made, prep, undo)
		})
	})
}

func (a *App) moveEmptyLeaves(ev core.MoveEmptyWorktreeRequested, made core.ID, prep continuePrep, undo func(error)) {
	now := a.now()
	_, wt, _ := a.worktreeOf(ev.WorktreeID)
	_, target, _ := a.worktreeOf(made)
	own := target.Branch == wt.Branch && target.RemEnv != wt.RemEnv
	if own {
		if err := a.Dispatch(now, core.TakePlace{Worktree: ev.WorktreeID, Of: made, Left: prep.head}); err != nil {
			undo(err)
			return
		}
	}
	if err := a.setEmptyPhase(ev.WorktreeID, made, core.MoveLeaving); err != nil {
		if own {
			if back := a.Dispatch(now, core.TakePlace{Worktree: ev.WorktreeID, Of: made}); back != nil {
				a.logMove(a.emptyRun(ev.WorktreeID), "its place back", back)
			}
		}
		undo(savedStateErr{err})
		return
	}
	a.unmark(made)
	if a.moveEmptyCut("empty-leaving", true) {
		return
	}
	saved := a.flushSynced()
	m := prep.move
	copied := prep.copied
	a.background(func() {
		if err := saved(); err != nil {
			a.post(func() {
				place := func(phase core.MovePhase) func() {
					return func() {
						if own {
							_ = a.Dispatch(a.now(), core.TakePlace{Worktree: ev.WorktreeID, Of: made})
						}
						a.moveRecordSaid(a.emptyRun(ev.WorktreeID), "phase "+string(phase), a.setEmptyPhase(ev.WorktreeID, made, phase))
					}
				}
				a.leavingUnsaved(err, place(core.MoveStarted), place(core.MoveLeaving), undo, func(why error) {
					_, wt, _ := a.worktreeOf(ev.WorktreeID)
					a.logMove(a.emptyRun(ev.WorktreeID), "unsaved, left to the next start", why)
					a.apply(a.now(), core.AddNotice{Notice: core.Notice{
						Title: "Couldn't move " + wt.DisplayName() + " to " + a.State.PlaceName(ev.RemEnv),
						Body:  core.MoveUnsavedStuckWords(said.Of(why), wt.DisplayName(), a.State.PlaceName(wt.RemEnv), a.State.PlaceName(ev.RemEnv))}})
				})
			})
			return
		}
		var kept []string
		var err error
		if copied {
			kept, err = m.TakeOut(context.Background())
		}
		a.post(func() {
			if a.moveEmptyCut("empty-taken", false) {
				return
			}
			if err != nil {
				kept = m.Paths
			}
			a.moveEmptyWent(ev, made, m, kept, prep.differ, prep.keys, own, false, err)
		})
	})
}

func (a *App) moveEmptyWent(ev core.MoveEmptyWorktreeRequested, made core.ID, m gitdiff.Move, kept, differ, keys []string, own, rolled bool, takeErr error) {
	now := a.now()
	run := a.emptyRun(ev.WorktreeID)
	actor := analytics.Bento
	if em := a.emptyMoves[ev.WorktreeID]; em != nil {
		actor = em.actor
	}
	a.logMove(run, string(core.MovePlaced), nil)
	a.endEmptyMove(ev.WorktreeID)
	a.forgetMoveWrote(made, ev.WorktreeID)
	_, wt, _ := a.worktreeOf(ev.WorktreeID)
	name, to := wt.DisplayName(), a.State.PlaceName(ev.RemEnv)
	moved, left := made, ev.WorktreeID
	if own {
		moved, left = ev.WorktreeID, made
	}
	a.refreshChanges(moved)
	a.refreshChanges(left)
	_, from, _ := a.worktreeOf(left)
	carried, stays := a.shellsGo(now, from, moved, own, rolled, ev.Restart, actor)
	_, from, _ = a.worktreeOf(left)
	if !own && m.Paths != nil {
		a.apply(now, core.FinishMove{From: left, To: moved, Paths: m.Paths})
	}
	body := "Its branch and files are there; nothing started there."
	if len(carried) > 0 {
		body = "Its branch and files are there; " + carriedWords(len(carried)) + " starts again there in its shell tab, with its conversation."
	}
	switch {
	case takeErr != nil:
		body += " " + joinFew(kept) + " couldn't be taken out of " + a.State.PlaceName(wt.RemEnv) + " (" + strings.TrimSuffix(gitSaid("", takeErr), ".") + ") and stays in both folders."
	case len(kept) > 0:
		body += " " + strings.Join(kept, ", ") + " changed meanwhile and stays in both folders."
	}
	end := core.Notice{Title: "Moved " + name + " to " + to, Body: body, Info: true, Until: now.Add(DoneNoticeFor),
		Open: core.OpenWorktree{ID: moved}, OpenLabel: "Show Worktree"}
	if ev.Without != "" {
		end.Title = "Moved " + name + " to " + to + " without " + ev.Without
		end.Body = "Its tab was closed and is no longer in Recent Tabs. Its conversation stays on " + a.State.PlaceName(from.RemEnv) + "."
	}
	if stays != "" {
		end.Body += " " + stays
	}
	a.apply(now, core.AddNotice{Notice: end})
	if len(keys) > 0 {
		_, there, _ := a.worktreeOf(moved)
		a.sayKeysStayed(now, "Moved "+name+" to "+to, keys, a.State.WorktreePlace(there), from)
	}
	if len(differ) > 0 {
		a.sayDiffer(now, "Moved "+name+" to "+to, differ, to, from)
		return
	}
	if len(keys) > 0 {
		return
	}
	if len(kept) > 0 {
		return
	}
	if len(from.Tabs) > 0 {
		if own || ev.RemoveThere {
			a.sayOldFolderStays(now, "Moved "+name+" to "+to, from)
		}
		return
	}
	switch {
	case own && ev.RemoveThere:
		a.askFolderAside(now, core.SetFolderAside{WorktreeID: from.ID, Agent: name, To: ev.RemEnv, Ignored: ev.Ignored, Move: run.pc.ID}, from)
	case ev.RemoveThere:
		_ = a.RemoveAfterMove(now, from.ID, "by the move to "+to, false, moved)
	case own && ev.Without != "":
		a.leaveFolder(from, name, to, core.MoveResult{}, end, nil)
	case own:
		a.leaveFolder(from, name, to, core.MoveResult{}, core.Notice{}, nil)
	}
}

func (a *App) moveEmptyCutOff(m core.WorktreeMove) {
	to, from := a.State.PlaceName(m.RemEnv), a.State.PlaceName(m.From)
	run := &continueRun{agent: m.Name, pc: core.PendingContinue{From: m.WorktreeID, WorktreeID: m.Target, Moves: true, Phase: m.Phase}}
	if !m.Phase.Left() {
		a.logMove(run, "cut", nil)
		cut := core.Notice{Title: "bento quit while " + m.Name + " moved to " + to,
			Body: "Nothing left " + from + ": " + m.Name + " and its files are there as they were."}
		if _, _, ok := a.worktreeOf(m.WorktreeID); ok {
			cut.Actions = []core.NoticeAction{{Label: "Move Again", Cmd: core.MoveEmptyWorktree{WorktreeID: m.WorktreeID, RemEnv: m.RemEnv, Branch: m.Branch,
				RemoveThere: m.RemoveThere, Ignored: slices.Clone(m.Ignored), Replace: m.Replace, Without: m.Without, Restart: slices.Clone(m.Restart)}}}
		}
		_, target, found := a.worktreeOf(m.Target)
		if !found || m.Target == "" {
			a.apply(a.now(), core.AddNotice{Notice: cut})
			return
		}
		head := ""
		if target.MadeFor != nil {
			head = target.MadeFor.Head
		}
		a.cleanMoveTarget(m.Target, m.WorktreeID, target.MadeFor != nil, head, core.CutByQuit, func(c cleaned) {
			n := cut
			n.Body = c.said(n.Body)
			n = c.shows(n, m.Target)
			a.apply(a.now(), core.AddNotice{Notice: n})
		})
		return
	}
	_, moved, okMoved := a.worktreeOf(m.WorktreeID)
	_, left, okLeft := a.worktreeOf(m.Target)
	own := okMoved && okLeft && moved.Branch == left.Branch && moved.RemEnv != left.RemEnv && moved.RemEnv == m.RemEnv
	if m.OwnBranch != nil {
		own = okMoved && okLeft && *m.OwnBranch
	}
	srcW, dstW := left, moved
	if !own {
		srcW, dstW = moved, left
	}
	if !okMoved || !okLeft {
		a.logMove(run, "finish after a cut", errors.New("its worktree there is gone"))
		a.apply(a.now(), core.MoveEmptyWorktreeEnded{WorktreeID: m.WorktreeID})
		a.apply(a.now(), core.AddNotice{Notice: core.Notice{Title: "bento quit while " + m.Name + " moved",
			Body: "Its worktree there is gone: nothing was removed, look at both places."}})
		return
	}
	src, dst := expandHome(a.Files, srcW.Path), expandHome(a.Files, dstW.Path)
	sp, _, _ := a.worktreeOf(m.WorktreeID)
	thereRepo, fromRepo := expandHome(a.Files, repoThere(sp, dstW.RemEnv, dstW.ID)), repoThere(sp, srcW.RemEnv, srcW.ID)
	a.logMove(run, "finish after a cut", nil)
	a.endMoveLinkWait(m.WorktreeID)
	links := a.moveLinks(srcW.RemEnv, dstW.RemEnv)
	srcPlace := a.State.PlaceName(srcW.RemEnv)
	_ = a.Dispatch(a.now(), core.SetMoveFinishing{WorktreeID: m.WorktreeID, On: true})
	stall := a.stallForward
	a.background(func() {
		if stall != nil {
			<-stall
		}
		ctx, cancel := context.WithTimeout(context.Background(), moveForwardLimit)
		defer cancel()
		if gone, err := a.targetGone(ctx, thereRepo, dst); gone || err != nil {
			still := 0
			var srcErr error
			if gone {
				var paths []string
				paths, srcErr = a.dirtyPaths(ctx, src)
				still = len(copiedOf(paths, m.Copied))
			}
			a.post(func() {
				a.forwardEnded("", m.WorktreeID, nil)
				if err != nil {
					a.logMove(run, "finish after a cut", err)
					a.apply(a.now(), core.AddNotice{Notice: unreadEnd(core.PlacePath(dstW.Path), to, m.Name, err, core.FinishWorktreeMove{WorktreeID: m.WorktreeID})})
					return
				}
				if srcErr != nil && len(m.Copied) > 0 {
					a.logMove(run, "finish after a cut", srcErr)
					a.apply(a.now(), core.AddNotice{Notice: emptyTargetGoneUnread(m, to, from, dstW.Path, srcW, srcErr)})
					return
				}
				a.logMove(run, "target gone", errors.New(core.PlacePath(dstW.Path)+" on "+to+" is gone"))
				a.apply(a.now(), core.MoveEmptyWorktreeEnded{WorktreeID: m.WorktreeID, Gone: dstW.ID})
				a.apply(a.now(), core.AddNotice{Notice: emptyTargetGone(m, to, from, dstW.Path, fromRepo, srcW, still)})
			})
			return
		}
		paths, unread := a.dirtyPaths(ctx, src)
		paths = copiedOf(paths, m.Copied)
		var kept []string
		var err error
		unreadDir, unreadPlace := srcW.Path, srcPlace
		if unread == nil && len(paths) > 0 {
			kept, err = gitdiff.TakeOutCopied(a.Files, ctx, a.realAt(src), src, dst, paths)
			var ue gitdiff.UnreadError
			if errors.As(err, &ue) {
				unread, err = ue.Err, nil
				if ue.Dir == dst {
					unreadDir, unreadPlace = dstW.Path, to
				}
			}
		}
		var down core.ID
		var dropped bool
		if unread != nil {
			down, dropped = a.moveLinkDown(links)
		}
		a.post(func() {
			a.forwardEnded("", m.WorktreeID, nil)
			if dropped {
				a.logMove(run, "finish after a cut", unread)
				a.waitMoveLink(m.WorktreeID, links, down, "the move of "+m.Name+" to "+to, "Nothing is removed or set aside until the move is finished.", core.FinishWorktreeMove{WorktreeID: m.WorktreeID})
				return
			}
			if unread != nil {
				a.logMove(run, "finish after a cut", unread)
				a.apply(a.now(), core.AddNotice{Notice: unreadEnd(core.PlacePath(unreadDir), unreadPlace, m.Name, unread, core.FinishWorktreeMove{WorktreeID: m.WorktreeID})})
				return
			}
			if err != nil {
				a.logMove(run, "take-out", err)
				kept = paths
			}
			takeErr := err
			ev := core.MoveEmptyWorktreeRequested{WorktreeID: m.WorktreeID, RemEnv: m.RemEnv, Branch: m.Branch, RemoveThere: m.RemoveThere,
				Ignored: slices.Clone(m.Ignored), Replace: m.Replace, Without: m.Without, Restart: slices.Clone(m.Restart)}
			a.moveEmptyWent(ev, m.Target, gitdiff.Move{}, kept, slices.Clone(m.Differ), slices.Clone(m.Keys), own, true, takeErr)
		})
	})
}
