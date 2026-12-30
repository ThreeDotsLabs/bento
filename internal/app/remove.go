package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/osdirs"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

type removals struct {
	held       heldTrash
	bySpace    map[core.ID]*removeRun
	waiting    map[core.ID]*removalWait
	kept       map[core.ID]*keptRemoval
	recreating map[core.ID]bool
	ranIn      map[string]core.ID
	discarding map[core.ID]bool
	endRefused map[core.ID]bool
	sizing     map[core.ID]bool
	looseRef   map[core.ID]string
	lastTry    map[core.ID]string
	sameFails  map[core.ID]sameFail
	lockLeft   map[core.ID]*core.WorktreeLock
	looking    bool
	lookAgain  time.Time
}

type removalWait struct {
	done  func(error)
	asks  func(about string)
	asked bool
}

var errRemovalKept = errors.New("kept: its question was closed with nothing removed")

type removeRun struct {
	space     core.ID
	words     forge.Words
	name      string
	notice    core.ID
	started   time.Time
	items     []*removeItem
	cancelled bool
	cancel    context.CancelFunc
	mu        sync.Mutex
	posted    bool
	asks      []core.RemoveAsk
}

type removeItem struct {
	wt                   core.ID
	name, branch, path   string
	held                 *quitHeld
	checkouts            []string
	repo                 string
	force, deleteBranch  bool
	noHooks, foreground  bool
	settings             worktree.Settings
	state                core.StepState
	steps                []core.ProgressStep
	start, end           time.Time
	tabs                 int
	closed               string
	dirty                []string
	res                  worktree.RemoveResult
	stop                 worktree.RemoveStop
	checked              bool
	removing, toTerminal bool
	output               strings.Builder
	undoable             bool
	base                 string
	merged, confirmed    bool
	copies               string
	asked                string
	by                   string
	actor                analytics.Actor
	remEnv               core.ID
	onlyHere             int
	orClose              core.ID
	agent                string
	waited               []core.OutboxItem
	noTerminal           string
	place, setAside      string
	look                 string
	aside                bool
	shown                *core.RemoveAsk
	found                core.RemoveAsk
	keepRef              string
	others               []string
	otherFiles           int
	keepDays             bool
	subs                 []string
	modules              bool
	head                 worktree.KeptHead
	unlocks              bool
	rest, partly, denied bool
	left                 int
	again                bool
	relock               *core.WorktreeLock
}

type sameFail struct {
	line  string
	times int
}

func (a *App) sameFailure(item *removeItem) bool {
	switch {
	case item.res.Err == nil:
		delete(a.removals.sameFails, item.wt)
		return false
	case item.stop == worktree.StopCancelled, item.stop == worktree.StopDirty:
		return false
	case !item.plainFailure():
		delete(a.removals.sameFails, item.wt)
		return false
	}
	line := endedLine(gitSaid(item.res.Output, item.res.Err))
	f := a.removals.sameFails[item.wt]
	if f.line != line {
		f = sameFail{line: line}
	}
	f.times++
	if a.removals.sameFails == nil {
		a.removals.sameFails = map[core.ID]sameFail{}
	}
	a.removals.sameFails[item.wt] = f
	return f.times >= 2
}

func (a *App) noteLockLeft(item *removeItem) {
	switch left := item.res.LockLeft; {
	case left.On:
		if a.removals.lockLeft == nil {
			a.removals.lockLeft = map[core.ID]*core.WorktreeLock{}
		}
		a.removals.lockLeft[item.wt] = &core.WorktreeLock{Reason: left.Reason}
	case item.res.Err == nil, item.found.Lock != nil:
		delete(a.removals.lockLeft, item.wt)
	}
}

const DoneRemovalFor = DoneNoticeFor

func (a *App) requestRemoval(now time.Time, ev core.WorktreeRemoveRequested) {
	sp, wt, ok := a.worktreeOf(ev.ID)
	if !ok {
		return
	}
	sc := worktreeScript(a.Files, sp, core.ScriptOnRemove)
	if ev.NoHooks || ev.Force {
		sc.Text = ""
	}
	actor := a.actor
	a.withScript(now, sp, sc, "Removing "+wt.DisplayName(), wt.ID, func(now time.Time, run bool) {
		defer a.acting(actor)()
		a.removalWith(now, ev, run, sc.Text)
	})
}

func (a *App) removalWith(now time.Time, ev core.WorktreeRemoveRequested, runScript bool, asked string) {
	sp, wt, ok := a.worktreeOf(ev.ID)
	if !ok {
		return
	}
	settings, err := a.worktreeSettings(sp)
	if err == nil && runScript && scriptMoved(settings.OnRemove, asked) {
		a.askAgain(now, sp, "Could not remove worktree "+wt.DisplayName(), "on-remove", func() { a.requestRemoval(now, ev) })
		return
	}
	settings.RunScript = runScript && settings.OnRemove == asked
	if err != nil {
		a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Could not remove worktree " + wt.DisplayName(), Body: settingsUnread(err), SpacePath: sp.Path}})
		return
	}
	item := &removeItem{settings: settings,
		wt: wt.ID, name: wt.DisplayName(), branch: wt.Branch, path: expandHome(a.Files, wt.Path), checkouts: a.checkoutsOf(sp, wt),
		force: ev.Force, shown: ev.Shown, deleteBranch: ev.DeleteBranch, noHooks: ev.NoHooks,
		foreground: a.State.Settings.RemoveForeground,
		undoable:   ev.Undoable, merged: ev.Merged, confirmed: ev.Confirmed, by: ev.By, orClose: ev.OrClose, unlocks: ev.Unlocks,
		actor: cmp.Or(a.actor, analytics.Bento), noTerminal: a.State.WorktreePlace(wt).TaskTerminalWhy(),
		place: a.State.PlaceName(wt.RemEnv), remEnv: wt.RemEnv, setAside: a.State.WorktreePlace(wt).SetsAsideWhy(), look: "not looked",
		rest: wt.PartlyRemoved != "",
	}
	if _, c, ok := a.worktreeOf(ev.Copies); ok && ev.Copies != "" && c.RemEnv == wt.RemEnv {
		item.copies = expandHome(a.Files, c.Path)
	}
	for _, ag := range a.State.Agents {
		if ev.OrClose != "" && ag.TabID == ev.OrClose {
			item.agent = ag.Name
		}
	}
	if a.removals.bySpace == nil {
		a.removals.bySpace = map[core.ID]*removeRun{}
	}
	run, running := a.removals.bySpace[sp.ID]
	if running {
		run.mu.Lock()
		run.items = append(run.items, item)
		run.mu.Unlock()
		if !ev.Quiet && run.notice == "" {
			a.removalBalloon(now, run)
		}
		a.removalChanged(run)
		return
	}
	run = &removeRun{space: sp.ID, words: a.spaceWords(sp.ID), name: sp.Name, started: now, items: []*removeItem{item}}
	a.removals.bySpace[sp.ID] = run
	if !ev.Quiet {
		a.removalBalloon(now, run)
	}
	a.nextRemoval(now, run)
}

