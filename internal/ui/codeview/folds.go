package codeview

import (
	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/review"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *CodeView) RuleIcon(r review.Rule) *widget.Icon {
	switch r {
	case review.RuleIdentical:
		return u.Icons().Copies
	case review.RuleGenerated:
		return u.Icons().Generated
	case review.RuleLock:
		return u.Icons().Lock
	case review.RuleVendored:
		return u.Icons().Vendored
	case review.RuleMoved:
		return u.Icons().Moved
	case review.RuleSymlink:
		return u.Icons().Link
	case review.RuleBinary:
		return u.Icons().Image
	case review.RuleFixture:
		return u.Icons().Snapshot
	case review.RuleWhitespace:
		return u.Icons().Space
	case review.RuleDeleted:
		return u.Icons().Trash
	}
	return u.Icons().File
}

func (u *CodeView) TreeTag(gtx layout.Context, id, text string, accent bool) layout.Dimensions {
	if text == "" {
		return layout.Dimensions{}
	}
	colour := theme.TextDim
	if accent {
		colour = theme.Accent
	}
	return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.OutlineTag(gtx, id, text, colour)
	})
}
