package gitdiff

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

type Move struct {
	fsys      files.FS
	Src, Dst  string
	Paths     []string
	src, dst  git.Real
	Conflicts []string

	patch       string
	old         []string
	renamedFrom map[string]string
	untracked   []string
	sums        map[string]string
	found       map[string]string
	id          string
}

type ApplyError struct{ Output string }

func (e ApplyError) Error() string { return "the changes do not apply: " + said.Why(e.Output) }

type ChangedError struct {
	Path string
	Dir  string
}

func (e ChangedError) Error() string { return e.Path + " changed since the move" }

func CopyChanges(fsys files.FS, ctx context.Context, srcRepo, dstRepo git.Real, src, dst string, paths []string, threeWay bool) (Move, error) {
	return CopyChangesAs(fsys, ctx, srcRepo, dstRepo, src, dst, paths, threeWay, newCopyID())
}

func CopyChangesAs(fsys files.FS, ctx context.Context, srcRepo, dstRepo git.Real, src, dst string, paths []string, threeWay bool, id string) (Move, error) {
	return CopyChangesMarked(fsys, ctx, srcRepo, dstRepo, src, dst, paths, threeWay, id, nil)
}

type OwnChangesError struct{ Paths []string }

func (e OwnChangesError) Error() string {
	return strings.Join(e.Paths, ", ") + " in the target hold changes of its own"
}

func CopyChangesMarked(fsys files.FS, ctx context.Context, srcRepo, dstRepo git.Real, src, dst string, paths []string, threeWay bool, id string, placed func(Wrote) error) (Move, error) {
	m := Move{fsys: fsys, Src: src, Dst: dst, Paths: slices.Clone(paths), src: srcRepo, dst: dstRepo, sums: map[string]string{}, found: map[string]string{}, renamedFrom: map[string]string{}, id: id}
	if placed == nil {
		placed = func(Wrote) error { return nil }
	}
	ch, err := Status(ctx, srcRepo)
	if err != nil {
		return m, err
	}
	asked := map[string]bool{}
	for _, p := range paths {
		asked[p] = true
	}
	var tracked, untracked []string
	for _, f := range ch.Files {
		if !asked[f.Path] {
			continue
		}
		delete(asked, f.Path)
		if (InSettings(f.Path) || f.OldPath != "" && InSettings(f.OldPath)) && (f.Kind == Untracked || f.Kind == Added || f.OldPath != "") {
			return m, SettingsError{Path: f.Path}
		}
		if f.Kind == Untracked {
			untracked = append(untracked, f.Path)
			continue
		}
		tracked = append(tracked, f.Path)
		if f.OldPath != "" {
			tracked = append(tracked, f.OldPath)
			m.old = append(m.old, f.OldPath)
			m.renamedFrom[f.Path] = f.OldPath
		}
	}
	if len(asked) > 0 {
		gone := make([]string, 0, len(asked))
		for p := range asked {
			gone = append(gone, p)
		}
		sort.Strings(gone)
		return m, fmt.Errorf("no uncommitted change in %s", strings.Join(gone, ", "))
	}
	var own []string
	for _, p := range untracked {
		if link, err := behindLink(fsys, dst, p); err != nil {
			return m, err
		} else if link != "" {
			return m, BehindLinkError{Path: link}
		}
	}
	inSrc, err := fingerprints(fsys, src, untracked)
	if err != nil {
		return m, err
	}
	inDst, err := fingerprints(fsys, dst, untracked)
	if err != nil {
		return m, err
	}
	for i, p := range untracked {
		here, there := inSrc[i], inDst[i]
		switch {
		case there == "gone":
			m.untracked = append(m.untracked, p)
		case here == there && there != "dir":
			m.found[p] = there
		default:
			own = append(own, p)
		}
	}
	apply := tracked
	if !threeWay && len(tracked) > 0 {
		var mine []string
		if apply, mine, err = m.trackedThere(ctx, tracked); err != nil {
			return m, err
		}
		own = append(own, mine...)
	}
	if len(own) > 0 {
		sort.Strings(own)
		return m, OwnChangesError{Paths: own}
	}
	var toRead []string
	for _, p := range paths {
		if sum, ok := m.found[p]; ok {
			m.sums[p] = sum
			continue
		}
		toRead = append(toRead, p)
	}
	sums, err := fingerprints(fsys, src, toRead)
	if err != nil {
		return m, err
	}
	for i, p := range toRead {
		m.sums[p] = sums[i]
	}
	for _, p := range slices.Sorted(maps.Keys(m.found)) {
		if err := placed(Wrote{Path: p, Sum: m.found[p], Tracked: !slices.Contains(untracked, p), Found: true}); err != nil {
			return m, err
		}
	}
	if len(apply) > 0 {
		patch, err := srcRepo.Patch(ctx, git.AtHead, git.Worktree, apply...)
		if err != nil {
			return m, err
		}
		m.patch = string(patch)
	}
	if m.patch != "" {
		if threeWay {
			if err := stageOwn(ctx, dstRepo, apply); err != nil {
				return m, err
			}
		}
		if m.Conflicts, err = applyPatch(ctx, dstRepo, m.patch, threeWay, false); err != nil {
			return m, err
		}
		for _, p := range apply {
			sum, err := fingerprint(fsys, dst, p)
			if err == nil {
				err = placed(Wrote{Path: p, Sum: sum, Tracked: true, Written: true})
			}
			if err != nil {
				m.takeBack(ctx, nil)
				return m, err
			}
		}
	}
	for i, p := range m.untracked {
		err := copyFile(fsys, src, dst, p, id)
		if err == nil {
			var w Wrote
			if w, err = WrittenAs(fsys, dst, p); err == nil {
				err = placed(w)
			}
		}
		if err != nil {
			m.takeBack(ctx, m.untracked[:i+1])
			return m, err
		}
	}
	return m, nil
}

