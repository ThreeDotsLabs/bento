package ui

import (
	"image/color"
)

var markDarkInk = color.NRGBA{R: 0x1c, G: 0x1f, B: 0x24, A: 0xff}

func toolMark(ground uint32, ink color.NRGBA, path string) agentMark {
	tone := markTone{ground: color.NRGBA{R: uint8(ground >> 16), G: uint8(ground >> 8), B: uint8(ground), A: 0xff}, ink: ink}
	return agentMark{glyph: mustVector(path, 24), inset: 0.2, light: tone, dark: tone}
}
