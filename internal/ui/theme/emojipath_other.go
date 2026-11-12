//go:build !darwin

package theme

import "gioui.org/font"

var emojiFontFiles = []string{
	"/usr/share/fonts/truetype/noto/NotoColorEmoji.ttf",
	"/usr/share/fonts/noto/NotoColorEmoji.ttf",
	"/usr/share/fonts/google-noto-emoji/NotoColorEmoji.ttf",
	"/usr/share/fonts/NotoColorEmoji.ttf",
	"/usr/local/share/fonts/NotoColorEmoji.ttf",
}

var symbolFallbacks = []font.Typeface{"DejaVu Sans", "Symbola", "Noto Sans Symbols 2"}
