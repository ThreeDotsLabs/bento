package git

import (
	"bytes"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/gitcmd"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

func (r *repo) Status(ctx context.Context, opt StatusOptions) (Status, error) {
	untracked := "--untracked-files=no"
	if opt.Untracked {
		untracked = "--untracked-files=all"
	}
	args := []string{"status", "--porcelain=v2", "--branch", "-z", untracked}
	if ctx.Value(urgentKey{}) == nil {
		args = append([]string{"-c", "core.preloadIndex=false"}, args...)
	}
	out, err := r.read(ctx, args...)
	if err != nil {
		return Status{}, err
	}
	st, err := parseStatus(out)
	if err != nil {
		return Status{}, err
	}
	st.Head.Open = r.open()
	st.Head.Done, st.Head.Of = r.rebaseCount(st.Head.Open)
	if opt.Lines {
		var stats map[string]numstat
		if st.Head.Oid != "" {
			text, err := r.read(ctx, "diff", "HEAD", "--numstat", "-z", "-M")
			if err != nil {
				return Status{}, err
			}
			_, stats = parseRawNumstat(text)
		}
		var counts []int
		for i := range st.Files {
			f := &st.Files[i]
			if s, ok := stats[f.Path]; ok {
				f.Added, f.Deleted, f.Binary = s.added, s.deleted, s.binary
				continue
			}
			if f.Kind == Untracked || st.Head.Oid == "" {
				counts = append(counts, i)
			}
		}
		done := r.readTogether(st.Files, counts)
		for _, i := range counts {
			if f := &st.Files[i]; !done[i] {
				f.Added, f.Binary = countLines(r.fsys, r.top, f.Path)
			}
		}
	}
	var news []int
	for i := range st.Files {
		if st.Files[i].Kind == Untracked {
			news = append(news, i)
		}
	}
	known := r.modesTogether(st.Files, news)
	for _, i := range news {
		if _, ok := known[i]; !ok {
			f := &st.Files[i]
			f.NewMode = diskMode(r.fsys, r.abs(f.Path))
			if st, err := r.fsys.Lstat(r.abs(f.Path)); err == nil {
				f.Size, known[i] = st.Size(), st.ModTime()
			}
		}
	}
	if opt.Programs != nil && !opt.Lines {
		r.tellPrograms(st.Files, news, known, opt.Programs)
	}
	sort.Slice(st.Files, func(i, j int) bool { return st.Files[i].Path < st.Files[j].Path })
	return st, nil
}

func parseStatus(out string) (Status, error) {
	var st Status
	recs := strings.Split(out, "\x00")
	for i := 0; i < len(recs); i++ {
		rec := recs[i]
		if rec == "" {
			continue
		}
		switch rec[0] {
		case '#':
			if v, ok := strings.CutPrefix(rec, "# branch.oid "); ok && v != "(initial)" {
				st.Head.Oid = Oid(v)
			}
			if v, ok := strings.CutPrefix(rec, "# branch.head "); ok && v != "(detached)" {
				st.Head.Branch = v
			}
		case '1', '2', 'u':
			n := map[byte]int{'1': 9, '2': 10, 'u': 11}[rec[0]]
			fields := strings.SplitN(rec, " ", n)
			if len(fields) < n {
				return Status{}, fmt.Errorf("git status: short record %q", rec)
			}
			xy := fields[1]
			f := FileChange{Path: fields[n-1], Staged: xy[0] != '.', Unstaged: xy[1] != '.'}
			if rec[0] == 'u' {
				f.Kind = Unmerged
				f.NewMode = mode(fields[6])
			} else {
				f.Kind = statusKind(xy)
				f.OldMode, f.NewMode = mode(fields[3]), mode(fields[5])
				f.OldBlob = oidOf(fields[6])
				if !f.Unstaged {
					f.NewBlob = oidOf(fields[7])
				}
			}
			if rec[0] == '2' && i+1 < len(recs) {
				f.OldPath = recs[i+1]
				i++
			}
			if !InsidePath(f.Path) || f.OldPath != "" && !InsidePath(f.OldPath) {
				return Status{}, outsideErr(f.Path, f.OldPath)
			}
			st.Files = append(st.Files, f)
		case '?':
			if p := rec[2:]; !InsidePath(p) && !InsidePath(strings.TrimSuffix(p, "/")) {
				return Status{}, outsideErr(rec[2:])
			}
			st.Files = append(st.Files, FileChange{Path: rec[2:], Kind: Untracked, Unstaged: true})
		}
	}
	return st, nil
}

func InsidePath(p string) bool {
	if p == "" || strings.HasPrefix(p, "/") || strings.ContainsRune(p, 0) {
		return false
	}
	for seg := range strings.SplitSeq(p, "/") {
		if seg == ".." || seg == "." || seg == "" {
			return false
		}
	}
	return true
}

func outsideErr(paths ...string) error {
	for _, p := range paths {
		if p != "" && !InsidePath(p) {
			return fmt.Errorf("git named %q, which is no path inside the worktree", p)
		}
	}
	return errors.New("git named a path outside the worktree")
}

func statusKind(xy string) ChangeKind {
	x, y := xy[0], xy[1]
	switch {
	case x == 'R' || y == 'R':
		return Renamed
	case x == 'A' || (x == '.' && y == 'A'):
		return Added
	case y == 'D' || (x == 'D' && y == '.'):
		return Deleted
	case x == 'T' || y == 'T':
		return TypeChanged
	}
	return Modified
}

func mode(s string) Mode {
	n, err := strconv.ParseUint(s, 8, 32)
	if err != nil {
		return 0
	}
	return Mode(n)
}

func diskMode(fsys files.FS, path string) Mode {
	st, err := fsys.Lstat(path)
	switch {
	case err != nil:
		return 0
	case st.Mode()&os.ModeSymlink != 0:
		return 0o120000
	case st.Mode()&0o111 != 0:
		return 0o100755
	}
	return 0o100644
}

func countLines(fsys files.FS, top, name string) (int, bool) {
	f, err := files.OpenUnder(fsys, top, name)
	if err != nil {
		return 0, false
	}
	defer f.Close()
	if st, err := f.Stat(); err == nil && st.Size() > bigFileThreshold {
		return 0, true
	}
	buf := readBufs.Get().(*[]byte)
	defer readBufs.Put(buf)
	n, read, last := 0, 0, byte('\n')
	for {
		k, err := f.Read(*buf)
		chunk := (*buf)[:k]
		if read < 8192 && bytes.IndexByte(chunk[:min(k, 8192-read)], 0) >= 0 {
			return 0, true
		}
		n += bytes.Count(chunk, []byte("\n"))
		if k > 0 {
			last = chunk[k-1]
		}
		read += k
		if err != nil {
			break
		}
		if read > bigFileThreshold {
			return 0, true
		}
	}
	if read > 0 && last != '\n' {
		n++
	}
	return n, false
}

const bigFileThreshold = 512 << 20

var readBufs = sync.Pool{New: func() any { b := make([]byte, 64<<10); return &b }}

type numstat struct {
	added, deleted int
	binary         bool
}

func parseRawNumstat(out string) ([]FileChange, map[string]numstat) {
	var files []FileChange
	stats := map[string]numstat{}
	fields := strings.Split(out, "\x00")
	for i := 0; i < len(fields); i++ {
		tok := strings.TrimLeft(fields[i], "\n")
		if tok == "" {
			continue
		}
		if tok[0] == ':' {
			meta := strings.Fields(tok[1:])
			if len(meta) < 5 {
				continue
			}
			f := FileChange{OldMode: mode(meta[0]), NewMode: mode(meta[1]), OldBlob: oidOf(meta[2]), NewBlob: oidOf(meta[3])}
			switch meta[4][0] {
			case 'A':
				f.Kind = Added
			case 'D':
				f.Kind = Deleted
			case 'R', 'C':
				f.Kind = Renamed
			case 'T':
				f.Kind = TypeChanged
			case 'U':
				f.Kind = Unmerged
			default:
				f.Kind = Modified
			}
			if f.Kind == Renamed && i+2 < len(fields) {
				f.OldPath, f.Path = fields[i+1], fields[i+2]
				i += 2
			} else if i+1 < len(fields) {
				f.Path = fields[i+1]
				i++
			}
			if !InsidePath(f.Path) || f.OldPath != "" && !InsidePath(f.OldPath) {
				continue
			}
			files = append(files, f)
			continue
		}
		parts := strings.SplitN(tok, "\t", 3)
		if len(parts) < 3 {
			continue
		}
		var s numstat
		if parts[0] == "-" {
			s.binary = true
		} else {
			s.added, _ = strconv.Atoi(parts[0])
			s.deleted, _ = strconv.Atoi(parts[1])
		}
		path := parts[2]
		if path == "" && i+2 < len(fields) {
			path = fields[i+2]
			i += 2
		}
		stats[path] = s
	}
	for i := range files {
		if s, ok := stats[files[i].Path]; ok {
			files[i].Added, files[i].Deleted, files[i].Binary = s.added, s.deleted, s.binary
		}
	}
	return files, stats
}

func diffSides(from, to Rev) (args []string, staged, unstaged bool, err error) {
	rank := func(r Rev) int { return int(r.Kind) }
	if from.Kind == RevCommit && from.Oid == "" || to.Kind == RevCommit && to.Oid == "" {
		return nil, false, false, fmt.Errorf("diff: a commit side without a commit: %w", ErrNotFound)
	}
	if rank(from) > rank(to) {
		args, staged, unstaged, err = diffSides(to, from)
		return append([]string{"-R"}, args...), staged, unstaged, err
	}
	switch {
	case from.Kind == RevCommit && to.Kind == RevCommit:
		return []string{"--end-of-options", string(from.Oid), string(to.Oid)}, false, false, nil
	case from.Kind == RevCommit && to.Kind == RevIndex:
		return []string{"--cached", "--end-of-options", string(from.Oid)}, true, false, nil
	case from.Kind == RevCommit && to.Kind == RevWorktree:
		return []string{"--end-of-options", string(from.Oid)}, false, false, nil
	case from.Kind == RevIndex && to.Kind == RevWorktree:
		return nil, false, true, nil
	}
	return nil, false, false, fmt.Errorf("diff: nothing to compare between the same side")
}

func diffFlags(opt DiffOptions) []string {
	var flags []string
	if opt.Renames {
		flags = append(flags, "-M")
	} else {
		flags = append(flags, "--no-renames")
	}
	if opt.IgnoreWhitespace {
		flags = append(flags, "-w")
	}
	return flags
}

func (r *repo) Files(ctx context.Context, from, to Rev, opt DiffOptions) ([]FileChange, error) {
	sides, staged, unstaged, err := diffSides(from, to)
	if err != nil {
		return nil, err
	}
	args := append([]string{"diff", "-z", "--raw", "--numstat", "--no-abbrev"}, diffFlags(opt)...)
	out, err := r.read(ctx, append(append(args, sides...), "--")...)
	if err != nil {
		return nil, err
	}
	files, _ := parseRawNumstat(out)
	for i := range files {
		files[i].Staged, files[i].Unstaged = staged, unstaged
		if files[i].Binary {
			files[i].Added, files[i].Deleted = 0, 0
		}
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	return files, nil
}

func (r *repo) FileDiff(ctx context.Context, from, to Rev, path string, opt DiffOptions) (FileDiff, error) {
	sides, _, _, err := diffSides(from, to)
	if err != nil {
		return FileDiff{}, err
	}
	args := append([]string{"diff", "--no-color", "--full-index", "-U" + strconv.Itoa(contextLines(opt))}, diffFlags(opt)...)
	out, err := r.read(ctx, append(append(args, sides...), "--", path)...)
	if err != nil {
		return FileDiff{}, err
	}
	reversed := len(sides) > 0 && sides[0] == "-R"
	if strings.TrimSpace(out) == "" && to.Kind == RevWorktree && !reversed {
		if _, err := r.fsys.Lstat(r.abs(path)); err == nil && !r.inIndex(ctx, path) {
			if out, err = r.noIndex(ctx, path, opt); err != nil {
				return FileDiff{}, err
			}
		}
	}
	d, err := parseDiff(out)
	if err != nil {
		return FileDiff{}, fmt.Errorf("diff %s: %w", path, err)
	}
	if opt.Untracked && from.Kind == RevCommit && to.Kind == RevWorktree && d.OldBlob != "" && d.NewBlob == "" {
		loose, err := r.read(ctx, "--literal-pathspecs", "ls-files", "-z", "--others", "--exclude-standard", "--", path)
		if err != nil {
			return FileDiff{}, err
		}
		if loose == path+"\x00" {
			args := append([]string{"diff", "--no-color", "--full-index", "-U" + strconv.Itoa(contextLines(opt))}, diffFlags(opt)...)
			if out, err = r.read(ctx, append(args, "--end-of-options", string(d.OldBlob), "--", path)...); err != nil {
				return FileDiff{}, err
			}
			if d, err = parseDiff(out); err != nil {
				return FileDiff{}, fmt.Errorf("diff %s: %w", path, err)
			}
		}
	}
	if d.Path == "" {
		d.Path = path
	}
	if d.Binary {
		if err := r.sizes(ctx, &d, to.Kind == RevWorktree && !reversed); err != nil {
			return FileDiff{}, err
		}
	}
	return d, nil
}

func (r *repo) FileDiffs(ctx context.Context, from, to Rev, opt DiffOptions, paths ...string) ([]FileDiff, error) {
	sides, _, _, err := diffSides(from, to)
	if err != nil {
		return nil, err
	}
	args := append([]string{"diff", "--no-color", "--full-index", "-U" + strconv.Itoa(contextLines(opt))}, diffFlags(opt)...)
	if len(paths) > 0 {
		args = append([]string{"--literal-pathspecs"}, args...)
	}
	out, err := r.read(ctx, append(append(append(args, sides...), "--"), paths...)...)
	if err != nil {
		return nil, err
	}
	var diffs []FileDiff
	for _, one := range splitDiffs(out) {
		d, err := parseDiff(one)
		if err != nil {
			return nil, err
		}
		if d.Path == "" {
			d.Path = diffPath(one)
			if err := diffNamesInside(d); err != nil {
				return nil, err
			}
		}
		diffs = append(diffs, d)
	}
	sort.Slice(diffs, func(i, j int) bool { return diffs[i].Path < diffs[j].Path })
	return diffs, nil
}

func splitDiffs(out string) []string {
	var files []string
	for {
		i := strings.Index(out, "\ndiff --git ")
		if i < 0 {
			break
		}
		files = append(files, out[:i+1])
		out = out[i+1:]
	}
	if strings.HasPrefix(out, "diff --git ") {
		files = append(files, out)
	}
	return files
}

func diffPath(one string) string {
	for _, l := range strings.Split(one, "\n") {
		if n, ok := strings.CutPrefix(l, "--- "); ok {
			if p, ok := strings.CutPrefix(headerName(n), "a/"); ok {
				return p
			}
		}
		if strings.HasPrefix(l, "@@") {
			break
		}
	}
	head, _, _ := strings.Cut(one, "\n")
	rest := strings.TrimPrefix(head, "diff --git ")
	if strings.HasPrefix(rest, `"`) {
		if i := quoteEnd(rest); i > 0 {
			return strings.TrimPrefix(unquoted(rest[:i]), "a/")
		}
	}
	rest = strings.TrimPrefix(rest, "a/")
	if n := len(rest); n > 3 && (n-3)%2 == 0 {
		half := (n - 3) / 2
		if rest[half:half+3] == " b/" && rest[:half] == rest[half+3:] {
			return rest[:half]
		}
	}
	return rest
}

func headerName(s string) string {
	if strings.HasPrefix(s, `"`) {
		return unquoted(strings.TrimSuffix(s, "\t"))
	}
	return strings.TrimSuffix(s, "\t")
}

func quoteEnd(s string) int {
	for i := 1; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '"':
			return i + 1
		}
	}
	return 0
}

