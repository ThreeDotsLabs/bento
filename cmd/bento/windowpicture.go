package main

import (
	"image"

	"gioui.org/gpu/headless"
	"gioui.org/op"
)

func windowPicture(ops *op.Ops, size image.Point) image.Image {
	if size.X <= 0 || size.Y <= 0 {
		return nil
	}
	w, err := headless.NewWindow(size.X, size.Y)
	if err != nil {
		return nil
	}
	defer w.Release()
	if err := w.Frame(ops); err != nil {
		return nil
	}
	img := image.NewRGBA(image.Rectangle{Max: size})
	if err := w.Screenshot(img); err != nil {
		return nil
	}
	return img
}
