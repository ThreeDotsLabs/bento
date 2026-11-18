package codeview

import "github.com/ThreeDotsLabs/bento/internal/ui/uiview"

func WrapStarts(text string, width int) []int {
	starts := []int{0}
	if width <= 0 {
		return starts
	}
	start, col, brk := 0, 0, 0
	for text != "" {
		glyph, w, rest := uiview.Cluster(text)
		for col+w-start > width && col > start {
			if brk > start {
				start = brk
			} else {
				start = col
			}
			starts = append(starts, start)
		}
		col += w
		if glyph == " " || glyph == "\t" {
			brk = col
		}
		text = rest
	}
	return starts
}
