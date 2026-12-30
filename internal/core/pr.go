package core

import (
	"fmt"
	"path"
	"path/filepath"
	"strings"
	"time"
)

type PRView struct {
	Number    int          `json:"number,omitempty"`
	Selected  string       `json:"selected,omitempty"`
	InDiff    bool         `json:"inDiff,omitempty"`
	Tab       PRWindowTab  `json:"tab,omitempty"`
	Other     int          `json:"other,omitempty"`
	Branch    BranchReview `json:"branch,omitzero"`
	Scope     CommitScope  `json:"scope,omitzero"`
	Commit    string       `json:"commit,omitempty"`
	NoSuggest bool         `json:"noSuggest,omitempty"`
	Suggested string       `json:"suggested,omitempty"`
	Had       string       `json:"had,omitempty"`
	Draft     *PRDraft     `json:"draft,omitempty"`
}

type CommitScope struct {
	From    string `json:"from,omitempty"`
	To      string `json:"to,omitempty"`
	Count   int    `json:"count,omitempty"`
	Remerge bool   `json:"remerge,omitempty"`
}

func (s CommitScope) All() bool { return s.To == "" }

func (s CommitScope) Range() string {
	if s.All() {
		return ""
	}
	if s.From == s.To+"^" {
		return shortSHA(s.To)
	}
	return shortSHA(s.From) + ".." + shortSHA(s.To)
}

type PRWindowTab string

const (
	TabAuto   PRWindowTab = ""
	TabList   PRWindowTab = "list"
	TabBranch PRWindowTab = "branch"
	TabPR     PRWindowTab = "pr"
	TabIssues PRWindowTab = "issues"
)

func (v PRView) Shows() PRWindowTab {
	switch v.Tab {
	case TabIssues:
		return TabIssues
	case TabPR, TabBranch:
		if v.Number > 0 {
			return TabPR
		}
	}
	return TabList
}

type BranchReview struct {
	Open      bool        `json:"open,omitempty"`
	Base      string      `json:"base,omitempty"`
	BaseLocal bool        `json:"baseLocal,omitempty"`
	Selected  string      `json:"selected,omitempty"`
	InDiff    bool        `json:"inDiff,omitempty"`
	Scope     CommitScope `json:"scope,omitzero"`
	Side      BranchSide  `json:"side,omitempty"`
	History   HistoryView `json:"history,omitzero"`
}

type BranchList string

const (
	BranchAll         BranchList = ""
	BranchCommitted   BranchList = "committed"
	BranchUncommitted BranchList = "uncommitted"
)

func (l BranchList) OnDisk() bool { return l != BranchCommitted }

func (b BranchReview) BaseBranch() string { return strings.TrimPrefix(b.Base, "origin/") }

const (
	BranchMarkPrefix = "branch:"
	AllMarkPrefix    = "all:"
)

type SetCommitScope struct {
	WorktreeID ID
	Branch     bool
	Scope      CommitScope
}

const PanePR PaneKind = "pr"

func PRTabTitle(number int, title string) string {
	title = strings.TrimSpace(title)
	if title == "" {
		return fmt.Sprintf("#%d", number)
	}
	return fmt.Sprintf("#%d %s", number, title)
}

func PRDiffTabPrefix(number int) string { return fmt.Sprintf("PR #%d: ", number) }

const BranchDiffTabPrefix = "Branch: "

type OpenPR struct {
	WorktreeID ID
	Number     int
	Title      string
	As         PRWindowTab
	Quiet      bool
	At         ID
	Background bool
}

type LeavePR struct{ WorktreeID ID }

type SetPRTab struct {
	WorktreeID ID
	Tab        PRWindowTab
}

type OpenBranchReview struct{ WorktreeID ID }

type SetBranchBase struct {
	WorktreeID ID
	Base       string
	Local      bool
}

type SelectBranchFile struct {
	WorktreeID ID
	Path       string
	Open       bool
	Browse     bool
}

type SelectPRFile struct {
	WorktreeID ID
	Path       string
	Open       bool
	Browse     bool
}

type RefreshPRs struct {
	WorktreeID ID
	Number     int
}

type PRActionKind string

