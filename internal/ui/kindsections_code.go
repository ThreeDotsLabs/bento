package ui

import (
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

var replySections = []rowSection{{name: "thread"}, {name: "text"}}

var commentSections = []rowSection{{name: "on"}, {name: "text"}}

var reviewSections = []rowSection{
	{name: "on"}, {name: "summary"}, {name: "comments"}, {name: "verdict"},
	{name: "own", shows: func(u *UI, _ core.ApprovalCard, it core.ApprovalItem) bool { return u.ReviewOfOwn(it) }},
}

func (u *UI) reviewRow(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, large bool) layout.Dimensions {
	if card.Open() && u.CardWidgets(card.ID).Look {
		return u.LookReview(gtx, card, it, large)
	}
	return u.ReviewOnCard(gtx, card, it, large)
}

func (u *UI) mergeLook(x *uiview.RowView) lookParts {
	value, sub := u.MergeLook(x.It)
	return lookParts{value: value, sub: sub}
}

func (u *UI) requestReviewLook(x *uiview.RowView) lookParts {
	value, sub := u.RequestReviewLook(x.It)
	return lookParts{value: value, sub: sub}
}
