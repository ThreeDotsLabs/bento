package windowview

import (
	"path/filepath"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const rerunBoxLines = 6

type rerunState struct {
	Box                 widget.Editor
	line                string
	run, dismiss, reset widget.Clickable
}

func rerunShown(pane core.Pane, t uiview.Terminal) bool {
	if pane.Kind != core.PaneShell || pane.Rerun.None() || t == nil {
		return false
	}
	_, exited := t.ExitCode()
	return !exited
}

func RerunHead(r core.Rerun) string {
	if r.Before == "" {
		return "This was running here before bento restarted"
	}
	return "This was running here before " + r.Before
}

func filtersOf(in []key.Filter) []event.Filter {
	out := make([]event.Filter, len(in))
	for i, f := range in {
		out[i] = f
	}
	return out
}

func rerunDir(u *WindowView, pane core.Pane) string {
	dir := pane.Cwd
	if dir == "" {
		if _, wt, _, ok := u.State().Pane(pane.ID); ok {
			dir = wt.Path
		} else if u.State().InTerminalWindow(pane.ID) {
			dir = u.Home()
		}
	}
	dir = core.PlacePath(dir)
	if home := u.Home(); home != "" {
		if rel, err := filepath.Rel(home, dir); err == nil && rel != ".." && !strings.HasPrefix(rel, "../") {
			return filepath.Join("~", rel)
		}
	}
	return dir
}
