package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/github"
)

func checkAttachments(fsys files.FS, dir string, paths []string) ([]string, error) {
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
		info, err := fsys.Stat(filepath.Join(dir, rel))
		switch {
		case errors.Is(err, os.ErrNotExist):
			return nil, fmt.Errorf("attachment %s: no such file in the worktree", p)
		case err != nil:
			return nil, fmt.Errorf("attachment %s: %w", p, err)
		case info.IsDir():
			return nil, fmt.Errorf("attachment %s is a directory", p)
		}
		if err := github.CheckAttachment(rel, info.Size()); err != nil {
			return nil, err
		}
		out = append(out, filepath.ToSlash(rel))
	}
	return out, nil
}

type AttachmentFile = github.AttachmentFile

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
		paths := append([]string(nil), paths...)
		a.background(func() {
			files := statAttachments(a.Files, dir, found, paths)
			a.post(func() { e.files, e.loaded, e.busy, e.at = files, true, false, a.now() })
		})
	}
	return e.files, e.loaded
}

func statAttachments(fsys files.FS, dir string, found bool, paths []string) []AttachmentFile {
	out := make([]AttachmentFile, 0, len(paths))
	for _, p := range paths {
		f := AttachmentFile{Path: p}
		_, f.Video, _ = github.AttachmentType(p)
		if !found {
			f.Err = "the worktree is gone"
		} else if info, err := fsys.Stat(filepath.Join(dir, filepath.FromSlash(p))); err != nil {
			f.Err = "no such file"
		} else {
			f.Size = info.Size()
			if err := github.CheckAttachment(p, info.Size()); err != nil {
				f.Err = err.Error()
			}
		}
		out = append(out, f)
	}
	return out
}
