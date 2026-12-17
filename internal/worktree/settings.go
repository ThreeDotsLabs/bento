package worktree

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
)

type Settings struct {
	Path               string
	OnCreate, OnRemove string
	Home               string
	RunScript          bool
	Env                func() []string
}

const DefaultPath = ".worktrees/{{ branch }}"

var (
	branchHole = regexp.MustCompile(`\{\{\s*branch(\s*\|\s*sanitize)?\s*\}\}`)
	repoHole   = regexp.MustCompile(`\{\{\s*repo\s*\}\}`)
	anyHole    = regexp.MustCompile(`\{\{[^}]*\}\}`)
	unsafe     = regexp.MustCompile(`[^A-Za-z0-9._-]+`)
)

func Sanitize(branch string) string {
	return strings.Trim(unsafe.ReplaceAllString(branch, "-"), "-")
}

func Place(home, main, template, branch string) (string, error) {
	if strings.TrimSpace(template) == "" {
		template = DefaultPath
	}
	if !spacefile.WorktreeBranchLast(template) {
		return "", errors.New("worktree.path needs {{ branch }} in its last step: each worktree is a folder of its own, and nothing after its branch can lead it elsewhere")
	}
	name := Sanitize(branch)
	if name == "" || name == "." || name == ".." {
		return "", fmt.Errorf("branch %q has no letters to name a folder with", branch)
	}
	p := branchHole.ReplaceAllString(template, name)
	p = repoHole.ReplaceAllString(p, filepath.Base(main))
	if hole := anyHole.FindString(p); hole != "" {
		return "", fmt.Errorf("worktree.path knows {{ branch }} and {{ repo }}, not %s", hole)
	}
	if strings.HasPrefix(p, "~/") {
		if home == "" {
			return "", fmt.Errorf("worktree.path %s starts at a home this world doesn't have", template)
		}
		p = filepath.Join(home, p[2:])
	}
	if !filepath.IsAbs(p) {
		p = filepath.Join(main, p)
	}
	p = filepath.Clean(p)
	if p == filepath.Clean(main) {
		return "", errors.New("worktree.path is the main checkout itself: it needs {{ branch }}")
	}
	if why := loadedFolder(home, filepath.Clean(main), p); why != "" {
		return "", fmt.Errorf("worktree.path %s %s: a worktree holds the repository's files and its agents write there", template, why)
	}
	return p, nil
}

func ScriptFile(main, script string) (string, bool) {
	s := strings.TrimSpace(script)
	if s == "" || strings.ContainsAny(s, " \t\n") || !strings.HasPrefix(filepath.ToSlash(filepath.Clean(s)), ".bento/") {
		return "", false
	}
	return filepath.Join(main, filepath.Clean(s)), true
}

func ScriptName(script string) string {
	s := strings.TrimSpace(script)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i] + " …"
	}
	return s
}

func scriptEnv(main, path, branch string) []string {
	return []string{"BENTO_MAIN=" + main, "BENTO_WORKTREE=" + path, "BENTO_BRANCH=" + branch}
}

type ScriptRunner func(ctx context.Context, dir string, argv, env []string, out io.Writer) error

type RunsScriptsElsewhere interface {
	ScriptRunner(dir string) (ScriptRunner, bool)
}

func runScript(ctx context.Context, fsys files.FS, st Settings, script, main, path, branch string, out *lineWriter) error {
	defer out.flush()
	argv := []string{"/bin/sh", "-e", "-c", script}
	if file, ok := ScriptFile(main, script); ok {
		argv = []string{"/bin/sh", "-c", `if [ -x "$0" ]; then exec "$0"; else exec sh "$0"; fi`, file}
	}
	own := scriptEnv(main, path, branch)
	if r, ok := fsys.(RunsScriptsElsewhere); ok {
		if run, ok := r.ScriptRunner(path); ok {
			return run(ctx, path, argv, own, out)
		}
	}
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir = path
	var env []string
	if st.Env != nil {
		env = st.Env()
	}
	cmd.Env = append(append([]string{}, env...), own...)
	cmd.WaitDelay = removePipeWait
	cmd.Stdout, cmd.Stderr = out, out
	err := cmd.Run()
	if errors.Is(err, exec.ErrWaitDelay) {
		err = nil
	}
	return err
}

func scriptLine(script, main, path, branch string) string {
	var env []string
	for _, kv := range scriptEnv(main, path, branch) {
		k, v, _ := strings.Cut(kv, "=")
		env = append(env, k+"="+join([]string{v}))
	}
	if file, ok := ScriptFile(main, script); ok {
		return strings.Join(env, " ") + " " + join([]string{"/bin/sh", "-c", `if [ -x "$0" ]; then exec "$0"; else exec sh "$0"; fi`, file})
	}
	return strings.Join(env, " ") + " " + join([]string{"/bin/sh", "-e", "-c", script})
}

func keepOutOfStatus(fsys files.FS, ctx context.Context, r git.Facts, main, path string) {
	rel, err := filepath.Rel(main, path)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return
	}
	top, err := git.IgnorePattern(strings.Split(filepath.ToSlash(rel), "/")[0])
	if err != nil {
		return
	}
	p, err := r.Paths(ctx)
	if err != nil || p.InfoExclude == "" {
		return
	}
	_ = git.Exclude(fsys, p, "/"+top+"/")
}
