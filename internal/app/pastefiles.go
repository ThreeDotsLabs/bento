package app

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

func (a *App) pasteFiles(ev core.PasteFilesRequested) {
	_, wt, ok := a.worktreeOf(ev.WorktreeID)
	pb := a.Sandbox.Pasteboard
	if !ok || (pb == nil && ev.Sources == nil) {
		return
	}
	dst := filepath.Join(expandHome(a.Files, wt.Path), filepath.FromSlash(ev.Dir))
	tr := a.trasher()
	a.background(func() {
		srcs := ev.Sources
		if srcs == nil {
			srcs = pb.Files()
		}
		var taken []string
		var err error
		if ev.Mode == core.PasteAsk {
			taken = takenNames(a.Files, dst, srcs)
		}
		if len(taken) == 0 {
			err = copyInto(a.Files, dst, srcs, ev.Mode, tr)
		}
		a.post(func() {
			now := a.now()
			switch {
			case len(srcs) == 0:
				a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Nothing to paste", Body: "Copy files in Finder first."}})
			case len(taken) > 0:
				a.apply(now, core.AddNotice{Notice: pasteQuestion(ev, srcs, taken)})
				return
			case err != nil:
				a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Paste failed", Body: err.Error()}})
			}
			a.refreshFileList(wt.ID)
			a.refreshChanges(wt.ID)
		})
	})
}

func pasteQuestion(ev core.PasteFilesRequested, srcs, taken []string) core.Notice {
	where := ev.Dir
	if where == "" {
		where = "the worktree's root"
	}
	title := taken[0] + " already exists"
	if len(taken) > 1 {
		title = fmt.Sprintf("%d items already exist", len(taken))
	}
	again := func(m core.PasteMode) core.PasteFiles {
		return core.PasteFiles{WorktreeID: ev.WorktreeID, Dir: ev.Dir, Sources: srcs, Mode: m}
	}
	return core.Notice{
		Title:      title,
		Body:       "in " + where + ". Keep Both names the pasted copy anew; Replace moves what is there to the Trash.",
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

func copyInto(fsys files.FS, dir string, srcs []string, mode core.PasteMode, tr Trasher) error {
	for _, src := range srcs {
		src = filepath.Clean(src)
		if dir == src || strings.HasPrefix(dir, src+string(filepath.Separator)) {
			return fmt.Errorf("cannot paste %s into itself", filepath.Base(src))
		}
		name := filepath.Base(src)
		to := filepath.Join(dir, name)
		if _, err := fsys.Lstat(to); err == nil {
			switch {
			case mode == core.PasteKeepBoth || to == src:
				to = filepath.Join(dir, freeName(fsys, dir, name))
			case mode == core.PasteReplace:
				if _, err := tr.Trash(to); err != nil {
					return fmt.Errorf("%s: %w", name, err)
				}
			default:
				return fmt.Errorf("%s already exists", name)
			}
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if err := copyPasted(fsys, src, to); err != nil {
			return err
		}
	}
	return nil
}

func freeName(fsys files.FS, dir, name string) string {
	stem, ext := name, ""
	if i := strings.LastIndexByte(name, '.'); i > 0 {
		if st, err := fsys.Lstat(filepath.Join(dir, name)); err != nil || !st.IsDir() {
			stem, ext = name[:i], name[i:]
		}
	}
	for n := 2; ; n++ {
		candidate := fmt.Sprintf("%s %d%s", stem, n, ext)
		if _, err := fsys.Lstat(filepath.Join(dir, candidate)); errors.Is(err, fs.ErrNotExist) {
			return candidate
		}
	}
}

func copyPasted(fsys files.FS, src, dst string) error {
	return fsys.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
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
