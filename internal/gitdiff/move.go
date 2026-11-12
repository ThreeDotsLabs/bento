package gitdiff

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/git"
)

type Move struct {
	fsys      files.FS
	Src, Dst  string
	Paths     []string
	src, dst  git.Real
	Conflicts []string

	patch     string
	old       []string
	untracked []string
	sums      map[string]string
}

type ApplyError struct{ Output string }

func (e ApplyError) Error() string { return "the changes do not apply: " + lastLine(e.Output) }

type ChangedError struct {
	Path string
	Dir  string
}

func (e ChangedError) Error() string { return e.Path + " changed since the move" }

func CopyChanges(fsys files.FS, ctx context.Context, srcRepo, dstRepo git.Real, src, dst string, paths []string, threeWay bool) (Move, error) {
	m := Move{fsys: fsys, Src: src, Dst: dst, Paths: slices.Clone(paths), src: srcRepo, dst: dstRepo, sums: map[string]string{}}
	ch, err := Status(ctx, srcRepo)
	if err != nil {
		return m, err
	}
	asked := map[string]bool{}
	for _, p := range paths {
		asked[p] = true
	}
	var tracked []string
	for _, f := range ch.Files {
		if !asked[f.Path] {
			continue
		}
		delete(asked, f.Path)
		if f.Kind == Untracked {
			m.untracked = append(m.untracked, f.Path)
			continue
		}
		tracked = append(tracked, f.Path)
		if f.OldPath != "" {
			m.old = append(m.old, f.OldPath)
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
	for _, p := range m.untracked {
		if _, err := fsys.Lstat(filepath.Join(dst, p)); err == nil {
			return m, fmt.Errorf("%s exists in the target already", p)
		}
	}
	for _, p := range paths {
		if m.sums[p], err = fingerprint(fsys, filepath.Join(src, p)); err != nil {
			return m, err
		}
	}
	if len(tracked) > 0 {
		patch, err := srcRepo.Patch(ctx, git.AtHead, git.Worktree, append(tracked, m.old...)...)
		if err != nil {
			return m, err
		}
		m.patch = string(patch)
	}
	if m.patch != "" {
		if threeWay {
			if err := stageOwn(ctx, dstRepo, append(tracked, m.old...)); err != nil {
				return m, err
			}
		}
		if m.Conflicts, err = applyPatch(ctx, dstRepo, m.patch, threeWay, false); err != nil {
			return m, err
		}
	}
	for i, p := range m.untracked {
		if err := copyFile(fsys, filepath.Join(src, p), filepath.Join(dst, p)); err != nil {
			m.takeBack(ctx, m.untracked[:i+1])
			return m, err
		}
	}
	return m, nil
}

func (m Move) takeBack(ctx context.Context, copied []string) {
	if m.patch != "" {
		_, _ = applyPatch(ctx, m.dst, m.patch, false, true)
	}
	for _, p := range copied {
		_ = m.fsys.Remove(filepath.Join(m.Dst, p))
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
		now, err := fingerprint(m.fsys, filepath.Join(m.Src, p))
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
		if err := m.fsys.Remove(filepath.Join(m.Src, p)); err != nil && !os.IsNotExist(err) {
			return kept, err
		}
	}
	for _, p := range out {
		removeEmptyDirs(m.fsys, m.Src, filepath.Dir(p))
	}
	return kept, nil
}

func (m Move) oldPathsOf(paths []string) []string {
	if len(m.old) == 0 {
		return nil
	}
	var olds []string
	var from string
	for _, l := range strings.Split(m.patch, "\n") {
		switch {
		case strings.HasPrefix(l, "rename from "):
			from = unquote(strings.TrimPrefix(l, "rename from "))
		case strings.HasPrefix(l, "rename to "):
			if slices.Contains(paths, unquote(strings.TrimPrefix(l, "rename to "))) {
				olds = append(olds, from)
			}
		}
	}
	return olds
}

func (m Move) Back(ctx context.Context) error {
	for _, p := range m.Paths {
		now, err := fingerprint(m.fsys, filepath.Join(m.Dst, p))
		if err != nil {
			return err
		}
		if now != m.sums[p] {
			return ChangedError{Path: p, Dir: m.Dst}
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
		if err := copyFile(m.fsys, filepath.Join(m.Dst, p), filepath.Join(m.Src, p)); err != nil {
			return err
		}
	}
	if m.patch != "" {
		if _, err := applyPatch(ctx, m.dst, m.patch, false, true); err != nil {
			return err
		}
	}
	for _, p := range m.untracked {
		if err := m.fsys.Remove(filepath.Join(m.Dst, p)); err != nil && !os.IsNotExist(err) {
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
		now, err := fingerprint(m.fsys, filepath.Join(m.Dst, p))
		if err != nil {
			return kept, err
		}
		if now != m.sums[p] && now != "gone" {
			kept = append(kept, p)
			continue
		}
		if err := m.fsys.Remove(filepath.Join(m.Dst, p)); err != nil && !os.IsNotExist(err) {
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

func fingerprint(fsys files.FS, path string) (string, error) {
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
	f, err := fsys.Open(path)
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

func copyFile(fsys files.FS, from, to string) error {
	info, err := fsys.Lstat(from)
	if err != nil {
		return err
	}
	if err := fsys.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		target, err := fsys.Readlink(from)
		if err != nil {
			return err
		}
		return fsys.Symlink(target, to)
	}
	in, err := fsys.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := fsys.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode().Perm())
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func removeEmptyDirs(fsys files.FS, root, rel string) {
	for rel != "." && rel != "" && rel != string(filepath.Separator) {
		if info, err := fsys.Lstat(filepath.Join(root, rel)); err != nil || !info.IsDir() {
			return
		}
		if fsys.Remove(filepath.Join(root, rel)) != nil {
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

func lastLine(s string) string {
	ls := strings.Split(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(ls[len(ls)-1])
}

func StartFrom(ctx context.Context, dst, src git.Repo) error {
	head, err := Head(ctx, src)
	if err != nil {
		return err
	}
	return dst.Reset(ctx, git.Oid(head), git.Hard)
}
