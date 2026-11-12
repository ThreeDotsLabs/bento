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
}

const countStatMax = 500

func Count(fsys files.FS, ctx context.Context, r git.Changes, dir string) (CountResult, error) {
	st, err := r.Status(ctx, git.StatusOptions{Untracked: true})
	if err != nil {
		return CountResult{}, err
	}
	c := CountResult{Files: len(st.Files)}
	for i, f := range st.Files {
		if f.Kind == git.Untracked {
			c.Untracked++
		}
		if i >= countStatMax || f.Kind == git.Deleted {
			continue
		}
		info, err := fsys.Stat(filepath.Join(dir, f.Path))
		if err != nil {
			continue
		}
		if t := info.ModTime(); c.Oldest.IsZero() || t.Before(c.Oldest) {
			c.Oldest = t
		}
	}
	return c, nil
}
