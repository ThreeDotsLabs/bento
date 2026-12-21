package gitdiff

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/git"
)

type UpdateStep string

const (
	UpdateFetch UpdateStep = "fetch"
	UpdateApply UpdateStep = "apply"
)

type Update struct {
	Fetch Target
	Ref   string
	How   git.MergeHow
	Own   bool
	Main  *MainAct
}

type UpdateResult struct {
	Err                 error
	Output              string
	Stopped             UpdateStep
	NoBranch            bool
	Incoming, Own       int
	Conflicts           []string
	Before, After, Onto string
	InTheWay            []string
	InTheWayOwn         map[string]string
	Branch              string
	Open                string
}

func openOperation(op git.Operation) string {
	return map[git.Operation]string{git.Rebasing: "rebase", git.Merging: "merge", git.CherryPicking: "cherry-pick", git.Reverting: "revert"}[op]
}

func RunUpdate(fsys files.FS, ctx context.Context, r git.Real, u Update, hooks string, began func(UpdateStep, time.Time)) UpdateResult {
	var res UpdateResult
	h, err := r.Head(ctx)
	if err != nil {
		res.Err, res.Output, res.Stopped = err, git.OutputOf(err), UpdateApply
		return res
	}
	if open := openOperation(h.Open); open != "" && !u.Own {
		if o, ok, _ := readOwnUpdate(fsys, ctx, r); ok && o.ownOf(h) {
			u.Own = true
		}
	}
	if open := openOperation(h.Open); open != "" && !u.Own {
		res.Open, res.Stopped = open, UpdateApply
		res.Err = errors.New("a " + open + " is open in the checkout")
		res.Output = res.Err.Error()
		return res
	}
	if u.Fetch.Branch != "" {
		began(UpdateFetch, time.Now())
		if err := FetchBranch(ctx, r, u.Fetch); err != nil {
			res.Err, res.Output, res.Stopped = err, cmp.Or(git.OutputOf(err), err.Error()), UpdateFetch
			res.NoBranch = errors.Is(err, git.ErrNoRemoteRef)
			return res
		}
	}
	began(UpdateApply, time.Now())
	ids, err := resolve(ctx, r, u.Ref)
	if err == nil && h.Oid != "" {
		if c, err := compare(ctx, r, h.Oid, ids[0]); err == nil {
			res.Incoming, res.Own = c.OnlyB, c.OnlyA
		}
		if h.Open == git.NoOperation {
			if lookStops(ctx, r, h.Oid, ids[0], u, &res) {
				return res
			}
			now, err := r.Head(ctx)
			if err != nil {
				res.Err, res.Output, res.Stopped = err, git.OutputOf(err), UpdateApply
				return res
			}
			if open := openOperation(now.Open); open != "" {
				res.Open, res.Stopped = open, UpdateApply
				res.Err = errors.New("a " + open + " is open in the checkout")
				res.Output = res.Err.Error()
				return res
			}
			if now.Oid != h.Oid && lookStops(ctx, r, now.Oid, ids[0], u, &res) {
				return res
			}
			h = now
		}
	}
	res.Before = string(h.Oid)
	if h.Open != git.NoOperation {
		res.Before = string(beganFrom(h))
	}
	if len(ids) > 0 {
		res.Onto = string(ids[0])
	}
	runAs := mergeRunsAs(ctx, r, h.Oid, res.Onto, u.How)
	_ = keepOwnUpdate(fsys, ctx, r, OwnUpdate{Op: updateOp(u.How), From: res.Before, Onto: res.Onto, Began: time.Now(), Main: mainWithDirty(ctx, r, u.Main)})
	defer settleOwnUpdate(fsys, ctx, r)
	res.Output, err = runMerge(ctx, r, u.Ref, res.Onto, runAs, hooks)
	if err != nil && runAs == git.MergeFastForward && u.How == git.MergeCommit && res.Onto != "" {
		if now, herr := r.Head(ctx); herr == nil && now.Open == git.NoOperation && now.Oid != h.Oid {
			if lookStops(ctx, r, now.Oid, git.Oid(res.Onto), u, &res) {
				return res
			}
			res.Before = string(now.Oid)
			res.Output, err = runMerge(ctx, r, u.Ref, res.Onto, git.MergeCommit, hooks)
		}
	}
	if err != nil {
		res.Err, res.Stopped = err, UpdateApply
		var c *git.ConflictError
		if errors.As(err, &c) {
			res.Conflicts = c.Paths
		}
		return res
	}
	res.After, _ = Head(ctx, r)
	return res
}

