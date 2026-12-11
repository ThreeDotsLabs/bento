//go:build !darwin

package winframe

import "image"

func SavedSize() (image.Point, bool) { return image.Point{}, false }

func Remember(view uintptr) {}
