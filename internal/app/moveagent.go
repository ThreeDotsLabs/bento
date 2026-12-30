package app

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

func (a *App) moveAgent(now time.Time, ev core.MoveAgentRequested) {
	a.moveAgentThen(now, ev, nil)
}

func (a *App) moveAgentThen(now time.Time, ev core.MoveAgentRequested, after func(error)) {
	every := append([]core.ID{ev.PaneID}, ev.Along...)
	sp, own, _, ok := a.State.Pane(ev.PaneID)
	if !ok || len(sp.Worktrees) == 0 {
		a.moveNowOver(now, every, ev.RemEnv, errors.New("the move of their worktree stopped: the agent it went with closed. Nothing moved"), "")
		if after != nil {
			after(errors.New("its tab is gone"))
		}
		return
	}
	src := expandHome(a.Files, own.Path)
	main := expandHome(a.Files, sp.Worktrees[0].Path)
	space, from := sp.ID, own.ID
	a.checkSignInThere(ev.PaneID, ev.RemEnv)
	a.background(func() {
		ctx := context.Background()
		files, open, err := a.moveDirty(ctx, src)
		if err == nil {
			err = moveGitOpen(open, own.DisplayName())
		}
		prior := ""
		if err == nil && ev.RemEnv == "" {
			if prior, err = a.branchCommit(ctx, a.gitAt(main), ev.Branch); err != nil {
				err = unreadBranchErr(ev.Branch, core.ThisMac, err)
			}
		}
		a.post(func() {
			name := a.callerAgentName(ev.PaneID)
			if err != nil && a.linkDown(ev.PaneID) {
				files, err = nil, nil
			}
			if open := (gitOpenError{}); err != nil && !errors.As(err, &open) && !strings.HasPrefix(err.Error(), "bento couldn't read ") {
				err = fmt.Errorf("Could not read %s's uncommitted files: nothing moved. %s", own.DisplayName(), gitSaid("", err))
			}
			if err != nil {
				a.moveEscsOver(a.now(), every)
				if after != nil {
					a.moveNowOver(a.now(), every, ev.RemEnv, err, "")
					after(err)
					return
				}
				n := moveStoppedNotice(name, a.State.PlaceName(ev.RemEnv), ev, err)
				if a.State.MoveTurnCut(ev.PaneID) {
					n = a.moveCutNotice(n, ev.PaneID, a.State.PlaceName(ev.RemEnv), a.State.PlaceName(own.RemEnv))
				}
				a.moveNowOver(a.now(), every, ev.RemEnv, err, ev.PaneID)
				a.apply(a.now(), core.AddNotice{Notice: n})
				return
			}
			sp, ok := a.State.Space(space)
			_, cur, _, found := a.State.MovePane(ev.PaneID)
			if !ok || !found || cur.ID != from {
				a.moveNowOver(a.now(), every, ev.RemEnv, errors.New("the move stopped: its tab closed or moved meanwhile. Nothing moved"), "")
				if after != nil {
					after(errors.New("its tab is gone"))
				}
				return
			}
			var whole func(error)
			if after != nil && len(ev.Along) > 0 {
				whole, after = after, func(err error) {
					if err != nil {
						after(err)
					}
				}
			}
			a.beginContinue(a.now(), sp, continueAsk{caller: ev.PaneID, branch: ev.Branch, base: cur.Branch, remEnv: ev.RemEnv, prior: prior, after: after, along: ev.Along, alongAfter: whole,
				pc: core.PendingContinue{ID: ev.Move, Goes: true, Open: true, Files: files, Part: ev.Part, Moves: true, RemoveThere: ev.RemoveThere, From: from, Ignored: ev.Ignored, Shells: ev.WithShells, Replace: ev.Replace, Now: ev.Now, OwnBranch: ev.Branch == cur.Branch, Restart: ev.Restart}}, nil)
		})
	})
}

func (a *App) branchCommit(ctx context.Context, r git.Repo, branch string) (string, error) {
	if err := a.lookFailed("branch"); err != nil {
		return "", err
	}
	ref := git.Ref("refs/heads/" + branch)
	got, err := r.Resolve(git.Urgent(ctx), ref)
	if err != nil {
		return "", err
	}
	return string(got[ref]), nil
}

func unreadBranchErr(branch, to string, err error) error {
	return errors.New("bento couldn't read " + branch + " on " + to + " (" + strings.TrimSuffix(err.Error(), ".") + "). Nothing moved")
}

type branchOwnError struct {
	branch, place string
	held          string
	beside        string
	waited        bool
}

func (e branchOwnError) Error() string {
	if e.waited {
		return e.branch + " on " + e.place + " has commits not on the agent's branch: nothing moved and nothing there was overwritten, and the agent goes on working, never stopped; move it on another branch, such as " + e.besideBranch()
	}
	return e.branch + " on " + e.place + " has commits not on the agent's branch: nothing there was overwritten; move it on another branch, such as " + e.besideBranch()
}

func (e branchOwnError) besideBranch() string { return cmp.Or(e.beside, e.branch+"-2") }

func freeBranchIn(ctx context.Context, r git.Repo, branch string) string {
	list, _ := r.List(ctx)
	for n := 2; n < 100; n++ {
		b := branch + "-" + strconv.Itoa(n)
		if slices.ContainsFunc(list, func(w git.WorktreeInfo) bool { return w.Branch == b }) || worktree.BranchExists(r, b) {
			continue
		}
		return b
	}
	return branch + "-2"
}

func replacedRef(branch, tip string, now time.Time) git.Ref {
	return git.Ref("refs/bento/replaced/" + branch + "/" + now.Format("2006-01-02T150405") + "-" + tip[:min(7, len(tip))])
}

func keepReplaced(ctx context.Context, r git.Repo, branch, there string, now time.Time) (git.Ref, error) {
	kept, err := r.Refs(ctx, "refs/bento/replaced/"+branch+"/")
	if err != nil {
		return "", err
	}
	for _, k := range kept {
		if k.Oid == git.Oid(there) {
			return k.Name, nil
		}
	}
	base := replacedRef(branch, there, now)
	ref := base
	for n := 2; ; n++ {
		err := r.UpdateRef(ctx, ref, git.Oid(there), "", "bento: replaced by a move")
		if err == nil {
			return ref, nil
		}
		if n > 20 {
			return "", err
		}
		ref = git.Ref(string(base) + "-" + strconv.Itoa(n))
	}
}

func keepLeftTip(ctx context.Context, r, mac git.Repo, branch, there, head string, now time.Time) (git.Ref, error) {
	if there == "" || there == head {
		return "", nil
	}
	def := worktree.DefaultBranchIn(ctx, r)
	holders := []git.Oid{git.Oid(head)}
	refs := []git.Ref{git.Ref("refs/heads/" + def), git.Ref("refs/remotes/origin/" + def)}
	if got, err := r.Resolve(ctx, refs...); err == nil {
		for _, ref := range refs {
			if o := got[ref]; o != "" {
				holders = append(holders, o)
			}
		}
	}
	for _, h := range holders {
		if in, err := r.IsAncestor(ctx, git.Oid(there), h); err == nil && in {
			return "", nil
		}
	}
	if held, err := macMainHolds(ctx, mac, []git.CommitInfo{{Oid: git.Oid(there)}}); err == nil && held[git.Oid(there)] {
		return "", nil
	}
	return keepReplaced(ctx, r, branch, there, now)
}

type ignoredLister interface {
	Ignored(ctx context.Context) ([]string, error)
}

func (a *App) ignoredOf(ctx context.Context, dir string) ([]string, error) {
	if err := a.lookFailed("ignored"); err != nil {
		return nil, err
	}
	r, err := a.gitRepo(dir)
	if err != nil {
		return nil, err
	}
	l, ok := r.(ignoredLister)
	if !ok {
		return nil, nil
	}
	ignored, err := l.Ignored(ctx)
	return slices.DeleteFunc(foldIgnored(ignored), gitdiff.InSettings), err
}

func (a *App) moveFailed(now time.Time, run *continueRun, name string, err error) {
	delete(a.exportsAtStop, run.caller)
	if run.starting {
		a.apply(now, core.ContinueEnded{PaneID: run.caller})
	}
	if run.pc.Along != "" {
		a.alongFailed(now, run, name, err)
		return
	}
	where := core.ThisMac
	if _, own, _, ok := a.State.Pane(run.caller); ok && own.RemEnv != "" {
		where = hostName(a.State, own.RemEnv)
	}
	to := a.State.PlaceName(run.ask.remEnv)
	n := a.moveFailedNotice(run, name, where, to, err)
	n = a.stoppedForMoveSays(n, run.caller, where)
	if run.pc.Cut && !errors.Is(err, errStartCancelled) {
		n = a.moveCutNotice(n, run.caller, to, where)
	}
	if run.pc.WorktreeID == "" {
		a.apply(now, core.AddNotice{Notice: n})
		a.goOnAfterFailedMove(run.caller)
		return
	}
	made := run.pc.Name + " on " + to
	var own branchOwnError
	say := !errors.As(err, &own)
	a.logMove(run, "failed", err)
	a.cleanAfterAhead(run, run.pc.WorktreeID, run.pc.From, !run.existing, run.head, core.StoppedByMove, func(c cleaned) {
		if run.existing && c.stays == "holds changes" && !c.ownStays() {
			c.stays = ""
		}
		n.Body = c.said(n.Body)
		if noRoom(err) && c.stays == "" {
			n.Body += " What was copied is removed."
		}
		n = c.shows(n, run.pc.WorktreeID)
		switch {
		case c.removed && say:
			n.Body += " " + rollbackWords(made, nil)
		}
		a.apply(a.now(), core.AddNotice{Notice: n})
		a.goOnAfterFailedMove(run.caller)
	})
}

func (a *App) goOnAfterFailedMove(pane core.ID) {
	if _, _, p, ok := a.State.Pane(pane); !ok || !p.StartErrorStopped {
		return
	}
	if err := a.Dispatch(a.now(), core.RestartPane{PaneID: pane, Stopped: true}); err != nil {
		a.logWaitingMoveErr(pane, "starting it again after the move failed", err)
	}
}

func (a *App) closedTabOf(pane core.ID) (string, bool) {
	if _, _, _, open := a.State.Pane(pane); open {
		return "", false
	}
	for _, r := range a.State.Recent {
		if r.Closed && r.PaneID == pane {
			if _, wt, ok := a.worktreeOf(r.WorktreeID); ok {
				return wt.DisplayName(), true
			}
		}
	}
	return "", false
}

func (a *App) moveFailedNotice(run *continueRun, name, where, to string, err error) core.Notice {
	again := moveAgainOf(run.caller, run.ask.remEnv, run.ask.branch, run.pc)
	if errors.Is(err, errStartCancelled) {
		n := core.Notice{Title: core.MoveCancelledTitle(name, to), Info: true,
			Body: "Nothing moved: " + name + " goes on on " + where + " as it was."}
		if wt, closed := a.closedTabOf(run.caller); closed {
			n.Body = "Nothing moved. " + name + " goes on on " + where + " as it was: its tab is in Recent Tabs of " + wt + "."
		}
		return n
	}
	var unsaved savedStateErr
	if errors.As(err, &unsaved) {
		return core.Notice{Title: core.MoveFailedTitle(name, to, true),
			Body:    core.MoveUnsavedWords(said.Of(unsaved.err), name, where),
			Actions: []core.NoticeAction{{Label: "Try Again", Cmd: again}}}
	}
	if noRoom(err) {
		body := to + " has no room left: the copy stopped. "
		var st copyStopped
		if errors.As(err, &st) && st.total > 0 {
			body = core.SizeWords(st.copied) + " of " + core.SizeWords(st.total) + " copied: " + to + " has no room left. "
		}
		return core.Notice{Title: core.MoveFailedTitle(name, to, true),
			Body:    body + name + " goes on on " + where + " as it was.",
			Actions: []core.NoticeAction{{Label: "Try Again", Cmd: again}}}
	}
	var changed thereChangedError
	if errors.As(err, &changed) {
		br := cmp.Or(run.ask.branch, changed.branch)
		beside := core.MoveAgent{PaneID: run.caller, AskedBy: core.AskedByBalloon, RemEnv: run.ask.remEnv, Branch: br + "-2", RemoveThere: run.pc.RemoveThere, Ignored: run.pc.Ignored, WithShells: run.pc.Shells, Restart: run.pc.Restart}
		return core.Notice{Title: core.MoveFailedTitle(name, to, true),
			Body:    errSentence(changed) + " " + name + " goes on on " + where + " as it was.",
			Actions: []core.NoticeAction{{Label: "Move on " + br + "-2", Cmd: beside}}}
	}
	var own branchOwnError
	if errors.As(err, &own) {
		again := core.MoveAgent{PaneID: run.caller, AskedBy: core.AskedByBalloon, RemEnv: run.ask.remEnv, Branch: own.branch, RemoveThere: run.pc.RemoveThere, Ignored: run.pc.Ignored, WithShells: run.pc.Shells, Restart: run.pc.Restart}
		beside, replace := again, again
		beside.Branch = own.besideBranch()
		replace.Replace = true
		goesOn := name + " goes on on " + where + "."
		if own.waited {
			goesOn = name + " goes on working on " + where + ": bento didn't stop it."
		}
		if own.held != "" {
			return core.Notice{Title: core.MoveFailedTitle(name, to, true) + " yet",
				Body:    own.branch + " is checked out in " + own.held + ": bento doesn't replace it there. " + goesOn,
				Actions: []core.NoticeAction{{Label: "Move on " + beside.Branch, Cmd: beside}}}
		}
		body := own.branch + " on " + own.place + " has commits not on " + name + "'s branch: nothing was overwritten, " + goesOn
		if own.waited {
			body = own.branch + " on " + own.place + " has commits not on " + name + "'s branch: nothing moved and nothing was overwritten. " + goesOn
		}
		return core.Notice{Title: core.MoveFailedTitle(name, to, true) + " yet",
			Body:    body,
			Actions: []core.NoticeAction{{Label: "Move on " + beside.Branch, Cmd: beside}, {Label: "Replace Them", Plain: true, Cmd: replace}}}
	}
	if errors.As(err, new(gitOpenError)) || errors.As(err, new(gitUnreadError)) {
		why := strings.TrimSuffix(said.Of(err), ".") + "."
		if !strings.HasPrefix(why, "bento ") {
			why = sentenceCase(why)
		}
		return core.Notice{Title: core.MoveFailedTitle(name, to, true),
			Body:    why + " " + name + " goes on on " + where + " as it was.",
			Actions: []core.NoticeAction{{Label: "Move Again", Cmd: again}}}
	}
	sentence, line, output := failedWords(err)
	return withSaid(core.Notice{Title: core.MoveFailedTitle(name, to, true),
		Body:    sentenceCase(sentence) + " " + name + " goes on on " + where + " as it was.",
		Actions: []core.NoticeAction{{Label: "Try Again", Cmd: again}}}, line, output)
}