func (m Move) trackedThere(ctx context.Context, paths []string) (apply, own []string, err error) {
	var plain []string
	for _, p := range paths {
		if strings.ContainsAny(p, "\n\r") {
			apply = append(apply, p)
			continue
		}
		plain = append(plain, p)
	}
	if len(plain) == 0 {
		return apply, nil, nil
	}
	want, err := m.src.Blobs(ctx, git.Worktree, plain...)
	if err != nil {
		return nil, nil, err
	}
	disk, err := m.dst.Blobs(ctx, git.Worktree, plain...)
	if err != nil {
		return nil, nil, err
	}
	index, err := m.dst.Blobs(ctx, git.Index, plain...)
	if err != nil {
		return nil, nil, err
	}
	head, err := Head(ctx, m.dst)
	if err != nil {
		return nil, nil, err
	}
	committed, err := m.dst.Blobs(ctx, git.Commit(git.Oid(head)), plain...)
	if err != nil {
		return nil, nil, err
	}
	same := func(a, b git.Blob) bool { return a.Oid == b.Oid && (a.Oid == "" || a.Mode == b.Mode) }
	for _, p := range plain {
		switch {
		case same(disk[p], want[p]) && (same(index[p], want[p]) || same(index[p], committed[p])):
			sum, err := fingerprint(m.fsys, m.Dst, p)
			if err != nil {
				return nil, nil, err
			}
			m.found[p] = sum
		case same(disk[p], committed[p]) && same(index[p], committed[p]):
			apply = append(apply, p)
		default:
			own = append(own, p)
		}
	}
	return apply, own, nil
}

func (m Move) Found() map[string]string { return maps.Clone(m.found) }

func Identical(fsys files.FS, a, b string, paths []string) ([]string, error) {
	var same []string
	for _, p := range paths {
		p = strings.TrimSuffix(p, "/")
		la, err := behindLink(fsys, a, p)
		if err != nil {
			return nil, err
		}
		lb, err := behindLink(fsys, b, p)
		if err != nil {
			return nil, err
		}
		if la != "" || lb != "" {
			continue
		}
		fa, err := fingerprint(fsys, a, p)
		if err != nil {
			return nil, err
		}
		fb, err := fingerprint(fsys, b, p)
		if err != nil {
			return nil, err
		}
		if fa == fb && fa != "dir" {
			same = append(same, p)
		}
	}
	return same, nil
}

