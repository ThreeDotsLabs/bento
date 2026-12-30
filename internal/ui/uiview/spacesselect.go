package uiview

import (
	"fmt"

	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type Selected struct {
	Sp core.Space
	Wt core.Worktree
}

const SpacesSelOwner = "spaces"

func Some(k, n int, hint, many string) string {
	if k == n {
		return hint
	}
	return fmt.Sprintf("%d of %d %s", k, n, many)
}

type ConfirmRow struct {
	Head           bool
	Id             string
	Group          string
	Apart          bool
	Block          *ConfirmBlock
	Name           string
	What           string
	Stays          bool
	Warn           bool
	Kind           string
	Lost           bool
	KindAccent     bool
	Lines          []string
	LineIds        []string
	Prose          bool
	LinesMono      bool
	Files, Commits bool
	LineEnds       []string
	Cells          []asksheet.Cell
	Tick           bool
	On             bool
	Cmd            core.Command
	Option         bool
	WhyAbove       bool
	Needed         string
	Left           bool
	Greyed         string
	Segments       []string
	SegmentIDs     []string
	Segment        int
	Reading        bool
	Wait           func() core.StepWait
	Called         string
	Names          []string
	Count          string
	Link           string
	LinkDo         func()
	Under          []string
}

type ConfirmBlock struct {
	Title, Text, Raw string
	Action           string
	Do               func()
}
