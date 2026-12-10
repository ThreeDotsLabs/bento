package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

type ownWork struct {
	uncommitted, untracked []string
	commits, ignored       int
}

func (w ownWork) asks() bool {
	return len(w.uncommitted)+len(w.untracked) > 0 || w.commits > 0
}

func (a *App) ownWorkOf(ctx context.Context, dstRepo, srcRepo git.Repo, dst, main, dstName string) (ownWork, error) {
	var w ownWork
	if s, err := gitdiff.ReadStopped(ctx, dstRepo); err != nil {
		return w, err
	} else if s.Stops() {
		return w, fmt.Errorf("%s: nothing was reset", s.Refusal(dstName))
	}
	in, err := gitdiff.InTheWay(ctx, a.Files, dst, dstRepo, srcRepo)
	if err != nil {
		return w, err
	}
	if len(in) > 0 {
		return w, gitdiff.OwnFilesError{Paths: in}
	}
	st, err := dstRepo.Status(ctx, git.StatusOptions{Untracked: true})
	if err != nil {
		return w, err
	}
	for _, f := range st.Files {
		if f.Kind == git.Untracked {
			w.untracked = append(w.untracked, f.Path)
			continue
		}
		w.uncommitted = append(w.uncommitted, f.Path)
	}
	if w.commits, err = loneCommits(ctx, dstRepo, srcRepo, st.Head); err != nil {
		return w, err
	}
	ignored, err := a.ignoredOf(ctx, dst)
	if err != nil {
		return w, err
	}
	w.ignored = len(a.lookIgnored(dst, main, ignored).own)
	return w, nil
}

func loneCommits(ctx context.Context, dst, src git.Repo, head git.Head) (int, error) {
	if head.Oid == "" {
		return 0, nil
	}
	srcHead, err := gitdiff.Head(ctx, src)
	if err != nil {
		return 0, err
	}
	exclude := []git.Oid{git.Oid(srcHead)}
	refs, err := dst.Refs(ctx, "refs/")
	if err != nil {
		return 0, err
	}
	own := git.Ref("refs/heads/" + head.Branch)
	for _, r := range refs {
		if r.Name != own && r.Oid != "" {
			exclude = append(exclude, r.Oid)
		}
	}
	log, err := dst.Log(ctx, git.LogQuery{Include: []git.Oid{head.Oid}, Exclude: exclude})
	if err != nil {
		return 0, err
	}
	return len(log), nil
}

func untrackedOf(ctx context.Context, r git.Repo) ([]string, error) {
	st, err := r.Status(ctx, git.StatusOptions{Untracked: true})
	if err != nil {
		return nil, err
	}
	var out []string
	for _, f := range st.Files {
		if f.Kind == git.Untracked {
			out = append(out, f.Path)
		}
	}
	return out, nil
}

type keptRefError struct{ err error }

func (e keptRefError) Error() string {
	return "bento couldn't keep the work as a ref, so nothing was reset: " + gitSaid("", e.err)
}

type changedError struct{ dst, ref string }

func (e changedError) Error() string {
	return e.dst + " changed while bento kept its work: nothing was reset"
}

type keptWork struct {
	ref        git.Ref
	out, reset bool
}

func (k keptWork) say(n core.Notice, dst, src string) core.Notice {
	if k.ref == "" {
		return n
	}
	line := keptLine(dst, k.ref)
	if !strings.Contains(n.Body, line) {
		var what string
		switch {
		case k.out && k.reset:
			what = dst + "'s uncommitted changes left its folder, and it starts from " + src + "'s commit now."
		case k.out:
			what = dst + "'s uncommitted changes left its folder; it is still at its own commit."
		case k.reset:
			what = dst + " starts from " + src + "'s commit now."
		}
		body := n.Body
		if what != "" {
			body = strings.TrimSpace(strings.ReplaceAll(body, "Nothing was moved.", ""))
			n.Title = strings.TrimSuffix(n.Title, ": nothing was moved")
		}
		n.Body = strings.Join(slices.DeleteFunc([]string{body, what, line}, func(s string) bool { return s == "" }), " ")
	}
	if !slices.ContainsFunc(n.Actions, func(a core.NoticeAction) bool { return a.Label == "Copy Ref Name" }) {
		n.Actions = append(n.Actions, core.NoticeAction{Label: "Copy Ref Name", Cmd: core.CopyText{Text: string(k.ref)}, Plain: true})
	}
	n.Until = time.Time{}
	return n
}