func (m Move) takeBack(ctx context.Context, copied []string) {
	if m.patch != "" {
		_, _ = applyPatch(ctx, m.dst, m.patch, false, true)
	}
	for _, p := range copied {
		_ = removeInside(m.fsys, m.Dst, p)
		removeEmptyDirs(m.fsys, m.Dst, filepath.Dir(p))
	}
}

func stageOwn(ctx context.Context, dst git.Real, paths []string) error {
	return dst.StageFiles(ctx, paths...)
}

func Clashes(ctx context.Context, dst git.Changes, paths []string) ([]string, error) {
	ch, err := Status(ctx, dst)
	if err != nil {
		return nil, err
	}
	var clash []string
	for _, f := range ch.Files {
		if slices.Contains(paths, f.Path) {
			clash = append(clash, f.Path)
		}
	}
	return clash, nil
}

func (m Move) TakeOut(ctx context.Context) (kept []string, err error) {
	var out []string
	for _, p := range m.Paths {
		if link, err := behindLink(m.fsys, m.Src, p); err != nil {
			return nil, err
		} else if link != "" {
			kept = append(kept, p)
			continue
		}
		now, err := fingerprint(m.fsys, m.Src, p)
		if err != nil {
			return nil, err
		}
		if now != m.sums[p] {
			kept = append(kept, p)
			continue
		}
		out = append(out, p)
	}
	if len(out) == 0 {
		return kept, nil
	}
	olds := m.oldPathsOf(out)
	rb, err := Rollback(m.fsys, ctx, m.src, m.Src, append(out, olds...))
	if err != nil {
		return kept, err
	}
	for _, p := range rb.Left {
		if err := removeInside(m.fsys, m.Src, p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return kept, err
		}
	}
	for _, p := range out {
		removeEmptyDirs(m.fsys, m.Src, filepath.Dir(p))
	}
	return kept, nil
}

func TakeOutCopied(fsys files.FS, ctx context.Context, srcRepo git.Real, src, dst string, paths []string) (kept []string, err error) {
	m := Move{fsys: fsys, Src: src, Dst: dst, src: srcRepo, sums: map[string]string{}}
	for _, p := range paths {
		linkHere, err := behindLink(fsys, src, p)
		if err != nil {
			return nil, UnreadError{Dir: src, Err: err}
		}
		linkThere, err := behindLink(fsys, dst, p)
		if err != nil {
			return nil, UnreadError{Dir: dst, Err: err}
		}
		if linkHere != "" || linkThere != "" {
			kept = append(kept, p)
			continue
		}
		here, err := fingerprint(fsys, src, p)
		if err != nil {
			return nil, UnreadError{Dir: src, Err: err}
		}
		there, err := fingerprint(fsys, dst, p)
		if err != nil {
			return nil, UnreadError{Dir: dst, Err: err}
		}
		if here != there || here == "dir" {
			kept = append(kept, p)
			continue
		}
		m.Paths, m.sums[p] = append(m.Paths, p), here
	}
	more, err := m.TakeOut(ctx)
	return append(kept, more...), err
}

type UnreadError struct {
	Dir string
	Err error
}

func (e UnreadError) Error() string { return e.Err.Error() }
func (e UnreadError) Unwrap() error { return e.Err }

func (m Move) oldPathsOf(paths []string) []string {
	var olds []string
	for _, p := range paths {
		if old, ok := m.renamedFrom[p]; ok {
			olds = append(olds, old)
		}
	}
	return olds
}

