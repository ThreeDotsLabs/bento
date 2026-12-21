package uiview

import (
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/lang"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type EditorSettingsForm struct {
	OpenNewTab   widget.Bool
	Autosave     widget.Enum
	MarkOff      widget.Bool
	Size         widget.Editor
	Weight       widget.Enum
	WrapMode     widget.Enum
	WrapPatterns widget.Editor
	WrapIndent   widget.Bool
	Words        widget.Bool
	MdView       widget.Enum
	MdFace       widget.Enum
	MdAuto       widget.Bool
	MdStep       widget.Editor
	MdSize       widget.Editor
	MdWidth      widget.Enum
	MdOutline    widget.Bool
	MdLoaded     bool
	MdAutoWas    bool
	MdShown      int
	MdStyles     widget.Bool
	MdLists      widget.Bool
	MdRenum      widget.Bool
	MdPairs      widget.Bool
	MdWrap       widget.Bool
	MdPaste      widget.Bool
	MdImages     widget.Bool
	MdRemote     widget.Bool
	Vim          widget.Bool
	YanksOnly    widget.Bool
	HintsOff     widget.Bool
	UsagesPop    widget.Bool
	HoverDocs    widget.Bool
	FindPanel    widget.Bool
	InlineBlame  widget.Bool
	Servers      map[string]*widget.Bool
	FormatOnSave map[string]*widget.Bool
}

func (f *EditorSettingsForm) Load(s core.EditorSettings) {
	f.OpenNewTab.Value = s.OpenInNewTab
	f.Autosave.Value = s.Autosave
	f.MarkOff.Value = s.NoModifiedMark
	f.Size.SingleLine, f.Size.Filter = true, "0123456789."
	f.Size.SetText("")
	if s.FontSize > 0 {
		f.Size.SetText(strconv.FormatFloat(s.FontSize, 'f', -1, 64))
	}
	f.Weight.Value = s.FontWeight
	if f.Weight.Value == "" {
		f.Weight.Value = theme.DefaultEditorWeight
	}
	f.WrapMode.Value = s.WrapMode()
	f.WrapPatterns.SingleLine = true
	f.WrapPatterns.SetText(strings.Join(s.WrapPatternList(), "; "))
	f.WrapIndent.Value = !s.WrapNoIndent
	f.Words.Value = !s.NoWordCount
	f.MdView.Value = s.MarkdownOpensIn()
	f.MdFace.Value = MdLook(s)
	f.MdAuto.Value = s.MDSizeAuto()
	f.MdStep.SingleLine, f.MdStep.Filter = true, "0123456789+-−"
	f.MdStep.SetText("")
	if s.MarkdownSizeStep != 0 {
		f.MdStep.SetText(fmt.Sprintf("%+d", s.MarkdownSizeStep))
	}
	f.MdSize.SingleLine, f.MdSize.Filter = true, "0123456789"
	f.MdSize.SetText("")
	if !s.MDSizeAuto() {
		f.MdSize.SetText(strconv.Itoa(int(s.MarkdownSizeFixed)))
	}
	f.MdWidth.Value = s.MDWidth()
	f.MdOutline.Value = s.MDOutline()
	f.MdLoaded, f.MdAutoWas, f.MdShown = true, f.MdAuto.Value, 0
	f.MdImages.Value = !s.MarkdownNoImages
	f.MdRemote.Value = !s.MarkdownNoRemoteImages
	f.MdStyles.Value = !s.MarkdownPlainSource
	f.InlineBlame.Value = s.InlineBlame
	f.MdLists.Value = !s.MarkdownNoSmartLists
	f.MdPairs.Value = !s.MarkdownNoBracketPair
	f.MdRenum.Value = !s.MarkdownNoRenumber
	f.MdWrap.Value = !s.MarkdownNoWrapSelection
	f.MdPaste.Value = !s.MarkdownNoPasteLink
	f.Vim.Value = s.Vim
	f.YanksOnly.Value = s.VimYanksOnly
	f.HintsOff.Value = s.VimHintsOff
	f.UsagesPop.Value = s.UsagesPopup
	f.HoverDocs.Value = !s.NoHoverDocs
	f.FindPanel.Value = s.FindPanel
	if f.Servers == nil {
		f.Servers = map[string]*widget.Bool{}
	}
	for _, l := range lang.ServerGroups() {
		b, ok := f.Servers[l.ID]
		if !ok {
			b = &widget.Bool{}
			f.Servers[l.ID] = b
		}
		b.Value = lang.ServerOn(s.Servers, l)
	}
	if f.FormatOnSave == nil {
		f.FormatOnSave = map[string]*widget.Bool{}
	}
	for _, l := range lang.ServerGroups() {
		b, ok := f.FormatOnSave[l.ID]
		if !ok {
			b = &widget.Bool{}
			f.FormatOnSave[l.ID] = b
		}
		b.Value = s.FormatsOnSave(l.ID)
	}
}

