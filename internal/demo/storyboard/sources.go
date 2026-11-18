package storyboard

import (
	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/github"
	"github.com/ThreeDotsLabs/bento/internal/review"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type pulls struct{ s *Stage }

func (p pulls) GitHubAuth() github.AuthState {
	return github.AuthState{Checked: true, LoggedIn: true, Login: "you", Source: github.SourceGH}
}

func (pulls) CancelLogin() {}

func (p pulls) PullRequests(core.ID) (github.PRList, bool) {
	return github.PRList{Repo: github.Repo{Host: "github.com", Owner: "acme", Name: "shop"}, PRs: p.s.PRs, Viewer: "you", ReadAt: p.s.Now}, true
}

func (pulls) MergedPRs(core.ID) ([]github.PR, string, bool) { return nil, "", true }

func (p pulls) PRForBranch(wt core.ID) (github.PR, bool) {
	w, ok := p.s.State.Worktree(wt)
	if !ok {
		return github.PR{}, false
	}
	for _, pr := range p.s.PRs {
		if pr.HeadRef == w.Branch {
			return pr, true
		}
	}
	return github.PR{}, false
}

func (p pulls) PRDetail(_ core.ID, n int) (github.Detail, bool) {
	if d, ok := p.s.Details[n]; ok {
		return d, true
	}
	for _, pr := range p.s.PRs {
		if pr.Number == n {
			return github.Detail{PR: pr, Viewer: "you"}, true
		}
	}
	return github.Detail{}, false
}

func (pulls) PRDetailError(core.ID, int) string { return "" }

func (p pulls) PRDetailRead(core.ID, int) github.DetailRead { return github.DetailRead{At: p.s.Now} }

func (p pulls) PRChanges(_ core.ID, n int) (gitdiff.Changes, bool) {
	return gitdiff.Changes{Files: p.s.Changes[prKey(n)]}, true
}

func (p pulls) PRDiff(_ core.ID, _ int, path string) (gitdiff.FileDiff, bool) {
	return p.s.Diffs[path], true
}

func (pulls) PRInsights(core.ID, int) (review.Insights, bool) { return review.Insights{}, true }

func (pulls) CreatePRDefaults(core.ID) (github.CreatePRInfo, bool) {
	return github.CreatePRInfo{}, false
}

func (pulls) PRWant(core.ID) (core.PRWant, bool) { return core.PRWant{}, false }

func (pulls) Attachments(core.ID, []string) ([]github.AttachmentFile, bool) { return nil, true }

func (pulls) AttachmentPicture(core.ID, string) (uiview.AttachmentPicture, bool) {
	return uiview.AttachmentPicture{}, false
}

func (pulls) AttachmentPath(_ core.ID, p string) (string, bool) { return p, true }

func (pulls) PasteAttachment(then func([]string, bool, string)) { then(nil, false, "") }

func (pulls) CreatePRSteps(core.ID) []core.ProgressStep { return nil }

func (pulls) CreatePRStoppable(core.ID) bool { return false }

func (pulls) OpenURL(string) {}

func prKey(n int) string { return "#" + itoa(n) }

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}

type changes struct{ s *Stage }

func (c changes) Changes(wt core.ID) (gitdiff.Changes, bool) {
	w, ok := c.s.State.Worktree(wt)
	if !ok {
		return gitdiff.Changes{}, true
	}
	return gitdiff.Changes{Files: c.s.Changes[w.Branch]}, true
}

func (c changes) Diff(_ core.ID, path string) (gitdiff.FileDiff, bool) {
	if d, ok := c.s.Diffs[path]; ok {
		return d, true
	}
	return gitdiff.FileDiff{Path: path}, true
}

func (changes) HeadMessage(core.ID) string { return "" }

func (changes) Insights(core.ID) (review.Insights, bool) { return review.Insights{}, true }

type conciergeSource struct{ s *Stage }

func (c conciergeSource) Concierge() concierge.Status { return c.s.Concierge }

func (conciergeSource) ConciergeLine(core.ConciergeSettings) string { return "claude" }

type branches struct{ s *Stage }

func (b branches) BranchInfo(wt core.ID) (gitdiff.BranchInfo, bool) {
	w, ok := b.s.State.Worktree(wt)
	if !ok {
		return gitdiff.BranchInfo{}, false
	}
	if w.Branch == "main" {
		return gitdiff.BranchInfo{Branch: "main", Base: "main", Default: "main", IsBase: true, Pushed: true, OnRemote: true}, true
	}
	files := b.s.Changes[w.Branch]
	return gitdiff.BranchInfo{Branch: w.Branch, Base: "main", Default: "main", Commits: 1, Files: len(files), Pushed: true, OnRemote: true}, true
}

func (b branches) BranchChanges(wt core.ID) (gitdiff.Changes, bool) { return changes(b).Changes(wt) }

func (b branches) BranchDiff(wt core.ID, path string) (gitdiff.FileDiff, bool) {
	return changes(b).Diff(wt, path)
}

func (branches) BranchInsights(core.ID) (review.Insights, bool) { return review.Insights{}, true }

func (branches) BranchBases(core.ID) []string { return []string{"main"} }
