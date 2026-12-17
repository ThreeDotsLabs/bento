package git

import (
	"context"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

const maxStackRecord = 1 << 20

type StackRecord struct {
	Path    string
	Began   string
	Base    string
	Entries []StackEntry
	Marked  []string
}

func (s StackRecord) IsMarked(branch string) bool { return slices.Contains(s.Marked, branch) }

func (s StackRecord) HeldRef(branch string) Ref {
	return Ref(StackHeldPrefix + filepath.Base(s.Path) + "/" + branch)
}

const StackHeldPrefix = "refs/bento/stack/"

type StackEntry struct {
	Branch   string
	Old, New Oid
	Worktree string
}

func (s StackRecord) Text() string {
	var b strings.Builder
	b.WriteString("began " + s.Began + "\n")
	if s.Base != "" {
		b.WriteString("base " + s.Base + "\n")
	}
	for _, e := range s.Entries {
		b.WriteString(e.Branch + " " + string(e.Old) + " " + string(e.New) + " " + e.Worktree + "\n")
	}
	for _, m := range s.Marked {
		b.WriteString("mark " + m + "\n")
	}
	return b.String()
}

func (s StackRecord) Entry(branch string) (StackEntry, bool) {
	i := slices.IndexFunc(s.Entries, func(e StackEntry) bool { return e.Branch == branch })
	if i < 0 {
		return StackEntry{}, false
	}
	return s.Entries[i], true
}

func ReadStackRecords(fsys files.FS, common, branch string) ([]StackRecord, error) {
	dir := filepath.Join(common, StackRecordsDir)
	root, err := files.OpenFenced(fsys, common)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	es, err := files.ReadDirIn(root, StackRecordsDir)
	if err != nil {
		return nil, err
	}
	var out []StackRecord
	for _, e := range es {
		n := e.Name()
		if !e.Type().IsRegular() || strings.HasSuffix(n, ".lock") || strings.HasSuffix(n, ".new") {
			continue
		}
		b, err := files.ReadIn(root, filepath.Join(StackRecordsDir, n), maxStackRecord)
		if err != nil {
			continue
		}
		rec := parseStackRecord(filepath.Join(dir, n), string(b))
		if _, ok := rec.Entry(branch); branch == "" || ok {
			out = append(out, rec)
		}
	}
	return out, nil
}

func parseStackRecord(path, text string) StackRecord {
	rec := StackRecord{Path: path}
	for _, l := range strings.Split(text, "\n") {
		switch {
		case strings.HasPrefix(l, "began "):
			rec.Began = strings.TrimPrefix(l, "began ")
		case strings.HasPrefix(l, "base ") && strings.Count(l, " ") == 1:
			rec.Base = strings.TrimPrefix(l, "base ")
		case strings.HasPrefix(l, "mark ") && strings.Count(l, " ") == 1:
			rec.Marked = append(rec.Marked, strings.TrimPrefix(l, "mark "))
		default:
			f := strings.SplitN(l, " ", 4)
			if len(f) < 3 {
				continue
			}
			e := StackEntry{Branch: f[0], Old: Oid(f[1]), New: Oid(f[2])}
			if len(f) == 4 {
				e.Worktree = f[3]
			}
			rec.Entries = append(rec.Entries, e)
		}
	}
	return rec
}

type StackSide uint8

const (
	SideOld StackSide = iota
	SideNew
	SideMixed
)

func StackSideOf(read func(args ...string) (string, error), old, new Oid) (StackSide, error) {
	lines := func(args ...string) (map[string]bool, error) {
		out, err := read(args...)
		if err != nil {
			return nil, err
		}
		m := map[string]bool{}
		for _, p := range strings.Split(out, "\x00") {
			if p != "" {
				m[p] = true
			}
		}
		return m, nil
	}
	changed, err := lines("diff", "--name-only", "-z", "--no-renames", "--end-of-options", string(old), string(new))
	if err != nil {
		return 0, err
	}
	notNew, err := lines("diff-index", "--cached", "--name-only", "-z", "--no-renames", "--end-of-options", string(new), "--")
	if err != nil {
		return 0, err
	}
	notOld, err := lines("diff-index", "--cached", "--name-only", "-z", "--no-renames", "--end-of-options", string(old), "--")
	if err != nil {
		return 0, err
	}
	atNew, atOld := 0, 0
	for p := range changed {
		if !notNew[p] {
			atNew++
		}
		if !notOld[p] {
			atOld++
		}
	}
	switch {
	case atOld == 0 && atNew > 0:
		return SideNew, nil
	case atNew == 0:
		return SideOld, nil
	}
	return SideMixed, nil
}

func (r *repo) stackNote(ctx context.Context, h Head) string {
	recs, err := ReadStackRecords(r.fsys, r.common, "")
	if err != nil {
		return ""
	}
	for _, rec := range recs {
		for _, e := range rec.Entries {
			if !rec.IsMarked(e.Branch) || !(h.Branch == e.Branch || r.isTop(e.Worktree)) {
				continue
			}
			if note := r.noteOf(ctx, h, rec, e); note != "" {
				return note
			}
		}
	}
	return ""
}

func (r *repo) isTop(dir string) bool { return SamePlace(r.fsys, dir, r.top) }

func SamePlace(fsys files.FS, a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	if _, there, ok := remenv.SplitRemEnvPath(a); ok {
		a = there
	}
	if _, there, ok := remenv.SplitRemEnvPath(b); ok {
		b = there
	}
	if filepath.Clean(a) == filepath.Clean(b) {
		return true
	}
	ra, err1 := fsys.EvalSymlinks(a)
	rb, err2 := fsys.EvalSymlinks(b)
	return err1 == nil && err2 == nil && ra == rb
}

func (r *repo) noteOf(ctx context.Context, h Head, rec StackRecord, e StackEntry) string {
	names := func(args ...string) []string {
		out, err := r.read(ctx, args...)
		if err != nil {
			return nil
		}
		var ps []string
		for _, p := range strings.Split(out, "\x00") {
			if p != "" {
				ps = append(ps, p)
			}
		}
		return ps
	}
	say := func(n int, why, way string) string {
		if n == 0 {
			return ""
		}
		changes := "staged changes here came"
		if n == 1 {
			changes = "staged change here came"
		}
		return strconv.Itoa(n) + " " + changes + " with a Rebase Stack that was cut (" + rec.Began + "), not from you. " + why + ": " + way + "."
	}
	if _, err := r.read(ctx, "cat-file", "-e", "--end-of-options", string(e.New)+"^{commit}"); err != nil {
		return say(len(names("diff-index", "--cached", "--name-only", "-z", "--no-renames", "HEAD", "--")), "Its commits are no longer in the repository", "discard them in Changes, or commit them as yours")
	}
	changed := names("diff", "--name-only", "-z", "--no-renames", "--end-of-options", string(e.Old), string(e.New))
	notNew := names("diff-index", "--cached", "--name-only", "-z", "--no-renames", "--end-of-options", string(e.New), "--")
	notOld := names("diff-index", "--cached", "--name-only", "-z", "--no-renames", "--end-of-options", string(e.Old), "--")
	staged := names("diff-index", "--cached", "--name-only", "-z", "--no-renames", "HEAD", "--")
	n := 0
	for _, p := range changed {
		if !slices.Contains(notNew, p) && slices.Contains(staged, p) {
			n++
		}
	}
	if h.Branch == e.Branch && h.Oid == e.Old && h.Open == NoOperation && !r.bisecting() {
		written, mine := r.halfWay(ctx, e, changed)
		for _, p := range changed {
			if mine == "" && slices.Contains(notNew, p) && slices.Contains(notOld, p) {
				mine = p
			}
		}
		if c := len(changed) - len(intersect(changed, notNew)); c > written {
			written = c
		}
		disk := names("diff", "--name-only", "-z", "--no-renames", "--")
		halfWay := func(why, way string) string {
			return "Changes here came with a Rebase Stack that was cut (" + rec.Began + "), not from you. " + why + ": " + way + "."
		}
		switch {
		case mine != "":
			return halfWay(mine+" changed since", "discard it or set it aside, then Rebase Stack")
		case len(intersect(changed, notNew)) == 0 && len(intersect(changed, disk)) == 0:
			return ""
		case written > 0:
			return halfWay("Its write stopped half way", "Rebase Stack goes on from it, or says what is in its way")
		}
		return ""
	}
	_, gone := r.read(ctx, "rev-parse", "-q", "--verify", "refs/heads/"+e.Branch)
	switch {
	case gone != nil:
		return say(n, e.Branch+" is no longer a branch here", "they stay staged; discard them in Changes, or commit them as yours")
	case h.Branch != e.Branch:
		now := h.Branch
		if now == "" {
			now = "no branch"
		}
		return say(n, "…/"+filepath.Base(r.top)+" is on "+now+" now, not "+e.Branch, "switch back to "+e.Branch+", then Rebase Stack")
	case h.Open != NoOperation:
		return say(n, "A "+operationName(h.Open)+" of yours is open here", "finish or abort it, then Rebase Stack")
	case r.bisecting():
		return say(n, "A bisect of yours is open here", "finish or abort it, then Rebase Stack")
	case h.Oid != e.Old:
		return say(n, e.Branch+" moved since", "they stay staged; discard them in Changes, or commit them as yours")
	}
	return ""
}

func (r *repo) halfWay(ctx context.Context, e StackEntry, changed []string) (written int, mine string) {
	blobs := func(at Oid) map[string]string {
		out, err := r.read(ctx, append([]string{"--literal-pathspecs", "ls-tree", "-z", "--full-tree", "--end-of-options", string(at), "--"}, changed...)...)
		m := map[string]string{}
		if err != nil {
			return m
		}
		for _, l := range strings.Split(out, "\x00") {
			meta, path, ok := strings.Cut(l, "\t")
			if f := strings.Fields(meta); ok && len(f) == 3 {
				m[path] = f[2]
			}
		}
		return m
	}
	old, new := blobs(e.Old), blobs(e.New)
	for _, p := range changed {
		fi, err := r.fsys.Lstat(filepath.Join(r.top, p))
		if err != nil {
			continue
		}
		var disk string
		switch {
		case fi.Mode()&fs.ModeSymlink != 0:
			to, err := r.fsys.Readlink(filepath.Join(r.top, p))
			if err != nil {
				continue
			}
			disk = r.blobOid([]byte(to))
		case fi.Mode().IsRegular():
			out, err := r.read(ctx, "hash-object", "--", p)
			if err != nil {
				continue
			}
			disk = strings.TrimSpace(out)
		default:
			continue
		}
		switch {
		case disk == new[p]:
			written++
		case disk != old[p] && mine == "":
			mine = p
		}
	}
	return written, mine
}

func operationName(op Operation) string {
	switch op {
	case Rebasing:
		return "rebase"
	case CherryPicking:
		return "cherry-pick"
	case Reverting:
		return "revert"
	}
	return "merge"
}

func (r *repo) bisecting() bool {
	_, err := r.fsys.Stat(filepath.Join(r.gitDir, "BISECT_LOG"))
	return err == nil
}

func (r *repo) WrittenOnDisk(ctx context.Context, from, to Oid) (bool, error) {
	out, err := r.read(ctx, "diff", "--name-only", "-z", "--no-renames", "--end-of-options", string(from), string(to))
	if err != nil {
		return false, err
	}
	var changed []string
	for _, p := range strings.Split(out, "\x00") {
		if p != "" {
			changed = append(changed, p)
		}
	}
	written, _ := r.halfWay(ctx, StackEntry{Old: from, New: to}, changed)
	return written > 0, nil
}

func (r *repo) IndexSide(ctx context.Context, from, to Oid) (StackSide, error) {
	return StackSideOf(func(args ...string) (string, error) { return r.read(ctx, args...) }, from, to)
}

func intersect(a, b []string) []string {
	var out []string
	for _, p := range a {
		if slices.Contains(b, p) {
			out = append(out, p)
		}
	}
	return out
}
