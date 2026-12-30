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

type Info struct {
	Branch string
	Path   string
	Main   bool
}

type Repo struct {
	Root   string
	Branch string
	Git    bool
	Inside string
	Real   string
}

var (
	ErrMissing   = errors.New("isn't there")
	ErrNotFolder = errors.New("is a file, not a folder")
	ErrHome      = errors.New("is the home folder")
)

type Tool struct {
	Git   func(dir string) (git.Repo, error)
	Files files.FS
	Swept func(path string)
	Held  func(path string) bool
	Run   string
}

func (t Tool) repo(dir string) git.Repo {
	open := t.Git
	if open == nil {
		open = git.New(t.Files).Open
	}
	r, err := open(dir)
	if err != nil {
		return git.Broken(err)
	}
	return r
}

func (t Tool) Inspect(path string) (Repo, error) {
	info, err := t.Files.Stat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		inside, _ := RepoAbove(t.Files, filepath.Clean(path))
		return Repo{Inside: inside}, ErrMissing
	case err != nil:
		return Repo{}, err
	case !info.IsDir():
		return Repo{}, ErrNotFolder
	}
	folder := filepath.Clean(path)
	real, err := t.Files.EvalSymlinks(folder)
	if err != nil {
		real = ""
	}
	if !GitAt(t.Files, folder) {
		inside, _ := RepoAbove(t.Files, folder)
		return Repo{Root: folder, Inside: inside, Real: real}, nil
	}
	r := t.repo(folder)
	top, ok := topOf(t.Files, r, folder)
	if !ok {
		inside, _ := RepoAbove(t.Files, folder)
		return Repo{Root: folder, Inside: inside, Real: real}, nil
	}
	branch := "HEAD"
	if h, err := r.Head(context.Background()); err == nil && h.Branch != "" {
		branch = h.Branch
	}
	return Repo{Root: top, Branch: branch, Git: true, Real: real}, nil
}

func IsHome(fsys files.FS, dir, real string) bool {
	home, err := fsys.UserHomeDir()
	if err != nil || home == "" {
		return false
	}
	home = filepath.Clean(home)
	if filepath.Clean(dir) == home || real == home {
		return true
	}
	realHome, err := fsys.EvalSymlinks(home)
	return err == nil && real != "" && real == realHome
}

func RepoAbove(fsys files.FS, dir string) (string, bool) {
	home, _ := fsys.UserHomeDir()
	if home != "" {
		home = filepath.Clean(home)
	}
	for p := filepath.Dir(filepath.Clean(dir)); ; p = filepath.Dir(p) {
		if p == home {
			return "", false
		}
		_, err := fsys.Lstat(filepath.Join(p, ".git"))
		switch {
		case err == nil:
			return p, true
		case !errors.Is(err, fs.ErrNotExist):
			return "", false
		}
		if filepath.Dir(p) == p {
			return "", false
		}
	}
}

func GitAt(fsys files.FS, dir string) bool {
	_, err := fsys.Lstat(filepath.Join(dir, ".git"))
	return err == nil
}

func IsRoot(fsys files.FS, r git.Facts, dir string) bool {
	_, ok := topOf(fsys, r, dir)
	return ok
}

func topOf(fsys files.FS, r git.Facts, dir string) (string, bool) {
	p, err := r.Paths(context.Background())
	if err != nil || !samePath(fsys, p.Top, dir) {
		return "", false
	}
	return p.Top, true
}

func HasGit(fsys files.FS, r git.Facts, dir string) bool {
	return GitAt(fsys, dir) && IsRoot(fsys, r, dir)
}

func samePath(fsys files.FS, a, b string) bool {
	ra, err := fsys.EvalSymlinks(a)
	if err != nil {
		return false
	}
	rb, err := fsys.EvalSymlinks(b)
	if err != nil {
		return false
	}
	return filepath.Clean(ra) == filepath.Clean(rb)
}

func BranchExists(r git.Facts, branch string) bool {
	got, err := r.Resolve(git.Urgent(context.Background()), git.Ref("refs/heads/"+branch))
	return err == nil && got[git.Ref("refs/heads/"+branch)] != ""
}

func RemoteWithBranch(r git.Facts, branch string) string {
	refs, err := r.Refs(git.Urgent(context.Background()), "refs/remotes/")
	if err != nil {
		return ""
	}
	found := ""
	for _, ref := range refs {
		remote, rest, _ := strings.Cut(strings.TrimPrefix(string(ref.Name), "refs/remotes/"), "/")
		if rest != branch {
			continue
		}
		if found != "" {
			return ""
		}
		found = remote
	}
	return found
}

