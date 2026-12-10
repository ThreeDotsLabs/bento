package gitdiff

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/git"
)

type Wrote struct {
	Path    string
	Sum     string
	Tracked bool
	Written bool
	Found   bool
}

func Placed(marks []Wrote, w Wrote) []Wrote {
	out := slices.Clone(marks)
	for i := range out {
		if out[i].Path == w.Path {
			out[i].Sum, out[i].Written, out[i].Found = w.Sum, w.Written, w.Found
			return out
		}
	}
	return append(out, w)
}

type TakenBack struct {
	Changed       []string
	NotAtSource   []string
	SourceChanged []string
	BehindLink    []string
}

func (t TakenBack) Stays() bool {
	return len(t.Changed)+len(t.NotAtSource)+len(t.SourceChanged)+len(t.BehindLink) > 0
}

type BehindLinkError struct{ Path string }

func (e BehindLinkError) Error() string { return e.Path + " is behind a link now" }

func behindLink(fsys files.FS, root, rel string) (string, error) {
	dir := filepath.Dir(filepath.Clean(rel))
	if dir == "." {
		return "", nil
	}
	parts := strings.Split(dir, string(filepath.Separator))
	for i := range parts {
		part := filepath.Join(parts[:i+1]...)
		info, err := fsys.Lstat(filepath.Join(root, part))
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return "", nil
		case err != nil:
			return "", err
		case !info.IsDir():
			return part, nil
		}
	}
	return "", nil
}

func PlanIgnored(ctx context.Context, fsys files.FS, src, dst string, paths []string) (plan []Wrote, differ []string, err error) {
	return PlanIgnoredBut(ctx, fsys, src, dst, paths, nil)
}

