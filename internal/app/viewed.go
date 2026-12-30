package app

import (
	"context"
	"slices"
	"strconv"
	"time"
	"unsafe"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
)

const ViewedPoll = 30 * time.Second

func (a *App) viewedEvery() time.Duration {
	if a.ViewedEvery > 0 {
		return a.ViewedEvery
	}
	return ViewedPoll
}

type viewedRun struct {
	running  bool
	at       time.Time
	marks    unsafe.Pointer
	marksLen int
}

func (a *App) viewedOf(wt core.ID) *viewedRun {
	if a.viewed == nil {
		a.viewed = map[core.ID]*viewedRun{}
	}
	r, ok := a.viewed[wt]
	if !ok {
		r = &viewedRun{}
		a.viewed[wt] = r
	}
	return r
}

func (a *App) tickViewed(now time.Time) {
	if !a.State.Settings.ViewedSyncOn() || a.pulls.token == "" {
		return
	}
	active := a.State.ActiveWorktreeID
	for _, sp := range a.State.Spaces {
		if !a.syncsViewed(sp) {
			continue
		}
		for i := range sp.Worktrees {
			wt := &sp.Worktrees[i]
			r := a.viewedOf(wt.ID)
			if r.running {
				continue
			}
			moved := unsafe.Pointer(unsafe.SliceData(wt.Review.Marks)) != r.marks || len(wt.Review.Marks) != r.marksLen
			due := wt.ID == active && a.windowFocused && now.Sub(r.at) >= a.viewedEvery()

			if !moved && !due {
				continue
			}
			pr, ok := a.PRForBranch(wt.ID)
			if !ok || !pr.Open() {
				r.marks, r.marksLen = unsafe.Pointer(unsafe.SliceData(wt.Review.Marks)), len(wt.Review.Marks)
				continue
			}
			a.syncViewed(now, sp, *wt, pr)
		}
	}
}

func (a *App) syncsViewed(sp core.Space) bool {
	return !sp.NoGit && !a.forgeForSpace(sp.ID).isOther()
}

func (a *App) nextViewedWake() (time.Time, bool) {
	if !a.State.Settings.ViewedSyncOn() || a.pulls.token == "" || !a.windowFocused {
		return time.Time{}, false
	}
	r, ok := a.viewed[a.State.ActiveWorktreeID]
	if !ok || r.at.IsZero() || r.running {
		return time.Time{}, false
	}
	if sp, _, ok := a.spaceOfWorktree(a.State.ActiveWorktreeID); !ok || !a.syncsViewed(sp) || a.noGitIn(sp.ID) {
		return time.Time{}, false
	}
	if pr, ok := a.PRForBranch(a.State.ActiveWorktreeID); !ok || !pr.Open() {
		return time.Time{}, false
	}
	return r.at.Add(a.viewedEvery()), true
}

func (a *App) syncViewed(now time.Time, sp core.Space, wt core.Worktree, pr forge.PR) {
	if a.noGitIn(sp.ID) {
		return
	}
	r := a.viewedOf(wt.ID)
	r.running, r.at = true, now
	r.marks, r.marksLen = unsafe.Pointer(unsafe.SliceData(wt.Review.Marks)), len(wt.Review.Marks)
	review := wt.Review
	var last map[string]string
	known := review.Viewed != nil && review.Viewed.PR == pr.Number
	if known {
		last = review.Viewed.States
	}
	a.pulls.mu.Lock()
	token, repo := a.pulls.token, a.pulls.space(sp.ID).list.Repo
	a.pulls.mu.Unlock()
	dir := expandHome(a.Files, wt.Path)
	wtID := wt.ID
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		var err error
		if repo.Name == "" {
			repo, err = a.repoOf(dir)
		}
		var c forge.API
		if err == nil {
			f := a.forgeFor(repo)
			c, err = f.ClientWithToken(f.TokenOr(token))
		}
		var id string
		var remote map[string]forge.ViewedState
		if err == nil {
			id, remote, err = c.FilesViewed(ctx, repo, pr.Number)
		}
		contents := prContents(context.Background(), a.gitAt(dir), pr)
		local := func(p string) bool {
			return review.MarkIn(prMarkKeys(pr.Number, p), "", contents[p]) == core.Reviewed
		}
		var plan viewedPlan
		if err == nil {
			plan = planViewed(remote, last, known, local)
			for p, on := range plan.push {
				if e := c.MarkFileViewed(ctx, id, p, on); e != nil {
					plan.next[p] = string(remote[p])
				}
			}
		}
		a.post(func() {
			r := a.viewedOf(wtID)
			r.running = false
			if err != nil {
				return
			}
			if _, _, ok := a.worktreeOf(wtID); !ok {
				return
			}
			a.applyViewedHere(a.now(), wtID, pr.Number, plan.here, contents)
			a.apply(a.now(), core.SyncViewed{WorktreeID: wtID, PR: pr.Number, States: plan.next})
			if w, ok := a.State.Worktree(wtID); ok {
				r.marks, r.marksLen = unsafe.Pointer(unsafe.SliceData(w.Review.Marks)), len(w.Review.Marks)
			}
		})
	})
}

