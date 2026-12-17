package worktree

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

const HookCutDir = "bento-hooks"

type HookCut struct {
	Kind   string    `json:"kind"`
	Script string    `json:"script"`
	Branch string    `json:"branch"`
	Path   string    `json:"path"`
	Began  time.Time `json:"began"`
	Run    string    `json:"run"`
}

func (t Tool) run() string {
	if t.Run != "" {
		return t.Run
	}
	return strconv.Itoa(os.Getpid())
}

func (t Tool) hookCommon(ctx context.Context, dir string) (files.Root, error) {
	p, err := t.repo(dir).Paths(ctx)
	if err != nil {
		return nil, err
	}
	if p.CommonDir == "" {
		return nil, errors.New("git said no common folder for " + dir)
	}
	return files.OpenFenced(t.Files, p.CommonDir)
}

func (t Tool) runHook(ctx context.Context, kind string, o Settings, script, dir, path, branch string, lines *lineWriter) error {
	rec, err := t.keepHook(context.WithoutCancel(ctx), dir, HookCut{Kind: kind, Script: ScriptName(script), Branch: branch, Path: path, Began: time.Now(), Run: t.run()})
	err2 := runScript(ctx, t.Files, o, script, dir, path, branch, lines)
	if err == nil {
		if root, err := t.hookCommon(context.WithoutCancel(ctx), dir); err == nil {
			_ = root.Remove(rec)
			root.Close()
		}
	}
	return err2
}

func (t Tool) keepHook(ctx context.Context, dir string, h HookCut) (string, error) {
	root, err := t.hookCommon(ctx, dir)
	if err != nil {
		return "", err
	}
	defer root.Close()
	if err := root.MkdirAll(HookCutDir, 0o755); err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(h.Kind + "\x00" + h.Path))
	file := filepath.Join(HookCutDir, hex.EncodeToString(sum[:8])+".json")
	data, err := json.Marshal(h)
	if err != nil {
		return "", err
	}
	return file, files.Replace(root, file, data, 0o644)
}

func (t Tool) TakeCutHooks(ctx context.Context, dir string) ([]HookCut, error) {
	root, err := t.hookCommon(ctx, dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer root.Close()
	if fi, err := root.Lstat(HookCutDir); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, err
	} else if !fi.IsDir() {
		return nil, &fs.PathError{Op: "open", Path: HookCutDir, Err: fmt.Errorf("not a folder: %w", files.ErrFenced)}
	}
	entries, err := fs.ReadDir(root.FS(), HookCutDir)
	if err != nil {
		return nil, err
	}
	var cut []HookCut
	for _, e := range entries {
		if filepath.Ext(e.Name()) != ".json" || !e.Type().IsRegular() {
			continue
		}
		file := filepath.Join(HookCutDir, e.Name())
		data, err := files.ReadIn(root, file, maxAdminFile)
		if err != nil {
			continue
		}
		var h HookCut
		if json.Unmarshal(data, &h) != nil {
			_ = root.Remove(file)
			continue
		}
		if h.Run == t.run() {
			continue
		}
		if err := root.Remove(file); err != nil {
			continue
		}
		cut = append(cut, h)
	}
	sort.Slice(cut, func(i, j int) bool { return cut[i].Began.Before(cut[j].Began) })
	return cut, nil
}