func rollbackWords(made string, err error) string {
	if err == nil {
		return "The worktree made for it, " + made + ", is removed."
	}
	head := "The worktree made for it, " + made + ", couldn't be removed"
	why := strings.TrimSuffix(err.Error(), ".")
	if said, ok := strings.CutPrefix(why, "Could not remove the worktree. "); ok {
		return head + ". " + said + "."
	}
	return thenWhy(head, why) + "."
}

const moveFactsFor = 15 * time.Second

type moveFactsKey struct{ pane, to core.ID }

type moveFactsRead struct {
	core.MoveFacts
	at      time.Time
	reading bool
	runs    []*moveReadRun
	first   bool
	there   moveThereRead
}

type moveThereRead struct {
	reading, busy   bool
	commits         []core.MoveCommit
	capped          bool
	free            int64
	err             string
	taken, held     string
	takenNote       string
	listErr, unread string
	beside          besidePick
}

func (m *moveFactsRead) facts(remote bool) core.MoveFacts {
	f := m.MoveFacts
	if remote {
		f.There, f.ThereCapped, f.Free, f.ThereErr, f.ThereReading = m.there.commits, m.there.capped, m.there.free, m.there.err, m.there.reading
		f.ThereTaken, f.ThereTakenNote, f.ThereHeld, f.ThereListErr, f.ThereUnread = m.there.taken, m.there.takenNote, m.there.held, m.there.listErr, m.there.unread
		if m.there.beside.branch != "" {
			besideFacts(&f, m.there.beside)
		}
	}
	return f
}

func (a *App) MoveFacts(pane, to core.ID) core.MoveFacts {
	if a.moveFacts == nil {
		a.moveFacts = map[moveFactsKey]*moveFactsRead{}
	}
	key := moveFactsKey{pane, to}
	m := a.moveFacts[key]
	if m == nil {
		m = &moveFactsRead{}
		a.moveFacts[key] = m
	}
	remote := to != ""
	if m.reading || m.there.busy || !m.at.IsZero() && a.now().Sub(m.at) < moveFactsFor {
		return a.factsOf(m, remote)
	}
	sp, wt, _, ok := a.State.Pane(pane)
	if !ok {
		sp, wt, ok = a.worktreeOf(pane)
	}
	if !ok {
		return m.facts(remote)
	}
	m.reading, m.first, m.runs = true, m.at.IsZero(), nil
	m.MoveFacts.ReadSince = a.now()
	dir := expandHome(a.Files, wt.Path)
	main, branch := "", wt.Branch
	left := ownTips(wt, to, branch, a.State.StoppedTries(sp.ID, to, pane, wt.ID))
	if !remote && wt.RemEnv != "" && len(sp.Worktrees) > 0 && sp.Worktrees[0].RemEnv == "" {
		main = expandHome(a.Files, sp.Worktrees[0].Path)
	}
	if h, ok := a.State.RemEnv(to); ok && remote {
		m.there.busy, m.there.reading = true, m.at.IsZero()
		r := a.startMoveRead(m, core.MoveReadBranch, branch+" on "+h.Name, h.ID, true)
		a.readMoveTargetAsync(key, m, r, h, sp, dir, branch, left, a.callerAgentName(pane), a.State.StoppedTries(sp.ID, to, pane, wt.ID))
	}
	link := wt.RemEnv
	if remote {
		link = to
	}
	speed := a.linkSpeed(link)
	composeOf := a.composeOf(wt)
	thereDir, thereShown := "", ""
	var settings worktree.Settings
	var settingsErr error
	if main != "" {
		settings, settingsErr = a.worktreeSettings(sp)
	}
	agentName := a.callerAgentName(pane)
	tries := a.State.StoppedTries(sp.ID, to, pane, wt.ID)
	tw, thereOpen, busy, holds := a.State.MoveThere(sp.ID, to, branch)
	if thereOpen && busy == "" && holds == "" && tw.ID != wt.ID {
		thereDir, thereShown = expandHome(a.Files, tw.Path), core.PlacePath(tw.Path)+" on "+a.State.PlaceName(to)
	}
	stayedDir := ""
	if st, ok := a.State.Stayed(pane); ok && st.ToRemEnv == to {
		if _, sw, ok := a.worktreeOf(st.Worktree); ok {
			stayedDir = expandHome(a.Files, sw.Path)
		}
	}
	from := a.State.PlaceName(wt.RemEnv)
	files := a.startMoveRead(m, core.MoveReadFiles, "the files of "+wt.DisplayName()+" on "+from, wt.RemEnv, false)
	tellFiles := a.moveReadTeller(key, m, files)
	a.background(func() {
		f := a.readMoveFactsTold(dir, tellFiles)
		f.Stashes = a.stashesOf(dir, branch)
		f.Compose, f.Volumes = composeOf(false)
		f.CopyTime = copyTime(f.CopySize(), speed)
		a.post(func() {
			if a.moveFacts[key] != m {
				return
			}
			g := &m.MoveFacts
			g.Uncommitted, g.GitOpen, g.UncommittedSize, g.Ignored, g.Secrets, g.Err = f.Uncommitted, f.GitOpen, f.UncommittedSize, f.Ignored, f.Secrets, f.Err
			g.Stashes, g.Compose, g.Volumes, g.CopyTime = f.Stashes, f.Compose, f.Volumes, f.CopyTime
			a.endRead(m, files, f.Err == "")
		})
	})
	if stayedDir != "" {
		stayed := a.startMoveRead(m, core.MoveReadStayed, "the commits of "+branch+" on "+a.State.PlaceName(to), to, false)
		tellStayed := a.moveReadTeller(key, m, stayed)
		a.background(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			sf, err := a.stayedCommitsRead(ctx, dir, stayedDir, branch, tellStayed)
			cancel()
			a.post(func() {
				if a.moveFacts[key] != m {
					return
				}
				m.StayedCommits, m.StayedRead, m.StayedErr = sf.StayedCommits, true, ""
				m.StayedTakes, m.StayedStay = sf.StayedTakes, sf.StayedStay
				if err != nil {
					m.StayedErr = gitSaid("", err)
				}
				a.endRead(m, stayed, err == nil)
			})
		})
	}
	if thereDir != "" {
		folder := a.startMoveRead(m, core.MoveReadFolder, "the folder of "+branch+" on "+a.State.PlaceName(to), to, false)
		tellFolder := a.moveReadTeller(key, m, folder)
		a.background(func() {
			words, said, unread := a.readThereFolderTold(thereDir, dir, thereShown, from, tellFolder)
			a.post(func() {
				if a.moveFacts[key] != m {
					return
				}
				m.ThereFolder, m.ThereFolderSaid, m.ThereFolderErr = words, said, unread
				a.endRead(m, folder, unread == "")
			})
		})
	}
	if main != "" {
		there := a.startMoveRead(m, core.MoveReadBranch, branch+" on This Mac", "", false)
		tellThere := a.moveReadTeller(key, m, there)
		a.background(func() {
			var f core.MoveFacts
			tellThere(1, 3, "reading "+branch+"'s commits here", 0, 0, "")
			f.There, f.ThereCapped, f.ThereUnread = a.readMoveThereCapped(dir, main, branch, left, "")
			if len(tries) > 0 {
				tellThere(2, 3, "looking at what this move's stopped try left", 0, 0, "")
			} else {
				tellThere(2, 3, "finding a free name beside it", 0, 0, "")
			}
			besideFacts(&f, besideIn(context.Background(), a.gitAt(main), branch, tries, a.ownsIn(context.Background(), dir)))
			tellThere(3, 3, "looking at what stands where its worktree goes", 0, 0, "")
			took := ""
			if settingsErr == nil && !thereOpen {
				r := a.takenThere(main, settings, branch, agentName)
				took = r.branchAt
				f.ThereTaken, f.ThereTakenNote, f.ThereHeld, f.ThereListErr = r.taken, r.takenNote, r.held, r.listErr
			}
			if free, ok := freeSpace(main); ok {
				f.Free = int64(min(free, 1<<62))
			}
			a.post(func() {
				if a.moveFacts[key] == m {
					g := &m.MoveFacts
					g.There, g.ThereCapped, g.ThereUnread, g.ThereTaken, g.ThereTakenNote, g.ThereHeld, g.ThereListErr, g.Free = f.There, f.ThereCapped, f.ThereUnread, f.ThereTaken, f.ThereTakenNote, f.ThereHeld, f.ThereListErr, f.Free
					g.BesideBranch, g.BesideTried, g.BesideSkipped, g.BesideSkippedWhy, g.BesideLeft = f.BesideBranch, f.BesideTried, f.BesideSkipped, f.BesideSkippedWhy, f.BesideLeft
					a.endRead(m, there, f.ThereListErr == "" && f.ThereUnread == "")
				}
				if took != "" {
					a.tookInBranchFolder(key, m, sp.ID, branch, took)
				}
			})
		})
	}
	m.MoveFacts.Unsaved = a.unsavedIn(wt.ID)
	return a.factsOf(m, remote)
}

func (a *App) ReadMoveFactsAgain(pane, to core.ID) {
	key := moveFactsKey{pane, to}
	if a.moveFacts[key] == nil {
		return
	}
	a.moveFacts[key] = &moveFactsRead{}
}

func (a *App) readThereFolder(dir, src, shown string) (string, string) {
	words, _, unread := a.readThereFolderSaid(dir, src, shown)
	return words, unread
}

func (a *App) readThereFolderSaid(dir, src, shown string) (string, bool, string) {
	return a.readThereFolderTold(dir, src, shown, "", noTell)
}

const moveFolderReadFor = 30 * time.Second

func (a *App) readThereFolderTold(dir, src, shown, from string, tell moveReadTell) (string, bool, string) {
	ctx, cancel := context.WithTimeout(context.Background(), moveFolderReadFor)
	defer cancel()
	unread := func(err error) string {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return "no answer in " + strconv.Itoa(int(moveFolderReadFor.Seconds())) + " s"
		}
		return gitSaid("", err)
	}
	tell(1, 3, "asking git what changed in the folder", 0, 0, "")
	dirty, err := a.dirtyPaths(ctx, dir)
	var same []string
	if err == nil && len(dirty) > 0 {
		tell(2, 3, "comparing "+plural(len(dirty), "file", "files")+" with "+cmp.Or(from, "the moving worktree")+"'s", 0, 0, "")
		same, err = gitdiff.Identical(a.Files, src, dir, dirty)
	}
	dirty = slices.DeleteFunc(dirty, func(p string) bool { return slices.Contains(same, p) })
	switch {
	case err != nil:
		return "", false, unread(err)
	case len(dirty) > 0:
		return plural(len(dirty), "uncommitted file", "uncommitted files"), false, ""
	}
	tell(3, 3, "looking for files of its own in the way", 0, 0, "")
	own, err := gitdiff.InTheWay(ctx, a.Files, dir, a.freshAt(dir), a.freshAt(src))
	switch {
	case err != nil:
		return "", false, unread(err)
	case len(own) == 1:
		return own[0] + " is in " + shown + " and the branch has a file of that name", true, ""
	case len(own) > 1:
		return joinFew(own) + " are in " + shown + " and the branch has files of those names", true, ""
	}
	return "", false, ""
}

