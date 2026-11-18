package uiview

import "image"

type DiagramSource interface {
	Diagram(src string, scale float32, dark bool) (img image.Image, err error, ok bool)
}