func updateOp(how git.MergeHow) string {
	if how == git.Rebase {
		return "rebase"
	}
	return "merge"
}

func settleOwnUpdate(fsys files.FS, ctx context.Context, r git.Real) {
	if h, err := r.Head(ctx); err == nil && openOperation(h.Open) == "" {
		_ = forgetOwnUpdate(fsys, ctx, r)
	}
}

func runMerge(ctx context.Context, r git.Real, ref, at string, how git.MergeHow, hooks string) (string, error) {
	op := r.Merge(ctx, git.Ref(ref), git.Oid(at), how, hooks)
	var out strings.Builder
	for e := range op.Events() {
		if o, ok := e.(git.Output); ok {
			out.WriteString(o.Text + "\n")
		}
	}
	_, err := op.Wait()
	return out.String(), err
}

func mergeRunsAs(ctx context.Context, r git.Repo, head git.Oid, incoming string, how git.MergeHow) git.MergeHow {
	if how != git.MergeCommit || head == "" || incoming == "" || string(head) == incoming {
		return how
	}
	c, err := compare(ctx, r, head, git.Oid(incoming))
	if err != nil || c.OnlyA > 0 || c.OnlyB == 0 {
		return how
	}
	if cfg, err := r.Config(ctx); err != nil || cfg.NoFastForward {
		return how
	}
	return git.MergeFastForward
}

func MergeRunsAs(ctx context.Context, r git.Repo, ref string, how git.MergeHow) git.MergeHow {
	if how != git.MergeCommit {
		return how
	}
	h, err := r.Head(ctx)
	if err != nil {
		return how
	}
	ids, err := resolve(ctx, r, ref)
	if err != nil || len(ids) == 0 {
		return how
	}
	return mergeRunsAs(ctx, r, h.Oid, string(ids[0]), how)
}

func RebaseRunsAs(ctx context.Context, r git.Repo, ref string, how git.MergeHow) git.MergeHow {
	if how != git.Rebase {
		return how
	}
	if merges, err := HasMerges(ctx, r, ref, "HEAD"); err == nil && merges {
		return git.MergeCommit
	}
	return how
}

func lookStops(ctx context.Context, r git.Repo, head, incoming git.Oid, u Update, res *UpdateResult) bool {
	way, err := inTheWayError(ctx, r, head, incoming, u.How, u.Ref)
	switch {
	case err != nil:
		res.Err, res.Output, res.Stopped = err, cmp.Or(git.OutputOf(err), err.Error()), UpdateApply
		return true
	case way != nil:
		res.Err = way
		res.InTheWay, res.InTheWayOwn, res.Output, res.Stopped = way.Paths, way.Own, way.Error(), UpdateApply
		res.Branch = way.Branch
		return true
	}
	return false
}

var ErrMovedOn = errors.New("the worktree moved on since the update")

type InTheWayError struct {
	Path   string
	Paths  []string
	Ref    string
	Own    map[string]string
	Branch string
}

func (e *InTheWayError) Error() string {
	if e.Ref != "" {
		facts := InTheWayWords(e.Paths, e.Own, "", e.Ref, e.Branch)
		if unsure := InTheWayUnsureWords(e.Paths, e.Own, ""); unsure != "" {
			facts = strings.TrimPrefix(facts+" "+unsure, " ")
		}
		return facts
	}
	return e.Path + " was written since the update and going back would overwrite it"
}

