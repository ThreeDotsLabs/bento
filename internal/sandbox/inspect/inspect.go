package inspect

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/gitcmd"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

func Git(fsys files.FS, dir string) (sandbox.GitFacts, error) {
	r, err := git.OpenReal(fsys, dir)
	if err != nil {
		return sandbox.GitFacts{}, fmt.Errorf("%s is not a git worktree: %w", dir, err)
	}
	return GitOf(context.Background(), fsys, dir, r)
}

func GitOf(ctx context.Context, fsys files.FS, dir string, r git.Repo) (sandbox.GitFacts, error) {
	paths, err := r.Paths(ctx)
	if err != nil {
		return sandbox.GitFacts{}, fmt.Errorf("%s is not a git worktree: %w", dir, err)
	}
	gitDir, common := filepath.Clean(paths.GitDir), filepath.Clean(paths.CommonDir)
	g := sandbox.GitFacts{DotGit: filepath.Join(dir, ".git"), Common: common}
	st, err := fsys.Lstat(g.DotGit)
	if err != nil {
		return sandbox.GitFacts{}, fmt.Errorf("%s has no .git: %w", dir, err)
	}
	if st.Mode().IsRegular() {
		g.Linked, g.Admin = true, gitDir
	} else {
		g.DotGit = common
	}
	_, real := r.(git.Real)
	if real {
		if v, _ := localConfig(fsys, dir, "extensions.worktreeConfig"); strings.EqualFold(v, "true") {
			g.WorktreeConfig = true
		}
	}
	relHooks := ""
	hp := ""
	if real {
		hp = hooksPath(fsys, dir)
	} else if cfg, err := r.Config(ctx); err == nil {
		hp = cfg.HooksPath
	}
	if hp != "" {
		if !filepath.IsAbs(hp) {
			relHooks = hp
			hp = filepath.Join(dir, hp)
		}
		g.HooksPath = filepath.Clean(hp)
	}
	if list, err := r.List(ctx); err == nil {
		for _, wt := range worktree.Infos(fsys, list) {
			p := filepath.Clean(wt.Path)
			if p == dir {
				continue
			}
			if strings.HasPrefix(p, dir+"/") {
				g.Nested = append(g.Nested, p)
			}
			st, err := fsys.Lstat(filepath.Join(p, ".git"))
			if err != nil {
				continue
			}
			o := sandbox.OtherWorktree{Path: p, Main: st.IsDir()}
			if relHooks != "" {
				if hp := filepath.Join(p, relHooks); isDir(fsys, hp) {
					o.Hooks = hp
				}
			}
			g.Others = append(g.Others, o)
		}
	}
	return g, nil
}

func hooksPath(fsys files.FS, dir string) string {
	if v, err := localConfig(fsys, dir, "core.hooksPath"); err == nil && v != "" {
		return v
	}
	for _, scope := range []string{"--global", "--system"} {
		if out, err := gitcmd.UserConfig(fsys, scope, "--get", "core.hooksPath"); err == nil && strings.TrimSpace(out) != "" {
			return strings.TrimSpace(out)
		}
	}
	return ""
}

func isDir(fsys files.FS, p string) bool {
	st, err := fsys.Stat(p)
	return err == nil && st.IsDir()
}

func localConfig(fsys files.FS, dir, key string) (string, error) {
	out, err := gitcmd.Run(fsys, dir, "config", "--local", "--get", key)
	return strings.TrimSpace(out), err
}

var HomeNames = []string{"CLAUDE.md", "skills", "agents", "commands", "plugins", "output-styles"}

func Home(fsys files.FS, claudeDir string) []sandbox.HomeEntry {
	var out []sandbox.HomeEntry
	for _, name := range HomeNames {
		p := filepath.Join(claudeDir, name)
		real, err := fsys.EvalSymlinks(p)
		if err != nil {
			continue
		}
		st, err := fsys.Stat(real)
		if err != nil {
			continue
		}
		out = append(out, sandbox.HomeEntry{Name: name, Source: real, Dir: st.IsDir()})
	}
	return out
}

func ClaudeDir(fsys files.FS) (string, error) {
	if dir := fsys.Getenv("CLAUDE_CONFIG_DIR"); dir != "" {
		return dir, nil
	}
	home, err := fsys.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".claude"), nil
}

func ProjectDir(fsys files.FS, claudeDir, dir string) (string, error) {
	p := filepath.Join(claudeDir, "projects", sandbox.ProjectDirName(dir))
	if err := fsys.MkdirAll(p, 0o700); err != nil {
		return "", err
	}
	return p, nil
}

func Identity(fsys files.FS) (name, email string) {
	get := func(key string) string {
		out, _ := gitcmd.UserConfig(fsys, "--global", "--get", key)
		return strings.TrimSpace(out)
	}
	return get("user.name"), get("user.email")
}

type Run func(name string, args ...string) ([]byte, error)

func RealRun(name string, args ...string) ([]byte, error) {
	return exec.Command(name, args...).Output()
}

func Go(run Run) (modCache, private string) {
	out, err := run("go", "env", "GOMODCACHE", "GOPRIVATE")
	if err != nil {
		return "", ""
	}
	lines := strings.Split(strings.TrimRight(string(out), "\n"), "\n")
	if len(lines) > 0 {
		modCache = lines[0]
	}
	if len(lines) > 1 {
		private = lines[1]
	}
	return modCache, private
}

var ErrNoDownloads = errors.New("no Go downloads on this Mac")

func GoDownloads(fsys files.FS, modCache string) (string, error) {
	if modCache == "" {
		return "", ErrNoDownloads
	}
	p := filepath.Join(modCache, "cache", "download")
	if st, err := fsys.Stat(p); err != nil || !st.IsDir() {
		return "", ErrNoDownloads
	}
	return p, nil
}

var (
	CommitHooks = []string{"pre-commit", "prepare-commit-msg", "commit-msg", "post-commit", "post-rewrite", "post-index-change", "reference-transaction"}
	PushHooks   = []string{"pre-push"}
)

func Hooks(fsys files.FS, g sandbox.GitFacts, names ...string) []string {
	dir := g.HooksPath
	if dir == "" {
		dir = filepath.Join(g.Common, "hooks")
	}
	var out []string
	for _, n := range names {
		st, err := fsys.Stat(filepath.Join(dir, n))
		if err == nil && st.Mode().IsRegular() && st.Mode()&0o111 != 0 {
			out = append(out, n)
		}
	}
	return out
}

func XcrunCache(fsys files.FS, run Run) string {
	if dir := UserTemp(fsys, run); dir != "" {
		return filepath.Join(dir, "xcrun_db")
	}
	return ""
}

func UserTemp(fsys files.FS, run Run) string {
	out, err := run("getconf", "DARWIN_USER_TEMP_DIR")
	if err != nil {
		return ""
	}
	dir, err := fsys.EvalSymlinks(strings.TrimSpace(string(out)))
	if err != nil {
		return ""
	}
	return dir
}
