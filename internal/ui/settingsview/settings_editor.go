package settingsview

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/appsettings"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/lang"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const ServersNote = "A server this Mac already has is used as it is. One bento installs goes into a folder of its own, which nothing else on this Mac uses. A newer version comes with a newer bento and waits here as Update."

func (u *SettingsView) serverStatus(l lang.Language) (lang.Status, bool) {
	wt, ok := u.State().ActiveWorktree()
	if !ok || !u.LangSourceSet() {
		return lang.Status{}, false
	}
	return u.SettingsLangStatus(wt.ID, lang.SamplePath(l)), true
}

func (u *SettingsView) serverLine(f *uiview.EditorSettingsForm, l lang.Language, st lang.Status) string {
	on := f.Servers[l.ID].Value
	if !on {
		return l.ServerOffWhy
	}
	switch st.State {
	case "":
	case "off":
		return "turning on…"
	case "needs":
		return "needs " + st.Needs.What + ": " + st.Needs.Found
	case "missing":
		switch {
		case st.Failed != "":
			return st.Failed
		case st.Detail != "":
			return st.Detail
		}
		return "not installed"
	case "locating":
		return "looking…"
	case "installing":
		return "installing… " + st.Detail
	case "outdated":
		return st.Version + " on your PATH " + st.Detail
	default:
		if st.Newer != "" && st.Failed != "" {
			return st.Failed
		}
		return strings.Join(slices.DeleteFunc([]string{st.Version, st.Where, serverUpdate(st)}, func(s string) bool { return s == "" }), " · ")
	}
	return ""
}

func serverUpdate(st lang.Status) string {
	if st.Newer == "" {
		return ""
	}
	return st.Newer + " available"
}

func serverUpdates(st lang.Status) bool {
	switch st.State {
	case "", "off", "none", "missing", "needs", "locating", "installing", "outdated":
		return false
	}
	return st.Newer != ""
}

func (u *SettingsView) serverControl(f *uiview.EditorSettingsForm, l lang.Language, st lang.Status) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		var button layout.Widget
		if f.Servers[l.ID].Value {
			switch {
			case st.State == "missing":
				id := "settings:editor-server-install-" + l.ID
				c := u.StripButton("settings", id)
				if c.Clicked(gtx) {
					u.InstallLangServer(l.ID)
				}
				button = u.smallButton(&c.Clickable, id, "Install")
			case serverUpdates(st):
				id := "settings:editor-server-install-" + l.ID
				c := u.StripButton("settings", id)
				if c.Clicked(gtx) {
					u.InstallLangServer(l.ID)
				}
				button = u.smallButton(&c.Clickable, id, "Update")
			case st.State == "installing":
				id := "settings:editor-server-install-" + l.ID
				c := u.StripButton("settings", id)
				label := "Install"
				if st.Newer != "" {
					label = "Update"
				}
				button = func(gtx layout.Context) layout.Dimensions { return u.SmallBusyButton(gtx, &c.Clickable, id, label) }
			case st.State == "needs", st.State == "locating" && st.Again:
				id := "settings:editor-server-check-" + l.ID
				c := u.StripButton("settings", id)
				if st.State == "locating" {
					button = func(gtx layout.Context) layout.Dimensions {
						return u.SmallBusyButton(gtx, &c.Clickable, id, "Check Again")
					}
					break
				}
				if c.Clicked(gtx) {
					u.CheckLangServer(l.ID)
				}
				button = u.smallButton(&c.Clickable, id, "Check Again")
			}
		}
		return controls(u.boolSwitch("settings:editor-server-"+l.ID, f.Servers[l.ID]), button)(gtx)
	}
}

func (u *SettingsView) editorPage(gtx layout.Context) layout.Dimensions {
	f := &u.Settings.Editor
	if f.MdAuto.Value != f.MdAutoWas {
		f.MdAutoWas = f.MdAuto.Value
		if !f.MdAuto.Value && f.MdSize.Text() == "" && f.MdShown > 0 {
			f.MdSize.SetText(strconv.Itoa(f.MdShown))
		}
	}
	if f.MdAuto.Value {
		f.MdShown = int(u.MdBodySize())
	}
	b := u.NewRows(uiview.PageEditor)
	u.editorRows(b)
	return u.LayoutRows(gtx, b)
}

