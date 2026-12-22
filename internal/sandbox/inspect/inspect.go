package inspect

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/adapters/gitcmd"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/seatbelt"
	"github.com/ThreeDotsLabs/bento/internal/statusline"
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
	switch {
	case st.Mode().IsRegular() && gitDir != common:
		g.Linked, g.Admin = true, gitDir
	case st.Mode().IsRegular():
	default:
		g.DotGit = common
	}
	for _, name := range sandbox.MainCheckoutPins {
		if _, err := fsys.Lstat(filepath.Join(common, name)); err == nil {
			g.Present = append(g.Present, name)
		}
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

func AgentReads(fsys files.FS, g sandbox.GitFacts, names []string) sandbox.GitFacts {
	if !g.Linked {
		return g
	}
	for _, o := range g.Others {
		if !o.Main {
			continue
		}
		for _, n := range names {
			f := filepath.Join(o.Path, n)
			g.AgentReads = append(g.AgentReads, f)
			if st, err := fsys.Lstat(f); err == nil && st.Mode().IsRegular() {
				g.AgentReadsThere = append(g.AgentReadsThere, f)
			}
		}
	}
	return g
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

var HomeNames = []string{"CLAUDE.md", "agents", "commands", "plugins", "output-styles", "keybindings.json", "rules"}

var SeedNames = append(append([]string{}, HomeNames...), "settings.json")

func Home(fsys files.FS, claudeDir string) []sandbox.HomeEntry {
	return parts(fsys, claudeDir, HomeNames)
}

func Seed(fsys files.FS, claudeDir string) []sandbox.HomeEntry {
	return parts(fsys, claudeDir, SeedNames)
}

func parts(fsys files.FS, claudeDir string, names []string) []sandbox.HomeEntry {
	var out []sandbox.HomeEntry
	for _, name := range names {
		p := filepath.Join(claudeDir, name)
		real, err := fsys.EvalSymlinks(p)
		if err != nil {
			continue
		}
		st, err := fsys.Stat(real)
		if err != nil {
			continue
		}
		e := sandbox.HomeEntry{Name: name, Source: real, Dir: st.IsDir()}
		if e.Dir {
			e.Links = Links(fsys, real)
			e.Store = name == path.Dir(sandbox.PluginStore) && isDir(fsys, filepath.Join(real, path.Base(sandbox.PluginStore)))
		}
		out = append(out, e)
	}
	return out
}

func Skills(fsys files.FS, dir, at string, roots []string) (sandbox.SkillsFolder, bool) {
	real, err := fsys.EvalSymlinks(dir)
	if err != nil {
		return sandbox.SkillsFolder{}, false
	}
	if st, err := fsys.Stat(real); err != nil || !st.IsDir() {
		return sandbox.SkillsFolder{}, false
	}
	within := InSkills(fsys, append([]string{real}, roots...))
	links := Links(fsys, real)
	for i := range links {
		links[i].ReadOnly = !within(links[i].Source)
	}
	return sandbox.SkillsFolder{At: at, Source: real, Links: links}, true
}

func InSkills(fsys files.FS, roots []string) func(real string) bool {
	home, _ := realHome(fsys)
	var within []string
	for _, r := range roots {
		if rr, err := fsys.EvalSymlinks(r); err == nil && !tooOpen(home, rr) {
			within = append(within, rr)
		}
	}
	return func(real string) bool {
		return slices.ContainsFunc(within, func(r string) bool { return below(real, r) })
	}
}

func SkillsRoots(claudeHome, codexHome, macHome string) []string {
	var out []string
	if claudeHome != "" {
		out = append(out, filepath.Join(claudeHome, "skills"))
	}
	if macHome != "" {
		out = append(out, filepath.Join(macHome, ".agents", "skills"))
	}
	if codexHome != "" {
		out = append(out, filepath.Join(codexHome, "skills"))
	}
	return out
}

func below(p, dir string) bool {
	rel, err := filepath.Rel(dir, p)
	return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func Links(fsys files.FS, dir string) []sandbox.HomeLink {
	entries, err := fsys.ReadDir(dir)
	if err != nil {
		return nil
	}
	home, err := realHome(fsys)
	if err != nil {
		return nil
	}
	var out []sandbox.HomeLink
	for _, e := range entries {
		if e.Type()&fs.ModeSymlink == 0 {
			continue
		}
		p := filepath.Join(dir, e.Name())
		to, err := fsys.Readlink(p)
		if err != nil {
			continue
		}
		real, err := fsys.EvalSymlinks(p)
		if err != nil || tooOpen(home, real) {
			continue
		}
		out = append(out, sandbox.HomeLink{Name: e.Name(), To: to, Source: real})
	}
	return out
}

func realHome(fsys files.FS) (string, error) {
	home, err := fsys.UserHomeDir()
	if err != nil {
		return "", err
	}
	if real, err := fsys.EvalSymlinks(home); err == nil {
		return real, nil
	}
	return home, nil
}

func tooOpen(home, p string) bool {
	within := func(a, b string) bool {
		rel, err := filepath.Rel(b, a)
		return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
	}
	if within(home, p) {
		return true
	}
	for _, s := range seatbelt.Secrets {
		s = filepath.Join(home, s)
		if within(p, s) || within(s, p) {
			return true
		}
	}
	return false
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

var CodexNames = []string{"AGENTS.md", "rules", "prompts", "plugins", "agents"}

func ReadMacConfig(fsys files.FS, claudeHome, codexHome, macHome string) sandbox.MacConfig {
	tilde := func(p string) string { return Tilde(macHome, p) }
	cfg := sandbox.MacConfig{
		ClaudeSkills: skillNames(fsys, filepath.Join(claudeHome, "skills"), tilde),
		AgentsSkills: skillNames(fsys, filepath.Join(macHome, ".agents", "skills"), tilde),
		CodexSkills:  skillNames(fsys, filepath.Join(codexHome, "skills"), tilde),
	}
	for _, n := range HomeNames {
		if _, err := fsys.Stat(filepath.Join(claudeHome, n)); err == nil {
			cfg.ClaudeParts = append(cfg.ClaudeParts, n)
		}
	}
	for _, n := range CodexNames {
		if _, err := fsys.Stat(filepath.Join(codexHome, n)); err == nil {
			cfg.CodexParts = append(cfg.CodexParts, n)
		}
	}
	if b, err := fsys.ReadFile(filepath.Join(claudeHome, "settings.json")); err == nil {
		cfg.StatusLine = StatusMac(fsys, macHome, claudeHome).Facts(b)
	}
	cfg.Home = macHome
	return cfg
}

func StatusMac(fsys files.FS, macHome, claudeHome string) statusline.Mac {
	return statusline.Mac{FS: fsys, Home: macHome, Claude: claudeHome, TooOpen: func(p string) bool { return TooOpen(fsys, p) }}
}

func skillNames(fsys files.FS, dir string, tilde func(string) string) sandbox.SkillNames {
	out := sandbox.SkillNames{Folder: tilde(dir)}
	entries, err := fsys.ReadDir(dir)
	if err != nil {
		return out
	}
	into := map[string]bool{}
	for _, e := range entries {
		p := filepath.Join(dir, e.Name())
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if _, err := fsys.Stat(filepath.Join(p, "SKILL.md")); err != nil {
			continue
		}
		out.Names = append(out.Names, e.Name())
		if e.Type()&fs.ModeSymlink != 0 {
			out.Linked++
			if real, err := fsys.EvalSymlinks(p); err == nil {
				into[filepath.Dir(real)] = true
			}
		}
	}
	sort.Strings(out.Names)
	if len(into) == 1 {
		for d := range into {
			out.LinkedInto = tilde(d)
		}
	}
	return out
}

func Tilde(macHome, p string) string {
	if rel, err := filepath.Rel(macHome, p); err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "~/" + filepath.ToSlash(rel)
	}
	return p
}

func TooOpen(fsys files.FS, p string) bool {
	home, err := realHome(fsys)
	if err != nil {
		return true
	}
	return tooOpen(home, p)
}
