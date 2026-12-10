package app

import (
	"cmp"
	"context"
	"fmt"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

func (a *App) asMade(ctx context.Context, path string, ownBranch bool) string {
	why, _ := a.madeAt(ctx, path, ownBranch)
	return why
}

func (a *App) asMadeAt(ctx context.Context, path string, ownBranch bool, at git.Oid) string {
	why, _ := a.madeAtWith(ctx, path, ownBranch, at)
	return why
}

func (a *App) madeAt(ctx context.Context, path string, ownBranch bool) (string, git.Oid) {
	return a.madeAtWith(ctx, path, ownBranch, "")
}

func (a *App) madeAtWith(ctx context.Context, path string, ownBranch bool, want git.Oid) (string, git.Oid) {
	a.forgetRepo(path)
	r, err := a.gitRepo(path)
	if err != nil {
		return "bento couldn't read it: " + err.Error(), ""
	}
	st, err := r.Status(ctx, git.StatusOptions{Untracked: true})
	if err != nil {
		return "bento couldn't read it: " + err.Error(), ""
	}
	if n := len(st.Files); n > 0 {
		return plural(n, "uncommitted file", "uncommitted files") + " in it", ""
	}
	log, err := r.Reflog(ctx, "HEAD", 0)
	if err != nil {
		return "bento couldn't read its HEAD's moves: " + err.Error(), ""
	}
	if len(log) == 0 {
		return "bento can't tell which commit it was made at", ""
	}
	at := log[len(log)-1].Oid
	if want != "" {
		at = want
	}
	if st.Head.Oid != at {
		return "its HEAD isn't the commit bento made it at", at
	}
	ignored, err := a.ignoredOf(ctx, path)
	if err != nil {
		return "bento couldn't read the files git ignores in it: " + err.Error(), at
	}
	if l := a.lookIgnored(path, "", ignored); len(l.own)+len(l.others) > 0 {
		n := len(l.own) + l.otherFiles
		return plural(n, "file git ignores", "files git ignores") + " in it", at
	}
	if !ownBranch || st.Head.Oid == "" {
		return "", at
	}
	elsewhere, err := commitElsewhere(ctx, r, st.Head)
	if err != nil {
		return "bento couldn't read its commits: " + err.Error(), at
	}
	if !elsewhere {
		return "its branch has commits that are nowhere else", at
	}
	return "", at
}

func commitElsewhere(ctx context.Context, r git.Facts, head git.Head) (bool, error) {
	refs, err := r.Refs(ctx, "refs/heads/", "refs/remotes/")
	if err != nil {
		return false, err
	}
	own := git.Ref("refs/heads/" + head.Branch)
	for _, ref := range refs {
		if ref.Name == own || ref.Oid == "" || strings.HasSuffix(string(ref.Name), "/HEAD") {
			continue
		}
		if ok, err := r.IsAncestor(ctx, head.Oid, ref.Oid); err != nil {
			return false, err
		} else if ok {
			return true, nil
		}
	}
	return false, nil
}

func (a *App) dropAsMade(dir, path, branch string, ownBranch bool, place string, then func(removed bool)) {
	if a.tabOpenIn(path) {
		a.leftAsIs(path, branch, place, "a tab is open in it")
		if then != nil {
			then(false)
		}
		return
	}
	tool := a.Worktrees
	a.background(func() {
		ctx := context.Background()
		why, at := a.madeAt(ctx, path, ownBranch)
		removed := false
		var said string
		if why == "" {
			var res worktree.RemoveResult
			a.changeCheckout([]string{path}, func() {
				res = tool.Remove(ctx, dir, worktree.RemoveOptions{Branch: branch, Path: path, NoHooks: true, Foreground: true}, worktree.RemoveWatch{})
			})
			removed = res.Err == nil
			if removed && ownBranch && a.branchAt(ctx, dir, branch, at) {
				_ = worktree.DeleteBranch(a.gitAt(dir), branch)
			}
			if !removed {
				said = gitSaid(res.Output, res.Err)
			}
		}
		a.post(func() {
			e := RemoveLogEntry{Kind: "as made", Worktree: branch, Tool: "git", DeleteBranch: ownBranch,
				Place: place, Path: path, Who: "bento", Look: cmp.Or(why, "as made"), Outcome: "removed"}
			if !removed {
				e.Outcome, e.Error = "stays", said
				a.leftAsIs(path, branch, place, cmpWhy(why, said))
			}
			a.logRemoval(e)
			if then != nil {
				then(removed)
			}
		})
	})
}

func (a *App) tabOpenIn(path string) bool {
	for _, sp := range a.State.Spaces {
		for _, w := range sp.Worktrees {
			if len(w.Tabs) > 0 && samePath(a.Files, expandHome(a.Files, w.Path), path) {
				return true
			}
		}
	}
	return false
}

func (a *App) branchAt(ctx context.Context, dir, branch string, at git.Oid) bool {
	r, err := a.gitRepo(dir)
	if err != nil || at == "" {
		return false
	}
	ref := git.Ref("refs/heads/" + branch)
	tips, err := r.Resolve(ctx, ref)
	return err == nil && tips[ref] == at
}

func cmpWhy(why, said string) string {
	if why != "" {
		return why
	}
	return said
}

func (a *App) leftAsIs(path, branch, place, why string) {
	a.apply(a.now(), core.AddNotice{Notice: core.Notice{
		Title: fmt.Sprintf("bento left %s on %s", branch, place),
		Body:  fmt.Sprintf("bento didn't remove it: %s. It is at %s.", strings.TrimSuffix(why, "."), path),
	}})
}
