package worktree

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/git"
)

type RemoveOptions struct {
	Branch, Path        string
	Force, DeleteBranch bool
	NoHooks             bool
	Foreground          bool
	Keep                bool
	Settings            Settings
}

type BranchOutcome string

const (
	BranchKept     BranchOutcome = "kept"
	BranchDeleted  BranchOutcome = "deleted"
	BranchUnmerged BranchOutcome = "unmerged"
)

type RemoveStop string

const (
	StopDirty     RemoveStop = "dirty"
	StopUnread    RemoveStop = "unread"
	StopHook      RemoveStop = "hook"
	StopCancelled RemoveStop = "cancelled"
	StopOther     RemoveStop = "other"
)

type RemoveResult struct {
	Err        error
	Stop       RemoveStop
	Dirty      []string
	Output     string
	Branch     BranchOutcome
	Hook       string
	ExitCode   int
	Deleted    string
	Removing   bool
	Background bool
	Kept       string
	NotRun     bool
}

type RemoveWatch struct {
	Line     func(line string)
	Hook     func(name string)
	Removing func()
}

const removePipeWait = 500 * time.Millisecond

const trashDir = "bento-trash"

const trashKept = 24 * time.Hour

func (t Tool) Remove(ctx context.Context, dir string, o RemoveOptions, w RemoveWatch) RemoveResult {
	res := RemoveResult{Branch: BranchKept}
	lines := &lineWriter{line: func(line string) {
		if w.Line != nil {
			w.Line(line)
		}
	}}
	fail := func(err error, stop RemoveStop) RemoveResult {
		lines.flush()
		res.Output = lines.all.String()
		res.Err, res.Stop = err, stop
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			res.ExitCode = exit.ExitCode()
		}
		if ctx.Err() != nil {
			res.Stop = StopCancelled
		}
		return res
	}
	r := t.repo(dir)
	if !o.Force {
		dirty, err := Dirty(t.repo(o.Path))
		if err != nil {
			_, _ = fmt.Fprintf(lines, "%s could not be checked for uncommitted changes:\n%s\n", filepath.Base(o.Path), err)
			return fail(err, StopUnread)
		}
		if len(dirty) > 0 {
			_, _ = fmt.Fprintf(lines, "%s has uncommitted changes:\n%s\n", filepath.Base(o.Path), strings.Join(dirty, "\n"))
			res.Dirty = dirty
			return fail(errors.New("the checkout has uncommitted changes"), StopDirty)
		}
	}
	if script := o.Settings.OnRemove; script != "" && !o.NoHooks {
		if !o.Settings.RunScript {
			res.NotRun = true
		} else if st, err := t.Files.Stat(o.Path); err == nil && st.IsDir() {
			res.Hook = ScriptName(script)
			if w.Hook != nil {
				w.Hook(res.Hook)
			}
			if err := runScript(ctx, o.Settings, script, dir, o.Path, o.Branch, lines); err != nil {
				return fail(err, StopHook)
			}
		}
	}
	res.Removing = true
	if w.Removing != nil {
		w.Removing()
	}
	if err := t.removeCheckout(ctx, r, o, lines, &res); err != nil {
		return fail(err, StopOther)
	}
	def := DefaultBranch(r)
	if o.DeleteBranch && o.Branch != "" && o.Branch != "HEAD" && res.Kept == "" && o.Branch != def {
		res.Branch = BranchUnmerged
		if integrated(context.WithoutCancel(ctx), r, def, o.Branch) {
			res.Branch = BranchDeleted
			if err := r.DeleteBranch(context.WithoutCancel(ctx), o.Branch); err != nil {
				_, _ = lines.Write([]byte(err.Error() + "\n"))
				res.Branch = BranchKept
			}
		}
	}
	lines.flush()
	res.Output = lines.all.String()
	return res
}

