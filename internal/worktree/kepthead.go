package worktree

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/git"
)

type KeptHead struct {
	Branch string
	At     git.Oid
	HeldBy string
	Stash  git.Oid
}

func HeadOf(fsys files.FS, r git.Facts, path string) (KeptHead, error) {
	h, err := r.Head(context.Background())
	if err != nil {
		return KeptHead{}, err
	}
	k := KeptHead{Branch: h.Branch, At: h.Oid, Stash: h.Stash}
	switch h.Open {
	case git.Rebasing:
		k.HeldBy = "rebase"
	case git.Merging:
		k.HeldBy = "merge"
	case git.CherryPicking:
		k.HeldBy = "cherry-pick"
	case git.Reverting:
		k.HeldBy = "revert"
	case git.Applying:
		k.HeldBy = "am"
	}
	if admin, ok := adminOf(fsys, path); ok {
		if _, err := lstatAdmin(fsys, admin, "BISECT_LOG"); err == nil && k.HeldBy == "" {
			k.HeldBy = "bisect"
		}
		if k.HeldBy == "bisect" && k.Branch == "" {
			if b, err := readAdmin(fsys, admin, "BISECT_START"); err == nil {
				if start := strings.TrimSpace(string(b)); !isOid(start) {
					k.Branch = strings.TrimPrefix(start, "refs/heads/")
				}
			}
		}
		if k.HeldBy == "rebase" && k.Branch == "" {
			for _, d := range []string{"rebase-merge", "rebase-apply"} {
				if b, err := readAdmin(fsys, admin, filepath.Join(d, "head-name")); err == nil {
					k.Branch = strings.TrimPrefix(strings.TrimSpace(string(b)), "refs/heads/")
					break
				}
			}
		}
	}
	return k, nil
}

func isOid(s string) bool {
	if len(s) != 40 && len(s) != 64 {
		return false
	}
	return strings.Trim(s, "0123456789abcdef") == ""
}

func (k KeptHead) Detaches() bool { return k.Branch != "" && k.At != "" && k.HeldBy == "" }

type headWriter interface {
	SetHeadDetached(ctx context.Context, at git.Oid, reason string) error
	SetHeadBranch(ctx context.Context, branch, reason string) error
}

func (t Tool) setKeptAside(ctx context.Context, r git.Facts, path, as string, head KeptHead) (string, error) {
	at := t.repo(path)
	undoHead := func() {}
	if head.Detaches() {
		now, err := at.Head(ctx)
		if err != nil {
			return "", err
		}
		if now.Branch != head.Branch || now.Oid != head.At {
			return "", fmt.Errorf("its HEAD moved while bento set it aside (now %s at %s)", orNoBranch(now.Branch), short(now.Oid))
		}
		w, ok := at.(headWriter)
		if !ok {
			return "", errors.New("its git can't take a checkout off its branch")
		}
		if err := w.SetHeadDetached(ctx, head.At, "bento: removed, kept in its trash"); err != nil {
			return "", err
		}
		undoHead = func() { _ = w.SetHeadBranch(context.WithoutCancel(ctx), head.Branch, "bento: the removal stopped") }
	}
	admin, linked := adminOf(t.Files, path)
	kept, err := keepAside(t.Files, ctx, r, path, as)
	if err != nil {
		undoHead()
		return "", err
	}
	if err := repoint(t.Files, admin, linked, kept, kept); err != nil {
		if t.Files.Rename(kept, path) == nil {
			undoHead()
		}
		return "", fmt.Errorf("bento couldn't point git's registration to %s: %w", kept, err)
	}
	if branch, err := keptBranch(ctx, t.repo(kept), kept); err != nil || branch != "" && (head.HeldBy == "" || branch != head.Branch) {
		if t.Files.Rename(kept, path) == nil {
			if repoint(t.Files, admin, linked, path, kept) == nil {
				undoHead()
			}
		}
		if err != nil {
			return "", fmt.Errorf("bento couldn't read git's list of worktrees after it set the folder aside: %w", err)
		}
		return "", fmt.Errorf("git still lists it on %s once set aside: it stays at %s", branch, path)
	}
	return kept, nil
}

