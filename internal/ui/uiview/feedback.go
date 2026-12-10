package uiview

import (
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
)

type FeedbackSource interface {
	FeedbackOpened()
	FeedbackVisibility() core.FeedbackVisibility
	SearchFeedback(title string)
	SimilarIssues() (found forge.IssueSearch, searching, shown bool)
	StateUnsaved() string
}
