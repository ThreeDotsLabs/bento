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
	entries, err := a.Files.ReadDir(a.HistoryDir)
	if err != nil {
		return
	}
	_ = a.Files.Chmod(a.HistoryDir, historyDirMode)
	for _, e := range entries {
		if !e.Type().IsRegular() {
			continue
		}
		if info, err := e.Info(); err == nil && info.Mode().Perm()&0o077 == 0 {
			continue
		}
		_ = a.Files.Chmod(filepath.Join(a.HistoryDir, e.Name()), historyFileMode)
	}
}
