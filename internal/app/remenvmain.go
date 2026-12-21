package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

type remEnvMainSync struct {
	macDir, worktree string
	wt               core.ID
	wtName, place    string
	space, remEnv    core.ID
	names            map[string]string
	sp               core.Space
	replace          bool
	acted            int
}

func (s remEnvMainSync) actedKey() string { return string(s.space) + "\x00" + string(s.remEnv) }

func (a *App) mainActedNow(s *remEnvMainSync) {
	if a.mainActed == nil {
		a.mainActed = map[string]int{}
	}
	a.mainActed[s.actedKey()]++
	s.acted = a.mainActed[s.actedKey()]
}

func (s remEnvMainSync) nameOf(dir string) string {
	if n, ok := s.names[filepath.Clean(dir)]; ok {
		return n
	}
	return filepath.Base(dir)
}

type remEnvMainLeft struct {
	repo         string
	branch, had  string
	local        string
	theirs, ours int
	copies       int
	stuck        string
	named        []core.CommitNamed
}

func (l remEnvMainLeft) diff(s remEnvMainSync) core.RemEnvMainDiff {
	return core.RemEnvMainDiff{SpaceID: s.space, RemEnv: s.remEnv, Branch: l.branch, Theirs: l.theirs, Ours: l.ours, Copies: l.copies, Stuck: l.stuck, Named: l.named, There: l.had, Mac: l.local}
}

type remEnvMainMoved struct {
	branch, had, now string
	kept             git.Ref
}

func (a *App) remEnvMainSyncOf(macDir string, wt core.Worktree) (remEnvMainSync, bool) {
	if wt.RemEnv == "" {
		return remEnvMainSync{}, false
	}
	place := string(wt.RemEnv)
	if h, ok := a.State.RemEnv(wt.RemEnv); ok {
		place = h.Name
	}
	s := remEnvMainSync{macDir: macDir, worktree: wt.Path, wt: wt.ID, wtName: wt.DisplayName(), place: place, remEnv: wt.RemEnv}
	if sp, _, ok := a.worktreeOf(wt.ID); ok {
		s.space, s.sp = sp.ID, sp
		s.names = map[string]string{}
		for _, w := range sp.Worktrees {
			s.names[filepath.Clean(expandHome(a.Files, w.Path))] = w.DisplayName()
		}
	}
	s.acted = a.mainActed[s.actedKey()]
	return s, true
}

func (a *App) syncRemEnvMain(ctx context.Context, s remEnvMainSync) error {
	_, err := a.syncRemEnvMainSaid(ctx, s)
	return err
}

func (a *App) syncRemEnvMainSaid(ctx context.Context, s remEnvMainSync) (remEnvMainMoved, error) {
	moved, left, err := a.syncRemEnvMainOnce(ctx, s)
	if err == nil {
		a.post(func() { a.remEnvMainRead(s, left, false) })
	}
	return moved, err
}

func (a *App) remEnvMainRead(s remEnvMainSync, left *remEnvMainLeft, force bool) {
	if s.acted != a.mainActed[s.actedKey()] {
		return
	}
	if s.space != "" {
		if left == nil {
			a.apply(a.now(), core.ClearRemEnvMainDiff{SpaceID: s.space, RemEnv: s.remEnv})
		} else {
			a.apply(a.now(), core.SetRemEnvMainDiff{Diff: left.diff(s)})
		}
	}
	if left != nil {
		a.remEnvMainLeftNotice(s, *left, force)
	}
}