const (
	PRComment        PRActionKind = "comment"
	PRReply          PRActionKind = "reply"
	PRResolve        PRActionKind = "resolve"
	PRApprove        PRActionKind = "approve"
	PRRequestChanges PRActionKind = "requestChanges"
	PRSubmitComment  PRActionKind = "submitReview"
	PRStartReview    PRActionKind = "startReview"
	PRMerge          PRActionKind = "merge"
	PRAutoMerge      PRActionKind = "autoMerge"
	PRAutoMergeOff   PRActionKind = "autoMergeOff"
	PRUpdateBranch   PRActionKind = "updateBranch"
	PRReady          PRActionKind = "ready"
	PRToDraft        PRActionKind = "toDraft"
	PRRebaseStack    PRActionKind = "rebaseStack"
	PRStackWith      PRActionKind = "stackWith"
	PRUnstack        PRActionKind = "unstack"
	PRRequestReview  PRActionKind = "requestReview"
	PRClose          PRActionKind = "close"
	PRReopen         PRActionKind = "reopen"
	PREdit           PRActionKind = "edit"
)

const PRCloseUndoFor = 10 * time.Second

type PRChange struct {
	Title, Body, Base *string
}

func (c PRChange) Empty() bool { return c.Title == nil && c.Body == nil && c.Base == nil }

type PRAction struct {
	WorktreeID ID
	Repo       string
	Number     int
	Kind       PRActionKind
	ThreadID   string
	Body       string
	Path       string
	Line       int
	StartLine  int
	Side       ThreadSide
	Method     string
	Resolved   bool
	Pending    bool
	Parent     int
	Title      string
	Head       string
	Reviewers  []string
	Files      []PostedFile
	Change     PRChange
}

type PostedFile struct {
	Name, Path string
}

type CreatePR struct {
	WorktreeID  ID
	Base        string
	Title       string
	Body        string
	Draft       bool
	Reviewers   []string
	Push        bool
	StackOn     int
	Attachments []string
	Head        string
	HeadRepoID  string
}

type CancelCreatePR struct{ WorktreeID ID }

const PRCreateCancelled = "cancelled"

type GitHubLogin struct{}
type GitHubLogout struct{}

const GitHubSignInLabel = "Sign In to GitHub…"

type SetPRSort struct{ Sort ChangesSort }
type SetPRHideReviewed struct{ On bool }
type SetPRHideGenerated struct{ On bool }
type SetPRHideIdentical struct{ On bool }
type SetPRTree struct{ On bool }

type SetFilesHideUnchanged struct{ On bool }

type SetChangedLinesShown struct{ Shown bool }

type SetCommitsShown struct{ Shown bool }

func (OpenPR) isCommand()                {}
func (LeavePR) isCommand()               {}
func (SetPRTab) isCommand()              {}
func (OpenBranchReview) isCommand()      {}
func (SetBranchBase) isCommand()         {}
func (SelectBranchFile) isCommand()      {}
func (SelectPRFile) isCommand()          {}
func (SetCommitScope) isCommand()        {}
func (RefreshPRs) isCommand()            {}
func (PRAction) isCommand()              {}
func (CreatePR) isCommand()              {}
func (CancelCreatePR) isCommand()        {}
func (GitHubLogin) isCommand()           {}
func (GitHubLogout) isCommand()          {}
func (SetPRSort) isCommand()             {}
func (SetPRHideReviewed) isCommand()     {}
func (SetPRHideGenerated) isCommand()    {}
func (SetPRHideIdentical) isCommand()    {}
func (SetPRTree) isCommand()             {}
func (SetFilesHideUnchanged) isCommand() {}

func (SetChangedLinesShown) isCommand() {}
func (SetCommitsShown) isCommand()      {}

type PROpened struct {
	WorktreeID ID
	Number     int
}

type PRChanged struct{ WorktreeID ID }

type PRRefreshRequested struct {
	WorktreeID ID
	Number     int
}

type PRActionRequested struct{ Action PRAction }

type PRCreateRequested struct{ Create CreatePR }
type PRCreateCancelRequested struct{ WorktreeID ID }

type GitHubLoginRequested struct{}
type GitHubLogoutRequested struct{}

type BranchReviewRequested struct{ WorktreeID ID }