func ownFilesWords(paths []string) string {
	if len(paths) == 1 {
		return paths[0] + " of its own (the branch has a file of that name)"
	}
	return joinFew(paths) + " of its own (the branch has files of those names)"
}

type thereChangedError struct{ folder, place, what, branch string }

func (e thereChangedError) Error() string {
	return e.folder + " on " + e.place + " has " + e.what + " now: nothing was moved"
}

func (a *App) readMoveTargetAsync(key moveFactsKey, m *moveFactsRead, run *moveReadRun, h core.RemEnv, sp core.Space, src, branch string, left []git.Oid, agent string, tries []core.StoppedTry) {
	inClone, clone := "", ""
	for _, w := range sp.Worktrees {
		if w.RemEnv == h.ID && !w.Gone && !w.Removing {
			inClone = w.Path
			break
		}
	}
	if inClone == "" && len(sp.Worktrees) > 0 {
		if repo, _, err := remEnvWorktreeDirs(h, sp.Worktrees[0].Path, branch); err == nil {
			clone = remenv.RemEnvPath(string(h.ID), remEnvAbs(h, repo))
		}
	}
	takeRepo, takeAt := "", ""
	if _, open, _, _ := a.State.MoveThere(sp.ID, h.ID, branch); !open && len(sp.Worktrees) > 0 {
		if repo, wt, err := remEnvWorktreeDirs(h, sp.Worktrees[0].Path, branch); err == nil {
			takeRepo, takeAt = remenv.RemEnvPath(string(h.ID), remEnvAbs(h, repo)), remenv.RemEnvPath(string(h.ID), remEnvAbs(h, wt))
		}
	}
	link := a.RemEnvs.Link
	tell := a.moveReadTeller(key, m, run)
	a.background(func() {
		t := a.readMoveTarget(h, link, inClone, clone, src, expandHome(a.Files, sp.Path), branch, left, tell)
		took := ""
		if takeAt != "" && t.err == "" {
			tell(4, 4, "looking at what stands where its worktree goes", 0, 0, "")
			r := a.takenAt(takeRepo, takeAt, branch, h.Name, agent, remEnvForm(h.ID))
			took = r.branchAt
			t.taken, t.takenNote, t.held, t.listErr = r.taken, r.takenNote, r.held, r.listErr
		}
		if clone != "" || inClone != "" {
			if len(tries) > 0 {
				tell(4, 4, "looking at what this move's stopped try left", 0, 0, "")
			}
			t.beside = besideIn(context.Background(), a.gitAt(cmp.Or(inClone, clone)), branch, tries, a.ownsIn(context.Background(), src))
		}
		a.post(func() {
			if a.moveFacts[key] == m {
				m.there = t
				a.endRead(m, run, t.err == "" && t.unread == "")
			}
			if took != "" {
				a.tookInBranchFolder(key, m, sp.ID, branch, took)
			}
		})
	})
}

func (a *App) readMoveTarget(h core.RemEnv, link remenv.Link, inClone, clone, src, mac, branch string, left []git.Oid, tell moveReadTell) moveThereRead {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	tell(1, 4, "reaching bento's server there", 0, 0, "")
	_, _, release, err := a.remEnvAPIFresh(ctx, h)
	if err != nil {
		return moveThereRead{err: h.Name + " doesn't answer: the move looks at " + branch + " there again before it changes anything"}
	}
	release()
	var out moveThereRead
	if inClone != "" {
		if dir, err := a.repoDirOf(ctx, inClone); err == nil {
			clone = dir
		}
	}
	if clone != "" {
		tell(2, 4, "reading "+branch+"'s commits there", 0, 0, "")
		out.commits, out.capped, out.unread = a.readMoveThereCapped(src, clone, branch, left, mac)
	}
	if link != nil {
		tell(3, 4, "reading the room in its source folder", 0, 0, "")
		if l, err := link.LookFolder(ctx, h.Name, h.Target, h.Choice.DirOf()); err == nil {
			out.free = l.Free
		}
	}
	return out
}

func (a *App) unsavedIn(wt core.ID) []string {
	if a.Unsaved == nil {
		return nil
	}
	return a.Unsaved(wt)
}

func (a *App) stashesOf(dir, branch string) int {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	log, err := a.gitAt(dir).Reflog(ctx, git.Ref("refs/stash"), 200)
	if err != nil || branch == "" {
		return 0
	}
	n := 0
	for _, e := range log {
		if strings.Contains(e.Text, "n "+branch+": ") {
			n++
		}
	}
	return n
}

func copyTime(size int64, speed float64) string {
	if speed <= 0 || size <= 0 {
		return ""
	}
	secs := float64(size) / speed
	if secs < 60 {
		return ""
	}
	t := "about " + strconv.Itoa(int(secs/60+0.5)) + " min"
	if secs >= 3600 {
		t = "about " + strconv.FormatFloat(secs/3600, 'f', 1, 64) + " h"
	}
	return t + " at " + strconv.Itoa(int(speed/(1<<20)+0.5)) + " MB/s"
}

func (a *App) readMoveFacts(dir string) core.MoveFacts {
	return a.readMoveFactsTold(dir, noTell)
}

func (a *App) readMoveFactsTold(dir string, tell moveReadTell) core.MoveFacts {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	f := core.MoveFacts{Ready: true}
	var err error
	var open string
	tell(1, 4, "listing the changed files", 0, 0, "")
	if f.Uncommitted, open, err = a.moveDirty(ctx, dir); err != nil {
		f.Err = "Could not read its uncommitted files. " + gitSaid("", err)
		return f
	}
	f.GitOpen = open
	tell(2, 4, "listing what git ignores", 0, 0, "")
	paths, err := a.ignoredOf(ctx, dir)
	if err != nil {
		f.Err = "Could not list the files git ignores in it. " + gitSaid("", err)
		return f
	}
	for _, p := range f.Uncommitted {
		if info, err := a.Files.Lstat(filepath.Join(dir, p)); err == nil && !info.IsDir() {
			f.UncommittedSize += info.Size()
		}
	}
	var folders, sized, weighed int64
	for _, p := range paths {
		if !gitdiff.IsCache(p) && strings.HasSuffix(p, "/") {
			folders++
		}
	}
	sizing := func() string {
		return "sizing the folders git ignores · " + core.SizeWords(weighed) + " so far"
	}
	tell(3, 4, sizing(), 0, folders, core.WaitFolders)
	for _, p := range paths {
		if gitdiff.IsCache(p) {
			continue
		}
		full := filepath.Join(dir, strings.TrimSuffix(p, "/"))
		size, over, err := gitdiff.SizeUpTo(a.Files, full, core.MoveIgnoredCap)
		if strings.HasSuffix(p, "/") {
			sized++
		}
		if err != nil {
			continue
		}
		weighed += size
		tell(3, 4, sizing(), sized, folders, core.WaitFolders)
		f.Ignored = append(f.Ignored, core.MoveIgnored{Path: p, Size: size, Over: over})
	}
	tell(4, 4, "looking for keys and tokens in them", 0, 0, "")
	for _, ig := range f.Ignored {
		switch {
		case core.LooksSecret(ig.Path):
			f.Secrets = append(f.Secrets, ig.Path)
		case strings.HasSuffix(ig.Path, "/") && !ig.Over:
			f.Secrets = append(f.Secrets, a.secretsIn(dir, filepath.Join(dir, strings.TrimSuffix(ig.Path, "/")))...)
		}
	}
	slices.SortStableFunc(f.Ignored, func(x, y core.MoveIgnored) int { return cmp.Compare(y.Size, x.Size) })
	return f
}

const secretsInCap = 2000

func (a *App) secretsIn(dir, full string) []string {
	var out []string
	seen := 0
	_ = a.Files.WalkDir(full, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if seen++; seen > secretsInCap {
			return fs.SkipAll
		}
		if rel, err := filepath.Rel(dir, p); err == nil && !d.IsDir() && core.LooksSecret(rel) {
			out = append(out, filepath.ToSlash(rel))
		}
		return nil
	})
	return out
}

func (a *App) moveAgentRow(sc toolScope, row core.ApprovalItem, p map[string]string) (core.ApprovalItem, error) {
	if strings.TrimSpace(p["worktree"]) != "" {
		if p["agent"] != "" {
			return row, errors.New("agent or worktree, not both")
		}
		if row, ok, err := a.worktreeMoveUnderwayRow(sc, row, p); ok {
			return row, err
		}
		if p["cancel"] == "true" {
			return row, errors.New("no move of that worktree runs: nothing to call off")
		}
		return a.moveWorktreeRow(sc, row, p)
	}
	now, err := moveWhen(p["when"])
	if err != nil {
		return row, err
	}
	ag, err := a.restartTarget(sc, p["agent"])
	if err != nil {
		return row, err
	}
	if lead, wt, typed := a.State.TypedMovesWith(ag.PaneID); typed {
		if lead == "" {
			delete(p, "agent")
			p["worktree"] = string(wt)
			return a.moveAgentRow(sc, row, p)
		}
		p["agent"], p["with_shells"] = string(lead), "true"
		return a.moveAgentRow(sc, row, p)
	}
	if ag.PaneID != sc.pane {
		if err := a.noWriteUp(sc, a.rankOf(ag.PaneID), a.tabTitle(ag.TabID)); err != nil {
			return row, err
		}
	}
	if pc, ok := a.State.MoveUnderway(ag.PaneID); ok && pc.Moves || p["cancel"] == "true" {
		_, _, pane, _ := a.State.Pane(ag.PaneID)
		return a.waitingMoveRow(row, ag, pane, now, p)
	}
	if strings.TrimSpace(p["place"]) == "" {
		return row, errors.New(`place: where it goes, "This Mac" or a remote environment's name from list_remote_environments`)
	}
	remEnv, err := a.placeOf(p["place"])
	if err != nil {
		return row, err
	}
	if err := ignoredParam(p["ignored"]); err != nil {
		return row, err
	}
	at := a.now()
	sp, own, _, _ := a.State.Pane(ag.PaneID)
	if a.startOut(ag.PaneID) {
		return a.moveStartRowAsked(row, ag, remEnv, p)
	}
	if row, ok, err := a.joinStayedRow(row, ag, remEnv, now, p); ok {
		return row, err
	}
	if why := a.State.MoveRefused(ag.PaneID, at); why != "" {
		return row, errors.New(why)
	}
	if why := a.State.MoveConversationRefused(ag.PaneID, remEnv); why != "" {
		return row, errors.New(why)
	}
	if remEnv == own.RemEnv {
		return row, fmt.Errorf("%s runs on %s already", cmp.Or(ag.Name, string(core.AgentClaude)), a.State.PlaceName(remEnv))
	}
	if !slices.Contains(a.State.MovePlaces(ag.PaneID, at), remEnv) {
		return row, fmt.Errorf("%s isn't ready for %s's agents: list_remote_environments says why", a.State.PlaceName(remEnv), sp.Name)
	}
	branch := cmp.Or(strings.TrimSpace(p["branch"]), own.Branch)
	if why := a.State.MoveThereRefused(sp.ID, remEnv, branch); why != "" {
		return row, errors.New(why)
	}
	takesTabs := p["with_shells"] == "true" || branch == own.Branch
	if why := a.State.MoveTypedRefused(own.ID, remEnv, !takesTabs || p["end_typed"] == "true"); why != "" {
		return row, errors.New(why + " (end_typed: true ends it)")
	}
	remove := removeThereParam(p["remove_there"])
	name, to, from := cmp.Or(ag.Name, string(core.AgentClaude)), a.State.PlaceName(remEnv), a.State.PlaceName(own.RemEnv)
	stillRuns := a.State.MoveMayStillRunWords(ag.PaneID, to, own.DisplayName())
	if stillRuns != "" {
		now = true
	}
	p["agent"], p["place"], p["branch"], p["remove_there"] = string(ag.ID), string(remEnv), branch, remove
	p["when"] = map[bool]string{true: "now", false: "turn_end"}[now]
	var named []core.ID
	_ = json.Unmarshal([]byte(p["named"]), &named)
	row.Title = "Move " + name + " to " + to
	if along := a.alongNames(ag.PaneID, named); len(along) > 0 {
		row.Title = "Move " + strings.Join(append([]string{name}, along...), ", ") + " to " + to
	}
	row.Detail = MoveWhenWords(now) + " · on " + branch + ", with its conversation, every uncommitted file and the files git ignores"
	switch {
	case stillRuns != "":
		row.Detail = stillRuns + " · on " + branch + ", with every uncommitted file and the files git ignores"
	case now:
		row.Detail = MoveWhenWords(now) + " · on " + branch + ", with its conversation, every uncommitted file and the files git ignores; its turn stops and goes on on " + to
	}
	if words := a.State.MoveJoinedWords(ag.PaneID); words != "" {
		row.Detail += " · " + words
	}
	row.Detail += a.ignoredDetail(p["ignored"], sp.ID, remEnv)
	if p["with_shells"] == "true" {
		row.Detail += " · its shell tabs open again there"
	}
	if takesTabs {
		row.Detail += moveShellsDetail(a.State.MoveShellPrograms(own.ID, remEnv), from, to)
	}
	words, err := a.stageStartAgain(p, own, remEnv, takesTabs)
	if err != nil {
		return row, err
	}
	row.Detail += words
	if len(a.State.MoveAlong(ag.PaneID)) > 0 {
		row.Detail += " · every agent in " + own.DisplayName() + " goes, each with its conversation, once every turn ended: a worktree moves whole"
	}
	if p["replace"] == "true" {
		row.Detail += " · " + branch + " on " + to + " becomes " + name + "'s branch; commits only there are kept, and the end balloon's Undo puts them back"
	}
	row.Detail += " · " + core.MoveLeavesWords(remove, from, "once "+name+" runs on "+to)
	return row, nil
}

