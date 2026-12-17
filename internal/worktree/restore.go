package worktree

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

var ErrForgotten = errors.New("git no longer knows this worktree")

func placeTaken(path string) error { return placeTakenError{path} }

type placeTakenError struct{ path string }

func (e placeTakenError) Error() string        { return e.path + " is there again" }
func (e placeTakenError) Is(target error) bool { return target == ErrPlaceTaken }

var ErrPlaceTaken = errors.New("its place is taken")

func (t Tool) Restore(kept, path, branch string) (Restored, error) {
	if _, err := realTrash(t.Files, filepath.Dir(kept)); err != nil {
		return Restored{}, err
	}
	if _, err := t.Files.Lstat(kept); err != nil {
		return Restored{}, fmt.Errorf("the checkout is no longer kept: %w", err)
	}
	if _, err := t.Files.Lstat(path); err == nil {
		return Restored{}, placeTaken(path)
	}
	if _, err := t.Files.Stat(filepath.Dir(path)); errors.Is(err, fs.ErrNotExist) {
		if err := t.Files.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return Restored{}, err
		}
	}
	admin, ok, err := Owns(t.Files, kept, path)
	if err != nil {
		return Restored{}, err
	}
	if !ok {
		return Restored{}, ErrForgotten
	}
	if err := t.Files.Rename(kept, path); err != nil {
		return Restored{}, err
	}
	forgotten := func() (Restored, error) {
		_ = t.Files.Rename(path, kept)
		if ok && linksTo(t.Files, admin, path) {
			_ = repoint(t.Files, admin, ok, kept, kept)
		}
		return Restored{}, ErrForgotten
	}
	if !ok {
		return forgotten()
	}
	if _, err := t.Files.Lstat(admin); errors.Is(err, fs.ErrNotExist) {
		return forgotten()
	}
	if !linksTo(t.Files, admin, path) {
		if err := repoint(t.Files, admin, ok, path, kept); err != nil {
			_ = t.Files.Rename(path, kept)
			return Restored{}, fmt.Errorf("bento couldn't point git's registration back to %s: %w", path, err)
		}
	}
	if _, err := t.repo(path).Paths(context.Background()); err != nil {
		return forgotten()
	}
	return t.Unkeep(path, kept, branch)
}

func (t Tool) Unkeep(path, kept, branch string) (Restored, error) {
	admin, ok, err := Owns(t.Files, path, kept)
	if err != nil {
		return Restored{}, err
	}
	if !ok {
		return Restored{}, ErrForgotten
	}
	if !linksTo(t.Files, admin, path) {
		_ = repoint(t.Files, admin, ok, path, kept)
	}
	ctx := context.Background()
	_ = t.repo(path).Unlock(ctx, path)
	return t.putOnBranch(ctx, path, branch)
}

type KeptRef struct {
	Ref  git.Ref
	What string
	By   string
}

type EndStopped struct {
	What string
	Err  error
}

func (e *EndStopped) Error() string { return "bento couldn't " + e.What + " (" + e.Err.Error() + ")" }
func (e *EndStopped) Unwrap() error { return e.Err }

func (t Tool) Discard(dir, kept, path string) ([]KeptRef, error) {
	r := t.repo(dir)
	refs, err := t.endKept(r, kept, path, filepath.Base(path))
	if err != nil {
		return refs, err
	}
	if filepath.Base(filepath.Dir(kept)) == trashDir {
		t.sweep(r, filepath.Dir(kept))
	}
	return refs, nil
}

func (t Tool) endKept(r git.Repo, kept, path, name string) ([]KeptRef, error) {
	admin, ours, err := Owns(t.Files, kept, path)
	if err != nil {
		return nil, &EndStopped{What: "read whose its folder is", Err: err}
	}
	inTrash := filepath.Base(filepath.Dir(kept)) == trashDir
	if !ours {
		if inTrash {
			if err := removeFromTrash(t.Files, filepath.Dir(kept), filepath.Base(kept)); err != nil {
				return nil, err
			}
		}
		return nil, nil
	}
	refs, err := t.KeepOnly(r, kept, name, time.Now())
	if err != nil {
		return refs, err
	}
	if !inTrash {
		ctx := context.Background()
		if err := t.forgetKeptAt(ctx, r, kept, path); err != nil {
			_ = t.forgetKeptAt(ctx, r, kept, "")
		}
		return refs, nil
	}
	if err := removeFromTrash(t.Files, filepath.Dir(kept), filepath.Base(kept)); err != nil {
		return refs, err
	}
	if at, ok := checkoutOf(t.Files, admin); ok && t.provedGone(at) {
		_ = removeRegistration(t.Files, admin)
	}
	return refs, nil
}

