package ui

import (
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) Changes() uiview.ChangesSource { return u.changes }

func (u *UI) EditorSrc() uiview.EditorSource { return u.editorSrc }

func (u *UI) Icons() kit.IconSet { return u.icons }

func (u *UI) Pulls() uiview.PullSource { return u.pulls }

func (u *UI) Shells() uiview.ShellLookup { return u.shells }

func (u *UI) SpaceSettings() uiview.SpaceSettingsSource { return u.spaceSettings }
