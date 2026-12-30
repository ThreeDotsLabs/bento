package app

import (
	"context"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/review"
	"github.com/ThreeDotsLabs/bento/internal/spaceconfig"
)

const maxGitattributes = 1 << 20

type reviewSetup struct {
	cfg      review.Config
	own      []review.Pattern
	disabled []string
}

func (a *App) reviewRules() reviewSetup {
	s := a.State.Settings.Review
	setup := reviewSetup{cfg: review.Config{Rules: map[review.Rule]review.RuleSetting{}, SignalsOff: map[review.Signal]bool{}}}
	for name, r := range s.Rules {
		setup.cfg.Rules[review.Rule(name)] = review.RuleSetting{Effect: review.Effect(r.Effect), Points: r.Points}
	}
	for _, sig := range s.SignalsOff {
		setup.cfg.SignalsOff[review.Signal(sig)] = true
	}
	return setup
}

func (setup reviewSetup) withSpace(fsys files.FS, root string) reviewSetup {
	if root == "" {
		return setup
	}
	sc, err := spaceconfig.Load(fsys, expandPath(fsys, root))
	if err != nil {
		return setup
	}
	for name, r := range sc.Review.Rules {
		setup.cfg.Rules[review.Rule(name)] = review.RuleSetting{Effect: review.Effect(r.Effect), Points: r.Points}
	}
	for _, p := range sc.Review.Patterns {
		from := review.FromProject
		if !p.Team() {
			from = review.FromLocal
		}
		setup.own = append(setup.own, review.Pattern{Glob: p.Glob, Is: review.Is(p.Is), From: from})
	}
	for _, d := range sc.Review.Disabled {
		setup.disabled = append(setup.disabled, d.Glob)
	}
	return setup
}

func (s reviewSetup) patterns(attributes []review.Pattern) review.PatternSet {
	all := append(append(append([]review.Pattern(nil), s.own...), attributes...), review.BuiltinPatterns()...)
	return review.NewPatternSet(all, s.disabled)
}

type rankInput struct {
	files      []gitdiff.File
	attributes []review.Pattern
	history    map[string]gitdiff.PathHistory
	hashes     map[string]string
	whitespace map[string]bool
	headers    map[string]string
	untouched  map[string]time.Time
	stamps     map[string]string
	unsure     bool
}

func (in *rankInput) rank(s reviewSetup) review.Insights {
	set := s.patterns(in.attributes)
	inputs := make([]review.Input, 0, len(in.files))
	for _, f := range in.files {
		f.WhitespaceOnly = in.whitespace[f.Path]
		ri := review.Input{File: f, Hash: in.hashes[f.Path], Header: in.headers[f.Path], Untouched: in.untouched[f.Path]}
		ri.Pattern, _ = set.Match(f.Path)
		if ri.Pattern.Is == review.IsAlways {
			ri.Beneath, _ = set.Beneath(f.Path)
		}
		if h, ok := in.history[f.Path]; ok {
			ri.History, ri.HasHist = h, true
		}
		inputs = append(inputs, ri)
	}
	return review.Insights{Scores: review.Rank(inputs, time.Now(), s.cfg), Hashes: in.hashes}
}

func loadGitattributes(fsys files.FS, ctx context.Context, r git.Changes, dir string) []review.Pattern {
	tracked, err := gitdiff.TrackedFiles(ctx, r, gitdiff.GitattributesPathspecs...)
	if err != nil {
		return nil
	}
	var patterns []review.Pattern
	for _, f := range tracked {
		b, err := files.ReadUnder(fsys, dir, f, maxGitattributes)
		if err != nil {
			continue
		}
		patterns = append(patterns, review.ParseGitattributes(f, b)...)
	}
	return patterns
}

func worktreeInput(fsys files.FS, ctx context.Context, r git.Repo, dir string, ch gitdiff.Changes, repo *insightsCache) *rankInput {
	files := ch.Files
	in := &rankInput{files: files, attributes: repo.attributes, history: repo.history, headers: map[string]string{}, untouched: map[string]time.Time{}}
	in.hashes, _ = gitdiff.DiffHashes(fsys, ctx, r, dir, ch)
	in.whitespace, _ = gitdiff.WhitespaceOnly(ctx, r, files)
	var unknown []string
	for _, f := range files {
		if f.Kind != gitdiff.Deleted && (f.Binary || in.hashes[f.Path] == "") {
			unknown = append(unknown, f.Path)
		}
	}
	var err error
	in.stamps, err = gitdiff.DiskStamps(fsys, dir, unknown)
	in.unsure = err != nil
	for _, f := range files {
		if f.Kind != gitdiff.Deleted {
			if h := review.GeneratedHeader(fsys, dir, f.Path); h != "" {
				in.headers[f.Path] = h
			}
		}
		if _, ok := repo.history[f.Path]; !ok && len(files) <= 50 && f.Kind != gitdiff.Untracked && f.Kind != gitdiff.Added {
			in.untouched[f.Path], _ = gitdiff.LastChange(ctx, r, f.Path)
		}
	}
	return in
}

