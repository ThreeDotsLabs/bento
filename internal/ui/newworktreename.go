package ui

import (
	"time"

	"gioui.org/layout"
	"gioui.org/op"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/worktreename"
)

type TaskNamer func(task string, taken func(string) bool) string

const (
	taskNameSlowRead   = 2 * time.Millisecond
	taskNamePause      = 300 * time.Millisecond
	taskNameTimedReads = 3
)

type taskNameSpeed int

const (
	nameUntimed taskNameSpeed = iota
	nameFast
	nameSlow
)

func (u *UI) SetTaskNamer(n TaskNamer) {
	u.taskNamer, u.taskNameSpeed = n, nameUntimed
}

func (u *UI) nameTask(task string, taken func(string) bool) string {
	namer := u.taskNamer
	if namer == nil {
		namer = worktreename.Name
		_ = worktreename.Load()
	}
	if u.taskNameSpeed != nameUntimed {
		return namer(task, taken)
	}
	var name string
	u.taskNameSpeed = nameSlow
	for range taskNameTimedReads {
		start := time.Now()
		name = namer(task, taken)
		if time.Since(start) <= taskNameSlowRead {
			u.taskNameSpeed = nameFast
			break
		}
	}
	return name
}

func (u *UI) followName(gtx *layout.Context, f *taskField) {
	if f.branch.Text() != f.named {
		f.edited = true
	}
	text := f.text.Text()
	switch {
	case !f.edited || f.branch.Text() != "":
		f.emptiedFor = nil
	case f.emptiedFor == nil:
		f.emptiedFor = &text
	case text != *f.emptiedFor:
		f.edited, f.emptiedFor = false, nil
	}
	if f.edited {
		return
	}
	if text == f.namedFrom && f.named != "" {
		return
	}
	if gtx != nil && u.taskNameSpeed == nameSlow {
		if f.nameDue.IsZero() || text != f.nameDueFor {
			f.nameDue, f.nameDueFor = u.now.Add(taskNamePause), text
		}
		if u.now.Before(f.nameDue) {
			gtx.Execute(op.InvalidateCmd{At: f.nameDue})
			return
		}
	}
	f.nameDue, f.nameDueFor = time.Time{}, ""
	prefix := ""
	if f.cont != nil && f.cont.sub && f.cont.from.Branch != "" {
		prefix = f.cont.from.Branch + "-"
	}
	taken := func(b string) bool { return f.taken[prefix+b] }
	var name string
	if f.first.branch != "" && text == f.first.filled {
		name = prefix + core.BranchFromWords([]string{f.first.branch}, taken)
	} else {
		name = prefix + u.nameTask(text, taken)
	}
	f.named, f.namedFrom = name, text
	if f.branch.Text() != name {
		f.branch.SetText(name)
		f.branch.SetCaret(f.branch.Len(), f.branch.Len())
	}
}

func (u *UI) renameTask(f *taskField) {
	f.namedFrom = "\x00"
	u.followName(nil, f)
}
