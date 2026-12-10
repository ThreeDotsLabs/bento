package kit

import "gioui.org/unit"

const BadgeGlyph unit.Dp = 9

const BadgeGlyphSmall unit.Dp = 8

const BadgeStroke = 1.6

func BadgeStrokeWidth(px int) float32 { return float32(px) * BadgeStroke / 12 }
