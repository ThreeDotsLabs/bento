package uiview

import "github.com/ThreeDotsLabs/bento/internal/core"

type StopView struct {
	Row         core.ApprovalItem
	N           int
	Words       string
	Why         string
	Retry, Skip bool
	SkipLabel   string
}
