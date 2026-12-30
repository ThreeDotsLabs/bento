package uiview

import (
	"image/color"
	"unicode/utf8"

	"gioui.org/io/key"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/term"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type Terminal interface {
	Snapshot() term.Snapshot
	SendKey(ev key.Event, text string) (bool, error)
	EncodeKey(ev key.Event, text string) []byte
	Write(p []byte) error
	Resize(cols, rows int) error
	SetMetrics(cellW, cellH, padLeft int)
	Scroll(delta int)
	ScrollToBottom()
	Exited() (bool, error)
	ExitCode() (code int, ok bool)
	Wheel(col, row, lines int)
	Text(vt bool) string
	ScrollToRow(row int)
	SelectRange(startRow, startCol, endRow, endCol int)
	Mouse(ev term.MouseEvent)
	MouseReport(ev term.MouseReport)
	Modes() term.Modes
	TakeCopied() (string, bool)
	ClearScreen() bool
	Reset()
	LinkAt(col, row int) string
	SelectAll()
	ClearSelection()
	SelectionText() (string, bool)
	Paste(text string) error
}

type ShellLookup func(paneID core.ID) Terminal

type TermSizes interface {
	PaneSized(pane core.ID, cols, rows int)
	TabSized(cols, rows int)
}

type TermClicks interface {
	TermClicked(c core.TermClick)
}

func AsciiOnly(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

const faintInk = 0.5

func CellColours(c term.Cell, sc theme.TerminalScheme) (fg, bg color.NRGBA) {
	fg, bg = c.FG, c.BG
	if fg.A == 0 {
		fg = sc.FG
	}
	if c.Inverse {
		if bg.A == 0 {
			bg = sc.BG
		}
		fg, bg = bg, fg
	}
	if c.Faint {
		ground := bg
		if ground.A == 0 {
			ground = sc.BG
		}
		fg = theme.Mix(ground, fg, faintInk)
	}
	return fg, bg
}
