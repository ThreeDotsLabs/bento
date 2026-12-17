package worktree

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/spawn"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

type RemoveOptions struct {
	Branch, Path        string
	Force, DeleteBranch bool
	NoHooks             bool
	Foreground          bool
	Keep                bool
	KeepAs              string
	Head                KeptHead
	Settings            Settings
	Own                 func() ([]string, error)
}

type BranchOutcome string

const (
	BranchKept     BranchOutcome = "kept"
	BranchDeleted  BranchOutcome = "deleted"
	BranchUnmerged BranchOutcome = "unmerged"
)

type RemoveStop string

const (
	StopDirty     RemoveStop = "dirty"
	StopUnread    RemoveStop = "unread"
	StopHook      RemoveStop = "hook"
	StopAside     RemoveStop = "aside"
	StopKeepRef   RemoveStop = "keepref"
	StopAway      RemoveStop = "away"
	StopCancelled RemoveStop = "cancelled"
	StopOther     RemoveStop = "other"
)

type RemoveResult struct {
	Err        error
	Stop       RemoveStop
	Dirty      []string
	Output     string
	Branch     BranchOutcome
	Hook       string
	ExitCode   int
	Deleted    string
	Removing   bool
	Background bool
	Kept       string
	NotRun     bool
	LockLeft   Lock
}

type RemoveWatch struct {
	Line     func(line string)
	Hook     func(name string)
	Removing func()
	Deleted  func(trash string, err error)
}

const removePipeWait = 500 * time.Millisecond

const trashDir = "bento-trash"

const trashKept = 24 * time.Hour

const (
	keptPrefix     = "removed-"
	deletingPrefix = "deleting-"
)

const keptFor = 7*24*time.Hour + time.Hour

var bentosNameRe = regexp.MustCompile(`^(removed-|moved-|deleting-).+-([0-9]{19})$`)

func bentosName(name string) (prefix string, at time.Time, ok bool) {
	m := bentosNameRe.FindStringSubmatch(name)
	if m == nil {
		return "", time.Time{}, false
	}
	n, err := strconv.ParseInt(m[2], 10, 64)
	if err != nil || n <= 0 {
		return "", time.Time{}, false
	}
	return m[1], time.Unix(0, n), true
}

func (t Tool) Remove(ctx context.Context, dir string, o RemoveOptions, w RemoveWatch) RemoveResult {
	res := RemoveResult{Branch: BranchKept}
	lines := &lineWriter{line: func(line string) {
		if w.Line != nil {
			w.Line(line)
		}
	}}
	fail := func(err error, stop RemoveStop) RemoveResult {
		lines.flush()
		res.Output = lines.all.String()
		res.Err, res.Stop = err, stop
		if code, ok := spawn.ExitCodeOf(err); ok {
			res.ExitCode = code
		}
		if ctx.Err() != nil {
			res.Stop = StopCancelled
		}
		return res
	}
	r := t.repo(dir)
	if !o.Force {
		dirty, err := Dirty(t.repo(o.Path))
		if err != nil {
			_, _ = fmt.Fprintf(lines, "%s could not be checked for uncommitted changes:\n%s\n", filepath.Base(o.Path), err)
			return fail(err, StopUnread)
		}
		if len(dirty) > 0 {
			_, _ = fmt.Fprintf(lines, "%s has uncommitted changes:\n%s\n", filepath.Base(o.Path), strings.Join(dirty, "\n"))
			res.Dirty = dirty
			return fail(errors.New("the checkout has uncommitted changes"), StopDirty)
		}
		if o.Own != nil {
			own, err := o.Own()
			if err != nil {
				_, _ = fmt.Fprintf(lines, "%s could not be checked for files git ignores:\n%s\n", filepath.Base(o.Path), err)
				return fail(err, StopUnread)
			}
			if len(own) > 0 {
				_, _ = fmt.Fprintf(lines, "%s has files git ignores of the user's own:\n%s\n", filepath.Base(o.Path), strings.Join(own, "\n"))
				res.Dirty = own
				return fail(errors.New("the checkout has files git ignores of the user's own"), StopDirty)
			}
		}
	}
	if script := o.Settings.OnRemove; script != "" && !o.NoHooks {
		if !o.Settings.RunScript {
			res.NotRun = true
		} else if st, err := t.Files.Stat(o.Path); err == nil && st.IsDir() {
			res.Hook = ScriptName(script)
			if w.Hook != nil {
				w.Hook(res.Hook)
			}
			if err := t.runHook(ctx, "on-remove", o.Settings, script, dir, o.Path, o.Branch, lines); err != nil {
				return fail(err, StopHook)
			}
		}
	}
	res.Removing = true
	if w.Removing != nil {
		w.Removing()
	}
	if err := t.removeCheckout(ctx, r, o, w, lines, &res); err != nil {
		var aside asideError
		if errors.As(err, &aside) {
			return fail(aside.err, StopAside)
		}
		return fail(err, StopOther)
	}
	def := DefaultBranch(r)
	held := res.Kept != "" && !o.Head.Detaches()
	if o.DeleteBranch && o.Branch != "" && o.Branch != "HEAD" && !held && o.Branch != def {
		res.Branch = BranchUnmerged
		if integrated(context.WithoutCancel(ctx), r, def, o.Branch) {
			res.Branch = BranchDeleted
			if err := r.DeleteBranch(context.WithoutCancel(ctx), o.Branch); err != nil {
				_, _ = lines.Write([]byte(err.Error() + "\n"))
				res.Branch = BranchKept
			}
		}
	}
	lines.flush()
	res.Output = lines.all.String()
	return res
}