func (u *SettingsView) editorRows(b *PageRows) {
	f := &u.Settings.Editor
	sw := func(key, id string, v *widget.Bool, label, help string) {
		b.Row(u.macRow(key, LookRow{ID: id, Label: label, Control: u.boolSwitch(id, v)}), help)
	}
	size := func(id string, ed *widget.Editor, def string, step, lo, hi float64, unitWords string) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			return u.Stepper(gtx, id, ed, def, step, lo, hi, unitWords)
		}
	}

	b.Group("open", "Files", nil)
	openOn := 0
	if f.OpenNewTab.Value {
		openOn = 1
	}
	open := func(gtx layout.Context) layout.Dimensions {
		return u.labelTrack(gtx, "settings:editor-open", []string{"settings:editor-open-preview", "settings:editor-open-tab"}, []string{"Preview tab", "New tab"}, openOn, func(i int) { f.OpenNewTab.Value = i == 1 })
	}
	openLine := "The next file you open replaces it; typing in it or a double click pins it."
	if f.OpenNewTab.Value {
		openLine = "Every file gets a tab of its own."
	}
	b.Row(u.macRow("editor.open_in", LookRow{ID: "settings:editor-open", Label: "Open files in", Control: open, Line: openLine}),
		"Preview tabs reuse one tab until edited or double-clicked.")
	var autosave []popItem
	for _, m := range core.AutosaveModes {
		autosave = append(autosave, popItem{id: kitOr(m, "default"), words: core.AutosaveLabel(m)})
	}
	b.Row(u.macRow("editor.autosave", LookRow{ID: "settings:editor-autosave", Label: "Autosave", Control: u.autosavePopUp(f, autosave),
		Line: u.Hint(keymap.EditorSave) + " always saves; undo history survives saves."}),
		fmt.Sprintf("The idle wait is %d seconds.", int(uiview.AutosaveIdle.Seconds())))
	u.formatSaveRows(b, f)
	sw("editor.hide_unsaved_dot", "settings:editor-mark-off", &f.MarkOff, "Hide the unsaved dot on tabs", "")

	b.Group("font", "Text", nil)
	sizeLine := "Empty follows the diff's size, else 13."
	if in, out := u.Hint(keymap.EditorZoomIn), u.Hint(keymap.EditorZoomOut); in != "" && out != "" {
		sizeLine = in + " and " + out + " change it while an editor has the keyboard."
	}
	b.Row(u.macRow("editor.font_size", LookRow{ID: "settings:editor-font-size", Label: "Font size", Named: "Font size (points)",
		Control: size("settings:editor-font-size", &f.Size, "13", 1, core.MinTerminalFontSize, core.MaxTerminalFontSize, "points"), Line: sizeLine, Problem: u.Settings.bad["settings:editor-font-size"]}),
		fmt.Sprintf("%d to %d points. Empty follows the diff's size, else 13; %s goes back.", core.MinTerminalFontSize, core.MaxTerminalFontSize, u.Hint(keymap.EditorZoomReset)))
	var weights, weightIDs []string
	for _, w := range theme.MonoWeights {
		weights = append(weights, w.Name)
		weightIDs = append(weightIDs, strings.ToLower(w.Name))
	}
	weight := func(gtx layout.Context) layout.Dimensions {
		on := slices.Index(weights, f.Weight.Value)
		return u.LookTrack(gtx, "settings:editor-weight", weightIDs, weights, on, kit.ArrowChooses, func(i int) { f.Weight.Value = weights[i] })
	}
	b.Row(u.macRow("editor.weight", LookRow{ID: "settings:editor-weight", Label: "Weight", Control: weight}),
		"Medium is closest to how native Mac editors draw JetBrains Mono. The terminal has its own weight.")
	b.Row(u.macRow("editor.soft_wrap", LookRow{ID: "settings:editor-wrap", Label: "Soft wrap",
		Control: func(gtx layout.Context) layout.Dimensions {
			modes := []string{core.WrapOff, core.WrapMatching, core.WrapAll}
			return u.labelTrack(gtx, "settings:editor-wrap", []string{"settings:editor-wrap:off", "settings:editor-wrap:matching", "settings:editor-wrap:all"},
				[]string{"Off", "Files matching", "All files"}, slices.Index(modes, f.WrapMode.Value), func(i int) { f.WrapMode.Value = modes[i] })
		},
		Line: wrapNote(u.Hint(keymap.EditorSoftWrap))}), "Which files wrap long lines.")
	patterns := LookRow{ID: "settings:editor-wrap-patterns", Label: "Files matching", Indent: true,
		Control: u.sizedEditor("settings:editor-wrap-patterns", &f.WrapPatterns, core.DefaultWrapPatterns, 320, true)}
	if f.WrapMode.Value != core.WrapMatching {
		patterns.Grey = "Used when Soft wrap is Files matching."
	}
	b.Row(u.macRow("editor.wrap_patterns", patterns), "The names Files matching wraps, separated by semicolons.")
	sw("editor.wrap_indent", "settings:editor-wrap-indent", &f.WrapIndent, "Indent wrapped rows under the text", "")
	b.Row(u.macRow("editor.word_count", LookRow{ID: "settings:editor-words", Label: "Show the word count", Named: "Show the word count of Markdown and text files", Control: u.boolSwitch("settings:editor-words", &f.Words),
		Line: "Shown in the status bar for Markdown and text files."}), "The file's words, and the selection's while text is selected.")

	b.Group("markdown", "Markdown", nil)
	view := func(gtx layout.Context) layout.Dimensions {
		views := []string{core.MDRendered, core.MDSplit, core.MDSource}
		on := slices.Index(views, f.MdView.Value)
		return u.labelTrack(gtx, "settings:editor-md", []string{"settings:editor-md:rendered", "settings:editor-md:split", "settings:editor-md:source"}, []string{"Rendered", "Split", "Source"}, on, func(i int) { f.MdView.Value = views[i] })
	}
	b.Row(u.macRow("markdown.opens_in", LookRow{ID: "settings:editor-md-opens", Label: "Opens in", Control: view, Line: mdViewNote(u.Hint(keymap.EditorToggleRendered))}),
		"Rendered, Split: source and rendered, or Source.")
	var faces []string
	for _, face := range core.MDFaces {
		faces = append(faces, uiview.MdFaceNames[face])
	}
	b.Row(u.macRow("markdown.face", LookRow{ID: "settings:editor-md-face", Label: "Rendered text", Control: u.enumTrack("settings:editor-md-face", &f.MdFace, core.MDFaces, faces)}),
		"Quiet (interface font), Book (Literata serif for reading), or Writer (IBM Plex Sans and Mono).")
	b.InGroup(func(gtx layout.Context) layout.Dimensions {
		return u.LookRowView(gtx, LookRow{ID: "settings:editor-md-size-auto", Label: "Follow the display", Control: u.boolSwitch("settings:editor-md-size-auto", &f.MdAuto),
			Line: fmt.Sprintf("%d px on a built-in display, %d px on a large external display (currently %d px).", uiview.MdBodyDefault, uiview.MdBodyLarge, int(u.MdBodySize()))})
	})
	b.Entry("settings:editor-md-size-auto", "Follow the display")
	mdSize := LookRow{ID: "settings:editor-md-size", Label: "Size", Named: "Size of Rendered text (pixels)",
		Control: size("settings:editor-md-size", &f.MdSize, strconv.Itoa(uiview.MdBodyDefault), 1, core.MDSizeMin, core.MDSizeMax, "pixels"), Problem: u.Settings.bad["settings:editor-md-size"]}
	if f.MdAuto.Value {
		mdSize = LookRow{ID: "settings:editor-md-size", Label: "Larger or smaller by", Named: "Size of Rendered text (pixels)",
			Control: size("settings:editor-md-size-step", &f.MdStep, "0", 1, -8, 8, "pixels"), Problem: u.Settings.bad["settings:editor-md-size-step"]}
	}
	b.Row(u.macRow("markdown.size", mdSize),
		fmt.Sprintf("One more in Book and Writer. %s and %s step from that while Rendered has the keyboard, %s goes back. Off, it is one size (%d to %d) on every display.", u.Hint(keymap.EditorZoomIn), u.Hint(keymap.EditorZoomOut), u.Hint(keymap.EditorZoomReset), core.MDSizeMin, core.MDSizeMax))
	b.Row(u.macRow("markdown.width", LookRow{ID: "settings:editor-md-width", Label: "Line width", Control: u.enumTrack("settings:editor-md-width", &f.MdWidth, core.MDWidths, uiview.MdWidthNames)}),
		"Narrow, Medium, Wide or Full: about 72, 80 and 93 characters a line; Full is the pane's width. A table or a code block wider than the line grows out of it.")
	sw("markdown.outline", "settings:editor-md-outline", &f.MdOutline, "Show the outline", "The headings beside the document when the pane has the room. The bar over a Markdown file has the same controls; a pick in either applies at once.")
	sw("markdown.images", "settings:editor-md-images", &f.MdImages, "Show images from the worktree", "")
	sw("markdown.remote_images", "settings:editor-md-remote-images", &f.MdRemote, "Fetch and show images from the web", "Only https. Opening a document or a diff asks the servers its images are on; off, they stay links.")
	sw("markdown.source_styles", "settings:editor-md-styles", &f.MdStyles, "Style bold, italic and strikethrough in source", "Markers stay in the text, dimmed, and so does a ticked task. Also in diffs of Markdown files.")

	b.Group("md-keys", "Markdown smart keys", nil)
	sw("markdown.smart_lists", "settings:editor-md-lists", &f.MdLists, "Smart lists", mdListsNote(u.Hint(keymap.MarkdownTask)))
	sw("markdown.renumber", "settings:editor-md-renumber", &f.MdRenum, "Renumber the items after a new one", "Only in a list that counts on; one numbered 1. all the way down stays so.")
	sw("markdown.close_pairs", "settings:editor-md-pairs", &f.MdPairs, "Close [ ( and \" with their other half", keymap.Spell("Typing one adds the other, or wraps the selection. The closing one steps over the one already there, ⌫ between an empty pair takes both."))
	sw("markdown.wrap_selection", "settings:editor-md-wrap", &f.MdWrap, "Typing * _ ` ~ over a selection wraps it", "")
	sw("markdown.paste_link", "settings:editor-md-paste-link", &f.MdPaste, "A pasted address over a selection links it", "")

	b.Group("blame", "Git blame", nil)
	sw("editor.inline_blame", "settings:editor-inline-blame", &f.InlineBlame, "Show who last changed the caret's line", "Author and age in grey, after the line. The whole file's blame is one right-click away: Annotate with Git Blame.")

	b.Group("results", "Results", nil)
	sw("editor.usages_popup", "settings:editor-usages-popup", &f.UsagesPop, "Usages in a popup at the caret", "Opens usages inline instead of in the Find window.")
	sw("editor.hover_docs", "settings:editor-hover-docs", &f.HoverDocs, "Show a name's documentation when the pointer rests on it", keymap.Spell("Off, it still comes on F1 at the caret."))
	sw("editor.find_panel", "settings:editor-find-panel", &f.FindPanel, "Find in Files opens in the Find window", u.Hint(keymap.FindInFiles)+" puts the keyboard in the Find window's query instead of opening the dialog.")

	b.Group("servers", "Language servers", nil)
	for _, l := range lang.ServerGroups() {
		id := "settings:editor-server-" + l.ID
		st, _ := u.serverStatus(l)
		row := LookRow{ID: id, Label: lang.GroupName(l), Named: appsettings.ServerRowLabel(l),
			Sub:     strings.TrimSpace(lang.TitleOf(l.Server) + " " + kitOr(st.Pinned, lang.PinnedOf(l.Server))),
			Control: u.serverControl(f, l, st), Line: u.serverLine(f, l, st)}
		if st.State == "needs" && f.Servers[l.ID].Value {
			row.LineW = u.Area("setting-line:"+id, u.NoteColour(row.Line, theme.Caution))
		}
		if st.State == "installing" && f.Servers[l.ID].Value {
			line, wait := row.Line, core.StepWait{What: "bento is installing " + row.Sub, Since: st.Since, Typical: st.Typical, Forecast: st.Forecast}
			row.LineW = func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(u.Area("setting-line:"+id, u.NoteColour(line, theme.TextDim))),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.WaitLine(gtx, id+":wait", wait) }),
				)
			}
		}
		b.Row(u.macRow("editor.language_servers."+l.ID, row),
			keymap.Spell("⌘B, implementations and usages come from these. Each installs into bento's data folder only after you say so on the strip above a file, or here; an update to a newer version waits here too. Off hides the strip and the chooser for that language. What agents get for a language in a sandbox is in a space's Settings › Image and tools › Languages."))
	}
	b.OnPage(8, u.Area("settings:editor-servers-note", u.NoteColour(ServersNote, theme.TextDim)))
	u.downloadRows(b)

	b.Group("vim", "Vim", nil)
	sw("editor.vim", "settings:editor-vim", &f.Vim, "Vim motions", vimHelp())
	sw("editor.vim_yanks_only", "settings:editor-vim-yanks", &f.YanksOnly, "Only yanks go to the clipboard", "Deletes stay in the unnamed register, not the macOS clipboard.")
	sw("editor.vim_hints_off", "settings:editor-vim-hints-off", &f.HintsOff, "Hide the key hints after g, z and operators", "")
}