func unquoted(s string) string {
	if len(s) < 2 || s[0] != '"' || quoteEnd(s) != len(s) {
		return s
	}
	s = s[1 : len(s)-1]
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 == len(s) {
			out = append(out, s[i])
			continue
		}
		i++
		if n := i + 3; n <= len(s) && s[i] >= '0' && s[i] <= '3' {
			if v, err := strconv.ParseUint(s[i:n], 8, 8); err == nil {
				out = append(out, byte(v))
				i = n - 1
				continue
			}
		}
		if at := strings.IndexByte(`abtnvfr`, s[i]); at >= 0 {
			out = append(out, "\a\b\t\n\v\f\r"[at])
			continue
		}
		out = append(out, s[i])
	}
	return string(out)
}

func quotedLine(p string) string {
	if !strings.HasPrefix(p, `"`) && !strings.ContainsAny(p, "\n\r") {
		return p
	}
	return `"` + strings.NewReplacer("\\", "\\\\", `"`, `\"`, "\n", `\n`, "\r", `\r`).Replace(p) + `"`
}

func contextLines(opt DiffOptions) int {
	if opt.Context <= 0 {
		return 3
	}
	return opt.Context
}

func (r *repo) inIndex(ctx context.Context, path string) bool {
	_, _, code, err := r.exit(ctx, "--literal-pathspecs", "ls-files", "--error-unmatch", "--", path)
	return err == nil && code == 0
}

