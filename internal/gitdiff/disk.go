package gitdiff

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/git"
)

const diffPathsMax = 500

const restoredMax = 50

func DiskChanges(ctx context.Context, r git.Changes, from string, st, committed Changes, hashes map[string]string) (Changes, map[string]string, error) {
	differ, err := r.Files(ctx, git.Commit(git.Oid(from)), git.Worktree, git.DiffOptions{Renames: true})
	if err != nil {
		return Changes{}, nil, err
	}
	ch := rangeChanges(differ)
	ch.Head, ch.Branch, ch.Open = st.Head, st.Branch, st.Open
	at := make(map[string]int, len(ch.Files))
	kept := ch.Files[:0]
	for _, f := range ch.Files {
		if i, ok := at[f.Path]; ok {
			if f.Added != 0 || f.Deleted != 0 {
				kept[i].Added, kept[i].Deleted = f.Added, f.Deleted
			}
			continue
		}
		at[f.Path] = len(kept)
		kept = append(kept, f)
	}
	ch.Files = kept
	d := diskList{r: r, from: from, ch: &ch, at: at, hashes: map[string]string{}, drop: map[string]bool{}, moved: map[string]int{}}
	for i, f := range ch.Files {
		if f.OldPath != "" {
			d.moved[f.OldPath] = i
		}
	}
	for _, f := range st.Files {
		i, listed := at[f.Path]
		switch {
		case f.Kind == Unmerged && listed:
			ch.Files[i].Kind = Unmerged
		case f.Kind == Unmerged:
			f.Staged, f.Unstaged = false, false
			ch.Files = append(ch.Files, f)
		case f.Kind == Untracked:
			if err := d.untracked(ctx, f); err != nil {
				return Changes{}, nil, err
			}
		}
	}
	out, drop := d.hashes, d.drop
	if len(drop) > 0 {
		kept := ch.Files[:0]
		for _, f := range ch.Files {
			if !drop[f.Path] {
				kept = append(kept, f)
			}
		}
		ch.Files = kept
	}
	sort.Slice(ch.Files, func(i, j int) bool { return ch.Files[i].Path < ch.Files[j].Path })
	if err := readDisk(ctx, r, from, &ch, d.fresh, committed, hashes, out); err != nil {
		return Changes{}, nil, err
	}
	return ch, out, nil
}

type diskList struct {
	r         git.Changes
	from      string
	ch        *Changes
	at, moved map[string]int
	fresh     []string
	hashes    map[string]string
	drop      map[string]bool
	restored  int
}

func (d *diskList) untracked(ctx context.Context, f File) error {
	ch := d.ch
	i, listed := d.at[f.Path]
	if m, ok := d.moved[f.Path]; ok && !listed {
		g := &ch.Files[m]
		one, err := DiskDiff(ctx, d.r, d.from, g.Path)
		if err != nil {
			return err
		}
		delete(ch.Base, g.Path)
		g.Kind, g.OldPath, g.OldMode = Added, "", ""
		if !g.Binary {
			g.Added, g.Deleted = one.Lines()
		}
		f.Kind, f.Staged, f.Unstaged, f.Size = Deleted, false, false, 0
		i, listed = len(ch.Files), true
		d.at[f.Path] = i
		ch.Files = append(ch.Files, f)
	}
	if listed && ch.Files[i].Kind == Deleted {
		g := &ch.Files[i]
		g.Kind, g.NewMode, g.Added, g.Deleted = Modified, f.NewMode, -1, -1
		if d.restored++; d.restored > restoredMax {
			d.fresh = append(d.fresh, f.Path)
			return nil
		}
		one, err := DiskDiff(ctx, d.r, d.from, f.Path)
		if err != nil {
			return err
		}
		if g.Binary = one.Binary; !one.Binary {
			g.Added, g.Deleted = one.Lines()
			d.drop[f.Path] = len(one.Hunks) == 0 && (g.OldMode == "" || g.OldMode == g.NewMode)
		}
		if one.OldBlob != "" {
			ch.Base[f.Path] = one.OldBlob
		}
		g.Blob, d.hashes[f.Path] = one.NewBlob, HunkHash(one)
		if one.Binary {
			d.hashes[f.Path] = ContentKey(one.OldBlob, one.NewBlob)
		}
		return nil
	}
	if listed {
		return nil
	}
	f.Kind, f.Staged, f.Unstaged = Added, false, false
	if f.Binary {
		f.Added, f.Deleted = -1, -1
	}
	if f.Size <= MaxShownFile && !strings.HasSuffix(f.Path, "/") {
		d.fresh = append(d.fresh, f.Path)
	}
	ch.Files = append(ch.Files, f)
	return nil
}