func (t Tool) KeepOnly(r git.Repo, kept, name string, at time.Time) ([]KeptRef, error) {
	ctx := context.Background()
	h, err := HeadOf(t.Files, t.repo(kept), kept)
	if err != nil {
		return nil, &EndStopped{What: "read its HEAD", Err: err}
	}
	var refs []KeptRef
	for _, c := range []struct {
		oid  git.Oid
		what string
	}{{h.At, "head"}, {h.Stash, "autostash"}} {
		if c.oid == "" {
			continue
		}
		if held, err := heldByRef(ctx, r, c.oid); err == nil && held {
			continue
		}
		ref := git.Ref(string(RemovedRef(name, at)) + "/" + c.what)
		if err := r.UpdateRef(ctx, ref, c.oid, "", "bento: a kept checkout's end keeps its commits"); err != nil {
			return refs, &EndStopped{What: "keep its commit first", Err: err}
		}
		k := KeptRef{Ref: ref, What: c.what}
		if c.what == "autostash" {
			k.By = h.HeldBy
		}
		refs = append(refs, k)
	}
	return refs, nil
}

func heldByRef(ctx context.Context, r git.Facts, oid git.Oid) (bool, error) {
	refs, err := r.Refs(ctx, "refs/heads/", "refs/remotes/", "refs/bento/")
	if err != nil {
		return false, err
	}
	for _, ref := range refs {
		if ref.Oid == "" || strings.HasSuffix(string(ref.Name), "/HEAD") {
			continue
		}
		if ref.Oid == oid {
			return true, nil
		}
		if ok, err := r.IsAncestor(ctx, oid, ref.Oid); err != nil {
			return false, err
		} else if ok {
			return true, nil
		}
	}
	return false, nil
}

func (t Tool) discardKept(r git.Repo, kept string) error {
	if filepath.Base(filepath.Dir(kept)) != trashDir {
		return nil
	}
	err := removeFromTrash(t.Files, filepath.Dir(kept), filepath.Base(kept))
	t.sweep(r, filepath.Dir(kept))
	return err
}

func (t Tool) sweep(r git.Repo, trash string) {
	sweepTrash(t.Files, trash, t.Held, t.Swept, func(entry, name string) error {
		_, err := t.endKept(r, entry, "", name)
		return err
	})
}

func (t Tool) LeftKept(dir string) []string {
	list, err := t.repo(dir).List(context.Background())
	if err != nil {
		return nil
	}
	var left []string
	for _, w := range list {
		if w.Locked != keptReason || w.Path == "" {
			continue
		}
		if t.provedGone(w.Path) {
			left = append(left, w.Path)
		}
	}
	return left
}

func (t Tool) provedGone(path string) bool {
	if _, err := t.Files.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
		return false
	}
	fi, err := t.Files.Lstat(filepath.Dir(path))
	return err == nil && fi.IsDir()
}

func (t Tool) ForgetKept(dir string, paths []string) []string {
	if len(paths) == 0 {
		return nil
	}
	ctx, r := context.Background(), t.repo(dir)
	var left []string
	for _, path := range paths {
		if err := t.forgetRegistration(ctx, r, path); err != nil {
			left = append(left, path+": "+err.Error())
		}
	}
	if trash, err := trashOf(t.Files, ctx, r); err == nil {
		t.sweep(r, trash)
	}
	return left
}

