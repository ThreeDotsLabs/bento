package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"syscall"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

func (a *App) pasteFiles(ev core.PasteFilesRequested) {
	_, wt, ok := a.worktreeOf(ev.WorktreeID)
	pb := a.Sandbox.Pasteboard
	if !ok || (pb == nil && ev.Sources == nil) {
		return
	}
	if ev.Sources == nil && a.State.Cut != nil {
		if srcs, ok := a.cutSources(); ok && ev.Mode != core.PasteDuplicate {
			ev.Sources, ev.Move = srcs, true
		}
		a.apply(a.now(), core.EndCut{})
	}
	job := pasteJob{
		dir:   filepath.Join(expandHome(a.Files, wt.Path), filepath.FromSlash(ev.Dir)),
		mode:  ev.Mode,
		move:  ev.Move,
		tr:    a.trasher(),
		roots: a.worktreeRoots(),
		wait:  func(id core.ID, p string) { a.waitForSaves(id, p, renameSaveWait) },
	}
	job.copied, job.stop = new(atomic.Int64), new(atomic.Bool)
	id := a.startPasteJob(job.stop)
	a.background(func() {
		srcs := slices.Clone(ev.Sources)
		if srcs == nil {
			srcs = pb.Files()
		}
		for i, src := range srcs {
			srcs[i] = expandHome(a.Files, src)
		}
		job.srcs = srcs
		var taken []string
		var res pasteResult
		if ev.Mode == core.PasteAsk {
			taken = takenNames(a.Files, job.dir, srcs)
		}
		if len(taken) == 0 {
			done := make(chan struct{})
			total := 0
			if !job.move {
				total = countFiles(a.Files, srcs)
				crash.Go("app: counting pasted files", func() { a.pasteProgress(id, wt.ID, total, job.copied, done) })
			}
			res = pasteInto(a.Files, job)
			res.total = total
			close(done)
		}
		var gitErr error
		if ev.Move || job.move {
			gitErr = a.moveInGit(wt, res.done)
		}
		a.post(func() {
			now := a.now()
			a.endPasteJob(id)
			switch {
			case len(srcs) == 0:
				a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Nothing to paste", Body: "Copy files in Finder first."}})
			case len(taken) > 0:
				a.apply(now, core.AddNotice{Notice: pasteQuestion(ev, srcs, taken, a.trashOf(ev.WorktreeID))})
				return
			default:
				a.apply(now, core.FilesPasted{WorktreeID: wt.ID, Dir: ev.Dir, Op: pasteOp(ev), Files: res.done, Gone: res.gone, Failed: res.failed(),
					Stopped: res.stopped, Copied: int(job.copied.Load()), Total: res.total})
			}
			if gitErr != nil {
				n := core.Notice{}
				gitFailed(&n, "Moved, but git was not told", "", gitErr)
				a.apply(now, core.AddNotice{Notice: n})
			}
			a.refreshAfterPaste(wt.ID, res.done)
		})
	})
}

func pasteOp(ev core.PasteFilesRequested) core.PasteOp {
	switch {
	case ev.Mode == core.PasteDuplicate:
		return core.PasteOpDuplicate
	case ev.Move:
		return core.PasteOpMove
	}
	return core.PasteOpCopy
}

func (a *App) refreshAfterPaste(to core.ID, done []core.PastedFile) {
	ids := []core.ID{to}
	for _, f := range done {
		if f.FromWorktree != "" && !slices.Contains(ids, f.FromWorktree) {
			ids = append(ids, f.FromWorktree)
		}
	}
	for _, id := range ids {
		a.refreshFileList(id)
		a.refreshChanges(id)
	}
}

func (a *App) moveInGit(wt core.Worktree, done []core.PastedFile) error {
	var g git.Staging
	for _, f := range done {
		if f.FromWorktree != wt.ID || f.From == f.To {
			continue
		}
		if g == nil {
			g = a.gitAt(expandHome(a.Files, wt.Path))
		}
		if err := gitdiff.MoveTracked(context.Background(), g, f.From, f.To); err != nil {
			return err
		}
	}
	return nil
}

type wtRoot struct {
	id   core.ID
	path string
}

