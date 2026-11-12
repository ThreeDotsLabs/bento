package app

import (
	"context"
	"os"

	"github.com/ThreeDotsLabs/bento/internal/repocheck"
)

func (a *App) RepoFiles(root string) repocheck.Files {
	dir := expandPath(a.Files, root)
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
