package ui

import (
	"strings"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

var (
	feedbackReportSection = rowSection{name: "report", whole: true, full: func(u *UI, gtx layout.Context, x *uiview.RowView) layout.Dimensions {
		title, body := x.It.Param(core.FeedbackParamTitle), x.It.Param(core.FeedbackParamText)
		u.NoteDrawn(x.Card.ID, x.It.ID, core.FeedbackParamTitle, title)
		u.NoteDrawn(x.Card.ID, x.It.ID, core.FeedbackParamText, body)
		text := "### " + strings.TrimSpace(title) + "\n\n" + body
		defer u.WithRowFiles(x.Id+":report", x.Card, x.It, core.FeedbackParamText, x.Card.Open())()
		return u.GithubPreview(gtx, uiview.NotePlace{}, x.Id+":report", text, func(link string) { u.sink.Push(core.OpenURL{URL: link}) })
	}}
	feedbackWhoSection = rowSection{name: "who-reads", whole: true, lines: func(u *UI, _ *uiview.RowView) []uiview.MergeLine {
		bold, rest := core.FeedbackPublicWords(u.feedbackLogin())
		return []uiview.MergeLine{uiview.FactLine("who-reads", "On GitHub", bold+rest)}
	}}
	feedbackSections = []rowSection{gitWhySection, feedbackReportSection, feedbackWhoSection}
)