func (a *App) keepAndStart(ctx context.Context, dstRepo, srcRepo git.Repo, dst, main, dstName, srcName string, now time.Time) (keptWork, error) {
	var k keptWork
	w, err := a.ownWorkOf(ctx, dstRepo, srcRepo, dst, main, dstName)
	if err != nil {
		return k, err
	}
	if !w.asks() {
		if err := gitdiff.StartFrom(ctx, a.Files, dst, dstRepo, srcRepo); err != nil {
			return k, err
		}
		k.reset = true
		return k, nil
	}
	before, err := dstRepo.Head(ctx)
	if err != nil {
		return k, err
	}
	msg := fmt.Sprintf("bento: what %s had before Start from %s", dstName, srcName)
	kept, tree, err := dstRepo.KeepFolder(ctx, msg)
	if err != nil {
		return k, keptRefError{err}
	}
	ref, err := a.writeKeptRef(ctx, dstRepo, worktree.StartFromRef(dstName, now), kept)
	if err != nil {
		return k, keptRefError{err}
	}
	k.ref = ref
	if a.afterKept != nil {
		a.afterKept()
	}
	after, err := dstRepo.Head(ctx)
	if err != nil {
		return k, err
	}
	_, again, err := dstRepo.KeepFolder(ctx, msg)
	if err != nil {
		return k, err
	}
	if again != tree || after.Oid != before.Oid || after.Branch != before.Branch {
		return k, changedError{dst: dstName, ref: string(ref)}
	}
	st, err := dstRepo.Status(ctx, git.StatusOptions{})
	if err != nil {
		return k, err
	}
	var back []string
	for _, f := range st.Files {
		if f.Kind == git.Untracked {
			continue
		}
		back = append(back, f.Path)
		if f.OldPath != "" && !slices.Contains(back, f.OldPath) {
			back = append(back, f.OldPath)
		}
	}
	if len(back) > 0 {
		err := a.lookFailed("restore")
		if err == nil {
			err = dstRepo.Checkout(ctx, back...)
		}
		k.out = err == nil || a.leftTheFolder(ctx, dstRepo, back)
		if err != nil {
			return k, err
		}
	}
	if err := a.lookFailed("reset"); err != nil {
		return k, err
	}
	if err := gitdiff.StartFrom(ctx, a.Files, dst, dstRepo, srcRepo); err != nil {
		return k, err
	}
	k.reset = true
	return k, nil
}

func (a *App) leftTheFolder(ctx context.Context, r git.Repo, back []string) bool {
	st, err := r.Status(ctx, git.StatusOptions{})
	if err != nil {
		return true
	}
	still := map[string]bool{}
	for _, f := range st.Files {
		still[f.Path] = true
		if f.OldPath != "" {
			still[f.OldPath] = true
		}
	}
	for _, p := range back {
		if !still[p] {
			return true
		}
	}
	return false
}

func (a *App) writeKeptRef(ctx context.Context, r git.Repo, ref git.Ref, commit git.Oid) (git.Ref, error) {
	if err := a.lookFailed("kept ref"); err != nil {
		return "", err
	}
	taken, err := r.Refs(ctx, string(ref))
	if err != nil {
		return "", err
	}
	name := ref
	for i := 2; slices.ContainsFunc(taken, func(t git.RefInfo) bool { return t.Name == name }); i++ {
		name = git.Ref(fmt.Sprintf("%s-%d", ref, i))
	}
	return name, r.UpdateRef(ctx, name, commit, "", "bento: Start from keeps the worktree's work")
}

func (r *moveRun) startFromAsk(w ownWork) core.StartFromAsk {
	again := r.req
	again.KeepOwn = true
	return core.StartFromAsk{Move: again, Dst: r.dstName, Src: r.srcName, Uncommitted: w.uncommitted, Untracked: w.untracked, Commits: w.commits, Ignored: w.ignored}
}

func keptLine(dst string, ref git.Ref) string {
	return "What " + dst + " had is kept as " + string(ref) + "."
}

func startFromLines(w ownWorkParam, dst, src string) []string {
	var out []string
	if n := len(w.Uncommitted) + len(w.Untracked); n > 0 {
		out = append(out, "Uncommitted: "+plural(n, "file", "files")+" of "+dst+"'s · tracked ones leave the folder · kept in the ref")
	}
	if w.Commits > 0 {
		out = append(out, "Not in "+src+": "+plural(w.Commits, "commit", "commits")+" · stay as the ref")
	}
	if len(out) > 0 {
		out = append(out, "bento keeps what "+dst+" has as a ref under refs/bento/kept/ first.")
	}
	return out
}

func isStartFromStop(err error) bool {
	var kr keptRefError
	var ch changedError
	return errors.As(err, &kr) || errors.As(err, &ch)
}
