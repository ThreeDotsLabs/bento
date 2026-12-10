package app

import (
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

func (a *App) tickShellDirs(now time.Time) {
	for id, s := range a.sessions.each() {
		a.recordShellDir(now, id, s)
	}
}

func (a *App) recordShellDir(now time.Time, id core.ID, s *session) {
	if s.agent || s.exited {
		return
	}
	dir, ok := s.dir()
	if !ok || dir == s.cwd {
		return
	}
	s.cwd = dir
	a.apply(now, core.SetPaneCwd{PaneID: id, Dir: dir})
}

func (s *session) dir() (string, bool) {
	if s.there != nil {
		return s.there()
	}
	return s.term.Cwd()
}

func shellStartDir(fsys files.FS, wtPath string, p core.Pane) string {
	if p.Cwd != "" {
		if st, err := fsys.Stat(p.Cwd); err == nil && st.IsDir() {
			return p.Cwd
		}
	}
	return dirOrHome(fsys, wtPath)
}
