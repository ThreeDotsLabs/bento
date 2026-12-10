package app

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

func (a *App) startAgainOf(raw string, wt core.Worktree, remEnv core.ID) ([]core.MoveRestart, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	var tabs []string
	if err := json.Unmarshal([]byte(raw), &tabs); err != nil {
		return nil, fmt.Errorf("start_again: a list of tab ids, from list_agents' shell tabs or this card's row (%v)", err)
	}
	progs := a.State.MoveShellPrograms(wt.ID, remEnv)
	var out []core.MoveRestart
	for _, ref := range tabs {
		tab, ok := shellTabOf(wt, core.ID(strings.TrimSpace(ref)))
		if !ok {
			return nil, fmt.Errorf("start_again: %s is no shell tab of %s", ref, wt.DisplayName())
		}
		i := -1
		for j, p := range progs {
			if p.Pane == tab.Panes[0].ID {
				i = j
			}
		}
		switch {
		case i < 0:
			return nil, fmt.Errorf("start_again: nothing runs in %s's shell tab %s (%s): there is nothing to start again", wt.DisplayName(), tab.Title, tab.ID)
		case progs[i].Agent:
			return nil, fmt.Errorf("start_again: %s typed in shell tab %s is an agent: it moves as one, not as a program", progs[i].Program, tab.Title)
		case progs[i].Line == "":
			return nil, fmt.Errorf("start_again: shell tab %s runs %s, and %s", tab.Title, progs[i].Program, progs[i].NoLine)
		}
		out = append(out, core.MoveRestart{Pane: progs[i].Pane, Line: progs[i].Line})
	}
	return out, nil
}

func shellTabOf(wt core.Worktree, ref core.ID) (core.Tab, bool) {
	for _, t := range wt.Tabs {
		if t.Kind() != core.PaneShell || len(t.Panes) == 0 {
			continue
		}
		if t.ID == ref || t.Panes[0].ID == ref {
			return t, true
		}
	}
	return core.Tab{}, false
}

func (a *App) stageStartAgain(p map[string]string, wt core.Worktree, remEnv core.ID, takesTabs bool) (string, error) {
	restart, err := a.startAgainOf(p["start_again"], wt, remEnv)
	if err != nil {
		return "", err
	}
	if len(restart) > 0 && !takesTabs {
		return "", fmt.Errorf("start_again: on another branch the agent leaves %s's tabs, what they run with them: with_shells true takes them", wt.DisplayName())
	}
	delete(p, "restart")
	if len(restart) > 0 {
		b, _ := json.Marshal(restart)
		p["restart"] = string(b)
	}
	if !takesTabs {
		return "", nil
	}
	from := a.State.PlaceName(wt.RemEnv)
	var out string
	for _, prog := range a.State.MoveShellPrograms(wt.ID, remEnv) {
		if prog.Agent {
			continue
		}
		tab, _ := shellTabOf(wt, prog.Pane)
		switch {
		case prog.Line == "":
			out += " · shell tab " + tab.Title + " (" + string(tab.ID) + ") runs " + prog.Program + ": " + prog.NoLine + ", so it isn't started again"
		case startsAgain(restart, prog.Pane):
			out += " · shell tab " + tab.Title + " (" + string(tab.ID) + ") starts " + prog.Program + " again there: " + core.MoveRestartWords(prog.Line, from)
		default:
			out += " · shell tab " + tab.Title + " (" + string(tab.ID) + ") runs " + prog.Line + ": its tab there offers it, run by nobody until the user presses Run (start_again starts it)"
		}
	}
	return out, nil
}

func startsAgain(restart []core.MoveRestart, pane core.ID) bool {
	for _, r := range restart {
		if r.Pane == pane {
			return true
		}
	}
	return false
}

func restartOfRow(it core.ApprovalItem) []core.MoveRestart {
	var out []core.MoveRestart
	_ = json.Unmarshal([]byte(it.Param("restart")), &out)
	return out
}