func (t Tool) RemoveCommand(dir string, o RemoveOptions) string {
	args := []string{"git", "worktree", "remove"}
	if o.Force {
		args = append(args, "--force")
	}
	line := join(append(args, o.Path))
	if script := o.Settings.OnRemove; script != "" && !o.NoHooks && o.Settings.RunScript {
		line = "cd " + join([]string{o.Path}) + " && " + scriptLine(script, dir, o.Path, o.Branch) + " && cd " + join([]string{dir}) + " && " + line
	}
	if o.DeleteBranch && o.Branch != "" && o.Branch != "HEAD" {
		line += " && " + join([]string{"git", "branch", "-d", o.Branch})
	}
	return line
}

func (t Tool) removeCheckout(ctx context.Context, r git.Repo, o RemoveOptions, w RemoveWatch, lines *lineWriter, res *RemoveResult) error {
	bg := context.WithoutCancel(ctx)
	before, _ := LockOf(bg, t.Files, r, o.Path)
	putBack := func() {
		if err := putLock(bg, t.Files, r, o.Path, before); err != nil {
			res.LockLeft = before
		}
	}
	_ = r.Unlock(bg, o.Path)
	if o.Keep {
		err := r.Lock(bg, o.Path, keptReason)
		var trash string
		if err == nil && o.Head.At == "" {
			o.Head, err = HeadOf(t.Files, t.repo(o.Path), o.Path)
		}
		if err == nil {
			if trash, err = t.setKeptAside(bg, r, o.Path, o.KeepAs, o.Head); err != nil {
				_ = r.Unlock(bg, o.Path)
			}
		}
		if err != nil {
			res.Removing = false
			putBack()
			_, _ = fmt.Fprintf(lines, "%s could not be set aside to be brought back:\n%s\n", filepath.Base(o.Path), err)
			return asideError{err}
		}
		res.Kept = trash
		return nil
	}
	if !o.Foreground {
		if trash, err := moveAside(t.Files, bg, r, o.Path, deletingPrefix); err == nil {
			res.Background = true
			err := forget(ctx, r, o.Path, lines)
			if err != nil {
				putBack()
			}
			crash.Go("deleting a removed worktree's files", func() {
				err := t.discardKept(r, trash)
				if w.Deleted != nil {
					w.Deleted(trash, err)
				}
			})
			return err
		}
	}
	if err := follow(r.Remove(ctx, o.Path, o.Force), lines); err != nil {
		putBack()
		return err
	}
	return nil
}