func moveShellsDetail(progs []core.MoveShellProgram, from, to string) string {
	var out string
	if name, what := core.MoveTypedRow(progs, to); name != "" {
		out += " · " + name + ": " + what
	}
	if words := core.MoveShellsWords(progs, from); words != "" {
		out += " · " + words
	}
	return out
}

func (a *App) waitingMoveRow(row core.ApprovalItem, ag core.Agent, pane core.Pane, now bool, p map[string]string) (core.ApprovalItem, error) {
	name := cmp.Or(ag.Name, string(core.AgentClaude))
	under, ok := a.State.MoveUnderway(pane.ID)
	if !ok || !under.Moves {
		return row, fmt.Errorf("no move of %s waits for its turn: nothing to cancel", name)
	}
	pc := &under
	to := a.State.PlaceName(pc.To)
	if _, target, ok := a.worktreeOf(pc.WorktreeID); ok {
		to = a.State.PlaceName(target.RemEnv)
	}
	if p["cancel"] == "true" && !a.State.MoveCancels(pane.ID) && !pc.Starting {
		return row, fmt.Errorf("the move of %s to %s can't be called off this moment: its worktree there is being read", name, to)
	}
	switch {
	case pc.Settling && pc.Finishing:
		return row, errors.New("bento is reading whether " + name + " already works on " + to + " now: a balloon says how it went")
	case pc.Settling && p["cancel"] == "true":
		p["agent"], p["place"] = string(ag.ID), ""
		row.Title, row.Verb = "Undo the move of "+name+" to "+to, "Undo Move"
		row.Detail = "as its balloon's Undo It does: its program on " + to + " is ended first; " + name + " stays on " + a.State.MoveFrom(*pc) + " as it was"
		return row, nil
	case pc.Settling:
		p["agent"], p["place"], p["finish"] = string(ag.ID), "", "true"
		row.Title, row.Verb = "Finish the move of "+name+" to "+to, "Finish Move"
		row.Detail = "as its balloon's Finish the Move does: " + name + " goes on on " + to + "; the files it took leave " + a.State.MoveFrom(*pc)
		return row, nil
	case pc.Phase.Left() && !pc.Running && p["cancel"] == "true":
		return row, fmt.Errorf("its files left %s: call move_agent with this agent and no cancel to finish its move to %s, as its menu's Finish the Move to %s does", a.State.MoveFrom(*pc), to, to)
	case pc.Phase.Left() && !pc.Running && pc.Finishing:
		return row, errors.New("its move is being finished")
	case pc.Phase.Left() && !pc.Running:
		p["agent"], p["place"], p["finish"] = string(ag.ID), "", "true"
		row.Title, row.Verb = "Finish the move of "+name+" to "+to, "Finish Move"
		row.Detail = "as its menu's Finish the Move to " + to + " does: what it began goes on from where it stopped when bento quit"
		return row, nil
	case pc.Starting && p["cancel"] == "true" && pc.Along == "":
		if pc.Phase.Left() {
			return row, errors.New(core.MoveLeavingWords(a.State.MoveFrom(*pc)))
		}
		p["agent"], p["place"] = string(ag.ID), ""
		row.Title, row.Verb = "Cancel the move of "+name+" to "+to, "Cancel Move"
		row.Detail = "the step under way stops and the move is undone: " + name + " goes on on " + a.State.MoveFrom(*pc) + " as it was, its files too; once its files left " + a.State.MoveFrom(*pc) + " it can't be stopped"
		return row, nil
	case pc.Starting:
		return row, fmt.Errorf("the move of %s to %s runs already: it can't be hurried once begun; cancel stops it until its files leave %s", name, to, a.State.MoveFrom(*pc))
	case pc.Along != "":
		lead := a.callerAgentName(pc.Along)
		if p["cancel"] == "true" {
			return row, fmt.Errorf("%s goes along with %s's move of their worktree to %s: cancel that one (agent %s), a worktree moves whole", name, lead, to, lead)
		}
		return row, fmt.Errorf("%s goes along with %s's move of their worktree to %s: name %s, whose move it is", name, lead, to, lead)
	}
	if p["cancel"] == "true" {
		p["agent"], p["place"] = string(ag.ID), ""
		row.Title, row.Verb = "Cancel the move of "+name+" to "+to, "Cancel Move"
		row.Detail = "nothing moves and nothing starts; " + name + " goes on on " + a.State.MoveFrom(*pc) + " as it was, and " + pc.Name + " stays as it is"
		return row, nil
	}
	if place := strings.TrimSpace(p["place"]); place != "" && !strings.EqualFold(place, to) {
		return row, fmt.Errorf("%s's move to %s waits already: call it off with cancel, then move it to %s", name, to, place)
	}
	if !now {
		return row, fmt.Errorf("%s's move to %s waits for its turn already: when now makes it go now, cancel calls it off", name, to)
	}
	p["agent"], p["place"] = string(ag.ID), ""
	if pc.Now && a.State.MoveNowStateOf(pane.ID, a.now()) == core.MoveNowHeld {
		return row, fmt.Errorf("%s's move to %s goes now already: %s works on until its worktree on %s is ready, then its turn stops", name, to, name, to)
	}
	if pc.Now {
		since := a.now().Sub(pc.NowSince)
		if !pane.MoveNoEsc && (!ag.InTurn() || since < core.MoveNowAfter) {
			return row, fmt.Errorf("%s's move to %s goes now already: its turn is being stopped; should it not stop within %s, when now ends its program", name, to, core.MoveNowAfter)
		}
		stop := "Stop " + name + " and Move"
		p["waits"] = "stop"
		row.Title, row.Verb = stop+" to "+to, stop
		ends := "bento ends its program, as " + stop + " does. It goes on on " + to + " with its conversation as last saved; what it was doing in this turn since is lost."
		row.Detail = name + " didn't stop at Esc (" + since.Round(time.Second).String() + "): " + ends
		if pane.MoveNoEsc {
			row.Detail = "the Esc couldn't be sent to " + name + ": " + ends
		}
		return row, nil
	}
	p["waits"] = "now"
	row.Title, row.Verb = "Move "+name+" to "+to+" now", "Move Now"
	row.Detail = MoveWhenWords(true) + " · its move waits for its turn: the turn under way stops, of every agent going along too, and each is typed there to go on, as the bar's Move Now"
	return row, nil
}

func moveWhen(when string) (bool, error) {
	switch strings.TrimSpace(when) {
	case "", "turn_end":
		return false, nil
	case "now":
		return true, nil
	}
	return false, fmt.Errorf("when is turn_end or now, not %q", when)
}

func MoveWhenWords(now bool) string {
	if now {
		return "Moves: now: a turn under way stops"
	}
	return "Moves: after its turn ends"
}

func (a *App) moveWorktreeRow(sc toolScope, row core.ApprovalItem, p map[string]string) (core.ApprovalItem, error) {
	sp, wt, err := a.findWorktree(sc, p["worktree"])
	if err != nil {
		return row, err
	}
	if err := a.noWriteUp(sc, a.spaceRank(sp), wt.DisplayName()); err != nil {
		return row, err
	}
	if agents := a.State.MovingAgents(wt.ID); len(agents) > 0 {
		return row, fmt.Errorf("%s works in %s: name it as agent (with_shells moves the worktree whole)", cmp.Or(agents[0].Name, string(core.AgentClaude)), wt.DisplayName())
	}
	now, err := moveWhen(p["when"])
	if err != nil {
		return row, err
	}
	remEnv, err := a.placeOf(p["place"])
	if err != nil {
		return row, err
	}
	if now && a.State.MoveCarriedInTurn(wt.ID, remEnv) == "" {
		return row, errors.New("no agent works in it: when is for an agent's turn")
	}
	at := a.now()
	if why := a.State.MoveWorktreeRefused(wt.ID, at); why != "" {
		return row, errors.New(why)
	}
	if remEnv == wt.RemEnv {
		return row, fmt.Errorf("%s is on %s already", wt.DisplayName(), a.State.PlaceName(remEnv))
	}
	if !slices.Contains(a.State.MoveWorktreePlaces(wt.ID, at), remEnv) {
		return row, fmt.Errorf("%s isn't ready for %s's worktrees: list_remote_environments says why", a.State.PlaceName(remEnv), sp.Name)
	}
	branch := cmp.Or(strings.TrimSpace(p["branch"]), wt.Branch)
	if why := a.State.MoveThereRefused(sp.ID, remEnv, branch); why != "" {
		return row, errors.New(why)
	}
	if why := a.State.MoveTypedRefused(wt.ID, remEnv, p["end_typed"] == "true"); why != "" {
		return row, errors.New(why + " (end_typed: true ends it)")
	}
	if why := a.State.MoveCarriedRefused(wt.ID, remEnv, now); why != "" {
		return row, errors.New(why + " (when: now stops its turn)")
	}
	if err := ignoredParam(p["ignored"]); err != nil {
		return row, err
	}
	remove := removeThereParam(p["remove_there"])
	p["worktree"], p["place"], p["branch"], p["remove_there"] = string(wt.ID), string(remEnv), branch, remove
	if now {
		p["when"] = "now"
	}
	to, from := a.State.PlaceName(remEnv), a.State.PlaceName(wt.RemEnv)
	row.Title = "Move " + wt.DisplayName() + " to " + to
	row.Detail = "on " + branch + ", with every uncommitted file and the files git ignores; no agent works in it: none starts there · its shell tabs open again there"
	row.Detail += a.ignoredDetail(p["ignored"], sp.ID, remEnv)
	row.Detail += moveShellsDetail(a.State.MoveShellPrograms(wt.ID, remEnv), from, to)
	words, err := a.stageStartAgain(p, wt, remEnv, true)
	if err != nil {
		return row, err
	}
	row.Detail += words
	if p["replace"] == "true" {
		row.Detail += " · " + branch + " on " + to + " becomes " + wt.DisplayName() + "'s branch; commits only there are kept, and the end balloon's Undo puts them back"
	}
	row.Detail += " · " + core.MoveLeavesWords(remove, from, "once "+wt.DisplayName()+" is on "+to)
	return row, nil
}

func (a *App) worktreeMoveUnderwayRow(sc toolScope, row core.ApprovalItem, p map[string]string) (core.ApprovalItem, bool, error) {
	sp, wt, err := a.findWorktree(sc, p["worktree"])
	if err != nil {
		return row, false, nil
	}
	m, ok := a.State.WorktreeMoveOf(wt.ID)
	if !ok || m.WorktreeID != wt.ID {
		return row, false, nil
	}
	if err := a.noWriteUp(sc, a.spaceRank(sp), wt.DisplayName()); err != nil {
		return row, true, err
	}
	to, from := a.State.PlaceName(m.RemEnv), a.State.PlaceName(m.From)
	p["worktree"] = string(wt.ID)
	switch {
	case p["cancel"] == "true" && m.Phase.Left() && !m.Running:
		return row, true, fmt.Errorf("its files left %s: call move_agent with this worktree and no cancel to finish its move to %s, as its menu's Finish the Move to %s does", from, to, to)
	case p["cancel"] == "true" && m.Phase.Left():
		return row, true, errors.New(core.MoveLeavingWords(from))
	case p["cancel"] == "true":
		row.Title = "Cancel the move of " + m.Name + " to " + to
		row.Detail = "as its menu's Cancel the Move to " + to + " does: nothing moved, it stays on " + from + " as it was"
		return row, true, nil
	case !m.Phase.Left() || m.Running:
		return row, true, fmt.Errorf("a move of %s to %s runs already: cancel calls it off until its files leave", m.Name, to)
	case m.Finishing:
		return row, true, errors.New("its move is being finished")
	}
	p["finish"] = "true"
	row.Title = "Finish the move of " + m.Name + " to " + to
	row.Detail = "as its menu's Finish the Move to " + to + " does: what it began goes on from where it stopped when bento quit"
	return row, true, nil
}

