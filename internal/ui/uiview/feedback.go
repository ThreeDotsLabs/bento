package uiview

import "github.com/ThreeDotsLabs/bento/internal/forge"

type FeedbackSource interface {
	FeedbackOpened()
	ReadFeedbackUploads()
	FeedbackUploads() bool
	CheckFeedbackPicture(path string, then func(problem string))
	SearchFeedback(title string)
	SimilarIssues() (found forge.IssueSearch, searching, shown bool)
	StateUnsaved() string
}
