package app

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/diffimage"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/github"
	"github.com/ThreeDotsLabs/bento/internal/videoframe"
)

func checkAttachments(fsys files.FS, dir string, paths []string, check func(string, int64) error) ([]string, error) {
	var out []string
	for _, p := range paths {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		rel := filepath.Clean(strings.TrimPrefix(p, "./"))
		if filepath.IsAbs(rel) {
			r, err := filepath.Rel(dir, rel)
			if err != nil {
				return nil, fmt.Errorf("attachment %s: name it by its path in the worktree", p)
			}
			rel = r
		}
		if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return nil, fmt.Errorf("attachment %s is outside the worktree: name a file in it by its path there", p)
		}
		info, err := statInWorktree(fsys, dir, rel)
		switch {
		case errors.Is(err, os.ErrNotExist):
			return nil, fmt.Errorf("attachment %s: no such file in the worktree", p)
		case errors.Is(err, files.ErrNotAFile):
			return nil, fmt.Errorf("attachment %s is not a file", p)
		case err != nil:
			return nil, fmt.Errorf("attachment %s: %w", p, err)
		}
		if err := checkAttachmentWith(check, rel, info.Size()); err != nil {
			return nil, err
		}
		out = append(out, filepath.ToSlash(rel))
	}
	return out, nil
}

func statInWorktree(fsys files.FS, dir, rel string) (fs.FileInfo, error) {
	f, err := files.OpenUnder(fsys, dir, rel)
	if err != nil {
		return nil, worktreeFileErr(err)
	}
	defer f.Close()
	return f.Stat()
}

func worktreeFileErr(err error) error {
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, files.ErrNotAFile) || errors.Is(err, fs.ErrPermission) {
		return err
	}
	return fmt.Errorf("it leads outside the worktree: name a file in it, not a link (%w)", err)
}

type worktreeFiles struct {
	files.FS
	dir string
}

func (w worktreeFiles) rel(name string) (string, error) {
	rel, err := filepath.Rel(w.dir, name)
	if err != nil || !filepath.IsLocal(rel) {
		return "", &fs.PathError{Op: "open", Path: name, Err: files.ErrLeadsOut}
	}
	return rel, nil
}

func (w worktreeFiles) Open(name string) (files.File, error) {
	rel, err := w.rel(name)
	if err != nil {
		return nil, err
	}
	f, err := files.OpenUnder(w.FS, w.dir, rel)
	if err != nil {
		return nil, worktreeFileErr(err)
	}
	return f, nil
}

func (w worktreeFiles) Stat(name string) (fs.FileInfo, error) {
	rel, err := w.rel(name)
	if err != nil {
		return nil, err
	}
	return statInWorktree(w.FS, w.dir, rel)
}

func (w worktreeFiles) ReadFile(name string) ([]byte, error) {
	f, err := w.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return files.ReadAllMax(f, name, github.AttachmentVideoPaidLimit)
}

type AttachmentFile = forge.AttachmentFile

const AttachmentsFor = 5 * time.Second

type attachmentRead struct {
	files  []AttachmentFile
	loaded bool
	busy   bool
	at     time.Time
}

func (a *App) Attachments(wtID core.ID, paths []string) ([]AttachmentFile, bool) {
	if len(paths) == 0 {
		return nil, true
	}
	if a.attachments == nil {
		a.attachments = map[string]*attachmentRead{}
	}
	key := string(wtID) + "\x00" + strings.Join(paths, "\x00")
	e, ok := a.attachments[key]
	if !ok {
		e = &attachmentRead{}
		a.attachments[key] = e
	}
	if !e.busy && (!e.loaded || a.now().Sub(e.at) >= AttachmentsFor) {
		e.busy = true
		dir, found := a.worktreeDir(wtID)
		var check func(string, int64) error
		if sp, _, ok := a.spaceOfWorktree(wtID); ok {
			check = a.forgeForSpace(sp.ID).CheckAttachment
		}
		paths := append([]string(nil), paths...)
		a.background(func() {
			files := statAttachments(a.Files, dir, found, paths, check)
			a.post(func() { e.files, e.loaded, e.busy, e.at = files, true, false, a.now() })
		})
	}
	return e.files, e.loaded
}

func checkAttachmentWith(check func(string, int64) error, path string, size int64) error {
	if check != nil {
		return check(path, size)
	}
	if _, _, ok := forge.AttachmentType(path); !ok {
		return fmt.Errorf("%s: bento attaches PNG, JPEG, GIF, WebP, SVG, MP4, MOV and WebM", filepath.Base(path))
	}
	return nil
}