func (a *App) worktreeRoots() []wtRoot {
	var out []wtRoot
	for _, sp := range a.State.Spaces {
		for _, w := range sp.Worktrees {
			if w.Path != "" {
				out = append(out, wtRoot{id: w.ID, path: filepath.Clean(expandHome(a.Files, w.Path))})
			}
		}
	}
	return out
}

func relTo(roots []wtRoot, p string) (core.ID, string) {
	var id core.ID
	var rel string
	best := -1
	for _, r := range roots {
		if strings.HasPrefix(p, r.path+string(filepath.Separator)) && len(r.path) > best {
			id, rel, best = r.id, filepath.ToSlash(strings.TrimPrefix(p, r.path+string(filepath.Separator))), len(r.path)
		}
	}
	return id, rel
}

type pasteJob struct {
	dir    string
	srcs   []string
	mode   core.PasteMode
	move   bool
	tr     Trasher
	roots  []wtRoot
	wait   func(core.ID, string)
	copied *atomic.Int64
	stop   *atomic.Bool
}

type pasteResult struct {
	done    []core.PastedFile
	gone    []string
	err     error
	stopped bool
	total   int
}

var errStopped = errors.New("stopped")

func (r pasteResult) failed() string {
	if r.err == nil {
		return ""
	}
	return r.err.Error()
}

func pasteInto(fsys files.FS, job pasteJob) pasteResult {
	var res pasteResult
	toID, _ := relTo(job.roots, job.dir+string(filepath.Separator)+"x")
	for _, src := range job.srcs {
		src = filepath.Clean(src)
		name := filepath.Base(src)
		if !sameMachine(src, job.dir) {
			res.err = fmt.Errorf("%s: %w", name, errOtherMachine)
			return res
		}
		if _, err := fsys.Lstat(src); errors.Is(err, fs.ErrNotExist) {
			res.gone = append(res.gone, name)
			continue
		}
		if job.dir == src || strings.HasPrefix(job.dir, src+string(filepath.Separator)) {
			res.err = fmt.Errorf("%s can't go into itself", name)
			return res
		}
		if job.move && filepath.Dir(src) == job.dir {
			continue
		}
		to := filepath.Join(job.dir, name)
		if job.mode == core.PasteDuplicate {
			to = filepath.Join(job.dir, copyName(fsys, job.dir, name))
		} else if _, err := fsys.Lstat(to); err == nil {
			switch {
			case job.mode == core.PasteKeepBoth || to == src:
				to = filepath.Join(job.dir, freeName(fsys, job.dir, name))
			case job.mode == core.PasteReplace && strings.HasPrefix(src, to+string(filepath.Separator)):
				res.err = fmt.Errorf("%s can't replace the folder it is in", name)
				return res
			case job.mode == core.PasteReplace:
				if _, err := job.tr.Trash(to); err != nil {
					res.err = fmt.Errorf("%s: %w", name, err)
					return res
				}
			default:
				res.err = fmt.Errorf("%s already exists", name)
				return res
			}
		} else if !errors.Is(err, fs.ErrNotExist) {
			res.err = err
			return res
		}
		fromID, fromRel := relTo(job.roots, src)
		var err error
		if job.move {
			if fromID != "" && job.wait != nil {
				job.wait(fromID, fromRel)
			}
			err = movePasted(fsys, src, to, job.tr)
		} else {
			err = copyCounted(fsys, src, to, job.copied, job.stop)
		}
		if errors.Is(err, errStopped) {
			res.stopped = true
			err = nil
		}
		if err != nil {
			res.err = fmt.Errorf("%s: %w", name, err)
			return res
		}
		from := src
		if fromID != "" {
			from = fromRel
		}
		_, toRel := relTo(job.roots, to)
		if toID == "" {
			toRel = filepath.ToSlash(to)
		}
		res.done = append(res.done, core.PastedFile{FromWorktree: fromID, From: from, To: toRel})
		if res.stopped {
			return res
		}
	}
	return res
}

func copyInto(fsys files.FS, dir string, srcs []string, mode core.PasteMode, tr Trasher) error {
	return pasteInto(fsys, pasteJob{dir: dir, srcs: srcs, mode: mode, tr: tr}).err
}

