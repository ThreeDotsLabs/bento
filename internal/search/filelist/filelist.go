package filelist

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/ThreeDotsLabs/bento/internal/adapters/gitcmd"
	"github.com/ThreeDotsLabs/bento/internal/adapters/spawn"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/git"
)

type Change struct {
	Path    string
	Removed bool
}

type List struct {
	fsys   files.FS
	root   string
	folder bool
	snap   atomic.Pointer[snapshot]

	mu      sync.Mutex
	running *refresh
	replay  []Change
	loaded  map[string]bool

	treeOnce sync.Once
	tree     *Tree
}

type snapshot struct {
	paths     []string
	untracked map[string]bool
	ignored   []string
	empty     []string
	version   uint64
	truncated bool
}

type refresh struct {
	done chan struct{}
	err  error
}

func New(fsys files.FS, root string) *List {
	l := &List{fsys: fsys, root: root}
	l.snap.Store(&snapshot{untracked: map[string]bool{}})
	return l
}

func (l *List) Root() string { return l.root }

func (l *List) Paths() []string { return l.snap.Load().paths }

func (l *List) Untracked(path string) bool { return l.snap.Load().untracked[path] }

func (l *List) EmptyDirs() []string { return l.snap.Load().empty }

func (l *List) Version() uint64 { return l.snap.Load().version }