func (a *App) applyViewedHere(now time.Time, wt core.ID, pr int, here map[string]forge.ViewedState, contents map[string]string) {
	paths := make([]string, 0, len(here))
	for p := range here {
		paths = append(paths, p)
	}
	slices.Sort(paths)
	for _, p := range paths {
		switch here[p] {
		case forge.Viewed:
			a.apply(now, core.MarkReviewed{WorktreeID: wt, Path: "branch:" + p, Content: contents[p], On: true})
		case forge.Unviewed:
			a.apply(now, core.SetMarks{WorktreeID: wt, Paths: prMarkKeys(pr, p)})
		case forge.Dismissed:
			a.apply(now, core.SetMarks{WorktreeID: wt, Paths: prMarkKeys(pr, p)},
				core.MarkSeen{WorktreeID: wt, Files: []core.SeenTarget{{Path: p}}})
		}
	}
}

func prMarkKeys(pr int, p string) []string {
	return []string{"pr:" + strconv.Itoa(pr) + ":" + p, "branch:" + p, p}
}

func prContents(ctx context.Context, r git.Repo, pr forge.PR) map[string]string {
	head := pr.HeadOID
	if head == "" || gitdiff.RefHead(ctx, r, head) == "" {
		head = "HEAD"
	}
	base := "refs/remotes/origin/" + pr.BaseRef
	if pr.BaseRef == "" || gitdiff.RefHead(ctx, r, base) == "" {
		base = pr.BaseRef
	}
	out := map[string]string{}
	if base == "" {
		return out
	}
	ch, err := gitdiff.RangeChanges(ctx, r, base, head)
	if err != nil {
		return out
	}
	for _, f := range ch.Files {
		out[f.Path] = gitdiff.ContentKey(ch.Base[f.Path], f.Blob)
	}
	return out
}

type viewedPlan struct {
	push map[string]bool
	here map[string]forge.ViewedState
	next map[string]string
}

func planViewed(remote map[string]forge.ViewedState, last map[string]string, known bool, local func(string) bool) viewedPlan {
	p := viewedPlan{push: map[string]bool{}, here: map[string]forge.ViewedState{}, next: map[string]string{}}
	for path, st := range remote {
		mine := local(path)
		was, had := last[path]
		switch {
		case !known || !had:
			if st == forge.Viewed && !mine {
				p.here[path] = forge.Viewed
			}
			if mine && st != forge.Viewed {
				p.push[path] = true
			}
			p.next[path] = string(st)
			if st == forge.Viewed || mine {
				p.next[path] = string(forge.Viewed)
			}
		case string(st) != was:
			switch {
			case st == forge.Viewed && !mine:
				p.here[path] = forge.Viewed
			case st == forge.Dismissed:
				p.here[path] = forge.Dismissed
			case st == forge.Unviewed && mine:
				p.here[path] = forge.Unviewed
			}
			p.next[path] = string(st)
		case mine != (st == forge.Viewed):
			p.push[path] = mine
			p.next[path] = string(forge.Unviewed)
			if mine {
				p.next[path] = string(forge.Viewed)
			}
		default:
			p.next[path] = string(st)
		}
	}
	return p
}