func (a *App) executeMoveWorktree(it core.ApprovalItem, done rowDone) {
	_, wt, ok := a.worktreeOf(core.ID(it.Param("worktree")))
	if !ok {
		done.onErr(errors.New("the worktree is gone"))
		return
	}
	var cmd core.Command
	switch {
	case it.Param("cancel") == "true":
		cmd = core.CancelWorktreeMove{WorktreeID: wt.ID}
	case it.Param("finish") == "true":
		cmd = core.FinishWorktreeMove{WorktreeID: wt.ID}
	}
	if cmd != nil {
		if err := a.Dispatch(a.now(), cmd); err != nil {
			done.onErr(err)
			return
		}
		done(rowResult{Note: "a balloon says how it went"})
		return
	}
	dir := expandHome(a.Files, wt.Path)
	sp, _ := a.State.SpaceOfWorktree(wt.ID)
	space, from := sp.ID, a.State.PlaceName(wt.RemEnv)
	actor := a.actor
	a.background(func() {
		f := a.readMoveFacts(dir)
		a.post(func() {
			defer a.acting(actor)()
			ignored, stays := a.ignoredTaken(it.Param("ignored"), space, core.ID(it.Param("place")), f.Ignored)
			remove, aside := a.asideOfRun(it, ignored, stays, f, from)
			cmd := core.MoveEmptyWorktree{WorktreeID: wt.ID, RemEnv: core.ID(it.Param("place")), Branch: it.Param("branch"), RemoveThere: remove, Ignored: ignored, Replace: it.Param("replace") == "true",
				EndTyped: it.Param("end_typed") == "true", Now: it.Param("when") == "now", Restart: restartOfRow(it),
				IgnoredPicked: a.ignoredPicked(it.Param("ignored"), space, core.ID(it.Param("place")), f.Ignored)}
			if err := a.Dispatch(a.now(), cmd); err != nil {
				done.onErr(err)
				return
			}
			done(rowResult{Note: "it moves now: a balloon says how it went" + ignoredNote(stays, from) + aside})
		})
	})
}

func (a *App) executeMoveAgent(it core.ApprovalItem, done rowDone) {
	if it.Param("worktree") != "" {
		a.executeMoveWorktree(it, done)
		return
	}
	ag, ok := a.State.Agent(core.ID(it.Param("agent")))
	if !ok {
		done.onErr(errors.New("the agent is gone"))
		return
	}
	if it.Param("join") == "true" {
		a.executeJoinStayed(it, ag, done)
		return
	}
	if it.Param("cancel") != "true" && a.startOut(ag.PaneID) {
		done(a.moveStartRow(ag, core.ID(it.Param("place"))))
		return
	}
	if cmd, note := waitingMoveCommand(it, ag.PaneID); cmd != nil {
		if to, _, waits := a.State.MoveWaits(ag.PaneID); waits && it.Param("cancel") == "true" {
			note = core.MoveCancelledTitle(agentName(ag), to) + ": it goes on where it is"
		}
		if err := a.Dispatch(a.now(), cmd); err != nil {
			done.onErr(err)
			return
		}
		done(rowResult{Note: note})
		return
	}
	_, own, _, _ := a.State.Pane(ag.PaneID)
	dir := expandHome(a.Files, own.Path)
	stillRuns := a.State.MoveMayStillRun(ag.PaneID)
	osp, _ := a.State.SpaceOfWorktree(own.ID)
	space, from := osp.ID, a.State.PlaceName(own.RemEnv)
	actor := a.actor
	a.background(func() {
		f := a.readMoveFacts(dir)
		a.post(func() {
			defer a.acting(actor)()
			ignored, stays := a.ignoredTaken(it.Param("ignored"), space, core.ID(it.Param("place")), f.Ignored)
			remove, aside := a.asideOfRun(it, ignored, stays, f, from)
			cmd := core.MoveAgent{PaneID: ag.PaneID, AskedBy: "the card of " + agentName(ag) + " (" + string(it.ID) + ")", RemEnv: core.ID(it.Param("place")), Branch: it.Param("branch"), RemoveThere: remove, Ignored: ignored, WithShells: it.Param("with_shells") == "true", Replace: it.Param("replace") == "true",
				Now: it.Param("when") == "now", EndTyped: it.Param("end_typed") == "true", Restart: restartOfRow(it),
				IgnoredPicked: a.ignoredPicked(it.Param("ignored"), space, core.ID(it.Param("place")), f.Ignored)}
			if err := a.Dispatch(a.now(), cmd); err != nil {
				done.onErr(err)
				return
			}
			note := "it moves once its turn ends: its tab says how it goes"
			switch {
			case stillRuns:
				note = "the move ends its program where it may still run first, then it goes on: its tab says how it goes"
			case cmd.Now:
				note = "it moves now, a turn under way stopped: its tab says how it goes"
			}
			done(rowResult{Note: note + ignoredNote(stays, from) + aside})
		})
	})
}

func waitingMoveCommand(it core.ApprovalItem, pane core.ID) (core.Command, string) {
	switch {
	case it.Param("finish") == "true":
		return core.FinishLeftMove{PaneID: pane}, "its move goes on from where it stopped when bento quit: a balloon says how it ended"
	case it.Param("cancel") == "true":
		return core.CancelContinue{PaneID: pane}, "its move is called off: it goes on where it is"
	case it.Param("waits") == "now":
		return core.MoveNow{PaneID: pane}, "it moves now, a turn under way stopped: its tab says how it goes"
	case it.Param("waits") == "stop":
		return core.StopForMove{PaneID: pane}, "its program ended: the move goes on, its tab says how"
	}
	return nil, ""
}

func (a *App) takesItsPlace(run *continueRun) bool {
	if !run.pc.Moves || run.pc.Along != "" {
		return false
	}
	_, own, ok := a.worktreeOf(run.pc.From)
	_, target, found := a.worktreeOf(run.pc.WorktreeID)
	if !ok || !found || own.ID == target.ID || target.RemEnv == own.RemEnv {
		return false
	}
	return run.pc.OwnBranch || target.Branch == own.Branch
}

func (a *App) moveWent(now time.Time, run *continueRun) {
	moved, left := run.pc.From, run.pc.WorktreeID
	a.unmark(left)
	a.forgetMoveWrote(left, moved)
	a.logMove(run, string(core.MovePlaced), nil)
	own := a.takesItsPlace(run)
	if own {
		if err := a.Dispatch(now, core.TakePlace{Worktree: moved, Of: left, Left: run.srcHead}); err == nil {
			run.pc.From, run.pc.WorktreeID = left, moved
			a.refreshChanges(moved)
			a.refreshChanges(left)
		}
	}
	if run.pc.Along != "" {
		a.alongWent(now, run)
		return
	}
	_, from, ok := a.worktreeOf(run.pc.From)
	if !ok {
		return
	}
	to := core.ThisMac
	if _, target, ok := a.worktreeOf(run.pc.WorktreeID); ok {
		to = a.State.PlaceName(target.RemEnv)
	}
	if run.pc.Shells || own {
		_, stays := a.shellsGo(now, from, run.pc.WorktreeID, own, run.rolled, run.pc.Restart, cmp.Or(run.actor, analytics.Bento))
		if stays != "" {
			a.addToNotice(now, run.endNotice.Title, stays)
		}
		_, from, _ = a.worktreeOf(run.pc.From)
	}
	agent := cmp.Or(run.agent, string(core.AgentClaude))
	if run.replaced != "" {
		a.saidReplaced(now, run, agent, to)
	}
	if run.keptTip != "" {
		a.saidKeptTip(now, run, "Moved "+agent+" to "+to, to)
	}
	holds := len(run.left) > 0 || run.leftErr != nil
	if holds && own && !run.leftSaid {
		a.sayLeftFiles(now, run, agent, to, from)
	}
	if len(run.differ) > 0 {
		a.sayDiffer(now, "Moved "+agent+" to "+to, run.differ, to, from)
		holds = true
	}
	if len(run.keys) > 0 {
		_, target, _ := a.worktreeOf(run.pc.WorktreeID)
		a.sayKeysStayed(now, "Moved "+agent+" to "+to, run.keys, a.State.WorktreePlace(target), from)
		holds = true
	}
	if run.pc.Unconfirmed {
		a.apply(now, core.AddNotice{Notice: core.Notice{WorktreeID: from.ID,
			Title: core.MoveUnconfirmedTitle(agent, a.State.PlaceName(from.RemEnv), to),
			Body:  core.MoveUnconfirmedBody(a.State.PlaceName(from.RemEnv), core.PlacePath(from.Path)),
			Open:  core.OpenWorktree{ID: from.ID}, OpenLabel: "Show Worktree"}})
		holds = true
	}
	if a.startAlong(now, run, from.ID, own) {
		if end, ok := a.alongEnds[from.ID]; ok && holds {
			end.holds = true
			a.alongEnds[from.ID] = end
		}
		return
	}
	if holds {
		return
	}
	if len(from.Tabs) > 0 {
		a.sayOldFolderStays(now, "Moved "+agent+" to "+to, from)
		return
	}
	switch {
	case own && run.pc.RemoveThere:
		_, target, _ := a.worktreeOf(run.pc.WorktreeID)
		a.askFolderAside(now, core.SetFolderAside{WorktreeID: from.ID, Agent: agent, To: target.RemEnv, Result: run.result, Ignored: run.pc.Ignored, Move: run.pc.ID}, from)
	case run.pc.RemoveThere:
		_ = a.RemoveAfterMove(now, from.ID, "by the move to "+to, false, run.pc.WorktreeID)
	case own:
		a.leaveFolder(from, agent, to, run.result, run.endNotice, nil)
	}
}

func (a *App) sayDiffer(now time.Time, title string, differ []string, to string, from core.Worktree) {
	place, folder := a.State.PlaceName(from.RemEnv), core.PlacePath(from.Path)
	a.apply(now, core.AddNotice{Notice: core.Notice{Title: title + " · the old folder stays on " + place, WorktreeID: from.ID,
		Body: differWords(differ, to, place, folder),
		Open: core.OpenWorktree{ID: from.ID}, OpenLabel: "Show Files"}})
}

func differWords(differ []string, to, from, folder string) string {
	if len(differ) == 1 {
		return differ[0] + " differs on " + to + " and wasn't replaced: the one from " + from + " stays in " + folder + "."
	}
	return joinFew(differ) + " differ on " + to + " and weren't replaced: the ones from " + from + " stay in " + folder + "."
}

func (a *App) sayLeftFiles(now time.Time, run *continueRun, agent, to string, from core.Worktree) {
	place, folder := a.State.PlaceName(from.RemEnv), core.PlacePath(from.Path)
	title := "Moved " + agent + " to " + to + " · " + plural(len(run.left), "file", "files") + " changed on " + place + " after the copy: they stay in " + folder
	var body string
	switch {
	case len(run.left) == 1:
		body = run.left[0] + " changed on " + place + " during the move: it stays there, " + to + " has the earlier one."
	case len(run.left) > 1:
		body = joinFew(run.left) + " changed on " + place + " during the move: they stay there, " + to + " has the earlier ones."
	}
	if run.leftErr != nil {
		title = "Moved " + agent + " to " + to + " · its files are in both places"
		body = "Taking them out of " + folder + " on " + place + " failed. " + gitSaid("", run.leftErr)
	}
	a.apply(now, core.AddNotice{Notice: core.Notice{Title: title, Body: body, Info: true,
		Open: core.OpenWorktree{ID: from.ID}, OpenLabel: "Show Worktree"}})
}

func (a *App) sayOldFolderStays(now time.Time, title string, from core.Worktree) {
	stays := title + " · the old folder on " + a.State.PlaceName(from.RemEnv) + " stays: " + plural(len(from.Tabs), "tab is", "tabs are") + " open in it"
	show := core.NoticeAction{Label: "Show Worktree", Cmd: core.OpenWorktree{ID: from.ID}, Plain: true}
	for i := len(a.State.Notices) - 1; i >= 0; i-- {
		if n := a.State.Notices[i]; n.Title == title {
			n.Title = stays
			if n.Open == nil {
				n.Open, n.OpenLabel = show.Cmd, show.Label
			} else {
				n.Actions = append(n.Actions, show)
			}
			_ = a.Dispatch(now, core.UpdateNotice{Notice: n})
			return
		}
	}
	a.apply(now, core.AddNotice{Notice: core.Notice{Info: true, Until: now.Add(DoneNoticeFor), Title: stays,
		Open: core.OpenWorktree{ID: from.ID}, OpenLabel: "Show Worktree"}})
}

