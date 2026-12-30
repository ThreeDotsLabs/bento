package ui

import (
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
)

var commitStepSections = []rowSection{{name: "files"}, {name: "diff"}, {name: "message"}}

func canRun(_ *UI, _ core.ApprovalCard, it core.ApprovalItem) bool { return it.Cannot == "" }

var newBranchStepSections = []rowSection{{name: "name"}}

var pushStepSections = []rowSection{{name: "target", shows: canRun}}

var pullStepSections = []rowSection{{name: "target"}}

var prStepSections = []rowSection{{name: "route", shows: canRun}, {name: "text", shows: canRun}, {name: "holds", shows: canRun}}

var replyStepSections = []rowSection{{name: "replies"}}

var mergeStepSections = []rowSection{
	{name: "standing"}, {name: "landing"}, {name: "commit"}, {name: "when"},
	{name: "stack", shows: func(u *UI, card core.ApprovalCard, it core.ApprovalItem) bool {
		n := card.ShipPR()
		if u.pulls == nil || n == 0 || it.Step == nil {
			return false
		}
		d, read := u.pulls.PRDetail(it.Step.Worktree, n)
		return read && d.PR.Number == n && shipview.StackBelow(d) > 0
	}},
}