func (l *List) Refresh(ctx context.Context) error {
	l.mu.Lock()
	if r := l.running; r != nil {
		l.mu.Unlock()
		select {
		case <-r.done:
			return r.err
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	r := &refresh{done: make(chan struct{})}
	l.running = r
	l.mu.Unlock()

	var paths, ignored, empty []string
	var untracked map[string]bool
	var full bool
	var err error
	if l.folder {
		paths, empty, full, err = l.walk(ctx)
		untracked = map[string]bool{}
	} else {
		paths, untracked, ignored, empty, err = l.read(ctx)
	}

	l.mu.Lock()
	if err == nil {
		l.publish(paths, untracked, l.withLoaded(ignored), empty, full)
	}
	replay := l.replay
	l.replay = nil
	l.running = nil
	l.mu.Unlock()
	if err == nil && len(replay) > 0 {
		l.Apply(replay)
	}
	r.err = err
	close(r.done)
	return err
}

func (l *List) read(ctx context.Context) ([]string, map[string]bool, []string, []string, error) {
	var tracked, others, ignored, dirs []byte
	var errTracked, errIgnored, errDirs error
	var wg sync.WaitGroup
	wg.Add(3)
	crash.Go("listing tracked files", func() {
		defer wg.Done()
		tracked, errTracked = l.git(ctx, nil, "ls-files", "-z", "--cached")
	})
	crash.Go("listing ignored files", func() {
		defer wg.Done()
		ignored, errIgnored = l.git(ctx, nil, "ls-files", "-z", "--others", "--ignored", "--exclude-standard", "--directory")
	})
	crash.Go("listing untracked directories", func() {
		defer wg.Done()
		dirs, errDirs = l.git(ctx, nil, "ls-files", "-z", "--others", "--exclude-standard", "--directory")
	})
	others, errOthers := l.git(ctx, nil, "ls-files", "-z", "--others", "--exclude-standard")
	wg.Wait()
	if err := errors.Join(errTracked, errOthers, errIgnored, errDirs); err != nil {
		return nil, nil, nil, nil, err
	}

	paths := split(tracked)
	untracked := map[string]bool{}
	for _, p := range split(others) {
		untracked[p] = true
		paths = append(paths, p)
	}
	slices.Sort(paths)
	paths = slices.Compact(paths)
	ign := foldIgnored(split(ignored))
	return paths, untracked, ign, l.emptyDirs(split(dirs), untracked, ign), nil
}

func split(out []byte) []string {
	var paths []string
	for p := range bytes.SplitSeq(out, []byte{0}) {
		if len(p) > 0 && git.InsidePath(strings.TrimSuffix(string(p), "/")) {
			paths = append(paths, string(p))
		}
	}
	return paths
}

func (l *List) git(ctx context.Context, stdin []byte, args ...string) ([]byte, error) {
	cmd := gitcmd.Spawn(l.fsys, l.root, args...)
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	out, stderr, err := cmd.OutputContext(ctx)
	if err != nil {
		return out, fmt.Errorf("git %s in %s: %w: %s", strings.Join(args, " "), l.root, err, strings.TrimSpace(string(stderr)))
	}
	return out, nil
}

func (l *List) publish(paths []string, untracked map[string]bool, ignored, empty []string, truncated bool) {
	old := l.snap.Load()
	if slices.Equal(old.paths, paths) && sameKeys(old.untracked, untracked) && slices.Equal(old.ignored, ignored) && slices.Equal(old.empty, empty) && old.truncated == truncated {
		return
	}
	l.snap.Store(&snapshot{paths: paths, untracked: untracked, ignored: ignored, empty: empty, version: old.version + 1, truncated: truncated})
}

func sameKeys(a, b map[string]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for k := range a {
		if !b[k] {
			return false
		}
	}
	return true
}

func (l *List) Apply(events []Change) {
	var gone, candidates []string
	for _, ev := range events {
		p, ok := l.rel(ev.Path)
		if !ok {
			continue
		}
		info, err := l.fsys.Lstat(filepath.Join(l.root, filepath.FromSlash(p)))
		switch {
		case err != nil:
			gone = append(gone, p)
		case info.IsDir():
		default:
			candidates = append(candidates, p)
		}
	}

	snap := l.snap.Load()
	var added []string
	fresh := candidates[:0]
	for _, p := range candidates {
		if _, listed := slices.BinarySearch(snap.paths, p); !listed {
			fresh = append(fresh, p)
		}
	}
	switch {
	case len(fresh) == 0:
	case l.folder && snap.truncated:
	case l.folder:
		for _, p := range fresh {
			if !skipped(p) {
				added = append(added, p)
			}
		}
	default:
		added = l.notIgnored(fresh)
	}

	l.mu.Lock()
	defer l.mu.Unlock()
	if l.running != nil {
		l.replay = append(l.replay, events...)
	}
	l.applyLocked(gone, added)
}

func (l *List) applyLocked(gone, added []string) {
	old := l.snap.Load()
	paths := old.paths
	untracked := old.untracked
	changed := false
	cloneOnce := func() {
		if !changed {
			paths = slices.Clone(paths)
			untracked = make(map[string]bool, len(old.untracked)+len(added))
			for k := range old.untracked {
				untracked[k] = true
			}
			changed = true
		}
	}
	for _, p := range gone {
		for _, q := range underOrAt(paths, p) {
			if untracked[q] || l.folder {
				cloneOnce()
				i, _ := slices.BinarySearch(paths, q)
				paths = slices.Delete(paths, i, i+1)
				delete(untracked, q)
			}
		}
	}
	for _, p := range added {
		i, listed := slices.BinarySearch(paths, p)
		if listed {
			continue
		}
		cloneOnce()
		paths = slices.Insert(paths, i, p)
		if !l.folder {
			untracked[p] = true
		}
	}
	ignored := l.dropIgnored(old.ignored, gone)
	empty := keepEmpty(old.empty, gone, added)
	if changed || len(ignored) != len(old.ignored) || len(empty) != len(old.empty) {
		l.snap.Store(&snapshot{paths: paths, untracked: untracked, ignored: ignored, empty: empty, version: old.version + 1, truncated: old.truncated})
	}
}

func underOrAt(paths []string, p string) []string {
	var out []string
	if _, ok := slices.BinarySearch(paths, p); ok {
		out = append(out, p)
	}
	prefix := p + "/"
	i, _ := slices.BinarySearch(paths, prefix)
	for ; i < len(paths) && strings.HasPrefix(paths[i], prefix); i++ {
		out = append(out, paths[i])
	}
	return out
}

func (l *List) rel(p string) (string, bool) {
	if filepath.IsAbs(p) {
		r, err := filepath.Rel(l.root, p)
		if err != nil {
			return "", false
		}
		p = r
	}
	p = filepath.ToSlash(filepath.Clean(p))
	if p == "." || p == ".." || strings.HasPrefix(p, "../") || p == ".git" || strings.HasPrefix(p, ".git/") {
		return "", false
	}
	return p, true
}

func (l *List) notIgnored(paths []string) []string {
	var in bytes.Buffer
	for _, p := range paths {
		in.WriteString(p)
		in.WriteByte(0)
	}
	out, err := l.git(context.Background(), in.Bytes(), "check-ignore", "--stdin", "-z")
	if code, ok := spawn.ExitCodeOf(err); err != nil && !(ok && code == 1) {
		return nil
	}
	ignored := map[string]bool{}
	for _, p := range split(out) {
		ignored[p] = true
	}
	var keep []string
	for _, p := range paths {
		if !ignored[p] {
			keep = append(keep, p)
		}
	}
	return keep
}

func (l *List) Tree() *Tree {
	l.treeOnce.Do(func() { l.tree = &Tree{list: l} })
	return l.tree
}
