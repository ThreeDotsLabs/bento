package uiview

import (
	"fmt"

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
	Head    bool
	Id      string
	Name    string
	What    string
	Stays   bool
	Warn    bool
	Kind    string
	Lost    bool
	Lines   []string
	LineIds []string
	Prose   bool
	Tick    bool
	On      bool
	Cmd     core.Command
}

const ConfirmRowsMax = 14
