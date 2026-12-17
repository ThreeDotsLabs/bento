package app

import (
	"context"

	"github.com/ThreeDotsLabs/bento/internal/files"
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
	r, err := a.Files.OpenRoot(dir)
	if err != nil {
		return repocheck.Files{}
	}
	defer r.Close()
	fsys := files.PlainFS(r)
	look := a.repoLookup(context.Background())
	if look == nil {
		return repocheck.Read(fsys)
	}
	rr := repocheck.Repo{Look: look}
	rr.Tracked, rr.Marked = a.trackedOf(context.Background(), dir)
	if file, err := a.RepoSandbox(dir); err == nil && file.HasSandbox {
		rr.Dockerfile = file.Sandbox.Image.Dockerfile
	}
	return repocheck.ReadRepo(fsys, rr)
}
