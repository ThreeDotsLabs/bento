package core

import (
	"slices"
	"time"
)

const PaneFeedback PaneKind = "feedback"

const FeedbackTabTitle = "Share Feedback"

func feedbackTabOf(wt *Worktree) *Tab {
	for i := range wt.Tabs {
		if t := &wt.Tabs[i]; t.Kind() == PaneFeedback {
			return t
		}
	}
	return nil
}

func (s *State) feedbackTabAnywhere() (*Space, *Worktree, *Tab) {
	if sp, wt := s.worktree(s.ActiveWorktreeID); wt != nil {
		if t := feedbackTabOf(wt); t != nil {
			return sp, wt, t
		}
	}
	for i := range s.Spaces {
		sp := &s.Spaces[i]
		for j := range sp.Worktrees {
			if t := feedbackTabOf(&sp.Worktrees[j]); t != nil {
				return sp, &sp.Worktrees[j], t
			}
		}
	}
	return nil, nil, nil
}

func (a *applier) showFeedbackTab() {
	if sp, wt, t := a.s.feedbackTabAnywhere(); t != nil {
		a.setSelection(sp.ID, wt.ID, t.ID)
		return
	}
	if _, wt := a.s.worktree(a.s.ActiveWorktreeID); wt != nil {
		a.addTab(a.s.homeOf(wt), Tab{ID: a.s.newID("tab"), Title: FeedbackTabTitle}, PaneFeedback, "", "")
	}
}

func (a *applier) closeFeedbackTab() error {
	_, _, t := a.s.feedbackTabAnywhere()
	if t == nil {
		return nil
	}
	id := t.ID
	return a.closeTabs(id, func(t Tab) bool { return t.ID == id }, true)
}

type feedbackPlace struct{ oneTab }

func (feedbackPlace) open(a *applier, sp *Space, wt *Worktree, p NavPlace) error {
	if osp, owt, t := a.s.feedbackTabAnywhere(); t != nil {
		a.setSelection(osp.ID, owt.ID, t.ID)
		return nil
	}
	a.insertTab(a.s.homeOf(wt), Tab{ID: a.freeTabID(p.TabID), Title: FeedbackTabTitle}, PaneFeedback, "", "", "", -1, nil)
	a.setSelection(sp.ID, wt.ID, feedbackTabOf(wt).ID)
	return nil
}

func (feedbackPlace) opens(*State, *Worktree, RecentTab) bool { return true }

type FeedbackWindow struct {
	Path   string    `json:"path,omitempty"`
	At     time.Time `json:"at,omitzero"`
	Ticked bool      `json:"ticked,omitempty"`
}

const FeedbackWindowFile = "bento-window.png"

type FeedbackWindowTaken struct {
	Path string
	At   time.Time
}

type TickFeedbackWindow struct{ On bool }

func (FeedbackWindowTaken) isCommand() {}
func (TickFeedbackWindow) isCommand()  {}

func (d *FeedbackDraft) Files() []PostedFile {
	out := slices.Clone(d.Pictures)
	if d.Window.Ticked && d.Window.Path != "" {
		out = append(out, PostedFile{Name: FeedbackWindowFile, Path: d.Window.Path})
	}
	return out
}

func FeedbackPictureName(path string, have []PostedFile) string {
	return PastedName(path, true, func(n string) bool {
		return slices.ContainsFunc(have, func(f PostedFile) bool { return f.Name == n })
	})
}

func (d *FeedbackDraft) withFiles() *FeedbackDraft {
	files := d.Files()
	if len(files) == 0 {
		return d
	}
	out := *d
	out.Text = FeedbackTextWith(d.Text, files)
	return &out
}
