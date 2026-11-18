package windowview

import (
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func LinkEntry(link string) (uiview.SwitcherEntry, bool) {
	ref, ok := core.IssueRefOf(link)
	if !ok {
		return uiview.SwitcherEntry{}, false
	}
	return uiview.SwitcherEntry{Id: "link:" + strings.TrimSpace(link), Label: "Start Work on " + ref}, true
}
