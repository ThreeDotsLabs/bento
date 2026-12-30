package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/diffimage"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/fswatch"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/search/filelist"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
)

type fileEntry struct {
	version string
	text    string
	state   core.FileState
	err     string
	reading bool
	open    int
	saving  bool
	saveErr string
	savedAt time.Time
}

type editorFiles struct {
	mu            sync.Mutex
	entries       map[string]*fileEntry
	writes        sync.WaitGroup
	lists         map[core.ID]*filelist.List
	listing       map[core.ID]bool
	listed        map[core.ID]bool
	listErr       map[core.ID]string
	emptyDirs     map[core.ID][]string
	watchers      map[core.ID]*placeWatch
	roots         map[core.ID][]string
	due           map[core.ID]time.Time
	synced        time.Time
	refsDue       map[core.ID]time.Time
	starting      map[core.ID]bool
	applying      map[core.ID]bool
	pending       map[core.ID][]filelist.Change
	scratches     []string
	scratchesAt   time.Time
	scratchesBusy bool
	scratchesGen  int
}

const WatchCoalesce = 300 * time.Millisecond

const WatchSync = 5 * time.Second

func fileKey(wt core.ID, path string) string { return string(wt) + "\x00" + path }

func (e *editorFiles) entry(wt core.ID, path string) *fileEntry {
	if e.entries == nil {
		e.entries = map[string]*fileEntry{}
	}
	f, ok := e.entries[fileKey(wt, path)]
	if !ok {
		f = &fileEntry{}
		e.entries[fileKey(wt, path)] = f
	}
	return f
}

func fileVersion(st os.FileInfo) string {
	return fmt.Sprintf("%d:%d", st.ModTime().UnixNano(), st.Size())
}

func (a *App) ReadFile(wt core.ID, path string) (text, version string, state core.FileState, errMsg string) {
	a.editor.mu.Lock()
	f := a.editor.entry(wt, path)
	if f.state != core.FileLoading || f.reading {
		text, version, state, errMsg = f.text, f.version, f.state, f.err
		a.editor.mu.Unlock()
		return
	}
	f.reading = true
	a.editor.mu.Unlock()
	a.readFile(wt, path, "")
	return "", "", core.FileLoading, ""
}

const maxEditorFile = 256 << 20

func fileReadWhy(err error) string {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return said.Of(pe.Err)
	}
	return said.Of(err)
}

func (a *App) WatchFile(wt core.ID, path string) {
	a.editor.mu.Lock()
	a.editor.entry(wt, path).open++
	a.editor.mu.Unlock()
}

func (a *App) UnwatchFile(wt core.ID, path string) {
	a.editor.mu.Lock()
	if f, ok := a.editor.entries[fileKey(wt, path)]; ok {
		f.open = max(f.open-1, 0)
		if f.open == 0 && !f.reading && !f.saving {
			delete(a.editor.entries, fileKey(wt, path))
		}
	}
	a.editor.mu.Unlock()
}

func (a *App) readFile(wt core.ID, path, known string) {
	full, ok := a.filePath(wt, path)
	if !ok {
		a.editor.mu.Lock()
		f := a.editor.entry(wt, path)
		f.reading, f.state, f.err = false, core.FileError, "the worktree is gone"
		a.editor.mu.Unlock()
		return
	}
	a.background(func() {
		st, err := a.Files.Stat(full)
		var (
			text    string
			version string
			state   = core.FileReady
			msg     string
		)
		switch {
		case errors.Is(err, os.ErrNotExist):
			state = core.FileMissing
		case err != nil:
			state, msg = core.FileError, fileReadWhy(err)
		case st.IsDir():
			state, msg = core.FileError, "a directory"
		case known != "" && fileVersion(st) == known:
			a.post(func() {
				a.editor.mu.Lock()
				a.editor.entry(wt, path).reading = false
				a.editor.mu.Unlock()
			})
			return
		case diffimage.Is(path):
			version = fileVersion(st)
		default:
			version = fileVersion(st)
			b, rerr := files.ReadPlainFile(a.Files, full, maxEditorFile)
			if rerr != nil {
				state, msg = core.FileError, fileReadWhy(rerr)
			} else {
				text = string(b)
			}
		}
		a.post(func() {
			a.editor.mu.Lock()
			f := a.editor.entry(wt, path)
			f.reading = false
			switch state {
			case core.FileReady:
				f.text, f.version = text, version
			case core.FileMissing:
				f.text, f.version = "", ""
			}
			f.state, f.err = state, msg
			a.editor.mu.Unlock()
		})
	})
}

