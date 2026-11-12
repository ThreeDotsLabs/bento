package ui

import (
	"github.com/ThreeDotsLabs/bento/internal/core"
)

var commitStepSections = []rowSection{{name: "files"}, {name: "diff"}, {name: "message"}}

var pushStepSections = []rowSection{{name: "target"}}

var pullStepSections = []rowSection{{name: "target"}}

var prStepSections = []rowSection{{name: "route"}, {name: "text"}, {name: "holds"}}

var replyStepSections = []rowSection{{name: "replies"}}

var mergeStepSections = []rowSection{
	{name: "standing"}, {name: "landing"}, {name: "commit"}, {name: "when"},
	{name: "stack", shows: func(u *UI, card core.ApprovalCard, it core.ApprovalItem) bool {
		n := card.ShipPR()
		if u.pulls == nil || n == 0 || it.Step == nil {
			return false
		}
		d, read := u.pulls.PRDetail(it.Step.Worktree, n)
		return read && d.PR.Number == n && stackBelow(d) > 0
	}},
}

func stepSecID(ref, name string) string { return "ship:step:" + ref + ":sec:" + name }

var mergeLineSections = map[string]string{
	"checks": "standing", "review": "standing", "branch": "standing", "moved": "standing",
	"commits": "landing", "files": "landing", "closes": "landing",
	"commit": "commit", "when": "when", "stack": "stack",
}