func (u *SettingsView) downloadRows(b *PageRows) {
	if !u.LangSourceSet() {
		return
	}
	list := u.LangDownloads()
	if len(list) == 0 {
		return
	}
	b.Group("downloads", "Downloaded for projects", nil)
	for _, d := range list {
		id := "settings:editor-download-" + string(d.Runtime.Kind) + "-" + d.Runtime.Version
		c := u.StripButton("settings", id)
		b.Row(LookRow{ID: id, Label: d.Title, Sub: d.Full,
			Line: "Got for " + d.For + ", " + d.Size + ". Every project that needs it uses it; a project that needs it after Remove offers it again.",
			Control: func(gtx layout.Context) layout.Dimensions {
				if c.Clicked(gtx) {
					u.RemoveLangDownload(d.Runtime)
				}
				return u.smallButton(&c.Clickable, id, "Remove")(gtx)
			}}, "Java and .NET versions bento downloaded for the language servers, in bento's data folder; nothing else on this Mac uses them.")
	}
}

func (u *SettingsView) autosavePopUp(f *uiview.EditorSettingsForm, items []popItem) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		on := -1
		for i, it := range items {
			if it.id == kitOr(f.Autosave.Value, "default") {
				on = i
			}
		}
		return u.choicePopUp("settings:editor-autosave", items, on, func(i int) {
			f.Autosave.Value = core.AutosaveModes[i]
		})(gtx)
	}
}

func mdListsNote(chord string) string {
	s := keymap.Spell("↩ continues lists and quotes; Tab and ⇧Tab indent or outdent; ⌫ after a marker clears it. Type [ at the start of an item to add a task box; type x or space inside to toggle it")
	if chord != "" {
		return s + "; " + chord + " ticks it."
	}
	return s + "."
}

func wrapNote(chord string) string {
	where := "the editor's right-click menu"
	if chord != "" {
		where = chord + " or " + where
	}
	return "Toggle per tab with Soft-Wrap Lines (" + where + ")."
}

func mdViewNote(chord string) string {
	how := "the switch at the right end of the editor bar"
	if chord != "" {
		how = chord + " or " + how
	}
	return "Remembered per tab via " + how + "."
}

func vimHelp() string {
	keys := keymap.Spell("⌘ shortcuts keep working.")
	if keymap.Current() == keymap.PC {
		keys = "Ctrl+R, Ctrl+D and the other plain Ctrl keys are vim's; bento's shortcuts with Shift or Alt keep working."
	}
	return "Normal, insert, and visual modes with operators, text objects, and dot repeat. " + keys + " Also toggleable from the editor status bar."
}
