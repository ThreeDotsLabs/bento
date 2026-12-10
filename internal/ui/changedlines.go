package ui

import (
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) SpaceLanguages(wt core.ID) []string {
	src, ok := u.editorSrc.(uiview.LanguageSource)
	if !ok {
		return nil
	}
	order, _ := src.SpaceLanguages(wt)
	return order
}