func readDisk(ctx context.Context, r git.Changes, from string, ch *Changes, fresh []string, committed Changes, hashes, out map[string]string) error {
	was := make(map[string]File, len(committed.Files))
	for _, f := range committed.Files {
		was[f.Path] = f
	}
	isFresh := make(map[string]bool, len(fresh))
	if len(fresh) > 0 {
		for _, p := range fresh {
			isFresh[p] = true
		}
		if blobs, err := r.Blobs(ctx, git.Worktree, fresh...); err == nil {
			for i, f := range ch.Files {
				if isFresh[f.Path] {
					ch.Files[i].Blob = string(blobs[f.Path].Oid)
				}
			}
		}
	}
	var ask []string
	for _, f := range ch.Files {
		if isFresh[f.Path] || out[f.Path] != "" {
			continue
		}
		c, ok := was[f.Path]
		if ok && c.Kind == f.Kind && c.OldPath == f.OldPath && c.Blob == f.Blob && c.NewMode == f.NewMode && (f.Blob != "" || f.Kind == Deleted) {
			if h := hashes[f.Path]; h != "" {
				out[f.Path] = h
				continue
			}
		}
		ask = append(ask, f.Path)
		if f.OldPath != "" {
			ask = append(ask, f.OldPath)
		}
	}
	if len(ask) == 0 {
		return nil
	}
	if len(ask) > diffPathsMax {
		ask = nil
	}
	diffs, err := r.FileDiffs(ctx, git.Commit(git.Oid(from)), git.Worktree, git.DiffOptions{Renames: true}, ask...)
	if err != nil {
		return err
	}
	read := hashDiffs(diffs)
	blobs := make(map[string]string, len(diffs))
	for _, d := range diffs {
		blobs[d.Path] = string(d.NewBlob)
	}
	for i := range ch.Files {
		f := &ch.Files[i]
		if h, ok := read[f.Path]; ok && out[f.Path] == "" {
			out[f.Path] = h
		}
		if f.Blob == "" && f.Kind != Deleted && f.NewMode != ModeGitlink {
			f.Blob = blobs[f.Path]
		}
	}
	return nil
}

func (d FileDiff) Lines() (added, deleted int) {
	for _, h := range d.Hunks {
		for _, l := range h.Lines {
			switch l.Kind {
			case AddedLine:
				added++
			case Removed:
				deleted++
			}
		}
	}
	return added, deleted
}

func DiskDiff(ctx context.Context, r git.Changes, from, path string) (FileDiff, error) {
	d, err := r.FileDiff(ctx, git.Commit(git.Oid(from)), git.Worktree, path, git.DiffOptions{Renames: true, Untracked: true})
	if err != nil {
		return FileDiff{}, err
	}
	return fileDiffOf(d), nil
}

func DiskWhitespaceOnly(ctx context.Context, r git.Changes, from string, files []File) (map[string]bool, error) {
	nows, err := r.Files(ctx, git.Commit(git.Oid(from)), git.Worktree, git.DiffOptions{Renames: true, IgnoreWhitespace: true})
	if err != nil {
		return nil, err
	}
	out := whitespaceOnly(files, nows)
	for _, f := range files {
		if f.Kind == Added {
			delete(out, f.Path)
		}
	}
	return out, nil
}

func (ch Changes) ContentOf(f File) string {
	if f.Blob == "" && f.Kind != Deleted {
		return ""
	}
	return ContentKey(ch.Base[f.Path], f.Blob)
}

func DiskStamps(fsys files.FS, dir string, paths []string) (map[string]string, error) {
	out := make(map[string]string, len(paths))
	if len(paths) == 0 {
		return out, nil
	}
	root, err := fencedRoot(fsys, dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	for _, p := range paths {
		st, err := root.Lstat(strings.TrimSuffix(p, "/"))
		switch {
		case err == nil:
			out[p] = fmt.Sprintf("%d %s %d", st.Size(), st.Mode(), st.ModTime().UnixNano())
		case !errors.Is(err, fs.ErrNotExist):
			return nil, err
		}
	}
	return out, nil
}
