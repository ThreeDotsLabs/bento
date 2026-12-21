package git

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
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
	return applyError(string(out), err)
}

func applyError(out string, err error) error {
	if errors.Is(kindOf(out), ErrLocked) {
		return failure(err, out)
	}
	return classified(out, &ApplyError{Output: out})
}

func (r *repo) Patch(ctx context.Context, from, to Rev, paths ...string) ([]byte, error) {
	sides, _, _, err := diffSides(from, to)
	if err != nil {
		return nil, err
	}
	args := append(append([]string{"diff", "--binary", "--no-renames", "--no-color"}, sides...), "--")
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
		if p != "" && InsidePath(p) {
			paths = append(paths, p)
		}
	}
	return paths, nil
}

var mergeHooks = []string{"pre-merge-commit", "prepare-commit-msg", "commit-msg", "post-merge", "pre-rebase", "post-rewrite", "post-checkout"}

var noAutoStash = []string{"-c", "merge.autoStash=false", "-c", "rebase.autoStash=false"}

type UpdateOpts struct {
	Autostash bool
	ForkPoint bool
	Message   string
}

func UpdateArgs(how MergeHow, ref string, opts UpdateOpts) []string {
	var args []string
	switch how {
	case MergeFastForward:
		args = []string{"merge", "--ff-only", "--end-of-options", ref}
	case Rebase:
		args = []string{"rebase"}
		if opts.ForkPoint {
			args = append(args, "--fork-point")
		}
		args = append(args, "--end-of-options", ref)
		if opts.Autostash {
			return append([]string{"rebase", "--autostash"}, args[1:]...)
		}
	default:
		args = []string{"merge", "--no-edit", "--no-overwrite-ignore"}
		if opts.Message != "" {
			args = append(args, "--no-log", "-m", opts.Message)
		}
		args = append(args, "--end-of-options", ref)
	}
	return append(slices.Clone(noAutoStash), args...)
}

func UpdateLine(how MergeHow, ref string, opts UpdateOpts) string {
	words := []string{"git"}
	for _, w := range UpdateArgs(how, ref, opts) {
		words = append(words, shellWord(w))
	}
	return strings.Join(words, " ")
}

func FetchLine(remote, src, dst string) string {
	words := []string{"git"}
	for _, w := range []string{"fetch", "--end-of-options", remote, "+" + src + ":" + dst} {
		words = append(words, shellWord(w))
	}
	return strings.Join(words, " ")
}

func shellWord(w string) string {
	plain := w != ""
	for _, c := range w {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune("-_./=:@+", c)) {
			plain = false
			break
		}
	}
	if plain {
		return w
	}
	return "'" + strings.ReplaceAll(w, "'", `'\''`) + "'"
}

func (r *repo) Merge(ctx context.Context, ref Ref, at Oid, how MergeHow, hooksPath string) Op[Event, struct{}] {
	o := newOp[struct{}]()
	target, opts := string(ref), UpdateOpts{}
	byOid := at != "" && string(ref) != string(at)
	if byOid {
		target = string(at)
		if how == MergeCommit {
			opts.Message = r.mergeMessage(ctx, ref, at)
		}
	}
	args := UpdateArgs(how, target, opts)
	cmd := gitcmd.Push(r.fsys, r.top, append(gitcmd.HooksArgs(hooksPath), args...)...)
	cmd.Env = append(cmd.Env, "GIT_EDITOR=true")
	if byOid && how != Rebase {
		cmd.Env = append(cmd.Env, "GIT_REFLOG_ACTION=merge "+string(ref))
	}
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
			o.Finish(struct{}{}, failure(err, out))
		}
	})
	return o
}

func (r *repo) mergeMessage(ctx context.Context, ref Ref, at Oid) string {
	full, err := r.read(ctx, "rev-parse", "--symbolic-full-name", "--end-of-options", string(ref))
	if err != nil {
		return ""
	}
	lines := strings.Split(strings.TrimSpace(full), "\n")
	full = lines[len(lines)-1]
	line := fmt.Sprintf("%s\t\tcommit '%s'\n", at, ref)
	for prefix, kind := range map[string]string{"refs/heads/": "branch", "refs/tags/": "tag", "refs/remotes/": "remote-tracking branch"} {
		if strings.HasPrefix(full, prefix) {
			line = fmt.Sprintf("%s\t\t%s '%s' of .\n", at, kind, ref)
		}
	}
	c := gitcmd.Spawn(r.fsys, r.top, "fmt-merge-msg")
	c.Stdin = strings.NewReader(line)
	out, _, err := c.OutputContext(ctx)
	if err != nil {
		return ""
	}
	return strings.TrimRight(string(out), "\n")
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
	out, stderr, code, err := r.exit(ctx, "merge-tree", "--write-tree", "--name-only", "--no-messages", "--end-of-options", string(ours), string(theirs))
	if err != nil {
		return "", nil, err
	}
	if code > 1 {
		msg := gitcmd.Said(stderr)
		return "", nil, classified(msg, fmt.Errorf("git merge-tree: %s", msg))
	}
	tree, conflicts := parseMergeTree(out, code)
	return tree, conflicts, nil
}

