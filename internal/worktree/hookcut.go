package worktree

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"time"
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

func (t Tool) hookCutFolder(ctx context.Context, dir string) (string, error) {
	p, err := t.repo(dir).Paths(ctx)
	if err != nil {
		return "", err
	}
	if p.CommonDir == "" {
		return "", errors.New("git said no common folder for " + dir)
	}
	return filepath.Join(p.CommonDir, HookCutDir), nil
}

func (t Tool) runHook(ctx context.Context, kind string, o Settings, script, dir, path, branch string, lines *lineWriter) error {
	rec, err := t.keepHook(context.WithoutCancel(ctx), dir, HookCut{Kind: kind, Script: ScriptName(script), Branch: branch, Path: path, Began: time.Now(), Run: t.run()})
	err2 := runScript(ctx, t.Files, o, script, dir, path, branch, lines)
	if err == nil {
		_ = t.Files.Remove(rec)
	}
	return err2
}

func (t Tool) keepHook(ctx context.Context, dir string, h HookCut) (string, error) {
	folder, err := t.hookCutFolder(ctx, dir)
	if err != nil {
		return "", err
	}
	if err := t.Files.MkdirAll(folder, 0o755); err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(h.Kind + "\x00" + h.Path))
	file := filepath.Join(folder, hex.EncodeToString(sum[:8])+".json")
	data, err := json.Marshal(h)
	if err != nil {
		return "", err
	}
	if err := t.Files.WriteFile(file+".new", data, 0o644); err != nil {
		return "", err
	}
	return file, t.Files.Rename(file+".new", file)
}

func (t Tool) TakeCutHooks(ctx context.Context, dir string) ([]HookCut, error) {
	folder, err := t.hookCutFolder(ctx, dir)
	if err != nil {
		return nil, err
	}
	entries, err := t.Files.ReadDir(folder)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var cut []HookCut
	for _, e := range entries {
		if filepath.Ext(e.Name()) != ".json" {
			continue
		}
		file := filepath.Join(folder, e.Name())
		data, err := t.Files.ReadFile(file)
		if err != nil {
			continue
		}
		var h HookCut
		if json.Unmarshal(data, &h) != nil {
			_ = t.Files.Remove(file)
			continue
		}
		if h.Run == t.run() {
			continue
		}
		if err := t.Files.Remove(file); err != nil {
			continue
		}
		cut = append(cut, h)
	}
	sort.Slice(cut, func(i, j int) bool { return cut[i].Began.Before(cut[j].Began) })
	return cut, nil
}
