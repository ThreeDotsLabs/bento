package gitdiff

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"sync"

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
	return PlanIgnoredBut(ctx, fsys, src, dst, paths, nil, nil)
}

func PlanIgnoredBut(ctx context.Context, fsys files.FS, src, dst string, paths []string, skip func(rel string) bool, read func(size int64)) (plan []Wrote, differ []string, err error) {
	var rels []string
	var sizes []int64
	for _, p := range paths {
		p = strings.TrimSuffix(p, "/")
		if !InsideRel(p) {
			return nil, nil, errors.New(p + " is not inside the worktree")
		}
		if link, err := behindLink(fsys, src, p); err != nil {
			return nil, nil, err
		} else if link != "" {
			return nil, nil, BehindLinkError{Path: link}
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
			rels, sizes = append(rels, rel), append(sizes, plainSize(d))
			return nil
		})
		if err != nil {
			return nil, nil, err
		}
	}
	if len(rels) == 0 {
		return nil, nil, nil
	}
	from, err := Hold(fsys, src)
	if err != nil {
		return nil, nil, err
	}
	defer from.Close()
	to, err := Hold(fsys, dst)
	if err != nil {
		return nil, nil, err
	}
	defer to.Close()
	here, there := make([]string, len(rels)), make([]string, len(rels))
	var mu sync.Mutex
	err = eachAtOnce(ctx, len(rels), func(i int) (err error) {
		if there[i], err = to.fingerprint(rels[i]); err != nil {
			return err
		}
		if here[i], err = from.fingerprint(rels[i]); err != nil {
			return err
		}
		if read != nil && sizes[i] >= 0 {
			mu.Lock()
			defer mu.Unlock()
			read(sizes[i])
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	dirs := map[string]bool{}
	for i, rel := range rels {
		switch {
		case there[i] == "gone":
			plan = append(plan, madeDirs(fsys, dst, rel, dirs)...)
			plan = append(plan, Wrote{Path: rel, Sum: here[i]})
		case here[i] != there[i]:
			differ = append(differ, rel)
		}
	}
	return plan, differ, nil
}

func PlanChanges(ctx context.Context, fsys files.FS, srcRepo git.Changes, src, dst string, paths []string) ([]Wrote, error) {
	ch, err := Status(ctx, srcRepo)
	if err != nil {
		return nil, err
	}
	var brought []File
	var rels []string
	for _, f := range ch.Files {
		if slices.Contains(paths, f.Path) {
			brought, rels = append(brought, f), append(rels, f.Path)
		}
	}
	sums, err := fingerprints(fsys, src, rels)
	if err != nil {
		return nil, err
	}
	dirs := map[string]bool{}
	var plan []Wrote
	for i, f := range brought {
		sum := sums[i]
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

func plainSize(d fs.DirEntry) int64 {
	if info, err := d.Info(); err == nil && info.Mode().IsRegular() {
		return info.Size()
	}
	return -1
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
	sum, err := fingerprint(fsys, dst, rel)
	if err != nil {
		return Wrote{}, err
	}
	return Wrote{Path: rel, Sum: sum, Written: sum != "gone"}, nil
}

func Written(fsys files.FS, dst string, plan []Wrote) ([]Wrote, error) {
	out := slices.Clone(plan)
	if len(out) == 0 {
		return out, nil
	}
	there, err := Hold(fsys, dst)
	if err != nil {
		return nil, err
	}
	defer there.Close()
	err = eachAtOnce(context.Background(), len(out), func(i int) error {
		if out[i].Found {
			return nil
		}
		now, err := there.fingerprint(out[i].Path)
		if err == nil && now == out[i].Sum {
			out[i].Written = true
		}
		return err
	})
	if err != nil {
		return nil, err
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
		now, err := fingerprint(fsys, dst, w.Path)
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
		here, err := fingerprint(fsys, src, w.Path)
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
	return RemoveInside(fsys, dir, rel)
}

func RemoveInside(fsys files.FS, dir, rel string) error {
	r, err := fencedRoot(fsys, dir)
	if err != nil {
		return err
	}
	defer r.Close()
	return r.Remove(rel)
}
