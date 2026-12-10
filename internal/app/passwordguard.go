package app

import (
	"fmt"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

func (a *App) atPassword(pane core.ID) bool {
	return a.State.PaneAtPrompt(pane)
}

func (a *App) notAtPassword(pane core.ID) error {
	if !a.atPassword(pane) {
		return nil
	}
	return fmt.Errorf("refused: “%s” is asking for a password; the user types it", a.tabTitleOfPane(pane))
}
