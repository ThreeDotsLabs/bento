package core

import (
	"fmt"
	"path"
	"slices"
	"strings"
	"time"
)

type Changes struct {
	Unticked      []string            `json:"unticked,omitempty"`
	LeftOut       []string            `json:"leftOut,omitempty"`
	Included      []string            `json:"tickedUntracked,omitempty"`
	UntickedHunks map[string][]string `json:"untickedHunks,omitempty"`
	Selected      string              `json:"selected,omitempty"`
	Message       string              `json:"message,omitempty"`
	Amend         bool                `json:"amend,omitempty"`
	Run           *NoticeProgress     `json:"-"`

	Pinned          []PinnedFile `json:"pinned,omitempty"`
	From            ID           `json:"from,omitempty"`
	By              string       `json:"by,omitempty"`
	ProposedMessage string       `json:"proposedMessage,omitempty"`
	UserPinned      bool         `json:"userPinned,omitempty"`
	Offer           *DraftOffer  `json:"offer,omitempty"`
	NotSecrets      []string     `json:"notSecrets,omitempty"`
}

type ChangesSort string

const (
	ChangesByPath       ChangesSort = "path"
	ChangesByImportance ChangesSort = "importance"
)

func (c Changes) Ticked(p string, leftOut bool) bool {
	if c.Pinned != nil {
		_, pinned := c.Pin(p)
		return pinned && !hasPath(c.Unticked, p)
	}
	return !leftOut && !hasPath(c.Unticked, p)
}

func (c Changes) Shelved(p string, held bool) bool {
	switch {
	case hasPath(c.LeftOut, p):
		return true
	case hasPath(c.Included, p):
		return false
	}
	return held
}

func (c Changes) LeftByYou(p string) bool { return hasPath(c.LeftOut, p) }

func SelectedFile(sel string) bool {
	if sel == "" {
		return false
	}
	for _, prefix := range []string{"group:", "dir:", "tier:", "tierdir:", "generated:"} {
		if strings.HasPrefix(sel, prefix) {
			return false
		}
	}
	return true
}

func (c *Changes) include(paths []string) {
	if len(paths) == 0 {
		return
	}
	c.LeftOut = removeAll(c.LeftOut, paths)
	c.Included = addAll(c.Included, paths)
	c.Unticked = removeAll(c.Unticked, paths)
}

func (c Changes) HunkTicked(p, hunkID string) bool {
	return !slices.Contains(c.UntickedHunks[p], hunkID)
}

const PaneDiff PaneKind = "diff"

const DiffTabPrefix = "Changes: "

type SelectChange struct {
	WorktreeID ID
	Path       string
	Open       bool
	Browse     bool
}

type TickChanges struct {
	WorktreeID ID
	Paths      []string
	LeftOut    []string
	On         bool
}

type SetLeftOut struct {
	WorktreeID ID
	Paths      []string
	Out        bool
}

const LeftOutUndoFor = 10 * time.Second

type TickHunk struct {
	WorktreeID ID
	Path       string
	HunkID     string
	On         bool
}

type SetCommitMessage struct {
	WorktreeID ID
	Message    string
	Amend      bool
}

type RequestCommit struct {
	WorktreeID ID
	Push       bool
}

type ClearCommitDraft struct {
	WorktreeID ID
	LeftOut    []string
}

type RequestPush struct{ WorktreeID ID }

type RefreshChanges struct{ WorktreeID ID }

type ChangesAction struct {
	WorktreeID      ID
	Action          ChangesActionKind
	Paths           []string
	DeleteUntracked bool
}

type PasteFiles struct {
	WorktreeID ID
	Dir        string
	Sources    []string
	Mode       PasteMode
	Move       bool
}

type PasteMode string

const (
	PasteAsk       PasteMode = ""
	PasteKeepBoth  PasteMode = "keepBoth"
	PasteReplace   PasteMode = "replace"
	PasteDuplicate PasteMode = "duplicate"
)

type ChangesActionKind string

const (
	ActionRollback ChangesActionKind = "rollback"
	ActionTrack    ChangesActionKind = "track"
	ActionUntrack  ChangesActionKind = "untrack"
	ActionIgnore   ChangesActionKind = "ignore"
	ActionExclude  ChangesActionKind = "exclude"
)