func keptBranch(ctx context.Context, r git.Repo, kept string) (string, error) {
	list, err := r.List(ctx)
	if err != nil {
		return "", err
	}
	for _, w := range list {
		if filepath.Base(w.Path) == filepath.Base(kept) {
			return strings.TrimPrefix(w.Branch, "refs/heads/"), nil
		}
	}
	return "", fmt.Errorf("git doesn't list %s", kept)
}

func repoint(fsys files.FS, admin string, ok bool, path, kept string) error {
	if !ok {
		return errors.New("its .git file names no registration")
	}
	reg, name, err := registrationIn(fsys, admin, kept)
	if err != nil {
		return err
	}
	defer reg.Close()
	gitdir := filepath.Join(name, "gitdir")
	b, err := files.ReadIn(reg, gitdir, maxAdminFile)
	if err != nil {
		return err
	}
	if filepath.IsAbs(strings.TrimSpace(string(b))) {
		return files.Replace(reg, gitdir, []byte(filepath.Join(ownPath(fsys, path), ".git")+"\n"), 0o644)
	}
	realAdmin, realPath := realOf(fsys, admin), realOf(fsys, path)
	toCheckout, err := filepath.Rel(realAdmin, filepath.Join(realPath, ".git"))
	if err != nil {
		return err
	}
	toAdmin, err := filepath.Rel(realPath, realAdmin)
	if err != nil {
		return err
	}
	if err := writeDotGit(fsys, path, []byte("gitdir: "+toAdmin+"\n")); err != nil {
		return err
	}
	return files.Replace(reg, gitdir, []byte(toCheckout+"\n"), 0o644)
}

func Owns(fsys files.FS, folder string, places ...string) (string, bool, error) {
	admin, ok, err := adminRead(fsys, folder)
	if err != nil || !ok {
		return "", false, err
	}
	at, ok, err := checkoutRead(fsys, admin)
	if err != nil || !ok {
		return "", false, err
	}
	if at == filepath.Clean(folder) || at == ownPath(fsys, folder) || samePlace(fsys, at, folder) {
		return admin, true, nil
	}
	for _, p := range places {
		if p == "" || at != filepath.Clean(p) && at != ownPath(fsys, p) && !samePlace(fsys, at, p) {
			continue
		}
		other, ok, err := adminRead(fsys, p)
		if err != nil {
			return "", false, err
		}
		if ok && (other == admin || samePlace(fsys, other, admin)) {
			return "", false, nil
		}
		return admin, true, nil
	}
	return "", false, nil
}

func (t Tool) Registered(kept, path string) (bool, error) {
	_, ok, err := Owns(t.Files, kept, path)
	return ok, err
}

func pointsAt(fsys files.FS, path string) bool {
	admin, ok := adminOf(fsys, path)
	return ok && linksTo(fsys, admin, path)
}

func linksTo(fsys files.FS, admin, path string) bool {
	at, ok := checkoutOf(fsys, admin)
	if !ok {
		return false
	}
	path = filepath.Clean(path)
	return at == path || at == ownPath(fsys, path) || samePlace(fsys, at, path)
}

func realOf(fsys files.FS, p string) string {
	if r, err := fsys.EvalSymlinks(p); err == nil {
		return r
	}
	return p
}

type Restored struct {
	Branch string
	Remade bool
	At     git.Oid
	Moved  git.Oid
	In     string
}