func (a *App) askFolderAside(now time.Time, c core.SetFolderAside, from core.Worktree) {
	if err := a.Dispatch(now, c); err != nil {
		a.apply(now, core.AddNotice{Notice: withMoveResult(core.Notice{Title: "Moved " + c.Agent + " to " + a.State.PlaceName(c.To),
			Body: asideFailedWords(from.Branch, a.State.PlaceName(from.RemEnv), errSentence(err))}, c.Result)})
	}
}

func asideFailedWords(branch, place, why string) string {
	return branch + "'s old folder on " + place + " stays as it was: bento couldn't move it to its trash. " + why + " Remove Worktree, in its row's menu, removes it."
}

func (a *App) setFolderAside(ev core.SetFolderAsideRequested) {
	sp, from, ok := a.worktreeOf(ev.WorktreeID)
	if !ok || from.Removing {
		a.asideEnded(ev.WorktreeID, ev.Move, from.Path, "stays: it is being removed")
		return
	}
	var target core.Worktree
	for _, w := range sp.Worktrees {
		if w.Branch == from.Branch && w.RemEnv == ev.To && w.ID != from.ID {
			target = w
		}
	}
	place, to := a.State.PlaceName(from.RemEnv), a.State.PlaceName(ev.To)
	dir, tdir := expandHome(a.Files, from.Path), expandHome(a.Files, target.Path)
	title := "Moved " + ev.Agent + " to " + to
	composeOf := a.composeOf(from)
	keepWhy := a.State.WorktreePlace(from).KeepsOldFolderWhy()
	a.background(func() {
		composeOf(true)
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		r := a.gitAt(dir)
		var dirty []string
		moved := false
		dirty, err := a.dirtyPaths(ctx, dir)
		if err == nil && target.ID != "" {
			moved, err = a.movedAfter(ctx, r, a.gitAt(tdir))
		}
		if err == nil && len(ev.Ignored) > 0 && target.ID != "" {
			var left []string
			if left, err = a.ignoredLeft(ctx, dir, tdir, ev.Ignored); err == nil {
				dirty = append(dirty, left...)
			}
		}
		trash := ""
		var left []string
		if err == nil && len(dirty) == 0 && !moved {
			left, err = a.ignoredStayed(ctx, dir, ev.Ignored)
		}
		if err == nil && len(dirty) == 0 && !moved && ev.KeepIfIgnored && len(left) > 0 {
			a.post(func() {
				a.asideEnded(from.ID, ev.Move, from.Path, "stays: files git ignores stay in it")
				a.leaveFolder(from, ev.Agent, to, ev.Result, core.Notice{}, left)
			})
			return
		}
		if err == nil && len(dirty) == 0 && !moved {
			switch {
			case keepWhy != "":
				err = errors.New(strings.TrimSuffix(keepWhy, "."))
			case !worktree.Keepable(a.Files, r, dir):
				err = errors.New("bento's trash on " + place + " is on another disk than the folder, so bento can't move it in")
			default:
				trash, err = worktree.AsideOf(a.Files, ctx, r, dir, a.now())
			}
		}
		a.post(func() {
			now := a.now()
			if err != nil || len(dirty) > 0 || moved {
				defer a.asideEnded(from.ID, ev.Move, from.Path, "stays")
			}
			switch {
			case err != nil:
				a.apply(now, core.AddNotice{Notice: withMoveResult(core.Notice{Title: title,
					Body: asideFailedWords(from.Branch, place, gitSaid("", err))}, ev.Result)})
			case len(dirty) > 0 || moved:
				what := from.Branch + " on " + place + " got commits after the move"
				if len(dirty) > 0 {
					what = plural(len(dirty), "file", "files") + " changed in " + from.Branch + " on " + place + " after the move: " + strings.Join(baseNames(dirty, 3), ", ")
				}
				a.apply(now, core.AddNotice{Notice: core.Notice{Title: "The old folder stays on " + place, WorktreeID: from.ID,
					Body: what + ".",
					Actions: []core.NoticeAction{{Label: "Show Files", Cmd: core.OpenWorktree{ID: from.ID}},
						{Label: "Remove Anyway…", Plain: true, Cmd: a.State.AskRemove(from)}}}})
			default:
				a.setAsideTo(ev, sp.ID, from, title, place, dir, trash, left)
			}
		})
	})
}

func (a *App) setAsideTo(ev core.SetFolderAsideRequested, space core.ID, from core.Worktree, title, place, dir, trash string, left []string) {
	now := a.now()
	if err := a.Dispatch(now, core.AddSetAside{Folder: core.SetAsideFolder{SpaceID: space, RemEnv: from.RemEnv, Path: from.Path, Trash: trash, Branch: from.Branch, Agent: ev.Agent, To: ev.To, At: now, Left: left}}); err != nil {
		a.asideEnded(from.ID, ev.Move, from.Path, "stays")
		a.apply(now, core.AddNotice{Notice: withMoveResult(core.Notice{Title: title, Body: asideFailedWords(from.Branch, place, errSentence(err))}, ev.Result)})
		return
	}
	id := a.State.SetAside[len(a.State.SetAside)-1].ID
	saved := a.flushSynced()
	a.background(func() {
		err := saved()
		var changed []string
		if err == nil {
			if a.beforeAsideRename != nil {
				a.beforeAsideRename()
			}
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			changed, err = a.dirtyPaths(ctx, dir)
			cancel()
		}
		if err == nil && len(changed) == 0 {
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			a.changeCheckout([]string{dir, trash}, func() { err = a.Worktrees.SetAsideTo(ctx, dir, trash) })
			cancel()
		}
		a.post(func() {
			now := a.now()
			outcome := "set aside at " + trash
			defer func() { a.asideEnded(from.ID, ev.Move, from.Path, outcome) }()
			e := RemoveLogEntry{Kind: "set aside after a move", Worktree: spaceNameIn(a.State, space) + "/" + from.Branch, Tool: "rename",
				ID: from.ID, Place: place, Path: from.Path, Who: "by the move of " + ev.Agent + " to " + a.State.PlaceName(ev.To),
				Look: "nothing changed after the move", Deleted: trash, Outcome: "set aside"}
			if len(left) > 0 {
				e.Look += "; files git ignores left in it: " + joinFew(left)
			}
			switch {
			case err != nil:
				e.Look, e.Outcome, e.Error = "", "failed", err.Error()
			case len(changed) > 0:
				e.Look, e.Outcome = plural(len(changed), "file", "files")+" changed after the move: "+joinFew(changed), "stays"
			}
			a.logRemoval(e)
			if err == nil && len(changed) > 0 {
				outcome = "stays: " + e.Look
				_ = a.Dispatch(now, core.ForgetSetAside{ID: id})
				a.apply(now, core.AddNotice{Notice: core.Notice{Title: "The old folder stays on " + place, WorktreeID: from.ID,
					Body: plural(len(changed), "file", "files") + " changed in " + from.Branch + " on " + place + " after the move: " + strings.Join(baseNames(changed, 3), ", ") + ".",
					Actions: []core.NoticeAction{{Label: "Show Files", Cmd: core.OpenWorktree{ID: from.ID}},
						{Label: "Remove Anyway…", Plain: true, Cmd: a.State.AskRemove(from)}}}})
				return
			}
			if err != nil {
				outcome = "stays: " + err.Error()
				_ = a.Dispatch(now, core.ForgetSetAside{ID: id})
				a.apply(now, core.AddNotice{Notice: withMoveResult(core.Notice{Title: title,
					Body: asideFailedWords(from.Branch, place, gitSaid("", err))}, ev.Result)})
				return
			}
			if a.beforeAsideLeave != nil {
				a.beforeAsideLeave()
			}
			restore := []core.NoticeAction{{Label: "Restore", Cmd: core.RestoreSetAside{ID: id}}}
			if err := a.leaveAsideRow(now, from.ID); err != nil {
				outcome = "in bento's trash at " + trash + ", its row stays: " + err.Error()
				a.apply(now, core.AddNotice{Notice: withMoveResult(core.Notice{Title: title, Body: from.Branch + "'s old folder on " + place + " is in bento's trash, but bento couldn't take its row off the list (" + said.Of(err) + "). Restore brings the folder back under that row.",
					Actions: restore}, ev.Result)})
				return
			}
			_ = a.Dispatch(now, core.SetAsideEnded{ID: id})
			if f, ok := a.setAsideOf(id); ok {
				a.dropLeftBranch(f, ev.Move)
			}
			body := from.Branch + "'s old folder is set aside: kept 7 days in bento's trash on " + place + ". Restore brings it back."
			if len(left) > 0 {
				body = from.Branch + "'s old folder is set aside, with " + core.NamesAndMore(left, 2) + " in it: kept 7 days in bento's trash on " + place + ". Restore brings it back."
			}
			a.apply(now, core.AddNotice{Notice: withMoveResult(core.Notice{Title: title, Info: true, Body: body, Actions: restore}, ev.Result)})
		})
	})
}

func (a *App) leaveAsideRow(now time.Time, wt core.ID) error {
	if _, _, ok := a.worktreeOf(wt); !ok {
		return nil
	}
	return a.Dispatch(now, core.LeaveFolder{WorktreeID: wt})
}

func (a *App) ignoredStayed(ctx context.Context, dir string, taken []string) ([]string, error) {
	paths, err := a.ignoredOf(ctx, dir)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, p := range paths {
		if gitdiff.IsCache(p) || slices.ContainsFunc(taken, func(q string) bool { return strings.TrimSuffix(q, "/") == strings.TrimSuffix(p, "/") }) {
			continue
		}
		out = append(out, p)
	}
	return out, nil
}

