package ui

import (
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/lang"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type editorSettingsForm struct {
	openNewTab   widget.Bool
	autosave     widget.Enum
	markOff      widget.Bool
	askDelete    widget.Bool
	size         widget.Editor
	weight       widget.Enum
	wrapMode     widget.Enum
	wrapPatterns widget.Editor
	wrapIndent   widget.Bool
	words        widget.Bool
	mdView       widget.Enum
	mdFace       widget.Enum
	mdAuto       widget.Bool
	mdStep       widget.Editor
	mdSize       widget.Editor
	mdWidth      widget.Enum
	mdOutline    widget.Bool
	mdLoaded     bool
	mdAutoWas    bool
	mdShown      int
	mdStyles     widget.Bool
	mdLists      widget.Bool
	mdRenum      widget.Bool
	mdPairs      widget.Bool
	mdWrap       widget.Bool
	mdPaste      widget.Bool
	mdImages     widget.Bool
	mdRemote     widget.Bool
	vim          widget.Bool
	yanksOnly    widget.Bool
	hintsOff     widget.Bool
	usagesPop    widget.Bool
	findPanel    widget.Bool
	inlineBlame  widget.Bool
	servers      map[string]*widget.Bool
}

func (f *editorSettingsForm) load(s core.EditorSettings) {
	f.openNewTab.Value = s.OpenInNewTab
	f.autosave.Value = s.Autosave
	f.markOff.Value = s.NoModifiedMark
	f.askDelete.Value = !s.DeleteNoConfirm
	f.size.SingleLine, f.size.Filter = true, "0123456789."
	f.size.SetText("")
	if s.FontSize > 0 {
		f.size.SetText(strconv.FormatFloat(s.FontSize, 'f', -1, 64))
	}
	f.weight.Value = s.FontWeight
	if f.weight.Value == "" {
		f.weight.Value = theme.DefaultEditorWeight
	}
	f.wrapMode.Value = s.WrapMode()
	f.wrapPatterns.SingleLine = true
	f.wrapPatterns.SetText(strings.Join(s.WrapPatternList(), "; "))
	f.wrapIndent.Value = !s.WrapNoIndent
	f.words.Value = !s.NoWordCount
	f.mdView.Value = s.MarkdownOpensIn()
	f.mdFace.Value = mdLook(s)
	f.mdAuto.Value = s.MDSizeAuto()
	f.mdStep.SingleLine, f.mdStep.Filter = true, "0123456789+-−"
	f.mdStep.SetText("")
	if s.MarkdownSizeStep != 0 {
		f.mdStep.SetText(fmt.Sprintf("%+d", s.MarkdownSizeStep))
	}
	f.mdSize.SingleLine, f.mdSize.Filter = true, "0123456789"
	f.mdSize.SetText("")
	if !s.MDSizeAuto() {
		f.mdSize.SetText(strconv.Itoa(int(s.MarkdownSizeFixed)))
	}
	f.mdWidth.Value = s.MDWidth()
	f.mdOutline.Value = s.MDOutline()
	f.mdLoaded, f.mdAutoWas, f.mdShown = true, f.mdAuto.Value, 0
	f.mdImages.Value = !s.MarkdownNoImages
	f.mdRemote.Value = !s.MarkdownNoRemoteImages
	f.mdStyles.Value = !s.MarkdownPlainSource
	f.inlineBlame.Value = s.InlineBlame
	f.mdLists.Value = !s.MarkdownNoSmartLists
	f.mdPairs.Value = !s.MarkdownNoBracketPair
	f.mdRenum.Value = !s.MarkdownNoRenumber
	f.mdWrap.Value = !s.MarkdownNoWrapSelection
	f.mdPaste.Value = !s.MarkdownNoPasteLink
	f.vim.Value = s.Vim
	f.yanksOnly.Value = s.VimYanksOnly
	f.hintsOff.Value = s.VimHintsOff
	f.usagesPop.Value = s.UsagesPopup
	f.findPanel.Value = s.FindPanel
	if f.servers == nil {
		f.servers = map[string]*widget.Bool{}
	}
	for _, l := range lang.ServerGroups() {
		b, ok := f.servers[l.ID]
		if !ok {
			b = &widget.Bool{}
			f.servers[l.ID] = b
		}
		b.Value = s.Servers[l.ID] != "off"
	}
}