func (m Move) Back(ctx context.Context) error {
	for _, p := range m.Paths {
		now, err := fingerprint(m.fsys, m.Dst, p)
		if err != nil {
			return err
		}
		if now != m.sums[p] {
			return ChangedError{Path: p, Dir: m.Dst}
		}
	}
	for _, p := range m.untracked {
		if link, err := behindLink(m.fsys, m.Src, p); err != nil {
			return err
		} else if link != "" {
			return BehindLinkError{Path: link}
		}
	}
	ch, err := Status(ctx, m.src)
	if err != nil {
		return err
	}
	touched := append(slices.Clone(m.Paths), m.old...)
	for _, f := range ch.Files {
		if slices.Contains(touched, f.Path) {
			return ChangedError{Path: f.Path, Dir: m.Src}
		}
	}
	if m.patch != "" {
		if _, err := applyPatch(ctx, m.src, m.patch, false, false); err != nil {
			return err
		}
	}
	for _, p := range m.untracked {
		if err := copyFile(m.fsys, m.Dst, m.Src, p, cmp.Or(m.id, newCopyID())); err != nil {
			return err
		}
	}
	if m.patch != "" {
		if _, err := applyPatch(ctx, m.dst, m.patch, false, true); err != nil {
			return err
		}
	}
	for _, p := range m.untracked {
		if err := removeInside(m.fsys, m.Dst, p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		removeEmptyDirs(m.fsys, m.Dst, filepath.Dir(p))
	}
	return nil
}

func (m Move) Discard(ctx context.Context) (kept []string, err error) {
	if m.patch != "" {
		if _, err := applyPatch(ctx, m.dst, m.patch, false, true); err != nil {
			return nil, err
		}
	}
	for _, p := range m.untracked {
		now, err := fingerprint(m.fsys, m.Dst, p)
		if err != nil {
			return kept, err
		}
		if now != m.sums[p] && now != "gone" {
			kept = append(kept, p)
			continue
		}
		if err := removeInside(m.fsys, m.Dst, p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return kept, err
		}
		removeEmptyDirs(m.fsys, m.Dst, filepath.Dir(p))
	}
	return kept, nil
}

const lockedFor = 2 * time.Second

func applyPatch(ctx context.Context, r git.Real, patch string, threeWay, reverse bool) ([]string, error) {
	opt := git.ApplyOptions{Index: true, Reverse: reverse, ThreeWay: threeWay}
	err := r.ApplyHunks(ctx, []byte(patch), opt)
	for until := time.Now().Add(lockedFor); errors.Is(err, git.ErrLocked) && time.Now().Before(until); {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
		err = r.ApplyHunks(ctx, []byte(patch), opt)
	}
	if err == nil {
		return nil, nil
	}
	var conflict *git.ConflictError
	if threeWay && errors.As(err, &conflict) && len(conflict.Paths) > 0 {
		return conflict.Paths, nil
	}
	var refused *git.ApplyError
	if errors.As(err, &refused) {
		return nil, ApplyError{Output: applyWords(refused.Output)}
	}
	if errors.As(err, &conflict) {
		return nil, ApplyError{Output: applyWords(conflict.Output)}
	}
	return nil, err
}

func applyWords(out string) string {
	var lines []string
	for _, l := range strings.Split(out, "\n") {
		if i := strings.Index(l, "error: "); i >= 0 {
			lines = append(lines, l[i:])
		}
	}
	if len(lines) == 0 {
		return strings.TrimSpace(out)
	}
	return strings.Join(lines, "\n")
}

func fingerprint(fsys files.FS, root, rel string) (string, error) {
	path := filepath.Join(root, rel)
	if link, err := behindLink(fsys, root, rel); err != nil {
		return "", err
	} else if link != "" {
		return "", BehindLinkError{Path: link}
	}
	info, err := fsys.Lstat(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return "gone", nil
	case err != nil:
		return "", err
	case info.Mode()&os.ModeSymlink != 0:
		target, err := fsys.Readlink(path)
		return "link:" + target, err
	case info.IsDir():
		return "dir", nil
	}
	f, err := openIn(fsys, root, rel)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	exec := "-"
	if info.Mode()&0o111 != 0 {
		exec = "x"
	}
	return exec + hex.EncodeToString(h.Sum(nil)), nil
}

const fingerprintsAtOnce = 8

func fingerprints(fsys files.FS, root string, rels []string) ([]string, error) {
	sums, errs := make([]string, len(rels)), make([]error, len(rels))
	var wg sync.WaitGroup
	var next atomic.Int64
	for range min(fingerprintsAtOnce, len(rels)) {
		wg.Add(1)
		crash.Go("gitdiff: reading files", func() {
			defer wg.Done()
			for i := int(next.Add(1)) - 1; i < len(rels); i = int(next.Add(1)) - 1 {
				sums[i], errs[i] = fingerprint(fsys, root, rels[i])
			}
		})
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	return sums, nil
}

func copyFile(fsys files.FS, src, dst, rel, id string) error {
	from := filepath.Join(src, rel)
	if link, err := behindLink(fsys, src, rel); err != nil {
		return err
	} else if link != "" {
		return BehindLinkError{Path: link}
	}
	info, err := fsys.Lstat(from)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() && info.Mode()&os.ModeSymlink == 0 {
		return fmt.Errorf("%s is neither a file nor a link: %w", from, files.ErrFenced)
	}
	out, err := openTarget(fsys, dst, rel)
	if err != nil {
		return err
	}
	defer out.Close()
	if _, err := out.Lstat(rel); err == nil {
		return fmt.Errorf("%s: %w", filepath.Join(dst, rel), fs.ErrExist)
	}
	half := Beside(rel, id)
	if info.Mode()&os.ModeSymlink != 0 {
		target, err := fsys.Readlink(from)
		if err != nil {
			return err
		}
		if err := out.Symlink(target, half); err != nil {
			return err
		}
		return renameWhole(out, dst, half, rel)
	}
	in, err := openIn(fsys, src, rel)
	if err != nil {
		return err
	}
	defer in.Close()
	w, err := out.OpenFile(half, os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode().Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(w, in); err != nil {
		w.Close()
		_ = out.Remove(half)
		return err
	}
	if err := w.Close(); err != nil {
		_ = out.Remove(half)
		return err
	}
	return renameWhole(out, dst, half, rel)
}

func openTarget(fsys files.FS, dst, rel string) (files.Root, error) {
	if InSettings(rel) {
		return nil, SettingsError{Path: rel}
	}
	if link, err := behindLink(fsys, dst, rel); err != nil {
		return nil, err
	} else if link != "" {
		return nil, BehindLinkError{Path: link}
	}
	r, err := fencedRoot(fsys, dst)
	if err != nil {
		return nil, err
	}
	if err := r.MkdirAll(filepath.Dir(rel), 0o755); err != nil {
		r.Close()
		return nil, err
	}
	if link, err := behindLink(fsys, dst, rel); err != nil || link != "" {
		r.Close()
		if err == nil {
			err = BehindLinkError{Path: link}
		}
		return nil, err
	}
	return r, nil
}

func removeEmptyDirs(fsys files.FS, root, rel string) {
	for rel != "." && rel != "" && rel != string(filepath.Separator) {
		if info, err := fsys.Lstat(filepath.Join(root, rel)); err != nil || !info.IsDir() {
			return
		}
		if removeInside(fsys, root, rel) != nil {
			return
		}
		rel = filepath.Dir(rel)
	}
}

func unquote(s string) string {
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		return strings.NewReplacer(`\"`, `"`, `\\`, `\`, `\t`, "\t", `\n`, "\n").Replace(s[1 : len(s)-1])
	}
	return s
}

func StartFrom(ctx context.Context, fsys files.FS, dir string, dst, src git.Repo) error {
	return StartFromTip(ctx, fsys, dir, dst, src, "")
}

func StartFromTip(ctx context.Context, fsys files.FS, dir string, dst, src git.Repo, tip string) error {
	head, err := Head(ctx, src)
	if err != nil {
		return err
	}
	in, err := inTheWay(ctx, fsys, dir, dst, src, git.Oid(head))
	if err != nil {
		return err
	}
	if len(in) > 0 {
		return OwnFilesError{Paths: in}
	}
	if tip != "" {
		now, err := Head(ctx, dst)
		if err != nil {
			return err
		}
		if now != tip {
			return TipMovedError{Was: tip, Now: now}
		}
	}
	return dst.Reset(ctx, git.Oid(head), git.Keep)
}

type TipMovedError struct{ Was, Now string }

func (e TipMovedError) Error() string {
	return "the branch moved from " + e.Was + " to " + e.Now + " meanwhile"
}

type OwnFilesError struct{ Paths []string }

func (e OwnFilesError) Error() string {
	return strings.Join(e.Paths, ", ") + " in the folder would be written over by a file of that name on the branch"
}

func InTheWay(ctx context.Context, fsys files.FS, dir string, dst, src git.Repo) ([]string, error) {
	head, err := Head(ctx, src)
	if err != nil {
		return nil, err
	}
	return inTheWay(ctx, fsys, dir, dst, src, git.Oid(head))
}

func inTheWay(ctx context.Context, fsys files.FS, dir string, dst, src git.Repo, head git.Oid) ([]string, error) {
	lacks, err := indexLacks(ctx, dst, src, head)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var in []string
	for _, p := range lacks {
		name := standsAt(fsys, dir, p)
		if name != "" && !seen[name] {
			seen[name] = true
			in = append(in, name)
		}
	}
	sort.Strings(in)
	return in, nil
}

const emptyTree = git.Oid("4b825dc642cb6eb9a060e54bf8d69288fbee4904")

func indexLacks(ctx context.Context, dst, src git.Repo, head git.Oid) ([]string, error) {
	var lacks []string
	diff, err := dst.Files(ctx, git.Commit(head), git.Index, git.DiffOptions{})
	if err == nil {
		for _, f := range diff {
			if f.Kind == git.Deleted {
				lacks = append(lacks, f.Path)
			}
		}
		return lacks, nil
	}
	all, serr := src.Files(ctx, git.Commit(emptyTree), git.Commit(head), git.DiffOptions{})
	if serr != nil {
		return nil, err
	}
	tracked, terr := dst.Tracked(ctx)
	if terr != nil {
		return nil, terr
	}
	has := make(map[string]bool, len(tracked))
	for _, p := range tracked {
		has[p] = true
	}
	for _, f := range all {
		if !has[f.Path] {
			lacks = append(lacks, f.Path)
		}
	}
	return lacks, nil
}

func standsAt(fsys files.FS, dir, rel string) string {
	parts := strings.Split(filepath.Clean(rel), string(filepath.Separator))
	var spelled []string
	for i, part := range parts {
		at := filepath.Join(append([]string{dir}, append(spelled, part)...)...)
		info, err := fsys.Lstat(at)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return ""
		case err != nil:
			return rel
		}
		spelled = append(spelled, spellingOf(fsys, filepath.Join(append([]string{dir}, spelled...)...), part, info))
		last := i == len(parts)-1
		switch {
		case last && info.IsDir():
			return filepath.Join(spelled...) + "/"
		case last:
			return filepath.Join(spelled...)
		case !info.IsDir():
			return filepath.Join(spelled...)
		}
	}
	return ""
}

func spellingOf(fsys files.FS, parent, name string, info fs.FileInfo) string {
	ents, err := fsys.ReadDir(parent)
	if err != nil {
		return name
	}
	fold := ""
	for _, e := range ents {
		if e.Name() == name {
			return name
		}
		if fold == "" && strings.EqualFold(e.Name(), name) {
			fold = e.Name()
		}
	}
	if fold != "" {
		return fold
	}
	for _, e := range ents {
		if other, err := fsys.Lstat(filepath.Join(parent, e.Name())); err == nil && os.SameFile(info, other) {
			return e.Name()
		}
	}
	return name
}

func openIn(fsys files.FS, root, rel string) (files.File, error) {
	if link, err := behindLink(fsys, root, rel); err != nil {
		return nil, err
	} else if link != "" {
		return nil, BehindLinkError{Path: link}
	}
	r, err := fencedRoot(fsys, root)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	f, err := r.Open(rel)
	var pe *fs.PathError
	if errors.As(err, &pe) && !filepath.IsAbs(pe.Path) {
		pe.Path = filepath.Join(root, pe.Path)
	}
	return f, err
}
