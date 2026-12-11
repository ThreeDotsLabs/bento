package winframe

import (
	"image"
	"math"
	"strconv"
	"strings"
)

func parseFrameSize(s string) (image.Point, bool) {
	f := strings.Fields(s)
	if len(f) < 4 {
		return image.Point{}, false
	}
	w, err1 := strconv.ParseFloat(f[2], 64)
	h, err2 := strconv.ParseFloat(f[3], 64)
	if err1 != nil || err2 != nil || math.IsNaN(w) || math.IsNaN(h) || math.IsInf(w, 0) || math.IsInf(h, 0) || w <= 0 || h <= 0 {
		return image.Point{}, false
	}
	return image.Pt(int(math.Round(w)), int(math.Round(h))), true
}
