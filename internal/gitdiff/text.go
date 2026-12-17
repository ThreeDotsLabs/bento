package gitdiff

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/git"
)

const MaxShownFile = 256 << 20

const maxRecord = 1 << 20

const maxIndex = 4 << 30

func ShowFile(fsys files.FS, ctx context.Context, r git.Repo, dir, rev, path string) ([]string, error) {
	b, missing, err := ShowBytes(fsys, ctx, r, dir, rev, path)
	if err != nil {
		return nil, err
	}
	if missing {
		return nil, fmt.Errorf("%s is not in %s: %w", path, rev, git.ErrNotFound)
	}
	return SplitLines(string(b)), nil
}

func ShowBytes(fsys files.FS, ctx context.Context, r git.Repo, dir, rev, path string) (b []byte, missing bool, err error) {
	if rev == "" {
		b, err := files.ReadUnder(fsys, dir, path, MaxShownFile)
		if errors.Is(err, fs.ErrNotExist) {
			return nil, true, nil
		}
		return b, false, err
	}
	at := git.AtHead
	if rev != "HEAD" {
		ids, err := resolve(ctx, r, rev)
		if err != nil {
			return nil, true, nil
		}
		at = git.Commit(ids[0])
	}
	got, err := r.Contents(ctx, at, path)
	if err != nil {
		if notFound(err) {
			return nil, true, nil
		}
		return nil, false, err
	}
	b, ok := got[path]
	return b, !ok, nil
}

func SplitLines(s string) []string {
	if s == "" {
		return nil
	}
	s = strings.TrimSuffix(s, "\n")
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSuffix(l, "\r")
	}
	return lines
}
