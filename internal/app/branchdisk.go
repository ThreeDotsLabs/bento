package app

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/review"
)

type allList struct {
	key       string
	loaded    bool
	busy      bool
	again     bool
	changes   gitdiff.Changes
	tally     *gitdiff.Tally
	insights  review.Insights
	rank      *rankInput
	rankedGen int
	recount   recount
	diffs     diskDiffs
	err       string
}

type recount struct{ wanted, counted int }

func (r recount) due() bool { return r.wanted != r.counted }

type diskList struct {
	of       []gitdiff.File
	in       *rankInput
	gen      int
	made     bool
	changes  gitdiff.Changes
	tally    *gitdiff.Tally
	insights review.Insights
	recount  recount
	diffs    diskDiffs
}

type diskDiffs struct {
	read    map[string]diskDiff
	reading map[string]bool
}

type diskDiff struct {
	from, content string
	d             gitdiff.FileDiff
	have          bool
	failed        time.Time
}

type onDisk struct {
	changes  gitdiff.Changes
	insights review.Insights
	tally    *gitdiff.Tally
}

type diskStatus struct {
	changes gitdiff.Changes
	read    bool
	in      *rankInput
	ins     review.Insights
	gen     int
	failed  error
	at      time.Time
	reading bool
}

func (a *App) diskStatusOf(wt core.ID) diskStatus {
	if a.noGitAt(wt) {
		return diskStatus{}
	}
	a.changes.mu.Lock()
	w := a.changes.get(wt)
	if !w.loaded && !w.loading && !w.failed {
		a.changes.mu.Unlock()
		a.Changes(wt)
		a.changes.mu.Lock()
	}
	defer a.changes.mu.Unlock()
	w.asked = w.asked || w.stale
	st := diskStatus{changes: w.changes, read: w.loaded, in: w.rank, ins: w.insights, gen: w.rankedGen, at: w.readAt, reading: w.loading || w.insightsBusy}
	if w.failed {
		st.failed = w.err
	}
	return st
}

func (a *App) branchOnDisk(wt core.ID, list core.BranchList) (onDisk, bool) {
	st := a.diskStatusOf(wt)
	a.branches.mu.Lock()
	defer a.branches.mu.Unlock()
	return a.branches.get(wt).onDisk(list, st)
}

func (e *branchEntry) onDisk(list core.BranchList, st diskStatus) (onDisk, bool) {
	if list == core.BranchAll {
		switch {
		case !e.loaded || e.info.Err != "":
			return onDisk{}, false
		case e.info.Point.Ref != "" && e.all.loaded:
			return onDisk{e.all.changes, e.all.insights, e.all.tally}, true
		case e.info.Point.Ref != "" && (st.failed != nil || e.all.err != ""):
			return onDisk{e.changes, e.insights, e.tally}, true
		case e.info.Point.Ref != "":
			return onDisk{}, false
		}
	}
	if !st.read {
		return onDisk{}, false
	}
	e.disk.make(st)
	return onDisk{e.disk.changes, e.disk.insights, e.disk.tally}, true
}

func (l *diskList) make(st diskStatus) {
	ranked := st.in != nil && sameFiles(st.in.files, st.changes.Files)
	due := l.recount.due() && ranked
	if l.made && !due && sameFiles(l.of, st.changes.Files) && l.in == st.in && l.gen == st.gen {
		return
	}
	anew := due || l.gen != st.gen
	if !l.made || !sameFiles(l.of, st.changes.Files) {
		l.changes = st.changes
		l.changes.Files = make([]gitdiff.File, len(st.changes.Files))
		for i, f := range st.changes.Files {
			l.changes.Files[i] = branchFile(f)
		}
		t := l.changes.Tally()
		l.tally = &t
	}
	l.of, l.in, l.gen, l.made = st.changes.Files, st.in, st.gen, true
	if st.in == nil {
		return
	}
	old := l.insights.Scores
	l.insights = st.ins
	if !anew {
		l.insights.Scores = review.HoldPlaces(old, st.ins.Scores)
	}
	if due {
		l.recount.counted = l.recount.wanted
	}
}

func branchFile(f gitdiff.File) gitdiff.File {
	if f.Kind == gitdiff.Untracked {
		f.Kind = gitdiff.Added
	}
	if f.Binary {
		f.Added, f.Deleted = -1, -1
	}
	return f
}

func sameFiles(a, b []gitdiff.File) bool {
	return len(a) == len(b) && (len(a) == 0 || &a[0] == &b[0])
}

