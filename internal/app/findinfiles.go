package app

import (
	"context"
	"slices"
	"strings"
	"sync"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/search/grep"
)

const maxSearchRuns = 4

type searchRun struct {
	id       int
	ctx      context.Context
	cancel   context.CancelFunc
	q        grep.Query
	overlays map[core.ID]map[string]string
	matches  []grep.Match
	stats    grep.Stats
	err      string
	notes    []grep.Note
	jobs     int
	waiting  []core.ID
}

func (r *searchRun) running() bool { return r.err == "" && (r.jobs > 0 || len(r.waiting) > 0) }

type searches struct {
	mu   sync.Mutex
	runs map[int]*searchRun
	last int
}

func (a *App) StartSearch(wts []core.ID, q grep.Query, overlays map[core.ID]map[string]string) int {
	a.searches.mu.Lock()
	a.searches.last++
	id := a.searches.last
	ctx, cancel := context.WithCancel(context.Background())
	run := &searchRun{id: id, ctx: ctx, cancel: cancel, q: q, overlays: overlays}
	if a.searches.runs == nil {
		a.searches.runs = map[int]*searchRun{}
	}
	a.searches.runs[id] = run
	a.dropOldSearches()
	a.searches.mu.Unlock()

	for _, wt := range wts {
		note := grep.Note{Worktree: string(wt), Name: string(wt)}
		if _, w, ok := a.worktreeOf(wt); ok {
			note.Name = w.DisplayName()
		}
		root, ok := a.worktreeDir(wt)
		if !ok {
			note.Failed = "it was removed"
			a.searches.mu.Lock()
			run.notes = append(run.notes, note)
			a.searches.mu.Unlock()
			continue
		}
		paths, _, listed := a.FileList(wt)
		listErr := a.FileListError(wt)
		a.searches.mu.Lock()
		switch {
		case listed:
			run.notes = append(run.notes, note)
			a.searches.mu.Unlock()
			a.searchWorktree(run, wt, root, paths)
			continue
		case listErr != "":
			note.Failed = listErr
		default:
			note.Waiting = true
			run.waiting = append(run.waiting, wt)
		}
		run.notes = append(run.notes, note)
		a.searches.mu.Unlock()
	}
	return id
}

func (a *App) dropOldSearches() {
	for len(a.searches.runs) > maxSearchRuns {
		oldest := -1
		for k := range a.searches.runs {
			if oldest < 0 || k < oldest {
				oldest = k
			}
		}
		a.searches.runs[oldest].cancel()
		delete(a.searches.runs, oldest)
	}
}

func (a *App) listedForSearch(wt core.ID, err error) {
	type start struct {
		run   *searchRun
		root  string
		paths []string
	}
	var starts []start
	a.searches.mu.Lock()
	for _, r := range a.searches.runs {
		i := slices.Index(r.waiting, wt)
		if i < 0 {
			continue
		}
		r.waiting = slices.Delete(r.waiting, i, i+1)
		n := r.noteOf(wt)
		n.Waiting = false
		if err != nil {
			n.Failed = err.Error()
			continue
		}
		root, ok := a.worktreeDir(wt)
		if !ok {
			n.Failed = "it was removed"
			continue
		}
		starts = append(starts, start{run: r, root: root})
	}
	a.searches.mu.Unlock()
	if len(starts) == 0 {
		return
	}
	paths, _, listed := a.FileList(wt)
	for _, s := range starts {
		if !listed {
			a.searches.mu.Lock()
			s.run.noteOf(wt).Failed = "its files could not be listed"
			a.searches.mu.Unlock()
			continue
		}
		a.searchWorktree(s.run, wt, s.root, paths)
	}
}

func (r *searchRun) noteOf(wt core.ID) *grep.Note {
	for i := range r.notes {
		if r.notes[i].Worktree == string(wt) {
			return &r.notes[i]
		}
	}
	r.notes = append(r.notes, grep.Note{Worktree: string(wt), Name: string(wt)})
	return &r.notes[len(r.notes)-1]
}

func (a *App) searchWorktree(run *searchRun, wt core.ID, root string, paths []string) {
	ignored := a.IgnoredFiles(wt)
	a.searches.mu.Lock()
	run.jobs++
	ov := grep.Overlay{}
	for p, text := range run.overlays[wt] {
		ov[p] = text
	}
	q, ctx := run.q, run.ctx
	a.searches.mu.Unlock()
	a.background(func() {
		missing, ignoredDirs := foldersAbsent(paths, ignored, q.Dirs)
		var stats grep.Stats
		var err error
		if len(q.Dirs) == 0 || len(missing)+len(ignoredDirs) < len(q.Dirs) {
			stats, err = grep.Search(a.Files, ctx, root, paths, q, ov, func(batch []grep.Match, _ grep.Stats) {
				out := make([]grep.Match, len(batch))
				for i, m := range batch {
					m.Worktree = string(wt)
					out[i] = m
				}
				a.post(func() {
					a.searches.mu.Lock()
					run.matches = append(run.matches, out...)
					a.searches.mu.Unlock()
				})
			})
		}
		a.post(func() {
			a.searches.mu.Lock()
			defer a.searches.mu.Unlock()
			run.jobs--
			if err != nil && ctx.Err() == nil && run.err == "" {
				run.err = err.Error()
			}
			n := run.noteOf(wt)
			n.Missing, n.Ignored, n.TooLarge, n.LinksOut = missing, ignoredDirs, stats.TooLarge, stats.LinksOut
			run.stats.Files += stats.Files
			run.stats.Matches += stats.Matches
			run.stats.Scanned += stats.Scanned
			run.stats.TooLarge += stats.TooLarge
			run.stats.LinksOut += stats.LinksOut
			run.stats.Truncated = run.stats.Truncated || stats.Truncated
		})
	})
}

func foldersAbsent(paths, ignored, dirs []string) (missing, ignoredDirs []string) {
	for _, d := range dirs {
		d = strings.Trim(d, "/")
		if d == "" || d == "." {
			continue
		}
		prefix := d + "/"
		i, _ := slices.BinarySearch(paths, prefix)
		if i < len(paths) && strings.HasPrefix(paths[i], prefix) {
			continue
		}
		if slices.ContainsFunc(ignored, func(ig string) bool {
			ig = strings.TrimSuffix(ig, "/")
			return ig == d || strings.HasPrefix(d, ig+"/")
		}) {
			ignoredDirs = append(ignoredDirs, d)
			continue
		}
		missing = append(missing, d)
	}
	return missing, ignoredDirs
}

func (a *App) SearchRun(id int) grep.Run {
	a.searches.mu.Lock()
	defer a.searches.mu.Unlock()
	r, ok := a.searches.runs[id]
	if !ok {
		return grep.Run{}
	}
	return grep.Run{Matches: r.matches, Stats: r.stats, Running: r.running(), Err: r.err, Notes: slices.Clone(r.notes)}
}

func (a *App) CancelSearch(id int) {
	a.searches.mu.Lock()
	defer a.searches.mu.Unlock()
	if r, ok := a.searches.runs[id]; ok {
		r.cancel()
		delete(a.searches.runs, id)
	}
}
