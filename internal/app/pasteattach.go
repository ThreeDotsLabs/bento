package app

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/github"
)

const keepPastedFiles = 100

func (a *App) pastedFilesDir() string {
	return filepath.Join(a.sandboxCache(), "github-attachments")
}

func (a *App) PasteAttachment(text string, then func(paths []string, clipboard bool, problem string), typeText func()) {
	pb := a.Sandbox.Pasteboard
	if pb == nil {
		if text != "" {
			typeText()
		}
		return
	}
	dir := a.pastedFilesDir()
	var rf resolvedForge
	if sp, _, ok := a.spaceOfWorktree(a.State.ActiveWorktreeID); ok {
		rf = a.forgeForSpace(sp.ID)
	}
	a.background(func() {
		var paths, problems []string
		list := pb.Files()
		var imgs [][]byte
		if len(list) == 0 {
			imgs = pb.Images()
		}
		now := a.now()
		for i, img := range imgs {
			if len(img) > github.AttachmentImageLimit {
				problems = append(problems, fmt.Sprintf("The picture is %d MB: GitHub takes pictures up to 10 MB.", (len(img)+1<<20-1)>>20))
				continue
			}
			path, err := savePicture(a.Files, dir, img, now, i, "")
			if err != nil {
				problems = append(problems, fmt.Sprintf("The picture couldn't be saved: %v.", err))
				continue
			}
			paths = append(paths, path)
		}
		prunePictures(a.Files, dir, keepPastedFiles)
		for _, f := range list {
			info, err := a.Files.Stat(f)
			if err != nil || info.IsDir() {
				continue
			}
			if err := rf.CheckAttachment(f, info.Size()); err != nil {
				problems = append(problems, err.Error())
				continue
			}
			paths = append(paths, f)
		}
		a.post(func() {
			if len(paths) == 0 && len(problems) == 0 && text != "" {
				typeText()
				return
			}
			then(paths, len(imgs) > 0, strings.Join(problems, " "))
		})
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
	site := a.forgeFor(repo).Words().Site
	for _, f := range files {
		u, err := up.UploadAttachment(a.Files, ctx, id, f.Path)
		if err != nil {
			return body, fmt.Errorf("%s did not take %s: %w; nothing was posted", site, f.Name, err)
		}
		names, urls[f.Name] = append(names, f.Name), u
	}
	return forge.PlaceAttachments(body, names, urls), nil
}
