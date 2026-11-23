package app

import (
	"context"
	"fmt"
	"path/filepath"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/github"
)

const keepPastedFiles = 100

func (a *App) pastedFilesDir() string {
	return filepath.Join(a.sandboxCache(), "github-attachments")
}

func (a *App) PasteAttachment(then func(paths []string, clipboard bool, problem string)) {
	pb := a.Sandbox.Pasteboard
	if pb == nil {
		then(nil, false, "")
		return
	}
	dir := a.pastedFilesDir()
	a.background(func() {
		var paths []string
		problem := ""
		img := pb.Image()
		if len(img) > 0 {
			switch {
			case len(img) > github.AttachmentImageLimit:
				problem = fmt.Sprintf("The picture is %d MB: GitHub takes pictures up to 10 MB.", (len(img)+1<<20-1)>>20)
			default:
				path, err := savePromptImage(a.Files, dir, img, a.now())
				if err != nil {
					problem = fmt.Sprintf("The picture couldn't be saved: %v.", err)
				} else {
					paths = append(paths, path)
				}
			}
		} else {
			for _, f := range pb.Files() {
				info, err := a.Files.Stat(f)
				if err != nil || info.IsDir() {
					continue
				}
				if err := github.CheckAttachment(f, info.Size()); err != nil {
					problem = err.Error()
					continue
				}
				paths = append(paths, f)
			}
		}
		a.post(func() { then(paths, len(img) > 0, problem) })
	})
}

func uploadPosted(a *App, c forge.API, repo forge.Repo, body string, files []core.PostedFile) (string, error) {
	if repo.Name == "" {
		return body, fmt.Errorf("bento can't tell the repository to upload %s to yet", files[0].Name)
	}
	up := c
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	id, err := up.RepoID(ctx, repo)
	if err != nil {
		return body, err
	}
	names := make([]string, 0, len(files))
	urls := map[string]string{}
	for _, f := range files {
		u, err := up.UploadAttachment(a.Files, ctx, id, f.Path)
		if err != nil {
			return body, fmt.Errorf("GitHub did not take %s: %w; nothing was posted", f.Name, err)
		}
		names, urls[f.Name] = append(names, f.Name), u
	}
	return forge.PlaceAttachments(body, names, urls), nil
}
