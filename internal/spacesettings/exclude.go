package spacesettings

import (
	"context"
	"path/filepath"

	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
)

type Repo interface {
	git.Facts
	Status(ctx context.Context, opt git.StatusOptions) (git.Status, error)
}

func ExcludeLocal(fsys files.FS, ctx context.Context, r Repo, root string) (bool, error) {
	rel := filepath.ToSlash(spacefile.Mine.Rel())
	if _, err := fsys.Stat(filepath.Join(root, rel)); err != nil {
		return false, nil
	}
	st, err := r.Status(ctx, git.StatusOptions{Untracked: true})
	if err != nil {
		return false, err
	}
	for _, f := range st.Files {
		if f.Path == rel && f.Kind == git.Untracked {
			return true, gitdiff.Exclude(fsys, ctx, r, rel)
		}
	}
	return false, nil
}