func (r *repo) noIndex(ctx context.Context, path string, opt DiffOptions) (string, error) {
	out, stderr, code, err := r.exit(ctx, "diff", "--no-color", "--no-index", "--full-index", "-U"+strconv.Itoa(contextLines(opt)), "--", os.DevNull, path)
	if err != nil {
		return "", err
	}
	if code > 1 {
		return "", fmt.Errorf("git diff --no-index %s: %s", path, gitcmd.Said(stderr))
	}
	return out, nil
}

func (r *repo) sizes(ctx context.Context, d *FileDiff, disk bool) error {
	d.OldSize, d.NewSize = -1, -1
	var in strings.Builder
	for _, b := range []Oid{d.OldBlob, d.NewBlob} {
		if b != "" {
			in.WriteString(string(b) + "\n")
		}
	}
	if in.Len() > 0 {
		out, err := r.input(ctx, strings.NewReader(in.String()), nil, "cat-file", "--batch-check=%(objectname) %(objectsize)")
		if err != nil {
			return err
		}
		for _, l := range lines(out) {
			oid, size, _ := strings.Cut(l, " ")
			n, err := strconv.ParseInt(size, 10, 64)
			if err != nil {
				continue
			}
			if Oid(oid) == d.OldBlob {
				d.OldSize = n
			}
			if Oid(oid) == d.NewBlob {
				d.NewSize = n
			}
		}
	}
	if d.NewSize < 0 && disk {
		if st, err := r.fsys.Stat(r.abs(d.Path)); err == nil {
			d.NewSize = st.Size()
		}
	}
	return nil
}

