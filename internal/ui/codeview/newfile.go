package codeview

import "github.com/ThreeDotsLabs/bento/internal/ui/uiview"

func areaOfRemEnv(host string) uiview.FocusArea {
	if host == "window-" {
		return uiview.AreaFiles
	}
	return uiview.AreaSpaces
}
