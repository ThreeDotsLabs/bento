package remenvserver

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/adapters/gitcmd"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

const gitDirsName = "gitdirs.json"

type gitFolders struct {
	Common string `json:"common"`
	Admin  string `json:"admin"`
}

func (s *Server) gitDirsFile() string { return filepath.Join(StateDir(s.Home), gitDirsName) }

func (s *Server) gitDirs() map[string]gitFolders {
	m := map[string]gitFolders{}
	if b, err := os.ReadFile(s.gitDirsFile()); err == nil {
		_ = json.Unmarshal(b, &m)
	}
	return m
}

func readGitFolders(ctx context.Context, wt string) (gitFolders, error) {
	out, err := gitcmd.CommandContext(osFiles, ctx, wt, "rev-parse", "--path-format=absolute", "--git-common-dir", "--absolute-git-dir").Output()
	if err != nil {
		return gitFolders{}, fmt.Errorf("reading %s's git folder. %s", wt, programSaid("git", out, err))
	}
	f := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(f) != 2 {
		return gitFolders{}, fmt.Errorf("reading %s's git folder: git said %q", wt, out)
	}
	return gitFolders{Common: filepath.Clean(f[0]), Admin: filepath.Clean(f[1])}, nil
}

func (s *Server) recordGit(ctx context.Context, wt string) error {
	g, err := readGitFolders(ctx, wt)
	if err != nil {
		return err
	}
	return s.keepGit(wt, g)
}

func (s *Server) keepGit(wt string, g gitFolders) error {
	s.roots.mu.Lock()
	defer s.roots.mu.Unlock()
	m := s.gitDirs()
	m[filepath.Clean(wt)] = g
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return writePrivate(s.gitDirsFile(), b)
}

func (s *Server) gitOf(ctx context.Context, wt, repoDir string) (gitFolders, error) {
	now, err := readGitFolders(ctx, wt)
	if err != nil {
		return gitFolders{}, err
	}
	rec, ok := s.gitDirs()[filepath.Clean(wt)]
	if !ok {
		clone := ""
		if repoDir != "" {
			if c, err := s.expandHome(repoDir); err == nil {
				clone = c
			}
		}
		if !ownClone(s.Roots(), clone, now) {
			return gitFolders{}, fmt.Errorf("%s's git folder %s is none bento made here", wt, now.Common)
		}
		if err := s.keepGit(wt, now); err != nil {
			return gitFolders{}, err
		}
		return now, nil
	}
	if now != rec {
		return gitFolders{}, fmt.Errorf("%s's git folder is %s now, not %s as bento made it: something in the worktree changed where git looks; nothing starts there", wt, now.Common, rec.Common)
	}
	return rec, nil
}

func agentGitMounts(wt string, g gitFolders, hooks, level, empty string) []string {
	bind := func(p string, ro bool) string {
		m := "type=bind,src=" + p + ",dst=" + p
		if ro {
			m += ",readonly"
		}
		return m
	}
	if level == remenv.GitCommitMain {
		if mainGitPinnable(g, hooks) {
			return mainGitMounts(wt, g, hooks, bind)
		}
		level = remenv.GitCommit
	}
	switch level {
	case remenv.GitHidden:
		return []string{bind(wt, false), "type=bind,src=" + empty + ",dst=" + filepath.Join(wt, ".git") + ",readonly"}
	case remenv.GitCommit:
	default:
		out := []string{bind(wt, false), bind(filepath.Join(wt, ".git"), true), bind(g.Common, true)}
		return append(out, hooksMounts(wt, hooks, bind)...)
	}
	out := []string{
		bind(wt, false),
		bind(filepath.Join(wt, ".git"), true),
		bind(g.Common, true),
	}
	for _, d := range []string{"objects", "refs", "logs"} {
		if fileExists(filepath.Join(g.Common, d)) {
			out = append(out, bind(filepath.Join(g.Common, d), false))
		}
	}
	out = append(out, bind(g.Admin, false))
	for _, f := range []string{"commondir", "gitdir", "config.worktree"} {
		if fileExists(filepath.Join(g.Admin, f)) {
			out = append(out, bind(filepath.Join(g.Admin, f), true))
		}
	}
	return append(out, hooksMounts(wt, hooks, bind)...)
}

func mainGitPinnable(g gitFolders, hooks string) bool {
	own := hooks == "" || hooks == filepath.Join(g.Common, "hooks")
	if !own && strings.HasPrefix(hooks, g.Common+string(filepath.Separator)) {
		return false
	}
	return fileExists(filepath.Join(g.Common, "config")) && (!own || fileExists(filepath.Join(g.Common, "hooks")))
}

func mainGitMounts(wt string, g gitFolders, hooks string, bind func(string, bool) string) []string {
	out := []string{bind(wt, false), bind(filepath.Join(wt, ".git"), true), bind(g.Common, false)}
	for _, name := range remenv.MainCheckoutPins {
		if at := filepath.Join(g.Common, name); fileExists(at) {
			out = append(out, bind(at, true))
		}
	}
	out = append(out, bind(g.Admin, false))
	for _, f := range []string{"commondir", "gitdir", "config.worktree"} {
		if fileExists(filepath.Join(g.Admin, f)) {
			out = append(out, bind(filepath.Join(g.Admin, f), true))
		}
	}
	return append(out, hooksMounts(wt, hooks, bind)...)
}

func hooksMounts(wt, hooks string, bind func(string, bool) string) []string {
	rel, ok := strings.CutPrefix(hooks, wt+string(filepath.Separator))
	if !ok || hooks == "" {
		return nil
	}
	var out []string
	parts := strings.Split(rel, string(filepath.Separator))
	for i := 1; i < len(parts); i++ {
		out = append(out, bind(filepath.Join(wt, filepath.Join(parts[:i]...)), false))
	}
	if fileExists(hooks) {
		out = append(out, bind(hooks, true))
	}
	return out
}

func hooksPathOf(ctx context.Context, wt string, g gitFolders) string {
	out, err := gitcmd.CommandContext(osFiles, ctx, wt, "config", "--file", filepath.Join(g.Common, "config"), "--get", "core.hooksPath").Output()
	if err != nil {
		return ""
	}
	p := strings.TrimSpace(string(out))
	if p == "" {
		return ""
	}
	if !filepath.IsAbs(p) {
		p = filepath.Join(wt, p)
	}
	return filepath.Clean(p)
}

func ownClone(roots []string, clone string, now gitFolders) bool {
	if clone == "" {
		return false
	}
	real := func(p string) string {
		if r, err := filepath.EvalSymlinks(p); err == nil {
			return r
		}
		return filepath.Clean(p)
	}
	common, admin := real(now.Common), real(now.Admin)
	if common != real(filepath.Join(clone, ".git")) || !strings.HasPrefix(admin, common+string(filepath.Separator)) {
		return false
	}
	return slices.ContainsFunc(roots, func(r string) bool { return real(r) == common })
}