func (e *branchEntry) tellDisk(st diskStatus, info *gitdiff.BranchInfo) {
	disk, _ := e.onDisk(core.BranchUncommitted, st)
	all, _ := e.onDisk(core.BranchAll, st)
	info.Uncommitted, info.All = disk.tally, all.tally
	info.Reading = e.busy || e.checking || e.all.busy || st.reading
	info.DiskErr = e.all.err
	if st.failed != nil {
		info.DiskErr = upperFirst(gitWhy("", st.failed))
	}
}

func statusKey(ch gitdiff.Changes, in *rankInput) string {
	sum := sha1.New()
	io.WriteString(sum, ch.Head)
	for _, f := range ch.Files {
		fmt.Fprintf(sum, "\x00%s\x00%s\x00%s\x00%s\x00%s\x00%s\x00%d %d %d", f.Path, f.OldPath, f.Kind, f.NewMode, in.hashes[f.Path], in.stamps[f.Path], f.Added, f.Deleted, f.Size)
	}
	return hex.EncodeToString(sum.Sum(nil))
}

func (a *App) readBranchDisk(wtID core.ID) {
	if a.noGitAt(wtID) {
		return
	}
	sp, _, ok := a.worktreeOf(wtID)
	dir, inState := a.worktreeDir(wtID)
	if !ok || !inState {
		return
	}
	a.changes.mu.Lock()
	w := a.changes.get(wtID)
	ch, in, ready := w.changes, w.rank, w.loaded && w.insightsOK && w.rank != nil
	ready = ready && sameFiles(ch.Files, in.files)
	a.changes.mu.Unlock()
	if !ready {
		return
	}
	a.settleMarks(wtID, ch)
	disk := statusKey(ch, in)
	a.branches.mu.Lock()
	e, seen := a.branches.byWT[wtID]
	if !seen || !e.loaded || e.info.Err != "" || e.info.Point.Ref == "" {
		if seen {
			e.dropAll()
		}
		a.branches.mu.Unlock()
		return
	}
	branch := e.key
	key := branch + "\x00" + disk
	switch {
	case e.all.busy:
		e.all.again = true
		a.branches.mu.Unlock()
		return
	case e.all.loaded && e.all.key == key && !e.all.recount.due() && e.all.err == "" && !in.unsure:
		a.branches.mu.Unlock()
		return
	}
	e.all.busy = true
	wanted := e.all.recount.wanted
	point, committed, committedIn := e.info.Point, e.changes, e.rank
	a.branches.mu.Unlock()
	rules, gen := a.reviewRules(), a.rankGen
	a.background(func() {
		ctx, r := context.Background(), a.gitAt(dir)
		list, allIn, err := readAll(ctx, r, point, ch, committed, in, committedIn)
		var ins review.Insights
		if err == nil {
			ins = allIn.rank(rules.withSpace(a.Files, sp.Path))
		}
		a.post(func() {
			a.branches.mu.Lock()
			e := a.branches.get(wtID)
			again := e.all.again || e.key != branch
			e.all.busy, e.all.again = false, false
			switch {
			case e.key != branch:
			case err != nil:
				e.all.err = upperFirst(gitWhy("", err))
			default:
				if wanted == e.all.recount.counted && e.all.rankedGen == gen {
					ins.Scores = review.HoldPlaces(e.all.insights.Scores, ins.Scores)
				}
				e.all.key, e.all.loaded, e.all.err, e.all.recount.counted = key, true, "", wanted
				t := list.Tally()
				e.all.changes, e.all.tally, e.all.insights, e.all.rank, e.all.rankedGen = list, &t, ins, allIn, gen
			}
			a.branches.mu.Unlock()
			if again {
				a.readBranchDisk(wtID)
			}
			if gen < a.rankGen {
				a.rerank(sp.Path)
			}
		})
	})
}

func (e *branchEntry) dropAll() {
	e.all = allList{again: e.all.again, busy: e.all.busy, recount: e.all.recount, diffs: e.all.diffs}
	e.all.recount.wanted++
}

func (a *App) settleMarks(wtID core.ID, st gitdiff.Changes) {
	wt, ok := a.State.Worktree(wtID)
	if !ok || !slices.ContainsFunc(wt.Review.Marks, func(m core.ReviewMark) bool { return strings.HasPrefix(m.Path, core.AllMarkPrefix) }) {
		return
	}
	a.branches.mu.Lock()
	e := a.branches.get(wtID)
	ch, hashes, ready := e.changes, e.insights.Hashes, e.loaded && e.info.Err == "" && e.info.Point.Head != "" && e.info.Point.Head == st.Head
	a.branches.mu.Unlock()
	if !ready {
		return
	}
	loose := make(map[string]bool, len(st.Files))
	for _, f := range st.Files {
		loose[f.Path] = true
	}
	listed := make(map[string]gitdiff.File, len(ch.Files))
	for _, f := range ch.Files {
		listed[f.Path] = f
	}
	cmd := core.SetMarks{WorktreeID: wtID}
	for _, m := range wt.Review.Marks {
		p, all := strings.CutPrefix(m.Path, core.AllMarkPrefix)
		f, ok := listed[p]
		if !all || !ok || loose[p] {
			continue
		}
		same := m.Hash != "" && m.Hash == hashes[p]
		if c := ch.ContentOf(f); c != "" && m.Content != "" {
			same = m.Content == c
		}
		if !same {
			continue
		}
		cmd.Paths = append(cmd.Paths, m.Path, core.BranchMarkPrefix+p)
		m.Path = core.BranchMarkPrefix + p
		cmd.Marks = append(cmd.Marks, m)
	}
	if len(cmd.Paths) > 0 {
		a.apply(a.now(), cmd)
	}
}