func (t Tool) RemoveRest(ctx context.Context, dir, path string, w RemoveWatch) RemoveResult {
	res := RemoveResult{Branch: BranchKept, Removing: true}
	bg := context.WithoutCancel(ctx)
	if _, err := t.Files.Lstat(path); errors.Is(err, fs.ErrNotExist) {
		return res
	}
	r := t.repo(dir)
	if trash, err := moveAside(t.Files, bg, r, path, deletingPrefix); err == nil {
		res.Background = true
		crash.Go("deleting the rest of a removed worktree's files", func() {
			err := t.discardKept(r, trash)
			if w.Deleted != nil {
				w.Deleted(trash, err)
			}
		})
		return res
	}
	parent := filepath.Dir(path)
	before, err := t.Files.Lstat(parent)
	if err == nil {
		err = removeIn(t.Files, parent, before, filepath.Base(path))
	}
	if err != nil {
		res.Err, res.Stop, res.Output = err, StopOther, err.Error()
	}
	return res
}

func FilesLeft(fsys files.FS, path string) int {
	fi, err := fsys.Lstat(path)
	if err != nil {
		return 0
	}
	if !fi.IsDir() {
		return 1
	}
	entries, err := fsys.ReadDir(path)
	if err != nil {
		return 1
	}
	n := 0
	for _, e := range entries {
		if n >= filesLeftCap {
			break
		}
		n += FilesLeft(fsys, filepath.Join(path, e.Name()))
	}
	return n
}

const filesLeftCap = 100000

type asideError struct{ err error }

func (e asideError) Error() string { return e.err.Error() }
func (e asideError) Unwrap() error { return e.err }

func follow(op git.Op[git.Event, struct{}], lines *lineWriter) error {
	for e := range op.Events() {
		if out, ok := e.(git.Output); ok {
			_, _ = lines.Write([]byte(out.Text + "\n"))
		}
	}
	_, err := op.Wait()
	return err
}

const keptReason = "bento: removed, Undo brings it back"

func forget(ctx context.Context, r git.Worktrees, path string, lines *lineWriter) error {
	return follow(r.Remove(ctx, path, true), lines)
}

func trashOf(fsys files.FS, ctx context.Context, r git.Facts) (string, error) {
	p, err := r.Paths(ctx)
	if err != nil {
		return "", err
	}
	trash := filepath.Join(p.CommonDir, trashDir)
	if err := makeTrash(fsys, trash); err != nil {
		return "", err
	}
	return trash, nil
}

func Keepable(fsys files.FS, r git.Facts, path string) bool {
	return KeepWhy(fsys, r, path) == ""
}

func KeepWhy(fsys files.FS, r git.Facts, path string) string {
	trash, err := trashOf(fsys, context.Background(), r)
	if err != nil {
		return err.Error()
	}
	at, err := fsys.Stat(path)
	if err != nil {
		return err.Error()
	}
	to, err := fsys.Stat(trash)
	if err != nil {
		return err.Error()
	}
	a, okA := volumeOf(at)
	b, okB := volumeOf(to)
	if !okA || !okB {
		if t, ok := fsys.(TrashRenamer); ok && t.RenamesIntoTrash(path) {
			return ""
		}
		return "its place can't promise a rename into bento's trash"
	}
	if a != b {
		return NotOnItsVolume
	}
	return ""
}

const NotOnItsVolume = "it is not on its repository's volume"

type TrashRenamer interface {
	RenamesIntoTrash(path string) bool
}

func volumeOf(fi fs.FileInfo) (uint64, bool) {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok || st == nil {
		return 0, false
	}
	return uint64(st.Dev), true
}

func moveAside(fsys files.FS, ctx context.Context, r git.Facts, path, prefix string) (string, error) {
	trash, err := trashOf(fsys, ctx, r)
	if err != nil {
		return "", err
	}
	name := trashName(prefix, path, time.Now())
	if err := renameIntoTrash(fsys, path, trash, name); err != nil {
		return "", err
	}
	return filepath.Join(trash, name), nil
}

func renameIntoTrash(fsys files.FS, path, trash, name string) error {
	root, err := files.OpenFenced(fsys, trash)
	if err != nil {
		return err
	}
	defer root.Close()
	return files.RenameInto(fsys, path, root, trash, name)
}

func trashName(prefix, path string, at time.Time) string {
	return fmt.Sprintf("%s%s-%019d", prefix, filepath.Base(path), at.UnixNano())
}

func KeptOf(fsys files.FS, ctx context.Context, r git.Facts, path string, now time.Time) (string, error) {
	trash, err := trashOf(fsys, ctx, r)
	if err != nil {
		return "", err
	}
	return filepath.Join(trash, trashName(keptPrefix, path, now)), nil
}

