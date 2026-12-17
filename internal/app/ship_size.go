package app

import (
	"context"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/review"
)

const (
	githubDiffFiles     = 300
	githubDiffLines     = 20000
	githubFileLines     = 20000
	githubFileAutoLines = 400
	githubListedCommits = 250
	githubAPIFiles      = 3000
)

const githubLimitsURL = "https://docs.github.com/en/repositories/creating-and-managing-repositories/repository-limits"

type shipKind string

const (
	kindHandWritten shipKind = "hand_written"
	kindTests       shipKind = "tests"
	kindGenerated   shipKind = "generated"
	kindVendored    shipKind = "vendored"
)

var shipKinds = []shipKind{kindHandWritten, kindTests, kindGenerated, kindVendored}

type sizeOfKind struct {
	Files   int `json:"files"`
	Added   int `json:"lines_added"`
	Deleted int `json:"lines_deleted"`
}

type shipSize struct {
	Kinds        map[shipKind]sizeOfKind
	Files        int
	Lines        int
	Commits      int
	Biggest      string
	BiggestLines int
}

func (s shipSize) readFiles() int {
	return s.Files - s.Kinds[kindGenerated].Files - s.Kinds[kindVendored].Files
}

func shipKindOf(set review.PatternSet, p, head string, confirmed bool) shipKind {
	pat, _ := set.Match(p)
	if pat.Is == review.IsAlways {
		pat, _ = set.Beneath(p)
	}
	switch {
	case pat.Is == review.IsVendored:
		return kindVendored
	case pat.Is == review.IsGenerated, pat.Is == review.IsLock, head != "", confirmed:
		return kindGenerated
	case review.KindOf(p) == review.KindTest:
		return kindTests
	}
	return kindHandWritten
}

func readShipSize(fsys files.FS, ctx context.Context, g git.Repo, dir string, set review.PatternSet, r *shipRead) shipSize {
	type entry struct {
		f    gitdiff.File
		head string
	}
	files := map[string]*entry{}
	add := func(f gitdiff.File, head string) {
		if e, ok := files[f.Path]; ok {
			e.f.Added += max(f.Added, 0)
			e.f.Deleted += max(f.Deleted, 0)
			return
		}
		f.Added, f.Deleted = max(f.Added, 0), max(f.Deleted, 0)
		files[f.Path] = &entry{f: f, head: head}
	}
	size := shipSize{Kinds: map[shipKind]sizeOfKind{}}
	if r.baseRef != "" && r.head != "" {
		if ch, err := gitdiff.RangeChanges(ctx, g, r.baseRef, r.head); err == nil {
			var blobs []string
			for _, f := range ch.Files {
				blobs = append(blobs, f.Blob)
			}
			heads, _ := gitdiff.ReadBlobHeads(ctx, g, blobs, 4096)
			for _, f := range ch.Files {
				add(f, review.GeneratedHeaderIn(heads[f.Blob]))
			}
		}
	}
	byPath := map[string]gitdiff.File{}
	for _, f := range r.files {
		byPath[f.Path] = f
	}
	for _, p := range r.draft {
		f, ok := byPath[p]
		if !ok {
			continue
		}
		head := ""
		if f.Kind != gitdiff.Deleted {
			head = review.GeneratedHeader(fsys, dir, p)
		}
		add(f, head)
	}
	confirmed := map[string]bool{}
	for _, l := range r.generated {
		for _, f := range l.Files {
			if f.Confirmed() {
				confirmed[f.Path] = true
			}
		}
	}
	for p, e := range files {
		k := shipKindOf(set, p, e.head, confirmed[p])
		s := size.Kinds[k]
		s.Files++
		s.Added += e.f.Added
		s.Deleted += e.f.Deleted
		size.Kinds[k] = s
		size.Files++
		lines := e.f.Added + e.f.Deleted
		size.Lines += lines
		if lines > size.BiggestLines || lines == size.BiggestLines && p < size.Biggest {
			size.Biggest, size.BiggestLines = p, lines
		}
	}
	for _, c := range r.commits {
		if c.OID != "" {
			size.Commits++
		}
	}
	if len(r.draft) > 0 {
		size.Commits++
	}
	return size
}