func (t Tool) RemoveCommand(dir string, o RemoveOptions) string {
	args := []string{"git", "worktree", "remove"}
	if o.Force {
		args = append(args, "--force")
	}
	line := join(append(args, o.Path))
	if script := o.Settings.OnRemove; script != "" && !o.NoHooks && o.Settings.RunScript {
		line = "cd " + join([]string{o.Path}) + " && " + scriptLine(script, dir, o.Path, o.Branch) + " && cd " + join([]string{dir}) + " && " + line
	}
	if o.DeleteBranch && o.Branch != "" && o.Branch != "HEAD" {
		line += " && " + join([]string{"git", "branch", "-d", o.Branch})
	}
	return line
}

func (t Tool) removeCheckout(ctx context.Context, r git.Repo, o RemoveOptions, lines *lineWriter, res *RemoveResult) error {
	bg := context.WithoutCancel(ctx)
	_ = r.Unlock(bg, o.Path)
	if o.Keep {
		err := r.Lock(bg, o.Path, keptReason)
		var trash string
		if err == nil {
			if trash, err = moveAside(t.Files, bg, r, o.Path); err != nil {
				_ = r.Unlock(bg, o.Path)
			}
		}
		if err != nil {
			res.Removing = false
			_, _ = fmt.Fprintf(lines, "%s could not be set aside to be brought back:\n%s\n", filepath.Base(o.Path), err)
			return err
		}
		res.Kept = trash
		return nil
	}
	if !o.Foreground {
		if trash, err := moveAside(t.Files, bg, r, o.Path); err == nil {
			res.Background = true
			err := forget(ctx, r, o.Path, lines)
			crash.Go("deleting a removed worktree's files", func() {
				_ = t.Files.RemoveAll(trash)
				sweepTrash(t.Files, filepath.Dir(trash))
			})
			return err
		}
	}
	return follow(r.Remove(ctx, o.Path, o.Force), lines)
}

func follow(op git.Op[git.Event, struct{}], lines *lineWriter) error {
	for e := range op.Events() {
		if out, ok := e.(git.Output); ok {
			_, _ = lines.Write([]byte(out.Text + "\n"))
		}
	}
	_, err := op.Wait()
	return err
}

const forgetStaleAfter = time.Hour

const keptReason = "bento: removed, Undo brings it back"

func forget(ctx context.Context, r git.Worktrees, path string, lines *lineWriter) error {
	err := follow(r.Remove(ctx, path, true), lines)
	_ = r.Prune(context.WithoutCancel(ctx), forgetStaleAfter)
	return err
}

func trashOf(fsys files.FS, ctx context.Context, r git.Facts) (string, error) {
	p, err := r.Paths(ctx)
	if err != nil {
		return "", err
	}
	trash := filepath.Join(p.CommonDir, trashDir)
	if err := fsys.MkdirAll(trash, 0o755); err != nil {
		return "", err
	}
	return trash, nil
}

func Keepable(fsys files.FS, r git.Facts, path string) bool {
	trash, err := trashOf(fsys, context.Background(), r)
	if err != nil {
		return false
	}
	var at, to syscall.Stat_t
	if syscall.Stat(path, &at) != nil || syscall.Stat(trash, &to) != nil {
		return false
	}
	return at.Dev == to.Dev
}

func moveAside(fsys files.FS, ctx context.Context, r git.Facts, path string) (string, error) {
	trash, err := trashOf(fsys, ctx, r)
	if err != nil {
		return "", err
	}
	now := time.Now()
	to := filepath.Join(trash, fmt.Sprintf("%s-%d", filepath.Base(path), now.UnixNano()))
	if err := fsys.Rename(path, to); err != nil {
		return "", err
	}
	_ = fsys.Chtimes(to, now, now)
	return to, nil
}

func sweepTrash(fsys files.FS, trash string) {
	entries, err := fsys.ReadDir(trash)
	if err != nil {
		return
	}
	for _, e := range entries {
		if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > trashKept {
			_ = fsys.RemoveAll(filepath.Join(trash, e.Name()))
		}
	}
}

func Integrated(r git.Repo, branch string) bool {
	return integrated(context.Background(), r, DefaultBranch(r), branch)
}

