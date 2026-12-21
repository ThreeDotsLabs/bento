package app

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
)

const LogFactsAge = 5 * time.Second

type logFactsEntry struct {
	facts gitdiff.LogFacts
	err   error
	at    time.Time
}

type logPageEntry struct {
	commits []gitdiff.Commit
	err     error
}

type logCaches struct {
	facts  map[string]*logFactsEntry
	pages  map[string]*logPageEntry
	counts map[string]int
	whole  map[string]*logPageEntry
	found  map[string][]gitdiff.Commit
}

func (a *App) logDir(wt core.ID) string {
	if a.noGitAt(wt) {
		return ""
	}
	dir, ok := a.worktreeDir(wt)
	if !ok {
		return ""
	}
	return dir
}

func (a *App) LogFacts(wt core.ID, ref string) (gitdiff.LogFacts, bool, error) {
	dir := a.logDir(wt)
	if dir == "" {
		return gitdiff.LogFacts{}, false, nil
	}
	key := dir + "\x00" + ref
	a.commits.mu.Lock()
	e := a.commits.log.facts[key]
	a.commits.mu.Unlock()
	now := a.now()
	if e == nil || now.Sub(e.at) >= LogFactsAge {
		r := a.gitAt(dir)
		a.readOnce("log-facts\x00"+key, func() func() {
			f, err := gitdiff.ReadLogFacts(context.Background(), r, ref)
			if err != nil {
				err = errors.New(gitWhy("", err))
			}
			return func() {
				if a.commits.log.facts == nil || len(a.commits.log.facts) > 64 {
					a.commits.log.facts = map[string]*logFactsEntry{}
				}
				a.commits.log.facts[key] = &logFactsEntry{facts: f, err: err, at: now}
			}
		})
	}
	if e == nil {
		return gitdiff.LogFacts{}, false, nil
	}
	return e.facts, e.err == nil, e.err
}

func (a *App) LogPage(wt core.ID, ref string, part gitdiff.LogPart, n int) ([]gitdiff.Commit, bool, bool, error) {
	f, ok, err := a.LogFacts(wt, ref)
	if !ok || err != nil || f.Missing || f.Empty {
		return nil, false, ok, err
	}
	include, exclude := f.PartRange(part)
	if include == "" {
		return nil, false, true, nil
	}
	dir := a.logDir(wt)
	pages := max(1, (n+gitdiff.HistoryPage-1)/gitdiff.HistoryPage)
	var out []gitdiff.Commit
	more := false
	for p := range pages {
		key := dir + "\x00" + include + "\x00" + exclude + "\x00" + strconv.Itoa(p)
		a.commits.mu.Lock()
		e := a.commits.log.pages[key]
		a.commits.mu.Unlock()
		if e == nil {
			r := a.gitAt(dir)
			a.readOnce("log-page\x00"+key, func() func() {
				commits, err := gitdiff.ReadLogPage(context.Background(), r, include, exclude, p)
				if err != nil {
					err = errors.New(gitWhy("", err))
				}
				return func() {
					if a.commits.log.pages == nil || len(a.commits.log.pages) > 256 {
						a.commits.log.pages = map[string]*logPageEntry{}
					}
					a.commits.log.pages[key] = &logPageEntry{commits: commits, err: err}
				}
			})
			return out, false, false, nil
		}
		if e.err != nil {
			return out, false, true, e.err
		}
		out = append(out, e.commits...)
		more = len(e.commits) == gitdiff.HistoryPage
		if !more {
			break
		}
	}
	if len(out) > n {
		out, more = out[:n], true
	}
	return out, more, true, nil
}

func (a *App) LogCount(wt core.ID, ref string, part gitdiff.LogPart) (int, bool) {
	f, ok, err := a.LogFacts(wt, ref)
	if !ok || err != nil || f.Missing || f.Empty {
		return 0, false
	}
	include, exclude := f.PartRange(part)
	if include == "" {
		return 0, false
	}
	return a.countLog(wt, include, exclude)
}

func (a *App) countLog(wt core.ID, include, exclude string) (int, bool) {
	dir := a.logDir(wt)
	key := dir + "\x00" + include + "\x00" + exclude
	a.commits.mu.Lock()
	n, have := a.commits.log.counts[key]
	a.commits.mu.Unlock()
	if have {
		return n, n >= 0
	}
	r := a.gitAt(dir)
	a.readOnce("log-count\x00"+key, func() func() {
		n, err := gitdiff.CountLog(context.Background(), r, include, exclude)
		if err != nil {
			n = -1
		}
		return func() {
			if a.commits.log.counts == nil || len(a.commits.log.counts) > 256 {
				a.commits.log.counts = map[string]int{}
			}
			a.commits.log.counts[key] = n
		}
	})
	return 0, false
}

func (a *App) FilterLog(wt core.ID, ref, query string) ([]gitdiff.Commit, int, bool, error) {
	f, ok, err := a.LogFacts(wt, ref)
	if !ok || err != nil || f.Missing || f.Empty {
		return nil, 0, ok, err
	}
	dir := a.logDir(wt)
	key := dir + "\x00" + f.Tip
	a.commits.mu.Lock()
	e := a.commits.log.whole[key]
	found, have := a.commits.log.found[key+"\x00"+query]
	a.commits.mu.Unlock()
	if e == nil {
		r := a.gitAt(dir)
		a.readOnce("log-whole\x00"+key, func() func() {
			log, err := gitdiff.ReadWholeLog(context.Background(), r, f.Tip)
			if err != nil {
				err = errors.New(gitWhy("", err))
			}
			return func() {
				if a.commits.log.whole == nil || len(a.commits.log.whole) > 4 {
					a.commits.log.whole = map[string]*logPageEntry{}
				}
				a.commits.log.whole[key] = &logPageEntry{commits: log, err: err}
			}
		})
		return nil, 0, false, nil
	}
	if e.err != nil {
		return nil, 0, true, e.err
	}
	if have {
		return found, len(e.commits), true, nil
	}
	log := e.commits
	a.readOnce("log-find\x00"+key+"\x00"+query, func() func() {
		got := gitdiff.FilterLog(log, query)
		return func() {
			if a.commits.log.found == nil || len(a.commits.log.found) > 32 {
				a.commits.log.found = map[string][]gitdiff.Commit{}
			}
			a.commits.log.found[key+"\x00"+query] = got
		}
	})
	return nil, len(e.commits), false, nil
}

func (a *App) RetryLog(wt core.ID) {
	dir := a.logDir(wt)
	if dir == "" {
		return
	}
	a.commits.mu.Lock()
	defer a.commits.mu.Unlock()
	prefix := dir + "\x00"
	for k, e := range a.commits.log.facts {
		switch {
		case !strings.HasPrefix(k, prefix):
		case e.err != nil:
			delete(a.commits.log.facts, k)
		default:
			e.at = time.Time{}
		}
	}
	for k, e := range a.commits.log.pages {
		if strings.HasPrefix(k, prefix) && e.err != nil {
			delete(a.commits.log.pages, k)
		}
	}
	for k, e := range a.commits.log.whole {
		if strings.HasPrefix(k, prefix) && e.err != nil {
			delete(a.commits.log.whole, k)
		}
	}
	for k, n := range a.commits.log.counts {
		if strings.HasPrefix(k, prefix) && n < 0 {
			delete(a.commits.log.counts, k)
		}
	}
}
