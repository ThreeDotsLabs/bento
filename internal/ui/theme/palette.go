package theme

import (
	"image/color"

	"gioui.org/font"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type Mode uint8

const (
	Dark Mode = iota
	Light
)

func (m Mode) String() string {
	if m == Light {
		return "light"
	}
	return "dark"
}

var (
	Bg                         color.NRGBA
	Surface                    color.NRGBA
	SurfaceRaised              color.NRGBA
	Popup                      color.NRGBA
	Hover                      color.NRGBA
	Pressed                    color.NRGBA
	Selected                   color.NRGBA
	SelectedInactive           color.NRGBA
	RowQuiet                   color.NRGBA
	RowQuietTest               color.NRGBA
	Border                     color.NRGBA
	BorderLight                color.NRGBA
	Text                       color.NRGBA
	TextDim                    color.NRGBA
	TextFaint                  color.NRGBA
	TextOnAccent               color.NRGBA
	Accent                     color.NRGBA
	Danger                     color.NRGBA
	AccentHover, AccentPressed color.NRGBA
	DangerHover, DangerPressed color.NRGBA
	PROpenHover, PROpenPressed color.NRGBA
	PromptCursor               color.NRGBA
	CursorBlock                color.NRGBA
	TextSelection              color.NRGBA
	Overlay                    color.NRGBA
	Shadow                     color.NRGBA
	BlockedTint                color.NRGBA
	WarnTint                   color.NRGBA
	InfoTint, InfoEdge         color.NRGBA
	Caution, CautionInk        color.NRGBA
	Well, Hair                 color.NRGBA

	CodeBox                                           color.NRGBA
	CodeBoxCard                                       color.NRGBA
	DiffAddBg                                         color.NRGBA
	DiffDelBg                                         color.NRGBA
	DiffAddSoft                                       color.NRGBA
	DiffDelSoft                                       color.NRGBA
	DiffAddSel                                        color.NRGBA
	DiffAddWord                                       color.NRGBA
	FindMatch, FindCurrent, FindCurrentText, FindMark color.NRGBA
	DiffDelWord                                       color.NRGBA
	SyntaxText                                        color.NRGBA
	SyntaxKeyword                                     color.NRGBA
	SyntaxString                                      color.NRGBA
	SyntaxComment                                     color.NRGBA
	SyntaxNumber                                      color.NRGBA
	SyntaxFunction                                    color.NRGBA
	SyntaxType                                        color.NRGBA
	SyntaxNamespace                                   color.NRGBA
	Pick, PickText                                    color.NRGBA
	PROpen                                            color.NRGBA
	PRMerged                                          color.NRGBA
	PRDraft                                           color.NRGBA
	PRClosed                                          color.NRGBA
	TreeModified                                      color.NRGBA
	TreeAdded                                         color.NRGBA
	IndentGuide                                       color.NRGBA
	BlameHeat                                         [10]color.NRGBA
	CheckPending                                      color.NRGBA
	CheckWeak                                         color.NRGBA
	CPUHeat                                           color.NRGBA
	BetaFill, BetaEdge, BetaInk                       color.NRGBA
	Batch                                             color.NRGBA
	BatchPeak                                         color.NRGBA
	MultiSelected                                     color.NRGBA

	FlameNeutral color.NRGBA
	FlamePalette []color.NRGBA

	PerfSeries  []color.NRGBA
	PerfOther   color.NRGBA
	UsageItself color.NRGBA

	statusColors map[core.Status]color.NRGBA
	statusPeaks  map[core.Status]color.NRGBA
)

type palette struct {
	bg, surface, surfaceRaised, popup, hover, selected       color.NRGBA
	rowQuiet, rowQuietTest, border, borderLight              color.NRGBA
	text, textDim, textFaint, textOnAccent                   color.NRGBA
	accent, danger, promptCursor, cursorBlock, textSelection color.NRGBA
	overlay, shadow, blockedTint, warnTint                   color.NRGBA
	infoTint, infoEdge                                       color.NRGBA
	caution, cautionInk, well, hair                          color.NRGBA
	diffAddBg, diffDelBg, diffAddSoft, diffDelSoft           color.NRGBA
	diffAddSel, diffAddWord, diffDelWord                     color.NRGBA
	syntaxText, syntaxKeyword, syntaxString, syntaxComment   color.NRGBA
	syntaxNumber, syntaxFunction, syntaxType                 color.NRGBA
	syntaxNamespace                                          color.NRGBA
	pick, pickText                                           color.NRGBA
	blocked, working, done, interrupted                      color.NRGBA
	blockedPeak, donePeak, batchPeak                         color.NRGBA
	prMerged, prDraft, treeModified, treeAdded, checkWeak    color.NRGBA
	cpuHeat, betaFill, betaEdge, betaInk                     color.NRGBA
	indentGuide                                              color.NRGBA
	findMatch, findCurrent, findCurrentText, findMark        color.NRGBA
	blameHeat                                                [10]color.NRGBA
	multiSelected, flameNeutral, perfOther, usageItself      color.NRGBA
	selectedInactive, codeBox, codeBoxCard                   color.NRGBA
	flame, perf                                              []color.NRGBA
}

var darkPalette = palette{
	bg: rgb(0x1c1f24), surface: rgb(0x23262c), surfaceRaised: rgb(0x2c3038), popup: rgb(0x2c3038),
	hover: rgb(0x292d34), selected: rgb(0x2f3c50), codeBox: rgb(0x2a2e35), codeBoxCard: rgb(0x30343b),
	rowQuiet: rgb(0x20232a), rowQuietTest: rgb(0x1f2420), border: rgb(0x30343b), borderLight: rgb(0x3b4048),
	text: rgb(0xd8dde5), textDim: rgb(0x99a2ae), textFaint: rgb(0x6c7684), textOnAccent: rgb(0x1c1f24),
	accent: rgb(0x74ade8), danger: rgb(0xe06c75), promptCursor: rgb(0x74ade8), cursorBlock: rgb(0x4a6a94),
	textSelection: rgb(0x33435a), overlay: color.NRGBA{A: 0x66}, shadow: color.NRGBA{A: 0x12}, blockedTint: rgb(0x2c2325), warnTint: rgb(0x2f2b22),
	infoTint: rgb(0x232c3a), infoEdge: rgb(0x344459),
	caution: rgb(0xe5c07b), cautionInk: rgb(0x1c1f24), well: rgb(0x24272d), hair: rgb(0x33373e),
	diffAddBg: rgb(0x243228), diffDelBg: rgb(0x3a2629), diffAddSoft: rgb(0x1f2a22), diffDelSoft: rgb(0x2d2224),
	diffAddSel: rgb(0x2b4a36), diffAddWord: rgb(0x346341), diffDelWord: rgb(0x6a3439),
	syntaxText: rgb(0xbcbec4), syntaxKeyword: rgb(0xc678dd), syntaxString: rgb(0x98c379), syntaxComment: rgb(0x6c7684),
	syntaxNumber: rgb(0xd19a66), syntaxFunction: rgb(0x61afef), syntaxType: rgb(0xe5c07b), syntaxNamespace: rgb(0x56b6c2),
	pick: rgb(0x1a4e49), pickText: rgb(0x7fd1c7),
	blocked: rgb(0xe06c75), working: rgb(0xe5c07b), done: rgb(0x98c379), interrupted: rgb(0xf0883e),
	blockedPeak: rgb(0xffaab2), donePeak: rgb(0xc8ff8a), batchPeak: rgb(0xfff3cc),
	prMerged: rgb(0xc678dd), prDraft: rgb(0x99a2ae), treeModified: rgb(0x6c9fe6), treeAdded: rgb(0x8dc46b), indentGuide: rgb(0x343a43),
	findMatch: rgb(0x665014), findCurrent: rgb(0xf2a93b), findCurrentText: rgb(0x1c1f24), findMark: rgb(0xc08a2a),
	blameHeat: [10]color.NRGBA{rgb(0x3a2c22), rgb(0x4a3424), rgb(0x5c3d26), rgb(0x714728), rgb(0x88522a), rgb(0xa05e2c), rgb(0xb96b2f), rgb(0xd27933), rgb(0xe98a3a), rgb(0xf8a65c)},
	checkWeak: rgb(0xd19a66), cpuHeat: rgb(0xd19a66), betaFill: rgb(0x312a4d), betaEdge: rgb(0x463b72), betaInk: rgb(0xb8a6ff), multiSelected: rgb(0x28323f), selectedInactive: rgb(0x3a3f47), flameNeutral: rgb(0x3f4550), perfOther: rgb(0x6c7684), usageItself: rgb(0x535b67),
	flame: []color.NRGBA{
		rgb(0x4d7cb0),
		rgb(0x5a9868),
		rgb(0xb0964d),
		rgb(0x9468b0),
		rgb(0x4d9ea3),
		rgb(0xb0625a),
	},
	perf: []color.NRGBA{
		rgb(0x3987e5),
		rgb(0xd95926),
		rgb(0x199e70),
		rgb(0xc98500),
		rgb(0xd55181),
	},
}

var lightPalette = palette{
	bg: rgb(0xffffff), surface: rgb(0xf5f6f8), surfaceRaised: rgb(0xeef0f3), popup: rgb(0xffffff),
	hover: rgb(0xeceef2), selected: rgb(0xd6e4f8), codeBox: rgb(0xeff1f4), codeBoxCard: rgb(0xe8eaee),
	rowQuiet: rgb(0xf8f9fa), rowQuietTest: rgb(0xf3f8f3), border: rgb(0xe2e5e9), borderLight: rgb(0xcdd2d9),
	text: rgb(0x1f2328), textDim: rgb(0x59636e), textFaint: rgb(0x808995), textOnAccent: rgb(0xffffff),
	accent: rgb(0x2f6fd0), danger: rgb(0xcf222e), promptCursor: rgb(0x2f6fd0), cursorBlock: rgb(0xa9c5ef),
	textSelection: rgb(0xcfe0fa), overlay: color.NRGBA{A: 0x40}, shadow: color.NRGBA{A: 0x06}, blockedTint: rgb(0xfcf0f1), warnTint: rgb(0xfff8e5),
	infoTint: rgb(0xeaf2fd), infoEdge: rgb(0xc5d8f3),
	caution: rgb(0xd29922), cautionInk: rgb(0x1c1f24), well: rgb(0xf4f5f7), hair: rgb(0xe4e7eb),
	diffAddBg: rgb(0xe7f5eb), diffDelBg: rgb(0xfcebea), diffAddSoft: rgb(0xf3faf5), diffDelSoft: rgb(0xfdf5f4),
	diffAddSel: rgb(0xc9ead3), diffAddWord: rgb(0xaee6bd), diffDelWord: rgb(0xf8c4c0),
	syntaxText: rgb(0x1f2328), syntaxKeyword: rgb(0xa626a4), syntaxString: rgb(0x3c7d3a), syntaxComment: rgb(0x7a828c),
	syntaxNumber: rgb(0x986801), syntaxFunction: rgb(0x3a6ed6), syntaxType: rgb(0xa35e00), syntaxNamespace: rgb(0x0b7c8c),
	pick: rgb(0xb5e6e6), pickText: rgb(0x0f6b63),
	blocked: rgb(0xcf222e), working: rgb(0x9a6700), done: rgb(0x1a7f37), interrupted: rgb(0xbc4c00),
	blockedPeak: rgb(0x8a0f19), donePeak: rgb(0x0e5424), batchPeak: rgb(0x5e3f00),
	prMerged: rgb(0x8250df), prDraft: rgb(0x59636e), treeModified: rgb(0x0a50c2), treeAdded: rgb(0x067d17), indentGuide: rgb(0xe6e9ed),
	findMatch: rgb(0xffe8a3), findCurrent: rgb(0xff9a1f), findCurrentText: rgb(0x1f2328), findMark: rgb(0xd18a00),
	blameHeat: [10]color.NRGBA{rgb(0xfde3c8), rgb(0xfbd0a3), rgb(0xf8bb7c), rgb(0xf3a257), rgb(0xe98a3a), rgb(0xd87326), rgb(0xbd5d1a), rgb(0x9c4a14), rgb(0x7a390f), rgb(0x57280a)},
	checkWeak: rgb(0xbc4c00), cpuHeat: rgb(0xa8641c), betaFill: rgb(0xefebff), betaEdge: rgb(0xd8cff9), betaInk: rgb(0x5a43c4), multiSelected: rgb(0xe8eef8), selectedInactive: rgb(0xdcdfe4), flameNeutral: rgb(0xd5d9df), perfOther: rgb(0x8a939e), usageItself: rgb(0xaab1bb),
	flame: []color.NRGBA{
		rgb(0xb8cfe9),
		rgb(0xbddcc3),
		rgb(0xecd9a8),
		rgb(0xd8c6e8),
		rgb(0xb6dcdd),
		rgb(0xeec3be),
	},
	perf: []color.NRGBA{
		rgb(0x2a6fc9),
		rgb(0xc24e1c),
		rgb(0x138a61),
		rgb(0xa86f00),
		rgb(0xb83f6b),
	},
}

const (
	pressLift = 0.09
	fillLift  = 0.10
	fillSink  = 0.18
)

var current = Dark

var moreContrast bool

func SetContrast(more bool) {
	if more == moreContrast {
		return
	}
	moreContrast = more
	Set(current)
}

func MoreContrast() bool { return moreContrast }

func init() { Set(Dark) }

var fillLiftTo color.NRGBA

func LiftOf(c color.NRGBA) color.NRGBA { return Mix(c, fillLiftTo, fillLift) }

func SinkOf(c color.NRGBA) color.NRGBA {
	return Mix(c, color.NRGBA{A: 0xff}, fillSink)
}

func Current() Mode { return current }

func Set(m Mode) {
	p := &darkPalette
	if m == Light {
		p = &lightPalette
	}
	current = m
	FontMonoName = FontMono
	if m == Light {
		FontMonoName.Weight = font.Medium
	}
	Bg, Surface, SurfaceRaised, Popup, Hover, Selected = p.bg, p.surface, p.surfaceRaised, p.popup, p.hover, p.selected
	RowQuiet, RowQuietTest, Border, BorderLight = p.rowQuiet, p.rowQuietTest, p.border, p.borderLight
	Text, TextDim, TextFaint, TextOnAccent = p.text, p.textDim, p.textFaint, p.textOnAccent
	Accent, Danger, PromptCursor, CursorBlock, TextSelection = p.accent, p.danger, p.promptCursor, p.cursorBlock, p.textSelection
	Overlay, Shadow, BlockedTint, WarnTint = p.overlay, p.shadow, p.blockedTint, p.warnTint
	InfoTint, InfoEdge = p.infoTint, p.infoEdge
	Caution, CautionInk, Well, Hair = p.caution, p.cautionInk, p.well, p.hair
	if moreContrast {
		TextFaint, TextDim = TextDim, Mix(TextDim, Text, 0.5)
		Border, BorderLight = BorderLight, Mix(BorderLight, Text, 0.35)
	}
	Pressed = Mix(Hover, Text, pressLift)
	black := color.NRGBA{A: 0xff}
	lift := color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}
	if m == Light {
		lift = black
	}
	fillLiftTo = lift
	AccentHover, AccentPressed = LiftOf(Accent), SinkOf(Accent)
	DangerHover, DangerPressed = LiftOf(Danger), SinkOf(Danger)
	PROpenHover, PROpenPressed = LiftOf(p.done), SinkOf(p.done)
	DiffAddBg, DiffDelBg, DiffAddSoft, DiffDelSoft = p.diffAddBg, p.diffDelBg, p.diffAddSoft, p.diffDelSoft
	DiffAddSel, DiffAddWord, DiffDelWord = p.diffAddSel, p.diffAddWord, p.diffDelWord
	FindMatch, FindCurrent, FindCurrentText, FindMark = p.findMatch, p.findCurrent, p.findCurrentText, p.findMark
	SyntaxText, SyntaxKeyword, SyntaxString, SyntaxComment = p.syntaxText, p.syntaxKeyword, p.syntaxString, p.syntaxComment
	SyntaxNumber, SyntaxFunction, SyntaxType = p.syntaxNumber, p.syntaxFunction, p.syntaxType
	SyntaxNamespace = p.syntaxNamespace
	Pick, PickText = p.pick, p.pickText
	PROpen, PRMerged, PRDraft, PRClosed = p.done, p.prMerged, p.prDraft, p.danger
	TreeModified, TreeAdded, IndentGuide = p.treeModified, p.treeAdded, p.indentGuide
	BlameHeat = p.blameHeat
	CheckPending, CheckWeak, Batch, BatchPeak = p.working, p.checkWeak, p.working, p.batchPeak
	CPUHeat = p.cpuHeat
	BetaFill, BetaEdge, BetaInk = p.betaFill, p.betaEdge, p.betaInk
	MultiSelected, FlameNeutral, PerfOther, UsageItself = p.multiSelected, p.flameNeutral, p.perfOther, p.usageItself
	SelectedInactive, CodeBox, CodeBoxCard = p.selectedInactive, p.codeBox, p.codeBoxCard
	FlamePalette, PerfSeries = p.flame, p.perf
	statusColors = map[core.Status]color.NRGBA{
		core.Blocked:     p.blocked,
		core.Interrupted: p.interrupted,
		core.Working:     p.working,
		core.Done:        p.done,
		core.Idle:        p.done,
	}
	statusPeaks = map[core.Status]color.NRGBA{
		core.Done:    p.donePeak,
		core.Blocked: p.blockedPeak,
	}
}