func (a *App) syncRemEnvMainOnce(ctx context.Context, s remEnvMainSync) (remEnvMainMoved, *remEnvMainLeft, error) {
	var moved remEnvMainMoved
	mac := a.gitAt(s.macDir)
	branch := worktree.DefaultBranch(mac)
	ref := "refs/heads/" + branch
	local := refAt(ctx, mac, ref)
	remEnv := a.realAt(s.worktree)
	had := refAt(ctx, remEnv, ref)
	moved.branch, moved.had, moved.now = branch, had, had
	if local == "" || had == local {
		return moved, nil, nil
	}
	var err error
	if refAt(ctx, remEnv, local) == "" {
		err = a.sendMainThere(ctx, s.macDir, remEnv, branch, had)
		if err == nil && refAt(ctx, remEnv, local) == "" {
			err = errors.New("this Mac's bundle didn't bring it")
		}
	}
	if err != nil {
		return moved, nil, fmt.Errorf("bringing this Mac's %s to the remote environment: %w", branch, err)
	}
	forward := true
	if had != "" {
		ahead, err := remEnv.IsAncestor(ctx, git.Oid(had), git.Oid(local))
		if err != nil {
			return moved, nil, fmt.Errorf("reading whether the remote environment's %s is in this Mac's: %w", branch, err)
		}
		if !ahead {
			forward = false
			was, err := wasMain(ctx, mac, ref, had)
			if err != nil {
				return moved, nil, fmt.Errorf("reading this Mac's %s's log: %w", branch, err)
			}
			if !was {
				d, err := mainDiffIn(ctx, remEnv, branch, had, local)
				if err != nil {
					return moved, nil, fmt.Errorf("reading the remote environment's %s: %w", branch, err)
				}
				was = d.theirs == 0
			}
			if !was && !s.replace {
				slog.Info("a remote environment's main has commits this Mac's lacks: left as it is", "branch", branch, "there", had, "mac", local, "worktree", s.worktree)
				left, err := mainLeft(ctx, remEnv, branch, had, local)
				return moved, left, err
			}
			kept := keptMainRef(branch, had)
			if refAt(ctx, remEnv, string(kept)) == "" {
				if err := remEnv.UpdateRef(ctx, kept, git.Oid(had), "", oswords.Say("bento: the remote environment's "+branch+" before this Mac's rewrote it")); err != nil {
					return moved, nil, fmt.Errorf("keeping the remote environment's %s as %s: %w", branch, kept, err)
				}
			}
			moved.kept = kept
			if !s.replace {
				if err := a.moveMainThere(ctx, s, remEnv, branch, had, local, false); err != nil {
					slog.Info("a remote environment's main this Mac rewrote stays: its checkout is in the way", "branch", branch, "worktree", s.worktree, "err", err)
					left, lerr := mainLeft(ctx, remEnv, branch, had, local)
					if left != nil && left.theirs == 0 {
						left.stuck = err.Error()
					}
					return remEnvMainMoved{branch: branch, had: had, now: had}, left, lerr
				}
				moved.now = local
				return moved, nil, nil
			}
		}
	}
	if err := a.moveMainThere(ctx, s, remEnv, branch, had, local, forward); err != nil {
		return moved, nil, err
	}
	moved.now = local
	return moved, nil, nil
}

func (a *App) sendMainThere(ctx context.Context, macDir string, remEnv git.Real, branch, had string) error {
	mac := a.realAt(macDir)
	revs := []string{"refs/heads/" + branch}
	for _, have := range []string{had, refAt(ctx, remEnv, "refs/remotes/origin/"+branch)} {
		if have != "" && refAt(ctx, mac, have) != "" {
			revs = append(revs, "^"+have)
		}
	}
	var b bytes.Buffer
	if err := mac.Bundle(ctx, &b, revs...); err != nil {
		return err
	}
	return remEnv.Unbundle(ctx, &b)
}

