package app

import (
	"fmt"
	"io/fs"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

const (
	pasteQuiet = time.Second
	pasteTick  = 250 * time.Millisecond
)

type pasteJobs struct {
	seq     atomic.Int64
	stops   sync.Map
	notices map[core.ID]core.ID
}

func (a *App) startPasteJob(stop *atomic.Bool) core.ID {
	id := core.ID(fmt.Sprintf("paste%d", a.pastes.seq.Add(1)))
	a.pastes.stops.Store(id, stop)
	return id
}

func (a *App) endPasteJob(id core.ID) {
	a.pastes.stops.Delete(id)
	if n, ok := a.pastes.notices[id]; ok {
		delete(a.pastes.notices, id)
		a.apply(a.now(), core.DismissNotice{ID: n})
	}
}

func (a *App) stopPaste(ev core.StopPasteRequested) {
	if s, ok := a.pastes.stops.Load(ev.Job); ok {
		s.(*atomic.Bool).Store(true)
	}
}

func (a *App) pasteProgress(id, wt core.ID, total int, copied *atomic.Int64, done <-chan struct{}) {
	select {
	case <-done:
		return
	case <-time.After(pasteQuiet):
	}
	t := time.NewTicker(pasteTick)
	defer t.Stop()
	for {
		n := int(copied.Load())
		a.post(func() {
			if _, running := a.pastes.stops.Load(id); !running {
				return
			}
			note := core.Notice{
				Kind: core.PasteProgressKind, WorktreeID: wt, Info: true,
				Title:    fmt.Sprintf("Copying %s of %s files…", commas(n), commas(total)),
				Progress: &core.NoticeProgress{Running: true, Percent: pastePercent(n, total), Cancel: core.StopPaste{Job: id}},
			}
			if a.pastes.notices == nil {
				a.pastes.notices = map[core.ID]core.ID{}
			}
			if nid, ok := a.pastes.notices[id]; ok {
				note.ID = nid
				a.apply(a.now(), core.UpdateNotice{Notice: note})
				return
			}
			a.apply(a.now(), core.AddNotice{Notice: note})
			if k := len(a.State.Notices); k > 0 {
				a.pastes.notices[id] = a.State.Notices[k-1].ID
			}
		})
		select {
		case <-done:
			return
		case <-t.C:
		}
	}
}

func countFiles(fsys files.FS, srcs []string) int {
	n := 0
	for _, s := range srcs {
		_ = fsys.WalkDir(s, func(_ string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				n++
			}
			return nil
		})
	}
	return n
}

func pastePercent(n, total int) int {
	if total <= 0 {
		return 0
	}
	return min(n*100/total, 100)
}

func commas(n int) string {
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}
