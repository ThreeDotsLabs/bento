package gitdiff

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/git"
)

type StackFinish struct {
	Began, Base          string
	Finished, NotReached []string
	Pushed, Changed      []string
}

func (f StackFinish) Title() string {
	if len(f.Finished) > 0 {
		return "Rebase Stack was cut: bento finished it where its files had landed"
	}
	return "Rebase Stack was cut"
}

type StackLockAlive func(pid int) (alive, known bool)

const StackLockName = "stack.lock"

const stackLockStale = 10 * time.Minute

var errStackRunning = errors.New("Rebase Stack runs here now")

func FinishStackRecords(ctx context.Context, fsys files.FS, r git.Real, at func(dir string) git.Real, alive StackLockAlive) (ends []StackFinish, running bool, err error) {
	p, err := r.Paths(ctx)
	if err != nil {
		return nil, false, err
	}
	recs, err := git.ReadStackRecords(fsys, p.CommonDir, "")
	if errors.Is(err, fs.ErrNotExist) || err == nil && len(recs) == 0 {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	release, err := takeStackLock(fsys, filepath.Join(p.CommonDir, StackRecordsDir, StackLockName), alive)
	if errors.Is(err, errStackRunning) {
		return nil, true, nil
	}
	if err != nil {
		return nil, false, err
	}
	defer release()
	recs, err = git.ReadStackRecords(fsys, p.CommonDir, "")
	if err != nil {
		return nil, false, err
	}
	wts, err := r.List(ctx)
	if err != nil {
		return nil, false, err
	}
	for _, rec := range recs {
		end, done, err := finishRecord(ctx, fsys, r, at, wts, rec)
		if err != nil {
			return ends, false, err
		}
		if done {
			ends = append(ends, end)
		}
	}
	return ends, false, nil
}

func finishRecord(ctx context.Context, fsys files.FS, r git.Real, at func(string) git.Real, wts []git.WorktreeInfo, rec git.StackRecord) (StackFinish, bool, error) {
	end := StackFinish{Began: rec.Began, Base: rec.Base}
	var kept []git.StackEntry
	for _, e := range rec.Entries {
		ref := git.Ref("refs/heads/" + e.Branch)
		tips, err := r.Resolve(ctx, ref)
		if err != nil {
			return end, false, err
		}
		now := tips[ref]
		if now == e.New {
			end.Finished = append(end.Finished, e.Branch)
			continue
		}
		if !rec.IsMarked(e.Branch) {
			end.NotReached = append(end.NotReached, e.Branch)
			continue
		}
		dir := worktreeOf(fsys, wts, e)
		if dir == "" {
			end.Changed = append(end.Changed, e.Branch)
			continue
		}
		w := at(dir)
		if _, err := w.Read(ctx, 1, e.New); err != nil {
			if stagedAny(ctx, w) {
				kept = append(kept, e)
			} else {
				end.Changed = append(end.Changed, e.Branch)
			}
			continue
		}
		h, err := w.Head(ctx)
		if err != nil {
			return end, false, err
		}
		side, err := w.IndexSide(ctx, e.Old, e.New)
		if err != nil {
			return end, false, err
		}
		if h.Branch == e.Branch && now == e.Old && h.Oid == e.Old && h.Open == git.NoOperation && !bisecting(ctx, fsys, w) && side == git.SideNew {
			err := r.UpdateRef(ctx, ref, e.New, e.Old, "Rebase Stack: finished after a cut")
			if err == nil {
				end.Finished = append(end.Finished, e.Branch)
				continue
			}
			if !errors.Is(err, git.ErrMoved) {
				return end, false, err
			}
		}
		written, err := w.WrittenOnDisk(ctx, e.Old, e.New)
		if err != nil {
			return end, false, err
		}
		if side != git.SideOld && holdsStaged(ctx, w, e) || side == git.SideOld && (written || halfWritten(ctx, w, e)) {
			kept = append(kept, e)
			continue
		}
		if h.Branch == e.Branch && now == e.Old && h.Oid == e.Old && side == git.SideOld {
			end.NotReached = append(end.NotReached, e.Branch)
			continue
		}
		end.Changed = append(end.Changed, e.Branch)
	}
	end.Pushed = pushedNow(ctx, r, end.Finished)
	held, err := r.Refs(ctx, git.StackHeldPrefix+filepath.Base(rec.Path)+"/")
	if err != nil {
		return end, false, err
	}
	for _, h := range held {
		if slices.ContainsFunc(kept, func(e git.StackEntry) bool { return rec.HeldRef(e.Branch) == h.Name }) {
			continue
		}
		if err := r.UpdateRef(ctx, h.Name, "", h.Oid, ""); err != nil && !errors.Is(err, git.ErrMoved) {
			return end, false, err
		}
	}
	if len(kept) > 0 {
		rest := rec
		rest.Entries, rest.Marked = kept, nil
		for _, e := range kept {
			rest.Marked = append(rest.Marked, e.Branch)
		}
		return end, len(end.Finished) > 0, inRecords(fsys, rec.Path, func(root files.Root, name string) error {
			return files.Replace(root, name, []byte(rest.Text()), 0o644)
		})
	}
	if err := inRecords(fsys, rec.Path, func(root files.Root, name string) error { return root.Remove(name) }); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return end, false, err
	}
	return end, true, nil
}