func keepAside(fsys files.FS, ctx context.Context, r git.Facts, path, as string) (string, error) {
	trash, err := trashOf(fsys, ctx, r)
	if err != nil {
		return "", err
	}
	if as == "" {
		as = filepath.Join(trash, trashName(keptPrefix, path, time.Now()))
	}
	if filepath.Dir(as) != trash {
		return "", fmt.Errorf("%s is not in bento's trash at %s", as, trash)
	}
	if err := renameIntoTrash(fsys, path, trash, filepath.Base(as)); err != nil {
		return "", err
	}
	return as, nil
}

func (t Tool) FindKept(trash, path string, held func(string) bool) (string, bool, error) {
	entries, err := t.Files.ReadDir(trash)
	if err != nil {
		return "", false, nil
	}
	var found []string
	for _, e := range entries {
		prefix, _, ok := bentosName(e.Name())
		if !ok || prefix != keptPrefix {
			continue
		}
		name := strings.TrimPrefix(e.Name(), prefix)
		if name[:strings.LastIndexByte(name, '-')] != filepath.Base(path) {
			continue
		}
		entry := filepath.Join(trash, e.Name())
		if held != nil && held(entry) {
			continue
		}
		_, ok, err := Owns(t.Files, entry, path)
		if err != nil {
			return "", false, err
		}
		if ok {
			found = append(found, entry)
		}
	}
	if len(found) != 1 {
		return "", false, nil
	}
	return found[0], true, nil
}

const setAsidePrefix = "moved-"

const setAsideKept = 7 * 24 * time.Hour

func (t Tool) SetAside(ctx context.Context, path string, now time.Time) (string, error) {
	to, err := AsideOf(t.Files, ctx, t.repo(path), path, now)
	if err != nil {
		return "", err
	}
	if err := t.SetAsideTo(ctx, path, to); err != nil {
		return "", err
	}
	return to, nil
}

func (t Tool) SetAsideTo(ctx context.Context, path, to string) error {
	if _, err := realTrash(t.Files, filepath.Dir(to)); err != nil {
		return err
	}
	r := t.repo(path)
	head, err := HeadOf(t.Files, r, path)
	if err != nil {
		return err
	}
	unlock := lockAside(t.Files, path, to)
	if _, err := t.setKeptAside(ctx, r, path, to, head); err != nil {
		if unlock != nil {
			unlock()
		}
		return err
	}
	return nil
}

func (t Tool) KeepAsideForm(ctx context.Context, kept, place string) (old bool, err error) {
	if _, err := realTrash(t.Files, filepath.Dir(kept)); err != nil {
		return false, err
	}
	if !pointsAt(t.Files, kept) {
		old = true
		admin, linked, err := Owns(t.Files, kept, place)
		if err != nil {
			return old, err
		}
		if !linked {
			return old, ErrForgotten
		}
		if err := repoint(t.Files, admin, linked, kept, kept); err != nil {
			return old, fmt.Errorf("bento couldn't point git's registration to %s: %w", kept, err)
		}
	}
	r := t.repo(kept)
	h, err := r.Head(ctx)
	if err != nil || h.Branch == "" || h.Oid == "" {
		return old, err
	}
	w, ok := r.(headWriter)
	if !ok {
		return old, errors.New("its git can't take a checkout off its branch")
	}
	return old, w.SetHeadDetached(ctx, h.Oid, "bento: set aside by a move")
}

const setAsideReason = "bento: set aside by a move, Restore brings it back"

func lockAside(fsys files.FS, path, to string) func() {
	admin, ok := adminOf(fsys, path)
	if !ok {
		return nil
	}
	reg, name, err := registrationIn(fsys, admin, to)
	if err != nil {
		return nil
	}
	lock := filepath.Join(name, "locked")
	defer reg.Close()
	f, err := reg.OpenFile(lock, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return nil
	}
	_, err = f.Write([]byte(setAsideReason))
	if err = errors.Join(err, f.Close()); err != nil {
		_ = reg.Remove(lock)
		return nil
	}
	return func() {
		if reg, name, err := registrationIn(fsys, admin, to); err == nil {
			_ = reg.Remove(filepath.Join(name, "locked"))
			reg.Close()
		}
	}
}