func parseDiff(out string) (FileDiff, error) {
	var d FileDiff
	var cur *Hunk
	oldNo, newNo := 0, 0
	for _, l := range strings.Split(out, "\n") {
		switch {
		case strings.HasPrefix(l, "diff --git "):
			cur = nil
		case cur == nil && strings.HasPrefix(l, "Binary files "):
			d.Binary = true
		case cur == nil && strings.HasPrefix(l, "index "):
			if from, to, ok := strings.Cut(strings.Fields(strings.TrimPrefix(l, "index "))[0], ".."); ok {
				d.OldBlob, d.NewBlob = oidOf(from), oidOf(to)
			}
		case cur == nil && strings.HasPrefix(l, "rename from "):
			d.OldPath = unquoted(strings.TrimPrefix(l, "rename from "))
		case cur == nil && strings.HasPrefix(l, "rename to "):
			d.Path = unquoted(strings.TrimPrefix(l, "rename to "))
		case cur == nil && strings.HasPrefix(l, "+++ "):
			if p := headerName(strings.TrimPrefix(l, "+++ ")); strings.HasPrefix(p, "b/") && d.Path == "" {
				d.Path = p[2:]
			}
		case strings.HasPrefix(l, "@@ "):
			h, err := parseHunkHeader(l)
			if err != nil {
				return d, err
			}
			d.Hunks = append(d.Hunks, h)
			cur = &d.Hunks[len(d.Hunks)-1]
			oldNo, newNo = h.OldStart, h.NewStart
			if err := diffNamesInside(d); err != nil {
				return d, err
			}
		case cur != nil && strings.HasPrefix(l, `\ `):
			if n := len(cur.Lines); n > 0 {
				cur.Lines[n-1].NoNewline = true
			}
		case cur != nil && len(l) > 0:
			switch l[0] {
			case ' ':
				cur.Lines = append(cur.Lines, Line{Kind: Context, Text: l[1:], OldNo: oldNo, NewNo: newNo})
				oldNo++
				newNo++
			case '-':
				cur.Lines = append(cur.Lines, Line{Kind: Del, Text: l[1:], OldNo: oldNo})
				oldNo++
			case '+':
				cur.Lines = append(cur.Lines, Line{Kind: Add, Text: l[1:], NewNo: newNo})
				newNo++
			}
		}
	}
	return d, diffNamesInside(d)
}

