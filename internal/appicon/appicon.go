package appicon

import (
	_ "embed"
	"strconv"
)

//go:embed icon.png
var png []byte

func Set() { set(png) }

func Badge(n int) { badge(BadgeText(n)) }

func Bounce() { bounce() }

func BadgeText(n int) string {
	if n <= 0 {
		return ""
	}
	return strconv.Itoa(n)
}

func PNG() []byte { return png }

//go:embed icon-plain.png
var plain []byte

func PlainPNG() []byte { return plain }
