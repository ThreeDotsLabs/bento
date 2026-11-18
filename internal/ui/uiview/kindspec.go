package uiview

import (
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/github"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type RowView struct {
	Card  core.ApprovalCard
	It    core.ApprovalItem
	R     *ApprovalRow
	Id    string
	Wide  bool
	Words *ContinueRowWords
	KindW int
}

func (x *RowView) SecID(name, line string) string {
	label := func() string {
		if line == "" {
			return x.Id + ":sec:" + name
		}
		return x.Id + ":sec:" + name + ":" + line
	}
	if x.R == nil {
		return label()
	}
	if x.R.secFor != x.Id {
		x.R.secFor, x.R.secIDs = x.Id, map[[2]string]string{}
	}
	k := [2]string{name, line}
	id, ok := x.R.secIDs[k]
	if !ok {
		id = label()
		x.R.secIDs[k] = id
	}
	return id
}

func FactLine(id, name, text string) MergeLine {
	return MergeLine{Id: id, Name: name, Text: text, State: github.StepInfo, Max: 3}
}

func WarnLine(id, name, text string) MergeLine {
	return MergeLine{Id: id, Name: name, Text: text, State: github.StepTodo, Ink: theme.Batch, Max: 3}
}

func OkLine(id, name, text string) MergeLine {
	return MergeLine{Id: id, Name: name, Text: text, State: github.StepOK, Max: 3}
}