func adminOf(fsys files.FS, path string) (string, bool) {
	admin, ok, _ := adminRead(fsys, path)
	return admin, ok
}

func adminRead(fsys files.FS, path string) (string, bool, error) {
	name := filepath.Join(path, ".git")
	b, err := readDotGit(fsys, path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", false, nil
		}
		if fi, lerr := lstatDotGit(fsys, path); lerr == nil && fi.IsDir() {
			return "", false, nil
		}
		return "", false, fmt.Errorf("%s: %w", name, err)
	}
	dir, ok := strings.CutPrefix(strings.TrimSpace(string(b)), "gitdir: ")
	if !ok || dir == "" {
		return "", false, nil
	}
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(path, dir)
	} else if id, _, ok := remenv.SplitRemEnvPath(path); ok {
		if _, _, named := remenv.SplitRemEnvPath(dir); !named {
			dir = remenv.RemEnvPath(id, dir)
		}
	}
	return filepath.Clean(dir), true, nil
}

func ownPath(fsys files.FS, path string) string {
	_, remote, ok := remenv.SplitRemEnvPath(path)
	if !ok {
		return path
	}
	if b, err := readDotGit(fsys, path); err == nil {
		if _, _, named := remenv.SplitRemEnvPath(strings.TrimPrefix(strings.TrimSpace(string(b)), "gitdir: ")); named {
			return path
		}
	}
	return remote
}

func AsideOf(fsys files.FS, ctx context.Context, r git.Facts, path string, now time.Time) (string, error) {
	trash, err := trashOf(fsys, ctx, r)
	if err != nil {
		return "", err
	}
	return filepath.Join(trash, trashName(setAsidePrefix, path, now)), nil
}

func sweepTrash(fsys files.FS, trash string, held func(string) bool, swept func(string), end func(entry, name string) error) {
	before, err := realTrash(fsys, trash)
	if err != nil {
		return
	}
	entries, err := fsys.ReadDir(trash)
	if err != nil {
		return
	}
	for _, e := range entries {
		prefix, at, ok := bentosName(e.Name())
		if !ok {
			continue
		}
		keep := trashKept
		switch prefix {
		case keptPrefix:
			keep = keptFor
		case setAsidePrefix:
			keep = setAsideKept
		}
		entry := filepath.Join(trash, e.Name())
		if held != nil && held(entry) {
			continue
		}
		if time.Since(at) <= keep {
			continue
		}
		_, lerr := fsys.Lstat(entry)
		gone := errors.Is(lerr, fs.ErrNotExist)
		switch {
		case gone:
		case (prefix == keptPrefix || prefix == setAsidePrefix) && end != nil:
			name := strings.TrimPrefix(e.Name(), prefix)
			if i := strings.LastIndexByte(name, '-'); i > 0 {
				name = name[:i]
			}
			if end(entry, name) != nil {
				continue
			}
		case removeIn(fsys, trash, before, e.Name()) != nil:
			continue
		}
		if swept != nil {
			swept(entry)
		}
	}
}

func Integrated(r git.Repo, branch string) bool {
	return integrated(context.Background(), r, DefaultBranch(r), branch)
}

func integrated(ctx context.Context, r git.Repo, def, branch string) bool {
	if branch == def {
		return false
	}
	got, err := r.Resolve(ctx, git.Ref("refs/heads/"+branch), git.Ref("refs/heads/"+def), git.Ref("refs/remotes/origin/"+def))
	if err != nil {
		return false
	}
	head := got[git.Ref("refs/heads/"+branch)]
	target := integrationTarget(ctx, r, def, got)
	if head == "" || target == "" {
		return false
	}
	if yes, err := r.IsAncestor(ctx, head, target); err == nil && yes {
		return true
	}
	if mb, err := r.MergeBase(ctx, target, head); err == nil && mb != "" {
		if own, err := r.Files(ctx, git.Commit(mb), git.Commit(head), git.DiffOptions{}); err == nil && len(own) == 0 {
			return true
		}
	}
	if same, err := r.Files(ctx, git.Commit(target), git.Commit(head), git.DiffOptions{}); err == nil && len(same) == 0 {
		return true
	}
	if s, ok := r.(git.Real); ok && !gitlinksMovedOnBothSides(ctx, r, target, head) {
		tree, conflicts, err := s.MergeTree(ctx, target, head)
		if err == nil && len(conflicts) == 0 && tree != "" {
			trees, err := r.Resolve(ctx, git.Ref(string(target)+"^{tree}"))
			if err == nil && trees[git.Ref(string(target)+"^{tree}")] == tree {
				return true
			}
		}
	}
	return false
}