func (a *App) moveMainThere(ctx context.Context, s remEnvMainSync, remEnv git.Real, branch, had, to string, forward bool) error {
	dir, err := checkoutThere(ctx, remEnv, string(s.remEnv), branch)
	if err != nil {
		return fmt.Errorf("reading where %s is checked out on %s: %w", branch, s.place, err)
	}
	if dir == "" {
		return remEnv.UpdateRef(ctx, git.Ref("refs/heads/"+branch), git.Oid(to), git.Oid(had), oswords.Say("bento: this Mac's "+branch))
	}
	name := s.nameOf(dir)
	r := a.realAt(dir)
	if gitdiff.MainCutWaits(a.Files, ctx, r) {
		return errMainCutWaits(branch, s.place)
	}
	var main *gitdiff.MainAct
	if s.replace {
		main = &gitdiff.MainAct{Act: gitdiff.MainUse, Branch: branch, RemEnv: string(s.remEnv), Worktree: string(s.wt)}
	}
	if forward {
		res := gitdiff.RunUpdate(a.Files, ctx, r, gitdiff.Update{Ref: to, How: git.MergeFastForward, Main: main}, gitHooks(ctx, s.sp, r, dir), func(gitdiff.UpdateStep, time.Time) {})
		return mainUpdateRefused(res, name, s.place, "this Mac's "+branch)
	}
	st, err := r.Status(ctx, git.StatusOptions{})
	if err != nil {
		return fmt.Errorf("reading %s on %s: %w", name, s.place, err)
	}
	if len(st.Files) > 0 {
		return fmt.Errorf("%s is checked out in %s on %s, which has uncommitted changes: bento moves no branch under them. Commit them or put them aside there, then try again", branch, name, s.place)
	}
	if string(st.Head.Oid) != had {
		return fmt.Errorf("%s on %s moved meanwhile: nothing was moved", branch, s.place)
	}
	if main != nil {
		err = gitdiff.UndoMainUpdate(a.Files, ctx, r, dir, to, had, *main)
	} else {
		err = gitdiff.UndoUpdate(a.Files, ctx, r, dir, to, had)
	}
	var way *gitdiff.InTheWayError
	switch {
	case errors.As(err, &way):
		return fmt.Errorf("%s in %s on %s is a file git doesn't track where this Mac's %s has one: move it away, then try again", way.Path, name, s.place, branch)
	case errors.Is(err, gitdiff.ErrMovedOn):
		return fmt.Errorf("%s in %s on %s changed meanwhile: nothing was moved", branch, name, s.place)
	}
	return err
}

func mainUpdateRefused(res gitdiff.UpdateResult, name, place, ref string) error {
	switch {
	case res.Err == nil:
		return nil
	case len(res.InTheWay) > 0:
		return errors.New(ignoredInTheWayWords(res.InTheWay, res.InTheWayOwn, name, place, ref, res.Branch, "try again"))
	case res.Open != "":
		return fmt.Errorf("a %s is open in %s on %s: finish or abort it first (git %s --continue or --abort), then try again", res.Open, name, place, res.Open)
	case len(overwrittenFiles(res.Output)) > 0:
		return fmt.Errorf("%s on %s has uncommitted changes to %s, which the commits change: commit them or put them aside, then try again", name, place, strings.Join(overwrittenFiles(res.Output), ", "))
	}
	return res.Err
}

func checkoutThere(ctx context.Context, r git.Repo, remEnv, branch string) (string, error) {
	list, err := r.List(ctx)
	if err != nil {
		return "", err
	}
	for i, w := range list {
		if w.Branch != branch || i == 0 {
			continue
		}
		return remenv.ListedPath(remEnv, w.Path), nil
	}
	return "", nil
}

func checkoutHere(ctx context.Context, r git.Repo, branch string) (string, error) {
	list, err := r.List(ctx)
	if err != nil {
		return "", err
	}
	for _, w := range list {
		if w.Branch == branch {
			return w.Path, nil
		}
	}
	return "", nil
}