func (a *App) removalBalloon(now time.Time, run *removeRun) {
	a.apply(now, core.AddNotice{Notice: core.Notice{Kind: core.RemoveKind, SpaceID: run.space, Info: true, Progress: &core.NoticeProgress{Running: true, Started: run.started}}})
	run.notice = a.State.Notices[len(a.State.Notices)-1].ID
}

func (a *App) nextRemoval(now time.Time, run *removeRun) {
	run.mu.Lock()
	var item *removeItem
	var skipped []*removeItem
	for _, it := range run.items {
		if it.state != core.StepTodo {
			continue
		}
		if run.cancelled {
			it.state, it.stop = core.StepFailed, worktree.StopCancelled
			it.res = worktree.RemoveResult{Err: context.Canceled, Stop: worktree.StopCancelled}
			skipped = append(skipped, it)
			continue
		}
		item = it
		break
	}
	if item != nil {
		item.state, item.start = core.StepNow, now
		tabs, what := a.tabsOf(item.wt)
		item.steps = plannedRemoveSteps(item, tabs, what)
		item.begin(item.steps[0].Kind, now)
	}
	run.mu.Unlock()
	for _, it := range skipped {
		a.giveBack(now, it)
	}
	if item == nil {
		a.removalsEnded(now, run)
		return
	}
	a.removalChanged(run)
	if item.force && item.shown == nil || item.rest {
		if item.rest {
			item.look = "partly removed: the rest of its folder"
		}
		a.closeRemoved(now, run, item)
		return
	}
	path, checkouts, branch, undoable, merged := item.path, item.checkouts, item.branch, item.undoable, item.merged || item.confirmed
	looks := undoable || item.shown != nil
	hook := ""
	if s := item.settings; undoable && s.OnRemove != "" && s.RunScript && !item.noHooks {
		hook = worktree.ScriptName(s.OnRemove)
	}
	setAside := item.setAside
	a.background(func() {
		a.editor.writes.Wait()
		dirty, subs, err := worktree.Look(a.gitAt(path))
		var open string
		var stash bool
		if err == nil {
			var h worktree.KeptHead
			if h, err = worktree.HeadOf(a.Files, a.gitAt(path), path); err == nil {
				open, stash = h.HeldBy, h.Stash != ""
			}
		}
		var modules bool
		if err == nil {
			var left []string
			left, modules = worktree.Modules(a.Files, path, subs)
			dirty = append(dirty, left...)
		}
		main, rerr := a.repositoryOf(context.Background(), checkouts)
		if err == nil && rerr != nil {
			err = rerr
		}
		var lock worktree.Lock
		if rerr == nil {
			var lerr error
			lock, lerr = worktree.LockOf(context.Background(), a.Files, a.gitAt(main), path)
			if err == nil && lerr != nil {
				err = lerr
			}
		}
		var base string
		var commits []string
		var loose bool
		if looks && err == nil && !merged {
			base, commits, loose, err = worktree.Unmerged(a.gitAt(main), a.gitAt(path), branch)
		}
		unread := ""
		if err != nil {
			unread = gitSaid("", err)
		}
		there := folderThere(a.Files, path)
		away := err != nil && there == folderAway
		gone := false
		if err != nil && there == folderGone && rerr == nil {
			if _, ok, lerr := worktree.Listed(context.Background(), a.Files, a.gitAt(main), path); lerr == nil && ok {
				gone, unread = true, ""
			}
		}
		noUndo := ""
		switch {
		case gone:
			noUndo = goneNoUndo
		case setAside != "":
			noUndo = setAside
		case rerr != nil:
			noUndo = "bento couldn't find its repository"
		default:
			noUndo = worktree.KeepWhy(a.Files, a.gitAt(main), path)
		}
		var ignored, own []string
		var look ignoredLook
		if err == nil {
			var ierr error
			ignored, ierr = a.ignoredOf(context.Background(), path)
			look = a.lookIgnored(path, main, ignored, item.copies)
			if ierr != nil {
				look.own = append(look.own, "files git ignores (couldn't be read: "+gitSaid("", ierr)+")")
			}
			own = look.own
		}
		a.post(func() {
			dirty = a.withUnsaved(item.wt, dirty)
			keepRef := ""
			if merged && !loose {
				keepRef = a.removals.looseRef[item.wt]
			}
			if loose {
				keepRef = a.removals.looseRef[item.wt]
				if keepRef == "" {
					keepRef = string(worktree.RemovedRef(item.name, a.now()))
					if a.removals.looseRef == nil {
						a.removals.looseRef = map[core.ID]string{}
					}
					a.removals.looseRef[item.wt] = keepRef
				}
			}
			item.keepRef = keepRef
			item.look = lookWords(append(slices.Clone(dirty), own...), commits, unread, noUndo)
			var userLock *core.WorktreeLock
			if lock.Users() {
				userLock = &core.WorktreeLock{Reason: lock.Reason}
				item.look += ", locked"
			}
			if gone {
				item.look = "its folder is gone; git lists it"
			}
			locked := userLock != nil && !item.unlocks && (item.shown == nil || item.shown.Lock == nil)
			fresh := core.RemoveAsk{WorktreeID: item.wt, Files: dirty, Commits: commits, Base: base, Hook: hook, NoBranch: loose, KeepRef: keepRef, Unread: unread, NoUndo: noUndo, Ignored: ignored, Own: own, Submodules: subs, Open: open, Stash: stash, IgnoredFiles: look.otherFiles, Path: path, Lock: userLock, Gone: gone}
			item.found = fresh
			now := a.now()
			if main != "" {
				item.repo = main
			}
			item.others, item.otherFiles = look.others, look.otherFiles
			item.subs = subs
			item.modules = modules
			item.keepDays = item.shown != nil || len(look.others) > 0 || len(subs) > 0 || modules || open != ""
			switch {
			case run.cancelled:
				a.removalEnded(now, run, item, worktree.RemoveResult{Err: context.Canceled, Stop: worktree.StopCancelled})
			case away:
				run.mu.Lock()
				item.checked = true
				item.output.WriteString(err.Error() + "\n")
				run.mu.Unlock()
				item.look = "the place doesn't answer: " + unread
				a.removalEnded(now, run, item, worktree.RemoveResult{Err: err, Stop: worktree.StopAway})
			case item.shown != nil && (seenOtherwise(*item.shown, dirty, own, commits, unread, noUndo) || open != item.shown.Open || stash && !item.shown.Stash || locked || gone && !item.shown.Gone):
				item.force, item.shown = false, nil
				a.askRemoval(now, run, item, fresh)
			case item.shown != nil:
				item.base = base
				a.closeRemoved(now, run, item)
			case undoable && item.orClose != "" && (len(dirty) > 0 || len(own) > 0 || len(subs) > 0 || open != "" || len(commits) > 0 || hook != "" || unread != "" || noUndo != "" || locked):
				a.keepEmptyStart(now, run, item)
			case undoable && (len(dirty) > 0 || len(own) > 0 || len(subs) > 0 || open != "" || len(commits) > 0 || hook != "" || unread != "" || noUndo != "" || locked):
				a.askRemoval(now, run, item, fresh)
			case unread != "":
				run.mu.Lock()
				item.checked = true
				item.output.WriteString(err.Error() + "\n")
				run.mu.Unlock()
				a.removalEnded(now, run, item, worktree.RemoveResult{Err: err, Stop: worktree.StopUnread})
			case len(dirty) > 0 || len(own) > 0 || open != "":
				dirty = append(dirty, own...)
				if open != "" {
					dirty = append(dirty, strings.ToLower(core.Article(open))+" "+open+" open in it")
				}
				run.mu.Lock()
				item.dirty, item.checked = dirty, true
				item.output.WriteString(strings.Join(dirty, "\n") + "\n")
				run.mu.Unlock()
				a.removalEnded(now, run, item, worktree.RemoveResult{Err: fmt.Errorf("uncommitted files"), Stop: worktree.StopDirty})
			case locked, gone:
				a.askRemoval(now, run, item, fresh)
			default:
				item.base = base
				a.closeRemoved(now, run, item)
			}
		})
	})
}