func (t Tool) UndoCutAside(path string, head KeptHead) (Restored, error) {
	ctx := context.Background()
	if _, ok, err := Owns(t.Files, path); err != nil || !ok {
		return Restored{}, err
	}
	if admin, ok := adminOf(t.Files, path); ok {
		if b, err := readAdmin(t.Files, admin, "locked"); err == nil && strings.TrimSpace(string(b)) == keptReason {
			if err := t.repo(path).Unlock(ctx, path); err != nil {
				return Restored{}, err
			}
		}
	}
	if !head.Detaches() {
		return Restored{}, nil
	}
	h, err := t.repo(path).Head(ctx)
	if err != nil {
		return Restored{}, err
	}
	if h.Branch != "" || h.Oid != head.At {
		return Restored{Branch: h.Branch, At: h.Oid}, nil
	}
	return t.putOnBranch(ctx, path, head.Branch)
}

func (t Tool) KeptCheckoutAt(path, trash string) (bool, error) {
	admin, ok, err := Owns(t.Files, path, trash)
	if err != nil || !ok {
		return false, err
	}
	if at, _ := checkoutOf(t.Files, admin); trash != "" && (at == filepath.Clean(trash) || samePlace(t.Files, at, trash)) {
		return true, nil
	}
	b, err := readAdmin(t.Files, admin, "locked")
	return err == nil && strings.TrimSpace(string(b)) == keptReason, nil
}

func (t Tool) CutCheckoutAt(path string) (bool, error) {
	_, ok, err := Owns(t.Files, path)
	return ok, err
}

func (t Tool) putOnBranch(ctx context.Context, path, branch string) (Restored, error) {
	if branch == "" {
		return Restored{}, nil
	}
	r := t.repo(path)
	h, err := r.Head(ctx)
	if err != nil {
		return Restored{}, err
	}
	if h.Branch != "" {
		return Restored{Branch: h.Branch, At: h.Oid}, nil
	}
	out := Restored{At: h.Oid}
	list, err := r.List(ctx)
	if err != nil {
		return out, err
	}
	for _, w := range list {
		if w.Branch == branch && !samePlace(t.Files, w.Path, path) {
			out.In = w.Path
			return out, nil
		}
	}
	ref := git.Ref("refs/heads/" + branch)
	got, err := r.Resolve(ctx, ref)
	if err != nil {
		return out, err
	}
	switch tip, ok := got[ref]; {
	case !ok:
		if err := r.UpdateRef(ctx, ref, h.Oid, "", "bento: made again with its worktree"); err != nil {
			return out, err
		}
		out.Remade = true
	case tip != h.Oid:
		out.Moved = tip
		return out, nil
	}
	w, ok := r.(headWriter)
	if !ok {
		return out, errors.New("its git can't put a checkout on its branch")
	}
	if err := w.SetHeadBranch(ctx, branch, "bento: restored"); err != nil {
		return out, err
	}
	out.Branch = branch
	return out, nil
}

func samePlace(fsys files.FS, a, b string) bool {
	if sa, err := fsys.Stat(a); err == nil {
		if sb, err := fsys.Stat(b); err == nil {
			if same, known := files.SameFile(sa, sb); known {
				return same
			}
		}
	}
	if filepath.Clean(a) == filepath.Clean(b) {
		return true
	}
	ra, errA := fsys.EvalSymlinks(a)
	rb, errB := fsys.EvalSymlinks(b)
	if errA == nil && errB == nil {
		return ra == rb
	}
	return filepath.Base(a) == filepath.Base(b) && filepath.Dir(a) != a && samePlace(fsys, filepath.Dir(a), filepath.Dir(b))
}

func (t Tool) forgetKeptAt(ctx context.Context, r git.Worktrees, kept, path string) error {
	_ = r.Unlock(ctx, kept)
	_, err := r.Remove(ctx, kept, true).Wait()
	if err == nil || path == "" {
		return err
	}
	if _, lerr := t.Files.Lstat(path); !errors.Is(lerr, fs.ErrNotExist) {
		return err
	}
	_ = r.Unlock(ctx, path)
	_, perr := r.Remove(ctx, path, true).Wait()
	if perr != nil {
		return err
	}
	return nil
}

func orNoBranch(b string) string {
	if b == "" {
		return "no branch"
	}
	return b
}

func short(o git.Oid) string {
	if len(o) > 7 {
		return string(o[:7])
	}
	return string(o)
}
