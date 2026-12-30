package git

import (
	"bufio"
	"cmp"
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/gitcmd"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

const maxGitFile = 256 << 20

func readGitFile(fsys files.FS, path string) ([]byte, error) {
	return files.ReadPlainFile(fsys, path, maxGitFile)
}

func (r *repo) Head(ctx context.Context) (Head, error) {
	var h Head
	b, err := readGitFile(r.fsys, filepath.Join(r.gitDir, "HEAD"))
	if err != nil {
		return Head{}, err
	}
	target := strings.TrimSpace(string(b))
	ref, symbolic := strings.CutPrefix(target, "ref: ")
	if symbolic {
		h.Branch = strings.TrimPrefix(ref, "refs/heads/")
	}
	switch oid, ok := r.refFile(ref); {
	case !symbolic && len(target) >= 40 && strings.Trim(target, "0123456789abcdef") == "":
		h.Oid = Oid(target)
	case ok:
		h.Oid = oid
	default:
		oids, err := r.Resolve(ctx, "HEAD")
		if err != nil {
			return Head{}, err
		}
		h.Oid = oids["HEAD"]
	}
	h.Open = r.open()
	h.Done, h.Of = r.rebaseCount(h.Open)
	h.Stash = r.autostash(h.Open)
	h.RebaseFrom = r.rebaseFrom(h.Open)
	h.MergeHead, h.RebaseOnto = r.openWith(h.Open)
	h.StackNote = r.stackNote(ctx, h)
	return h, nil
}

func (r *repo) autostash(op Operation) Oid {
	var names []string
	switch op {
	case Rebasing:
		names = []string{filepath.Join("rebase-merge", "autostash"), filepath.Join("rebase-apply", "autostash")}
	case Merging:
		names = []string{"MERGE_AUTOSTASH"}
	}
	for _, name := range names {
		if b, err := readGitFile(r.fsys, filepath.Join(r.gitDir, name)); err == nil {
			if oid := strings.TrimSpace(string(b)); len(oid) >= 40 && strings.Trim(oid, "0123456789abcdef") == "" {
				return Oid(oid)
			}
		}
	}
	return ""
}

func (r *repo) rebaseFrom(op Operation) Oid {
	if op != Rebasing {
		return ""
	}
	for _, dir := range []string{"rebase-merge", "rebase-apply"} {
		b, err := readGitFile(r.fsys, filepath.Join(r.gitDir, dir, "orig-head"))
		if oid := strings.TrimSpace(string(b)); err == nil && len(oid) >= 40 && strings.Trim(oid, "0123456789abcdef") == "" {
			return Oid(oid)
		}
	}
	return ""
}

func (r *repo) openWith(op Operation) (mergeHead, onto Oid) {
	read := func(p string) Oid {
		b, err := readGitFile(r.fsys, filepath.Join(r.gitDir, p))
		if err != nil {
			return ""
		}
		oid, _, _ := strings.Cut(strings.TrimSpace(string(b)), "\n")
		if len(oid) >= 40 && strings.Trim(oid, "0123456789abcdef") == "" {
			return Oid(oid)
		}
		return ""
	}
	switch op {
	case Merging:
		return read("MERGE_HEAD"), ""
	case Rebasing:
		return "", cmp.Or(read(filepath.Join("rebase-merge", "onto")), read(filepath.Join("rebase-apply", "onto")))
	}
	return "", ""
}

func (r *repo) refFile(ref string) (Oid, bool) {
	if !strings.HasPrefix(ref, "refs/") || strings.Contains(ref, "..") {
		return "", false
	}
	if _, err := r.fsys.Stat(filepath.Join(r.common, "reftable")); err == nil {
		return "", false
	}
	if b, err := readGitFile(r.fsys, filepath.Join(r.common, filepath.FromSlash(ref))); err == nil {
		oid := strings.TrimSpace(string(b))
		if len(oid) >= 40 && strings.Trim(oid, "0123456789abcdef") == "" {
			return Oid(oid), true
		}
		return "", false
	}
	b, err := readGitFile(r.fsys, filepath.Join(r.common, "packed-refs"))
	if err != nil {
		return "", false
	}
	for l := range strings.Lines(string(b)) {
		if oid, name, ok := strings.Cut(strings.TrimSuffix(l, "\n"), " "); ok && name == ref && !strings.HasPrefix(l, "#") && !strings.HasPrefix(l, "^") {
			return Oid(strings.Clone(oid)), true
		}
	}
	return "", false
}

func (r *repo) open() Operation {
	has := func(name string) bool {
		_, err := r.fsys.Stat(filepath.Join(r.gitDir, name))
		return err == nil
	}
	switch {
	case has("rebase-merge"), has("rebase-apply") && !has(filepath.Join("rebase-apply", "applying")):
		return Rebasing
	case has(filepath.Join("rebase-apply", "applying")):
		return Applying
	case has("MERGE_HEAD"):
		return Merging
	case has("CHERRY_PICK_HEAD"):
		return CherryPicking
	case has("REVERT_HEAD"):
		return Reverting
	case has(filepath.Join("sequencer", "todo")):
		if r.sequencerReverts() {
			return Reverting
		}
		return CherryPicking
	case has("BISECT_LOG"):
		return Bisecting
	}
	return NoOperation
}

func (r *repo) sequencerReverts() bool {
	b, err := readGitFile(r.fsys, filepath.Join(r.gitDir, "sequencer", "todo"))
	if err != nil {
		return false
	}
	for _, l := range strings.Split(string(b), "\n") {
		if f := strings.Fields(l); len(f) > 0 && !strings.HasPrefix(f[0], "#") {
			return f[0] == "revert" || f[0] == "r"
		}
	}
	return false
}

func (r *repo) rebaseCount(op Operation) (done, of int) {
	if op != Rebasing {
		return 0, 0
	}
	num := func(path string) int {
		b, err := readGitFile(r.fsys, filepath.Join(r.gitDir, path))
		if err != nil {
			return 0
		}
		n, err := strconv.Atoi(strings.TrimSpace(string(b)))
		if err != nil {
			return 0
		}
		return n
	}
	dir, at, last := "rebase-merge", "msgnum", "end"
	if _, err := r.fsys.Stat(filepath.Join(r.gitDir, dir)); err != nil {
		dir, at, last = "rebase-apply", "next", "last"
	}
	stopped, of := num(filepath.Join(dir, at)), num(filepath.Join(dir, last))
	if stopped < 1 || of < 1 || stopped > of {
		return 0, 0
	}
	done = stopped - 1
	if _, err := r.fsys.Stat(filepath.Join(r.gitDir, dir, "amend")); err == nil {
		done = stopped
	}
	return done, of
}

func (r *repo) Resolve(ctx context.Context, refs ...Ref) (map[Ref]Oid, error) {
	out := make(map[Ref]Oid, len(refs))
	if len(refs) == 0 {
		return out, nil
	}
	var in strings.Builder
	for _, ref := range refs {
		if strings.ContainsAny(string(ref), "\n ") || ref == "" {
			continue
		}
		in.WriteString(string(ref))
		in.WriteByte('\n')
	}
	text, err := r.input(ctx, strings.NewReader(in.String()), nil, "cat-file", "--batch-check=%(objectname)")
	if err != nil {
		return nil, err
	}
	answers := strings.Split(strings.TrimRight(text, "\n"), "\n")
	i := 0
	for _, ref := range refs {
		if strings.ContainsAny(string(ref), "\n ") || ref == "" {
			continue
		}
		if i >= len(answers) {
			break
		}
		a := answers[i]
		i++
		if strings.HasSuffix(a, " missing") || strings.HasSuffix(a, " ambiguous") || strings.Contains(a, " ") || a == "" {
			continue
		}
		out[ref] = Oid(a)
	}
	return out, nil
}

func (r *repo) CommitsByPrefix(ctx context.Context, prefix string) ([]Oid, error) {
	if !hexPrefix(prefix) {
		return nil, fmt.Errorf("%q is no commit id: %w", prefix, ErrNotFound)
	}
	out, err := r.read(ctx, "rev-parse", "--disambiguate="+strings.ToLower(prefix))
	if err != nil {
		return nil, err
	}
	ids := lines(out)
	if len(ids) == 0 {
		return nil, nil
	}
	text, err := r.input(ctx, strings.NewReader(strings.Join(ids, "\n")+"\n"), nil, "cat-file", "--batch-check=%(objectname) %(objecttype)")
	if err != nil {
		return nil, err
	}
	var commits []Oid
	for _, l := range lines(text) {
		if oid, kind, ok := strings.Cut(l, " "); ok && kind == "commit" {
			commits = append(commits, Oid(oid))
		}
	}
	return commits, nil
}

func hexPrefix(s string) bool {
	if len(s) < 4 || len(s) > 64 {
		return false
	}
	return strings.Trim(strings.ToLower(s), "0123456789abcdef") == ""
}

func (r *repo) Refs(ctx context.Context, prefixes ...string) ([]RefInfo, error) {
	args := append([]string{"for-each-ref", "--format=%(refname)%00%(objectname)%00%(upstream)%00%(symref)", "--end-of-options"}, prefixes...)
	out, err := r.read(ctx, args...)
	if err != nil {
		return nil, err
	}
	var refs []RefInfo
	for _, l := range lines(out) {
		f := strings.Split(l, "\x00")
		if len(f) < 4 {
			continue
		}
		refs = append(refs, RefInfo{Name: Ref(f[0]), Oid: Oid(f[1]), Upstream: Ref(f[2]), Symref: Ref(f[3])})
	}
	return refs, nil
}

func (r *repo) Compare(ctx context.Context, a, b Oid) (Comparison, error) {
	if a == "" || b == "" {
		return Comparison{}, fmt.Errorf("compare %q with %q: %w", a, b, ErrNotFound)
	}
	out, err := r.read(ctx, "rev-list", "--left-right", "--count", "--end-of-options", string(a)+"..."+string(b), "--")
	if err != nil {
		return Comparison{}, err
	}
	f := strings.Fields(out)
	if len(f) != 2 {
		return Comparison{}, fmt.Errorf("git rev-list --count said %q", out)
	}
	var c Comparison
	c.OnlyA, _ = strconv.Atoi(f[0])
	c.OnlyB, _ = strconv.Atoi(f[1])
	base, _, code, err := r.exit(ctx, "merge-base", "--end-of-options", string(a), string(b))
	if err != nil {
		return Comparison{}, err
	}
	if code == 0 {
		c.MergeBase = Oid(strings.TrimSpace(base))
	}
	return c, nil
}

func (r *repo) MergeBase(ctx context.Context, a, b Oid) (Oid, error) {
	if a == "" || b == "" {
		return "", fmt.Errorf("merge base of %q and %q: %w", a, b, ErrNotFound)
	}
	out, stderr, code, err := r.exit(ctx, "merge-base", "--end-of-options", string(a), string(b))
	switch {
	case err != nil:
		return "", err
	case code == 0:
		return Oid(strings.TrimSpace(out)), nil
	case code == 1 && strings.TrimSpace(stderr) == "":
		return "", nil
	}
	return "", classified(stderr, fmt.Errorf("git merge-base: %s", gitcmd.Said(stderr)))
}

func (r *repo) IsAncestor(ctx context.Context, ancestor, of Oid) (bool, error) {
	_, stderr, code, err := r.exit(ctx, "merge-base", "--is-ancestor", "--end-of-options", string(ancestor), string(of))
	switch {
	case err != nil:
		return false, err
	case code == 0:
		return true, nil
	case code == 1:
		return false, nil
	}
	return false, classified(stderr, fmt.Errorf("git merge-base --is-ancestor: %s", gitcmd.Said(stderr)))
}

func (r *repo) Reflog(ctx context.Context, ref Ref, limit int) ([]ReflogEntry, error) {
	args := []string{"log", "-g", "--date=unix", "--format=%H%x00%gd%x00%gs"}
	if limit > 0 {
		args = append(args, "-n", strconv.Itoa(limit))
	}
	out, err := r.read(ctx, append(args, "--end-of-options", string(ref), "--")...)
	if err != nil {
		return nil, err
	}
	var entries []ReflogEntry
	for _, l := range lines(out) {
		f := strings.SplitN(l, "\x00", 3)
		if len(f) < 3 {
			continue
		}
		e := ReflogEntry{Oid: Oid(f[0]), Text: f[2], Action: reflogAction(f[2])}
		if i := strings.LastIndex(f[1], "@{"); i >= 0 {
			if secs, err := strconv.ParseInt(strings.TrimSuffix(f[1][i+2:], "}"), 10, 64); err == nil {
				e.At = time.Unix(secs, 0)
			}
		}
		entries = append(entries, e)
	}
	return entries, nil
}

func reflogAction(subject string) ReflogAction {
	what, _, _ := strings.Cut(subject, ":")
	switch {
	case what == "commit (amend)":
		return ReflogAmend
	case what == "commit (merge)", strings.HasPrefix(what, "merge"):
		return ReflogMerge
	case strings.HasPrefix(what, "commit"):
		return ReflogCommit
	case strings.HasPrefix(what, "rebase"):
		return ReflogRebase
	case strings.HasPrefix(what, "reset"):
		return ReflogReset
	case strings.HasPrefix(what, "pull"):
		return ReflogPull
	case what == "branch":
		return ReflogBranch
	case what == "update by push":
		return ReflogUpdateByPush
	case strings.HasPrefix(what, "fetch"):
		return ReflogFetch
	}
	return ReflogOther
}

func (r *repo) Config(ctx context.Context) (Config, error) {
	out, err := r.read(ctx, "config", "-z", "--list", "--show-scope")
	if err != nil {
		return Config{}, err
	}
	c := Config{Branches: map[string]BranchConfig{}}
	remotes := map[string]*Remote{}
	var order []string
	remote := func(name string) *Remote {
		if rm, ok := remotes[name]; ok {
			return rm
		}
		remotes[name] = &Remote{Name: name}
		order = append(order, name)
		return remotes[name]
	}
	recs := strings.Split(out, "\x00")
	for i := 0; i+1 < len(recs); i += 2 {
		if recs[i] == "command" {
			continue
		}
		key, value, _ := strings.Cut(recs[i+1], "\n")
		lk := strings.ToLower(key)
		switch {
		case lk == "user.name":
			c.UserName = value
		case lk == "user.email":
			c.UserEmail = value
		case lk == "commit.gpgsign":
			c.SignsCommits = configBool(value)
		case lk == "core.hookspath":
			c.HooksPath = value
		case lk == "merge.ff":
			c.NoFastForward = !strings.EqualFold(strings.TrimSpace(value), "only") && !configBool(value)
		case strings.HasPrefix(lk, "remote."):
			name, field := splitSection(key, "remote.")
			switch strings.ToLower(field) {
			case "url":
				remote(name).FetchURL = value
			case "pushurl":
				remote(name).PushURL = value
			}
		case strings.HasPrefix(lk, "branch."):
			name, field := splitSection(key, "branch.")
			b := c.Branches[name]
			switch strings.ToLower(field) {
			case "remote":
				b.Remote = value
			case "merge":
				b.Merge = Ref(value)
			default:
				continue
			}
			c.Branches[name] = b
		}
	}
	for _, name := range order {
		rm := remotes[name]
		if rm.FetchURL == "" && rm.PushURL == "" {
			continue
		}
		if rm.PushURL == "" {
			rm.PushURL = rm.FetchURL
		}
		c.Remotes = append(c.Remotes, *rm)
	}
	c.Identity = identity(r.fsys, r.top, c.UserName, c.UserEmail)
	return c, nil
}

func identity(fsys files.FS, dir, name, email string) string {
	if e, ok := fsys.(gitcmd.CommitsElsewhere); ok {
		if n, m, there := e.CommitsAs(dir); there {
			return namedAs(cmp.Or(n, name), cmp.Or(m, email))
		}
	}
	if v := fsys.Getenv("GIT_COMMITTER_NAME"); v != "" {
		name = v
	}
	if v := fsys.Getenv("GIT_COMMITTER_EMAIL"); v != "" {
		email = v
	}
	return namedAs(name, email)
}

func CommitsAs(env []string, c Config) string {
	of := func(key, set string) string {
		for _, kv := range slices.Backward(env) {
			if v, ok := strings.CutPrefix(kv, key+"="); ok && v != "" {
				return v
			}
		}
		return set
	}
	if namedAs(of("GIT_AUTHOR_NAME", c.UserName), of("GIT_AUTHOR_EMAIL", c.UserEmail)) == "" {
		return ""
	}
	return namedAs(of("GIT_COMMITTER_NAME", c.UserName), of("GIT_COMMITTER_EMAIL", c.UserEmail))
}

func namedAs(name, email string) string {
	if name == "" || email == "" {
		return ""
	}
	return name + " <" + email + ">"
}

func splitSection(key, section string) (name, field string) {
	rest := key[len(section):]
	i := strings.LastIndex(rest, ".")
	if i < 0 {
		return rest, ""
	}
	return rest[:i], rest[i+1:]
}

func configBool(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "true", "yes", "on", "1", "":
		return true
	}
	return false
}

func (r *repo) Paths(ctx context.Context) (Paths, error) {
	if err := ctx.Err(); err != nil {
		return Paths{}, err
	}
	out, _, err := gitcmd.SpawnUser(r.fsys, r.top, "rev-parse", "--path-format=absolute", "--git-path", "hooks", "--git-path", "info/exclude").Output()
	if err != nil {
		return Paths{}, fmt.Errorf("git rev-parse --git-path: %w", err)
	}
	p := Paths{GitDir: r.gitDir, CommonDir: r.common, Top: r.top}
	sc := bufio.NewScanner(strings.NewReader(string(out)))
	var got []string
	for sc.Scan() {
		got = append(got, sc.Text())
	}
	if len(got) >= 2 {
		p.Hooks, p.InfoExclude = r.abs(got[0]), r.abs(got[1])
	}
	return p, nil
}

func (r *repo) Shallow(ctx context.Context) (bool, error) {
	out, err := r.read(ctx, "rev-parse", "--is-shallow-repository")
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(out) == "true", nil
}