const goneNoUndo = "its folder is gone"

type folderState int

const (
	folderPresent folderState = iota
	folderGone
	folderAway
)

func folderThere(fsys files.FS, path string) folderState {
	_, err := fsys.Lstat(path)
	switch {
	case err == nil:
		return folderPresent
	case !errors.Is(err, fs.ErrNotExist):
		return folderAway
	}
	fi, perr := fsys.Lstat(filepath.Dir(path))
	if perr == nil && fi.IsDir() || errors.Is(perr, remenv.ErrOutside) {
		return folderGone
	}
	return folderAway
}

func (a *App) lookPartly(item *removeItem, dir, path string, res worktree.RemoveResult) {
	_, listed, err := worktree.Listed(context.Background(), a.Files, a.gitAt(dir), path)
	if err != nil || listed {
		return
	}
	if _, err := a.Files.Lstat(path); err != nil {
		return
	}
	item.partly = true
	item.left = worktree.FilesLeft(a.Files, path)
	item.denied = strings.Contains(res.Output, "Permission denied") || errors.Is(res.Err, fs.ErrPermission)
}

func (it *removeItem) partlyWords() string {
	return strings.TrimSpace(it.firstWords() + " " + it.leftWords())
}

func (it *removeItem) firstWords() string {
	if it.rest {
		if it.denied {
			return "bento couldn't delete the rest."
		}
		err := it.res.Err
		var pe *fs.PathError
		if errors.As(err, &pe) {
			err = pe.Err
		}
		return endedLine("bento couldn't delete the rest: " + strings.TrimSuffix(said.Of(err), "."))
	}
	return endedLine(gitSaid(it.res.Output, it.res.Err))
}

func endedLine(s string) string {
	s = strings.TrimSpace(s)
	if s == "" || strings.HasSuffix(s, ".") || strings.HasSuffix(s, "!") || strings.HasSuffix(s, "?") {
		return s
	}
	return s + "."
}

func (it *removeItem) leftWords() string {
	var w string
	switch it.left {
	case 0:
		w = "Its folder is left at " + it.path + "; git no longer lists it."
	case 1:
		w = "1 file is left at " + it.path + "; git no longer lists it."
	default:
		w = fmt.Sprintf("%d files are left at %s; git no longer lists it.", it.left, it.path)
	}
	if it.denied {
		pron := "They"
		if it.left == 1 {
			pron = "It"
		}
		w += " " + pron + " can't be deleted: Permission denied."
	}
	return w
}

func (a *App) removeRest(ctx context.Context, cancel context.CancelFunc, run *removeRun, item *removeItem, path string) {
	tool, checkouts, files := a.Worktrees, item.checkouts, a.Files
	deleted := a.trashDeleted(item)
	held, hold := item.held, removeHold(item.name, item.place, false)
	a.background(func() {
		defer held.panics()
		held.join(hold)
		dir, err := a.repositoryOf(ctx, checkouts)
		var res worktree.RemoveResult
		if err != nil {
			res = worktree.RemoveResult{Err: err, Stop: worktree.StopOther, Output: err.Error(), Removing: true}
		} else {
			a.changeCheckout([]string{path}, func() {
				res = tool.RemoveRest(ctx, dir, path, worktree.RemoveWatch{Deleted: deleted})
			})
		}
		left, denied := 0, false
		if res.Err != nil {
			left = worktree.FilesLeft(files, path)
			denied = errors.Is(res.Err, fs.ErrPermission)
		}
		a.post(func() {
			cancel()
			run.mu.Lock()
			run.cancel = nil
			item.repo = dir
			item.removing = true
			if res.Err != nil {
				item.partly, item.left, item.denied = true, left, denied
			}
			run.mu.Unlock()
			if dir != "" {
				a.ranIn(run.space, dir)
			}
			a.removalEnded(a.now(), run, item, res)
		})
	})
}

func (a *App) trashDeleted(item *removeItem) func(trash string, err error) {
	id, name, place, path, files := item.wt, item.name, item.place, item.path, a.Files
	return func(trash string, err error) {
		if err == nil {
			return
		}
		left := worktree.FilesLeft(files, trash)
		words := fmt.Sprintf("%s couldn't be deleted: %s", plural(left, "file", "files"), systemSaid(err))
		a.post(func() {
			a.logRemoval(RemoveLogEntry{Kind: "trash", Worktree: name, Tool: "bento", ID: id, Place: place, Path: path, Deleted: trash,
				Who: "bento", Outcome: "files left", Error: words + "\n" + err.Error()})
			a.apply(a.now(), core.KeepUndeleted{ID: id, Words: words, Trash: trash})
		})
	}
}

