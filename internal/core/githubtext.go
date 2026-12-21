package core

import "strings"

type GitHubText struct {
	Params []string
	Why    string
}

var gitHubTexts = map[ApprovalKind]GitHubText{
	KindOpenPR:        {Params: []string{"body"}},
	KindShipReply:     {Params: []string{"reply.N.body"}},
	KindReply:         {Params: []string{"body"}},
	KindComment:       {Params: []string{"body"}},
	KindReview:        {Params: []string{"body", "comment.N.body"}},
	KindMergeOn:       {Why: "the commit written on main: the code host shows a commit's message as plain text, not Markdown"},
	KindRequestReview: {Why: "a review request names its reviewers and sends no text"},
	KindUpdatePR:      {Params: []string{GitParamBody}},
	KindUpdateIssue:   {Params: []string{"body"}},
	KindOpenIssue:     {Params: []string{"body"}},
	KindRunCI:         {Why: "a re-run or a cancel sends no text, and a workflow's inputs are plain values"},
	KindStarBento:     {Why: "a star sends no text"},
}

func GitHubTextOf(k ApprovalKind) (GitHubText, bool) {
	t, ok := gitHubTexts[k]
	return t, ok
}

func IsGitHubMarkdown(k ApprovalKind, key string) bool {
	t, ok := gitHubTexts[k]
	if !ok {
		return false
	}
	for _, p := range t.Params {
		if p == key {
			return true
		}
		if before, after, ok := strings.Cut(p, ".N."); ok {
			head, rest, found := strings.Cut(key, ".")
			if !found || head != before {
				continue
			}
			n, field, found := strings.Cut(rest, ".")
			if found && field == after && n != "" && strings.Trim(n, "0123456789") == "" {
				return true
			}
		}
	}
	return false
}

func (k PRActionKind) PostsMarkdown() (markdown, known bool) {
	switch k {
	case PRComment, PRReply, PRApprove, PRRequestChanges, PRSubmitComment, PRClose, PREdit:
		return true, true
	case PRMerge, PRAutoMerge:
		return false, true
	case PRResolve, PRStartReview, PRAutoMergeOff, PRUpdateBranch, PRReady, PRToDraft, PRRebaseStack, PRStackWith, PRUnstack, PRRequestReview, PRReopen:
		return false, true
	case PRRetarget:
		return false, true
	}
	return false, false
}
