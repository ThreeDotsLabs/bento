package gitdiff

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/git"
)

var ErrStale = errors.New("the file changed since the diff was read")

type Block struct {
	HunkID   string
	From, To int
}

func Blocks(d FileDiff) []Block {
	var out []Block
	for _, h := range d.Hunks {
		for i := 0; i < len(h.Lines); {
			if h.Lines[i].Kind == Context {
				i++
				continue
			}
			from := i
			for i < len(h.Lines) && h.Lines[i].Kind == Removed {
				i++
			}
			for i < len(h.Lines) && h.Lines[i].Kind == AddedLine {
				i++
			}
			out = append(out, Block{HunkID: h.ID, From: from, To: i})
		}
	}
	return out
}

func Revert(fsys files.FS, ctx context.Context, r git.Repo, dir, path string, blocks []Block) error {
	if len(blocks) == 0 {
		return errors.New("no changes to roll back")
	}
	s, ok := r.(git.Surgery)
	if !ok {
		return fmt.Errorf("rolling a block back needs real git, and the repository is %T", r)
	}
	d, err := Diff(ctx, r, path, AgainstHead)
	if err != nil {
		return err
	}
	if d.Binary {
		return errors.New("binary file: roll back the whole file")
	}
	chosen := map[string]map[int]bool{}
	byID := map[string]Hunk{}
	for _, h := range d.Hunks {
		byID[h.ID] = h
	}
	for _, b := range blocks {
		h, ok := byID[b.HunkID]
		if !ok || b.From < 0 || b.To > len(h.Lines) || b.From >= b.To {
			return ErrStale
		}
		if chosen[b.HunkID] == nil {
			chosen[b.HunkID] = map[int]bool{}
		}
		for i := b.From; i < b.To; i++ {
			chosen[b.HunkID][i] = true
		}
	}
	patch := revertPatch(d, chosen)
	full := filepath.Join(dir, d.Path)
	if _, err := fsys.Stat(full); errors.Is(err, fs.ErrNotExist) {
		if err := fsys.WriteFile(full, nil, 0o644); err != nil {
			return err
		}
	}
	if err := s.ApplyHunks(ctx, []byte(patch), git.ApplyOptions{Reverse: true}); err != nil {
		var stale *git.ApplyError
		if errors.As(err, &stale) {
			return ErrStale
		}
		return err
	}
	return nil
}

type FileSnap struct {
	Path      string
	Before    []byte
	Mode      os.FileMode
	Existed   bool
	Link      bool
	After     []byte
	AfterLink bool
	Later     [][]byte
}

func (s *FileSnap) Then(next FileSnap) bool {
	if next.Path != s.Path || !next.Existed || next.Link || next.AfterLink || s.AfterLink || !s.left(next.Before) {
		return false
	}
	s.Later = append(s.Later, next.After)
	return true
}

func (s FileSnap) left(b []byte) bool {
	if bytes.Equal(b, s.After) {
		return true
	}
	for _, later := range s.Later {
		if bytes.Equal(b, later) {
			return true
		}
	}
	return false
}

func onDisk(fsys files.FS, full string) (data []byte, mode os.FileMode, link, ok bool) {
	st, err := fsys.Lstat(full)
	if err != nil {
		return nil, 0, false, false
	}
	switch {
	case st.Mode()&os.ModeSymlink != 0:
		to, err := fsys.Readlink(full)
		return []byte(to), 0, true, err == nil
	case st.Mode().IsRegular():
		b, err := fsys.ReadFile(full)
		return b, st.Mode().Perm(), false, err == nil
	}
	return nil, 0, false, false
}

func SnapBefore(fsys files.FS, dir, path string) FileSnap {
	s := FileSnap{Path: path, Mode: 0o644}
	if b, mode, link, ok := onDisk(fsys, filepath.Join(dir, filepath.FromSlash(path))); ok {
		s.Before, s.Link, s.Existed = b, link, true
		if !link {
			s.Mode = mode
		}
	}
	return s
}

