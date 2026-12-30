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
		Line: "In Search Everywhere: \"new worktree bench with opus: fix the login test\", \"commit: fix the login redirect\", \"pr 45\", \"restart idle agents\", \"mute for 2 hours\"."}),
		"Search Everywhere. \"new worktree bench in acorn with opus: fix the login test\", \"commit: fix the login redirect\", \"pr 45\", \"work on issue 12\", \"restart idle agents\", \"mute for 2 hours\". The first row says how it was read; "+keymap.Spell("↩")+" runs it, and its balloon has Undo for what can be undone. One word is still a name to find. Runs locally in English and Polish. The sentence is read on this Mac and isn't sent anywhere; a pull request or issue number is looked up on the space's code host. The model only reads your sentence; it never removes, closes, pushes, or merges.")

	b.Group("record", "The record", nil)
	b.Row(u.macRow("search.keep_log", LookRow{ID: "settings:command-log", Label: "Keep the sentences in commands.jsonl", Control: u.boolSwitch("settings:command-log", &s.commandLog),
		Line: "Undone and misread sentences are used to improve the local model."}),
		"What was typed, how it was read, and what you undid or marked as \"Not what I meant\" ("+keymap.Spell("⌥↩")+" in the box). The file is "+osdirs.LogShown("commands.jsonl")+" and stays on this Mac.")
}
