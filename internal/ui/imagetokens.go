package ui

import (
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/diffimage"
)

type ImageTokenSource interface {
	TokenImage(pane core.ID, n int, line string) (img core.TokenImage, found, pending bool)
	TokenPicture(key string) (pic diffimage.Picture, ok bool)
}

func (u *UI) SetImageTokenSource(s ImageTokenSource) { u.imageTokens = s }

func (u *UI) TokenImage(pane core.ID, n int, line string) (core.TokenImage, bool) {
	if u.imageTokens == nil {
		return core.TokenImage{}, false
	}
	img, found, pending := u.imageTokens.TokenImage(pane, n, line)
	if pending {
		u.linksPending = true
	}
	return img, found
}

func (u *UI) TokenPicture(key string) (diffimage.Picture, bool) {
	if u.imageTokens == nil {
		return diffimage.Picture{}, false
	}
	return u.imageTokens.TokenPicture(key)
}
