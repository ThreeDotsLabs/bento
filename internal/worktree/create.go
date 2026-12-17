package worktree

import (
	"context"
	"fmt"

	"github.com/ThreeDotsLabs/bento/internal/git"
)

type CreateOptions struct {
	Branch, Base string
	Existing     bool
	Upstream     Upstream
	Path         string
	NoHooks      bool
	Settings     Settings
}

type Upstream struct{ Remote, Branch string }

type CreateResult struct {
	Err    error
	Stop   RemoveStop
	Output string
	Hook   string
	Path   string
	NotRun bool
}

type CreateWatch struct {
	Line func(line string)
	Hook func(kind, name string)
}

func (t Tool) Create(ctx context.Context, dir string, o CreateOptions, w CreateWatch) CreateResult {
	var res CreateResult
	lines := &lineWriter{line: func(line string) {
		if w.Line != nil {
			w.Line(line)
		}
	}}
	fail := func(err error, stop RemoveStop) CreateResult {
		lines.flush()
		res.Output = lines.all.String()
		if err != nil && res.Output == "" {
			res.Output = err.Error()
		}
		res.Err, res.Stop = err, stop
		if ctx.Err() != nil {
			res.Stop = StopCancelled
		}
		return res
	}
	path, err := o.Path, error(nil)
	if path == "" {
		path, err = Place(o.Settings.Home, dir, o.Settings.Path, o.Branch)
	} else if _, statErr := t.Files.Lstat(path); statErr == nil {
		err = fmt.Errorf("%s exists again", path)
	}
	var at *Parent
	if err == nil {
		real, why := Landing(t.Files, o.Settings.Home, dir, path)
		if why != "" {
			err = fmt.Errorf("the worktree's folder %s %s: a worktree holds the repository's files and its agents write there", path, why)
		} else if at, err = MakeParent(t.Files, real); err != nil {
			err = fmt.Errorf("the worktree's folder %s can't be made: %w", path, err)
		}
	}
	if err != nil {
		return fail(err, StopOther)
	}
	defer at.Close()
	r := t.repo(dir)
	if err := follow(r.Add(ctx, git.AddWorktree{Path: at.Path, Branch: o.Branch, Base: git.Oid(o.Base), New: !o.Existing}), lines); err != nil {
		return fail(err, StopOther)
	}
	if err := t.landed(ctx, r, at, o, path, lines); err != nil {
		fmt.Fprintln(lines, err)
		return fail(err, StopOther)
	}
	res.Path = path
	if u := o.Upstream; !o.Existing && u.Remote != "" && u.Branch != "" {
		if err := r.SetUpstream(ctx, o.Branch, u.Remote, git.Ref("refs/heads/"+u.Branch)); err != nil {
			fmt.Fprintf(lines, "%s does not track %s/%s: %v\n", o.Branch, u.Remote, u.Branch, err)
		}
	}
	keepOutOfStatus(t.Files, context.WithoutCancel(ctx), r, dir, path)
	if err := t.onCreate(ctx, dir, path, o, w, lines, &res); err != nil {
		return fail(err, StopHook)
	}
	lines.flush()
	res.Output = lines.all.String()
	return res
}

func (t Tool) RunOnCreate(ctx context.Context, dir, path string, o CreateOptions, w CreateWatch) CreateResult {
	res := CreateResult{Path: path}
	lines := &lineWriter{line: func(line string) {
		if w.Line != nil {
			w.Line(line)
		}
	}}
	err := t.onCreate(ctx, dir, path, o, w, lines, &res)
	lines.flush()
	res.Output = lines.all.String()
	if err != nil {
		res.Err, res.Stop = err, StopHook
		if ctx.Err() != nil {
			res.Stop = StopCancelled
		}
	}
	return res
}

func (t Tool) onCreate(ctx context.Context, dir, path string, o CreateOptions, w CreateWatch, lines *lineWriter, res *CreateResult) error {
	script := o.Settings.OnCreate
	if script == "" || o.NoHooks {
		return nil
	}
	if !o.Settings.RunScript {
		res.NotRun = true
		return nil
	}
	res.Hook = ScriptName(script)
	if w.Hook != nil {
		w.Hook("on-create", res.Hook)
	}
	return t.runHook(ctx, "on-create", o.Settings, script, dir, path, o.Branch, lines)
}

func addArgs(o CreateOptions, path string) []string {
	if o.Existing {
		return []string{"worktree", "add", "--end-of-options", path, o.Branch}
	}
	args := []string{"worktree", "add", "--no-track", "-b", o.Branch, "--end-of-options", path}
	if o.Base != "" {
		args = append(args, o.Base)
	}
	return args
}

func (t Tool) CreateCommand(dir string, o CreateOptions) (string, error) {
	path, err := Place(o.Settings.Home, dir, o.Settings.Path, o.Branch)
	if err != nil {
		return "", err
	}
	line := join(append([]string{"git"}, addArgs(o, path)...))
	if script := o.Settings.OnCreate; script != "" && !o.NoHooks && o.Settings.RunScript {
		line += " && cd " + join([]string{path}) + " && echo " + join([]string{"When created: " + ScriptName(script)}) + " && " + scriptLine(script, dir, path, o.Branch)
	}
	return line, nil
}

func (t Tool) KeepOutOfStatus(dir, path string) {
	keepOutOfStatus(t.Files, context.Background(), t.repo(dir), dir, path)
}

func (t Tool) landed(ctx context.Context, r git.Repo, at *Parent, o CreateOptions, path string, lines *lineWriter) error {
	gitAt := at.Path
	if ws, err := r.List(ctx); err == nil {
		for _, w := range ws {
			if !w.Main && w.Branch == o.Branch {
				gitAt = w.Path
				break
			}
		}
	}
	err := at.Landed(t.Files, gitAt)
	if err == nil {
		return nil
	}
	ctx = context.WithoutCancel(ctx)
	words := fmt.Sprintf("the worktree's folder %s moved while git made it, through a link put on its way: %v", path, err)
	if rerr := follow(r.Remove(ctx, gitAt, true), lines); rerr != nil {
		return fmt.Errorf("%s, and Bento couldn't remove it there (%v): remove %s by hand", words, rerr, gitAt)
	}
	if !o.Existing {
		_ = r.DeleteBranch(ctx, o.Branch)
	}
	return fmt.Errorf("%s; Bento removed it there", words)
}