type SetChangesView struct{ Staged bool }
type SetChangesSort struct{ Sort ChangesSort }
type SetChangesPreview struct{ On bool }
type SetHideReviewed struct{ On bool }
type SetHideGenerated struct{ On bool }
type SetHideIdentical struct{ On bool }

type TreeHide struct{ Reviewed, Generated, Identical bool }

func (h TreeHide) Kinds() int {
	n := 0
	if h.Reviewed {
		n++
	}
	if h.Generated {
		n++
	}
	if h.Identical {
		n++
	}
	return n
}

func (s Settings) ChangesHide() TreeHide {
	return TreeHide{Reviewed: !s.ChangesShowReviewed, Generated: !s.ChangesShowGenerated, Identical: !s.ChangesShowIdentical}
}

func (s Settings) PRHide() TreeHide {
	return TreeHide{Reviewed: !s.PRShowReviewed, Generated: !s.PRShowGenerated, Identical: !s.PRShowIdentical}
}

type SetCommitFormHidden struct{ Hidden bool }

type MarkReviewed struct {
	WorktreeID ID
	Path       string
	Hash       string
	On         bool
	Hunks      []string
	Content    string
}

type SetMarks struct {
	WorktreeID ID
	Paths      []string
	Marks      []ReviewMark
}

type UserEditedFile struct {
	WorktreeID ID
	Path       string
}

type ForgetUserEdits struct {
	WorktreeID ID
	Paths      []string
}

const MaxUserEdited = 200

func ChangedByOf(wt Worktree, agentEdited func(string) bool, p string) ChangedBy {
	you := slices.Contains(wt.UserEdited, p)
	agent := agentEdited != nil && agentEdited(p)
	switch {
	case you && agent:
		return ChangedByBoth
	case you:
		return ChangedByYou
	case agent:
		return ChangedByAgent
	}
	return ChangedByUnknown
}

func (UserEditedFile) isCommand()      {}
func (ForgetUserEdits) isCommand()     {}
func (SetMarks) isCommand()            {}
func (SelectChange) isCommand()        {}
func (TickChanges) isCommand()         {}
func (SetLeftOut) isCommand()          {}
func (TickHunk) isCommand()            {}
func (SetCommitMessage) isCommand()    {}
func (RequestCommit) isCommand()       {}
func (ClearCommitDraft) isCommand()    {}
func (RequestPush) isCommand()         {}
func (RefreshChanges) isCommand()      {}
func (ChangesAction) isCommand()       {}
func (PasteFiles) isCommand()          {}
func (SetChangesView) isCommand()      {}
func (SetChangesSort) isCommand()      {}
func (SetChangesPreview) isCommand()   {}
func (SetHideReviewed) isCommand()     {}
func (SetHideGenerated) isCommand()    {}
func (SetHideIdentical) isCommand()    {}
func (SetCommitFormHidden) isCommand() {}
func (MarkReviewed) isCommand()        {}

type CommitRequested struct {
	WorktreeID ID
	Message    string
	Amend      bool
	Push       bool
}

type PushRequested struct{ WorktreeID ID }

type ChangesRefreshRequested struct{ WorktreeID ID }

type ChangesActionRequested struct {
	WorktreeID      ID
	Action          ChangesActionKind
	Paths           []string
	DeleteUntracked bool
}

type PasteFilesRequested struct {
	WorktreeID ID
	Dir        string
	Sources    []string
	Mode       PasteMode
	Move       bool
}

type ChangesChanged struct{ WorktreeID ID }

func (CommitRequested) isEvent()         {}
func (PushRequested) isEvent()           {}
func (ChangesRefreshRequested) isEvent() {}
func (ChangesActionRequested) isEvent()  {}
func (PasteFilesRequested) isEvent()     {}
func (ChangesChanged) isEvent()          {}

const CommitMessageHistory = 20