type shipSizeOut struct {
	Files   int                     `json:"files"`
	Lines   int                     `json:"lines_changed"`
	Commits int                     `json:"commits"`
	ByKind  map[shipKind]sizeOfKind `json:"by_kind"`
	GitHub  githubLimitsOut         `json:"github_pull_request_page"`
	Over    []string                `json:"over_githubs_limits,omitempty"`
	Split   string                  `json:"if_you_split,omitempty"`
}

type githubLimitsOut struct {
	DiffFiles        int    `json:"shows_at_most_files"`
	DiffLines        int    `json:"shows_at_most_lines"`
	FileLines        int    `json:"shows_a_file_up_to_lines"`
	FileLinesAtFirst int    `json:"loads_of_a_file_at_first_lines"`
	Commits          int    `json:"lists_at_most_commits"`
	Source           string `json:"source"`
}

func sizeOut(size shipSize, f resolvedForge) *shipSizeOut {
	out := &shipSizeOut{Files: size.Files, Lines: size.Lines, Commits: size.Commits, ByKind: map[shipKind]sizeOfKind{},
		GitHub: githubLimitsOut{DiffFiles: githubDiffFiles, DiffLines: githubDiffLines, FileLines: githubFileLines,
			FileLinesAtFirst: githubFileAutoLines, Commits: githubListedCommits, Source: githubLimitsURL}}
	for _, k := range shipKinds {
		out.ByKind[k] = size.Kinds[k]
	}
	if maxDiff := f.Limits().MaxDiffFiles; maxDiff > 0 && size.Files > maxDiff {
		w := f.Words()
		out.Over = append(out.Over, fmt.Sprintf("%s files: %s's %s page shows %d of them", core.Thousands(size.Files), w.Site, w.PR, maxDiff))
	}
	if size.Lines > githubDiffLines {
		out.Over = append(out.Over, fmt.Sprintf("%s changed lines: the page loads at most %s", core.Thousands(size.Lines), core.Thousands(githubDiffLines)))
	}
	if size.BiggestLines > githubFileLines {
		out.Over = append(out.Over, fmt.Sprintf("%s changes %s lines: the page does not show a file's diff past %s", size.Biggest, core.Thousands(size.BiggestLines), core.Thousands(githubFileLines)))
	}
	if size.Commits > githubListedCommits {
		out.Over = append(out.Over, fmt.Sprintf("%d commits: the page lists %d", size.Commits, githubListedCommits))
	}
	gen := size.Kinds[kindGenerated].Files + size.Kinds[kindVendored].Files
	if len(out.Over) > 0 || gen > 0 && gen < size.Files {
		out.Split = "Yours to decide: the generated or vendored files as a commit of their own (the user's tree folds it), or a second worktree whose pull request is stacked on this one (open_pr.base its branch). If you split, say why in request_approval's summary: the user reads it on the card."
	}
	return out
}

const (
	scanSayAfter = 300 * time.Millisecond
	scanSayEvery = 200 * time.Millisecond
)

type scanReport struct {
	done         atomic.Int64
	stop, exited chan struct{}
}

func (a *App) scanProgress(wt, pane core.ID, lines int) *scanReport {
	r := &scanReport{}
	if lines <= 0 || a.World.Now != nil {
		return r
	}
	r.stop, r.exited = make(chan struct{}), make(chan struct{})
	crash.Go("saying how far the secret scan got", func() {
		defer close(r.exited)
		t := time.NewTimer(scanSayAfter)
		defer t.Stop()
		said := false
		for {
			select {
			case <-r.stop:
				if said {
					a.post(func() { a.apply(a.now(), core.SetShipScan{WorktreeID: wt}) })
				}
				return
			case <-t.C:
				said = true
				done := int(r.done.Load())
				a.postIfRoom(func() { a.apply(a.now(), core.SetShipScan{WorktreeID: wt, Pane: pane, Lines: lines, Done: done}) })
				t.Reset(scanSayEvery)
			}
		}
	})
	return r
}

func (r *scanReport) read(n int) { r.done.Add(int64(n)) }

func (r *scanReport) end() {
	if r.stop == nil {
		return
	}
	close(r.stop)
	<-r.exited
}