func systemSaid(err error) string {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err.Error()
	}
	return strings.TrimSuffix(asideWhy(err), ".")
}

func seenOtherwise(shown core.RemoveAsk, dirty, own, commits []string, unread, noUndo string) bool {
	news := func(now, then []string) bool {
		return slices.ContainsFunc(now, func(s string) bool { return !slices.Contains(then, s) })
	}
	lost := noUndo != "" && shown.NoUndo == "" && shown.AsideRefused == ""
	return news(dirty, shown.Files) || news(own, shown.Own) || news(commits, shown.Commits) || unread != "" && shown.Unread == "" || lost
}

func lookWords(dirty, commits []string, unread, noUndo string) string {
	var parts []string
	if len(dirty) > 0 {
		parts = append(parts, fmt.Sprintf("%d uncommitted", len(dirty)))
	}
	if len(commits) > 0 {
		parts = append(parts, plural(len(commits), "commit", "commits")+" not in the base")
	}
	if unread != "" {
		parts = append(parts, "unread: "+unread)
	}
	if noUndo != "" {
		parts = append(parts, "no Undo: "+noUndo)
	}
	if len(parts) == 0 {
		return "nothing to lose"
	}
	return strings.Join(parts, ", ")
}

func (a *App) closeRemoved(now time.Time, run *removeRun, item *removeItem) {
	if _, _, ok := a.worktreeOf(item.wt); !ok {
		a.removalEnded(now, run, item, worktree.RemoveResult{})
		return
	}
	run.mu.Lock()
	if item.tabs > 0 {
		item.begin(core.RemoveStepClose, now)
	}
	run.mu.Unlock()
	if _, wt, ok := a.worktreeOf(item.wt); ok {
		item.waited = a.State.WaitingIn(wt)
	}
	a.apply(now, core.CloseRemovedTabs{ID: item.wt, Keep: item.undoable, By: item.by})
	a.removalChanged(run)
	stops := a.stopsOf(item.path)
	a.background(func() {
		stops.Wait()
		a.post(func() { a.removeCheckout(a.now(), run, item) })
	})
}