func CurrentBranch(r git.Facts) (branch string, ok bool) {
	h, err := r.Head(context.Background())
	if err != nil || h.Branch == "" {
		return "", false
	}
	return h.Branch, true
}

func NoCommits(r git.Facts) bool {
	ctx := git.Urgent(context.Background())
	h, err := r.Head(ctx)
	if err != nil || h.Oid != "" {
		return false
	}
	refs, err := r.Refs(ctx, "refs/heads/", "refs/remotes/")
	return err == nil && len(refs) == 0
}

func (t Tool) NoCommits(dir string) bool { return NoCommits(t.repo(dir)) }

func (t Tool) DefaultBranch(dir string) string {
	return defaultBranch(git.Urgent(context.Background()), t.repo(dir))
}

func DefaultBranch(r git.Facts) string { return defaultBranch(context.Background(), r) }

func DefaultBranchIn(ctx context.Context, r git.Facts) string { return defaultBranch(ctx, r) }

func defaultBranch(ctx context.Context, r git.Facts) string {
	refs, err := r.Refs(ctx, "refs/remotes/origin/HEAD")
	if err == nil {
		for _, ref := range refs {
			if ref.Name == "refs/remotes/origin/HEAD" && ref.Symref != "" {
				return strings.TrimPrefix(string(ref.Symref), "refs/remotes/origin/")
			}
		}
	}
	return "main"
}

func (t Tool) Branches(dir string) []string {
	refs, err := t.repo(dir).Refs(git.Urgent(context.Background()), "refs/heads/", "refs/remotes/")
	if err != nil {
		return nil
	}
	var local, remote []string
	isLocal := map[string]bool{}
	for _, ref := range refs {
		if name, ok := strings.CutPrefix(string(ref.Name), "refs/heads/"); ok {
			local = append(local, name)
			isLocal[name] = true
		}
	}
	for _, ref := range refs {
		name, ok := strings.CutPrefix(string(ref.Name), "refs/remotes/")
		if !ok || strings.HasSuffix(name, "/HEAD") {
			continue
		}
		if _, branch, ok := strings.Cut(name, "/"); ok && isLocal[branch] {
			continue
		}
		remote = append(remote, name)
	}
	return append(local, remote...)
}

func (t Tool) LocalBranches(dir string) []string {
	refs, err := t.repo(dir).Refs(git.Urgent(context.Background()), "refs/heads/")
	if err != nil {
		return nil
	}
	var local []string
	for _, ref := range refs {
		if name, ok := strings.CutPrefix(string(ref.Name), "refs/heads/"); ok {
			local = append(local, name)
		}
	}
	return local
}

func (t Tool) List(dir string) ([]Info, error) {
	list, err := t.repo(dir).List(git.Urgent(context.Background()))
	if err != nil {
		return nil, err
	}
	return Infos(t.Files, list), nil
}

func (t Tool) Find(dir, branch string) (Info, error) {
	list, err := t.List(dir)
	if err != nil {
		return Info{}, err
	}
	for _, w := range list {
		if w.Branch == branch {
			return w, nil
		}
	}
	return Info{}, fmt.Errorf("no worktree of branch %s in %s", branch, dir)
}

func Infos(fsys files.FS, list []git.WorktreeInfo) []Info {
	var out []Info
	for _, w := range list {
		if w.Path == "" || filepath.Base(filepath.Dir(w.Path)) == trashDir {
			continue
		}
		if w.Locked == keptReason {
			if _, err := fsys.Lstat(w.Path); err != nil {
				continue
			}
		}
		info := Info{Path: w.Path, Branch: w.Branch, Main: w.Main}
		if info.Branch == "" && w.Head != "" {
			info.Branch = "HEAD"
		}
		out = append(out, info)
	}
	return sorted(out)
}

func sorted(in []Info) []Info {
	out := make([]Info, 0, len(in))
	for _, w := range in {
		if w.Main {
			out = append(out, w)
		}
	}
	for _, w := range in {
		if !w.Main {
			out = append(out, w)
		}
	}
	return out
}

func (t Tool) Describe(branch, base string) string {
	if base == "" {
		return fmt.Sprintf("git worktree add makes a checkout of %s", branch)
	}
	return fmt.Sprintf("git worktree add makes a checkout of %s from %s", branch, base)
}

func join(args []string) string {
	parts := make([]string, len(args))
	for i, a := range args {
		if a != "" && !strings.ContainsAny(a, " '\"$`\\!*?[]{}()<>|&;#~") {
			parts[i] = a
			continue
		}
		parts[i] = "'" + strings.ReplaceAll(a, "'", `'\''`) + "'"
	}
	return strings.Join(parts, " ")
}