func mainLeft(ctx context.Context, remEnv git.Repo, branch, had, local string) (*remEnvMainLeft, error) {
	left, err := mainDiffIn(ctx, remEnv, branch, had, local)
	if err != nil {
		return nil, fmt.Errorf("reading the remote environment's %s: %w", branch, err)
	}
	paths, err := remEnv.Paths(ctx)
	if err != nil {
		return nil, fmt.Errorf("reading the remote environment's %s: %w", branch, err)
	}
	left.repo = paths.CommonDir
	return left, nil
}

func mainDiffIn(ctx context.Context, r git.Repo, branch, there, local string) (*remEnvMainLeft, error) {
	theirs, err := r.Log(ctx, git.LogQuery{Include: []git.Oid{git.Oid(there)}, CherryPickFrom: git.Oid(local)})
	if err != nil {
		return nil, err
	}
	ours, err := r.Log(ctx, git.LogQuery{Include: []git.Oid{git.Oid(local)}, CherryPickFrom: git.Oid(there)})
	if err != nil {
		return nil, err
	}
	left := &remEnvMainLeft{branch: branch, had: there, local: local, theirs: len(theirs), ours: len(ours)}
	if len(theirs) == 0 {
		all, err := r.Log(ctx, git.LogQuery{Include: []git.Oid{git.Oid(there)}, Exclude: []git.Oid{git.Oid(local)}})
		if err != nil {
			return nil, err
		}
		left.copies = len(all)
	}
	for _, c := range theirs[:min(2, len(theirs))] {
		left.named = append(left.named, core.CommitNamed{Short: c.Short, Subject: c.Subject})
	}
	return left, nil
}

func (a *App) remEnvMainLeftNotice(s remEnvMainSync, left remEnvMainLeft, force bool) {
	said := core.RemEnvMainSaid{RemEnv: s.remEnv, Repo: left.repo, There: left.had, Mac: left.local}
	if a.State.RemEnvMainSaidOf(said) && !force {
		return
	}
	a.apply(a.now(), core.NoteRemEnvMainSaid{Said: said})
	a.dropRemEnvMainNotices(s)
	a.apply(a.now(), core.AddNotice{Notice: remEnvMainLeftOf(s, left)})
}

func (a *App) dropRemEnvMainNotices(s remEnvMainSync) {
	now := a.now()
	for _, n := range a.State.Notices {
		if n.Kind == core.RemEnvMainLeftKind && a.sameRemEnvMain(n.WorktreeID, s) {
			a.apply(now, core.DismissNotice{ID: n.ID})
		}
	}
}

func (a *App) sameRemEnvMain(wt core.ID, s remEnvMainSync) bool {
	if wt == s.wt {
		return true
	}
	sp, w, ok := a.worktreeOf(wt)
	return ok && s.space != "" && sp.ID == s.space && w.RemEnv == s.remEnv
}

func remEnvMainLeftOf(s remEnvMainSync, left remEnvMainLeft) core.Notice {
	d := left.diff(s)
	return core.Notice{
		WorktreeID: s.wt, Kind: core.RemEnvMainLeftKind,
		Title:   core.RemEnvMainTitle(d, s.place),
		Body:    core.RemEnvMainBody(d, s.place),
		Actions: core.RemEnvMainActions(d, s.place, s.wt),
	}
}

func (a *App) useMacMainThere(wtID core.ID) { a.useMacMainThereThen(wtID, nil) }