func diffNamesInside(d FileDiff) error {
	for _, p := range []string{d.Path, d.OldPath} {
		if p != "" && !InsidePath(p) {
			return outsideErr(p)
		}
	}
	return nil
}

func parseHunkHeader(l string) (Hunk, error) {
	rest := strings.TrimPrefix(l, "@@ ")
	i := strings.Index(rest, " @@")
	if i < 0 {
		return Hunk{}, fmt.Errorf("bad hunk header %q", l)
	}
	ranges := strings.Fields(rest[:i])
	if len(ranges) != 2 {
		return Hunk{}, fmt.Errorf("bad hunk header %q", l)
	}
	var h Hunk
	var err error
	if h.OldStart, h.OldLines, err = parseRange(ranges[0], '-'); err != nil {
		return Hunk{}, fmt.Errorf("bad hunk header %q: %w", l, err)
	}
	if h.NewStart, h.NewLines, err = parseRange(ranges[1], '+'); err != nil {
		return Hunk{}, fmt.Errorf("bad hunk header %q: %w", l, err)
	}
	h.Header = strings.TrimSpace(rest[i+3:])
	return h, nil
}

func parseRange(s string, sign byte) (start, count int, err error) {
	if len(s) == 0 || s[0] != sign {
		return 0, 0, fmt.Errorf("missing %c", sign)
	}
	s = s[1:]
	count = 1
	if j := strings.IndexByte(s, ','); j >= 0 {
		if count, err = strconv.Atoi(s[j+1:]); err != nil {
			return 0, 0, err
		}
		s = s[:j]
	}
	start, err = strconv.Atoi(s)
	return start, count, err
}

func (r *repo) Blobs(ctx context.Context, at Rev, paths ...string) (map[string]Blob, error) {
	blobs := make(map[string]Blob, len(paths))
	for _, p := range paths {
		blobs[p] = Blob{}
	}
	if len(paths) == 0 {
		return blobs, nil
	}
	switch at.Kind {
	case RevCommit:
		if at.Oid == "" {
			return nil, fmt.Errorf("blobs of no commit: %w", ErrNotFound)
		}
		out, err := r.read(ctx, append([]string{"--literal-pathspecs", "ls-tree", "-z", "-l", "--full-tree", "--end-of-options", string(at.Oid), "--"}, paths...)...)
		if err != nil {
			return nil, err
		}
		for _, rec := range strings.Split(out, "\x00") {
			meta, p, ok := strings.Cut(rec, "\t")
			f := strings.Fields(meta)
			if !ok || len(f) < 4 {
				continue
			}
			if _, asked := blobs[p]; asked {
				size, _ := strconv.ParseInt(f[3], 10, 64)
				blobs[p] = Blob{Oid: Oid(f[2]), Mode: mode(f[0]), Size: size}
			}
		}
	case RevIndex:
		out, err := r.read(ctx, append([]string{"--literal-pathspecs", "ls-files", "-z", "--cached", "--format=%(objectmode) %(objectname) %(objectsize) %(path)", "--"}, paths...)...)
		if err != nil {
			return nil, err
		}
		for _, rec := range strings.Split(out, "\x00") {
			f := strings.SplitN(rec, " ", 4)
			if len(f) < 4 {
				continue
			}
			if _, asked := blobs[f[3]]; asked {
				size, _ := strconv.ParseInt(f[2], 10, 64)
				blobs[f[3]] = Blob{Oid: Oid(f[1]), Mode: mode(f[0]), Size: size}
			}
		}
	case RevWorktree:
		return r.diskBlobs(ctx, paths, false)
	}
	return blobs, nil
}