func (a *App) removeCheckout(now time.Time, run *removeRun, item *removeItem) {
	if run.cancelled {
		a.removalEnded(now, run, item, worktree.RemoveResult{Err: context.Canceled, Stop: worktree.StopCancelled})
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	run.mu.Lock()
	run.cancel = cancel
	item.begin(core.RemoveStepRemove, now)
	run.mu.Unlock()
	a.removalChanged(run)
	changed := func(change func(at time.Time)) {
		run.mu.Lock()
		change(a.now())
		post := !run.posted
		run.posted = true
		run.mu.Unlock()
		if post {
			a.post(func() { a.removalChanged(run) })
		}
	}
	dir, checkouts := item.repo, item.checkouts
	opts := worktree.RemoveOptions{Branch: item.branch, Path: item.path, Force: item.force, DeleteBranch: item.deleteBranch, NoHooks: item.noHooks, Foreground: item.foreground, Keep: item.undoable, Settings: item.settings}
	files, gitAt, setAside, keepRef := a.Files, a.gitAt, item.setAside, item.keepRef
	if !item.force {
		path, copies := item.path, item.copies
		opts.Own = func() ([]string, error) {
			ignored, err := a.ignoredOf(ctx, path)
			if err != nil {
				return nil, err
			}
			return a.lookIgnored(path, dir, ignored, copies).own, nil
		}
	}
	refused := item.shown != nil && item.shown.AsideRefused != ""
	acceptedNoUndo := item.shown != nil && item.shown.NoUndo != ""
	keepAccepted := item.shown != nil && item.shown.KeepRefRefused != ""
	gone := item.found.Gone
	looseName := cmp.Or(keepRef, a.removals.looseRef[item.wt], string(worktree.RemovedRef(item.name, now)))
	aside := false
	item.held = a.quitHold(core.ID("remove:" + string(item.wt)))
	held, name, place := item.held, item.name, item.place
	if item.rest {
		a.removeRest(ctx, cancel, run, item, opts.Path)
		return
	}
	a.background(func() {
		defer held.panics()
		held.join(removeHold(name, place, opts.Keep))
		if dir == "" {
			there, err := a.repositoryOf(ctx, checkouts)
			if err != nil {
				a.post(func() {
					a.removalEnded(a.now(), run, item, worktree.RemoveResult{Err: err, Stop: worktree.StopOther, Output: err.Error()})
				})
				return
			}
			dir = there
		}
		stopped := func(err error, stop worktree.RemoveStop) {
			a.post(func() {
				cancel()
				run.mu.Lock()
				run.cancel, item.repo = nil, dir
				run.mu.Unlock()
				a.removalEnded(a.now(), run, item, worktree.RemoveResult{Err: err, Stop: stop, Output: err.Error()})
			})
		}
		switch {
		case keepAccepted:
		case keepRef != "":
			if err := worktree.KeepLoose(gitAt(dir), gitAt(opts.Path), git.Ref(keepRef)); err != nil {
				stopped(fmt.Errorf("keeping its commits as %s: %w", keepRef, err), worktree.StopKeepRef)
				return
			}
		case gone:
			kept, err := worktree.KeepUnheldListed(files, gitAt(dir), opts.Path, git.Ref(looseName))
			if err != nil {
				stopped(fmt.Errorf("keeping its commits as %s: %w", looseName, err), worktree.StopKeepRef)
				return
			}
			if kept {
				a.post(func() { item.keepRef = looseName })
			}
		default:
			kept, err := worktree.KeepUnheld(gitAt(dir), gitAt(opts.Path), git.Ref(looseName))
			if err != nil {
				stopped(fmt.Errorf("keeping its commits as %s: %w", looseName, err), worktree.StopKeepRef)
				return
			}
			if kept {
				a.post(func() { item.keepRef = looseName })
			}
		}
		if opts.Force && !opts.Keep && setAside == "" && !refused {
			why := worktree.KeepWhy(files, gitAt(dir), opts.Path)
			switch {
			case why == "":
				opts.Keep, aside = true, true
				held.join(removeHold(name, place, true))
			case !acceptedNoUndo:
				stopped(errors.New(why), worktree.StopAside)
				return
			}
		}
		if !opts.Keep {
			a.runRemoval(ctx, cancel, run, item, dir, opts, aside, changed)
			return
		}
		kept, err := worktree.KeptOf(files, ctx, gitAt(dir), opts.Path, time.Now())
		if err != nil {
			stopped(err, worktree.StopAside)
			return
		}
		head, err := worktree.HeadOf(files, gitAt(opts.Path), opts.Path)
		if err != nil {
			stopped(fmt.Errorf("bento couldn't read where its HEAD is: %w", err), worktree.StopAside)
			return
		}
		opts.KeepAs, opts.Head = kept, head
		a.post(func() {
			item.head = head
			saved := a.saveKeptAt(item, kept, dir)
			a.background(func() {
				defer held.panics()
				if err := saved(); err != nil {
					stopped(savedStateErr{err}, worktree.StopOther)
					return
				}
				a.runRemoval(ctx, cancel, run, item, dir, opts, aside, changed)
			})
		})
	})
}

func (a *App) runRemoval(ctx context.Context, cancel context.CancelFunc, run *removeRun, item *removeItem, dir string, opts worktree.RemoveOptions, aside bool, changed func(func(time.Time))) {
	tool, gitAt := a.Worktrees, a.gitAt
	hook, after := hookHold(item.name, "on-remove", item.place), removeHold(item.name, item.place, opts.Keep)
	{
		var res worktree.RemoveResult
		a.changeCheckout([]string{opts.Path}, func() {
			res = tool.Remove(ctx, dir, opts, worktree.RemoveWatch{
				Line: func(line string) {
					changed(func(at time.Time) {
						item.output.WriteString(line + "\n")
						if i := item.running(); i >= 0 {
							item.steps[i].Line, item.steps[i].Spoke = strings.TrimSpace(line), at
						}
					})
				},
				Hook: func(name string) {
					item.held.join(hook)
					changed(func(at time.Time) { item.hookBegan(name, at) })
				},
				Removing: func() {
					item.held.join(after)
					changed(func(at time.Time) {
						item.removing = true
						item.begin(core.RemoveStepRemove, at)
					})
				},
				Deleted: a.trashDeleted(item),
			})
			a.forgetRepo(res.Kept)
		})
		if res.Err != nil && res.Removing && res.Stop == worktree.StopOther {
			a.lookPartly(item, dir, opts.Path, res)
		}
		if res.Removing {
			a.forgetRepo(opts.Path)
		}
		only := 0
		if res.Err == nil && res.Branch != worktree.BranchDeleted {
			only = worktree.OnlyOnBranch(gitAt(dir), opts.Branch)
		}
		a.post(func() {
			cancel()
			run.mu.Lock()
			run.cancel = nil
			item.repo = dir
			item.aside = aside && res.Kept != ""
			item.onlyHere = only
			run.mu.Unlock()
			a.ranIn(run.space, dir)
			a.removalEnded(a.now(), run, item, res)
		})
	}
}

func (a *App) removalEnded(now time.Time, run *removeRun, item *removeItem, res worktree.RemoveResult) {
	run.mu.Lock()
	item.res, item.stop, item.end = res, res.Stop, now
	toTerminal := item.toTerminal
	item.finish(now)
	if toTerminal {
		run.items = slices.DeleteFunc(run.items, func(it *removeItem) bool { return it == item })
	}
	run.mu.Unlock()
	if item.held != nil {
		if res.Stop == worktree.StopCancelled || toTerminal {
			item.held.leaveNow("")
		} else {
			item.held.leaveErr(res.Err)
		}
	}
	if toTerminal {
		a.removeInTask(now, item)
		a.nextRemoval(now, run)
		return
	}
	a.noteLockLeft(item)
	entry := item.logEntry(run.name)
	log := a.RemoveLog
	a.background(func() { log.Record(entry) })
	if res.Stop == worktree.StopAside && res.Err != nil {
		ask := item.found
		ask.WorktreeID, ask.Path = item.wt, item.path
		ask.AsideRefused = asideWhy(res.Err)
		a.askRemoval(now, run, item, ask)
		return
	}
	if res.Stop == worktree.StopKeepRef && res.Err != nil {
		ask := item.found
		ask.WorktreeID, ask.Path = item.wt, item.path
		ask.KeepRef, ask.KeepRefRefused, ask.NoBranch = "", keepRefWhy(res.Err), true
		if len(ask.Commits) > 0 {
			a.askRemoval(now, run, item, ask)
			return
		}
		repo, path, branch := item.repo, item.path, item.branch
		a.background(func() {
			base, commits, _, err := worktree.Unmerged(a.gitAt(repo), a.gitAt(path), branch)
			if err == nil {
				ask.Base, ask.Commits = base, commits
			}
			a.post(func() { a.askRemoval(a.now(), run, item, ask) })
		})
		return
	}
	a.countRemoval(item)
	again := a.sameFailure(item)
	run.mu.Lock()
	item.again = again
	run.mu.Unlock()
	if res.Err == nil {
		delete(a.removals.looseRef, item.wt)
		delete(a.removals.lastTry, item.wt)
	} else if res.Stop != worktree.StopCancelled && res.Stop != worktree.StopDirty {
		if a.removals.lastTry == nil {
			a.removals.lastTry = map[core.ID]string{}
		}
		a.removals.lastTry[item.wt] = endedLine(gitSaid(res.Output, res.Err))
	}
	a.giveBack(now, item)
	if res.Err == nil && res.Kept != "" {
		a.keepRemoval(run, item)
	}
	if res.Err == nil {
		a.dropRemovedLeftBranch(run.space, item)
	}
	a.nextRemoval(now, run)
}

func keepRefWhy(err error) string {
	if inner := errors.Unwrap(err); inner != nil {
		err = inner
	}
	return gitSaid("", err)
}

func asideWhy(err error) string {
	var link *os.LinkError
	if errors.As(err, &link) {
		return link.Err.Error()
	}
	return err.Error()
}

func (a *App) saveKeptAt(item *removeItem, kept, dir string) func() error {
	until := time.Time{}
	if item.keepDays || item.force {
		until = a.now().Add(core.KeptFor)
	}
	head := core.KeptHead{Branch: item.head.Branch, At: string(item.head.At), HeldBy: item.head.HeldBy}
	f := item.found
	held := core.KeptCounts{Files: plainFiles(f.Files, f.Submodules), Commits: len(f.Commits), Ignored: len(f.Own) + item.otherFiles}
	look := core.KeptLook{Files: f.Files, Commits: f.Commits, Own: f.Own, Ignored: f.Ignored, Submodules: f.Submodules, Stay: commitsStay(item), Open: f.Open, Stash: f.Stash}
	if err := a.Dispatch(a.now(), core.KeepRemovalAt{ID: item.wt, Trash: kept, Repo: dir, Until: until, Head: head, Held: held, Look: look, Lock: f.Lock}); err != nil {
		return func() error { return err }
	}
	return a.flushSynced()
}

func plainFiles(files, subs []string) int {
	n := 0
	for _, l := range files {
		p := l
		if len(p) > 3 {
			p = p[3:]
		}
		if strings.Contains(p, " (a submodule no longer checked out") || slices.ContainsFunc(subs, func(s string) bool { return strings.HasPrefix(p, s+"/ (") }) {
			continue
		}
		n++
	}
	return n
}

func commitsStay(item *removeItem) string {
	switch {
	case item.found.KeepRef != "":
		return "as " + item.found.KeepRef
	case !item.found.NoBranch && item.branch != "" && item.branch != "HEAD" && !item.deleteBranch:
		return "on " + item.branch
	}
	return ""
}

func (a *App) countRemoval(item *removeItem) {
	_, waits := a.removals.waiting[item.wt]
	switch {
	case item.res.Err == nil:
		a.Analytics.CountBy(item.actor, func(u *reportpb.Usage) { u.Worktrees.Removed.Ok++ })
	case item.stop == worktree.StopCancelled, waits:
	default:
		a.endedFor(item.actor, item.failure())
	}
}

func (a *App) giveBack(now time.Time, item *removeItem) {
	if _, _, ok := a.worktreeOf(item.wt); ok {
		partly := ""
		if item.partly && item.res.Err != nil {
			partly = item.partlyWords()
		}
		a.apply(now, core.FinishRemoval{ID: item.wt, Removed: item.res.Err == nil, Keep: item.res.Kept != "", Partly: partly})
		if item.res.Err == nil && item.res.Branch == worktree.BranchDeleted && item.res.Kept == "" {
			a.apply(now, core.ForgetRemoved{ID: item.wt})
		}
	}
	w, ok := a.removals.waiting[item.wt]
	switch {
	case !ok:
	case item.asked != "" && w.asks != nil:
		w.asked = true
		w.asks(item.asked)
	default:
		delete(a.removals.waiting, item.wt)
		w.done(item.failure())
	}
}

func (a *App) removeAskEnded(ev core.RemoveAskEnded) {
	w, ok := a.removals.waiting[ev.WorktreeID]
	if !ok || !w.asked {
		return
	}
	_, wt, there := a.worktreeOf(ev.WorktreeID)
	if there && (wt.Removing || a.State.RemoveAskOpen(ev.WorktreeID)) {
		return
	}
	delete(a.removals.waiting, ev.WorktreeID)
	if !there {
		w.done(nil)
		return
	}
	w.done(errRemovalKept)
}

func (a *App) removalChanged(run *removeRun) {
	n, ok := a.notice(run.notice)
	if !ok || n.Progress == nil || !n.Progress.Running {
		return
	}
	run.mu.Lock()
	run.posted = false
	fresh := run.runningNotice(n)
	run.mu.Unlock()
	a.apply(a.now(), core.UpdateNotice{Notice: fresh})
}

func (a *App) removalsEnded(now time.Time, run *removeRun) {
	delete(a.removals.bySpace, run.space)
	for _, ask := range run.asks {
		a.apply(now, core.AskRemove{Ask: ask})
	}
	run.asks = nil
	n, ok := a.notice(run.notice)
	if !ok {
		return
	}
	run.mu.Lock()
	items := len(run.items)
	parts := run.ended()
	done := make([]core.Notice, len(parts))
	for i, part := range parts {
		of := core.Notice{}
		if i == 0 {
			of = n
		}
		done[i] = part.endedNotice(of, now)
	}
	run.mu.Unlock()
	if items == 0 {
		_ = a.Dispatch(now, core.DismissNotice{ID: n.ID})
		return
	}
	a.apply(now, core.UpdateNotice{Notice: done[0]})
	for i, part := range parts[1:] {
		a.apply(now, core.AddNotice{Notice: done[i+1]})
		if k, ok := a.removals.kept[part.items[0].wt]; ok {
			k.notice = a.State.Notices[len(a.State.Notices)-1].ID
		}
	}
}

func (a *App) cancelRemoval(space core.ID) {
	run, ok := a.removals.bySpace[space]
	if !ok {
		return
	}
	run.mu.Lock()
	run.cancelled = true
	cancel := run.cancel
	if cur := run.current(); cur != nil && cur.removing {
		cancel = nil
	}
	run.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	a.removalChanged(run)
}

func (a *App) removeInTerminal(now time.Time, ev core.RemoveInTerminalRequested) {
	sp, wt, ok := a.worktreeOf(ev.ID)
	if !ok {
		return
	}
	if run, ok := a.removals.bySpace[sp.ID]; ok {
		run.mu.Lock()
		cur := run.current()
		runs := cur != nil && cur.wt == ev.ID
		handover := runs && run.cancel != nil && !cur.removing && !cur.force
		if handover {
			cur.toTerminal = true
		}
		cancel := run.cancel
		run.mu.Unlock()
		if handover {
			cancel()
			return
		}
		if runs {
			return
		}
	}
	sc := worktreeScript(a.Files, sp, core.ScriptOnRemove)
	if ev.NoHooks {
		sc.Text = ""
	}
	a.withScript(now, sp, sc, "Removing "+wt.DisplayName(), wt.ID, func(now time.Time, run bool) {
		sp, wt, ok := a.worktreeOf(ev.ID)
		if !ok {
			return
		}
		settings, err := a.worktreeSettings(sp)
		if err == nil && !ev.NoHooks && scriptMoved(settings.OnRemove, sc.Text) {
			a.askAgain(now, sp, "Could not remove worktree "+wt.DisplayName(), "on-remove", func() { a.removeInTerminal(now, ev) })
			return
		}
		settings.RunScript = run && !ev.NoHooks && settings.OnRemove == sc.Text
		item := &removeItem{wt: wt.ID, name: wt.DisplayName(), branch: wt.Branch, path: expandHome(a.Files, wt.Path), checkouts: a.checkoutsOf(sp, wt), deleteBranch: ev.DeleteBranch, settings: settings, noHooks: ev.NoHooks}
		item.relock = a.removals.lockLeft[wt.ID]
		a.removeInTask(now, item)
	})
}

func (a *App) removeInTask(now time.Time, item *removeItem) {
	_, wt, ok := a.worktreeOf(item.wt)
	if !ok {
		return
	}
	id := item.wt
	entry := RemoveLogEntry{Kind: "terminal", Worktree: item.name, Tool: "git", DeleteBranch: item.deleteBranch,
		ID: id, Place: item.place, Path: item.path, Who: cmp.Or(item.by, item.actor.String()), Look: item.look}
	finish := func(removed bool) func(time.Time) {
		return func(now time.Time) {
			entry.Outcome = "removed"
			if !removed {
				entry.Outcome = "failed"
			}
			a.logRemoval(entry)
			if _, _, ok := a.worktreeOf(id); ok {
				a.apply(now, core.FinishRemoval{ID: id, Removed: removed})
			}
		}
	}
	if !wt.Removing {
		finish(false)(now)
		return
	}
	repo, checkouts := item.repo, item.checkouts
	lock, path := item.relock, item.path
	a.background(func() {
		var err error
		if repo == "" {
			repo, err = a.repositoryOf(context.Background(), checkouts)
		}
		var lockErr error
		if err == nil && lock != nil {
			lockErr = a.Worktrees.PutLockBack(path, worktree.Lock{On: true, Reason: lock.Reason})
		}
		a.post(func() {
			now := a.now()
			sp, _, ok := a.worktreeOf(id)
			if !ok {
				return
			}
			var in core.ID
			for _, w := range sp.Worktrees {
				if err == nil && samePath(a.Files, expandHome(a.Files, w.Path), repo) {
					in = w.ID
				}
			}
			if in == "" {
				why := "Its repository is in " + filepath.Base(repo) + ", which has no tab in bento to type the command into: remove it from the balloon instead."
				if err != nil {
					why = errSentence(err)
				}
				a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Could not remove worktree " + item.name + " in a terminal", Body: why, SpacePath: sp.Path}})
				finish(false)(now)
				return
			}
			if lock != nil && lockErr == nil {
				delete(a.removals.lockLeft, id)
			}
			if lockErr != nil {
				a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Could not remove worktree " + item.name + " in a terminal",
					Body: "Its lock (" + lock.LockWords() + ") couldn't be put back first, so nothing was typed. " + endedLine(keepRefWhy(lockErr)), SpacePath: sp.Path}})
				finish(false)(now)
				return
			}
			a.apply(now, core.CloseRemovedTabs{ID: id})
			cmd := a.Worktrees.RemoveCommand(repo, worktree.RemoveOptions{Branch: item.branch, Path: item.path, DeleteBranch: item.deleteBranch, Settings: item.settings, NoHooks: item.noHooks})
			a.openTaskOr(now, in, cmd, cmd, finish(true), finish(false))
		})
	})
}