func (a *App) useMacMainThereThen(wtID core.ID, then func(note string, err error)) {
	sp, wt, ok := a.worktreeOf(wtID)
	if !ok {
		if then != nil {
			then("", errors.New("the worktree is gone"))
		}
		return
	}
	sync, ok := a.remEnvMainSyncOf(expandHome(a.Files, sp.Path), wt)
	if !ok {
		if then != nil {
			then("", errors.New(wt.DisplayName()+" is on This Mac: name a worktree on the remote environment whose main differs"))
		}
		return
	}
	sync.replace = true
	held, hold := a.mainHeld(sync, false)
	a.background(func() {
		defer held.panics()
		held.join(hold)
		moved, err := a.syncRemEnvMainSaid(context.Background(), sync)
		a.post(func() {
			held.leaveErr(err)
			now := a.now()
			a.mainActedNow(&sync)
			a.dropRemEnvMainNotices(sync)
			title := "bento couldn't move " + cmpBranch(moved.branch) + " on " + sync.place
			if then != nil {
				if err != nil {
					then("", fmt.Errorf("%s: %s", title, errWords(err)))
					return
				}
				n := remEnvMainMovedNotice(sync, moved)
				then(strings.TrimSpace(n.Title+" "+n.Body), nil)
				return
			}
			if err != nil {
				a.remEnvMainFailed(sync, title, err, core.UseMacMainThere{WorktreeID: wtID})
				return
			}
			a.apply(now, core.AddNotice{Notice: remEnvMainMovedNotice(sync, moved)})
		})
	})
}

func cmpBranch(b string) string {
	if b == "" {
		return "main"
	}
	return b
}

func (a *App) remEnvMainFailed(s remEnvMainSync, title string, err error, again core.Command) {
	a.apply(a.now(), core.AddNotice{Notice: core.Notice{WorktreeID: s.wt, Kind: core.RemEnvMainLeftKind,
		Title: title, Body: errWords(err), Actions: []core.NoticeAction{{Label: "Try Again", Cmd: again}}}})
}

func remEnvMainMovedNotice(s remEnvMainSync, m remEnvMainMoved) core.Notice {
	n := core.Notice{WorktreeID: s.wt, Kind: core.RemEnvMainLeftKind, Info: true,
		Title: m.branch + " on " + s.place + " is " + core.ThisMac + "'s " + m.branch + " now (" + short(m.now) + ")."}
	if m.kept != "" {
		n.Body = "Its commits " + core.ThisMac + "'s " + m.branch + " lacked are kept on " + s.place + ", off " + m.branch + "."
	}
	return n
}

var errDiverged = errors.New("this Mac's main moved meanwhile: it is no fast-forward any more")

func (a *App) bringRemEnvMain(wtID core.ID) { a.bringRemEnvMainThen(wtID, nil) }

func (a *App) bringRemEnvMainThen(wtID core.ID, then func(note string, err error)) {
	sp, wt, ok := a.worktreeOf(wtID)
	if !ok {
		if then != nil {
			then("", errors.New("the worktree is gone"))
		}
		return
	}
	sync, ok := a.remEnvMainSyncOf(expandHome(a.Files, sp.Path), wt)
	if !ok {
		if then != nil {
			then("", errors.New(wt.DisplayName()+" is on This Mac: name a worktree on the remote environment whose main differs"))
		}
		return
	}
	held, hold := a.mainHeld(sync, true)
	a.background(func() {
		defer held.panics()
		held.join(hold)
		got, left, err := a.bringRemEnvMainOnce(context.Background(), sync)
		a.post(func() {
			held.leaveErr(err)
			a.mainActedNow(&sync)
			a.dropRemEnvMainNotices(sync)
			title := "bento couldn't bring " + cmpBranch(got.branch) + " on " + sync.place + " to this Mac"
			done := core.Notice{WorktreeID: wtID, Kind: core.RemEnvMainLeftKind, Info: true,
				Title: "This Mac's " + got.branch + " is " + got.branch + " on " + sync.place + " now (" + short(got.now) + ").",
				Body:  "It took " + plural(got.n, "commit", "commits") + " from " + sync.place + "."}
			switch {
			case errors.Is(err, errDiverged) && left != nil:
				a.remEnvMainRead(sync, left, true)
				if then != nil {
					d := left.diff(sync)
					then("", fmt.Errorf("%s: this Mac's %s moved meanwhile and the two diverged, nothing was moved. %s", title, got.branch, core.RemEnvMainBody(d, sync.place)))
				}
			case err != nil && then != nil:
				then("", fmt.Errorf("%s: %s", title, errWords(err)))
			case err != nil:
				a.remEnvMainFailed(sync, title, err, core.BringRemEnvMain{WorktreeID: wtID})
			case then != nil:
				a.remEnvMainRead(sync, nil, false)
				then(done.Title+" "+done.Body, nil)
			default:
				a.remEnvMainRead(sync, nil, false)
				a.apply(a.now(), core.AddNotice{Notice: done})
			}
		})
	})
}