func PlanIgnoredBut(ctx context.Context, fsys files.FS, src, dst string, paths []string, skip func(rel string) bool) (plan []Wrote, differ []string, err error) {
	dirs := map[string]bool{}
	for _, p := range paths {
		p = strings.TrimSuffix(p, "/")
		if !InsideRel(p) {
			return nil, nil, errors.New(p + " is not inside the worktree")
		}
		err := fsys.WalkDir(filepath.Join(src, p), func(at string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			rel, err := filepath.Rel(src, at)
			if err != nil {
				return err
			}
			if skip != nil && skip(rel) {
				if d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if d.IsDir() {
				return nil
			}
			there, err := fingerprint(fsys, filepath.Join(dst, rel))
			if err != nil {
				return err
			}
			if there != "gone" {
				here, err := fingerprint(fsys, at)
				if err != nil {
					return err
				}
				if here != there {
					differ = append(differ, rel)
				}
				return nil
			}
			here, err := fingerprint(fsys, at)
			if err != nil {
				return err
			}
			plan = append(plan, madeDirs(fsys, dst, rel, dirs)...)
			plan = append(plan, Wrote{Path: rel, Sum: here})
			return nil
		})
		if err != nil {
			return nil, nil, err
		}
	}
	return plan, differ, nil
}

func PlanChanges(ctx context.Context, fsys files.FS, srcRepo git.Changes, src, dst string, paths []string) ([]Wrote, error) {
	ch, err := Status(ctx, srcRepo)
	if err != nil {
		return nil, err
	}
	dirs := map[string]bool{}
	var plan []Wrote
	for _, f := range ch.Files {
		if !slices.Contains(paths, f.Path) {
			continue
		}
		sum, err := fingerprint(fsys, filepath.Join(src, f.Path))
		if err != nil {
			return nil, err
		}
		if sum != "gone" {
			plan = append(plan, madeDirs(fsys, dst, f.Path, dirs)...)
		}
		plan = append(plan, Wrote{Path: f.Path, Sum: sum, Tracked: f.Kind != Untracked})
		if f.OldPath != "" {
			plan = append(plan, Wrote{Path: f.OldPath, Sum: "gone", Tracked: true})
		}
	}
	return plan, nil
}

func madeDirs(fsys files.FS, dst, rel string, seen map[string]bool) []Wrote {
	var missing []string
	for dir := filepath.Dir(rel); dir != "." && dir != "" && dir != string(filepath.Separator); dir = filepath.Dir(dir) {
		if seen[dir] {
			break
		}
		if _, err := fsys.Lstat(filepath.Join(dst, dir)); err == nil {
			break
		}
		missing = append(missing, dir)
	}
	var out []Wrote
	for _, dir := range slices.Backward(missing) {
		seen[dir] = true
		out = append(out, Wrote{Path: dir, Sum: "dir"})
	}
	return out
}

func WrittenAs(fsys files.FS, dst, rel string) (Wrote, error) {
	sum, err := fingerprint(fsys, filepath.Join(dst, rel))
	if err != nil {
		return Wrote{}, err
	}
	return Wrote{Path: rel, Sum: sum, Written: sum != "gone"}, nil
}

func Written(fsys files.FS, dst string, plan []Wrote) ([]Wrote, error) {
	out := make([]Wrote, 0, len(plan))
	for _, w := range plan {
		if w.Found {
			out = append(out, w)
			continue
		}
		now, err := fingerprint(fsys, filepath.Join(dst, w.Path))
		if err != nil {
			return nil, err
		}
		if now == w.Sum {
			w.Written = true
		}
		out = append(out, w)
	}
	return out, nil
}

func MarkWritten(plan, wrote []Wrote) []Wrote {
	at := make(map[string]string, len(wrote))
	for _, w := range wrote {
		if w.Written {
			at[w.Path] = w.Sum
		}
	}
	out := slices.Clone(plan)
	for i, w := range out {
		if sum, ok := at[w.Path]; ok && sum == w.Sum {
			out[i].Written = true
		}
	}
	return out
}

func TakeBack(ctx context.Context, fsys files.FS, dstRepo git.Repo, dst, src string, wrote []Wrote) (TakenBack, error) {
	var out TakenBack
	var tracked, untracked []string
	var changedThere map[string]bool
	atCommit := func(p string) (bool, error) {
		if dstRepo == nil {
			return false, nil
		}
		if changedThere == nil {
			ch, err := Status(ctx, dstRepo)
			if err != nil {
				return false, err
			}
			changedThere = map[string]bool{}
			for _, f := range ch.Files {
				changedThere[f.Path] = true
				if f.OldPath != "" {
					changedThere[f.OldPath] = true
				}
			}
		}
		return !changedThere[p], nil
	}
	for _, w := range wrote {
		if w.Sum == "dir" || !w.Written {
			continue
		}
		if err := ctx.Err(); err != nil {
			return out, err
		}
		linkThere, err := behindLink(fsys, dst, w.Path)
		if err != nil {
			return out, err
		}
		linkHere, err := behindLink(fsys, src, w.Path)
		if err != nil {
			return out, err
		}
		if linkThere != "" || linkHere != "" {
			out.BehindLink = append(out.BehindLink, w.Path)
			continue
		}
		now, err := fingerprint(fsys, filepath.Join(dst, w.Path))
		if err != nil {
			return out, err
		}
		switch {
		case now != w.Sum && now == "gone" && !w.Tracked:
			continue
		case now != w.Sum && w.Tracked:
			back, err := atCommit(w.Path)
			if err != nil {
				return out, err
			}
			if back {
				continue
			}
			out.Changed = append(out.Changed, w.Path)
			continue
		case now != w.Sum:
			out.Changed = append(out.Changed, w.Path)
			continue
		}
		here, err := fingerprint(fsys, filepath.Join(src, w.Path))
		if err != nil {
			return out, err
		}
		switch {
		case here != w.Sum && here == "gone":
			out.NotAtSource = append(out.NotAtSource, w.Path)
		case here != w.Sum:
			out.SourceChanged = append(out.SourceChanged, w.Path)
		case w.Tracked:
			tracked = append(tracked, w.Path)
		default:
			untracked = append(untracked, w.Path)
		}
	}
	if len(tracked) > 0 {
		rb, err := Rollback(fsys, ctx, dstRepo, dst, tracked)
		if err != nil {
			return out, err
		}
		for _, p := range rb.Left {
			if slices.Contains(tracked, p) {
				untracked = append(untracked, p)
			}
		}
	}
	for _, p := range untracked {
		if err := removeInside(fsys, dst, p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return out, err
		}
	}
	for _, w := range slices.Backward(wrote) {
		if w.Sum != "dir" || !w.Written {
			continue
		}
		if link, err := behindLink(fsys, dst, w.Path); err != nil || link != "" {
			continue
		}
		if info, err := fsys.Lstat(filepath.Join(dst, w.Path)); err == nil && info.IsDir() {
			_ = removeInside(fsys, dst, w.Path)
		}
	}
	return out, nil
}

func removeInside(fsys files.FS, dir, rel string) error {
	r, err := fsys.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer r.Close()
	switch root := r.(type) {
	case interface{ Remove(name string) error }:
		return root.Remove(rel)
	case interface{ RemoveAllNoFollow(rel string) error }:
		info, err := fsys.Lstat(filepath.Join(dir, rel))
		if err != nil {
			return err
		}
		if info.IsDir() {
			return fsys.Remove(filepath.Join(dir, rel))
		}
		return root.RemoveAllNoFollow(rel)
	}
	return fsys.Remove(filepath.Join(dir, rel))
}
