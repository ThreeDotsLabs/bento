package gitdiff

import (
	"cmp"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/git"
)

type Kind string

const (
	Modified  Kind = "M"
	Added     Kind = "A"
	Deleted   Kind = "D"
	Renamed   Kind = "R"
	Untracked Kind = "?"
	Unmerged  Kind = "U"
)

type File struct {
	Path             string
	OldPath          string
	Kind             Kind
	Staged           bool
	Unstaged         bool
	Binary           bool
	WhitespaceOnly   bool
	Added            int
	Deleted          int
	OldMode, NewMode string
	Blob             string
	Size             int64
}

const (
	ModeSymlink    = "120000"
	ModeExecutable = "100755"
	ModeGitlink    = "160000"
)

type Changes struct {
	Files        []File
	Open         Unfinished
	Base         map[string]string
	Head, Branch string
}

func Status(ctx context.Context, r git.Changes) (Changes, error) {
	st, err := r.Status(ctx, git.StatusOptions{Untracked: true, Lines: true})
	if err != nil {
		return Changes{}, err
	}
	return changesOf(st), nil
}

func changesOf(st git.Status) Changes {
	ch := Changes{Files: make([]File, 0, len(st.Files)), Open: openOf(st.Head.Open), Head: string(st.Head.Oid), Branch: st.Head.Branch}
	for _, c := range st.Files {
		ch.Files = append(ch.Files, fileOf(c))
		if c.Kind != git.Unmerged && c.Kind != git.Untracked && c.OldBlob != "" {
			if ch.Base == nil {
				ch.Base = map[string]string{}
			}
			ch.Base[c.Path] = string(c.OldBlob)
		}
	}
	sort.Slice(ch.Files, func(i, j int) bool { return ch.Files[i].Path < ch.Files[j].Path })
	return ch
}

var readBufs = sync.Pool{New: func() any { b := make([]byte, 64<<10); return &b }}

type Side int

const (
	AgainstHead Side = iota
	Staged
	Unstaged
)

type LineKind int

const (
	Context LineKind = iota
	Removed
	AddedLine
)

type Line struct {
	Kind      LineKind
	Text      string
	OldNo     int
	NewNo     int
	NoNewline bool
}

type Hunk struct {
	ID       string
	Header   string
	OldStart int
	OldLines int
	NewStart int
	NewLines int
	Lines    []Line
}

type FileDiff struct {
	Path             string
	OldPath          string
	Binary           bool
	Hunks            []Hunk
	OldBlob, NewBlob string
	OldSize, NewSize int64
}

func Diff(ctx context.Context, r git.Changes, path string, side Side) (FileDiff, error) {
	from, to := git.AtHead, git.Worktree
	switch side {
	case Staged:
		to = git.Index
	case Unstaged:
		from = git.Index
	}
	d, err := r.FileDiff(ctx, from, to, path, git.DiffOptions{Renames: true})
	if from == git.AtHead && errors.Is(err, git.ErrNoCommits) {
		d, err = r.FileDiff(ctx, beforeFirst, to, path, git.DiffOptions{Renames: true})
	}
	if err != nil {
		return FileDiff{}, err
	}
	return fileDiffOf(d), nil
}

func hunkID(h Hunk) string {
	sum := sha1.New()
	for _, l := range h.Lines {
		sum.Write([]byte{byte('0' + l.Kind)})
		sum.Write([]byte(l.Text))
		sum.Write([]byte{'\n'})
	}
	return hex.EncodeToString(sum.Sum(nil))[:16]
}

var beforeFirst = git.Commit(emptyTree)

func againstHead(ctx context.Context, r git.Changes, paths ...string) ([]git.FileDiff, error) {
	diffs, err := r.FileDiffs(ctx, git.AtHead, git.Worktree, git.DiffOptions{Renames: true}, paths...)
	if errors.Is(err, git.ErrNoCommits) {
		return r.FileDiffs(ctx, beforeFirst, git.Worktree, git.DiffOptions{Renames: true}, paths...)
	}
	return diffs, err
}

func Diffs(ctx context.Context, r git.Changes, paths []string) (map[string]FileDiff, error) {
	out := make(map[string]FileDiff, len(paths))
	if len(paths) == 0 {
		return out, nil
	}
	all, err := againstHead(ctx, r, paths...)
	if err != nil {
		return nil, err
	}
	for _, d := range all {
		out[d.Path] = fileDiffOf(d)
	}
	for _, p := range paths {
		if _, ok := out[p]; ok {
			continue
		}
		d, err := Diff(ctx, r, p, AgainstHead)
		if err != nil {
			return nil, err
		}
		out[p] = d
	}
	return out, nil
}