func InTheWayWords(paths []string, own map[string]string, where, ref, branch string) string {
	var theirs []string
	byCommit := map[string][]string{}
	var commits []string
	for _, p := range paths {
		c, ok := own[p]
		if _, _, unsure := unsureOf(c); unsure {
			continue
		}
		if !ok {
			theirs = append(theirs, p)
			continue
		}
		if byCommit[c] == nil {
			commits = append(commits, c)
		}
		byCommit[c] = append(byCommit[c], p)
	}
	if branch == "" {
		branch = "the branch"
	}
	var parts []string
	if len(theirs) > 0 {
		parts = append(parts, strings.Join(theirs, ", ")+where+" "+isAre(len(theirs))+" ignored by git and "+ref+" has a file there now")
	}
	for _, c := range commits {
		ps := byCommit[c]
		parts = append(parts, strings.Join(ps, ", ")+where+" "+isAre(len(ps))+" ignored by git and "+branch+"'s commit "+c+" adds a file there")
	}
	return strings.Join(parts, "; ")
}

const unsureMark = "\x00"

func unsureOf(c string) (have, need string, ok bool) {
	rest, ok := strings.CutPrefix(c, unsureMark)
	if !ok {
		return "", "", false
	}
	have, need, _ = strings.Cut(rest, " ")
	return have, need, true
}

func SureInTheWay(paths []string, own map[string]string) int {
	n := 0
	for _, p := range paths {
		if _, _, unsure := unsureOf(own[p]); !unsure {
			n++
		}
	}
	return n
}

func InTheWayUnsureWords(paths []string, own map[string]string, place string) string {
	var ps []string
	have, need := "", ""
	for _, p := range paths {
		h, n, ok := unsureOf(own[p])
		if !ok {
			continue
		}
		ps = append(ps, p)
		have = h
		if n > need {
			need = n
		}
	}
	if len(ps) == 0 {
		return ""
	}
	if have == "" {
		have = "here"
	}
	if place == "" {
		place = "this machine"
	}
	it, is, differs := "it", "is", "differs"
	if len(ps) > 1 {
		it, is, differs = "them", "they are", "differ"
	} else {
		is = "it is"
	}
	return "git " + have + " on " + place + " can't tell whether " + strings.Join(ps, ", ") + " " + isAre(len(ps)) + " written by this update (" + is + " ignored and " + differs + " from what comes): move " + it + " aside, or update git to " + need + "."
}

func InTheWayAllUnsure(paths []string, own map[string]string) (have, need string, ok bool) {
	for _, p := range paths {
		h, n, unsure := unsureOf(own[p])
		if !unsure {
			return "", "", false
		}
		have = h
		if n > need {
			need = n
		}
	}
	return have, need, len(paths) > 0
}

func isAre(n int) string {
	if n == 1 {
		return "is"
	}
	return "are"
}

func IgnoredInTheWay(ctx context.Context, r git.Repo, head, incoming git.Oid, how git.MergeHow) ([]string, error) {
	files, err := r.InTheWay(ctx, head, incoming, how)
	return git.WayPaths(files), err
}

func IgnoredInTheWayBy(ctx context.Context, r git.Repo, head, incoming git.Oid, how git.MergeHow) ([]string, map[string]string, error) {
	files, err := r.InTheWay(ctx, head, incoming, how)
	return git.WayPaths(files), ownOf(files), err
}

func ownOf(files []git.WayFile) map[string]string {
	var own map[string]string
	for _, f := range files {
		if f.By == "" && f.Need == "" {
			continue
		}
		if own == nil {
			own = map[string]string{}
		}
		if f.Need != "" {
			own[f.Path] = unsureMark + f.Have + " " + f.Need
			continue
		}
		own[f.Path] = shortOid(string(f.By))
	}
	return own
}

