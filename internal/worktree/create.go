package worktree

import (
	"context"
	"fmt"

	"github.com/ThreeDotsLabs/bento/internal/git"
)

type CreateOptions struct {
	Branch, Base string
	Existing     bool
	Path         string
	NoHooks      bool
	Settings     Settings
}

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
	if err != nil {
		return fail(err, StopOther)
	}
	r := t.repo(dir)
	if err := follow(r.Add(ctx, git.AddWorktree{Path: path, Branch: o.Branch, Base: git.Oid(o.Base), New: !o.Existing}), lines); err != nil {
		return fail(err, StopOther)
	}
	res.Path = path
	keepOutOfStatus(t.Files, context.WithoutCancel(ctx), r, dir, path)
	if script := o.Settings.OnCreate; script != "" && !o.NoHooks {
		if !o.Settings.RunScript {
			res.NotRun = true
		} else {
			res.Hook = ScriptName(script)
			if w.Hook != nil {
				w.Hook("on-create", res.Hook)
			}
			if err := runScript(ctx, o.Settings, script, dir, path, o.Branch, lines); err != nil {
				return fail(err, StopHook)
			}
		}
	}
	lines.flush()
	res.Output = lines.all.String()
	return res
}

func addArgs(o CreateOptions, path string) []string {
	if o.Existing {
		return []string{"worktree", "add", path, o.Branch}
	}
	args := []string{"worktree", "add", "-b", o.Branch, path}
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