func rangeInput(fsys files.FS, ctx context.Context, r git.Repo, dir string, ch gitdiff.Changes, base, head string, history map[string]gitdiff.PathHistory) *rankInput {
	in := &rankInput{files: ch.Files, attributes: loadGitattributes(fsys, ctx, r, dir), history: newInsightsCache("", history, nil, ch.Files, time.Time{}).history, headers: map[string]string{}}
	in.hashes, _ = gitdiff.RangeDiffHashes(ctx, r, base, head)
	in.whitespace, _ = gitdiff.RangeWhitespaceOnly(ctx, r, base, head, ch.Files)
	var blobs []string
	for _, f := range ch.Files {
		blobs = append(blobs, f.Blob)
	}
	heads, _ := gitdiff.ReadBlobHeads(ctx, r, blobs, 4096)
	for _, f := range ch.Files {
		if h := review.GeneratedHeaderIn(heads[f.Blob]); h != "" && f.Blob != "" {
			in.headers[f.Path] = h
		}
	}
	return in
}

func (a *App) rerank(root string) {
	a.rankGen++
	gen := a.rankGen
	spaceOf := func(id core.ID) string {
		for _, sp := range a.State.Spaces {
			if sp.ID == id {
				return sp.Path
			}
		}
		return ""
	}
	spaceOfWT := func(id core.ID) string {
		sp, _, ok := a.worktreeOf(id)
		if !ok {
			return ""
		}
		return sp.Path
	}
	matches := func(path string) bool {
		return root == "" || path != "" && expandPath(a.Files, path) == expandPath(a.Files, root)
	}

	type job struct {
		in   *rankInput
		path string
		done func(*rankInput, review.Insights)
	}
	var jobs []job

	a.changes.mu.Lock()
	var wts []core.ID
	for id, w := range a.changes.byWT {
		if w.rank != nil {
			wts = append(wts, id)
		}
	}
	a.changes.mu.Unlock()
	for _, id := range wts {
		path := spaceOfWT(id)
		if !matches(path) {
			continue
		}
		a.changes.mu.Lock()
		in := a.changes.get(id).rank
		a.changes.mu.Unlock()
		jobs = append(jobs, job{in, path, func(in *rankInput, ins review.Insights) {
			a.changes.mu.Lock()
			defer a.changes.mu.Unlock()
			if w := a.changes.get(id); w.rank == in && gen >= w.rankedGen {
				w.insights, w.rankedGen = ins, gen
			}
		}})
	}

	a.branches.mu.Lock()
	var branchWTs []core.ID
	for id, e := range a.branches.byWT {
		if e.rank != nil {
			branchWTs = append(branchWTs, id)
		}
	}
	a.branches.mu.Unlock()
	for _, id := range branchWTs {
		path := spaceOfWT(id)
		if !matches(path) {
			continue
		}
		a.branches.mu.Lock()
		in, all := a.branches.get(id).rank, a.branches.get(id).all.rank
		a.branches.mu.Unlock()
		jobs = append(jobs, job{in, path, func(in *rankInput, ins review.Insights) {
			a.branches.mu.Lock()
			defer a.branches.mu.Unlock()
			if e := a.branches.get(id); e.rank == in && gen >= e.rankedGen {
				e.insights, e.rankedGen = ins, gen
				if e.all.rank == in {
					e.all.insights, e.all.rankedGen = ins, gen
				}
			}
		}})
		if all == nil || all == in {
			continue
		}
		jobs = append(jobs, job{all, path, func(in *rankInput, ins review.Insights) {
			a.branches.mu.Lock()
			defer a.branches.mu.Unlock()
			if e := a.branches.get(id); e.all.rank == in && gen >= e.all.rankedGen {
				e.all.insights, e.all.rankedGen = ins, gen
			}
		}})
	}

	type prKey struct {
		space  core.ID
		number int
	}
	a.pulls.mu.Lock()
	var prs []prKey
	for spID, s := range a.pulls.bySpace {
		for n, e := range s.byNumber {
			if e.rank != nil {
				prs = append(prs, prKey{spID, n})
			}
		}
	}
	a.pulls.mu.Unlock()
	for _, k := range prs {
		path := spaceOf(k.space)
		if !matches(path) {
			continue
		}
		a.pulls.mu.Lock()
		in := a.pulls.space(k.space).entry(k.number).rank
		a.pulls.mu.Unlock()
		jobs = append(jobs, job{in, path, func(in *rankInput, ins review.Insights) {
			a.pulls.mu.Lock()
			defer a.pulls.mu.Unlock()
			if e := a.pulls.space(k.space).entry(k.number); e.rank == in && gen >= e.rankedGen {
				e.insights, e.rankedGen = ins, gen
			}
		}})
	}

	for _, j := range jobs {
		rules := a.reviewRules()
		a.background(func() {
			ins := j.in.rank(rules.withSpace(a.Files, j.path))
			a.post(func() { j.done(j.in, ins) })
		})
	}
}
