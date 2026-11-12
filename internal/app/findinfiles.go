package app

import (
	"context"
	"sync"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/search/grep"
)

type searchRun struct {
	id      int
	cancel  context.CancelFunc
	matches []grep.Match
	stats   grep.Stats
	running bool
	err     string
}

type searches struct {
	mu   sync.Mutex
	runs map[int]*searchRun
	last int
}

func (a *App) StartSearch(wts []core.ID, q grep.Query, overlay map[string]string) int {
	a.searches.mu.Lock()
	for _, r := range a.searches.runs {
		if r.running {
			r.cancel()
		}
	}
	a.searches.last++
	id := a.searches.last
	ctx, cancel := context.WithCancel(context.Background())
	run := &searchRun{id: id, cancel: cancel, running: true}
	if a.searches.runs == nil {
		a.searches.runs = map[int]*searchRun{}
	}
	for k := range a.searches.runs {
		delete(a.searches.runs, k)
	}
	a.searches.runs[id] = run
	a.searches.mu.Unlock()

	type target struct {
		wt    core.ID
		root  string
		paths []string
		name  string
	}
	var targets []target
	for _, wt := range wts {
		root, ok := a.worktreeDir(wt)
		if !ok {
			continue
		}
		paths, _, listed := a.FileList(wt)
		if !listed {
			continue
		}
		name := ""
		if len(wts) > 1 {
			if _, w, ok := a.worktreeOf(wt); ok {
				name = w.DisplayName()
			}
		}
		targets = append(targets, target{wt, root, paths, name})
	}
	a.background(func() {
		var total grep.Stats
		errMsg := ""
		for _, t := range targets {
			if ctx.Err() != nil {
				break
			}
			ov := grep.Overlay{}
			for p, text := range overlay {
				ov[p] = text
			}
			prefix := ""
			if t.name != "" {
				prefix = t.name + "/"
			}
			stats, err := grep.Search(a.Files, ctx, t.root, t.paths, q, ov, func(batch []grep.Match, _ grep.Stats) {
				out := make([]grep.Match, len(batch))
				for i, m := range batch {
					m.Path = prefix + m.Path
					out[i] = m
				}
				a.post(func() {
					a.searches.mu.Lock()
					if r, ok := a.searches.runs[id]; ok {
						r.matches = append(r.matches, out...)
					}
					a.searches.mu.Unlock()
				})
			})
			if err != nil && ctx.Err() == nil {
				errMsg = err.Error()
				break
			}
			total.Files += stats.Files
			total.Matches += stats.Matches
			total.Scanned += stats.Scanned
			total.TooLarge += stats.TooLarge
			total.Truncated = total.Truncated || stats.Truncated
		}
		a.post(func() {
			a.searches.mu.Lock()
			if r, ok := a.searches.runs[id]; ok {
				r.running, r.stats, r.err = false, total, errMsg
			}
			a.searches.mu.Unlock()
		})
	})
	return id
}

func (a *App) SearchResults(id int) (matches []grep.Match, stats grep.Stats, running bool, errMsg string) {
	a.searches.mu.Lock()
	defer a.searches.mu.Unlock()
	r, ok := a.searches.runs[id]
	if !ok {
		return nil, grep.Stats{}, false, ""
	}
	return r.matches, r.stats, r.running, r.err
}

func (a *App) CancelSearch(id int) {
	a.searches.mu.Lock()
	defer a.searches.mu.Unlock()
	if r, ok := a.searches.runs[id]; ok && r.running {
		r.cancel()
	}
}