func (t Tool) forgetRegistration(ctx context.Context, r git.Repo, path string) error {
	if !t.provedGone(path) {
		return fmt.Errorf("%s may still be there", path)
	}
	p, err := r.Paths(ctx)
	if err != nil {
		return err
	}
	admin, ok := t.registrationOf(filepath.Join(p.CommonDir, "worktrees"), path)
	if ok {
		if _, err := lstatAdmin(t.Files, admin, "modules"); !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("its registration holds a submodule's repository")
		}
	}
	if filepath.Base(filepath.Dir(path)) == trashDir {
		if !ok {
			return nil
		}
		return removeRegistration(t.Files, admin)
	}
	_ = r.Unlock(ctx, path)
	_, err = r.Remove(ctx, path, true).Wait()
	return err
}

func (t Tool) registrationOf(worktrees, path string) (string, bool) {
	entries, err := t.Files.ReadDir(worktrees)
	if err != nil {
		return "", false
	}
	for _, e := range entries {
		admin := filepath.Join(worktrees, e.Name())
		at, ok := checkoutOf(t.Files, admin)
		if !ok {
			continue
		}
		if at == filepath.Clean(path) || filepath.Base(at) == filepath.Base(path) && samePlace(t.Files, filepath.Dir(at), filepath.Dir(path)) {
			return admin, true
		}
	}
	return "", false
}

func checkoutOf(fsys files.FS, admin string) (string, bool) {
	at, ok, _ := checkoutRead(fsys, admin)
	return at, ok
}

func checkoutRead(fsys files.FS, admin string) (string, bool, error) {
	name := filepath.Join(admin, "gitdir")
	b, err := readAdmin(fsys, admin, "gitdir")
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", false, nil
		}
		return "", false, fmt.Errorf("%s: %w", name, err)
	}
	named := strings.TrimSpace(string(b))
	if named == "" {
		return "", false, nil
	}
	switch {
	case !filepath.IsAbs(named):
		named = filepath.Join(admin, named)
	default:
		if id, _, ok := remenv.SplitRemEnvPath(admin); ok {
			if _, _, prefixed := remenv.SplitRemEnvPath(named); !prefixed {
				named = remenv.RemEnvPath(id, named)
			}
		}
	}
	return filepath.Dir(filepath.Clean(named)), true, nil
}

func removeRegistration(fsys files.FS, admin string) error {
	parent := filepath.Dir(admin)
	if filepath.Base(parent) != "worktrees" {
		return fmt.Errorf("%s is no registration of git's", admin)
	}
	before, err := fsys.Lstat(parent)
	if err != nil {
		return err
	}
	if !before.IsDir() {
		return fmt.Errorf("%s is no folder", parent)
	}
	return removeUnder(fsys, parent, before, filepath.Base(admin))
}

const unmergedListed = 50

func Unmerged(r, at git.Repo, branch string) (base string, commits []string, loose bool, err error) {
	ctx := context.Background()
	base = DefaultBranch(r)
	log := func(in git.History, q git.LogQuery) ([]string, error) {
		q.Limit = unmergedListed
		list, err := in.Log(ctx, q)
		if err != nil {
			return nil, err
		}
		var lines []string
		for _, c := range list {
			lines = append(lines, c.Short+" "+c.Subject)
		}
		return lines, nil
	}
	named := branch != "" && branch != "HEAD"
	h, err := at.Head(ctx)
	if err != nil {
		return base, nil, false, err
	}
	if !named || h.Branch == "" {
		if h.Oid != "" {
			if commits, err = log(at, git.LogQuery{Include: []git.Oid{h.Oid}, ExcludeRefs: []string{"refs/heads/", "refs/remotes/"}}); err != nil {
				return base, nil, false, err
			}
		}
		loose = len(commits) > 0
	}
	if !named || branch == base {
		return base, commits, loose, nil
	}
	got, err := r.Resolve(ctx, git.Ref("refs/heads/"+branch), git.Ref("refs/heads/"+base), git.Ref("refs/remotes/origin/"+base))
	if err != nil {
		return base, nil, false, err
	}
	tip := got[git.Ref("refs/heads/"+branch)]
	if tip == "" || integrated(ctx, r, base, branch) {
		return base, commits, loose, nil
	}
	q := git.LogQuery{Include: []git.Oid{tip}}
	if target := integrationTarget(ctx, r, base, got); target != "" {
		q.Exclude = []git.Oid{target}
	}
	own, err := log(r, q)
	if err != nil {
		return base, nil, false, err
	}
	return base, append(commits, own...), loose, nil
}
