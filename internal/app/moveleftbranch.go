package app

import (
	"context"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/git"
)

var keptRefPrefixes = []string{"refs/bento/left/", "refs/bento/replaced/", "refs/bento/removed/", "refs/bento/kept/", "refs/bento/deleted/"}

func leftRef(branch, tip string, now time.Time) git.Ref {
	return git.Ref("refs/bento/left/" + branch + "/" + now.UTC().Format("2006-01-02T150405") + "-" + tip[:min(7, len(tip))])
}

func keepLeftBranchTip(ctx context.Context, r git.Repo, branch, tip string, now time.Time) (git.Ref, error) {
	refs, err := r.Refs(ctx, keptRefPrefixes...)
	if err != nil {
		return "", err
	}
	for _, ref := range refs {
		if ref.Oid == git.Oid(tip) {
			return ref.Name, nil
		}
	}
	for _, ref := range refs {
		if in, err := r.IsAncestor(ctx, git.Oid(tip), ref.Oid); err == nil && in {
			return ref.Name, nil
		}
	}
	base := leftRef(branch, tip, now)
	ref := base
	for n := 2; ; n++ {
		err := r.UpdateRef(ctx, ref, git.Oid(tip), "", "bento: the branch its worktree moved away from")
		if err == nil {
			return ref, nil
		}
		if n > 20 {
			return "", err
		}
		ref = git.Ref(string(base) + "-" + strconv.Itoa(n))
	}
}

type leftBranchEnd struct {
	why  string
	kept git.Ref
	done bool
}

func (a *App) dropLeftBranch(f core.SetAsideFolder, move core.ID) {
	moved, tip := a.State.MovedAwayFrom(f.SpaceID, f.RemEnv, f.Branch)
	run := &continueRun{pc: core.PendingContinue{ID: move, WorktreeID: moved, Moves: true}, agent: f.Agent}
	place := a.State.PlaceName(f.RemEnv)
	if tip == "" || f.Trash == "" {
		_ = a.Dispatch(a.now(), core.SetAsideBranchDone{ID: f.ID})
		return
	}
	repo := repoOfCommon(filepath.Dir(filepath.Dir(expandHome(a.Files, f.Trash))))
	branch, now := f.Branch, a.now()
	if _, running := a.leftDrops[f.ID]; running {
		return
	}
	if a.leftDrops == nil {
		a.leftDrops = map[core.ID][]func(){}
	}
	a.leftDrops[f.ID] = nil
	a.background(func() {
		end := a.leftBranchLook(repo, branch, tip, now)
		a.post(func() {
			waiting := a.leftDrops[f.ID]
			delete(a.leftDrops, f.ID)
			defer func() {
				for _, w := range waiting {
					w()
				}
			}()
			switch {
			case end.why == "":
				a.logMove(run, "removed "+branch+" on "+place+" at "+shortOid(tip)+", its tip kept as "+string(end.kept), nil)
				a.sayBranchWent(f.ID)
			default:
				a.logMove(run, branch+" on "+place+" stays: "+end.why, nil)
			}
			if end.done {
				_ = a.Dispatch(a.now(), core.SetAsideBranchDone{ID: f.ID})
			}
		})
	})
}

func (a *App) leftBranchLook(repo, branch, tip string, now time.Time) leftBranchEnd {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	r := a.gitAt(repo)
	ref := git.Ref("refs/heads/" + branch)
	list, err := r.List(ctx)
	var got map[git.Ref]git.Oid
	if err == nil {
		got, err = r.Resolve(ctx, ref)
	}
	switch {
	case err != nil:
		return leftBranchEnd{why: "git couldn't read it: " + gitSaid("", err)}
	case got[ref] == "":
		return leftBranchEnd{why: "it is gone already", done: true}
	case slices.ContainsFunc(list, func(w git.WorktreeInfo) bool { return w.Branch == branch }):
		return leftBranchEnd{why: "a folder holds it", done: true}
	case got[ref] != git.Oid(tip):
		return leftBranchEnd{why: "it moved since: it is at " + shortOid(string(got[ref])) + ", not where the worktree left it (" + shortOid(tip) + ")", done: true}
	}
	kept, err := keepLeftBranchTip(ctx, r, branch, tip, now)
	if err != nil {
		return leftBranchEnd{why: "git couldn't keep its tip first: " + gitSaid("", err)}
	}
	if err := r.UpdateRef(ctx, ref, "", git.Oid(tip), "bento: its worktree moved away"); err != nil {
		return leftBranchEnd{why: "git didn't delete it: " + gitSaid("", err), kept: kept, done: true}
	}
	return leftBranchEnd{kept: kept, done: true}
}

func (a *App) dropRemovedLeftBranch(space core.ID, item *removeItem) {
	if item.deleteBranch || item.repo == "" || item.branch == "" || item.branch == "HEAD" {
		return
	}
	moved, tip := a.State.MovedAwayFrom(space, item.remEnv, item.branch)
	if moved == "" || moved == item.wt {
		return
	}
	run := &continueRun{pc: core.PendingContinue{WorktreeID: moved, Moves: true}}
	place := a.State.PlaceName(item.remEnv)
	repo, branch, wt, now := item.repo, item.branch, item.wt, a.now()
	if a.leftDrops == nil {
		a.leftDrops = map[core.ID][]func(){}
	}
	a.leftDrops[wt] = nil
	a.background(func() {
		end := a.leftBranchLook(repo, branch, tip, now)
		a.post(func() {
			waiting := a.leftDrops[wt]
			delete(a.leftDrops, wt)
			defer func() {
				for _, w := range waiting {
					w()
				}
			}()
			if end.why != "" {
				a.logMove(run, branch+" on "+place+" stays after its folder's removal: "+end.why, nil)
				return
			}
			a.logMove(run, "removed "+branch+" on "+place+" with its folder at "+shortOid(tip)+", its tip kept as "+string(end.kept), nil)
			_ = a.Dispatch(a.now(), core.RemovedBranchKept{ID: wt, Ref: string(end.kept), At: tip})
		})
	})
}

func (a *App) sayBranchWent(id core.ID) {
	for _, n := range a.State.Notices {
		if !slices.ContainsFunc(n.Actions, func(x core.NoticeAction) bool { return x.Cmd == core.RestoreSetAside{ID: id} }) {
			continue
		}
		if body, ok := branchWentWords(n.Body); ok {
			n.Body = body
			a.apply(a.now(), core.UpdateNotice{Notice: n})
		}
	}
}

func branchWentWords(body string) (string, bool) {
	head, ok := strings.CutSuffix(body, ". Restore brings it back.")
	if !ok {
		return body, false
	}
	return head + ", its branch with it. Restore brings both back.", true
}