func (PROpened) isEvent()                {}
func (PRChanged) isEvent()               {}
func (PRRefreshRequested) isEvent()      {}
func (PRActionRequested) isEvent()       {}
func (PRCreateRequested) isEvent()       {}
func (PRCreateCancelRequested) isEvent() {}
func (GitHubLoginRequested) isEvent()    {}
func (GitHubLogoutRequested) isEvent()   {}
func (BranchReviewRequested) isEvent()   {}

func (a *applier) applyPR(cmd Command) error {
	switch c := cmd.(type) {
	case OpenPR:
		sp, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		if c.Number <= 0 {
			return ValidationError{"no pull request number"}
		}
		if wt.PR.Number != c.Number {
			wt.PR.Number, wt.PR.Selected, wt.PR.InDiff, wt.PR.Scope, wt.PR.Commit = c.Number, "", false, CommitScope{}, ""
			a.retitleDiffTab(wt)
		}
		switch c.As {
		case TabPR, TabBranch, TabAuto:
			wt.PR.Tab, wt.PR.Other = TabPR, 0
		default:
			return ValidationError{"unknown tab " + string(c.As)}
		}
		a.emit(PRChanged{wt.ID})
		a.emit(PROpened{WorktreeID: wt.ID, Number: c.Number})
		if c.Quiet {
			return nil
		}
		tab := prTabOf(wt)
		if c.Background {
			a.openPRBehind(sp, wt, tab, c)
			return nil
		}
		if tab == nil {
			t := Tab{ID: a.s.newID("tab"), Title: PRTabTitle(c.Number, c.Title)}
			a.addTab(a.s.homeOf(wt), t, PanePR, "", "")
			if t2 := prTabOf(wt); t2 != nil {
				t2.only().PR = c.Number
			}
			a.atThread(t.ID, c.At, false)
			return nil
		}
		here := a.atPlaceOf(tab.ID) && tab.only().PR == c.Number
		if tab.only().PR != c.Number || !tab.Renamed {
			tab.only().PR = c.Number
			tab.Renamed = false
			tab.Title = PRTabTitle(c.Number, c.Title)
			a.emit(Renamed{tab.ID})
		}
		a.setSelection(sp.ID, wt.ID, tab.ID)
		a.atThread(tab.ID, c.At, here)
		return nil
	case LeavePR:
		_, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		wt.PR = PRView{Tab: TabList, Branch: wt.PR.Branch}
		a.retitleDiffTab(wt)
		a.notePRTab(wt)
		a.emit(PRChanged{wt.ID})
		return nil
	case SetPRTab:
		_, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		switch c.Tab {
		case TabList, TabBranch, TabPR, TabIssues:
		default:
			return ValidationError{"unknown tab " + string(c.Tab)}
		}
		wt.PR.Tab = c.Tab
		a.notePRTab(wt)
		a.emit(PRChanged{wt.ID})
		return nil
	case OpenBranchReview:
		_, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		wt.PR.Branch.Open = true
		a.emit(PRChanged{wt.ID})
		a.emit(BranchReviewRequested{wt.ID})
		return nil
	case SetBranchBase:
		_, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		wt.PR.Branch.Base, wt.PR.Branch.BaseLocal = strings.TrimSpace(c.Base), c.Local
		a.emit(PRChanged{wt.ID})
		a.emit(BranchReviewRequested{wt.ID})
		return nil
	case SelectBranchFile:
		sp, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		p := strings.TrimSpace(c.Path)
		if p == "" {
			return ValidationError{"no file selected"}
		}
		wt.PR.Branch.Selected, wt.PR.Branch.InDiff, wt.PR.InDiff, wt.PR.Branch.History.InDiff = p, true, false, false
		wt.PR.Branch.Open = true
		a.emit(PRChanged{wt.ID})
		return a.showDiffTab(sp, wt, BranchDiffTabPrefix+path.Base(p), c.Open, c.Browse)
	case SetCommitScope:
		_, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		if c.Branch {
			wt.PR.Branch.Scope = c.Scope
		} else {
			wt.PR.Scope = c.Scope
		}
		a.emit(PRChanged{wt.ID})
		return nil
	case SelectPRFile:
		sp, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		if wt.PR.Number == 0 {
			return ValidationError{"no pull request open"}
		}
		p := strings.TrimSpace(c.Path)
		if p == "" {
			return ValidationError{"no file selected"}
		}
		wt.PR.Selected, wt.PR.InDiff, wt.PR.Branch.InDiff, wt.PR.Branch.History.InDiff = p, true, false, false
		a.emit(PRChanged{wt.ID})
		tab := diffTabOf(wt)
		if tab == nil {
			if !c.Open {
				return nil
			}
			t := Tab{ID: a.s.newID("tab"), Title: PRDiffTabPrefix(wt.PR.Number) + path.Base(p)}
			a.addTab(a.s.homeOf(wt), t, PaneDiff, "", "")
			return nil
		}
		a.retitleDiffTab(wt)
		if c.Open {
			a.selectPlace(sp.ID, wt.ID, tab.ID, c.Browse)
		}
		return nil
	case RefreshPRs:
		if _, wt := a.s.worktree(c.WorktreeID); wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		a.emit(PRRefreshRequested{WorktreeID: c.WorktreeID, Number: c.Number})
		return nil
	case CIAction:
		return a.applyCI(c)
	case IssueAction, IssueCreate:
		return a.applyIssue(c)
	case PRAction:
		if _, wt := a.s.worktree(c.WorktreeID); wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		if c.Number <= 0 {
			return ValidationError{"no pull request number"}
		}
		switch c.Kind {
		case PRComment, PRReply:
			if strings.TrimSpace(c.Body) == "" {
				return ValidationError{"comment must not be empty"}
			}
			if c.Kind == PRReply && c.ThreadID == "" {
				return ValidationError{"no thread to reply to"}
			}
		case PRResolve:
			if c.ThreadID == "" {
				return ValidationError{"no thread to resolve"}
			}
		case PRRequestChanges:
			if strings.TrimSpace(c.Body) == "" {
				return ValidationError{"say what should change"}
			}
		case PRMerge, PRAutoMerge:
			if c.Method == "" {
				return ValidationError{"no merge method"}
			}
		case PRStackWith:
			if c.Parent <= 0 || c.Parent == c.Number {
				return ValidationError{"no pull request to stack on"}
			}
		case PRRequestReview:
			if len(c.Reviewers) == 0 {
				return ValidationError{"no reviewer to ask"}
			}
		case PREdit:
			switch ch := c.Change; {
			case ch.Empty():
				return ValidationError{"nothing to change"}
			case ch.Title != nil && strings.TrimSpace(*ch.Title) == "":
				return ValidationError{"title must not be empty"}
			case ch.Base != nil && strings.TrimSpace(*ch.Base) == "":
				return ValidationError{"base branch must not be empty"}
			}
		case PRApprove, PRSubmitComment, PRStartReview, PRReady, PRToDraft, PRRebaseStack, PRUnstack, PRAutoMergeOff, PRUpdateBranch, PRClose, PRReopen:
		default:
			return ValidationError{"unknown pull request action"}
		}
		a.emit(PRActionRequested{Action: c})
		return nil
	case CreatePR:
		if _, wt := a.s.worktree(c.WorktreeID); wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		if strings.TrimSpace(c.Title) == "" {
			return ValidationError{"title must not be empty"}
		}
		if strings.TrimSpace(c.Base) == "" {
			return ValidationError{"base branch must not be empty"}
		}
		a.emit(PRCreateRequested{Create: c})
		return nil
	case CancelCreatePR:
		if _, wt := a.s.worktree(c.WorktreeID); wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		a.emit(PRCreateCancelRequested{WorktreeID: c.WorktreeID})
		return nil
	case GitHubLogin:
		a.emit(GitHubLoginRequested{})
		return nil
	case GitHubLogout:
		a.emit(GitHubLogoutRequested{})
		return nil
	case SetPRSort:
		a.s.Settings.PRSort = c.Sort
		a.emit(SettingsChanged{})
		return nil
	case SetPRHideReviewed:
		a.s.Settings.PRShowReviewed = !c.On
		a.emit(SettingsChanged{})
		return nil
	case SetPRHideGenerated:
		a.s.Settings.PRShowGenerated = !c.On
		a.emit(SettingsChanged{})
		return nil
	case SetPRHideIdentical:
		a.s.Settings.PRShowIdentical = !c.On
		a.emit(SettingsChanged{})
		return nil
	case SetPRTree:
		a.s.Settings.PRTree = c.On
		a.emit(SettingsChanged{})
		return nil
	case SetFilesHideUnchanged:
		a.s.Settings.FilesHideUnchanged = c.On
		a.emit(SettingsChanged{})
		return nil
	case SetChangedLinesShown:
		a.s.Settings.ChangedLinesShown = c.Shown
		a.emit(SettingsChanged{})
		return nil
	case SetCommitsShown:
		a.s.Settings.CommitsShown = c.Shown
		a.emit(SettingsChanged{})
		return nil
	}
	return ErrUnknownCommand
}