func (f *editorSettingsForm) staged(cur core.EditorSettings) core.EditorSettings {
	s := cur
	s.OpenInNewTab = f.openNewTab.Value
	s.Autosave = f.autosave.Value
	s.NoModifiedMark = f.markOff.Value
	s.DeleteNoConfirm = !f.askDelete.Value
	text := strings.TrimSpace(f.size.Text())
	switch size, err := strconv.ParseFloat(text, 64); {
	case text == "":
		s.FontSize = 0
	case err == nil:
		s.FontSize = min(max(size, float64(core.MinTerminalFontSize)), float64(core.MaxTerminalFontSize))
	}
	s.FontWeight = f.weight.Value
	if s.FontWeight == theme.DefaultEditorWeight {
		s.FontWeight = ""
	}
	if f.wrapMode.Value != cur.WrapMode() {
		s.Wrap, s.SoftWrap = f.wrapMode.Value, false
	}
	s.WrapPatterns = strings.TrimSpace(f.wrapPatterns.Text())
	if slices.Equal((core.EditorSettings{WrapPatterns: s.WrapPatterns}).WrapPatternList(), (core.EditorSettings{}).WrapPatternList()) {
		s.WrapPatterns = ""
	}
	s.WrapNoIndent = !f.wrapIndent.Value
	s.NoWordCount = !f.words.Value
	s.MarkdownView = f.mdView.Value
	if s.MarkdownView == core.MDRendered {
		s.MarkdownView = ""
	}
	f.stageReading(&s)
	s.MarkdownNoImages = !f.mdImages.Value
	s.MarkdownNoRemoteImages = !f.mdRemote.Value
	s.MarkdownPlainSource = !f.mdStyles.Value
	s.InlineBlame = f.inlineBlame.Value
	s.MarkdownNoSmartLists = !f.mdLists.Value
	s.MarkdownNoBracketPair = !f.mdPairs.Value
	s.MarkdownNoRenumber = !f.mdRenum.Value
	s.MarkdownNoWrapSelection = !f.mdWrap.Value
	s.MarkdownNoPasteLink = !f.mdPaste.Value
	s.Vim = f.vim.Value
	s.VimYanksOnly = f.yanksOnly.Value
	s.VimHintsOff = f.hintsOff.Value
	s.UsagesPopup = f.usagesPop.Value
	s.FindPanel = f.findPanel.Value
	s.Servers = nil
	for id, b := range f.servers {
		if !b.Value {
			if s.Servers == nil {
				s.Servers = map[string]string{}
			}
			s.Servers[id] = "off"
		}
	}
	return s
}

func (f *editorSettingsForm) stageReading(s *core.EditorSettings) {
	s.MarkdownFace = f.mdFace.Value
	if s.MarkdownFace == core.MDFaceQuiet {
		s.MarkdownFace = ""
	}
	s.MarkdownWidth, s.MarkdownFullWidth = f.mdWidth.Value, false
	if s.MarkdownWidth == core.MDWidthMedium {
		s.MarkdownWidth = ""
	}
	s.MarkdownNoOutline = !f.mdOutline.Value
	if f.mdAuto.Value {
		s.MarkdownSizeFixed = 0
		text := strings.ReplaceAll(strings.TrimSpace(f.mdStep.Text()), "−", "-")
		switch step, err := strconv.Atoi(text); {
		case text == "":
			s.MarkdownSizeStep = 0
		case err == nil:
			s.MarkdownSizeStep = min(max(step, -core.MDSizeStepMax), core.MDSizeStepMax)
		}
		return
	}
	s.MarkdownSizeStep = 0
	if size, err := strconv.Atoi(strings.TrimSpace(f.mdSize.Text())); err == nil {
		s.MarkdownSizeFixed = float64(min(max(size, core.MDSizeMin), core.MDSizeMax))
	} else if s.MarkdownSizeFixed == 0 {
		s.MarkdownSizeFixed = mdBodyDefault
	}
}

