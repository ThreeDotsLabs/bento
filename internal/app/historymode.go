package app

import (
	"path/filepath"
)

const (
	historyDirMode  = 0o700
	historyFileMode = 0o600
)

func (a *App) closeHistory() {
	if a.HistoryDir == "" {
		return
	}
	fsys, dir := a.Files, a.HistoryDir
	a.background(func() {
		entries, err := fsys.ReadDir(dir)
		if err != nil {
			return
		}
		_ = fsys.Chmod(dir, historyDirMode)
		for _, e := range entries {
			if !e.Type().IsRegular() {
				continue
			}
			if info, err := e.Info(); err == nil && info.Mode().Perm()&0o077 == 0 {
				continue
			}
			_ = fsys.Chmod(filepath.Join(dir, e.Name()), historyFileMode)
		}
	})
}