func (a *applier) retitleDiffTab(wt *Worktree) {
	tab := diffTabOf(wt)
	if tab == nil || tab.Renamed {
		return
	}
	title := ""
	switch {
	case wt.PR.Branch.History.InDiff && wt.PR.Branch.History.DiffPath != "":
		title = WindowCommitDiffTitle(wt.PR.Branch.History.DiffOID, wt.PR.Branch.History.DiffPath)
	case wt.PR.Branch.InDiff && wt.PR.Branch.Selected != "":
		title = BranchDiffTabPrefix + path.Base(wt.PR.Branch.Selected)
	case wt.PR.InDiff && wt.PR.Number > 0 && wt.PR.Selected != "":
		title = PRDiffTabPrefix(wt.PR.Number) + path.Base(wt.PR.Selected)
	case wt.Changes.Selected != "":
		title = DiffTabPrefix + path.Base(wt.Changes.Selected)
	default:
		title = strings.TrimSuffix(DiffTabPrefix, ": ")
	}
	if title != "" && title != tab.Title {
		tab.Title = title
		a.emit(Renamed{tab.ID})
	}
}

func (a *applier) showDiffTab(sp *Space, wt *Worktree, title string, open, browse bool) error {
	tab := diffTabOf(wt)
	if tab == nil {
		if !open {
			return nil
		}
		a.addTab(a.s.homeOf(wt), Tab{ID: a.s.newID("tab"), Title: title}, PaneDiff, "", "")
		return nil
	}
	a.retitleDiffTab(wt)
	if open {
		a.selectPlace(sp.ID, wt.ID, tab.ID, browse)
	}
	return nil
}

