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
	n := p.PR
	if n <= 0 && p.Kind == core.PaneDiff {
		n = wt.PR.Number
	}
	if n <= 0 || p.Kind != core.PanePR && p.Kind != core.PaneDiff {
		return tab.Title
	}
	w := u.WordsOf(wt.ID)
	if w.RefMark == "#" || w.Site == "" {
		return tab.Title
	}
	if rest, ok := strings.CutPrefix(tab.Title, core.PRDiffTabPrefix(n)); ok {
		return w.Short + " " + w.Ref(n) + ": " + rest
	}
	if rest, ok := strings.CutPrefix(tab.Title, "#"+strconv.Itoa(n)); ok && p.Kind == core.PanePR {
		return w.Ref(n) + rest
	}
	return tab.Title
}
