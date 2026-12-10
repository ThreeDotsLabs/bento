package main

import (
	"context"
	"path/filepath"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/machelper"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

const helperLogEvery = 15 * time.Second

type logMark struct {
	size int64
	mod  time.Time
}

func keepHelperLog(ctx context.Context, fsys files.FS, helperDir, logs string) {
	if helperDir == "" || logs == "" {
		return
	}
	var had [3]logMark
	t := time.NewTicker(helperLogEvery)
	defer t.Stop()
	for {
		had = copyHelperLog(fsys, helperDir, logs, had)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func copyHelperLog(fsys files.FS, helperDir, logs string, had [3]logMark) [3]logMark {
	for i, name := range []string{machelper.LogName, machelper.LogName + ".1", machelper.CrashLogName} {
		src := filepath.Join(helperDir, name)
		st, err := fsys.Stat(src)
		if err != nil || !st.Mode().IsRegular() {
			continue
		}
		now := logMark{size: st.Size(), mod: st.ModTime()}
		if now == had[i] {
			continue
		}
		b, err := fsys.ReadFile(src)
		if err != nil {
			continue
		}
		if err := fsys.MkdirAll(logs, 0o755); err != nil {
			continue
		}
		tmp := filepath.Join(logs, "."+name+".copying")
		if err := fsys.WriteFile(tmp, b, 0o600); err != nil {
			continue
		}
		if err := fsys.Rename(tmp, filepath.Join(logs, name)); err != nil {
			_ = fsys.Remove(tmp)
			continue
		}
		had[i] = now
	}
	return had
}
