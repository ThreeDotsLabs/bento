package git

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/adapters/gitcmd"
	"github.com/ThreeDotsLabs/bento/internal/crash"
)

func (r *repo) Stage(ctx context.Context, sel []Staged) error {
	if err := r.resetIndex(ctx); err != nil {
		return err
	}
	var whole []string
	var info strings.Builder
	for _, s := range sel {
		switch {
		case s.Whole:
			if _, err := r.fsys.Lstat(r.abs(s.Path)); err == nil {
				whole = append(whole, s.Path)
				continue
			}
			fmt.Fprintf(&info, "0 %s\t%s\x00", r.zero(), s.Path)
		case s.Blob == "":
			fmt.Fprintf(&info, "0 %s\t%s\x00", r.zero(), s.Path)
		default:
			m := s.Mode
			if m == 0 {
				m = 0o100644
			}
			fmt.Fprintf(&info, "%o %s\t%s\x00", m, s.Blob, s.Path)
		}
	}
	if len(whole) > 0 {
		sort.Strings(whole)
		if err := r.add(ctx, nil, "-A", whole); err != nil {
			return err
		}
	}
	if info.Len() > 0 {
		if _, err := r.input(ctx, strings.NewReader(info.String()), nil, "update-index", "-z", "--index-info"); err != nil {
			return err
		}
	}
	return nil
}

func (r *repo) resetIndex(ctx context.Context) error {
	_, err := r.read(ctx, "reset", "-q")
	if errors.Is(err, ErrNotFound) || errors.Is(err, ErrNoCommits) {
		_, err = r.read(ctx, "read-tree", "--empty")
	}
	return err
}

func (r *repo) zero() string {
	if r.format == "sha256" {
		return strings.Repeat("0", 64)
	}
	return strings.Repeat("0", 40)
}

func (r *repo) StageFiles(ctx context.Context, paths ...string) error {
	if len(paths) == 0 {
		return nil
	}
	return r.add(ctx, nil, "-A", paths)
}

func (r *repo) add(ctx context.Context, env []string, flag string, paths []string) error {
	run := func(args ...string) error {
		var err error
		if env == nil {
			_, err = r.read(ctx, args...)
		} else {
			_, err = r.input(ctx, nil, env, args...)
		}
		return err
	}
	links, err := r.gitlinks(ctx, env, paths)
	if err != nil {
		return err
	}
	if len(links) == 0 {
		return run(append([]string{"--literal-pathspecs", "add", flag, "--"}, paths...)...)
	}
	var specs []string
	for _, p := range paths {
		if !slices.Contains(links, p) {
			specs = append(specs, ":(literal)"+p)
		}
	}
	if len(specs) > 0 {
		for _, l := range links {
			specs = append(specs, ":(exclude,literal)"+l)
		}
		if err := run(append([]string{"add", flag, "--"}, specs...)...); err != nil {
			return err
		}
	}
	if flag == "-N" {
		return nil
	}
	return run(append([]string{"update-index", "--add", "--remove", "--"}, links...)...)
}

func (r *repo) gitlinks(ctx context.Context, env []string, paths []string) ([]string, error) {
	args := append([]string{"--literal-pathspecs", "ls-files", "-s", "-z", "--"}, paths...)
	var out string
	var err error
	if env == nil {
		out, err = r.read(ctx, args...)
	} else {
		out, err = r.input(ctx, nil, env, args...)
	}
	if err != nil {
		return nil, err
	}
	var links []string
	for _, e := range strings.Split(out, "\x00") {
		info, path, ok := strings.Cut(e, "\t")
		if ok && strings.HasPrefix(info, "160000 ") && !slices.Contains(links, path) {
			links = append(links, path)
		}
	}
	return links, nil
}

func (r *repo) Unstage(ctx context.Context, paths ...string) error {
	if len(paths) == 0 {
		return nil
	}
	_, err := r.read(ctx, append([]string{"--literal-pathspecs", "reset", "-q", "--"}, paths...)...)
	if errors.Is(err, ErrNotFound) || errors.Is(err, ErrNoCommits) {
		_, err = r.read(ctx, append([]string{"--literal-pathspecs", "rm", "--cached", "-q", "-r", "--ignore-unmatch", "--"}, paths...)...)
	}
	return err
}

