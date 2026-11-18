package uiview

import (
	"fmt"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type PrAfter struct {
	Merged         *core.MergedPR
	Base           string
	Need           core.PRNeed
	Answered, Sent bool
	Handled        core.PRHandled
	Kept           bool
	Gone           string
}

func (p PrAfter) Needs() bool { return p.Merged == nil && p.Need.Number > 0 && !p.Kept }

func (p PrAfter) Words() string {
	if p.Merged != nil && p.Base != "" {
		return fmt.Sprintf("#%d merged into %s", p.Merged.Number, p.Base)
	}
	if p.Merged != nil {
		return fmt.Sprintf("#%d merged", p.Merged.Number)
	}
	if p.Gone != "" {
		return fmt.Sprintf("#%d %s", p.Need.Number, p.Gone)
	}
	return p.Need.Words()
}
