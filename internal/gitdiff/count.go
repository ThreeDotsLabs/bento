package gitdiff

import (
	"context"
	"path/filepath"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/git"
)

type CountResult struct {
	Files     int
	Untracked int
	Oldest    time.Time
	Stamps    map[string]Stamp
	Head      string
	Changed   []File
}

type Stamp struct {
	At   time.Time
	Size int64
}

func (s Stamp) Same(o Stamp) bool { return s.Size == o.Size && s.At.Equal(o.At) }

const countStatMax = 500

func Count(fsys files.FS, ctx context.Context, r git.Changes, dir string, programs *git.Programs) (CountResult, error) {
	st, err := r.Status(ctx, git.StatusOptions{Untracked: true, Programs: programs})
	if err != nil {
		return CountResult{}, err
	}
	c := CountResult{Files: len(st.Files), Stamps: make(map[string]Stamp, len(st.Files)), Head: string(st.Head.Oid), Changed: changesOf(st).Files}
	for i, f := range st.Files {
		if f.Kind == git.Untracked {
			c.Untracked++
		}
		c.Stamps[f.Path] = Stamp{}
		if i >= countStatMax || f.Kind == git.Deleted {
			continue
		}
		info, err := fsys.Stat(filepath.Join(dir, f.Path))
		if err != nil {
			continue
		}
		c.Stamps[f.Path] = Stamp{At: info.ModTime(), Size: info.Size()}
		if t := info.ModTime(); c.Oldest.IsZero() || t.Before(c.Oldest) {
			c.Oldest = t
		}
	}
	return c, nil
}