func sameEditorSettings(a, b core.EditorSettings) bool {
	if len(a.Servers) == 0 {
		a.Servers = nil
	}
	if len(b.Servers) == 0 {
		b.Servers = nil
	}
	return reflect.DeepEqual(a, b)
}

func (u *UI) serverInstallable(f *editorSettingsForm, l lang.Language) bool {
	wt, ok := u.state.ActiveWorktree()
	if !ok || u.langSrc == nil || !f.servers[l.ID].Value {
		return false
	}
	return u.langSrc.LangStatus(wt.ID, "settings"+l.Extensions[0]).State == "missing"
}

func (u *UI) serverRow(f *editorSettingsForm, l lang.Language) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		b := f.servers[l.ID]
		pinned := ""
		if p, ok := l.Server.(interface{ Pinned() string }); ok {
			pinned = " " + p.Pinned()
		}
		var st lang.Status
		if wt, ok := u.state.ActiveWorktree(); ok && u.langSrc != nil {
			st = u.langSrc.LangStatus(wt.ID, "settings"+l.Extensions[0])
		}
		where := ""
		switch st.State {
		case "":
		case "off":
			if b.Value {
				where = "turning on…"
			}
		case "missing":
			if st.Detail == "declined" || st.Detail == "" {
				where = "not installed"
			} else {
				where = st.Detail
			}
		case "locating":
			where = "looking…"
		case "installing":
			where = "installing… " + st.Detail
		case "outdated":
			where = st.Version + " on your PATH, " + st.Detail
		default:
			where = st.Version
			if strings.Contains(st.Detail, "data folder") {
				where += " in bento's folder"
			}
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.checkbox("settings:editor-server-"+l.ID, b, l.Name+" navigation through "+l.Server.Name()+pinned)),
			layout.Flexed(1, layout.Spacer{}.Layout),
			layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, where).Layout),
			hspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !u.serverInstallable(f, l) {
					return layout.Dimensions{}
				}
				id := "settings:editor-server-install-" + l.ID
				c := u.stripButton("settings", id)
				if c.Clicked(gtx) {
					u.langSrc.InstallServer(l.ID)
				}
				return u.nowButton(gtx, c, id, "Install")
			}),
		)
	}
}

func (u *UI) editorPage(gtx layout.Context) layout.Dimensions {
	f := &u.settings.editor
	if f.mdAuto.Value != f.mdAutoWas {
		f.mdAutoWas = f.mdAuto.Value
		if !f.mdAuto.Value && f.mdSize.Text() == "" && f.mdShown > 0 {
			f.mdSize.SetText(strconv.Itoa(f.mdShown))
		}
	}
	if f.mdAuto.Value {
		f.mdShown = int(u.mdBodySize())
	}
	b := u.newRows(pageEditor)
	u.editorRows(b)
	return u.layoutRows(gtx, b)
}