func (a *App) deleteBranch(ev core.BranchDeleteRequested) {
	sp, ok := a.State.Space(ev.SpaceID)
	if !ok || len(sp.Worktrees) == 0 {
		return
	}
	dir, branch := expandHome(a.Files, sp.Worktrees[0].Path), ev.Branch
	onPlace := branch + " on " + a.State.PlaceName(ev.RemEnv)
	if ev.Repo != "" {
		if a.removals.ranIn[ev.Repo] != sp.ID {
			a.apply(a.now(), core.AddNotice{Notice: core.Notice{Title: "Could not delete branch " + onPlace, Body: "No removal of " + sp.Name + " ran in " + ev.Repo + "."}})
			return
		}
		dir = ev.Repo
	}
	space, remEnv := sp.ID, ev.RemEnv
	waits := ""
	if r, ok := a.State.RemovedWorktree(ev.WorktreeID); ok && r.Trash != "" {
		waits = r.Worktree.DisplayName() + "'s files still wait in bento's trash there"
		if !r.KeptUntil.IsZero() {
			waits += " until " + r.KeptUntil.Local().Format("Jan 2")
		} else {
			waits += " while its Undo lasts"
		}
		waits += "."
	}
	entry := RemoveLogEntry{Kind: "delete branch", From: string(ev.From), Worktree: sp.Name + "/" + branch, Tool: "git",
		DeleteBranch: true, ID: ev.WorktreeID, Place: a.State.PlaceName(ev.RemEnv), Path: dir, Who: a.actor.String(), Branch: branch}
	a.background(func() {
		kept, err := worktree.DeleteBranchKept(a.gitAt(dir), branch)
		a.post(func() {
			now := a.now()
			n := core.Notice{Title: "Deleted branch " + onPlace, Info: true, Until: now.Add(DoneRemovalFor)}
			if kept != "" {
				n.Body = "If you need it again, its tip stays as " + string(kept) + "."
				n.Actions = []core.NoticeAction{{Label: "Copy", Cmd: core.CopyText{Text: string(kept)}, Plain: true}}
			}
			if waits != "" {
				n.Body = strings.TrimSpace(n.Body + " " + waits)
			}
			if err == nil {
				for _, id := range a.State.RemovedOnBranch(space, remEnv, branch) {
					if r, ok := a.State.RemovedWorktree(id); ok && r.Trash != "" {
						continue
					}
					a.apply(now, core.ForgetRemoved{ID: id})
				}
			}
			entry.Outcome = "deleted"
			if err != nil {
				n = core.Notice{}
				gitFailed(&n, "Could not delete branch "+onPlace, "", err)
				entry.Outcome, entry.Error = "failed", err.Error()
			}
			a.logRemoval(entry)
			a.apply(now, core.AddNotice{Notice: n})
		})
	})
}

