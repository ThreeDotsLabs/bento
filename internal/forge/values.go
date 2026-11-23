package forge

const (
	StateOpen   = "OPEN"
	StateMerged = "MERGED"
	StateClosed = "CLOSED"
)

const (
	DecisionApproved         = "APPROVED"
	DecisionChangesRequested = "CHANGES_REQUESTED"
	DecisionReviewRequired   = "REVIEW_REQUIRED"
)

const (
	Mergeable   = "MERGEABLE"
	Conflicting = "CONFLICTING"
	Unknown     = "UNKNOWN"
)

const (
	MergeClean    = "CLEAN"
	MergeBlocked  = "BLOCKED"
	MergeBehind   = "BEHIND"
	MergeDirty    = "DIRTY"
	MergeUnstable = "UNSTABLE"
	MergeHasHooks = "HAS_HOOKS"
	MergeDraft    = "DRAFT"
)

const (
	RollupSuccess  = "SUCCESS"
	RollupFailure  = "FAILURE"
	RollupPending  = "PENDING"
	RollupError    = "ERROR"
	RollupExpected = "EXPECTED"
)

const (
	CheckQueued     = "QUEUED"
	CheckInProgress = "IN_PROGRESS"
	CheckWaiting    = "WAITING"
	CheckCompleted  = "COMPLETED"
)

const (
	ConclusionSuccess   = "SUCCESS"
	ConclusionFailure   = "FAILURE"
	ConclusionCancelled = "CANCELLED"
	ConclusionSkipped   = "SKIPPED"
	ConclusionNeutral   = "NEUTRAL"
	ConclusionTimedOut  = "TIMED_OUT"
	ConclusionError     = "ERROR"
)

const (
	SideLeft  = "LEFT"
	SideRight = "RIGHT"
)

const (
	ReviewApproved         = "APPROVED"
	ReviewChangesRequested = "CHANGES_REQUESTED"
	ReviewCommented        = "COMMENTED"
	ReviewDismissed        = "DISMISSED"
	ReviewPending          = "PENDING"
)

const (
	VerdictApprove        = "APPROVE"
	VerdictRequestChanges = "REQUEST_CHANGES"
	VerdictComment        = "COMMENT"
)

const (
	MethodMerge  = "MERGE"
	MethodSquash = "SQUASH"
	MethodRebase = "REBASE"
)

const (
	EventReviewRequested  = "ReviewRequestedEvent"
	EventMerged           = "MergedEvent"
	EventForcePushed      = "HeadRefForcePushedEvent"
	EventReadyForReview   = "ReadyForReviewEvent"
	EventConvertedToDraft = "ConvertToDraftEvent"
	EventLabeled          = "LabeledEvent"
	EventClosed           = "ClosedEvent"
	EventReopened         = "ReopenedEvent"
	EventBaseChanged      = "BaseRefChangedEvent"
	EventRenamed          = "RenamedTitleEvent"
	EventComment          = "IssueComment"
	EventAddedToStack     = "AddedToStackEvent"
	EventRemovedFromStack = "RemovedFromStackEvent"
)