func movePasted(fsys files.FS, src, dst string, tr Trasher) error {
	err := fsys.Rename(src, dst)
	if err == nil || !errors.Is(err, syscall.EXDEV) {
		return err
	}
	if err := copyPasted(fsys, src, dst); err != nil {
		return err
	}
	_, err = tr.Trash(src)
	return err
}

func copyName(fsys files.FS, dir, name string) string {
	stem, ext := splitExt(fsys, dir, name)
	for n := 1; ; n++ {
		candidate := stem + " copy" + ext
		if n > 1 {
			candidate = fmt.Sprintf("%s copy %d%s", stem, n, ext)
		}
		if _, err := fsys.Lstat(filepath.Join(dir, candidate)); errors.Is(err, fs.ErrNotExist) {
			return candidate
		}
	}
}

func splitExt(fsys files.FS, dir, name string) (string, string) {
	if i := strings.LastIndexByte(name, '.'); i > 0 {
		if st, err := fsys.Lstat(filepath.Join(dir, name)); err != nil || !st.IsDir() {
			return name[:i], name[i:]
		}
	}
	return name, ""
}

func pasteQuestion(ev core.PasteFilesRequested, srcs, taken []string, trash string) core.Notice {
	where := ev.Dir
	if where == "" {
		where = "the worktree's root"
	}
	title := taken[0] + " already exists"
	if len(taken) > 1 {
		title = fmt.Sprintf("%d items already exist", len(taken))
	}
	again := func(m core.PasteMode) core.PasteFiles {
		return core.PasteFiles{WorktreeID: ev.WorktreeID, Dir: ev.Dir, Sources: srcs, Mode: m, Move: ev.Move}
	}
	return core.Notice{
		Title:      title,
		Body:       "in " + where + ". Keep Both names the pasted copy anew; Replace moves what is there to " + trash + ".",
		WorktreeID: ev.WorktreeID,
		Actions: []core.NoticeAction{
			{Label: "Keep Both", Cmd: again(core.PasteKeepBoth)},
			{Label: "Replace", Cmd: again(core.PasteReplace), Danger: true},
		},
	}
}

func takenNames(fsys files.FS, dir string, srcs []string) []string {
	var out []string
	for _, src := range srcs {
		name := filepath.Base(src)
		to := filepath.Join(dir, name)
		if _, err := fsys.Lstat(to); err == nil && to != filepath.Clean(src) {
			out = append(out, name)
		}
	}
	return out
}

func freeName(fsys files.FS, dir, name string) string {
	stem, ext := splitExt(fsys, dir, name)
	for n := 2; ; n++ {
		candidate := fmt.Sprintf("%s %d%s", stem, n, ext)
		if _, err := fsys.Lstat(filepath.Join(dir, candidate)); errors.Is(err, fs.ErrNotExist) {
			return candidate
		}
	}
}

func copyPasted(fsys files.FS, src, dst string) error {
	return copyCounted(fsys, src, dst, nil, nil)
}

func copyCounted(fsys files.FS, src, dst string, copied *atomic.Int64, stop *atomic.Bool) error {
	return fsys.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if stop != nil && stop.Load() {
			return errStopped
		}
		if copied != nil && !d.IsDir() {
			copied.Add(1)
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		to := filepath.Join(dst, rel)
		info, err := d.Info()
		if err != nil {
			return err
		}
		switch {
		case d.IsDir():
			return fsys.MkdirAll(to, info.Mode().Perm()|0o700)
		case d.Type()&fs.ModeSymlink != 0:
			target, err := fsys.Readlink(p)
			if err != nil {
				return err
			}
			return fsys.Symlink(target, to)
		case d.Type().IsRegular():
			return copyFile(fsys, p, to, info.Mode().Perm())
		}
		return nil
	})
}

func copyFile(fsys files.FS, src, dst string, mode fs.FileMode) error {
	in, err := fsys.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := fsys.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

var errOtherMachine = errors.New("it is on another machine than the folder it would go into")

func sameMachine(a, b string) bool {
	ha, _, _, errA := remenv.RemEnvPathOf(a)
	hb, _, _, errB := remenv.RemEnvPathOf(b)
	return errA == nil && errB == nil && ha == hb
}

func (a *App) trashOf(id core.ID) string {
	if _, wt, ok := a.worktreeOf(id); ok {
		return a.State.WorktreePlace(wt).Trash()
	}
	return "the Trash"
}