func (a *App) ignoredLeft(ctx context.Context, dir, tdir string, paths []string) ([]string, error) {
	if err := a.lookFailed("ignored"); err != nil {
		return nil, err
	}
	var here []string
	for _, p := range paths {
		if _, err := a.Files.Lstat(filepath.Join(dir, strings.TrimSuffix(p, "/"))); err == nil {
			here = append(here, p)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}
	if len(here) == 0 {
		return nil, nil
	}
	plan, differ, err := gitdiff.PlanIgnored(ctx, a.Files, dir, tdir, here)
	if err != nil {
		return nil, err
	}
	left := differ
	for _, w := range plan {
		if w.Sum != "dir" {
			left = append(left, w.Path)
		}
	}
	return left, nil
}

func (a *App) asideEnded(wt, move core.ID, path, outcome string) {
	_ = a.Dispatch(a.now(), core.FolderAsideEnded{WorktreeID: wt})
	if a.MoveLog == nil {
		return
	}
	e := a.moveLogEntry(&continueRun{pc: core.PendingContinue{From: wt, Moves: true}}, "old folder", nil)
	e.FromPath, e.Outcome, e.MoveID = cmp.Or(e.FromPath, path), outcome, move
	a.background(a.MoveLog.Next(e))
}

func spaceNameIn(s *core.State, id core.ID) string {
	sp, _ := s.Space(id)
	return sp.Name
}

func (a *App) movedAfter(ctx context.Context, r, moved git.Repo) (bool, error) {
	if err := a.lookFailed("commits"); err != nil {
		return false, err
	}
	h, err := r.Head(ctx)
	if err != nil {
		return false, err
	}
	th, err := moved.Head(ctx)
	if err != nil {
		return false, err
	}
	if h.Oid == th.Oid {
		return false, nil
	}
	in, err := moved.IsAncestor(ctx, h.Oid, th.Oid)
	if err != nil {
		return false, err
	}
	return !in, nil
}

func baseNames(paths []string, n int) []string {
	var out []string
	for _, p := range paths[:min(n, len(paths))] {
		out = append(out, filepath.Base(p))
	}
	if len(paths) > n {
		out = append(out, strconv.Itoa(len(paths)-n)+" more")
	}
	return out
}

func (a *App) finishSetAsides() {
	for _, f := range a.State.SetAside {
		var row core.Worktree
		if sp, ok := a.State.Space(f.SpaceID); ok && !f.Ended {
			for _, w := range sp.Worktrees {
				if w.RemEnv == f.RemEnv && w.Path == f.Path && w.Branch == f.Branch {
					row = w
				}
			}
		}
		f := f
		trash, path := expandHome(a.Files, f.Trash), expandHome(a.Files, f.Path)
		a.background(func() {
			_, terr := a.Files.Lstat(trash)
			inTrash := terr == nil
			var formErr error
			oldForm := false
			if inTrash {
				ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
				a.changeCheckout([]string{trash, path}, func() { oldForm, formErr = a.Worktrees.KeepAsideForm(ctx, trash, path) })
				cancel()
			}
			_, perr := a.Files.Lstat(path)
			var proof error
			if !inTrash && perr != nil {
				proof = a.parentAnswers(path, f.Path)
			}
			a.post(func() {
				now := a.now()
				place := a.State.PlaceName(f.RemEnv)
				if formErr != nil {
					log.Printf("bento: the old folder of %s on %s, set aside at %s, keeps its old form: %v", f.Branch, place, f.Trash, formErr)
				}
				defer func() {
					if g, ok := a.setAsideOf(f.ID); ok && inTrash && g.Ended && !g.BranchDone {
						a.dropLeftBranch(g, "")
					}
				}()
				switch {
				case f.Ended:
				case terr != nil && !errors.Is(terr, fs.ErrNotExist), proof != nil:
				case inTrash && (perr == nil || oldForm && row.ID == ""):
					_ = a.Dispatch(now, core.SetAsideEnded{ID: f.ID})
				case inTrash:
					body := f.Branch + "'s old folder is set aside: kept 7 days in bento's trash on " + place + ". Restore brings it back."
					err := a.leaveAsideRow(now, row.ID)
					if err != nil {
						body = f.Branch + "'s old folder on " + place + " is in bento's trash, but bento couldn't take its row off the list (" + said.Of(err) + "). Restore brings the folder back under that row."
					} else {
						_ = a.Dispatch(now, core.SetAsideEnded{ID: f.ID})
					}
					a.apply(now, core.AddNotice{Notice: core.Notice{Title: "bento quit while it set the old folder of " + f.Branch + " aside", Info: true, Body: body,
						Actions: []core.NoticeAction{{Label: "Restore", Cmd: core.RestoreSetAside{ID: f.ID}}}}})
				case !inTrash:
					_ = a.Dispatch(now, core.ForgetSetAside{ID: f.ID})
					title, body := "bento quit before it set the old folder of "+f.Branch+" on "+place+" aside", "It stays at "+core.PlacePath(f.Path)+", a worktree of "+f.Branch+" as before."
					if errors.Is(perr, fs.ErrNotExist) {
						title = "bento can't find " + f.Branch + "'s old folder on " + place
						body = "bento quit while it moved it to its trash; it is neither there nor at " + core.PlacePath(f.Path) + ", and bento deleted nothing. " + f.Branch + "'s commits are in the repository."
					}
					a.apply(now, core.AddNotice{Notice: core.Notice{Title: title, Info: true, Body: body}})
				}
			})
		})
	}
}

func (a *App) setAsideOf(id core.ID) (core.SetAsideFolder, bool) {
	i := slices.IndexFunc(a.State.SetAside, func(f core.SetAsideFolder) bool { return f.ID == id })
	if i < 0 {
		return core.SetAsideFolder{}, false
	}
	return a.State.SetAside[i], true
}

func (a *App) restoreSetAside(f core.SetAsideFolder) {
	if waiting, running := a.leftDrops[f.ID]; running {
		a.leftDrops[f.ID] = append(waiting, func() { a.restoreSetAside(f) })
		return
	}
	place := a.State.PlaceName(f.RemEnv)
	folder := f.Path
	if _, remote, ok := remenv.SplitRemEnvPath(f.Path); ok {
		folder = remote
	}
	a.background(func() {
		var back worktree.Restored
		var err error
		trash, path := expandHome(a.Files, f.Trash), expandHome(a.Files, f.Path)
		a.changeCheckout([]string{trash, path}, func() { back, err = a.Worktrees.Restore(trash, path, f.Branch) })
		a.post(func() {
			now := a.now()
			if err != nil {
				a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Couldn't restore " + f.Branch + "'s old folder on " + place, Body: errSentence(err)}})
				return
			}
			_ = a.Dispatch(now, core.ForgetSetAside{ID: f.ID, Back: true})
			on := "no longer a worktree of " + f.Branch
			switch {
			case back.Branch != "":
				on = "on " + back.Branch
			case back.In != "":
				on += ": " + f.Branch + " is checked out in " + core.PlacePath(back.In)
			case back.Moved != "":
				on += ": " + f.Branch + " moved on since"
			}
			with := ""
			if len(f.Left) > 0 {
				with = " with " + core.NamesAndMore(f.Left, 2)
			}
			a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Restored " + f.Branch + "'s old folder on " + place, Info: true,
				Body: "It is at " + folder + " again" + with + ", " + on + ". " + cmp.Or(f.Agent, string(core.AgentClaude)) + " stays on " + a.State.PlaceName(f.To) + "."}})
		})
	})
}

type detacher interface {
	DetachHead(ctx context.Context) error
}

func (a *App) leaveFolder(wt core.Worktree, agent, to string, result core.MoveResult, ended core.Notice, stays []string) {
	place := a.State.PlaceName(wt.RemEnv)
	folder := core.PlacePath(wt.Path)
	dir := expandHome(a.Files, wt.Path)
	composeOf := a.composeOf(wt)
	a.background(func() {
		composeOf(true)
		var err error
		if d, ok := a.gitAt(dir).(detacher); ok {
			err = d.DetachHead(context.Background())
		} else {
			err = errors.New("its git can't leave a checkout with no branch")
		}
		a.post(func() {
			title := "Moved " + agent + " to " + to
			if err == nil {
				err = a.Dispatch(a.now(), core.LeaveFolder{WorktreeID: wt.ID})
			}
			if ended.Title != "" {
				n := ended
				n.Body = strings.TrimSpace(n.Body) + " " + leftFolderWords(wt.Branch, place, folder, to, stays)
				if !n.Until.IsZero() {
					n.Until = a.now().Add(DoneNoticeFor)
				}
				if err != nil {
					n.Info = false
					n.Body = strings.TrimSpace(ended.Body) + " " + leftFolderFailedWords(wt.Branch, place, err)
				}
				for _, old := range a.State.Notices {
					if old.Title == ended.Title && old.Body == ended.Body {
						_ = a.Dispatch(a.now(), core.DismissNotice{ID: old.ID})
					}
				}
				a.apply(a.now(), core.AddNotice{Notice: n})
				return
			}
			if err != nil {
				a.apply(a.now(), core.AddNotice{Notice: withMoveResult(core.Notice{Title: title,
					Body: leftFolderFailedWords(wt.Branch, place, err)}, result)})
				return
			}
			a.apply(a.now(), core.AddNotice{Notice: withMoveResult(core.Notice{Title: title, Info: true,
				Body: leftFolderWords(wt.Branch, place, folder, to, stays)}, result)})
		})
	})
}

func leftFolderWords(branch, place, folder, to string, stays []string) string {
	return branch + "'s old folder stays on " + place + ", at " + folder + staysWords(stays) + ". It is no longer a worktree of " + branch + ": " + branch + " is on " + to +
		" now. bento lists it nowhere: delete the folder once you have what you need."
}

func leftFolderFailedWords(branch, place string, err error) string {
	return branch + "'s old folder on " + place + " stays a worktree of " + branch + ": git couldn't take it off " + branch + ". " + gitSaid("", err)
}

func staysWords(stays []string) string {
	if len(stays) == 0 {
		return ""
	}
	return ", with " + core.NamesAndMore(stays, 2) + " in it: files git ignores the move didn't take"
}

func moveOwnCommits(ctx context.Context, there git.Repo, tip git.Oid, left []git.Oid, here git.Repo, head git.Oid, mac git.Repo) ([]git.CommitInfo, error) {
	if tip == "" || tip == head || slices.Contains(left, tip) {
		return nil, nil
	}
	own, q, err := ownOfTip(ctx, there, tip, left, here, head)
	if err != nil || len(own) == 0 {
		return own, err
	}
	own, err = withoutLanded(ctx, there, q, own)
	if err != nil || len(own) == 0 {
		return own, err
	}
	return withoutMacMain(ctx, mac, own), nil
}

func withoutMacMain(ctx context.Context, mac git.Repo, own []git.CommitInfo) []git.CommitInfo {
	held, err := macMainHolds(ctx, mac, own)
	if err != nil {
		log.Printf("move: This Mac's main couldn't be read for the own-commits check, only the target's main counts: %v", err)
		return own
	}
	return slices.DeleteFunc(own, func(c git.CommitInfo) bool { return held[c.Oid] })
}

func (a *App) macRepoAt(dir string) git.Repo {
	if dir == "" {
		return nil
	}
	return a.gitAt(dir)
}

func macMainHolds(ctx context.Context, mac git.Repo, commits []git.CommitInfo) (map[git.Oid]bool, error) {
	if mac == nil {
		return nil, nil
	}
	def := worktree.DefaultBranchIn(ctx, mac)
	mains := []git.Ref{git.Ref("refs/heads/" + def), git.Ref("refs/remotes/origin/" + def)}
	refs := slices.Clone(mains)
	for _, c := range commits {
		refs = append(refs, git.Ref(c.Oid))
	}
	got, err := mac.Resolve(ctx, refs...)
	if err != nil {
		return nil, err
	}
	var tips, here []git.Oid
	for _, ref := range mains {
		if o := got[ref]; o != "" {
			tips = append(tips, o)
		}
	}
	for _, c := range commits {
		if got[git.Ref(c.Oid)] != "" {
			here = append(here, c.Oid)
		}
	}
	if len(tips) == 0 || len(here) == 0 {
		return nil, nil
	}
	not, err := mac.Log(ctx, git.LogQuery{Include: here, Exclude: tips})
	if err != nil {
		return nil, err
	}
	out := make(map[git.Oid]bool, len(here))
	for _, o := range here {
		out[o] = true
	}
	for _, c := range not {
		delete(out, c.Oid)
	}
	return out, nil
}

func ownOfTip(ctx context.Context, there git.Repo, tip git.Oid, left []git.Oid, here git.Repo, head git.Oid) ([]git.CommitInfo, git.LogQuery, error) {
	defThere := worktree.DefaultBranch(there)
	q := git.LogQuery{Include: []git.Oid{tip}, ExcludeRefs: []string{"refs/heads/" + defThere, "refs/remotes/origin/" + defThere}, Limit: 500}
	for _, l := range left {
		if got, err := there.Resolve(ctx, git.Ref(l)); err == nil && got[git.Ref(l)] != "" {
			q.Exclude = append(q.Exclude, l)
		}
	}
	if got, err := there.Resolve(ctx, git.Ref(head)); err == nil && got[git.Ref(head)] != "" {
		picked := q
		picked.CherryPickFrom = head
		log, err := there.Log(ctx, picked)
		if err != nil {
			return nil, q, err
		}
		all := q
		all.Exclude, all.Files = append(slices.Clone(q.Exclude), head), true
		every, err := there.Log(ctx, all)
		if err != nil {
			return nil, q, err
		}
		for _, c := range every {
			if len(c.Parents) <= 1 && len(c.Files) == 0 && !slices.ContainsFunc(log, func(l git.CommitInfo) bool { return l.Oid == c.Oid }) {
				log = append(log, c)
			}
		}
		return log, q, nil
	}
	log, err := there.Log(ctx, q)
	if err != nil || len(log) == 0 {
		return nil, q, err
	}
	defHere := worktree.DefaultBranch(here)
	mine := map[git.Oid]bool{}
	ours, err := here.Log(ctx, git.LogQuery{Include: []git.Oid{head}, ExcludeRefs: []string{"refs/heads/" + defHere, "refs/remotes/origin/" + defHere}, Limit: 500})
	if err != nil {
		return nil, q, err
	}
	for _, c := range ours {
		mine[c.Oid] = true
	}
	return slices.DeleteFunc(log, func(c git.CommitInfo) bool { return mine[c.Oid] }), q, nil
}

func withoutLanded(ctx context.Context, there git.Repo, q git.LogQuery, own []git.CommitInfo) ([]git.CommitInfo, error) {
	def := worktree.DefaultBranch(there)
	refs := []git.Ref{git.Ref("refs/heads/" + def), git.Ref("refs/remotes/origin/" + def)}
	got, err := there.Resolve(ctx, refs...)
	if err != nil {
		return nil, err
	}
	files := q
	files.ExcludeRefs, files.Files = nil, true
	files.Exclude = slices.Clone(q.Exclude)
	for _, ref := range refs {
		if o := got[ref]; o != "" {
			files.Exclude = append(files.Exclude, o)
		}
	}
	withFiles, err := there.Log(ctx, files)
	if err != nil {
		return nil, err
	}
	patched := map[git.Oid]bool{}
	for _, c := range withFiles {
		patched[c.Oid] = len(c.Parents) <= 1 && len(c.Files) > 0
	}
	landed := map[git.Oid]bool{}
	seen := map[git.Oid]bool{}
	for _, ref := range refs {
		d := got[ref]
		if d == "" || seen[d] {
			continue
		}
		seen[d] = true
		rest := git.LogQuery{Include: q.Include, Exclude: slices.Clone(q.Exclude), CherryPickFrom: d, Limit: q.Limit}
		unmatched, err := there.Log(ctx, rest)
		if err != nil {
			return nil, err
		}
		if len(unmatched) >= q.Limit {
			continue
		}
		left := map[git.Oid]bool{}
		for _, c := range unmatched {
			left[c.Oid] = true
		}
		for _, c := range own {
			if !left[c.Oid] && patched[c.Oid] {
				landed[c.Oid] = true
			}
		}
	}
	return slices.DeleteFunc(own, func(c git.CommitInfo) bool { return landed[c.Oid] }), nil
}