func Resolve(setting string, systemDark bool) Mode {
	switch setting {
	case core.AppearanceLight:
		return Light
	case core.AppearanceDark:
		return Dark
	}
	if systemDark {
		return Dark
	}
	return Light
}

type Preview struct {
	Bg, Surface, Border, Selected, TextDim, TextFaint, Accent color.NRGBA
}

func PreviewOf(m Mode) Preview {
	p := &darkPalette
	if m == Light {
		p = &lightPalette
	}
	return Preview{Bg: p.bg, Surface: p.surface, Border: p.border, Selected: p.selected, TextDim: p.textDim, TextFaint: p.textFaint, Accent: p.accent}
}

type TerminalScheme struct {
	FG, BG, Selection, Cursor   color.NRGBA
	Match, Current, CurrentText color.NRGBA
	ANSI                        [16]color.NRGBA
	Dark                        bool
}

var lightANSI = [16]color.NRGBA{
	rgb(0x24292f), rgb(0xcf222e), rgb(0x116329), rgb(0x4d2d00), rgb(0x0969da), rgb(0x8250df), rgb(0x1b7c83), rgb(0x6e7781),
	rgb(0x57606a), rgb(0xa40e26), rgb(0x1a7f37), rgb(0x633c01), rgb(0x218bff), rgb(0xa475f9), rgb(0x3192aa), rgb(0x8c959f),
}

func TerminalOf(m Mode) TerminalScheme {
	if m == Light {
		p := &lightPalette
		return TerminalScheme{FG: p.text, BG: p.bg, Selection: p.textSelection, Cursor: p.promptCursor, Match: p.findMatch, Current: p.findCurrent, CurrentText: p.findCurrentText, ANSI: lightANSI}
	}
	p := &darkPalette
	return TerminalScheme{FG: p.text, BG: p.bg, Selection: p.textSelection, Cursor: p.promptCursor, Match: p.findMatch, Current: p.findCurrent, CurrentText: p.findCurrentText, Dark: true}
}