type FileSelection struct {
	All   bool
	Hunks map[string]bool
	Blob  string
	Mode  string
	Gone  bool
}

func (f FileSelection) pinned() bool { return f.Blob != "" || f.Gone }

type Selection map[string]FileSelection

func Stage(ctx context.Context, r git.Repo, sel Selection) error {
	if len(sel) == 0 {
		return errors.New("nothing selected")
	}
	head, err := r.Head(ctx)
	if err != nil {
		return err
	}
	if open := openOf(head.Open); open != "" {
		return OpenError{What: open}
	}
	paths := make([]string, 0, len(sel))
	for path := range sel {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	staged := make([]git.Staged, 0, len(sel))
	for _, path := range paths {
		fs := sel[path]
		switch {
		case fs.pinned():
			staged = append(staged, git.Staged{Path: path, Blob: git.Oid(fs.Blob), Mode: modeOfString(cmp.Or(fs.Mode, "100644"))})
		case fs.All || len(fs.Hunks) == 0:
			staged = append(staged, git.Staged{Path: path, Whole: true})
		default:
			pin, err := PinHunks(ctx, r, path, fs.Hunks)
			if err != nil {
				return err
			}
			staged = append(staged, git.Staged{Path: path, Blob: git.Oid(pin.Blob), Mode: modeOfString(pin.Mode)})
		}
	}
	return r.Stage(ctx, staged)
}

type HunkGoneError struct{ Path, Hunk string }

func (e HunkGoneError) Error() string {
	return fmt.Sprintf("%s changed since its hunk %s was chosen: it is no longer in the file", e.Path, e.Hunk)
}

func Head(ctx context.Context, r git.Facts) (string, error) {
	h, err := r.Head(ctx)
	if err != nil {
		return "", err
	}
	if h.Oid == "" {
		return "", fmt.Errorf("HEAD: %w", git.ErrNoCommits)
	}
	return string(h.Oid), nil
}

func LastCommit(ctx context.Context, r git.History) (message, parent string, err error) {
	log, err := r.Log(ctx, git.LogQuery{Limit: 1})
	if err != nil || len(log) == 0 {
		return "", "", err
	}
	if len(log[0].Parents) > 0 {
		parent = string(log[0].Parents[0])
	}
	return log[0].Message, parent, nil
}

type AheadInfo struct {
	Upstream string
	Subjects []string
}

func Track(ctx context.Context, r git.Staging, paths []string) error {
	return r.Track(ctx, paths...)
}

func Untrack(ctx context.Context, r git.Staging, paths []string) error {
	return r.Untrack(ctx, paths...)
}

func Ignore(fsys files.FS, ctx context.Context, r git.Facts, path string) error {
	line, err := git.IgnorePattern(path)
	if err != nil {
		return err
	}
	p, err := r.Paths(ctx)
	if err != nil {
		return err
	}
	root, err := fencedRoot(fsys, p.Top)
	if err != nil {
		return err
	}
	defer root.Close()
	return git.AppendIgnore(root, ".gitignore", "/"+line)
}

func Exclude(fsys files.FS, ctx context.Context, r git.Facts, path string) error {
	line, err := git.IgnorePattern(path)
	if err != nil {
		return err
	}
	p, err := r.Paths(ctx)
	if err != nil {
		return err
	}
	return git.Exclude(fsys, p, "/"+line)
}

func join(args []string) string {
	parts := make([]string, len(args))
	for i, a := range args {
		if a != "" && !strings.ContainsAny(a, " '\"$`\\!*?[]{}()<>|&;#~") {
			parts[i] = a
			continue
		}
		parts[i] = "'" + strings.ReplaceAll(a, "'", `'\''`) + "'"
	}
	return strings.Join(parts, " ")
}

type PathHistory struct {
	Commits    int
	Authors    int
	Last, Prev time.Time
}

func History(ctx context.Context, r git.Repo, since time.Time) (map[string]PathHistory, error) {
	head, headErr := Head(ctx, r)
	return history(ctx, r, head, headErr, since)
}

func HistoryAt(ctx context.Context, r git.Repo, head string, since time.Time) (map[string]PathHistory, error) {
	var headErr error
	if head == "" {
		headErr = fmt.Errorf("HEAD: %w", git.ErrNoCommits)
	}
	return history(ctx, r, head, headErr, since)
}

func history(ctx context.Context, r git.Repo, head string, headErr error, since time.Time) (map[string]PathHistory, error) {
	day := time.Date(since.Year(), since.Month(), since.Day(), 0, 0, 0, 0, since.Location())
	key := head + " " + day.Format("2006-01-02")
	if headErr == nil {
		if hist, ok := histories.get(key); ok {
			return hist, nil
		}
	}
	changed, err := r.Changed(ctx, day)
	if err != nil {
		if errors.Is(err, git.ErrNoCommits) {
			return map[string]PathHistory{}, nil
		}
		return nil, err
	}
	hist := historyOf(changed)
	if headErr == nil {
		histories.put(key, hist)
	}
	return hist, nil
}

func historyOf(changed map[string]git.PathHistory) map[string]PathHistory {
	hist := make(map[string]PathHistory, len(changed))
	for p, h := range changed {
		hist[pathName(p)] = PathHistory{Commits: h.Commits, Authors: h.Authors, Last: h.Last, Prev: h.Previous}
	}
	return hist
}

const historiesKept = 8

var histories historyCache

type historyCache struct {
	mu   sync.Mutex
	keys []string
	maps []map[string]PathHistory
}

func (c *historyCache) get(key string) (map[string]PathHistory, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for i, k := range c.keys {
		if k == key {
			return c.maps[i], true
		}
	}
	return nil, false
}

func (c *historyCache) put(key string, hist map[string]PathHistory) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.keys) == historiesKept {
		c.keys, c.maps = append(c.keys[:0], c.keys[1:]...), append(c.maps[:0], c.maps[1:]...)
	}
	c.keys, c.maps = append(c.keys, key), append(c.maps, hist)
}

