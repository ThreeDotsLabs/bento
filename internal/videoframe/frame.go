package videoframe

import (
	"image"
	"time"
)

const StillAt = time.Second

const MaxSide = 960

type Frame struct {
	Image  image.Image
	Length time.Duration
}

func Read(path string) (Frame, error) { return read(path) }
