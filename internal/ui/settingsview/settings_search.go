package settingsview

import (
	"gioui.org/layout"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/osdirs"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *SettingsView) searchPage(gtx layout.Context) layout.Dimensions {
	b := u.NewRows(uiview.PageSearch)
	u.searchRows(b)
	return u.LayoutRows(gtx, b)
}

func (u *SettingsView) searchRows(b *PageRows) {
	s := &u.Settings
	b.Group("sentences", "Sentences", nil)
	b.Row(u.macRow("search.read_sentences", LookRow{ID: "settings:local-commands", Label: "Read a typed sentence as a command", Control: u.boolSwitch("settings:local-commands", &s.localCommands),
		Line: "In Search Everywhere: \"new agent in watermill to fix the kafka test\"."}),
		"Search Everywhere. \"shell in acorn and settings\", \"blocked agents over 10 min\". The first row says how it was read; "+keymap.Spell("↩")+" runs it, and a balloon undoes it. One word is still a name to find. Read by a model inside bento: 1.9 MB, under a millisecond, English and Polish. Nothing is downloaded and nothing you type leaves this Mac. It never removes, closes, pushes or merges.")

	b.Group("record", "The record", nil)
	b.Row(u.macRow("search.keep_log", LookRow{ID: "settings:command-log", Label: "Keep the sentences in commands.jsonl", Control: u.boolSwitch("settings:command-log", &s.commandLog),
		Line: "What you undid or marked is what the next training is made from."}),
		"What was typed, how it was read, and what you undid or marked as \"Not what I meant\" ("+keymap.Spell("⌥↩")+" in the box). The file is "+osdirs.LogShown("commands.jsonl")+" and stays on this Mac.")
}