func gitlinksMovedOnBothSides(ctx context.Context, r git.Repo, a, b git.Oid) bool {
	mb, err := r.MergeBase(ctx, a, b)
	if err != nil || mb == "" {
		return true
	}
	links := func(to git.Oid) (map[string]bool, error) {
		changes, err := r.Files(ctx, git.Commit(mb), git.Commit(to), git.DiffOptions{})
		if err != nil {
			return nil, err
		}
		out := map[string]bool{}
		for _, c := range changes {
			if c.OldMode == gitlinkMode || c.NewMode == gitlinkMode {
				out[c.Path] = true
			}
		}
		return out, nil
	}
	onA, err := links(a)
	if err != nil {
		return true
	}
	onB, err := links(b)
	if err != nil {
		return true
	}
	for p := range onA {
		if onB[p] {
			return true
		}
	}
	return false
}

const gitlinkMode git.Mode = 0o160000

func integrationTarget(ctx context.Context, r git.Facts, def string, got map[git.Ref]git.Oid) git.Oid {
	local, remote := got[git.Ref("refs/heads/"+def)], got[git.Ref("refs/remotes/origin/"+def)]
	switch {
	case remote == "":
		return local
	case local == "":
		return remote
	}
	if yes, err := r.IsAncestor(ctx, local, remote); err == nil && yes {
		return remote
	}
	return local
}

var ansi = regexp.MustCompile(`\x1b\[[0-9;?]*[a-zA-Z]`)

func DeleteBranch(r git.Repo, branch string) error {
	_, err := DeleteBranchKept(r, branch)
	return err
}

func DeleteBranchKept(r git.Repo, branch string) (git.Ref, error) {
	if branch == DefaultBranch(r) {
		return "", fmt.Errorf("%s is the repository's default branch", branch)
	}
	ctx := context.Background()
	head := git.Ref("refs/heads/" + branch)
	tips, err := r.Resolve(ctx, head)
	if err != nil {
		return "", fmt.Errorf("reading %s before deleting it: %w", branch, err)
	}
	var kept git.Ref
	if tip, ok := tips[head]; ok {
		kept = DeletedRef(branch, time.Now())
		if err := r.UpdateRef(ctx, kept, tip, "", "bento: Delete Branch "+branch); err != nil {
			return "", fmt.Errorf("keeping %s's tip before deleting it: %w", branch, err)
		}
	}
	return kept, r.DeleteBranch(ctx, branch)
}

func OnlyOnBranch(r git.Repo, branch string) int {
	ctx := context.Background()
	def := DefaultBranch(r)
	if branch == "" || branch == "HEAD" || branch == def {
		return 0
	}
	got, err := r.Resolve(ctx, git.Ref("refs/heads/"+branch), git.Ref("refs/heads/"+def), git.Ref("refs/remotes/origin/"+def))
	if err != nil {
		return 0
	}
	head := got[git.Ref("refs/heads/"+branch)]
	target := integrationTarget(ctx, r, def, got)
	if head == "" || target == "" {
		return 0
	}
	c, err := r.Compare(ctx, head, target)
	if err != nil {
		return 0
	}
	return c.OnlyA
}

func RemovedRef(name string, at time.Time) git.Ref {
	return git.Ref("refs/bento/removed/" + refSafe(name) + "/" + at.UTC().Format("2006-01-02T15-04-05.000000000Z"))
}

func StartFromRef(name string, at time.Time) git.Ref {
	return git.Ref("refs/bento/kept/" + refSafe(name) + "/" + at.UTC().Format("2006-01-02T15-04-05.000000000Z"))
}

func refSafe(name string) string {
	safe := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '.' {
			return r
		}
		return '-'
	}, name)
	safe = strings.Trim(safe, ".-")
	if safe == "" {
		safe = "worktree"
	}
	return safe
}

