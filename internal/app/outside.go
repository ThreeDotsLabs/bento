package app

import (
	"errors"
	"log"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/fswatch"
	"github.com/ThreeDotsLabs/bento/internal/outside"
)

const OutsideRetry = time.Minute

const OutsideFirstWait = 20 * time.Second

type outsideReading struct {
	started   bool
	startedAt time.Time
	waited    bool
	runs      []*outsideRun
	saveSaid  bool

	mu      sync.Mutex
	results []outsideResult
}

type outsideRun struct {
	src             outside.Source
	looking, looked bool
	watcher         fswatch.Source
	retryAt         time.Time
	trouble         string
	said            bool
}

type outsideResult struct {
	run     *outsideRun
	read    outside.Read
	look    bool
	watcher fswatch.Source
}

func (a *App) tickOutside(now time.Time) {
	o := &a.outside
	if !o.started {
		if len(a.OutsideReaders) == 0 {
			return
		}
		o.started, o.startedAt = true, now
		for _, src := range a.OutsideReaders {
			o.runs = append(o.runs, &outsideRun{src: src})
		}
	}
	a.drainOutside(now)
	for _, run := range o.runs {
		if !run.looking && run.watcher == nil && !now.Before(run.retryAt) {
			a.lookOutside(run)
		}
	}
	a.drainOutside(now)
	if !o.waited && (!now.Before(o.startedAt.Add(OutsideFirstWait)) || !o.firstLookPending()) {
		o.waited = true
	}
}

func (a *App) usageWaitsForOutside() bool {
	return a.outside.started && !a.outside.waited
}

func (o *outsideReading) firstLookPending() bool {
	for _, run := range o.runs {
		if !run.looked {
			return true
		}
	}
	return false
}

func (a *App) outsideWake() (time.Time, bool) {
	var t time.Time
	for _, run := range a.outside.runs {
		if !run.looking && run.watcher == nil && !run.retryAt.IsZero() && (t.IsZero() || run.retryAt.Before(t)) {
			t = run.retryAt
		}
	}
	if a.usageWaitsForOutside() {
		if end := a.outside.startedAt.Add(OutsideFirstWait); t.IsZero() || end.Before(t) {
			t = end
		}
	}
	return t, !t.IsZero()
}

func (a *App) lookOutside(run *outsideRun) {
	run.looking = true
	src, newWatcher := run.src, a.NewWatcher
	a.background(func() {
		read := src.ReadAll()
		var w fswatch.Source
		if !read.Missing && !read.Unreadable && newWatcher != nil {
			var err error
			if w, err = newWatcher([]string{src.Folder()}); err != nil && !errors.Is(err, fswatch.ErrUnsupported) {
				log.Printf("watching %s: %v", src.Folder(), err)
			}
		}
		a.outsideFound(outsideResult{run: run, read: read, look: true, watcher: w})
	})
}

func (a *App) watchOutside(run *outsideRun, w fswatch.Source) {
	src := run.src
	trouble := run.trouble
	crash.Go("reading "+src.Folder(), func() {
		for batch := range w.Events() {
			var read outside.Read
			if paths, rescan := outsidePaths(batch); rescan {
				read = src.ReadAll()
			} else {
				read = src.ReadChanged(paths)
			}
			if len(read.Answers) == 0 && read.Trouble == trouble && read.SaveErr == nil {
				continue
			}
			trouble = read.Trouble
			a.outsideFound(outsideResult{run: run, read: read})
		}
	})
}

func (a *App) outsideFound(r outsideResult) {
	o := &a.outside
	o.mu.Lock()
	o.results = append(o.results, r)
	o.mu.Unlock()
	if a.OnOutput != nil {
		a.OnOutput()
	}
}

func outsidePaths(batch []fswatch.Event) ([]string, bool) {
	var paths []string
	for _, ev := range batch {
		if ev.Op&fswatch.MustRescan != 0 {
			return nil, true
		}
		if ev.Op&fswatch.IsDir == 0 {
			paths = append(paths, ev.Path)
		}
	}
	return paths, false
}

func (a *App) drainOutside(now time.Time) {
	o := &a.outside
	o.mu.Lock()
	results := o.results
	o.results = nil
	o.mu.Unlock()
	for _, r := range results {
		run := r.run
		a.outsideRead(run, r.read, now)
		if !r.look {
			continue
		}
		run.looking, run.looked = false, true
		if r.watcher == nil {
			run.retryAt = now.Add(OutsideRetry)
			continue
		}
		run.watcher = r.watcher
		a.watchOutside(run, r.watcher)
	}
}

func (a *App) outsideRead(run *outsideRun, read outside.Read, now time.Time) {
	if !run.said || read.Trouble != run.trouble {
		run.said, run.trouble = true, read.Trouble
		a.apply(now, core.ReportOutsideReader{Agent: run.src.Agent(), Folder: run.src.Folder(), Trouble: read.Trouble, At: now})
	}
	for _, c := range read.Answers {
		a.apply(now, c)
	}
	if read.SaveErr != nil && !a.outside.saveSaid {
		a.outside.saveSaid = true
		log.Printf("keeping where the reader of %s is: %v", run.src.Folder(), read.SaveErr)
	}
}

func (a *App) closeOutside() {
	for _, run := range a.outside.runs {
		if run.watcher != nil {
			_ = run.watcher.Close()
			run.watcher = nil
		}
		if err := run.src.Save(); err != nil {
			log.Printf("keeping where the reader of %s is: %v", run.src.Folder(), err)
		}
	}
}
