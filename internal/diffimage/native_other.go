//go:build !darwin

package diffimage

import (
	"errors"
	"image"
)

func decodeNative([]byte) (image.Image, error) {
	return nil, errors.ErrUnsupported
}

func decodeSVG([]byte) (image.Image, image.Point, error) {
	return nil, image.Point{}, errors.ErrUnsupported
}