func (s *FileSnap) SnapAfter(fsys files.FS, dir string) {
	s.After, _, s.AfterLink, _ = onDisk(fsys, filepath.Join(dir, filepath.FromSlash(s.Path)))
}

func (s FileSnap) asLeft(cur []byte, link bool) bool {
	if link || s.AfterLink {
		return link == s.AfterLink && bytes.Equal(cur, s.After)
	}
	return s.left(cur)
}

func (s FileSnap) write(fsys files.FS, full string) error {
	if s.Link {
		return fsys.Symlink(string(s.Before), full)
	}
	if err := fsys.WriteFile(full, s.Before, s.Mode); err != nil {
		return err
	}
	return fsys.Chmod(full, s.Mode)
}

type RolledBack struct {
	Files    []FileSnap
	Left     []string
	Added    []string
	Unmerged []string
}

func Rollback(fsys files.FS, ctx context.Context, r git.Repo, dir string, paths []string) (RolledBack, error) {
	var rb RolledBack
	if len(paths) == 0 {
		return rb, nil
	}
	ch, err := Status(ctx, r)
	if err != nil {
		return rb, err
	}
	files := map[string]File{}
	for _, f := range ch.Files {
		files[f.Path] = f
	}
	var inHead, index []string
	seen := map[string]bool{}
	restore := func(p string) {
		if !seen[p] {
			seen[p] = true
			index, inHead = append(index, p), append(inHead, p)
		}
	}
	for _, p := range paths {
		switch f := files[p]; {
		case seen[p]:
		case f.Kind == Untracked:
			rb.Left = append(rb.Left, p)
		case f.Kind == Added:
			rb.Left, rb.Added, index = append(rb.Left, p), append(rb.Added, p), append(index, p)
		case f.Kind == Renamed && f.OldPath != "":
			rb.Left, index = append(rb.Left, p), append(index, p)
			restore(f.OldPath)
		default:
			if f.Kind == Unmerged {
				rb.Unmerged = append(rb.Unmerged, p)
			}
			restore(p)
		}
	}
	if len(index) > 0 {
		if err := r.Unstage(ctx, index...); err != nil {
			return RolledBack{}, err
		}
	}
	for _, p := range inHead {
		rb.Files = append(rb.Files, SnapBefore(fsys, dir, p))
	}
	var failed []error
	if len(inHead) > 0 {
		if err := r.Checkout(ctx, inHead...); err != nil {
			kept := rb.Files[:0]
			for _, s := range rb.Files {
				err := r.Checkout(ctx, s.Path)
				switch {
				case err == nil:
					kept = append(kept, s)
				case headLacks(ctx, r, s.Path):
					rb.Left = append(rb.Left, s.Path)
				default:
					failed = append(failed, fmt.Errorf("%s was not rolled back: %w", s.Path, err))
					if werr := s.putBackIfGone(fsys, dir); werr != nil {
						failed = append(failed, werr)
					}
				}
			}
			rb.Files = kept
		}
	}
	for i := range rb.Files {
		rb.Files[i].SnapAfter(fsys, dir)
	}
	rolled := map[string]bool{}
	for _, s := range rb.Files {
		rolled[s.Path] = true
	}
	var notRolled []string
	rb.Unmerged = slices.DeleteFunc(rb.Unmerged, func(p string) bool {
		if !rolled[p] {
			notRolled = append(notRolled, p)
		}
		return !rolled[p]
	})
	if err := unresolve(ctx, r, notRolled); err != nil {
		failed = append(failed, err)
	}
	return rb, errors.Join(failed...)
}