func (r *repo) Move(ctx context.Context, from, to string) error {
	out, err := r.read(ctx, "ls-files", "-s", "-z", "--", ":(literal)"+from)
	if err != nil {
		return err
	}
	var remove, add strings.Builder
	for _, e := range strings.Split(out, "\x00") {
		info, path, ok := strings.Cut(e, "\t")
		if !ok {
			continue
		}
		fmt.Fprintf(&remove, "0 %s\t%s\x00", r.zero(), path)
		fmt.Fprintf(&add, "%s\t%s\x00", info, to+strings.TrimPrefix(path, from))
	}
	if add.Len() == 0 {
		return nil
	}
	_, err = r.input(ctx, strings.NewReader(remove.String()+add.String()), nil, "update-index", "-z", "--index-info")
	return err
}

func (r *repo) Track(ctx context.Context, paths ...string) error {
	if len(paths) == 0 {
		return nil
	}
	return r.add(ctx, nil, "-N", paths)
}

func (r *repo) Untrack(ctx context.Context, paths ...string) error {
	return r.Unstage(ctx, paths...)
}

func (r *repo) Write(ctx context.Context, data ...[]byte) ([]Oid, error) {
	if len(data) == 0 {
		return nil, nil
	}
	if len(data) == 1 {
		out, err := r.input(ctx, strings.NewReader(string(data[0])), nil, "hash-object", "-w", "--no-filters", "--stdin")
		if err != nil {
			return nil, err
		}
		return []Oid{Oid(strings.TrimSpace(out))}, nil
	}
	dir, err := r.fsys.MkdirTemp("", "bento-blobs-*")
	if err != nil {
		return nil, err
	}
	defer r.fsys.RemoveAll(dir)
	var names strings.Builder
	for i, d := range data {
		name := filepath.Join(dir, fmt.Sprint(i))
		if err := r.fsys.WriteFile(name, d, 0o600); err != nil {
			return nil, err
		}
		names.WriteString(name + "\n")
	}
	out, err := r.input(ctx, strings.NewReader(names.String()), nil, "hash-object", "-w", "--no-filters", "--stdin-paths")
	if err != nil {
		return nil, err
	}
	f := strings.Fields(out)
	if len(f) != len(data) {
		return nil, fmt.Errorf("git hash-object: %d blobs for %d", len(f), len(data))
	}
	oids := make([]Oid, len(f))
	for i, o := range f {
		oids[i] = Oid(o)
	}
	return oids, nil
}

func (r *repo) WriteFiles(ctx context.Context, paths ...string) ([]Oid, error) {
	blobs, err := r.diskBlobs(ctx, paths, true)
	if err != nil {
		return nil, err
	}
	oids := make([]Oid, len(paths))
	for i, p := range paths {
		if blobs[p].Oid == "" {
			return nil, fmt.Errorf("%s is not a file on disk: %w", p, ErrNotFound)
		}
		oids[i] = blobs[p].Oid
	}
	return oids, nil
}

func (r *repo) WriteFrom(ctx context.Context, path string, content io.Reader) (Oid, error) {
	out, err := r.input(ctx, content, nil, "hash-object", "-w", "--path="+path, "--stdin")
	if err != nil {
		return "", err
	}
	return Oid(strings.TrimSpace(out)), nil
}

var commitHooks = []string{"pre-commit", "prepare-commit-msg", "commit-msg", "post-commit"}