func (u *UI) editorRows(b *pageRows) {
	f := &u.settings.editor
	b.section("open", "Open files in")
	b.widget(6, u.radioBool("settings:editor-open-preview", &f.openNewTab, false, "Preview tab"))
	b.entry("settings:editor-open-preview", "Preview tab")
	b.widget(4, u.radioBool("settings:editor-open-tab", &f.openNewTab, true, "New tab"))
	b.entry("settings:editor-open-tab", "New tab")
	b.note("A preview tab is replaced by the next file you open; typing in it or double-clicking the file pins it. New tab gives every file its own.")

	b.section("autosave", "Autosave")
	for _, m := range core.AutosaveModes {
		id := "settings:editor-autosave:" + m
		if m == "" {
			id = "settings:editor-autosave:default"
		}
		b.radio(id, &f.autosave, m, core.AutosaveLabel(m))
	}
	b.aside(fmt.Sprintf("%s always saves; undo survives a save. The idle wait is %d seconds.", u.hint(keymap.EditorSave), int(AutosaveIdle.Seconds())))
	b.widget(12, u.checkbox("settings:editor-mark-off", &f.markOff, "Hide the unsaved dot on tabs"))
	b.entry("settings:editor-mark-off", "Hide the unsaved dot on tabs")

	b.section("files", "Deleting files")
	b.check("settings:editor-ask-delete", &f.askDelete, "Ask before deleting files")
	b.note("Deleted files go to the Trash, and the balloon's Undo brings them back either way.")

	b.section("font", "Font")
	b.field("settings:editor-font-size", "Font size (points)", &f.size, "same as the diff")
	b.note(fmt.Sprintf("%d to %d. Leave empty to follow the diff's size, else 13. %s and %s change it while an editor has the keyboard, %s goes back.", core.MinTerminalFontSize, core.MaxTerminalFontSize, u.hint(keymap.EditorZoomIn), u.hint(keymap.EditorZoomOut), u.hint(keymap.EditorZoomReset)))
	b.sub("Weight")
	for _, w := range theme.MonoWeights {
		b.radio("settings:editor-weight:"+strings.ToLower(w.Name), &f.weight, w.Name, w.Name)
	}
	b.aside("Medium is closest to how native Mac editors draw JetBrains Mono. The terminal has its own weight.")

	b.section("wrap", "Soft wrap")
	b.radio("settings:editor-wrap:off", &f.wrapMode, core.WrapOff, "Off")
	b.radio("settings:editor-wrap:matching", &f.wrapMode, core.WrapMatching, "Files matching")
	b.widget(4, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 24}.Layout(gtx, u.field("settings:editor-wrap-patterns", "", &f.wrapPatterns, core.DefaultWrapPatterns, false))
	})
	b.radio("settings:editor-wrap:all", &f.wrapMode, core.WrapAll, "All files")
	b.widget(8, u.checkbox("settings:editor-wrap-indent", &f.wrapIndent, "Indent wrapped rows under the text"))
	b.entry("settings:editor-wrap-indent", "Indent wrapped rows under the text")
	b.aside(wrapNote(u.hint(keymap.EditorSoftWrap)))

	b.section("words", "Word count")
	b.check("settings:editor-words", &f.words, "Show the word count of Markdown and text files")
	b.note("In the status bar: the file's words, and the selection's while text is selected.")

	b.section("markdown", "Markdown")
	b.sub("Opens in")
	b.radio("settings:editor-md:rendered", &f.mdView, core.MDRendered, "Rendered")
	b.radio("settings:editor-md:split", &f.mdView, core.MDSplit, "Split: source and rendered")
	b.radio("settings:editor-md:source", &f.mdView, core.MDSource, "Source")
	b.aside(mdViewNote(u.hint(keymap.EditorToggleRendered)))
	b.sub("Rendered text")
	b.widget(6, u.mdFaceRadios(f))
	b.entry("settings:editor-md-face:"+core.MDFaceQuiet, "Quiet, Book or Writer")
	b.note("Quiet is the interface's font. Book is Literata, a serif made for reading on screens; tables stay in the interface's font. Writer is IBM Plex Sans with IBM Plex Mono for code, and headings barely larger than the text.")
	b.widget(8, u.checkbox("settings:editor-md-size-auto", &f.mdAuto, "Follow the display"))
	b.entry("settings:editor-md-size-auto", "Follow the display")
	b.widget(4, func(gtx layout.Context) layout.Dimensions {
		if f.mdAuto.Value {
			return u.checkedField("settings:editor-md-size-step", "Larger or smaller by (pixels)", &f.mdStep, "0")(gtx)
		}
		return u.checkedField("settings:editor-md-size", "Size (pixels)", &f.mdSize, strconv.Itoa(mdBodyDefault))(gtx)
	})
	b.entry("settings:editor-md-size", "Size of Rendered text (pixels)")
	b.note(fmt.Sprintf("Following the display, text is %d pixels on the Mac's own display and %d on a large one beside it, one more in Book and Writer. %s and %s step from that while Rendered has the keyboard, %s goes back. Off, it is one size (%d to %d) on every display. Now: %d.", mdBodyDefault, mdBodyLarge, u.hint(keymap.EditorZoomIn), u.hint(keymap.EditorZoomOut), u.hint(keymap.EditorZoomReset), core.MDSizeMin, core.MDSizeMax, int(u.mdBodySize())))
	b.sub("Line width")
	b.widget(6, u.mdWidthSegments(f))
	b.entry("settings:editor-md-width:"+core.MDWidthMedium, "Narrow, Medium, Wide or Full")
	b.note("About 72, 80 and 93 characters a line; Full is the pane's width. A table or a code block wider than the line grows out of it.")
	b.widget(8, u.checkbox("settings:editor-md-outline", &f.mdOutline, "Outline: the headings beside the document when the pane has the room"))
	b.entry("settings:editor-md-outline", "Outline: the headings beside the document when the pane has the room")
	b.note("The bar over a Markdown file has the same controls; a pick in either applies at once.")
	b.widget(8, u.checkbox("settings:editor-md-images", &f.mdImages, "Show images from the worktree"))
	b.entry("settings:editor-md-images", "Show images from the worktree")
	b.check("settings:editor-md-remote-images", &f.mdRemote, "Fetch and show images from the web")
	b.note("Only https. Opening a document or a diff asks the servers its images are on; off, they stay links.")
	b.widget(8, u.checkbox("settings:editor-md-styles", &f.mdStyles, "Style bold, italic and strikethrough in source"))
	b.entry("settings:editor-md-styles", "Style bold, italic and strikethrough in source")
	b.note("Markers stay in the text, dimmed, and so does a ticked task. Also in diffs of Markdown files.")

	b.section("md-keys", "Markdown smart keys")
	b.check("settings:editor-md-lists", &f.mdLists, "Smart lists")
	b.note(mdListsNote(u.hint(keymap.MarkdownTask)))
	b.widget(8, u.checkbox("settings:editor-md-renumber", &f.mdRenum, "Renumber the items after a new one"))
	b.entry("settings:editor-md-renumber", "Renumber the items after a new one")
	b.note("Only in a list that counts on; one numbered 1. all the way down stays so.")
	b.widget(8, u.checkbox("settings:editor-md-pairs", &f.mdPairs, "Close [ ( and \" with their other half"))
	b.entry("settings:editor-md-pairs", "Close [ ( and \" with their other half")
	b.note("Typing one adds the other, or wraps the selection. The closing one steps over the one already there, ⌫ between an empty pair takes both.")
	b.widget(8, u.checkbox("settings:editor-md-wrap", &f.mdWrap, "Typing * _ ` ~ over a selection wraps it"))
	b.entry("settings:editor-md-wrap", "Typing * _ ` ~ over a selection wraps it")
	b.widget(8, u.checkbox("settings:editor-md-paste-link", &f.mdPaste, "Pasting a web address over a selection makes it a link"))
	b.entry("settings:editor-md-paste-link", "Pasting a web address over a selection makes it a link")

	b.section("blame", "Git blame")
	b.check("settings:editor-inline-blame", &f.inlineBlame, "Show who last changed the caret's line, after the line")
	b.note("Author and age in grey. The whole file's blame is one right-click away: Annotate with Git Blame.")

	b.section("results", "Results")
	b.check("settings:editor-usages-popup", &f.usagesPop, "Usages open in a popup at the caret instead of the panel")
	b.check("settings:editor-find-panel", &f.findPanel, "Find in Files as a side panel instead of a dialog")

	b.section("servers", "Language servers")
	installs := false
	for _, l := range lang.ServerGroups() {
		b.widget(6, u.serverRow(f, l))
		pinned := ""
		if p, ok := l.Server.(interface{ Pinned() string }); ok {
			pinned = " " + p.Pinned()
		}
		b.entry("settings:editor-server-"+l.ID, l.Name+" navigation through "+l.Server.Name()+pinned)
		installs = installs || u.serverInstallable(f, l)
	}
	if installs {
		b.widget(6, u.nowNote)
	}
	b.aside("⌘B, implementations and usages come from these. Each installs into bento's data folder only after you say so on the strip above a file, or here. Off hides the strip and the chooser for that language.")

	b.section("vim", "Vim")
	b.check("settings:editor-vim", &f.vim, "Vim motions")
	b.note("Normal, insert and visual modes, operators, text objects, dot repeat. ⌘ shortcuts keep working. The chip in the editor's status bar turns it on and off too.")
	b.widget(8, u.checkbox("settings:editor-vim-yanks", &f.yanksOnly, "Only yanks go to the macOS clipboard (deletes stay in the unnamed register)"))
	b.entry("settings:editor-vim-yanks", "Only yanks go to the macOS clipboard (deletes stay in the unnamed register)")
	b.check("settings:editor-vim-hints-off", &f.hintsOff, "Hide the key hints after g, z and operators")
	b.widget(12, layout.Spacer{}.Layout)
}

