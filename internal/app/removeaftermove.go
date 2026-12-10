package app

import (
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

func (a *App) RemoveAfterMove(now time.Time, id core.ID, by string, quiet bool, copies core.ID) error {
	return a.Dispatch(now, core.RemoveWorktree{ID: id, Undoable: true, Confirmed: true, KeepDefaults: true, Quiet: quiet, By: by, Copies: copies})
}