var mainWords = map[string]bool{core.UpdateWordBringMain: true, core.UpdateWordUseMacMain: true}

func (a *App) remEnvMainToolRow(seen gitToolSeen, act string) (core.ApprovalItem, error) {
	row := gitRow(seen)
	wt := seen.place.wt
	place := a.State.MachineName(wt.RemEnv)
	d, ok := a.State.RemEnvMainDiffOf(seen.place.sp.ID, wt.RemEnv)
	if !ok {
		return row, &upToDate{msg: "main where " + wt.DisplayName() + " is (" + place + ") doesn't differ from This Mac's main as bento last read it: nothing was staged; list_worktrees says main_differs on a worktree whose remote environment's main does"}
	}
	row.Params[core.GitParamAction] = act
	said := core.RemEnvMainTitle(d, place)
	if act == core.UpdateWordBringMain {
		if !d.OnlyAhead() {
			return row, fmt.Errorf("%s %s The two diverged, so this Mac's %s can't take them as a fast-forward: bring_main_here stages nothing; use_mac_main_there is the one way on", said, core.RemEnvMainBody(d, place), d.Branch)
		}
		row.Title, row.Verb = "Bring "+d.Branch+" on "+place+" to This Mac", "Bring"
		row.Detail = said + " " + core.RemEnvMainBody(d, place)
		row.Facts = append(row.Facts, core.RowFact{Kind: core.FactWaits, Text: "This Mac's " + d.Branch + " moves forward as an update does; a file in the way or an uncommitted change the commits touch stops it, nothing written"})
		return row, nil
	}
	row.Title, row.Verb = core.UseMacMainLabel(d.Branch)+" on "+place, "Use"
	row.Detail = said + " " + core.RemEnvMainBody(d, place)
	if line := core.UseMacMainLine(d, place); line != "" {
		row.Detail = said + " " + core.UseMacMainLabel(d.Branch) + " " + line + "."
	}
	return row, nil
}

func (a *App) remEnvMainRowRun(wtID core.ID, act string, done rowDone) {
	then := func(note string, err error) {
		if err != nil {
			done.onErr(err)
			return
		}
		done(rowResult{Note: note})
	}
	if act == core.UpdateWordBringMain {
		a.bringRemEnvMainThen(wtID, then)
		return
	}
	a.useMacMainThereThen(wtID, then)
}

type mainBrought struct {
	branch, had, now string
	n                int
}

