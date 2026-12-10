package app

import (
	"fmt"
	"path/filepath"
	"sync"

	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

type openRepos struct {
	mu     sync.Mutex
	repos  map[string]git.Repo
	pinned map[string]git.Repo
}

func (a *App) gitRepo(dir string) (git.Repo, error) {
	dir = filepath.Clean(dir)
	a.opened.mu.Lock()
	r, ok := a.opened.pinned[dir]
	if !ok {
		r, ok = a.opened.repos[dir]
	}
	a.opened.mu.Unlock()
	if ok {
		return r, nil
	}
	var err error
	if _, _, ok := remenv.SplitRemEnvPath(dir); ok {
		if a.RemEnvs.Git != nil {
			r, err = a.RemEnvs.Git.Open(dir)
		} else {
			r, err = git.OpenReal(a.remEnvFiles, dir)
			if err == nil {
				err = onlyItsRemEnv(r, dir)
			}
		}
	} else {
		r, err = a.Git.Open(dir)
	}
	if err != nil {
		return nil, err
	}
	a.opened.mu.Lock()
	defer a.opened.mu.Unlock()
	if a.opened.repos == nil {
		a.opened.repos = map[string]git.Repo{}
	}
	if kept, ok := a.opened.repos[dir]; ok {
		return kept, nil
	}
	a.opened.repos[dir] = r
	return r, nil
}

func (a *App) gitAt(dir string) git.Repo {
	r, err := a.gitRepo(dir)
	if err != nil {
		return git.Broken(err)
	}
	return r
}

func (a *App) realAt(dir string) git.Real {
	r, err := a.gitRepo(dir)
	if err != nil {
		return git.Broken(err)
	}
	return realOf(r)
}

func (a *App) forgetRepo(dir string) {
	dir = filepath.Clean(dir)
	a.opened.mu.Lock()
	defer a.opened.mu.Unlock()
	delete(a.opened.repos, dir)
}

func (a *App) changeCheckout(paths []string, do func()) {
	for _, p := range paths {
		if p != "" {
			a.forgetRepo(p)
		}
	}
	defer func() {
		for _, p := range paths {
			if p != "" {
				a.forgetRepo(p)
			}
		}
	}()
	do()
}

func (a *App) freshAt(dir string) git.Repo {
	a.forgetRepo(dir)
	return a.gitAt(dir)
}

func realOf(r git.Repo) git.Real {
	if real, ok := r.(git.Real); ok {
		return real
	}
	return git.Broken(fmt.Errorf("this needs real git, and the repository is %T", r))
}

func onlyItsRemEnv(r git.Repo, dir string) error {
	host, _, _, err := remenv.RemEnvPathOf(dir)
	if err != nil {
		return err
	}
	top, gitDir, common, ok := git.FoldersOf(r)
	if !ok {
		return nil
	}
	for _, p := range []string{top, gitDir, common} {
		if id, _, on, err := remenv.RemEnvPathOf(p); err != nil || !on || id != host || filepath.Clean(p) != p {
			return fmt.Errorf("%s: its git named %q, a folder off its remote environment: %w", dir, p, git.ErrNotARepository)
		}
	}
	return nil
}