func (a *App) SaveFile(wt core.ID, path, text string) {
	full, ok := a.filePath(wt, path)
	if !ok {
		a.editor.mu.Lock()
		f := a.editor.entry(wt, path)
		f.saving, f.saveErr, f.savedAt = false, "the worktree is gone", a.now()
		a.editor.mu.Unlock()
		return
	}
	a.editor.mu.Lock()
	f := a.editor.entry(wt, path)
	f.saving, f.saveErr = true, ""
	a.editor.mu.Unlock()
	a.editor.writes.Add(1)
	a.background(func() {
		version, err := func() (string, error) {
			defer a.editor.writes.Done()
			return writeFile(a.Files, full, text)
		}()
		a.post(func() {
			a.editor.mu.Lock()
			f := a.editor.entry(wt, path)
			f.saving = false
			f.savedAt = a.now()
			if err != nil {
				f.saveErr = saveWordsOn(err, a.State.PlaceNameOfPath(full))
			} else {
				f.text, f.version, f.state, f.err = text, version, core.FileReady, ""
			}
			a.editor.mu.Unlock()
			if err == nil {
				a.apply(a.now(), core.UserEditedFile{WorktreeID: wt, Path: path})
				a.turnEdited(wt, "", path)
			}
			a.readDirty(wt)
			a.refreshIfLoaded(wt)
			a.commitAfterSaves(wt)
		})
	})
}

func (a *App) savingIn(wt core.ID) bool {
	a.editor.mu.Lock()
	defer a.editor.mu.Unlock()
	prefix := string(wt) + "\x00"
	for k, f := range a.editor.entries {
		if f.saving && strings.HasPrefix(k, prefix) {
			return true
		}
	}
	return false
}

func writeFile(fsys files.FS, full, text string) (version string, err error) {
	if err := fsys.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return "", err
	}
	if err := replaceFile(fsys, full, []byte(text)); err != nil {
		return "", err
	}
	if st, err := fsys.Stat(full); err == nil {
		version = fileVersion(st)
	}
	return version, nil
}