func (r *repo) diskBlobs(ctx context.Context, paths []string, write bool) (map[string]Blob, error) {
	blobs := make(map[string]Blob, len(paths))
	var regular []string
	for _, p := range paths {
		st, err := r.fsys.Lstat(r.abs(p))
		switch {
		case errors.Is(err, fs.ErrNotExist):
			blobs[p] = Blob{}
		case err != nil:
			return nil, err
		case st.Mode()&os.ModeSymlink != 0:
			target, err := r.fsys.Readlink(r.abs(p))
			if err != nil {
				return nil, err
			}
			b := Blob{Mode: 0o120000, Size: int64(len(target))}
			if write {
				oids, err := r.Write(ctx, []byte(target))
				if err != nil {
					return nil, err
				}
				b.Oid = oids[0]
			} else {
				b.Oid = r.hashBlob([]byte(target))
			}
			blobs[p] = b
		case st.IsDir():
			blobs[p] = Blob{}
		default:
			regular = append(regular, p)
			blobs[p] = Blob{Mode: diskMode(r.fsys, r.abs(p)), Size: st.Size()}
		}
	}
	if len(regular) == 0 {
		return blobs, nil
	}
	args := []string{"hash-object", "--stdin-paths"}
	if write {
		args = []string{"hash-object", "-w", "--stdin-paths"}
	}
	var in strings.Builder
	for _, p := range regular {
		in.WriteString(quotedLine(p) + "\n")
	}
	out, err := r.input(ctx, strings.NewReader(in.String()), nil, args...)
	if err != nil {
		return nil, err
	}
	oids := strings.Fields(out)
	if len(oids) != len(regular) {
		return nil, fmt.Errorf("git hash-object: %d blobs for %d files", len(oids), len(regular))
	}
	for i, p := range regular {
		b := blobs[p]
		b.Oid = Oid(oids[i])
		blobs[p] = b
	}
	return blobs, nil
}

func (r *repo) hashBlob(data []byte) Oid {
	var h hash.Hash = sha1.New()
	if r.format == "sha256" {
		h = sha256.New()
	}
	fmt.Fprintf(h, "blob %d\x00", len(data))
	h.Write(data)
	return Oid(hex.EncodeToString(h.Sum(nil)))
}

func (r *repo) Read(ctx context.Context, limit int, oids ...Oid) (map[Oid][]byte, error) {
	got := make(map[Oid][]byte, len(oids))
	if len(oids) == 0 {
		return got, nil
	}
	var in strings.Builder
	for _, o := range oids {
		in.WriteString(string(o) + "\n")
	}
	out, err := r.input(ctx, strings.NewReader(in.String()), nil, "cat-file", "--batch")
	if err != nil {
		return nil, err
	}
	rest := out
	for _, o := range oids {
		head, after, ok := strings.Cut(rest, "\n")
		if !ok {
			return nil, fmt.Errorf("git cat-file: the answer for %s is cut short", o)
		}
		f := strings.Fields(head)
		if len(f) == 2 && f[1] == "missing" || len(f) < 3 {
			return nil, fmt.Errorf("blob %s: %w", o, ErrNotFound)
		}
		size, err := strconv.Atoi(f[2])
		if err != nil || size+1 > len(after) {
			return nil, fmt.Errorf("git cat-file: the answer for %s is cut short", o)
		}
		data := []byte(after[:size])
		if limit > 0 && len(data) > limit {
			data = data[:limit]
		}
		got[o] = data
		rest = after[size+1:]
	}
	return got, nil
}

func (r *repo) Contents(ctx context.Context, at Rev, paths ...string) (map[string][]byte, error) {
	got := make(map[string][]byte, len(paths))
	if len(paths) == 0 {
		return got, nil
	}
	var prefix string
	switch at.Kind {
	case RevCommit:
		if at.Oid == "" {
			return nil, fmt.Errorf("contents of no commit: %w", ErrNotFound)
		}
		prefix = string(at.Oid) + ":"
	case RevIndex:
		prefix = ":"
	default:
		return nil, fmt.Errorf("contents of the disk: read the files")
	}
	var in strings.Builder
	var asked []string
	for _, p := range paths {
		if strings.ContainsAny(p, "\n") {
			continue
		}
		in.WriteString(prefix + p + "\n")
		asked = append(asked, p)
	}
	out, err := r.input(ctx, strings.NewReader(in.String()), nil, "cat-file", "--batch")
	if err != nil {
		return nil, err
	}
	rest := out
	for _, p := range asked {
		head, after, ok := strings.Cut(rest, "\n")
		if !ok {
			return nil, fmt.Errorf("git cat-file: the answer for %s is cut short", p)
		}
		f := strings.Fields(head)
		if len(f) < 3 || f[len(f)-1] == "missing" || f[len(f)-1] == "ambiguous" {
			rest = after
			continue
		}
		size, err := strconv.Atoi(f[2])
		if err != nil || size+1 > len(after) {
			return nil, fmt.Errorf("git cat-file: the answer for %s is cut short", p)
		}
		if f[1] == "blob" {
			got[p] = []byte(after[:size])
		}
		rest = after[size+1:]
	}
	if len(got) == 0 && at == AtHead && !r.hasHead(ctx) {
		return nil, fmt.Errorf("HEAD: %w", ErrNoCommits)
	}
	return got, nil
}

func (r *repo) hasHead(ctx context.Context) bool {
	h, err := r.Resolve(ctx, "HEAD")
	return err == nil && h["HEAD"] != ""
}

