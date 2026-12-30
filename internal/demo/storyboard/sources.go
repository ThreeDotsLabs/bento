package storyboard

import (
	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/review"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type pulls struct{ s *Stage }

func (p pulls) GitHubAuth() forge.AuthState {
	return forge.AuthState{Checked: true, LoggedIn: true, Login: "you", Source: forge.SourceGH}
}

func (pulls) CancelLogin()    {}
func (pulls) LoginShown(bool) {}

func (p pulls) PullRequests(core.ID) (forge.PRList, bool) {
	return forge.PRList{Repo: forge.Repo{Host: "github.com", Owner: "acme", Name: "shop"}, PRs: p.s.PRs, Viewer: "you", ReadAt: p.s.Now}, true
}

func (pulls) MergedPRs(core.ID) ([]forge.PR, string, bool) { return nil, "", true }

func (p pulls) PRForBranch(wt core.ID) (forge.PR, bool) {
	w, ok := p.s.State.Worktree(wt)
	if !ok {
		return forge.PR{}, false
	}
	for _, pr := range p.s.PRs {
		if pr.HeadRef == w.Branch {
			return pr, true
		}
	}
	return forge.PR{}, false
}

func (p pulls) PRDetail(_ core.ID, n int) (forge.Detail, bool) {
	if d, ok := p.s.Details[n]; ok {
		return d, true
	}
	for _, pr := range p.s.PRs {
		if pr.Number == n {
			return forge.Detail{PR: pr, Viewer: "you"}, true
		}
	}
	return forge.Detail{}, false
}

func (pulls) PRDetailError(core.ID, int) string { return "" }

func (pulls) PRChangesError(core.ID, int) string { return "" }
func (pulls) BaseCompare(core.ID, int, string) (forge.Comparison, string) {
	return forge.Comparison{Ahead: 14}, ""
}
func (pulls) DispatchWorkflows(core.ID, string) ([]forge.Workflow, string) { return nil, "" }
func (pulls) Issues(core.ID, forge.IssueState) (forge.IssueList, string) {
	return forge.IssueList{Enabled: true}, ""
}
func (p pulls) KnownPullRequests(wt core.ID) (forge.PRList, bool) { return p.PullRequests(wt) }
func (p pulls) KnownIssues(wt core.ID, state forge.IssueState) (forge.IssueList, string) {
	return p.Issues(wt, state)
}
func (pulls) RefreshIssues(core.ID)         {}
func (pulls) ReadNumber(core.ID, int, bool) {}
func (pulls) Numbered(core.ID, int, bool) (forge.NumberRead, bool) {
	return forge.NumberRead{}, false
}
func (pulls) RepoChoices(string) (forge.RepoChoices, string) { return forge.RepoChoices{}, "" }

func (p pulls) PRDetailRead(core.ID, int) forge.DetailRead { return forge.DetailRead{At: p.s.Now} }

func (p pulls) PRChanges(_ core.ID, n int) (gitdiff.Changes, bool) {
	return gitdiff.Changes{Files: p.s.Changes[prKey(n)]}, true
}

func (p pulls) PRDiff(_ core.ID, _ int, path string) (gitdiff.FileDiff, bool) {
	return p.s.Diffs[path], true
}

func (pulls) PRInsights(core.ID, int) (review.Insights, bool) { return review.Insights{}, true }

func (pulls) CreatePRDefaults(core.ID) (forge.CreatePRInfo, bool) {
	return forge.CreatePRInfo{}, false
}

func (pulls) PRWant(core.ID) (core.PRWant, bool) { return core.PRWant{}, false }

func (pulls) Attachments(core.ID, []string) ([]forge.AttachmentFile, bool) { return nil, true }

func (pulls) AttachmentPicture(core.ID, string) (uiview.AttachmentPicture, bool) {
	return uiview.AttachmentPicture{}, false
}

func (pulls) AttachmentPath(_ core.ID, p string) (string, bool) { return p, true }

func (pulls) PasteAttachment(string, func([]string, bool, string), func()) {}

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
	files := b.s.Changes[w.Branch]
	t := gitdiff.Changes{Files: files}.Tally()
	if w.Branch == "main" {
		return gitdiff.BranchInfo{Branch: "main", Base: "main", Default: "main", IsBase: true, Pushed: true, OnRemote: true, All: &t, Uncommitted: &t}, true
	}
	return gitdiff.BranchInfo{Branch: w.Branch, Base: "main", Default: "main", Commits: 1, Files: len(files), Pushed: true, OnRemote: true, All: &t, Uncommitted: &t}, true
}

func (b branches) BranchChanges(wt core.ID, _ core.BranchList) (gitdiff.Changes, bool) {
	return changes(b).Changes(wt)
}

func (b branches) BranchDiff(wt core.ID, _ core.BranchList, path string) (gitdiff.FileDiff, bool) {
	return changes(b).Diff(wt, path)
}

func (branches) BranchInsights(core.ID, core.BranchList) (review.Insights, bool) {
	return review.Insights{}, true
}

func (branches) BranchBases(core.ID) []string { return []string{"main"} }

func (_ pulls) Host(core.ID) forge.HostView       { return forge.GitHubView }
func (_ pulls) GitLabSignIns() []forge.HostSignIn { return nil }
func (_ pulls) HostState(core.ID) forge.HostState { return forge.HostState{} }
func (_ pulls) CodeHosts() []forge.CodeHost       { return nil }
func (_ pulls) RetryHostProbe(string)             {}
func (_ pulls) ForgetCodeHost(string)             {}
func (_ pulls) GitLabAdd() forge.GitLabAdd        { return forge.GitLabAdd{} }
func (_ pulls) SignInWithToken(string, string)    {}
func (_ pulls) SignOutHost(string)                {}
func (_ pulls) SignInWithGlab(string)             {}
func (_ pulls) StopGlabSignIn(string)             {}
func (_ pulls) GitLabTokenStore() string          { return "Keychain" }

func (_ pulls) GitLabView() forge.HostView { return forge.HostView{Words: forge.Words{Site: "GitLab"}} }