func (a *applier) applyChanges(cmd Command) error {
	switch c := cmd.(type) {
	case UserEditedFile:
		_, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		p := strings.TrimPrefix(strings.TrimSpace(c.Path), "./")
		if p == "" {
			return ValidationError{"no file"}
		}
		if i := slices.Index(wt.UserEdited, p); i >= 0 && i == len(wt.UserEdited)-1 {
			return nil
		}
		wt.UserEdited = append(remove(wt.UserEdited, p), p)
		if n := len(wt.UserEdited); n > MaxUserEdited {
			wt.UserEdited = slices.Clone(wt.UserEdited[n-MaxUserEdited:])
		}
		a.emit(ChangesChanged{wt.ID})
		return nil
	case AgentCommitted:
		return a.agentCommitted(c)
	case ForgetUserEdits:
		_, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		n := len(wt.UserEdited)
		wt.UserEdited = slices.DeleteFunc(wt.UserEdited, func(p string) bool { return slices.Contains(c.Paths, p) })
		if len(wt.UserEdited) == 0 {
			wt.UserEdited = nil
		}
		if len(wt.UserEdited) != n {
			a.emit(ChangesChanged{wt.ID})
		}
		return nil
	case SelectChange:
		sp, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		p := strings.TrimSpace(c.Path)
		if p == "" {
			return ValidationError{"no file selected"}
		}
		wt.Changes.Selected = p
		wt.PR.InDiff, wt.PR.Branch.InDiff, wt.PR.Branch.History.InDiff = false, false, false
		a.emit(ChangesChanged{wt.ID})
		tab := diffTabOf(wt)
		if tab == nil {
			if !c.Open {
				return nil
			}
			t := Tab{ID: a.s.newID("tab"), Title: DiffTabPrefix + path.Base(p)}
			a.addTab(a.s.homeOf(wt), t, PaneDiff, "", "")
			return nil
		}
		a.retitleDiffTab(wt)
		if c.Open {
			a.selectPlace(sp.ID, wt.ID, tab.ID, c.Browse)
		}
		return nil
	case TickChanges:
		_, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		ch := &wt.Changes
		var pin []string
		for _, p := range c.Paths {
			if c.On {
				ch.Unticked = remove(ch.Unticked, p)
				delete(ch.UntickedHunks, p)
				if _, pinned := ch.Pin(p); ch.Pinned != nil && !pinned {
					ch.Pinned = putPin(ch.Pinned, PinnedFile{Path: p})
					ch.UserPinned = true
					pin = append(pin, p)
				}
			} else {
				ch.Unticked = add(ch.Unticked, p)
			}
		}
		if c.On {
			ch.include(c.LeftOut)
		}
		if len(pin) > 0 {
			a.emit(PinRequested{WorktreeID: wt.ID, Paths: pin})
		}
		if len(ch.UntickedHunks) == 0 {
			ch.UntickedHunks = nil
		}
		a.syncSecrets(wt)
		a.emit(ChangesChanged{wt.ID})
		return nil
	case SetLeftOut:
		_, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		if len(c.Paths) == 0 {
			return ValidationError{"no files"}
		}
		ch := &wt.Changes
		if !c.Out {
			ch.include(c.Paths)
			a.emit(ChangesChanged{wt.ID})
			return nil
		}
		ch.LeftOut = addAll(ch.LeftOut, c.Paths)
		ch.Included = removeAll(ch.Included, c.Paths)
		ch.Unticked = removeAll(ch.Unticked, c.Paths)
		for _, p := range c.Paths {
			delete(ch.UntickedHunks, p)
		}
		if len(ch.UntickedHunks) == 0 {
			ch.UntickedHunks = nil
		}
		title := path.Base(c.Paths[0]) + " left out"
		if len(c.Paths) > 1 {
			title = fmt.Sprintf("%d files left out", len(c.Paths))
		}
		a.s.Notices = append(a.s.Notices, Notice{
			ID: a.s.newID("notice"), WorktreeID: wt.ID, Info: true,
			Title: title, Body: "Out of every commit until you include it. It waits under Left out.",
			Until:   a.now.Add(LeftOutUndoFor),
			Actions: []NoticeAction{{Label: "Undo", Cmd: SetLeftOut{WorktreeID: wt.ID, Paths: c.Paths}}},
		})
		a.emit(ChangesChanged{wt.ID})
		a.emit(NoticesChanged{})
		return nil
	case TickHunk:
		_, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		ch := &wt.Changes
		if c.On {
			ch.UntickedHunks[c.Path] = remove(ch.UntickedHunks[c.Path], c.HunkID)
			if len(ch.UntickedHunks[c.Path]) == 0 {
				delete(ch.UntickedHunks, c.Path)
			}
			if len(ch.UntickedHunks) == 0 {
				ch.UntickedHunks = nil
			}
		} else {
			if i, ok := pinIndex(ch.Pinned, c.Path); ok {
				ch.Pinned[i] = PinnedFile{Path: c.Path, OldPath: ch.Pinned[i].OldPath}
				ch.UserPinned = true
			}
			if ch.UntickedHunks == nil {
				ch.UntickedHunks = map[string][]string{}
			}
			ch.UntickedHunks[c.Path] = add(ch.UntickedHunks[c.Path], c.HunkID)
			ch.Unticked = remove(ch.Unticked, c.Path)
		}
		a.emit(ChangesChanged{wt.ID})
		return nil
	case SetCommitMessage:
		_, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		wt.Changes.Message, wt.Changes.Amend = c.Message, c.Amend
		a.emit(ChangesChanged{wt.ID})
		return nil
	case RequestCommit:
		_, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		if strings.TrimSpace(wt.Changes.Message) == "" && !wt.Changes.Amend {
			return ValidationError{"commit message must not be empty"}
		}
		if wt.Changes.Committing() {
			return ValidationError{"a commit is running in this worktree"}
		}
		a.emit(CommitRequested{WorktreeID: wt.ID, Message: wt.Changes.Message, Amend: wt.Changes.Amend, Push: c.Push})
		return nil
	case ClearCommitDraft:
		_, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		if msg := strings.TrimSpace(wt.Changes.Message); msg != "" {
			h := remove(a.s.Settings.CommitMessages, msg)
			h = append([]string{msg}, h...)
			if len(h) > CommitMessageHistory {
				h = h[:CommitMessageHistory]
			}
			a.s.Settings.CommitMessages = h
		}
		wt.Changes.Message, wt.Changes.Amend = "", false
		wt.Changes.Pinned, wt.Changes.From, wt.Changes.By, wt.Changes.ProposedMessage, wt.Changes.UserPinned = nil, "", "", "", false
		wt.Changes.Unticked, wt.Changes.UntickedHunks, wt.Changes.Included = nil, nil, nil
		wt.Changes.LeftOut = nil
		for _, p := range c.LeftOut {
			wt.Changes.LeftOut = add(wt.Changes.LeftOut, p)
		}
		a.emit(ChangesChanged{wt.ID})
		a.emit(SettingsChanged{})
		return nil
	case RequestPush:
		if _, wt := a.s.worktree(c.WorktreeID); wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		a.s.PushDialog = c.WorktreeID
		a.emit(PushRequested{c.WorktreeID})
		return nil
	case RefreshChanges:
		if _, wt := a.s.worktree(c.WorktreeID); wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		a.emit(ChangesRefreshRequested{c.WorktreeID})
		return nil
	case ChangesAction:
		if _, wt := a.s.worktree(c.WorktreeID); wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		if len(c.Paths) == 0 {
			return ValidationError{"no files selected"}
		}
		switch c.Action {
		case ActionRollback, ActionTrack, ActionUntrack, ActionIgnore, ActionExclude:
		default:
			return ValidationError{"unknown action " + string(c.Action)}
		}
		a.emit(ChangesActionRequested{WorktreeID: c.WorktreeID, Action: c.Action, Paths: c.Paths, DeleteUntracked: c.DeleteUntracked})
		return nil
	case RenameFile:
		return a.renameFile(c)
	case CreateFile:
		return a.createFile(c)
	case RefreshFiles:
		if _, wt := a.s.worktree(c.WorktreeID); wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		a.emit(FilesRefreshRequested(c))
		return nil
	case FileRenamed:
		return a.fileRenamed(c)
	case PasteFiles:
		if _, wt := a.s.worktree(c.WorktreeID); wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		if c.Dir != "" && !insideWorktree(c.Dir) {
			return ValidationError{"directory outside the worktree: " + c.Dir}
		}
		switch c.Mode {
		case PasteAsk, PasteKeepBoth, PasteReplace, PasteDuplicate:
		default:
			return ValidationError{"unknown paste mode " + string(c.Mode)}
		}
		if op, why := a.s.pasteOnRemEnvWhy(c); why != "" {
			return ValidationError{CantOnRemEnv(op, why)}
		}
		a.emit(PasteFilesRequested(c))
		return nil
	case SetCommitRun, DismissCommitRun, CancelCommit:
		return a.applyCommitRun(cmd)
	case RevertChanges:
		if _, wt := a.s.worktree(c.WorktreeID); wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		if strings.TrimSpace(c.Path) == "" {
			return ValidationError{"no file"}
		}
		if len(c.Blocks) == 0 {
			return ValidationError{"no changes to roll back"}
		}
		a.emit(RevertRequested{WorktreeID: c.WorktreeID, Path: c.Path, Blocks: c.Blocks})
		return nil
	case UndoRevert:
		if _, wt := a.s.worktree(c.WorktreeID); wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		if c.Token == "" {
			return ValidationError{"nothing to undo"}
		}
		a.emit(UndoRevertRequested{WorktreeID: c.WorktreeID, Path: c.Path, Token: c.Token})
		return nil
	case SetChangesView:
		a.s.Settings.ChangesStaged = c.Staged
		a.emit(SettingsChanged{})
		return nil
	case SetChangesSort:
		if c.Sort != ChangesByPath && c.Sort != ChangesByImportance {
			return ValidationError{"unknown sort " + string(c.Sort)}
		}
		a.s.Settings.ChangesSort = c.Sort
		a.emit(SettingsChanged{})
		return nil
	case SetChangesPreview:
		a.s.Settings.ChangesPreviewOff = !c.On
		a.emit(SettingsChanged{})
		return nil
	case SetHideReviewed:
		a.s.Settings.ChangesShowReviewed = !c.On
		a.emit(SettingsChanged{})
		return nil
	case SetHideGenerated:
		a.s.Settings.ChangesShowGenerated = !c.On
		a.emit(SettingsChanged{})
		return nil
	case SetHideIdentical:
		a.s.Settings.ChangesShowIdentical = !c.On
		a.emit(SettingsChanged{})
		return nil
	case SetCommitFormHidden:
		a.s.Settings.CommitFormHidden = c.Hidden
		a.emit(SettingsChanged{})
		return nil
	case SetMarks:
		_, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		listed := map[string]bool{}
		for _, p := range c.Paths {
			listed[p] = true
		}
		for _, m := range c.Marks {
			if !listed[m.Path] {
				return ValidationError{"a mark for " + m.Path + ", which is not listed"}
			}
		}
		marks := slices.DeleteFunc(slices.Clone(wt.Review.Marks), func(m ReviewMark) bool { return listed[m.Path] })
		marks = append(marks, c.Marks...)
		if len(marks) == 0 {
			marks = nil
		}
		wt.Review.Marks = marks
		a.emit(ReviewChanged{wt.ID})
		return nil
	case MarkReviewed:
		_, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		marks := wt.Review.Marks[:0:0]
		for _, m := range wt.Review.Marks {
			if m.Path != c.Path {
				marks = append(marks, m)
			}
		}
		if c.On {
			marks = append(marks, ReviewMark{Path: c.Path, Hash: c.Hash, Hunks: c.Hunks, Content: c.Content})
		}
		if len(marks) == 0 {
			marks = nil
		}
		wt.Review.Marks = marks
		a.emit(ReviewChanged{wt.ID})
		return nil
	}
	return ErrUnknownCommand
}

type MarkState int

const (
	NotReviewed MarkState = iota
	Reviewed
	Stale
)

func (r Review) Mark(path, hash string) MarkState {
	for _, m := range r.Marks {
		if m.Path == path {
			if m.Hash == hash || hash == "" {
				return Reviewed
			}
			return Stale
		}
	}
	return NotReviewed
}
func diffTabOf(wt *Worktree) *Tab {
	for i := range wt.Tabs {
		t := &wt.Tabs[i]
		if t.Kind() == PaneDiff {
			return t
		}
	}
	return nil
}

func (s *State) DiffTab(worktreeID ID) (Tab, bool) {
	_, wt := s.worktree(worktreeID)
	if wt == nil {
		return Tab{}, false
	}
	if t := diffTabOf(wt); t != nil {
		return *t, true
	}
	return Tab{}, false
}

func add(list []string, s string) []string {
	if slices.Contains(list, s) {
		return list
	}
	return append(list, s)
}

func remove(list []string, s string) []string {
	out := list[:0:0]
	for _, v := range list {
		if v != s {
			out = append(out, v)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