func prTabOf(wt *Worktree) *Tab {
	for i := range wt.Tabs {
		t := &wt.Tabs[i]
		if t.Kind() == PanePR {
			return t
		}
	}
	return nil
}

func (s *State) PRTab(worktreeID ID) (Tab, bool) {
	_, wt := s.worktree(worktreeID)
	if wt == nil {
		return Tab{}, false
	}
	if t := prTabOf(wt); t != nil {
		return *t, true
	}
	return Tab{}, false
}

func (a *applier) atThread(tabID, at ID, here bool) {
	if at == "" {
		return
	}
	if here {
		_ = a.navJump(NavJump{TabID: tabID, Anchor: at})
		return
	}
	if a.atPlaceOf(tabID) {
		a.s.Nav.Places[a.s.Nav.Cursor].Anchor = at
	}
}

func PastedName(path string, fromClipboard bool, taken func(string) bool) string {
	ext := strings.ToLower(filepath.Ext(path))
	base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	for n := 1; ; n++ {
		name := base + ext
		switch {
		case fromClipboard:
			name = fmt.Sprintf("pasted-%d%s", n, ext)
		case n > 1:
			name = fmt.Sprintf("%s-%d%s", base, n, ext)
		}
		if !taken(name) {
			return name
		}
	}
}

func (a *applier) openPRBehind(sp *Space, wt *Worktree, tab *Tab, c OpenPR) {
	if tab == nil {
		id := a.s.newID("tab")
		a.insertTab(a.s.homeOf(wt), Tab{ID: id, Title: PRTabTitle(c.Number, c.Title)}, PanePR, "", "", "", -1, nil)
		t := prTabOf(wt)
		t.only().PR = c.Number
		t.only().Unseen = true
		if wt.ActiveTabID == "" {
			a.setSelectionIfActive(sp.ID, wt.ID, id)
		}
		return
	}
	if tab.only().PR != c.Number || !tab.Renamed {
		tab.only().PR = c.Number
		tab.Renamed = false
		tab.Title = PRTabTitle(c.Number, c.Title)
		a.emit(Renamed{tab.ID})
	}
	if tab.ID != a.s.visibleTab() {
		tab.only().Unseen = true
		a.emit(PaneChanged{tab.only().ID})
	}
}