func (a *App) bringRemEnvMainOnce(ctx context.Context, s remEnvMainSync) (mainBrought, *remEnvMainLeft, error) {
	mac := a.realAt(s.macDir)
	branch := worktree.DefaultBranch(mac)
	got := mainBrought{branch: branch}
	ref := "refs/heads/" + branch
	local := refAt(ctx, mac, ref)
	got.had, got.now = local, local
	if local == "" {
		return got, nil, fmt.Errorf("this Mac has no branch %s", branch)
	}
	there, err := a.bringRefToMac(ctx, s.worktree, s.macDir, ref, fromRemEnvRefs+"main-"+string(s.remEnv))
	if err != nil {
		return got, nil, fmt.Errorf("bringing %s from %s: %w", branch, s.place, err)
	}
	if there == local {
		return got, nil, nil
	}
	ff, err := mac.IsAncestor(ctx, git.Oid(local), git.Oid(there))
	if err != nil {
		return got, nil, err
	}
	if !ff {
		left, err := mainDiffIn(ctx, mac, branch, there, local)
		if err != nil {
			return got, nil, err
		}
		return got, left, errDiverged
	}
	n, err := gitdiff.CommitsAhead(ctx, mac, local, there)
	if err != nil {
		return got, nil, err
	}
	dir, err := checkoutHere(ctx, mac, branch)
	if err != nil {
		return got, nil, fmt.Errorf("reading where %s is checked out on this Mac: %w", branch, err)
	}
	if dir == "" {
		if err := mac.UpdateRef(ctx, git.Ref(ref), git.Oid(there), git.Oid(local), "bento: "+branch+" from "+s.place); err != nil {
			if now := refAt(ctx, mac, ref); now != local {
				return a.bringMovedMeanwhile(ctx, mac, got, there, now)
			}
			return got, nil, err
		}
	} else {
		r := a.realAt(dir)
		if gitdiff.MainCutWaits(a.Files, ctx, r) {
			return got, nil, errMainCutWaits(branch, core.ThisMac)
		}
		main := &gitdiff.MainAct{Act: gitdiff.MainBring, Branch: branch, RemEnv: string(s.remEnv), Worktree: string(s.wt)}
		res := gitdiff.RunUpdate(a.Files, ctx, r, gitdiff.Update{Ref: there, How: git.MergeFastForward, Main: main}, gitHooks(ctx, s.sp, r, dir), func(gitdiff.UpdateStep, time.Time) {})
		if err := mainUpdateRefused(res, s.nameOf(dir), core.ThisMac, branch+" on "+s.place); err != nil {
			if now := refAt(ctx, mac, ref); now != local {
				return a.bringMovedMeanwhile(ctx, mac, got, there, now)
			}
			return got, nil, err
		}
	}
	got.now, got.n = there, n
	return got, nil, nil
}

func (a *App) bringMovedMeanwhile(ctx context.Context, mac git.Repo, got mainBrought, there, now string) (mainBrought, *remEnvMainLeft, error) {
	if ff, err := mac.IsAncestor(ctx, git.Oid(now), git.Oid(there)); err == nil && ff {
		return got, nil, fmt.Errorf("this Mac's %s moved while bento brought them: nothing was moved, try again", got.branch)
	}
	left, err := mainDiffIn(ctx, mac, got.branch, there, now)
	if err != nil {
		return got, nil, err
	}
	return got, left, errDiverged
}

func (a *App) logHostMain(wt core.Worktree, err error) {
	slog.Warn("bringing this Mac's main to a host's clone", "worktree", wt.ID, "host", wt.RemEnv, "err", err)
}

const keptRefsListed = "git for-each-ref refs/bento/ lists what bento kept there"

func keptMainRef(branch, had string) git.Ref {
	return git.Ref(core.KeptMainRef(branch, had))
}

func wasMain(ctx context.Context, mac git.Repo, ref, oid string) (bool, error) {
	log, err := mac.Reflog(ctx, git.Ref(ref), 0)
	if err != nil {
		return false, err
	}
	for _, e := range log {
		if string(e.Oid) == oid {
			return true, nil
		}
	}
	return false, nil
}

func (a *App) mainDiffersWords(wt core.Worktree) string {
	d, _, ok := a.State.RemEnvMainRow(wt.ID)
	if !ok {
		return ""
	}
	place := a.State.MachineName(wt.RemEnv)
	words := core.RemEnvMainTitle(d, place) + " " + core.RemEnvMainBody(d, place)
	kept := " use_mac_main_there keeps " + d.Branch + "'s tip on " + place + " as " + core.KeptMainRef(d.Branch, d.There) + "."
	if d.OnlyAhead() {
		return words + " update_worktree with bring_main_here takes them to this Mac; use_mac_main_there " + core.UseMacMainLine(d, place) + "." + kept
	}
	return words + " update_worktree with use_mac_main_there does it." + kept
}
