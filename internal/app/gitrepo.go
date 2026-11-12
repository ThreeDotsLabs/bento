package app

import (
	"fmt"
	"path/filepath"
	"sync"

	"github.com/ThreeDotsLabs/bento/internal/git"
)

type openRepos struct {
	mu    sync.Mutex
	repos map[string]git.Repo
}

func (a *App) gitRepo(dir string) (git.Repo, error) {
	dir = filepath.Clean(dir)
	a.opened.mu.Lock()
	r, ok := a.opened.repos[dir]
	a.opened.mu.Unlock()
	if ok {
		return r, nil
	}
	r, err := a.Git.Open(dir)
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

func realOf(r git.Repo) git.Real {
	if real, ok := r.(git.Real); ok {
		return real
	}
	return git.Broken(fmt.Errorf("this needs real git, and the repository is %T", r))
}