func replaceFile(fsys files.FS, full string, data []byte) error {
	target, err := fsys.EvalSymlinks(full)
	if err != nil {
		return fsys.WriteFile(full, data, 0o644)
	}
	st, err := fsys.Stat(target)
	if err != nil {
		return fsys.WriteFile(full, data, 0o644)
	}
	mode := st.Mode().Perm()
	sys, ok := st.Sys().(*syscall.Stat_t)
	if !st.Mode().IsRegular() || !ok || sys.Nlink > 1 || int(sys.Uid) != os.Getuid() {
		return fsys.WriteFile(target, data, mode)
	}
	probe, err := fsys.OpenFile(target, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	_ = probe.Close()
	tmp, err := fsys.CreateTemp(filepath.Dir(target), "."+filepath.Base(target)+".bento-save-*")
	if err != nil {
		return fsys.WriteFile(target, data, mode)
	}
	defer fsys.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(mode); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return fsys.Rename(tmp.Name(), target)
}

func (a *App) WriteFileNow(wt core.ID, path, text string) error {
	full, ok := a.filePath(wt, path)
	if !ok {
		return fmt.Errorf("saving %s: the worktree is gone", path)
	}
	a.editor.writes.Wait()
	if _, err := writeFile(a.Files, full, text); err != nil {
		return fmt.Errorf("saving %s: %w", path, err)
	}
	return nil
}

func (a *App) withUnsaved(wt core.ID, dirty []string) []string {
	if a.Unsaved == nil {
		return dirty
	}
	for _, p := range a.Unsaved(wt) {
		listed := false
		for _, line := range dirty {
			if len(line) > 3 && strings.Trim(line[3:], `"`) == p {
				listed = true
				break
			}
		}
		if !listed {
			dirty = append(dirty, " M "+p+" (unsaved in the editor)")
		}
	}
	return dirty
}

func (a *App) SaveState(wt core.ID, path string) (saving bool, errMsg string, at time.Time) {
	a.editor.mu.Lock()
	defer a.editor.mu.Unlock()
	f, ok := a.editor.entries[fileKey(wt, path)]
	if !ok {
		return false, "", time.Time{}
	}
	return f.saving, f.saveErr, f.savedAt
}

func (a *App) recheckFiles(wt core.ID, paths []string) {
	a.editor.mu.Lock()
	var todo []struct{ path, version string }
	for key, f := range a.editor.entries {
		id, p, _ := strings.Cut(key, "\x00")
		if core.ID(id) != wt || f.open == 0 || f.reading || f.saving {
			continue
		}
		if paths != nil && !containsPath(paths, p) {
			continue
		}
		f.reading = true
		todo = append(todo, struct{ path, version string }{p, f.version})
	}
	a.editor.mu.Unlock()
	for _, t := range todo {
		a.readFile(wt, t.path, t.version)
	}
}

func (a *App) recheckOpen(paths []string) {
	a.editor.mu.Lock()
	var wts []core.ID
	for key, f := range a.editor.entries {
		if id, p, _ := strings.Cut(key, "\x00"); f.open > 0 && containsPath(paths, p) {
			wts = append(wts, core.ID(id))
		}
	}
	a.editor.mu.Unlock()
	for _, wt := range wts {
		a.recheckFiles(wt, paths)
	}
}

func containsPath(paths []string, p string) bool {
	for _, q := range paths {
		if q == p {
			return true
		}
	}
	return false
}

func (a *App) recheckAllFiles() {
	seen := map[core.ID]bool{}
	a.editor.mu.Lock()
	for key := range a.editor.entries {
		id, _, _ := strings.Cut(key, "\x00")
		seen[core.ID(id)] = true
	}
	a.editor.mu.Unlock()
	for wt := range seen {
		a.recheckFiles(wt, nil)
	}
}

func (a *App) FileList(wt core.ID) (paths []string, version uint64, ok bool) {
	a.editor.mu.Lock()
	if a.editor.lists == nil {
		a.editor.lists, a.editor.listing, a.editor.listed = map[core.ID]*filelist.List{}, map[core.ID]bool{}, map[core.ID]bool{}
	}
	l, have := a.editor.lists[wt]
	if !have {
		dir, found := a.worktreeDir(wt)
		if !found {
			a.editor.mu.Unlock()
			return nil, 0, false
		}
		listOf := a.World.FileList
		if listOf == nil {
			listOf = filelist.New
		}
		if a.noGitAt(wt) {
			listOf = filelist.NewFolder
		}
		l = listOf(a.Files, dir)
		a.editor.lists[wt] = l
	}
	listed := a.editor.listed[wt]
	a.editor.mu.Unlock()
	if !have {
		a.refreshFileList(wt)
	}
	if !listed {
		return nil, 0, false
	}
	return l.Paths(), l.Version(), true
}

func (a *App) Untracked(wt core.ID, path string) bool {
	a.editor.mu.Lock()
	l, ok := a.editor.lists[wt]
	a.editor.mu.Unlock()
	return ok && l.Untracked(path)
}

func (a *App) IgnoredFiles(wt core.ID) []string {
	a.editor.mu.Lock()
	l, ok := a.editor.lists[wt]
	a.editor.mu.Unlock()
	if !ok {
		return nil
	}
	return l.Ignored()
}

func (a *App) LoadIgnoredDir(wt core.ID, dir string) {
	a.editor.mu.Lock()
	l, ok := a.editor.lists[wt]
	a.editor.mu.Unlock()
	if !ok {
		return
	}
	a.background(func() {
		l.LoadIgnoredDir(dir)
		a.post(func() {})
	})
}

func (a *App) refreshFileList(wt core.ID) {
	a.editor.mu.Lock()
	l, ok := a.editor.lists[wt]
	if !ok || a.editor.listing[wt] {
		a.editor.mu.Unlock()
		return
	}
	a.editor.listing[wt] = true
	a.editor.mu.Unlock()
	a.background(func() {
		err := l.Refresh(context.Background())
		a.pruneEmptyDirs(wt, l.Root())
		a.post(func() {
			a.editor.mu.Lock()
			a.editor.listing[wt] = false
			a.editor.mu.Unlock()
			a.listRead(wt, err)
			a.listedForSearch(wt, err)
		})
	})
}

func (a *App) listRead(wt core.ID, err error) {
	a.editor.mu.Lock()
	defer a.editor.mu.Unlock()
	if err == nil {
		a.editor.listed[wt] = true
		delete(a.editor.listErr, wt)
		return
	}
	if a.editor.listErr == nil {
		a.editor.listErr = map[core.ID]string{}
	}
	a.editor.listErr[wt] = err.Error()
}

func (a *App) FileListError(wt core.ID) string {
	a.editor.mu.Lock()
	defer a.editor.mu.Unlock()
	return a.editor.listErr[wt]
}

func (a *App) refreshFiles(id core.ID) {
	a.editor.mu.Lock()
	l, ok := a.editor.lists[id]
	a.editor.mu.Unlock()
	if !ok {
		a.FileList(id)
		return
	}
	finish := a.startBusy(core.RefreshFiles{WorktreeID: id})
	a.background(func() {
		err := l.Refresh(context.Background())
		a.pruneEmptyDirs(id, l.Root())
		a.post(func() {
			finish(err != nil)
			a.listRead(id, err)
		})
	})
	a.recheckFiles(id, nil)
	a.checkPlacedFiles(id, nil)
	if !a.noGitAt(id) {
		a.refreshIfLoaded(id)
		a.readDirty(id)
		a.readFreshness(id)
	}
}

func (a *App) applyFileList(wt core.ID, changes []filelist.Change) {
	a.editor.mu.Lock()
	l, ok := a.editor.lists[wt]
	a.editor.mu.Unlock()
	if !ok {
		return
	}
	if a.editor.applying == nil {
		a.editor.applying, a.editor.pending = map[core.ID]bool{}, map[core.ID][]filelist.Change{}
	}
	if a.editor.applying[wt] {
		a.editor.pending[wt] = append(a.editor.pending[wt], changes...)
		return
	}
	a.editor.applying[wt] = true
	a.background(func() {
		l.Apply(changes)
		a.post(func() {
			a.editor.applying[wt] = false
			if next := a.editor.pending[wt]; len(next) > 0 {
				delete(a.editor.pending, wt)
				a.applyFileList(wt, next)
			}
		})
	})
}

func (a *App) startWatcher(spaceID core.ID, name string, roots []string) {
	a.editor.starting[spaceID] = true
	a.background(func() {
		w, err := newPlaceWatch(a.openWatch, roots)
		a.post(func() {
			delete(a.editor.starting, spaceID)
			if err != nil && !errors.Is(err, fswatch.ErrUnsupported) {
				log.Printf("watch %s: %v", name, err)
			}
			if _, ok := a.State.Space(spaceID); !ok {
				_ = w.Close()
				return
			}
			a.editor.watchers[spaceID], a.editor.roots[spaceID] = w, w.Roots()
			crash.Go("watching "+name, func() {
				for batch := range w.Events() {
					b := batch
					a.post(func() { a.watchEvents(spaceID, b) })
				}
			})
		})
	})
}

func (a *App) setWatchRoots(spaceID core.ID, w *placeWatch, roots []string) {
	a.editor.starting[spaceID] = true
	a.background(func() {
		err := w.SetRoots(roots)
		a.post(func() {
			delete(a.editor.starting, spaceID)
			if err != nil && !errors.Is(err, fswatch.ErrUnsupported) && !errors.Is(err, fswatch.ErrClosed) {
				log.Printf("watch: %v", err)
			}
			if a.editor.watchers[spaceID] == w {
				a.editor.roots[spaceID] = w.Roots()
			}
		})
	})
}

func (a *App) syncWatchers(now time.Time) {
	if !a.editor.synced.IsZero() && now.Sub(a.editor.synced) < WatchSync {
		return
	}
	a.editor.synced = now
	if a.editor.watchers == nil {
		a.editor.watchers, a.editor.roots = map[core.ID]*placeWatch{}, map[core.ID][]string{}
		a.editor.starting = map[core.ID]bool{}
	}
	live := map[core.ID]bool{}
	for _, sp := range a.State.Spaces {
		live[sp.ID] = true
		roots := outerRoots(a.Files, sp)
		if len(roots) == 0 {
			continue
		}
		if a.editor.starting[sp.ID] {
			continue
		}
		w, ok := a.editor.watchers[sp.ID]
		if ok {
			if !equalStrings(a.editor.roots[sp.ID], roots) {
				a.setWatchRoots(sp.ID, w, roots)
			}
			continue
		}
		if a.NewWatcher == nil {
			continue
		}
		a.startWatcher(sp.ID, sp.Name, roots)
	}
	for id, w := range a.editor.watchers {
		if !live[id] {
			_ = w.Close()
			delete(a.editor.watchers, id)
			delete(a.editor.roots, id)
		}
	}
}

func outerRoots(fsys files.FS, sp core.Space) []string {
	var roots []string
	for _, wt := range sp.Worktrees {
		p := filepath.Clean(expandHome(fsys, wt.Path))
		if p == "" || p == "." {
			continue
		}
		roots = append(roots, p)
	}
	sort.Strings(roots)
	var out []string
	for _, r := range roots {
		inside := false
		for _, o := range out {
			if r == o || strings.HasPrefix(r, o+string(filepath.Separator)) {
				inside = true
				break
			}
		}
		if !inside {
			out = append(out, r)
		}
	}
	return out
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func (a *App) spaceFilesTouched(sp core.Space, changed map[core.ID][]string, rescan map[core.ID]bool) {
	var main core.ID
	for _, wt := range sp.Worktrees {
		if p := filepath.Clean(expandHome(a.Files, wt.Path)); p == filepath.Clean(expandHome(a.Files, sp.Path)) || p == sp.RepoPath {
			main = wt.ID
		}
	}
	if main == "" {
		return
	}
	touched := rescan[main]
	for _, rel := range changed[main] {
		if rel == spacefile.Project.Rel() || rel == spacefile.Mine.Rel() {
			touched = true
		}
	}
	if !touched {
		return
	}
	a.readTouchedSpace(sp.ID)
}

func (a *App) readTouchedSpace(id core.ID) {
	if a.touchedReads == nil {
		a.touchedReads = map[core.ID]bool{}
	}
	if again, reading := a.touchedReads[id]; reading {
		if !again {
			a.touchedReads[id] = true
		}
		return
	}
	sp, ok := a.State.Space(id)
	if !ok || sp.Path == "" {
		return
	}
	a.touchedReads[id] = false
	fsys := a.Files
	a.background(func() {
		read := readSpaceAhead(fsys, sp, a.askGitLocal, a.localStore)
		a.post(func() {
			again := a.touchedReads[id]
			delete(a.touchedReads, id)
			if again {
				a.readTouchedSpace(id)
				return
			}
			sp, ok := a.State.Space(id)
			if !ok {
				return
			}
			now := a.clock()
			if err := a.loadSpaceFileFrom(now, id, read); err != nil {
				if p := spacefile.ProblemOf(err); a.staleSaid[id] != p.String() {
					a.sayStale(now, sp, p)
				}
				return
			}
			delete(a.staleSaid, id)
		})
	})
}

func (a *App) watchEvents(spaceID core.ID, batch []fswatch.Event) {
	sp, ok := a.State.Space(spaceID)
	if !ok {
		return
	}
	type wtRoot struct {
		id   core.ID
		root string
	}
	var roots []wtRoot
	for _, wt := range sp.Worktrees {
		roots = append(roots, wtRoot{wt.ID, filepath.Clean(expandHome(a.Files, wt.Path))})
	}
	sort.Slice(roots, func(i, j int) bool { return len(roots[i].root) > len(roots[j].root) })
	changed := map[core.ID][]string{}
	listChanges := map[core.ID][]filelist.Change{}
	gitTouched, refTouched := map[core.ID]bool{}, map[core.ID]bool{}
	rescan := map[core.ID]bool{}
	worktreesTouched := false
	for _, ev := range batch {
		for _, r := range roots {
			if ev.Path != r.root && !strings.HasPrefix(ev.Path, r.root+string(filepath.Separator)) {
				continue
			}
			rel := filepath.ToSlash(strings.TrimPrefix(ev.Path, r.root+string(filepath.Separator)))
			if ev.Op&fswatch.MustRescan != 0 {
				rescan[r.id] = true
				worktreesTouched = true
			}
			if rel == ".git" || strings.HasPrefix(rel, ".git/") {
				gitTouched[r.id] = true
				for _, id := range worktreesOnRef(sp, r.id, rel) {
					refTouched[id] = true
				}
				a.plantedEvent(spaceID, rel)
				if isWorktreeEntry(rel) {
					worktreesTouched = true
				}
				break
			}
			if ev.Op&fswatch.IsDir == 0 {
				changed[r.id] = append(changed[r.id], rel)
				listChanges[r.id] = append(listChanges[r.id], filelist.Change{Path: rel, Removed: ev.Op&fswatch.Remove != 0})
			} else {
				rescan[r.id] = true
			}
			break
		}
	}
	now := a.now()
	if worktreesTouched {
		a.worktreesTouched(now, spaceID)
	}
	a.spaceFilesTouched(sp, changed, rescan)
	if a.editor.due == nil {
		a.editor.due, a.editor.refsDue = map[core.ID]time.Time{}, map[core.ID]time.Time{}
	}
	if len(changed) > 0 {
		a.langFilesChanged(spaceID, changed)
	}
	for id, paths := range changed {
		a.recheckFiles(id, paths)
		if !rescan[id] {
			a.applyFileList(id, listChanges[id])
			a.checkPlacedFiles(id, paths)
		}
		a.editor.due[id] = now.Add(WatchCoalesce)
	}
	for id := range gitTouched {
		a.editor.due[id] = now.Add(WatchCoalesce)
	}
	for id := range refTouched {
		a.editor.refsDue[id] = now.Add(WatchCoalesce)
	}
	for id := range rescan {
		a.refreshFileList(id)
		a.recheckFiles(id, nil)
		a.checkPlacedFiles(id, nil)
		a.editor.due[id] = now.Add(WatchCoalesce)
	}
}

func worktreesOnRef(sp core.Space, main core.ID, rel string) (ids []core.ID) {
	branch, ok := strings.CutPrefix(rel, ".git/refs/heads/")
	if !ok {
		at, remote := strings.CutPrefix(rel, ".git/refs/remotes/")
		if _, branch, ok = strings.Cut(at, "/"); !remote || !ok {
			return nil
		}
	}
	at := slices.IndexFunc(sp.Worktrees, func(wt core.Worktree) bool { return wt.ID == main })
	for i := range sp.Worktrees {
		if wt := &sp.Worktrees[i]; at >= 0 && wt.Branch == branch && wt.RemEnv == sp.Worktrees[at].RemEnv {
			ids = append(ids, wt.ID)
		}
	}
	return ids
}

func (a *App) checkPlacedFiles(id core.ID, paths []string) {
	_, wt, ok := a.worktreeOf(id)
	if !ok {
		return
	}
	var todo []string
	for _, p := range a.State.PlacedFiles(id) {
		if paths == nil || containsPath(paths, p) {
			todo = append(todo, p)
		}
	}
	if len(todo) == 0 {
		return
	}
	root := expandHome(a.Files, wt.Path)
	a.background(func() {
		var gone, back []string
		for _, p := range todo {
			switch _, err := a.Files.Lstat(filepath.Join(root, filepath.FromSlash(p))); {
			case errors.Is(err, os.ErrNotExist):
				gone = append(gone, p)
			case err == nil:
				back = append(back, p)
			}
		}
		a.post(func() {
			gone = slices.DeleteFunc(gone, func(p string) bool { _, known := a.State.FileDeleted(id, p); return known })
			back = slices.DeleteFunc(back, func(p string) bool { _, known := a.State.FileDeleted(id, p); return !known })
			if len(gone)+len(back) > 0 {
				a.apply(a.now(), core.FilesOnDisk{WorktreeID: id, Gone: gone, Back: back})
			}
		})
	})
}

func (a *App) checkAllPlacedFiles() {
	for _, sp := range a.State.Spaces {
		for _, wt := range sp.Worktrees {
			a.checkPlacedFiles(wt.ID, nil)
		}
	}
}

func (a *App) rereadSoon(id core.ID) {
	now := id == a.State.ActiveWorktreeID
	a.uncommitted.mu.Lock()
	countNow := now || a.uncommitted.reading == 0
	if !countNow {
		a.uncommitted.wt(id).due = true
	}
	a.uncommitted.mu.Unlock()
	a.fresh.mu.Lock()
	standingNow := now || a.fresh.reading == 0
	if !standingNow {
		a.fresh.wt(id).due = true
	}
	a.fresh.mu.Unlock()
	if countNow {
		a.readDirty(id)
	}
	if standingNow {
		a.readFreshness(id)
	}
}

func (a *App) tickWatch(now time.Time) {
	a.syncWatchers(now)
	for id, due := range a.editor.due {
		if now.Before(due) {
			continue
		}
		delete(a.editor.due, id)
		if a.noGitAt(id) {
			continue
		}
		a.refreshIfLoaded(id)
		a.rereadSoon(id)
		a.refreshFileList(id)
		delete(a.editor.refsDue, id)
	}
	for id, due := range a.editor.refsDue {
		if now.Before(due) {
			continue
		}
		delete(a.editor.refsDue, id)
		a.staleIfLoaded(id)
		a.rereadSoon(id)
	}
}

func (a *App) nextWatchWake() (time.Time, bool) {
	var t time.Time
	ok := false
	for _, scheduled := range []map[core.ID]time.Time{a.editor.due, a.editor.refsDue} {
		for _, due := range scheduled {
			if !ok || due.Before(t) {
				t, ok = due, true
			}
		}
	}
	if due, wake := a.worktreeWatchWake(); wake && (!ok || due.Before(t)) {
		t, ok = due, true
	}
	return t, ok
}

func (a *App) stopWatchers() {
	for id, w := range a.editor.watchers {
		_ = w.Close()
		delete(a.editor.watchers, id)
	}
}

func saveWordsOn(err error, place string) string {
	switch {
	case files.Says(err, syscall.ENOSPC):
		return "the disk on " + place + " is full: free up space on it, then try again"
	case files.Says(err, syscall.EROFS):
		return "the disk on " + place + " is read-only: nothing can be written there until it is writable again"
	}
	return saveWords(err)
}

func saveWords(err error) string {
	var pe *fs.PathError
	var le *os.LinkError
	switch {
	case files.Says(err, syscall.ENOSPC):
		return "the disk is full"
	case files.Says(err, syscall.EROFS):
		return "the disk is read-only here (read-only file system)"
	case errors.Is(err, fs.ErrPermission):
		return "you can't write it here (permission denied)"
	case errors.As(err, &pe):
		return said.Of(pe.Err)
	case errors.As(err, &le):
		return said.Of(le.Err)
	}
	return said.Of(err)
}