func readAll(ctx context.Context, r git.Repo, point gitdiff.BranchPoint, st, committed gitdiff.Changes, disk, branch *rankInput) (gitdiff.Changes, *rankInput, error) {
	if branch == nil {
		branch = &rankInput{}
	}
	if len(st.Files) == 0 && st.Head == point.Head {
		committed.Head, committed.Branch, committed.Open = st.Head, st.Branch, st.Open
		return committed, branch, nil
	}
	ch, hashes, err := gitdiff.DiskChanges(ctx, r, point.MergeBase, st, committed, branch.hashes)
	if err != nil {
		return gitdiff.Changes{}, nil, err
	}
	in := &rankInput{files: ch.Files, attributes: disk.attributes, hashes: hashes, history: map[string]gitdiff.PathHistory{}, headers: map[string]string{}, untouched: disk.untouched}
	in.whitespace, _ = gitdiff.DiskWhitespaceOnly(ctx, r, point.MergeBase, ch.Files)
	loose := make(map[string]bool, len(st.Files))
	for _, f := range st.Files {
		loose[f.Path] = true
	}
	for _, f := range ch.Files {
		if hashes[f.Path] == "" && disk.hashes[f.Path] != "" {
			hashes[f.Path] = disk.hashes[f.Path]
		}
		from := branch
		if loose[f.Path] {
			from = disk
		}
		if h, ok := from.history[f.Path]; ok {
			in.history[f.Path] = h
		}
		if h := from.headers[f.Path]; h != "" {
			in.headers[f.Path] = h
		}
	}
	return ch, in, nil
}

func (a *App) branchDiskDiff(wt core.ID, list core.BranchList, path string) (gitdiff.FileDiff, bool) {
	if list == core.BranchUncommitted && !a.State.Settings.ChangesStaged {
		return a.Diff(wt, path)
	}
	dir, ok := a.worktreeDir(wt)
	if !ok || a.noGitAt(wt) {
		return gitdiff.FileDiff{}, false
	}
	st := a.diskStatusOf(wt)
	a.branches.mu.Lock()
	e := a.branches.get(wt)
	l, ok := e.onDisk(list, st)
	if !ok {
		a.branches.mu.Unlock()
		return gitdiff.FileDiff{}, false
	}
	want := diskDiff{content: l.insights.Hashes[path]}
	if st.in != nil {
		want.content += "\x00" + st.in.stamps[path]
		if st.in.unsure {
			want.content += "\x00" + st.at.String()
		}
	}
	diffs := &e.disk.diffs
	if list == core.BranchAll {
		diffs, want.from = &e.all.diffs, e.info.Point.MergeBase
	}
	got, asked := diffs.read[path]
	fresh := asked && got.from == want.from && got.content == want.content && (got.failed.IsZero() || got.failed.Equal(st.at))
	start := !fresh && !diffs.reading[path]
	if start {
		if diffs.reading == nil {
			diffs.reading, diffs.read = map[string]bool{}, map[string]diskDiff{}
		}
		diffs.reading[path] = true
	}
	a.branches.mu.Unlock()
	if start {
		a.background(func() {
			var d gitdiff.FileDiff
			var err error
			if want.from == "" {
				d, err = gitdiff.Diff(context.Background(), a.gitAt(dir), path, gitdiff.AgainstHead)
			} else {
				d, err = gitdiff.DiskDiff(context.Background(), a.gitAt(dir), want.from, path)
			}
			a.post(func() {
				a.branches.mu.Lock()
				defer a.branches.mu.Unlock()
				delete(diffs.reading, path)
				if want.d, want.have = d, true; err != nil {
					was := diffs.read[path]
					want.d, want.have, want.failed = was.d, was.have && was.from == want.from, st.at
				}
				diffs.read[path] = want
			})
		})
	}
	return got.d, got.have && got.from == want.from
}
