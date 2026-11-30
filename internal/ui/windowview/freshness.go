package windowview

import "gioui.org/widget"

type FreshLinks struct {
	Rebase, Merge, Pull, Ask, MergeAgent, RebaseAgent, Remove, Fetch widget.Clickable
}

func RebasePrompt(ref string) string {
	return "Rebase this branch onto " + ref + " (run `git fetch` first if needed), resolve any conflicts, run the tests, and tell me what changed."
}

const (
	LabelRebase   = "Rebase"
	LabelMerge    = "Merge"
	LabelPullBase = "Pull (fast-forward only)"
)

func LabelUpdateFrom(ref string) string { return "Update from " + ref }

func LabelAskRebase(agent string) string { return "Ask " + agent + " to Rebase…" }
