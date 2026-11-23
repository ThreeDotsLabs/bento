package ui

import (
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

func (u *UI) shownTabTitle(wt core.Worktree, tab core.Tab) string {
	if tab.Renamed || len(tab.Panes) == 0 {
		return tab.Title
	}
	p := tab.Active()
	if p.PR <= 0 || p.Kind != core.PanePR && p.Kind != core.PaneDiff {
		return tab.Title
	}
	w := u.WordsOf(wt.ID)
	if w.RefMark == "#" || w.Site == "" {
		return tab.Title
	}
	switch {
	case p.Kind == core.PanePR && p.PR > 0:
		if rest, ok := strings.CutPrefix(tab.Title, "#"+strconv.Itoa(p.PR)); ok {
			return w.Ref(p.PR) + rest
		}
	case p.Kind == core.PaneDiff && p.PR > 0:
		if rest, ok := strings.CutPrefix(tab.Title, core.PRDiffTabPrefix(p.PR)); ok {
			return w.Short + " " + w.Ref(p.PR) + ": " + rest
		}
	}
	return tab.Title
}