func integrated(ctx context.Context, r git.Repo, def, branch string) bool {
	if branch == def {
		return false
	}
	got, err := r.Resolve(ctx, git.Ref("refs/heads/"+branch), git.Ref("refs/heads/"+def), git.Ref("refs/remotes/origin/"+def))
	if err != nil {
		return false
	}
	head := got[git.Ref("refs/heads/"+branch)]
	target := integrationTarget(ctx, r, def, got)
	if head == "" || target == "" {
		return false
	}
	if yes, err := r.IsAncestor(ctx, head, target); err == nil && yes {
		return true
	}
	if mb, err := r.MergeBase(ctx, target, head); err == nil && mb != "" {
		if own, err := r.Files(ctx, git.Commit(mb), git.Commit(head), git.DiffOptions{}); err == nil && len(own) == 0 {
			return true
		}
	}
	if same, err := r.Files(ctx, git.Commit(target), git.Commit(head), git.DiffOptions{}); err == nil && len(same) == 0 {
		return true
	}
	if s, ok := r.(git.Real); ok {
		tree, conflicts, err := s.MergeTree(ctx, target, head)
		if err == nil && len(conflicts) == 0 && tree != "" {
			trees, err := r.Resolve(ctx, git.Ref(string(target)+"^{tree}"))
			if err == nil && trees[git.Ref(string(target)+"^{tree}")] == tree {
				return true
			}
		}
	}
	return false
}

func integrationTarget(ctx context.Context, r git.Facts, def string, got map[git.Ref]git.Oid) git.Oid {
	local, remote := got[git.Ref("refs/heads/"+def)], got[git.Ref("refs/remotes/origin/"+def)]
	switch {
	case remote == "":
		return local
	case local == "":
		return remote
	}
	if yes, err := r.IsAncestor(ctx, local, remote); err == nil && yes {
		return remote
	}
	return local
}

var ansi = regexp.MustCompile(`\x1b\[[0-9;?]*[a-zA-Z]`)

func DeleteBranch(r git.Repo, branch string) error {
	if branch == DefaultBranch(r) {
		return fmt.Errorf("%s is the repository's default branch", branch)
	}
	return r.DeleteBranch(context.Background(), branch)
}

func Dirty(r git.Changes) ([]string, error) {
	st, err := r.Status(context.Background(), git.StatusOptions{Untracked: true})
	if err != nil {
		return nil, err
	}
	var files []string
	for _, f := range st.Files {
		files = append(files, porcelain(f))
	}
	return files, nil
}

func porcelain(f git.FileChange) string {
	if f.Kind == git.Untracked {
		return "?? " + f.Path
	}
	code := map[git.ChangeKind]byte{git.Modified: 'M', git.Added: 'A', git.Deleted: 'D', git.Renamed: 'R', git.Unmerged: 'U', git.TypeChanged: 'T'}[f.Kind]
	x, y := byte(' '), byte(' ')
	if f.Staged {
		x = code
	}
	if f.Unstaged {
		y = code
		if f.Kind == git.Renamed || f.Kind == git.Added && f.Staged {
			y = 'M'
		}
	}
	if f.OldPath != "" {
		return string([]byte{x, y}) + " " + f.OldPath + " -> " + f.Path
	}
	return string([]byte{x, y}) + " " + f.Path
}

type lineWriter struct {
	mu   sync.Mutex
	buf  []byte
	all  strings.Builder
	line func(string)
}

func (l *lineWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.buf = append(l.buf, p...)
	for {
		i := bytes.IndexAny(l.buf, "\r\n")
		if i < 0 {
			return len(p), nil
		}
		l.emit(string(l.buf[:i]))
		l.buf = l.buf[i+1:]
	}
}

func (l *lineWriter) flush() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.emit(string(l.buf))
	l.buf = nil
}

func (l *lineWriter) emit(line string) {
	line = strings.TrimRight(ansi.ReplaceAllString(line, ""), " \t")
	if strings.TrimSpace(line) == "" {
		return
	}
	l.all.WriteString(line)
	l.all.WriteByte('\n')
	l.line(line)
}
