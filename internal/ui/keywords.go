package ui

import (
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) FollowKeyWords() { u.followsKeyWords.Store(true) }

func (u *UI) syncKeyWords() {
	if !u.followsKeyWords.Load() {
		return
	}
	symbols := u.state.Settings.KeysAsSymbols
	if u.dialog.kind == uiview.DialogSettings {
		symbols = u.StagedKeysAsSymbols()
	}
	keymap.UseKeyWords(!symbols)
}