func hasOwnCommits(ctx context.Context, there git.Repo, tip git.Oid, left []git.Oid, here git.Repo, head git.Oid, mac git.Repo) (bool, error) {
	own, err := moveOwnCommits(ctx, there, tip, left, here, head, mac)
	return len(own) > 0, err
}

func ownTips(wt core.Worktree, place core.ID, branch string, tries []core.StoppedTry) []git.Oid {
	var out []git.Oid
	if t := wt.LeftTipAt(place, branch); t != "" {
		out = append(out, git.Oid(t))
	}
	for _, t := range tries {
		if t.Branch == branch && t.Head != "" {
			out = append(out, git.Oid(t.Head))
		}
	}
	return out
}

func alsoOn(ctx context.Context, there git.Repo, branch string, own []git.CommitInfo) map[git.Oid]string {
	out := map[git.Oid]string{}
	refs, err := there.Refs(ctx, "refs/heads/", "refs/remotes/")
	if err != nil {
		return out
	}
	origin := git.Ref("refs/remotes/origin/" + branch)
	slices.SortStableFunc(refs, func(x, y git.RefInfo) int {
		return cmp.Compare(btoi(x.Name != origin), btoi(y.Name != origin))
	})
	for _, c := range own {
		for _, r := range refs {
			if r.Name == git.Ref("refs/heads/"+branch) || r.Oid == "" || strings.HasSuffix(string(r.Name), "/HEAD") {
				continue
			}
			if in, err := there.IsAncestor(ctx, c.Oid, r.Oid); err == nil && in {
				out[c.Oid] = strings.TrimPrefix(strings.TrimPrefix(string(r.Name), "refs/heads/"), "refs/remotes/")
				break
			}
		}
	}
	return out
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (a *App) saidReplaced(now time.Time, run *continueRun, agent, to string) {
	_, wt, ok := a.worktreeOf(run.pc.WorktreeID)
	if !ok {
		return
	}
	a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Moved " + agent + " to " + to + " · replaced " + wt.Branch + " there", Info: true,
		Body:    wt.Branch + " on " + to + " had commits " + agent + "'s branch didn't; bento kept them there. Undo puts " + wt.Branch + " on " + to + " back to them.",
		Actions: []core.NoticeAction{{Label: "Undo", Cmd: core.UndoReplace{WorktreeID: wt.ID, Ref: string(run.replaced)}}}}})
}

func (a *App) saidKeptTip(now time.Time, run *continueRun, title, to string) {
	_, wt, ok := a.worktreeOf(run.pc.WorktreeID)
	if !ok {
		return
	}
	line := wt.Branch + " on " + to + " had a commit of its own; bento kept it there."
	if !a.addToNotice(now, cmp.Or(run.endNotice.Title, title), line) {
		a.apply(now, core.AddNotice{Notice: core.Notice{Title: title, Info: true, Until: now.Add(DoneNoticeFor), Body: line}})
	}
	if a.MoveLog != nil {
		e := a.moveLogEntry(run, "kept-tip", nil)
		e.Kept = string(run.keptTip)
		a.background(a.MoveLog.Next(e))
	}
}

func (a *App) undoReplace(ev core.UndoReplaceRequested) {
	_, wt, ok := a.worktreeOf(ev.WorktreeID)
	if !ok {
		return
	}
	place := a.State.PlaceName(wt.RemEnv)
	dir := expandHome(a.Files, wt.Path)
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		r := a.gitAt(dir)
		ref := git.Ref(ev.Ref)
		got, err := r.Resolve(ctx, ref)
		if err == nil && got[ref] == "" {
			err = errors.New("the commits bento kept of it are gone")
		}
		var h git.Head
		if err == nil {
			h, err = r.Head(ctx)
		}
		if err == nil {
			_, err = keepReplaced(ctx, r, wt.Branch, string(h.Oid), a.now())
		}
		if err == nil {
			err = r.Reset(ctx, got[ref], git.Keep)
		}
		a.post(func() {
			if err != nil {
				a.apply(a.now(), core.AddNotice{Notice: core.Notice{Title: "Couldn't undo the replace of " + wt.Branch + " on " + place, Body: gitSaid("", err)}})
				return
			}
			a.refreshChanges(wt.ID)
			a.apply(a.now(), core.AddNotice{Notice: core.Notice{Title: wt.Branch + " on " + place + " is back at its own commits", Info: true,
				Body: "What the move put on " + wt.Branch + " is kept there too; uncommitted files stayed."}})
		})
	})
}

func (a *App) readMoveThere(src, main, branch string, left []git.Oid) []core.MoveCommit {
	out, _, _ := a.readMoveThereCapped(src, main, branch, left, "")
	return out
}

const moveThereReadFor = 30 * time.Second

func (a *App) readMoveThereCapped(src, main, branch string, left []git.Oid, mac string) (out []core.MoveCommit, capped bool, unread string) {
	ctx, cancel := context.WithTimeout(context.Background(), moveThereReadFor)
	defer cancel()
	why := func(what string, err error) string {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return what + ": no answer in " + strconv.Itoa(int(moveThereReadFor.Seconds())) + " s"
		}
		return what + ": " + gitSaid("", err)
	}
	dst, own := a.gitAt(main), a.gitAt(src)
	ref := git.Ref("refs/heads/" + branch)
	got, err := dst.Resolve(ctx, ref)
	if err != nil {
		if a.noRepoYet(main) {
			return nil, false, ""
		}
		return nil, false, why("its tip there", err)
	}
	if got[ref] == "" {
		return nil, false, ""
	}
	h, err := own.Head(ctx)
	if err != nil {
		return nil, false, why("the moving worktree's last commit", err)
	}
	there, err := moveOwnCommits(ctx, dst, got[ref], left, own, h.Oid, a.macRepoAt(mac))
	if err != nil {
		return nil, false, why("its commits there", err)
	}
	if len(there) == 0 {
		return nil, false, ""
	}
	capped = len(there) > core.MoveThereCap
	there = there[:min(len(there), core.MoveThereCap)]
	also := alsoOn(ctx, dst, branch, there)
	earlier := agentCommitKeys(ctx, own, h.Oid)
	for _, c := range there {
		mc := core.MoveCommit{Oid: cmp.Or(c.Short, string(c.Oid)[:min(7, len(c.Oid))]), Subject: c.Subject, Author: c.Author.Name, When: agoText(a.now().Sub(c.Author.When)) + " ago",
			LooksEarlier: earlier[commitKey(c)]}
		if on := also[c.Oid]; on != "" {
			mc.Elsewhere = "also on " + on
		}
		out = append(out, mc)
	}
	return out, capped, ""
}

func commitKey(c git.CommitInfo) string {
	return strconv.FormatInt(c.Author.When.Unix(), 10) + " " + c.Subject
}

func agentCommitKeys(ctx context.Context, here git.Repo, head git.Oid) map[string]bool {
	def := worktree.DefaultBranch(here)
	ours, err := here.Log(ctx, git.LogQuery{Include: []git.Oid{head}, ExcludeRefs: []string{"refs/heads/" + def, "refs/remotes/origin/" + def}, Limit: 500})
	out := map[string]bool{}
	if err != nil {
		return out
	}
	for _, c := range ours {
		out[commitKey(c)] = true
	}
	return out
}

func noRoom(err error) bool {
	return errors.Is(err, syscall.ENOSPC) || strings.Contains(strings.ToLower(err.Error()), "no space left on device")
}

type copyStopped struct {
	copied, total int64
	err           error
}

func (e copyStopped) Error() string { return e.err.Error() }
func (e copyStopped) Unwrap() error { return e.err }

const ignoredToldEvery = 250 * time.Millisecond

func (a *App) ignoredSize(s continueSide, keys []string) int64 {
	size := func(paths []string) (total int64) {
		for _, p := range paths {
			n, _, _ := gitdiff.SizeUpTo(a.Files, filepath.Join(s.src, strings.TrimSuffix(p, "/")), 1<<62)
			total += n
		}
		return total
	}
	return max(size(s.ignored)-size(keys), 0)
}

func (a *App) ignoredTold(s continueSide, verb string, total int64) func(done int64) {
	if total <= 0 {
		return func(int64) {}
	}
	var told time.Time
	tell := func(done int64) {
		now := a.now()
		if now.Sub(told) < ignoredToldEvery && done < total {
			return
		}
		told = now
		words := "0"
		if done > 0 {
			words = core.SizeWords(done)
		}
		s.steps.stepSent(stepIgnored(s), plural(len(s.ignored), "file", "files")+" · "+verb+words+" of "+core.SizeWords(total), done, total)
	}
	tell(0)
	return tell
}

func (a *App) ignoredRead(s continueSide, total int64) func(size int64) {
	tell := a.ignoredTold(s, "read ", total)
	var done int64
	return func(size int64) {
		done += size
		tell(done)
	}
}

func (a *App) copyIgnored(s continueSide, plan []gitdiff.Wrote, total int64) error {
	c := ignoredCopy{on: a.ignoredTold(s, "", total)}
	ctx := s.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	if s.record != nil && len(plan) > 0 {
		var saved time.Time
		c.wroteNow = func(wrote []gitdiff.Wrote) {
			if time.Since(saved) < time.Second {
				return
			}
			saved = time.Now()
			if err := s.record(ctx, gitdiff.MarkWritten(plan, wrote)); err != nil {
				log.Printf("move: the record of what it copied to %s so far couldn't be saved: %v", s.to, err)
			}
		}
	}
	err := a.resumingCopy(ctx, s, func(ctx context.Context) error { return c.once(ctx, a, s) })
	if err != nil && ctx.Err() != nil {
		err = errStartCancelled
	}
	if err == nil {
		return nil
	}
	if c.cut != "" {
		_ = gitdiff.RemoveInside(a.Files, s.dst, c.cut)
	}
	if back, terr := gitdiff.TakeBack(context.Background(), a.Files, nil, s.dst, s.src, c.wrote); terr != nil || back.Stays() {
		log.Printf("move: of the ignored files copied to %s, these stay: %+v (%v)", s.to, back, terr)
	}
	if errors.Is(err, errStartCancelled) {
		return err
	}
	return copyStopped{copied: c.copied, total: total, err: moveStepFailed(s.copyFailedWords("the files git ignores", err), err)}
}

func (a *App) alongNames(pane core.ID, named []core.ID) []string {
	var out []string
	for _, other := range a.State.MoveAlong(pane) {
		name := a.callerAgentName(other)
		if !slices.Contains(named, other) {
			name = core.MoveAlongWords(name)
		}
		out = append(out, name)
	}
	return out
}

func (a *App) moveAgentItems(sc toolScope, items []map[string]any) ([]map[string]any, error) {
	var out []map[string]any
	for i, m := range items {
		list, ok := m["agents"].([]any)
		if !ok || len(list) == 0 {
			delete(m, "agents")
			out = append(out, m)
			continue
		}
		if arg(m, "agent") != "" {
			return nil, fmt.Errorf("item %d: agent or agents, not both", i+1)
		}
		var order []core.ID
		byWorktree := map[core.ID][]core.Agent{}
		for _, x := range list {
			ref, _ := x.(string)
			ag, err := a.restartTarget(sc, ref)
			if err != nil {
				return nil, fmt.Errorf("item %d: %w", i+1, err)
			}
			if _, seen := byWorktree[ag.WorktreeID]; !seen {
				order = append(order, ag.WorktreeID)
			}
			if !slices.ContainsFunc(byWorktree[ag.WorktreeID], func(o core.Agent) bool { return o.ID == ag.ID }) {
				byWorktree[ag.WorktreeID] = append(byWorktree[ag.WorktreeID], ag)
			}
		}
		for _, wt := range order {
			agents := byWorktree[wt]
			item := map[string]any{}
			for k, v := range m {
				item[k] = v
			}
			delete(item, "agents")
			item["agent"] = string(agents[0].ID)
			var named []string
			for _, ag := range agents {
				named = append(named, string(ag.PaneID))
			}
			list, _ := json.Marshal(named)
			item["named"] = string(list)
			out = append(out, item)
		}
	}
	return out, nil
}

func (a *App) tookInBranchFolder(key moveFactsKey, m *moveFactsRead, space core.ID, branch, path string) {
	a.takeInBranchFolder(space, branch, path)
	if a.moveFacts[key] == m {
		delete(a.moveFacts, key)
	}
}