func (f *EditorSettingsForm) Staged(cur core.EditorSettings) core.EditorSettings {
	s := cur
	s.OpenInNewTab = f.OpenNewTab.Value
	s.Autosave = f.Autosave.Value
	s.NoModifiedMark = f.MarkOff.Value
	text := strings.TrimSpace(f.Size.Text())
	switch size, err := strconv.ParseFloat(text, 64); {
	case text == "":
		s.FontSize = 0
	case err == nil:
		s.FontSize = min(max(size, float64(core.MinTerminalFontSize)), float64(core.MaxTerminalFontSize))
	}
	s.FontWeight = f.Weight.Value
	if s.FontWeight == theme.DefaultEditorWeight {
		s.FontWeight = ""
	}
	if f.WrapMode.Value != cur.WrapMode() {
		s.Wrap, s.SoftWrap = f.WrapMode.Value, false
	}
	s.WrapPatterns = strings.TrimSpace(f.WrapPatterns.Text())
	if slices.Equal((core.EditorSettings{WrapPatterns: s.WrapPatterns}).WrapPatternList(), (core.EditorSettings{}).WrapPatternList()) {
		s.WrapPatterns = ""
	}
	s.WrapNoIndent = !f.WrapIndent.Value
	s.NoWordCount = !f.Words.Value
	s.MarkdownView = f.MdView.Value
	if s.MarkdownView == core.MDRendered {
		s.MarkdownView = ""
	}
	f.StageReading(&s)
	s.MarkdownNoImages = !f.MdImages.Value
	s.MarkdownNoRemoteImages = !f.MdRemote.Value
	s.MarkdownPlainSource = !f.MdStyles.Value
	s.InlineBlame = f.InlineBlame.Value
	s.MarkdownNoSmartLists = !f.MdLists.Value
	s.MarkdownNoBracketPair = !f.MdPairs.Value
	s.MarkdownNoRenumber = !f.MdRenum.Value
	s.MarkdownNoWrapSelection = !f.MdWrap.Value
	s.MarkdownNoPasteLink = !f.MdPaste.Value
	s.Vim = f.Vim.Value
	s.VimYanksOnly = f.YanksOnly.Value
	s.VimHintsOff = f.HintsOff.Value
	s.UsagesPopup = f.UsagesPop.Value
	s.NoHoverDocs = !f.HoverDocs.Value
	s.FindPanel = f.FindPanel.Value
	s.Servers = nil
	for _, l := range lang.ServerGroups() {
		if b, ok := f.Servers[l.ID]; ok {
			s.Servers = lang.SetServerOn(s.Servers, l, b.Value)
		}
	}
	for _, l := range lang.ServerGroups() {
		if b, ok := f.FormatOnSave[l.ID]; ok {
			s.SetFormatOnSave(l.ID, b.Value)
		}
	}
	return s
}

func (f *EditorSettingsForm) StageReading(s *core.EditorSettings) {
	s.MarkdownFace = f.MdFace.Value
	if s.MarkdownFace == core.MDFaceQuiet {
		s.MarkdownFace = ""
	}
	s.MarkdownWidth, s.MarkdownFullWidth = f.MdWidth.Value, false
	if s.MarkdownWidth == core.MDWidthMedium {
		s.MarkdownWidth = ""
	}
	s.MarkdownNoOutline = !f.MdOutline.Value
	if f.MdAuto.Value {
		s.MarkdownSizeFixed = 0
		text := strings.ReplaceAll(strings.TrimSpace(f.MdStep.Text()), "−", "-")
		switch step, err := strconv.Atoi(text); {
		case text == "":
			s.MarkdownSizeStep = 0
		case err == nil:
			s.MarkdownSizeStep = min(max(step, -core.MDSizeStepMax), core.MDSizeStepMax)
		}
		return
	}
	s.MarkdownSizeStep = 0
	if size, err := strconv.Atoi(strings.TrimSpace(f.MdSize.Text())); err == nil {
		s.MarkdownSizeFixed = float64(min(max(size, core.MDSizeMin), core.MDSizeMax))
	} else if s.MarkdownSizeFixed == 0 {
		s.MarkdownSizeFixed = MdBodyDefault
	}
}

func SameEditorSettings(a, b core.EditorSettings) bool {
	if len(a.Servers) == 0 {
		a.Servers = nil
	}
	if len(b.Servers) == 0 {
		b.Servers = nil
	}
	if len(a.FormatOnSave) == 0 {
		a.FormatOnSave = nil
	}
	if len(b.FormatOnSave) == 0 {
		b.FormatOnSave = nil
	}
	return reflect.DeepEqual(a, b)
}

var MdFaceNames = map[string]string{core.MDFaceQuiet: "Quiet", core.MDFaceBook: "Book", core.MDFaceWriter: "Writer"}

var MdWidthNames = []string{"Narrow", "Medium", "Wide", "Full"}