var mdFaceNames = map[string]string{core.MDFaceQuiet: "Quiet", core.MDFaceBook: "Book", core.MDFaceWriter: "Writer"}

var mdWidthNames = []string{"Narrow", "Medium", "Wide", "Full"}

func (u *UI) mdFaceRadios(f *editorSettingsForm) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		var children []layout.FlexChild
		for i, face := range core.MDFaces {
			if i > 0 {
				children = append(children, hspace(18))
			}
			children = append(children, layout.Rigid(u.radio("settings:editor-md-face:"+face, &f.mdFace, face, mdFaceNames[face])))
		}
		return layout.Flex{}.Layout(gtx, children...)
	}
}

func (u *UI) mdWidthSegments(f *editorSettingsForm) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		btns := make([]*widget.Clickable, len(core.MDWidths))
		on := 0
		for i, w := range core.MDWidths {
			btns[i] = u.stripButton("settings:editor-md-width", w)
			if btns[i].Clicked(gtx) {
				f.mdWidth.Value = w
			}
			if f.mdWidth.Value == w {
				on = i
			}
		}
		return u.segmented(gtx, "settings:editor-md-width", btns, mdWidthNames, core.MDWidths, on)
	}
}

func mdListsNote(chord string) string {
	s := "↩ in a list item or a quote starts the next one (the same bullet, the next number, an empty task box) and ends it when there is no text. Tab and ⇧Tab move an item a level in and out, ⌫ after a marker takes the marker. [ at an item's start opens a task box; x or a space typed in a box sets it and moves past it"
	if chord != "" {
		return s + "; " + chord + " ticks it."
	}
	return s + "."
}

func (u *UI) radioBool(id string, b *widget.Bool, when bool, label string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		c := u.radioClick(id)
		if c.Clicked(gtx) {
			b.Value = when
		}
		return c.Layout(gtx, labelled(id, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.radioDot(gtx, b.Value == when)
				}),
				hspace(theme.Pad),
				layout.Rigid(u.label(theme.FontUI, theme.TextSize, theme.Text, label).Layout),
			)
		}))
	}
}

func (u *UI) radioClick(id string) *widget.Clickable {
	return u.stripButton("radio", id)
}

func wrapNote(chord string) string {
	where := "the editor's right-click menu"
	if chord != "" {
		where = chord + " or " + where
	}
	return "Soft-Wrap Lines (" + where + ") flips one tab, and the tab remembers it."
}

func mdViewNote(chord string) string {
	how := "the switch at the right end of the bar over the file"
	if chord != "" {
		how = chord + " or " + how
	}
	return "A tab keeps the layout you pick in it with " + how + "."
}
