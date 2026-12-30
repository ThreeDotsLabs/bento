package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

type remEnvStart struct {
	oid, ref string
	existing bool
	drop     string
}

type remEnvStartIn struct {
	dir, branch, base, remote string
	pr                        int
	words                     forge.Words
	asIs                      bool
	parent                    core.Worktree
	remEnv                    core.ID
	from                      bool
}

func (a *App) remEnvStartInOf(run *createRun) remEnvStartIn {
	in := remEnvStartIn{dir: run.dir, branch: run.branch, base: run.base, remote: run.remote, pr: run.pr, words: run.words, asIs: run.asIs, remEnv: run.remEnv}
	if run.parent != "" && run.base != "" {
		if _, wt, ok := a.worktreeOf(run.parent); ok && wt.Branch == run.base {
			in.parent = wt
		}
	}
	if run.startFrom != "" {
		if _, wt, ok := a.worktreeOf(run.startFrom); ok {
			in.parent = wt
		}
	}
	return in
}

func (a *App) parentOnRemEnv(run *createRun) (core.Worktree, bool) {
	if run.remEnv != "" {
		return core.Worktree{}, false
	}
	in := a.remEnvStartInOf(run)
	return in.parent, in.parent.RemEnv != ""
}

func (a *App) remEnvStartOf(ctx context.Context, in remEnvStartIn) (*remEnvStart, error) {
	mac := a.gitAt(in.dir)
	st := &remEnvStart{}
	switch {
	case in.pr > 0:
		ref, res, ok := a.fetchPullHead(ctx, in.dir, in.remote, in.pr, in.words)
		if !ok {
			return nil, res.Err
		}
		st.ref, st.existing = ref, true
		if worktree.BranchExists(mac, in.branch) {
			st.ref = "refs/heads/" + in.branch
		}
	case in.asIs:
		st.existing = true
		switch r := worktree.RemoteWithBranch(mac, in.branch); {
		case worktree.BranchExists(mac, in.branch):
			st.ref = "refs/heads/" + in.branch
		case r != "" && r != "origin":
			st.ref = "refs/remotes/" + r + "/" + in.branch
		default:
			return st, nil
		}
	case in.parent.ID != "" && in.parent.RemEnv == in.remEnv:
		got, err := a.gitAt(in.parent.Path).Resolve(ctx, "HEAD")
		if err != nil || got["HEAD"] == "" {
			return nil, fmt.Errorf("reading %s's last commit: %v", in.parent.DisplayName(), err)
		}
		st.oid = string(got["HEAD"])
		return st, nil
	case in.parent.ID != "" && in.parent.RemEnv != "":
		ref, err := a.bringParentToMac(ctx, in.parent, in.dir, in.branch)
		if err != nil {
			return nil, err
		}
		st.ref, st.drop = ref, ref
	case in.parent.ID != "":
		st.ref = "refs/heads/" + in.parent.Branch
	case in.base != "" && in.from:
		switch {
		case worktree.BranchExists(mac, in.base):
			st.ref = "refs/heads/" + in.base
		case refAt(ctx, mac, "refs/remotes/"+in.base) != "":
			st.ref = "refs/remotes/" + in.base
		default:
			return nil, nil
		}
	default:
		return nil, nil
	}
	st.oid = refAt(ctx, mac, st.ref)
	if st.oid == "" {
		a.dropMacRef(in.dir, st.drop)
		return nil, fmt.Errorf("%s isn't in this Mac's checkout", strings.TrimPrefix(st.ref, "refs/heads/"))
	}
	return st, nil
}

func refAt(ctx context.Context, r git.Facts, ref string) string {
	got, err := r.Resolve(ctx, git.Ref(ref))
	if err != nil {
		return ""
	}
	return string(got[git.Ref(ref)])
}

func (a *App) bringParentToMac(ctx context.Context, parent core.Worktree, dir, branch string) (string, error) {
	ref := fromRemEnvRefs + "start-" + worktree.Sanitize(branch)
	if _, err := a.bringToMacRef(ctx, parent.Path, dir, "HEAD", ref, nil); err != nil {
		return "", fmt.Errorf("bringing %s's commits to this Mac: %w", parent.DisplayName(), err)
	}
	return ref, nil
}

func (a *App) dropMacRef(dir, ref string) {
	if ref == "" {
		return
	}
	mac := a.realAt(dir)
	if old := refAt(context.Background(), mac, ref); old != "" {
		_ = mac.UpdateRef(context.Background(), git.Ref(ref), "", git.Oid(old), "bento: the worktree is made")
	}
}

func (a *App) sendStart(ctx context.Context, api remenv.API, dir, remEnv string, st *remEnvStart, whole bool, told func(remenv.Progress)) (string, error) {
	if st.ref == "" {
		return "", nil
	}
	revs := []string{st.ref}
	if !whole {
		revs = append(revs, "--not", "--exclude=origin/pull/*", "--remotes=origin")
	}
	f, err := a.Files.CreateTemp("", "bento-start-*.bundle")
	if err != nil {
		return "", err
	}
	name := f.Name()
	defer func() { _ = a.Files.Remove(name) }()
	h := sha256.New()
	cw := &countWriter{w: io.MultiWriter(f, h)}
	err = a.realAt(dir).Bundle(ctx, cw, revs...)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil && strings.Contains(err.Error(), "empty bundle") {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("bundling the commits on this Mac: %w", err)
	}
	total := cw.n
	told(remenv.Progress{Step: "fetch", Text: "only what " + remEnv + " doesn't have · " + remenv.MB(total)})
	r, err := a.Files.Open(name)
	if err != nil {
		return "", err
	}
	defer r.Close()
	return api.Seed(ctx, r, hex.EncodeToString(h.Sum(nil)), func(n int64) {
		told(remenv.Progress{Step: "fetch", Text: "sending: " + remenv.MB(n) + " of " + remenv.MB(total), Done: n, Total: total})
	})
}

func lacksStartBase(err error) bool {
	return err != nil && (errors.Is(err, git.ErrBundleBase) || strings.Contains(err.Error(), "prerequisite"))
}

func startWords(in remEnvStartIn) string {
	switch {
	case in.pr > 0:
		return in.words.Ref(in.pr)
	case in.asIs:
		return in.branch + " as it is"
	}
	return in.parent.DisplayName()
}
