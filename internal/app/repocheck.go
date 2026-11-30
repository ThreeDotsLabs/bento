package app

import (
	"context"
	"os"

	"github.com/ThreeDotsLabs/bento/internal/repocheck"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/caches"
)

func (a *App) RepoFiles(root string) repocheck.Files {
	dir := expandPath(a.Files, root)
	f := a.repoFiles(dir)
	f.Caches, f.Built = caches.Detect(a.Files, dir)
	return f
}

func (a *App) repoFiles(dir string) repocheck.Files {
	look := a.repoLookup(context.Background())
	if look == nil {
		return repocheck.Read(os.DirFS(dir))
	}
	r := repocheck.Repo{Look: look}
	r.Tracked, r.Marked = a.trackedOf(context.Background(), dir)
	if file, err := a.RepoSandbox(dir); err == nil && file.HasSandbox {
		r.Dockerfile = file.Sandbox.Image.Dockerfile
	}
	return repocheck.ReadRepo(os.DirFS(dir), r)
}
