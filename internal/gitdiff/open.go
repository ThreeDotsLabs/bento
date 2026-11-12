package gitdiff

import "fmt"

type Unfinished string

const (
	OpenMerge      Unfinished = "merge"
	OpenRebase     Unfinished = "rebase"
	OpenCherryPick Unfinished = "cherry-pick"
)

type OpenError struct{ What Unfinished }

func (e OpenError) Error() string {
	return fmt.Sprintf("a %s is open in the worktree", e.What)
}
