package core

const KindShareFeedback ApprovalKind = "share_feedback"

const (
	FeedbackParamTitle = "title"
	FeedbackParamText  = "text"
)

const FeedbackReviewOff = "Post or discard your own draft first"

const FeedbackSignInFirst = "Sign in to GitHub first"

type FeedbackToReview struct {
	Title, Text string
	Pictures    []PostedFile
	By, In      string
	Agent       AgentKind
	Pane        ID
}

type ReviewAgentFeedback struct{ Ask FeedbackToReview }

func (ReviewAgentFeedback) isCommand() {}

const FeedbackReviewTook = "The user took your report to review in Share Feedback: nothing is posted yet. They edit it there and post it to GitHub, or discard it."

func (a *applier) reviewAgentFeedback(c ReviewAgentFeedback) error {
	if a.s.FeedbackWaits() {
		return ValidationError{"the user's own Share Feedback draft waits: " + FeedbackReviewOff}
	}
	ask := c.Ask
	a.s.FeedbackReview = &ask
	a.emit(FeedbackChanged{})
	return nil
}

func (c ApprovalCard) HasFeedbackRow() bool {
	for _, it := range c.Items {
		if it.Kind == KindShareFeedback {
			return true
		}
	}
	return false
}