func KeepLoose(r, at git.Repo, ref git.Ref) error {
	ctx := context.Background()
	h, err := at.Head(ctx)
	if err != nil {
		return err
	}
	if h.Branch != "" || h.Oid == "" {
		return nil
	}
	return r.UpdateRef(ctx, ref, h.Oid, "", "bento: removal keeps its commits")
}

func KeepUnheld(r, at git.Repo, ref git.Ref) (kept bool, err error) {
	ctx := context.Background()
	h, err := at.Head(ctx)
	if err != nil {
		return false, err
	}
	if h.Branch != "" || h.Oid == "" {
		return false, nil
	}
	held, err := heldByRef(ctx, r, h.Oid)
	if err != nil || held {
		return false, err
	}
	if err := r.UpdateRef(ctx, ref, h.Oid, "", "bento: removal keeps its commits"); err != nil {
		return false, err
	}
	return true, nil
}

func DeletedRef(branch string, at time.Time) git.Ref {
	return git.Ref("refs/bento/deleted/" + branch + "/" + at.UTC().Format("2006-01-02T15-04-05.000000000Z"))
}

func Dirty(r git.Changes) ([]string, error) {
	files, _, err := Look(r)
	return files, err
}

func Look(r git.Changes) (files, subs []string, err error) {
	ctx := context.Background()
	st, err := r.Status(ctx, git.StatusOptions{Untracked: true})
	if err != nil {
		return nil, nil, err
	}
	listed := map[string]bool{}
	for _, f := range st.Files {
		files = append(files, porcelain(f))
		listed[f.Path] = true
	}
	hidden, err := hiddenEdits(ctx, r, listed)
	if err != nil {
		return nil, nil, err
	}
	files = append(files, hidden...)
	if s, ok := r.(submoduler); ok {
		found, err := s.Submodules(ctx)
		if err != nil {
			return nil, nil, err
		}
		subs = found
	}
	return files, subs, nil
}

type submoduler interface {
	Submodules(ctx context.Context) ([]string, error)
}

func countOf(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

func hiddenEdits(ctx context.Context, r git.Changes, listed map[string]bool) ([]string, error) {
	flagged, err := r.HiddenFromStatus(ctx)
	if err != nil || len(flagged) == 0 {
		return nil, err
	}
	index, err := r.Blobs(ctx, git.Index, flagged...)
	if err != nil {
		return nil, err
	}
	disk, err := r.Blobs(ctx, git.Worktree, flagged...)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, p := range flagged {
		on, in := disk[p], index[p]
		if listed[p] || on == (git.Blob{}) || on.Oid == in.Oid && on.Mode == in.Mode {
			continue
		}
		out = append(out, " M "+p+" (hidden from git status)")
	}
	return out, nil
}

func porcelain(f git.FileChange) string {
	if f.Kind == git.Untracked {
		return "?? " + f.Path
	}
	code := map[git.ChangeKind]byte{git.Modified: 'M', git.Added: 'A', git.Deleted: 'D', git.Renamed: 'R', git.Unmerged: 'U', git.TypeChanged: 'T'}[f.Kind]
	x, y := byte(' '), byte(' ')
	if f.Staged {
		x = code
	}
	if f.Unstaged {
		y = code
		if f.Kind == git.Renamed || f.Kind == git.Added && f.Staged {
			y = 'M'
		}
	}
	if f.OldPath != "" {
		return string([]byte{x, y}) + " " + f.OldPath + " -> " + f.Path
	}
	return string([]byte{x, y}) + " " + f.Path
}

type lineWriter struct {
	mu   sync.Mutex
	buf  []byte
	all  strings.Builder
	line func(string)
}

func (l *lineWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.buf = append(l.buf, p...)
	for {
		i := bytes.IndexAny(l.buf, "\r\n")
		if i < 0 {
			return len(p), nil
		}
		l.emit(string(l.buf[:i]))
		l.buf = l.buf[i+1:]
	}
}

func (l *lineWriter) flush() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.emit(string(l.buf))
	l.buf = nil
}

func (l *lineWriter) emit(line string) {
	line = strings.TrimRight(ansi.ReplaceAllString(line, ""), " \t")
	if strings.TrimSpace(line) == "" {
		return
	}
	l.all.WriteString(line)
	l.all.WriteByte('\n')
	l.line(line)
}