func (r *repo) Commit(ctx context.Context, c CommitRequest) Op[Event, Oid] {
	o := newOp[Oid]()
	before, err := r.Resolve(ctx, "HEAD")
	if err != nil {
		o.Finish("", err)
		return o
	}
	if r.committedAlready(ctx, c.Amend) {
		o.Finish("", &gitError{kind: ErrNothingToCommit, err: ErrNothingToCommit})
		return o
	}
	args := append(gitcmd.HooksArgs(c.HooksPath), "commit", "-F", "-", "--allow-empty")
	if c.Amend {
		args = append(args, "--amend")
	}
	cmd := gitcmd.Commit(r.fsys, r.top, c.Env, args...)
	cmd.Stdin = strings.NewReader(c.Message)
	hooks := &hookTrace{hooks: commitHooks, emit: o.Emit}
	run, err := start(ctx, cmd, func(l string) { o.Emit(Output{Text: l}) }, hooks.event)
	if err != nil {
		o.Finish("", err)
		return o
	}
	crash.Go("git: commit", func() {
		err := run.wait(ctx)
		out := run.lines.output()
		bg := context.WithoutCancel(ctx)
		head, _ := r.Resolve(bg, "HEAD")
		made := err == nil || r.isTheCommit(bg, before["HEAD"], head["HEAD"], c.Message)
		oid := Oid("")
		if made {
			oid = head["HEAD"]
		}
		switch {
		case err == nil:
			o.Finish(oid, nil)
		case ctx.Err() != nil:
			o.Finish(oid, ctx.Err())
		default:
			o.Finish(oid, commitError(err, out, hooks))
		}
	})
	return o
}

func (r *repo) committedAlready(ctx context.Context, amend bool) bool {
	if _, err := r.read(ctx, "rev-parse", "-q", "--verify", "MERGE_HEAD"); err == nil {
		return false
	}
	tree, err := r.read(ctx, "write-tree")
	if err != nil {
		return false
	}
	parent := "HEAD"
	if amend {
		if _, err := r.read(ctx, "rev-parse", "-q", "--verify", "HEAD^2"); err == nil {
			return false
		}
		parent = "HEAD^"
	}
	was, err := r.read(ctx, "rev-parse", "-q", "--verify", parent+"^{tree}")
	if err != nil {
		if was, err = r.input(ctx, strings.NewReader(""), nil, "mktree"); err != nil {
			return false
		}
	}
	return strings.TrimSpace(tree) == strings.TrimSpace(was)
}

func (r *repo) isTheCommit(ctx context.Context, before, after Oid, message string) bool {
	if after == "" || after == before {
		return false
	}
	log, err := r.Log(ctx, LogQuery{Include: []Oid{after}, Limit: 1})
	if err != nil || len(log) == 0 {
		return false
	}
	got := log[0].Subject + "\n\n" + log[0].Body
	return slices.Equal(strings.Fields(got), strings.Fields(message))
}

func commitError(err error, out string, hooks *hookTrace) error {
	if hook, code := hooks.failed(); hook != "" && hook != "post-commit" {
		return &HookError{Hook: hook, Code: code, Output: out}
	}
	switch {
	case signingFailed(out):
		return &SigningError{Output: out}
	case nothingToCommit(out):
		return &gitError{kind: ErrNothingToCommit, err: &Failure{Output: out, Err: err}}
	}
	return failure(err, out)
}

func (r *repo) Reword(ctx context.Context, messages map[Oid]string) (Oid, error) {
	head, err := r.Resolve(ctx, "HEAD")
	if err != nil {
		return "", err
	}
	tip := head["HEAD"]
	if tip == "" {
		return "", fmt.Errorf("reword: %w", ErrNoCommits)
	}
	if len(messages) == 0 {
		return tip, nil
	}
	out, err := r.read(ctx, "log", "-n", "500", "--format=%x1e%H%x00%P%x00%T%x00%an%x00%ae%x00%aI%x00%B", "--end-of-options", string(tip), "--")
	if err != nil {
		return "", err
	}
	type node struct{ oid, parent, tree, name, email, date, msg string }
	var chain []node
	found := 0
	for _, rec := range strings.Split(out, "\x1e") {
		f := strings.SplitN(rec, "\x00", 7)
		if len(f) < 7 {
			continue
		}
		parents := strings.Fields(f[1])
		if len(parents) > 1 {
			return "", fmt.Errorf("commit %s is a merge: it cannot be reworded here", short(f[0]))
		}
		n := node{oid: f[0], tree: f[2], name: f[3], email: f[4], date: f[5], msg: strings.TrimSuffix(f[6], "\n")}
		if len(parents) == 1 {
			n.parent = parents[0]
		}
		chain = append(chain, n)
		if _, ok := messages[Oid(f[0])]; ok {
			found++
		}
		if found == len(messages) {
			break
		}
	}
	if found < len(messages) {
		return "", fmt.Errorf("a commit to reword is not on the branch: %w", ErrNotFound)
	}
	parent := chain[len(chain)-1].parent
	for i := len(chain) - 1; i >= 0; i-- {
		c := chain[i]
		msg := c.msg
		if m, ok := messages[Oid(c.oid)]; ok {
			msg = strings.TrimSpace(m) + "\n"
		}
		args := []string{"commit-tree", c.tree}
		if parent != "" {
			args = append(args, "-p", parent)
		}
		env := []string{"GIT_AUTHOR_NAME=" + c.name, "GIT_AUTHOR_EMAIL=" + c.email, "GIT_AUTHOR_DATE=" + c.date}
		b, err := r.input(ctx, strings.NewReader(msg), env, append(args, "-F", "-")...)
		if err != nil {
			return "", err
		}
		parent = strings.TrimSpace(b)
	}
	if err := r.UpdateRef(ctx, "HEAD", Oid(parent), tip, "bento: reword"); err != nil {
		return "", fmt.Errorf("the branch moved while the commits were reworded: %w", err)
	}
	return Oid(parent), nil
}