var pathNames = struct {
	mu    sync.Mutex
	names map[string]string
}{names: map[string]string{}}

const pathNamesMax = 1 << 20

func pathName(p string) string {
	pathNames.mu.Lock()
	defer pathNames.mu.Unlock()
	if name, ok := pathNames.names[p]; ok {
		return name
	}
	if len(pathNames.names) >= pathNamesMax {
		clear(pathNames.names)
	}
	name := strings.Clone(p)
	pathNames.names[name] = name
	return name
}

func LastChange(ctx context.Context, r git.History, path string) (time.Time, bool) {
	log, err := r.Log(ctx, git.LogQuery{Paths: []string{path}, Limit: 1})
	if err != nil || len(log) == 0 {
		return time.Time{}, false
	}
	return log[0].Committer.When, true
}

func DiffHashes(fsys files.FS, ctx context.Context, r git.Changes, dir string, ch Changes) (map[string]string, error) {
	diffs, err := againstHead(ctx, r)
	if err != nil {
		return nil, err
	}
	hashes := hashDiffs(diffs)
	for _, f := range ch.Files {
		if f.Kind != Untracked {
			continue
		}
		if h := hashFile(fsys, dir, f.Path); h != "" {
			hashes[f.Path] = h
		}
	}
	return hashes, nil
}

func hashFile(fsys files.FS, dir, rel string) string {
	f, err := files.OpenUnder(fsys, dir, rel)
	if err != nil {
		return ""
	}
	defer f.Close()
	buf := readBufs.Get().(*[]byte)
	defer readBufs.Put(buf)
	sum := sha1.New()
	if n, err := io.CopyBuffer(sum, io.LimitReader(f, MaxShownFile+1), *buf); err != nil || n > MaxShownFile {
		return ""
	}
	return hex.EncodeToString(sum.Sum(nil))[:16]
}

func HunkHash(d FileDiff) string {
	sum := sha1.New()
	for _, h := range d.Hunks {
		for _, l := range h.Lines {
			switch l.Kind {
			case Context:
				sum.Write([]byte{' '})
			case Removed:
				sum.Write([]byte{'-'})
			case AddedLine:
				sum.Write([]byte{'+'})
			}
			sum.Write([]byte(l.Text))
			sum.Write([]byte{'\n'})
		}
	}
	return hex.EncodeToString(sum.Sum(nil))[:16]
}