func worktreeOf(fsys files.FS, wts []git.WorktreeInfo, e git.StackEntry) string {
	if i := slices.IndexFunc(wts, func(w git.WorktreeInfo) bool { return w.Branch == e.Branch }); i >= 0 {
		return wts[i].Path
	}
	if i := slices.IndexFunc(wts, func(w git.WorktreeInfo) bool { return git.SamePlace(fsys, w.Path, e.Worktree) }); i >= 0 {
		return wts[i].Path
	}
	return ""
}

func holdsStaged(ctx context.Context, w git.Real, e git.StackEntry) bool {
	names, err := w.Names(ctx, e.Old, e.New, "")
	if err != nil {
		return false
	}
	st, err := w.Status(ctx, git.StatusOptions{})
	if err != nil {
		return false
	}
	return slices.ContainsFunc(st.Files, func(f git.FileChange) bool { return f.Staged && slices.Contains(names, f.Path) })
}

func stagedAny(ctx context.Context, w git.Real) bool {
	st, err := w.Status(ctx, git.StatusOptions{})
	return err == nil && slices.ContainsFunc(st.Files, func(f git.FileChange) bool { return f.Staged })
}

func halfWritten(ctx context.Context, w git.Real, e git.StackEntry) bool {
	names, err := w.Names(ctx, e.Old, e.New, "")
	if err != nil || len(names) == 0 {
		return false
	}
	st, err := w.Status(ctx, git.StatusOptions{Untracked: true})
	if err != nil {
		return false
	}
	for _, f := range st.Files {
		if (f.Unstaged || f.Kind == git.Untracked) && slices.Contains(names, f.Path) {
			return true
		}
	}
	return false
}

func bisecting(ctx context.Context, fsys files.FS, w git.Real) bool {
	p, err := w.Paths(ctx)
	if err != nil {
		return false
	}
	_, err = fsys.Stat(filepath.Join(p.GitDir, "BISECT_LOG"))
	return err == nil
}