func short(oid string) string {
	if len(oid) > 7 {
		return oid[:7]
	}
	return oid
}

var notUptodate = regexp.MustCompile(`Entry '(.+?)' (?:not uptodate|would be overwritten)`)

func (r *repo) Reset(ctx context.Context, to Oid, mode ResetMode) error {
	flag := map[ResetMode]string{Soft: "--soft", Mixed: "--mixed", Keep: "--keep", Hard: "--hard"}[mode]
	_, err := r.read(ctx, "reset", "-q", flag, "--end-of-options", string(to), "--")
	if err == nil {
		return nil
	}
	if mode == Keep {
		var files []string
		for _, m := range notUptodate.FindAllStringSubmatch(err.Error(), -1) {
			files = append(files, m[1])
		}
		if len(files) > 0 {
			return &DirtyError{Files: files}
		}
	}
	return err
}

func (r *repo) DetachHead(ctx context.Context) error {
	_, err := r.read(ctx, "switch", "-q", "--detach")
	return err
}

func (r *repo) SetHeadDetached(ctx context.Context, at Oid, reason string) error {
	if at == "" {
		return errors.New("no commit to leave HEAD at")
	}
	_, err := r.read(ctx, "update-ref", "--no-deref", "-m", reason, "--end-of-options", "HEAD", string(at))
	return err
}

func (r *repo) SetHeadBranch(ctx context.Context, branch, reason string) error {
	if !ValidBranchName(branch) {
		return fmt.Errorf("%q is no branch name", branch)
	}
	_, err := r.read(ctx, "symbolic-ref", "-m", reason, "HEAD", "refs/heads/"+branch)
	return err
}

func ValidBranchName(name string) bool {
	if name == "" || name == "@" || strings.HasPrefix(name, "-") || strings.HasSuffix(name, ".") || strings.Contains(name, "..") || strings.Contains(name, "@{") {
		return false
	}
	for part := range strings.SplitSeq(name, "/") {
		if part == "" || strings.HasPrefix(part, ".") || strings.HasSuffix(part, ".lock") {
			return false
		}
	}
	return !strings.ContainsFunc(name, func(r rune) bool { return r <= ' ' || r == 0x7f || strings.ContainsRune("~^:?*[\\", r) })
}

func (r *repo) UpdateRef(ctx context.Context, ref Ref, to, from Oid, reason string) error {
	if err := optionLike(string(ref)); err != nil {
		return err
	}
	args := []string{"update-ref"}
	if reason != "" {
		args = append(args, "-m", reason)
	}
	if to == "" {
		args = append(args, "-d", "--end-of-options", string(ref))
		if from != "" {
			args = append(args, string(from))
		}
	} else {
		args = append(args, "--end-of-options", string(ref), string(to), string(from))
	}
	_, err := r.read(ctx, args...)
	if err != nil && moved(err.Error()) {
		return &gitError{kind: ErrMoved, err: err}
	}
	return err
}

func moved(out string) bool {
	return strings.Contains(out, "but expected") || strings.Contains(out, "reference already exists") ||
		strings.Contains(out, "cannot lock ref") && strings.Contains(out, "expected")
}