func (r *repo) Tracked(ctx context.Context, pathspecs ...string) ([]string, error) {
	out, err := r.read(ctx, append([]string{"ls-files", "-z", "--"}, pathspecs...)...)
	if err != nil {
		return nil, err
	}
	return parseTracked(out), nil
}

func (r *repo) Names(ctx context.Context, from, to Oid, filter string) ([]string, error) {
	out, err := r.read(ctx, "diff", "--name-only", "--no-renames", "--no-ext-diff", "--no-textconv", "-z", "--diff-filter="+filter, "--end-of-options", string(from), string(to), "--")
	if err != nil {
		return nil, err
	}
	return parseTracked(out), nil
}

func (r *repo) AddedIn(ctx context.Context, base, head Oid) ([]string, error) {
	out, err := r.read(ctx, "log", "--no-renames", "--no-ext-diff", "--diff-filter=A", "--name-only", "--format=", "-z", "--end-of-options", string(base)+".."+string(head), "--")
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var paths []string
	for _, p := range strings.Split(out, "\x00") {
		p = strings.TrimLeft(p, "\n")
		if p != "" && InsidePath(p) && !seen[p] {
			seen[p] = true
			paths = append(paths, p)
		}
	}
	sort.Strings(paths)
	return paths, nil
}

const ignoredAtChunk = 500

func (r *repo) IgnoredAt(ctx context.Context, at Oid, paths ...string) ([]string, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	exact := map[string]bool{}
	for _, p := range paths {
		exact[p] = true
	}
	var folders []string
	seen := map[string]bool{}
	for _, p := range paths {
		for d := path.Dir(p); d != "." && d != "/" && !seen[d]; d = path.Dir(d) {
			seen[d] = true
			if !exact[d] {
				folders = append(folders, d)
			}
		}
	}
	sort.Strings(folders)
	var leading []string
	trees := map[string]bool{}
	for rest := folders; len(rest) > 0; {
		n := min(len(rest), ignoredAtChunk)
		out, err := r.read(ctx, append([]string{"--literal-pathspecs", "ls-tree", "-z", "-d", "--name-only", "--end-of-options", string(at), "--"}, rest[:n]...)...)
		if err != nil {
			return nil, err
		}
		for _, d := range strings.Split(out, "\x00") {
			trees[d] = true
		}
		rest = rest[n:]
	}
	for _, d := range folders {
		if !trees[d] {
			leading = append(leading, d)
		}
	}
	asked := append(append([]string{}, paths...), leading...)
	isLeading := map[string]bool{}
	for _, d := range leading {
		isLeading[d] = true
	}
	found := map[string]bool{}
	for len(asked) > 0 {
		n := min(len(asked), ignoredAtChunk)
		out, err := r.read(ctx, append([]string{"--literal-pathspecs", "ls-files", "-z", "--others", "--ignored", "--exclude-standard", "--"}, asked[:n]...)...)
		if err != nil {
			return nil, err
		}
		asked = asked[n:]
		for _, f := range parseTracked(out) {
			if inTheWayOf(f, exact, isLeading) {
				found[f] = true
			}
		}
	}
	return sortedSet(found), nil
}

func inTheWayOf(f string, exact, leading map[string]bool) bool {
	if exact[f] || leading[f] {
		return true
	}
	for d := path.Dir(f); d != "." && d != "/"; d = path.Dir(d) {
		if exact[d] {
			return true
		}
	}
	return false
}

func sortedSet(m map[string]bool) []string {
	if len(m) == 0 {
		return nil
	}
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func parseTracked(out string) []string {
	var paths []string
	for _, p := range strings.Split(out, "\x00") {
		if p != "" && InsidePath(p) && (len(paths) == 0 || paths[len(paths)-1] != p) {
			paths = append(paths, p)
		}
	}
	return paths
}

func (r *repo) Attributes(ctx context.Context, names []string, paths ...string) (map[string]map[string]string, error) {
	attrs := map[string]map[string]string{}
	if len(names) == 0 || len(paths) == 0 {
		return attrs, nil
	}
	args := append(append([]string{"check-attr", "-z"}, names...), "--")
	out, err := r.read(ctx, append(args, paths...)...)
	if err != nil {
		return nil, err
	}
	f := strings.Split(out, "\x00")
	for i := 0; i+2 < len(f); i += 3 {
		path, name, value := f[i], f[i+1], f[i+2]
		if value == "unspecified" {
			continue
		}
		if attrs[path] == nil {
			attrs[path] = map[string]string{}
		}
		attrs[path][name] = value
	}
	return attrs, nil
}

const headMost = 8192

func (r *repo) tellPrograms(fl []FileChange, idx []int, at map[int]time.Time, seen *Programs) {
	seen.mu.Lock()
	defer seen.mu.Unlock()
	kept := map[string]program{}
	var ask []int
	for _, i := range idx {
		f := &fl[i]
		if f.NewMode != 0o100755 {
			continue
		}
		p, ok := seen.byPath[f.Path]
		if ok && p.size == f.Size && p.at.Equal(at[i]) {
			f.Binary, kept[f.Path] = p.binary, p
			continue
		}
		ask = append(ask, i)
	}
	for k, rd := range r.heads(fl, ask) {
		if rd.Err != nil {
			continue
		}
		f := &fl[ask[k]]
		f.Binary = f.Size > bigFileThreshold || bytes.IndexByte(rd.Data, 0) >= 0
		if !at[ask[k]].IsZero() {
			kept[f.Path] = program{size: f.Size, at: at[ask[k]], binary: f.Binary}
		}
	}
	seen.byPath = kept
}

func (r *repo) heads(fl []FileChange, idx []int) []files.Read {
	if len(idx) == 0 {
		return nil
	}
	if hr, ok := r.fsys.(files.HeadReader); ok {
		names := make([]string, len(idx))
		for k, i := range idx {
			names[k] = r.abs(fl[i].Path)
		}
		if reads, ok := hr.ReadHeads(names, headMost); ok {
			return reads
		}
	}
	reads := make([]files.Read, len(idx))
	for k, i := range idx {
		reads[k].Data, reads[k].Err = head(r.fsys, r.top, fl[i].Path)
	}
	return reads
}

func head(fsys files.FS, top, name string) ([]byte, error) {
	f, err := files.OpenUnder(fsys, top, name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, headMost))
}

