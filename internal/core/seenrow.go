package core

import (
	"strconv"
	"strings"
)

type SeenWorktree struct {
	Branch string
	PR     int
}

func (s *State) SeenWorktrees(sp Space, prOf func(ID) int) []SeenWorktree {
	out := make([]SeenWorktree, 0, len(sp.Worktrees))
	for _, wt := range sp.Worktrees {
		out = append(out, SeenWorktree{Branch: wt.Branch, PR: prOf(wt.ID)})
	}
	return out
}

func SeenWorktreeWords(ws []SeenWorktree) string {
	parts := make([]string, 0, len(ws))
	for _, w := range ws {
		p := w.Branch
		if w.PR > 0 {
			p += " (pull request #" + strconv.Itoa(w.PR) + ")"
		}
		parts = append(parts, p)
	}
	return strings.Join(parts, " · ")
}

var AgentRowWords = map[string]string{
	"Status":     "its status (the dot)",
	"Title":      "its title",
	"Space":      "its space",
	"Branch":     "its branch",
	"Subagents":  "subagents running",
	"Shells":     "shells it left running",
	"Queued":     "how many of your messages wait for it",
	"Held":       "whether they are held while it waits on you",
	"UsageShare": "its share of the week's usage",
	"Age":        "how long it has worked, waited or rested",
	"Working":    "whether it is working (the dial)",
	"Under":      "the line under it: what it waits for, or the last thing it said",
}

func AgentRowFieldWords() []string {
	order := []string{"Status", "Title", "Space", "Branch", "Subagents", "Shells", "Queued", "Held", "UsageShare", "Age", "Working", "Under"}
	out := make([]string, 0, len(order))
	for _, k := range order {
		out = append(out, AgentRowWords[k])
	}
	return out
}
