package app

import (
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

var diskOf = func(dir string) (free, total int64, ok bool) {
	var st unix.Statfs_t
	if err := unix.Statfs(dir, &st); err != nil {
		return 0, 0, false
	}
	bs := int64(st.Bsize)
	return int64(st.Bavail) * bs, int64(st.Blocks) * bs, true
}

type macDisk struct {
	mu          sync.Mutex
	at          time.Time
	free, total int64
	ok          bool
}

func (a *App) MacDisk() (free, total int64, ok bool) {
	d := &a.remEnvsState().macDisk
	d.mu.Lock()
	defer d.mu.Unlock()
	if now := time.Now(); d.at.IsZero() || now.Sub(d.at) > 30*time.Second {
		d.at = now
		d.ok = false
		if home, err := a.Files.UserHomeDir(); err == nil {
			d.free, d.total, d.ok = diskOf(home)
		}
	}
	return d.free, d.total, d.ok
}
