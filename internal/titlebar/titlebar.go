package titlebar

import (
	"image"
	"sync"

	"gioui.org/unit"
)

const ButtonsInset unit.Dp = 72

var regions struct {
	sync.Mutex
	rects []image.Rectangle
}

func SetDragRegions(rects []image.Rectangle) {
	regions.Lock()
	defer regions.Unlock()
	regions.rects = append(regions.rects[:0], rects...)
}
