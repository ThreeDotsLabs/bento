package app

import (
	"time"

	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

type settledCopy struct {
	size    int64
	modTime time.Time
	id      string
	macSize int64
	macTime time.Time
}

func (a *App) copySettled(p string, fi remenv.FileInfo, mac string) bool {
	if !timeKnown(fi.ModTime) {
		return false
	}
	s, ok := a.remEnvsState().settled[p+"\x00"+mac]
	if !ok || s.size != fi.Size || !s.modTime.Equal(fi.ModTime) || s.id != fi.ID {
		return false
	}
	st, err := a.Files.Lstat(mac)
	return err == nil && st.Mode().IsRegular() && st.Size() == s.macSize && st.ModTime().Equal(s.macTime)
}

func (a *App) settleCopy(p string, fi remenv.FileInfo, mac string) {
	if !timeKnown(fi.ModTime) {
		return
	}
	st, err := a.Files.Lstat(mac)
	if err != nil || !st.Mode().IsRegular() {
		return
	}
	run := a.remEnvsState()
	if run.settled == nil {
		run.settled = map[string]settledCopy{}
	}
	run.settled[p+"\x00"+mac] = settledCopy{size: fi.Size, modTime: fi.ModTime, id: fi.ID, macSize: st.Size(), macTime: st.ModTime()}
}

func timeKnown(t time.Time) bool {
	return !t.IsZero() && t.Unix() > 0
}