func (a *App) ranIn(space core.ID, dir string) {
	if a.removals.ranIn == nil {
		a.removals.ranIn = map[string]core.ID{}
	}
	a.removals.ranIn[dir] = space
}

func (a *App) whenRemoved(wt core.ID, done func(error)) {
	a.waitForRemoval(wt, &removalWait{done: done})
}

func (a *App) waitForRemoval(wt core.ID, w *removalWait) {
	if a.removals.waiting == nil {
		a.removals.waiting = map[core.ID]*removalWait{}
	}
	a.removals.waiting[wt] = w
}

func (a *App) tabsOf(id core.ID) (tabs int, what string) {
	_, wt, ok := a.worktreeOf(id)
	if !ok {
		return 0, ""
	}
	agents, shells, others := 0, 0, 0
	for _, t := range wt.Tabs {
		for _, p := range t.Panes {
			switch p.Kind {
			case core.PaneAgent:
				agents++
			case core.PaneShell:
				shells++
			default:
				others++
			}
		}
	}
	tabs = len(wt.Tabs)
	var parts []string
	if agents > 0 {
		parts = append(parts, plural(agents, "agent", "agents"))
	}
	if shells > 0 {
		parts = append(parts, plural(shells, "shell", "shells"))
	}
	if others > 0 || len(parts) == 0 {
		return tabs, plural(tabs, "tab", "tabs")
	}
	return tabs, strings.Join(parts, " and ")
}