func statAttachments(fsys files.FS, dir string, found bool, paths []string, check func(string, int64) error) []AttachmentFile {
	out := make([]AttachmentFile, 0, len(paths))
	for _, p := range paths {
		f := AttachmentFile{Path: p}
		_, f.Video, _ = forge.AttachmentType(p)
		if !found {
			f.Err = "the worktree is gone"
		} else if info, err := statInWorktree(fsys, dir, filepath.FromSlash(p)); errors.Is(err, fs.ErrNotExist) {
			f.Err = "no such file"
		} else if err != nil {
			f.Err = err.Error()
		} else {
			f.Size = info.Size()
			if err := checkAttachmentWith(check, p, info.Size()); err != nil {
				f.Err = err.Error()
			}
		}
		out = append(out, f)
	}
	return out
}

type attachmentPic struct {
	pic          diffimage.AttachmentPicture
	loaded, busy bool
	at           time.Time
}

func (a *App) AttachmentPicture(wtID core.ID, path string) (diffimage.AttachmentPicture, bool) {
	if a.attachmentPics == nil {
		a.attachmentPics = map[string]*attachmentPic{}
	}
	key := string(wtID) + "\x00" + path
	e, ok := a.attachmentPics[key]
	if !ok {
		if len(a.attachmentPics) >= 64 {
			clear(a.attachmentPics)
		}
		e = &attachmentPic{}
		a.attachmentPics[key] = e
	}
	if !e.busy && (!e.loaded || a.now().Sub(e.at) >= AttachmentsFor) {
		e.busy = true
		dir, found := a.worktreeDir(wtID)
		var check func(string, int64) error
		if sp, _, ok := a.spaceOfWorktree(wtID); ok {
			check = a.forgeForSpace(sp.ID).CheckAttachment
		}
		old := e.pic
		a.background(func() {
			pic := readAttachmentPicture(a.Files, dir, found, path, old, check)
			a.post(func() { e.pic, e.loaded, e.busy, e.at = pic, true, false, a.now() })
		})
	}
	return e.pic, e.loaded
}

func readAttachmentPicture(fsys files.FS, dir string, found bool, path string, old diffimage.AttachmentPicture, check func(string, int64) error) diffimage.AttachmentPicture {
	var out diffimage.AttachmentPicture
	_, out.Video, _ = forge.AttachmentType(path)
	if !found && !filepath.IsAbs(path) {
		out.Err = "the worktree is gone"
		return out
	}
	full := filepath.Join(dir, filepath.FromSlash(path))
	if filepath.IsAbs(path) {
		full = path
	} else {
		fsys = worktreeFiles{fsys, dir}
	}
	info, err := fsys.Stat(full)
	switch {
	case errors.Is(err, os.ErrNotExist):
		out.Err = "no such file in the worktree"
		if filepath.IsAbs(path) {
			out.Err = "the file is gone"
		}
		return out
	case err != nil:
		out.Err = err.Error()
		return out
	}
	out.Size = info.Size()
	if err := checkAttachmentWith(check, path, out.Size); err != nil {
		out.Err = err.Error()
	}
	if old.Size == out.Size && (old.Pic.Image != nil || old.Length > 0) {
		out.Pic, out.Length = old.Pic, old.Length
		return out
	}
	if out.Video {
		f, err := videoStillIn(fsys, full)
		out.Length = f.Length
		if err != nil {
			out.Pic = diffimage.Picture{Err: err.Error(), Size: int(out.Size)}
			return out
		}
		out.Pic = diffimage.Picture{Image: f.Image, Size: int(out.Size)}
		return out
	}
	b, err := fsys.ReadFile(full)
	if err != nil {
		out.Pic = diffimage.Picture{Err: err.Error()}
		return out
	}
	out.Pic = diffimage.Decode(b, false)
	return out
}

var videoStill = videoframe.Read

func videoStillIn(fsys files.FS, full string) (videoframe.Frame, error) {
	wt, ok := fsys.(worktreeFiles)
	if !ok {
		return videoStill(full)
	}
	f, err := wt.Open(full)
	if err != nil {
		return videoframe.Frame{}, err
	}
	defer f.Close()
	world := wt.FS
	dir, err := world.MkdirTemp("", "bento-still-")
	if err != nil {
		return videoframe.Frame{}, err
	}
	defer world.RemoveAll(dir)
	copyAt := filepath.Join(dir, "video"+filepath.Ext(full))
	c, err := world.OpenFile(copyAt, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return videoframe.Frame{}, err
	}
	n, err := io.Copy(c, io.LimitReader(f, github.AttachmentVideoPaidLimit+1))
	if err = errors.Join(err, c.Close()); err != nil {
		return videoframe.Frame{}, err
	}
	if n > github.AttachmentVideoPaidLimit {
		return videoframe.Frame{}, &fs.PathError{Op: "read", Path: full, Err: files.ErrTooLarge}
	}
	return videoStill(copyAt)
}

func (a *App) AttachmentPath(wtID core.ID, path string) (string, bool) {
	return a.filePath(wtID, path)
}
