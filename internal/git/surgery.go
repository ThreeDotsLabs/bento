package git

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/gitcmd"
	"github.com/ThreeDotsLabs/bento/internal/crash"
)

func (r *repo) ApplyHunks(ctx context.Context, patch []byte, opt ApplyOptions) error {
	args := []string{"apply", "--whitespace=nowarn"}
	switch {
	case opt.Cached:
		args = append(args, "--cached", "--unidiff-zero")
	case opt.Index:
		args = append(args, "--index")
	}
	if opt.Reverse {
		args = append(args, "-R")
	}
	if opt.ThreeWay {
		args = append(args, "--3way")
	}
	cmd := gitcmd.Spawn(r.fsys, r.top, append(args, "-")...)
	cmd.Stdin = strings.NewReader(string(patch))
	stdout, stderr, err := cmd.OutputContext(ctx)
	out := append(stdout, stderr...)
	if err == nil {
		return nil
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if opt.ThreeWay && strings.Contains(string(out), "with conflicts") {
		paths, _ := r.conflicted(context.WithoutCancel(ctx))
		return &ConflictError{Paths: paths, Output: string(out)}
	}
	return classified(string(out), &ApplyError{Output: string(out)})
}

func (r *repo) Patch(ctx context.Context, from, to Rev, paths ...string) ([]byte, error) {
	sides, _, _, err := diffSides(from, to)
	if err != nil {
		return nil, err
	}
	args := append(append([]string{"diff", "--binary", "--find-renames", "--no-color"}, sides...), "--")
	out, err := r.read(ctx, append(args, paths...)...)
	return []byte(out), err
}

func (r *repo) Unresolve(ctx context.Context, paths ...string) error {
	if len(paths) == 0 {
		return nil
	}
	_, err := r.read(ctx, append([]string{"update-index", "--unresolve", "--"}, paths...)...)
	return err
}

func (r *repo) conflicted(ctx context.Context) ([]string, error) {
	out, err := r.read(ctx, "diff", "--name-only", "-z", "--diff-filter=U")
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, p := range strings.Split(out, "\x00") {
		if p != "" {
			paths = append(paths, p)
		}
	}
	return paths, nil
}

var mergeHooks = []string{"pre-merge-commit", "prepare-commit-msg", "commit-msg", "post-merge", "pre-rebase", "post-rewrite", "post-checkout"}

func (r *repo) Merge(ctx context.Context, ref Ref, how MergeHow) Op[Event, struct{}] {
	o := newOp[struct{}]()
	args := []string{"merge", "--no-edit", string(ref)}
	switch how {
	case MergeFastForward:
		args = []string{"merge", "--ff-only", string(ref)}
	case Rebase:
		args = []string{"rebase", string(ref)}
	}
	cmd := gitcmd.Push(r.fsys, r.top, args...)
	cmd.Env = append(cmd.Env, "GIT_EDITOR=true")
	hooks := &hookTrace{hooks: mergeHooks, emit: o.Emit}
	run, err := start(ctx, cmd, func(l string) { o.Emit(Output{Text: l}) }, hooks.event)
	if err != nil {
		o.Finish(struct{}{}, err)
		return o
	}
	crash.Go("git: merge", func() {
		err := run.wait(ctx)
		out := run.lines.output()
		switch {
		case err == nil:
			o.Finish(struct{}{}, nil)
		case ctx.Err() != nil:
			o.Finish(struct{}{}, ctx.Err())
		default:
			bg := context.WithoutCancel(ctx)
			if paths, _ := r.conflicted(bg); len(paths) > 0 || strings.Contains(out, "CONFLICT") {
				o.Finish(struct{}{}, &ConflictError{Paths: paths, Output: out})
				return
			}
			if hook, code := hooks.failed(); hook != "" {
				o.Finish(struct{}{}, &HookError{Hook: hook, Code: code, Output: out})
				return
			}
			o.Finish(struct{}{}, failure("git "+args[0], err, out))
		}
	})
	return o
}

func (r *repo) Abort(ctx context.Context) error {
	what := map[Operation]string{Merging: "merge", Rebasing: "rebase", CherryPicking: "cherry-pick", Reverting: "revert"}[r.open()]
	if what == "" {
		return nil
	}
	_, err := r.read(ctx, what, "--abort")
	return err
}

func (r *repo) MergeTree(ctx context.Context, ours, theirs Oid) (Oid, []string, error) {
	out, stderr, code, err := r.exit(ctx, "merge-tree", "--write-tree", "--name-only", "--no-messages", string(ours), string(theirs))
	if err != nil {
		return "", nil, err
	}
	if code > 1 {
		msg := gitcmd.Said(stderr)
		return "", nil, classified(msg, fmt.Errorf("git merge-tree: %s", msg))
	}
	ls := strings.Split(strings.TrimSpace(out), "\n")
	tree := Oid(strings.TrimSpace(ls[0]))
	var conflicts []string
	if code == 1 {
		for _, l := range ls[1:] {
			if l = strings.TrimSpace(l); l != "" {
				conflicts = append(conflicts, l)
			}
		}
	}
	return tree, conflicts, nil
}

func (r *repo) RebaseCheck(ctx context.Context, c RebaseCheck) (RebaseVerdict, error) {
	tip := c.Tip
	if len(c.Paths) > 0 {
		draft, err := r.draftCommit(ctx, c.Tip, c.Paths)
		if err != nil {
			return RebaseVerdict{}, err
		}
		tip = draft
	}
	if tip == c.Upstream {
		return RebaseVerdict{}, nil
	}
	_, stderr, code, err := r.exit(ctx, "replay", "--onto", string(c.Onto), string(c.Upstream)+".."+string(tip))
	if err != nil {
		return RebaseVerdict{}, err
	}
	switch {
	case code == 0:
		return RebaseVerdict{}, nil
	case code == 1 && strings.TrimSpace(stderr) == "":
		_, conflicts, err := r.MergeTree(ctx, c.Onto, tip)
		if err != nil {
			return RebaseVerdict{}, err
		}
		if len(conflicts) == 0 {
			conflicts = []string{"(a commit on the way)"}
		}
		return RebaseVerdict{Conflicts: conflicts}, nil
	}
	msg := strings.TrimSpace(stderr)
	if strings.Contains(msg, "'replay' is not a git command") || strings.Contains(msg, "unknown subcommand") {
		v, _ := r.read(ctx, "version")
		return RebaseVerdict{}, &NoReplayError{Version: strings.TrimPrefix(strings.TrimSpace(v), "git version ")}
	}
	return RebaseVerdict{}, classified(msg, fmt.Errorf("git replay: %s", msg))
}

func (r *repo) draftCommit(ctx context.Context, base Oid, paths []string) (Oid, error) {
	dir, err := r.fsys.MkdirTemp("", "bento-draft-")
	if err != nil {
		return "", err
	}
	defer r.fsys.RemoveAll(dir)
	env := []string{"GIT_INDEX_FILE=" + filepath.Join(dir, "index")}
	if _, err := r.input(ctx, nil, env, "read-tree", string(base)); err != nil {
		return "", err
	}
	args := append([]string{"add", "--all", "--"}, paths...)
	if _, err := r.input(ctx, nil, env, args...); err != nil {
		return "", err
	}
	tree, err := r.input(ctx, nil, env, "write-tree")
	if err != nil {
		return "", err
	}
	oid, err := r.input(ctx, nil, append(env, "GIT_AUTHOR_NAME=bento", "GIT_AUTHOR_EMAIL=bento@localhost", "GIT_COMMITTER_NAME=bento", "GIT_COMMITTER_EMAIL=bento@localhost"),
		"commit-tree", strings.TrimSpace(tree), "-p", string(base), "-m", "draft")
	return Oid(strings.TrimSpace(oid)), err
}

func noRemerge(err error) error {
	if s := err.Error(); strings.Contains(s, "remerge-diff") && (strings.Contains(s, "unrecognized") || strings.Contains(s, "unknown")) {
		return ErrNoRemerge
	}
	return err
}

func (r *repo) RemergeFiles(ctx context.Context, merge Oid) ([]FileChange, []string, error) {
	out, err := r.read(ctx, "show", "--remerge-diff", "--format=", "-z", "--raw", "--numstat", "--no-abbrev", "--no-renames", string(merge))
	if err != nil {
		return nil, nil, noRemerge(err)
	}
	files, _ := parseRawNumstat(out)
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	if len(files) == 0 {
		return nil, nil, nil
	}
	patch, err := r.read(ctx, "show", "--remerge-diff", "--format=", "--no-color", "--unified=0", string(merge))
	if err != nil {
		return nil, nil, noRemerge(err)
	}
	return files, remergeConflicts(patch), nil
}

func remergeConflicts(patch string) []string {
	var out []string
	cur, header := "", false
	for _, l := range strings.Split(patch, "\n") {
		switch {
		case strings.HasPrefix(l, "diff --git "):
			cur, header = "", true
			if _, b, ok := strings.Cut(l, " b/"); ok {
				cur = b
			}
		case strings.HasPrefix(l, "@@ "):
			header = false
		case header && strings.HasPrefix(l, "remerge CONFLICT") && cur != "" && (len(out) == 0 || out[len(out)-1] != cur):
			out = append(out, cur)
		}
	}
	return out
}

func (r *repo) RemergeDiff(ctx context.Context, merge Oid, path string) (FileDiff, error) {
	out, err := r.read(ctx, "show", "--remerge-diff", "--format=", "--no-color", "--full-index", "--unified=3", string(merge), "--", path)
	if err != nil {
		return FileDiff{}, noRemerge(err)
	}
	d, err := parseDiff(out)
	if err != nil {
		return FileDiff{}, fmt.Errorf("diff %s: %w", path, err)
	}
	if d.Path == "" {
		d.Path = path
	}
	return d, nil
}

func (r *repo) NameRev(ctx context.Context, oid Oid, refs string) (string, error) {
	out, err := r.read(ctx, "name-rev", "--name-only", "--no-undefined", "--refs="+refs, "--exclude=refs/remotes/*/HEAD", string(oid))
	if err != nil {
		if strings.Contains(err.Error(), "cannot describe") {
			return "", nil
		}
		return "", err
	}
	return strings.TrimSpace(out), nil
}

const IgnoreRevsFile = ".git-blame-ignore-revs"

func (r *repo) Blame(ctx context.Context, at Oid, path string) (Blame, error) {
	args := []string{"blame", "--porcelain", "-w", "-M"}
	if _, err := r.fsys.Stat(r.abs(IgnoreRevsFile)); err == nil {
		args = append(args, "--ignore-revs-file", IgnoreRevsFile)
	}
	out, err := r.read(ctx, append(args, string(at), "--", path)...)
	if err != nil {
		return Blame{}, err
	}
	return ParseBlame(out)
}

type BlameCommit struct {
	Hash         string
	Author       string
	Mail         string
	Time         time.Time
	Summary      string
	Path         string
	Previous     string
	PreviousPath string
}

type Blame struct {
	Commits []BlameCommit
	Lines   []int
	Orig    []int
}

func (b Blame) CommitAt(line int) (BlameCommit, bool) {
	if line < 0 || line >= len(b.Lines) {
		return BlameCommit{}, false
	}
	return b.Commits[b.Lines[line]], true
}

func (b Blame) Span() (oldest, newest time.Time) {
	for i, c := range b.Commits {
		if i == 0 || c.Time.Before(oldest) {
			oldest = c.Time
		}
		if i == 0 || c.Time.After(newest) {
			newest = c.Time
		}
	}
	return oldest, newest
}

func ParseBlame(out string) (Blame, error) {
	var b Blame
	index := map[string]int{}
	cur := -1
	for len(out) > 0 {
		line := out
		if i := strings.IndexByte(out, '\n'); i >= 0 {
			line, out = out[:i], out[i+1:]
		} else {
			out = ""
		}
		if strings.HasPrefix(line, "\t") {
			continue
		}
		key, value, _ := strings.Cut(line, " ")
		if len(key) >= 40 && isHex(key) {
			f := strings.Fields(value)
			if len(f) < 2 {
				return Blame{}, fmt.Errorf("git blame: unexpected line %q", line)
			}
			orig, err := strconv.Atoi(f[0])
			if err != nil {
				return Blame{}, fmt.Errorf("git blame: unexpected line %q", line)
			}
			i, ok := index[key]
			if !ok {
				i = len(b.Commits)
				index[key] = i
				b.Commits = append(b.Commits, BlameCommit{Hash: key})
			}
			cur = i
			b.Lines = append(b.Lines, i)
			b.Orig = append(b.Orig, orig)
			continue
		}
		if cur < 0 {
			continue
		}
		c := &b.Commits[cur]
		switch key {
		case "author":
			c.Author = value
		case "author-mail":
			c.Mail = strings.Trim(value, "<>")
		case "author-time":
			if sec, err := strconv.ParseInt(value, 10, 64); err == nil {
				c.Time = time.Unix(sec, 0)
			}
		case "summary":
			c.Summary = value
		case "filename":
			c.Path = value
		case "previous":
			c.Previous, c.PreviousPath, _ = strings.Cut(value, " ")
		}
	}
	return b, nil
}

func isHex(s string) bool {
	for _, r := range s {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f') {
			return false
		}
	}
	return true
}
