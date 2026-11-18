package uiview

import "github.com/ThreeDotsLabs/bento/internal/core"

type GithubDrafts struct {
	Reviews map[core.PRKey]ReviewDraft
	Prs     map[PrTextKey]PrText
}

type ReviewDraft struct {
	Text string
	Kind core.PRActionKind
}