func (a *App) stopsOf(path string) *sync.WaitGroup {
	if a.sbx.stops == nil {
		a.sbx.stops = map[string]*sync.WaitGroup{}
	}
	wg, ok := a.sbx.stops[path]
	if !ok {
		wg = &sync.WaitGroup{}
		a.sbx.stops[path] = wg
	}
	return wg
}

func (r *removeRun) current() *removeItem {
	for _, it := range r.items {
		if it.state == core.StepNow {
			return it
		}
	}
	return nil
}

type RemoveLogEntry struct {
	At           time.Time          `json:"at"`
	Kind         string             `json:"kind"`
	From         string             `json:"from,omitempty"`
	Worktree     string             `json:"worktree"`
	Tool         string             `json:"tool"`
	Force        bool               `json:"force"`
	DeleteBranch bool               `json:"delete_branch"`
	Background   bool               `json:"background"`
	Tabs         int                `json:"tabs"`
	Steps        map[string]float64 `json:"steps"`
	Total        float64            `json:"total"`
	Outcome      string             `json:"outcome"`
	Branch       string             `json:"branch,omitempty"`
	Deleted      string             `json:"deleted,omitempty"`
	ID           core.ID            `json:"id"`
	Place        string             `json:"place"`
	Path         string             `json:"path"`
	Who          string             `json:"who"`
	Look         string             `json:"look"`
	Error        string             `json:"error,omitempty"`
	Aside        bool               `json:"aside,omitempty"`
	Shown        string             `json:"shown,omitempty"`
}

func (it *removeItem) logEntry(space string) RemoveLogEntry {
	seconds := func(d time.Duration) float64 { return float64(d.Round(10*time.Millisecond)) / float64(time.Second) }
	e := RemoveLogEntry{
		At: it.start, Kind: "removal", Worktree: space + "/" + it.name, Tool: "git", Force: it.force, DeleteBranch: it.deleteBranch,
		Tabs: it.tabs, Steps: map[string]float64{}, Total: seconds(it.end.Sub(it.start)), Outcome: "removed", Deleted: it.res.Deleted,
		ID: it.wt, Place: it.place, Path: it.path, Who: cmp.Or(it.by, it.actor.String()), Look: it.look, Aside: it.aside,
	}
	if it.shown != nil {
		e.Shown = lookWords(append(slices.Clone(it.shown.Files), it.shown.Own...), it.shown.Commits, it.shown.Unread, it.shown.NoUndo)
	}
	if it.res.Err != nil {
		e.Error = strings.TrimSpace(cmp.Or(it.res.Output, it.res.Err.Error()))
		if it.res.Output != "" && !strings.Contains(it.res.Output, it.res.Err.Error()) {
			e.Error += "\n" + it.res.Err.Error()
		}
		e.Error = lastOf(e.Error, logErrorMax)
	}
	e.Background = it.res.Background
	for _, s := range it.steps {
		if !s.Start.IsZero() && !s.End.IsZero() {
			e.Steps[s.Kind] = seconds(s.End.Sub(s.Start))
		}
	}
	switch {
	case it.res.Err == nil:
		e.Branch = string(it.res.Branch)
	case it.stop == worktree.StopOther:
		e.Outcome = "failed"
	default:
		e.Outcome = string(it.stop)
	}
	return e
}

const logErrorMax = 2 << 10

func lastOf(s string, max int) string {
	if len(s) <= max {
		return s
	}
	s = s[len(s)-max+len("…\n"):]
	if i := strings.IndexByte(s, '\n'); i >= 0 && i < 200 {
		s = s[i+1:]
	}
	return "…\n" + s
}

func (a *App) logRemoval(e RemoveLogEntry) {
	if e.At.IsZero() {
		e.At = a.now()
	}
	e.Error = lastOf(e.Error, logErrorMax)
	if e.Steps == nil {
		e.Steps = map[string]float64{}
	}
	log := a.RemoveLog
	a.background(func() { log.Record(e) })
}

func DefaultRemoveLogPath(fsys files.FS) string {
	home, err := fsys.UserHomeDir()
	if err != nil {
		return ""
	}
	return osdirs.Log(home, "removals.jsonl")
}

func (a *App) checkoutsOf(sp core.Space, wt core.Worktree) []string {
	out := []string{expandHome(a.Files, wt.Path)}
	for _, w := range sp.Worktrees {
		if w.ID != wt.ID && w.RemEnv == wt.RemEnv {
			out = append(out, expandHome(a.Files, w.Path))
		}
	}
	if repo := a.spaceRepoOn(sp, wt); !slices.Contains(out, repo) {
		out = append(out, repo)
	}
	return out
}

func (a *App) spaceRepoOn(sp core.Space, wt core.Worktree) string {
	dir := expandHome(a.Files, sp.Worktrees[0].Path)
	if h, ok := a.State.RemEnv(wt.RemEnv); ok {
		dir = remenv.RemEnvPath(string(h.ID), remEnvAbs(h, remEnvCloneDir(h, expandHome(a.Files, sp.Path))))
	}
	return dir
}

func (a *App) repositoryOf(ctx context.Context, checkouts []string) (string, error) {
	var first error
	for _, dir := range checkouts {
		repo, err := a.repoDirOf(ctx, dir)
		if err == nil {
			return repo, nil
		}
		if first == nil {
			first = err
		}
	}
	if first == nil {
		first = errors.New("no checkout to ask")
	}
	return "", first
}

func (a *App) repoDirOf(ctx context.Context, dir string) (string, error) {
	r, err := a.gitRepo(dir)
	if err != nil {
		return "", fmt.Errorf("git couldn't open %s: %w", filepath.Base(dir), err)
	}
	p, err := r.Paths(ctx)
	if err != nil {
		return "", fmt.Errorf("git couldn't say which repository %s belongs to: %w", filepath.Base(dir), err)
	}
	return repoOfCommon(p.CommonDir), nil
}

func repoOfCommon(common string) string {
	common = filepath.Clean(common)
	if filepath.Base(common) == ".git" {
		return filepath.Dir(common)
	}
	return common
}
