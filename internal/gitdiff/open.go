package gitdiff

import (
	"context"
	"fmt"

	"github.com/ThreeDotsLabs/bento/internal/git"
)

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

type Stopped struct {
	What     string
	Done, Of int
}

func (s Stopped) Stops() bool { return s.What != "" }

func StoppedOf(h git.Head) Stopped {
	s := Stopped{What: openOperation(h.Open)}
	if h.Open == git.Rebasing && h.Of > 0 {
		s.Done, s.Of = h.Done, h.Of
	}
	return s
}

func ReadStopped(ctx context.Context, r git.Facts) (Stopped, error) {
	h, err := r.Head(ctx)
	if err != nil {
		return Stopped{}, err
	}
	return StoppedOf(h), nil
}

func (s Stopped) Refusal(branch string) string {
	why := "A " + s.What + " is open in " + branch
	if s.Of > 0 {
		why += fmt.Sprintf(", stopped after %d of %d commits", s.Done, s.Of)
	}
	return why + ": finish or abort it first."
}
