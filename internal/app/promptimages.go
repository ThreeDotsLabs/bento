package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/diffimage"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

const keepPromptImages = 100

func (a *App) promptImagesDir() string {
	return filepath.Join(a.sandboxCache(), "prompt-images")
}

type FieldHands struct {
	Ask  func(ask core.PictureAsk, choose func(row int))
	Text func()
	Took func(pictures []string, words, problem string)
}

func (a *App) PastePromptPicturesWith(kind core.AgentKind, text string, ask func(core.PictureAsk, func(int)), typeText func(), took func(pictures []string, words, problem string)) {
	a.PastePromptPictures(kind, text, FieldHands{Ask: ask, Text: typeText, Took: took})
}

func (a *App) PastePromptPictures(kind core.AgentKind, text string, hands FieldHands) {
	pb := a.Sandbox.Pasteboard
	if pb == nil {
		if text != "" {
			hands.Text()
		}
		return
	}
	dir := a.promptImagesDir()
	a.background(func() {
		c := readCopied(a.Files, pb, kind.TakesPicture, text)
		a.post(func() {
			take := func(ch pasteChoice) {
				now := a.now()
				a.background(func() {
					t := takeCopied(a.Files, pb, c, ch, dir, c.files, MaxPaste, now)
					prunePictures(a.Files, dir, keepPromptImages)
					a.post(func() { hands.Took(t.pictures, pathWords(t.words), strings.Join(t.problems, " ")) })
				})
			}
			switch {
			case !c.visual():
				if text != "" {
					hands.Text()
				}
			case c.asks():
				ask, rows := c.pictureAsk(kind.Name())
				hands.Ask(ask, func(row int) {
					switch {
					case row < 0 || row >= len(rows):
					case rows[row] == choiceNames:
						hands.Text()
					default:
						take(rows[row])
					}
				})
			default:
				take(choiceAttach)
			}
		})
	})
}

func savePromptImage(fsys files.FS, dir string, img []byte, now time.Time) (string, error) {
	name := filepath.Join(dir, "image-"+strings.Replace(now.Format("20060102-150405.000000"), ".", "-", 1)+".png")
	if err := writeAtomic(fsys, name, img, 0o644); err != nil {
		return "", err
	}
	old, _ := fsys.Glob(filepath.Join(dir, "image-*.png"))
	sort.Strings(old)
	for len(old) > keepPromptImages {
		_ = fsys.Remove(old[0])
		old = old[1:]
	}
	return name, nil
}

func (a *App) PromptImage(path string) (pic diffimage.Picture, ok bool) {
	a.images.mu.Lock()
	e := a.images.entry("prompt\x00" + path)
	pic, ok = e.neu, e.ok
	start := !e.reading && !e.ok
	if start {
		e.reading = true
	}
	a.images.mu.Unlock()
	if !start {
		return pic, ok
	}
	a.background(func() {
		var p diffimage.Picture
		b, err := a.Files.ReadFile(path)
		switch {
		case err == nil:
			p = diffimage.Decode(b, false)
		case errors.Is(err, os.ErrNotExist):
			p = diffimage.Picture{Missing: true}
		default:
			p = diffimage.Picture{Err: err.Error()}
		}
		a.post(func() {
			a.images.mu.Lock()
			defer a.images.mu.Unlock()
			e.reading = false
			e.neu, e.ok = p, true
		})
	})
	return pic, ok
}

var imageExts = []string{".png", ".jpg", ".jpeg", ".gif", ".webp"}

func (a *App) rowImages(sc toolScope, raw string) (string, error) {
	if raw == "" || raw == "[]" {
		return "", nil
	}
	var list []string
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return "", fmt.Errorf("images is a list of file paths: %w", err)
	}
	_, own, _, ok := a.State.Pane(sc.pane)
	if !ok || own.Path == "" {
		return "", errors.New("images are files of your worktree: only an agent working in one can pass them")
	}
	root := filepath.Clean(expandHome(a.Files, own.Path))
	if real, err := a.Files.EvalSymlinks(root); err == nil {
		root = real
	}
	var out []string
	for _, name := range list {
		path := name
		if !filepath.IsAbs(path) {
			path = filepath.Join(root, path)
		}
		real, err := a.Files.EvalSymlinks(filepath.Clean(path))
		if err != nil {
			return "", fmt.Errorf("image %s isn't in your worktree %s: %w", name, own.DisplayName(), err)
		}
		path = real
		if rel, err := filepath.Rel(root, path); err != nil || rel == ".." || strings.HasPrefix(rel, "../") {
			return "", fmt.Errorf("image %s is outside your worktree %s", name, own.DisplayName())
		}
		if !slices.Contains(imageExts, strings.ToLower(filepath.Ext(path))) {
			return "", fmt.Errorf("image %s is not a picture an agent reads (%s)", name, strings.Join(imageExts, ", "))
		}
		out = append(out, path)
	}
	return strings.Join(out, "\n"), nil
}

func rowPromptImages(prompt, lines string) (string, []core.PromptImage) {
	if lines == "" {
		return prompt, nil
	}
	var images []core.PromptImage
	var unnamed []string
	for i, path := range strings.Split(lines, "\n") {
		im := core.PromptImage{N: i + 1, Path: path}
		images = append(images, im)
		if !strings.Contains(prompt, core.ImageToken(im.N)) {
			unnamed = append(unnamed, core.ImageToken(im.N))
		}
	}
	if len(unnamed) > 0 {
		prompt += "\n\n" + strings.Join(unnamed, " ")
	}
	return prompt, images
}