func takeStackLock(fsys files.FS, path string, alive StackLockAlive) (func(), error) {
	root, err := gitRoot(fsys, filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	name := filepath.Base(path)
	mine := strconv.Itoa(os.Getpid())
	if start, ok := stackStartOf(os.Getpid()); ok {
		mine += " " + strconv.FormatInt(start, 10)
	}
	mine += " " + time.Now().Format("15:04") + "\n"
	take := func() error {
		if l, ok := root.(files.Linker); ok {
			prep := name + "." + strconv.Itoa(os.Getpid()) + ".new"
			_ = root.Remove(prep)
			f, err := root.OpenFile(prep, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
			if err != nil {
				return err
			}
			_, err = f.WriteString(mine)
			if err = errors.Join(err, f.Close()); err != nil {
				_ = root.Remove(prep)
				return err
			}
			defer func() { _ = root.Remove(prep) }()
			return l.Link(prep, name)
		}
		f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err != nil {
			return err
		}
		_, err = f.WriteString(mine)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		return err
	}
	read := func() (string, error) {
		b, err := files.ReadIn(root, name, maxRecord)
		return string(b), err
	}
	release := func() {
		if b, err := read(); err == nil && b == mine {
			_ = root.Remove(name)
		}
		root.Close()
	}
	err = take()
	if err == nil {
		return release, nil
	}
	if !errors.Is(err, fs.ErrExist) {
		root.Close()
		return nil, err
	}
	held, err := read()
	if err != nil || stackLockLives(fsys, path, held, alive) {
		root.Close()
		return nil, errStackRunning
	}
	if again, err := read(); err != nil || again != held {
		root.Close()
		return nil, errStackRunning
	}
	if err := root.Remove(name); err != nil {
		root.Close()
		return nil, errStackRunning
	}
	if err := take(); err != nil {
		root.Close()
		return nil, errStackRunning
	}
	return release, nil
}

func inRecords(fsys files.FS, path string, do func(root files.Root, name string) error) error {
	root, err := gitRoot(fsys, filepath.Dir(path))
	if err != nil {
		return err
	}
	defer root.Close()
	return do(root, filepath.Base(path))
}

func StackRunsHere(ctx context.Context, fsys files.FS, r git.Facts, alive StackLockAlive) bool {
	p, err := r.Paths(ctx)
	if err != nil {
		return false
	}
	path := filepath.Join(p.CommonDir, StackRecordsDir, StackLockName)
	held, err := files.ReadPlainFile(fsys, path, 1<<20)
	return err == nil && stackLockLives(fsys, path, string(held), alive)
}

func stackLockLives(fsys files.FS, path, held string, alive StackLockAlive) bool {
	f := strings.Fields(held)
	if len(f) == 0 {
		return false
	}
	if pid, err := strconv.Atoi(f[0]); err == nil && alive != nil {
		if lives, known := alive(pid); known {
			if !lives {
				return false
			}
			if len(f) > 1 {
				if want, err := strconv.ParseInt(f[1], 10, 64); err == nil {
					if now, ok := stackStartOf(pid); ok {
						return now-want >= -2 && now-want <= 2
					}
				}
			}
		}
	}
	st, err := fsys.Stat(path)
	return err != nil || time.Since(st.ModTime()) < stackLockStale
}

func stackStartOf(pid int) (int64, bool) {
	fn, err := scriptFunction(rebaseStackScript, "startOf")
	if err != nil {
		return 0, false
	}
	out, err := exec.Command("sh", "-c", fn+`startOf "$1"`, "sh", strconv.Itoa(pid)).Output()
	if err != nil {
		return 0, false
	}
	n, err := strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64)
	return n, err == nil
}

func (f StackFinish) Words() string {
	s := "It began " + f.Began + "."
	base := f.Base
	if base == "" {
		base = "its base"
	}
	var notPushed []string
	for _, b := range f.Finished {
		if !slices.Contains(f.Pushed, b) {
			notPushed = append(notPushed, b)
		}
	}
	rebased := func(bs []string, how string) {
		if len(bs) > 0 {
			s += " " + strings.Join(bs, ", ") + are(bs) + " rebased on " + base + " here, " + how + "."
		}
	}
	rebased(f.Pushed, "pushed")
	rebased(notPushed, "not pushed")
	if len(f.NotReached) > 0 {
		verb, it := " wasn't", "it"
		if len(f.NotReached) > 1 {
			verb, it = " weren't", "them"
		}
		s += " " + strings.Join(f.NotReached, ", ") + verb + " reached: Rebase Stack rebases " + it + "."
	}
	if len(f.Changed) > 0 {
		it := "it"
		if len(f.Changed) > 1 {
			it = "them"
		}
		s += " " + strings.Join(f.Changed, ", ") + " changed since the cut: Rebase Stack rebases " + it + "."
	}
	return s
}

func are(bs []string) string {
	if len(bs) > 1 {
		return " are"
	}
	return " is"
}

func pushedNow(ctx context.Context, r git.Facts, branches []string) []string {
	var refs []git.Ref
	for _, b := range branches {
		refs = append(refs, git.Ref("refs/heads/"+b), git.Ref("refs/remotes/origin/"+b))
	}
	tips, err := r.Resolve(ctx, refs...)
	if err != nil {
		return nil
	}
	var out []string
	for _, b := range branches {
		if at, ok := tips[git.Ref("refs/remotes/origin/"+b)]; ok && at == tips[git.Ref("refs/heads/"+b)] {
			out = append(out, b)
		}
	}
	return out
}

func StackRebasedWords(base string, pushed, gone []string) string {
	s := "Stack rebased:"
	if len(pushed) > 0 {
		s += " " + strings.Join(pushed, ", ") + " on " + base + ", pushed."
	}
	switch len(gone) {
	case 0:
	case 1:
		s += " " + gone[0] + " is gone on origin: not pushed."
	default:
		s += " " + strings.Join(gone, ", ") + " are gone on origin: not pushed."
	}
	return s
}

func StackGoneOnOrigin(ctx context.Context, r git.Facts, branches []string) (pushed, gone []string) {
	refs := make([]git.Ref, len(branches))
	for i, b := range branches {
		refs[i] = git.Ref("refs/remotes/origin/" + b)
	}
	tips, err := r.Resolve(ctx, refs...)
	if err != nil {
		return branches, nil
	}
	for i, b := range branches {
		if _, ok := tips[refs[i]]; ok {
			pushed = append(pushed, b)
		} else {
			gone = append(gone, b)
		}
	}
	return pushed, gone
}

const StackRunsWords = "Rebase Stack runs here now"

func StackNoteNow(ctx context.Context, fsys files.FS, r git.Facts, h git.Head, alive StackLockAlive) string {
	if h.StackNote == "" && !namedByARecord(ctx, fsys, r, h.Branch) {
		return ""
	}
	if StackRunsHere(ctx, fsys, r, alive) {
		return StackRunsWords
	}
	return h.StackNote
}

func namedByARecord(ctx context.Context, fsys files.FS, r git.Facts, branch string) bool {
	if branch == "" {
		return false
	}
	p, err := r.Paths(ctx)
	if err != nil {
		return false
	}
	recs, err := git.ReadStackRecords(fsys, p.CommonDir, "")
	if err != nil {
		return false
	}
	return slices.ContainsFunc(recs, func(rec git.StackRecord) bool { _, ok := rec.Entry(branch); return ok })
}

func scriptFunction(script, name string) (string, error) {
	i := strings.Index(script, name+"() {")
	if i < 0 {
		return "", fmt.Errorf("the Rebase Stack script has no function %s", name)
	}
	j := strings.Index(script[i:], "\n}\n")
	if j < 0 {
		return "", fmt.Errorf("the Rebase Stack script's function %s has no end", name)
	}
	return script[i : i+j+3], nil
}
