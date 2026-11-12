package ui

import (
	"gioui.org/layout"
)

func (u *UI) searchPage(gtx layout.Context) layout.Dimensions {
	b := u.newRows(pageSearch)
	u.searchRows(b)
	return u.layoutRows(gtx, b)
}

func (u *UI) searchRows(b *pageRows) {
	s := &u.settings
	b.section("sentences", "Sentences")
	b.check("settings:local-commands", &s.localCommands, "Read a sentence typed into Search Everywhere as a command")
	b.note("\"new agent in watermill to fix the kafka test\", \"shell in acorn and settings\", \"blocked agents over 10 min\". The first row says how it was read; ↩ runs it, and a balloon undoes it. One word is still a name to find.")
	b.note("Read by a model inside bento: 1.9 MB, under a millisecond, English and Polish. Nothing is downloaded and nothing you type leaves this Mac. It never removes, closes, pushes or merges.")

	b.section("record", "The record")
	b.check("settings:command-log", &s.commandLog, "Keep the sentences in commands.jsonl")
	b.note("What was typed, how it was read, and what you undid or marked as \"Not what I meant\" (⌥↩ in the box, or the balloon's link). The marked ones are what the next training is made from. The file is ~/Library/Logs/bento/commands.jsonl and stays on this Mac.")
}