func inTheWayError(ctx context.Context, r git.Repo, head, incoming git.Oid, how git.MergeHow, ref string) (*InTheWayError, error) {
	files, err := r.InTheWay(ctx, head, incoming, how)
	if err != nil || len(files) == 0 {
		return nil, err
	}
	e := &InTheWayError{Path: files[0].Path, Paths: git.WayPaths(files), Ref: ref}
	if how == git.Rebase {
		e.Branch = branchOf(ctx, r)
	}
	e.Own = ownOf(files)
	return e, nil
}

func branchOf(ctx context.Context, r git.Repo) string {
	h, err := r.Head(ctx)
	if err != nil {
		return ""
	}
	return h.Branch
}

func shortOid(o string) string {
	if len(o) > 7 {
		return o[:7]
	}
	return o
}

func LookBeforeUpdate(ctx context.Context, r git.Repo, ref string, how git.MergeHow) error {
	h, err := r.Head(ctx)
	if err != nil || h.Oid == "" || h.Open != git.NoOperation {
		return err
	}
	ids, err := resolve(ctx, r, ref)
	if err != nil {
		return err
	}
	way, err := inTheWayError(ctx, r, h.Oid, ids[0], how, ref)
	if err != nil || way == nil {
		return err
	}
	return way
}

func (e *InTheWayError) Unwrap() error { return ErrMovedOn }

func UndoUpdate(fsys files.FS, ctx context.Context, r git.Repo, dir, before, after string) error {
	if before == "" || after == "" {
		return errors.New("the update did not say where the branch was")
	}
	st, err := r.Status(ctx, git.StatusOptions{})
	if err != nil || string(st.Head.Oid) != after || len(st.Files) > 0 {
		return ErrMovedOn
	}
	gone, err := r.Files(ctx, git.Commit(git.Oid(before)), git.Commit(git.Oid(after)), git.DiffOptions{})
	if err != nil {
		return err
	}
	for _, f := range gone {
		if f.Kind != git.Deleted {
			continue
		}
		_, err := fsys.Lstat(filepath.Join(dir, f.Path))
		switch {
		case err == nil:
			return &InTheWayError{Path: f.Path}
		case !nothingAt(err):
			return fmt.Errorf("reading %s: %w", f.Path, err)
		}
	}
	err = r.Reset(ctx, git.Oid(before), git.Keep)
	var dirty *git.DirtyError
	if errors.As(err, &dirty) {
		return ErrMovedOn
	}
	return err
}

func nothingAt(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || files.Says(err, syscall.ENOTDIR)
}

type OtherOpenError struct {
	Open string
}

func (e *OtherOpenError) Error() string {
	return "another " + e.Open + " is open in the checkout now, not the update's"
}

func beganFrom(h git.Head) git.Oid {
	if h.Open == git.Rebasing {
		return h.RebaseFrom
	}
	return h.Oid
}

func openWith(h git.Head) git.Oid {
	if h.Open == git.Rebasing {
		return h.RebaseOnto
	}
	return h.MergeHead
}

var ErrNothingOpen = errors.New("no merge or rebase is open")

func AbortUpdate(ctx context.Context, r git.Real, op, from, onto string) error {
	h, err := r.Head(ctx)
	if err != nil {
		return err
	}
	open := openOperation(h.Open)
	switch {
	case open == "":
		return ErrNothingOpen
	case op == "" && (h.Open == git.Merging || h.Open == git.Rebasing):
	case open != op:
		return &OtherOpenError{Open: open}
	case onto != "" && string(openWith(h)) != "":
		if string(openWith(h)) != onto {
			return &OtherOpenError{Open: open}
		}
	case string(beganFrom(h)) != from:
		return &OtherOpenError{Open: open}
	}
	return r.Abort(ctx)
}