func (r *repo) Checkout(ctx context.Context, paths ...string) error {
	if len(paths) == 0 {
		return nil
	}
	_, err := r.read(ctx, append([]string{"--literal-pathspecs", "restore", "--source=HEAD", "--staged", "--worktree", "--"}, paths...)...)
	return err
}

func (r *repo) tempIndex(prefix string) (string, func()) {
	var id [8]byte
	_, _ = rand.Read(id[:])
	p := filepath.Join(r.gitDir, prefix+hex.EncodeToString(id[:]))
	return p, func() { _ = r.fsys.Remove(p) }
}

func (r *repo) GitlinkHead(ctx context.Context, path string) (Oid, bool, error) {
	known, err := r.input(ctx, nil, nil, "ls-files", "-s", "-z", "--", ":(literal)"+path)
	if err != nil {
		return "", false, err
	}
	if _, ok := gitlinkIn(known, path); !ok {
		return "", false, nil
	}
	idx, drop := r.tempIndex("bento-gitlink-")
	defer drop()
	env := []string{"GIT_INDEX_FILE=" + idx}
	if _, err := r.input(ctx, nil, env, "read-tree", "--empty"); err != nil {
		return "", false, err
	}
	if _, err := r.input(ctx, nil, env, "update-index", "--add", "--", path); err != nil {
		return "", false, err
	}
	out, err := r.input(ctx, nil, env, "ls-files", "-s", "-z")
	if err != nil {
		return "", false, err
	}
	head, ok := gitlinkIn(out, path)
	return head, ok, nil
}

func gitlinkIn(out, path string) (Oid, bool) {
	for _, e := range strings.Split(out, "\x00") {
		info, p, ok := strings.Cut(e, "\t")
		if f := strings.Fields(info); ok && p == path && len(f) == 3 && f[0] == "160000" {
			return Oid(f[1]), true
		}
	}
	return "", false
}

func (r *repo) KeepFolder(ctx context.Context, message string) (Oid, Oid, error) {
	head, err := r.read(ctx, "rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		return "", "", err
	}
	head = strings.TrimSpace(head)
	folderIndex, dropFolder := r.tempIndex("bento-keep-folder-")
	defer dropFolder()
	folder := []string{"GIT_INDEX_FILE=" + folderIndex}
	if _, err := r.input(ctx, nil, folder, "read-tree", head); err != nil {
		return "", "", err
	}
	if err := r.add(ctx, folder, "-A", []string{"."}); err != nil {
		return "", "", err
	}
	tree, err := r.input(ctx, nil, folder, "write-tree")
	if err != nil {
		return "", "", err
	}
	tree = strings.TrimSpace(tree)
	staged, err := r.read(ctx, "ls-files", "--stage", "-z")
	if err != nil {
		return "", "", err
	}
	indexIndex, dropIndex := r.tempIndex("bento-keep-index-")
	defer dropIndex()
	index := []string{"GIT_INDEX_FILE=" + indexIndex}
	if _, err := r.input(ctx, strings.NewReader(staged), index, "update-index", "-z", "--index-info"); err != nil {
		return "", "", err
	}
	itree, err := r.input(ctx, nil, index, "write-tree")
	if err != nil {
		return "", "", err
	}
	itree = strings.TrimSpace(itree)
	htree, err := r.read(ctx, "rev-parse", head+"^{tree}")
	if err != nil {
		return "", "", err
	}
	who := []string{"GIT_AUTHOR_NAME=bento", "GIT_AUTHOR_EMAIL=bento@localhost", "GIT_COMMITTER_NAME=bento", "GIT_COMMITTER_EMAIL=bento@localhost"}
	parents := []string{"-p", head}
	if itree != tree && itree != strings.TrimSpace(htree) {
		icommit, err := r.input(ctx, nil, who, "commit-tree", itree, "-p", head, "-m", "index of: "+message)
		if err != nil {
			return "", "", err
		}
		parents = append(parents, "-p", strings.TrimSpace(icommit))
	}
	args := append([]string{"commit-tree", tree}, parents...)
	commit, err := r.input(ctx, nil, who, append(args, "-m", message)...)
	if err != nil {
		return "", "", err
	}
	return Oid(strings.TrimSpace(commit)), Oid(tree), nil
}