func parseMergeTree(out string, code int) (Oid, []string) {
	ls := strings.Split(strings.TrimSpace(out), "\n")
	tree := Oid(strings.TrimSpace(ls[0]))
	var conflicts []string
	if code == 1 {
		for _, l := range ls[1:] {
			if l = strings.TrimSpace(l); l != "" && InsidePath(l) {
				conflicts = append(conflicts, l)
			}
		}
	}
	return tree, conflicts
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
	_, stderr, code, err := r.exit(ctx, "replay", "--onto", string(c.Onto), "--end-of-options", string(c.Upstream)+".."+string(tip))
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
		return RebaseVerdict{}, &NoReplayError{Version: shortVersion(v)}
	}
	return RebaseVerdict{}, classified(msg, fmt.Errorf("git replay: %s", msg))
}

func (r *repo) draftCommit(ctx context.Context, base Oid, paths []string) (Oid, error) {
	index, drop := r.tempIndex("bento-draft-")
	defer drop()
	env := []string{"GIT_INDEX_FILE=" + index}
	if _, err := r.input(ctx, nil, env, "read-tree", "--end-of-options", string(base)); err != nil {
		return "", err
	}
	if err := r.add(ctx, env, "-A", paths); err != nil {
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
	out, err := r.read(ctx, "show", "--remerge-diff", "--format=", "-z", "--raw", "--numstat", "--no-abbrev", "--no-renames", "--end-of-options", string(merge))
	if err != nil {
		return nil, nil, noRemerge(err)
	}
	files, _ := parseRawNumstat(out)
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	if len(files) == 0 {
		return nil, nil, nil
	}
	patch, err := r.read(ctx, "show", "--remerge-diff", "--format=", "--no-color", "--unified=0", "--end-of-options", string(merge))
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
	out, err := r.read(ctx, "show", "--remerge-diff", "--format=", "--no-color", "--full-index", "--unified=3", "--end-of-options", string(merge), "--", path)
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
	out, err := r.read(ctx, "name-rev", "--name-only", "--no-undefined", "--refs="+refs, "--exclude=refs/remotes/*/HEAD", "--end-of-options", string(oid))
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
	if err := optionLike(string(at)); err != nil {
		return Blame{}, err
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

func (r *repo) Bundle(ctx context.Context, w io.Writer, revs ...string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	errOut, err := gitcmd.Spawn(r.fsys, r.top, append([]string{"bundle", "create", "-"}, revs...)...).OutputToContext(ctx, w)
	if err != nil {
		return fmt.Errorf("git bundle create: %w: %s", err, strings.TrimSpace(string(errOut)))
	}
	return nil
}

func (r *repo) BundleFile(ctx context.Context, file string, revs ...string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	_, errOut, err := gitcmd.Spawn(r.fsys, r.top, append([]string{"bundle", "create", file}, revs...)...).OutputContext(ctx)
	if err != nil {
		return fmt.Errorf("git bundle create: %w: %s", err, strings.TrimSpace(string(errOut)))
	}
	return nil
}

func (r *repo) FetchBundle(ctx context.Context, file string, refspecs ...string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	args := append([]string{"-c", "transfer.fsckObjects=true", "fetch", "--no-tags", "--no-write-fetch-head", "--no-recurse-submodules", "--", file}, refspecs...)
	_, errOut, err := gitcmd.Spawn(r.fsys, r.top, args...).OutputContext(ctx)
	if err == nil {
		return nil
	}
	if strings.Contains(string(errOut), "prerequisite") {
		return fmt.Errorf("%w: %s", ErrBundleBase, strings.TrimSpace(string(errOut)))
	}
	return fmt.Errorf("git fetch %s: %w: %s", file, err, strings.TrimSpace(string(errOut)))
}

func (r *repo) Unbundle(ctx context.Context, bundle io.Reader) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	c := gitcmd.Spawn(r.fsys, r.top, "bundle", "unbundle", "/dev/stdin")
	c.Stdin = bundle
	_, errOut, err := c.OutputContext(ctx)
	if err == nil {
		return nil
	}
	if strings.Contains(string(errOut), "prerequisite") {
		return fmt.Errorf("%w: %s", ErrBundleBase, strings.TrimSpace(string(errOut)))
	}
	return fmt.Errorf("git bundle unbundle: %w: %s", err, strings.TrimSpace(string(errOut)))
}

func shortVersion(line string) string {
	v := strings.TrimPrefix(strings.TrimSpace(line), "git version ")
	if f := strings.Fields(v); len(f) > 0 {
		v = f[0]
	}
	if parts := strings.SplitN(v, ".", 3); len(parts) >= 2 {
		return parts[0] + "." + parts[1]
	}
	return v
}
