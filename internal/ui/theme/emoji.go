package theme

import (
	"math"
	"os"
	"sync"

	"gioui.org/font"
	"gioui.org/unit"
)

const Emoji font.Typeface = "Bento Emoji"

func withFallbacks(typeface font.Typeface) font.Typeface {
	if joined, ok := fallbacksOf.Load(typeface); ok {
		return joined.(font.Typeface)
	}
	joined := typeface + ", " + Emoji
	for _, f := range symbolFallbacks {
		joined += ", " + f
	}
	fallbacksOf.Store(typeface, joined)
	return joined
}

var fallbacksOf sync.Map

var (
	emojiWeights = []font.Weight{font.Light, font.Normal, font.Medium, font.SemiBold, font.Bold}
	emojiStyles  = []font.Style{font.Regular, font.Italic}
)

func emojiPx(size unit.Sp) int {
	if size <= 0 {
		size = TextSizeMono
	}
	return int(math.Ceil(float64(size) * 2))
}

func EmojiSize(size unit.Sp) unit.Sp {
	px := int(math.Round(float64(size)))
	switch {
	case px < coreTextEmojiFrom:
		return unit.Sp(math.Round(float64(size) * 1.25))
	case px-coreTextEmojiFrom < len(coreTextEmoji):
		return unit.Sp(coreTextEmoji[px-coreTextEmojiFrom])
	}
	return size
}

const coreTextEmojiFrom = 8

var coreTextEmoji = []int{10, 11, 13, 14, 15, 16, 18, 19, 20, 21, 21, 22, 22, 23, 23, 24}

func EmojiFontPath() (string, bool) {
	for _, path := range emojiFontFiles {
		if _, err := os.Stat(path); err == nil {
			return path, true
		}
	}
	return "", false
}

func emojiFaces(px int) ([]font.FontFace, error) {
	path, ok := EmojiFontPath()
	if !ok {
		return nil, nil
	}
	fnt, err := openEmojiFont(path, px)
	if err != nil {
		return nil, err
	}
	var faces []font.FontFace
	for _, w := range emojiWeights {
		for _, s := range emojiStyles {
			faces = append(faces, font.FontFace{
				Font: font.Font{Typeface: Emoji, Weight: w, Style: s},
				Face: fnt,
			})
		}
	}
	return faces, nil
}