func unresolve(ctx context.Context, r git.Repo, paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	s, ok := r.(git.Surgery)
	if !ok {
		return fmt.Errorf("%s: making a conflict again needs real git, and the repository is %T", strings.Join(paths, ", "), r)
	}
	if err := s.Unresolve(ctx, paths...); err != nil {
		return err
	}
	listed, err := ConflictedFiles(ctx, r)
	if err != nil {
		return err
	}
	var lost []string
	for _, p := range paths {
		if !slices.Contains(listed, p) {
			lost = append(lost, p)
		}
	}
	if len(lost) > 0 {
		return fmt.Errorf("%s: the conflict markers are back, but git no longer lists the conflict. Look for <<<<<<< before committing", strings.Join(lost, ", "))
	}
	return nil
}

func headLacks(ctx context.Context, r git.Changes, path string) bool {
	blobs, err := r.Blobs(ctx, git.AtHead, path)
	return err == nil && blobs[path].Oid == ""
}

func (s FileSnap) putBackIfGone(fsys files.FS, dir string) error {
	full, err := git.JoinInside(dir, s.Path)
	if err != nil {
		return err
	}
	if _, err := fsys.Lstat(full); !s.Existed || !errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err := s.write(fsys, full); err != nil {
		return fmt.Errorf("%s could not be written back: %w", s.Path, err)
	}
	return nil
}

func UndoRollback(fsys files.FS, ctx context.Context, r git.Repo, dir string, rb RolledBack) (kept []string, err error) {
	var conflicts []string
	for _, f := range rb.Files {
		changed, werr := f.Restore(fsys, dir)
		switch {
		case changed:
			kept = append(kept, f.Path)
		case werr == nil && slices.Contains(rb.Unmerged, f.Path):
			conflicts = append(conflicts, f.Path)
		}
		if werr != nil && err == nil {
			err = werr
		}
	}
	if uerr := unresolve(ctx, r, conflicts); uerr != nil && err == nil {
		err = uerr
	}
	var added []string
	for _, p := range rb.Added {
		if _, serr := fsys.Stat(filepath.Join(dir, filepath.FromSlash(p))); serr == nil {
			added = append(added, p)
		}
	}
	if terr := Track(ctx, r, added); terr != nil && err == nil {
		err = terr
	}
	return kept, err
}

func (s FileSnap) Restore(fsys files.FS, dir string) (changed bool, err error) {
	full, err := git.JoinInside(dir, s.Path)
	if err != nil {
		return false, err
	}
	cur, _, link, ok := onDisk(fsys, full)
	if !ok || !s.asLeft(cur, link) {
		return true, nil
	}
	if !s.Existed {
		return false, fsys.Remove(full)
	}
	if link || s.Link {
		if err := fsys.Remove(full); err != nil {
			return false, err
		}
	}
	return false, s.write(fsys, full)
}

func revertPatch(d FileDiff, chosen map[string]map[int]bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "--- a/%s\n+++ b/%s\n", d.Path, d.Path)
	delta := 0
	for _, h := range d.Hunks {
		pick := chosen[h.ID]
		if len(pick) == 0 {
			continue
		}
		var body strings.Builder
		oldCount := 0
		for i, l := range h.Lines {
			switch {
			case l.Kind == Context:
				body.WriteString(" ")
				oldCount++
			case l.Kind == Removed && pick[i]:
				body.WriteString("-")
				oldCount++
			case l.Kind == Removed:
				continue
			case pick[i]:
				body.WriteString("+")
			default:
				body.WriteString(" ")
				oldCount++
			}
			body.WriteString(l.Text)
			body.WriteString("\n")
			if l.NoNewline {
				body.WriteString("\\ No newline at end of file\n")
			}
		}
		first := h.NewStart
		if h.NewLines == 0 {
			first++
		}
		oldStart := first + delta
		if oldCount == 0 {
			oldStart--
		}
		fmt.Fprintf(&b, "@@ -%d,%d +%d,%d @@\n", oldStart, oldCount, h.NewStart, h.NewLines)
		b.WriteString(body.String())
		delta += oldCount - h.NewLines
	}
	return b.String()
}