const manyMost = 8 << 20

func (r *repo) readTogether(fl []FileChange, idx []int) map[int]bool {
	reads := r.many(fl, idx, manyMost)
	done := map[int]bool{}
	for k, rd := range reads {
		if rd.Err != nil || rd.TooLarge || rd.Info == nil || !rd.Info.Mode().IsRegular() {
			continue
		}
		f := &fl[idx[k]]
		f.Added, f.Binary = countBytes(rd.Data)
		if f.Kind == Untracked {
			f.NewMode, f.Size = modeOf(rd.Info), rd.Info.Size()
		}
		done[idx[k]] = true
	}
	return done
}

func (r *repo) modesTogether(fl []FileChange, idx []int) map[int]time.Time {
	var need []int
	known := map[int]time.Time{}
	for _, i := range idx {
		if fl[i].NewMode != 0 {
			known[i] = time.Time{}
			continue
		}
		need = append(need, i)
	}
	for k, rd := range r.many(fl, need, 1) {
		if rd.Info == nil || rd.Err != nil && rd.Info.Mode()&os.ModeSymlink == 0 {
			continue
		}
		f := &fl[need[k]]
		f.NewMode, f.Size = modeOf(rd.Info), rd.Info.Size()
		known[need[k]] = rd.Info.ModTime()
	}
	return known
}

func (r *repo) many(fl []FileChange, idx []int, most int64) []files.Read {
	mr, ok := r.fsys.(files.ManyReader)
	if !ok || len(idx) == 0 {
		return nil
	}
	names := make([]string, len(idx))
	for k, i := range idx {
		names[k] = r.abs(fl[i].Path)
	}
	reads, ok := mr.ReadMany(names, most)
	if !ok {
		return nil
	}
	return reads
}

func modeOf(fi os.FileInfo) Mode {
	switch {
	case fi.Mode()&os.ModeSymlink != 0:
		return 0o120000
	case fi.Mode()&0o111 != 0:
		return 0o100755
	}
	return 0o100644
}

func countBytes(data []byte) (int, bool) {
	if bytes.IndexByte(data[:min(len(data), 8192)], 0) >= 0 {
		return 0, true
	}
	n := bytes.Count(data, []byte("\n"))
	if len(data) > 0 && data[len(data)-1] != '\n' {
		n++
	}
	return n, false
}

func (r *repo) HiddenFromStatus(ctx context.Context) ([]string, error) {
	out, err := r.read(ctx, "ls-files", "-z", "-v")
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, l := range strings.Split(out, "\x00") {
		tag, p, ok := strings.Cut(l, " ")
		if !ok || len(tag) != 1 || !InsidePath(p) {
			continue
		}
		if c := tag[0]; c == 'S' || c >= 'a' && c <= 'z' {
			paths = append(paths, p)
		}
	}
	return paths, nil
}

func JoinInside(dir, p string) (string, error) {
	if !InsidePath(filepath.ToSlash(p)) {
		return "", fmt.Errorf("%q is no path inside %s: %w", p, dir, fs.ErrPermission)
	}
	return filepath.Join(dir, filepath.FromSlash(p)), nil
}

func (r *repo) Ignored(ctx context.Context) ([]string, error) {
	out, err := r.read(ctx, "ls-files", "-z", "--others", "--ignored", "--exclude-standard", "--directory")
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, p := range strings.Split(out, "\x00") {
		if p != "" && InsidePath(strings.TrimSuffix(p, "/")) {
			paths = append(paths, p)
		}
	}
	return paths, nil
}

func (r *repo) Submodules(ctx context.Context) ([]string, error) {
	out, err := r.read(ctx, "ls-files", "-z", "--stage")
	if err != nil {
		return nil, err
	}
	var subs []string
	for _, l := range strings.Split(out, "\x00") {
		meta, p, ok := strings.Cut(l, "\t")
		if !ok || !strings.HasPrefix(meta, "160000 ") || !InsidePath(p) || slices.Contains(subs, p) {
			continue
		}
		subs = append(subs, p)
	}
	return subs, nil
}
