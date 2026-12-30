package core

import (
	"fmt"
	"strings"
	"time"
)

type StartMoved struct {
	From        ID           `json:",omitempty"`
	FromSandbox *SandboxType `json:",omitempty"`
	FromBranch  string       `json:",omitempty"`
	At          time.Time    `json:",omitzero"`
}

const StartMovedFor = 10 * time.Second

type StartLeft struct {
	At     time.Time `json:"at"`
	Failed string    `json:"failed,omitempty"`
}

type CancelStart struct {
	PaneID ID
	By     string
}

type MoveStart struct {
	PaneID  ID
	RemEnv  ID
	Sandbox *SandboxType
	Undo    bool
	By      string
}

type RetryStartLeft struct{ WorktreeID ID }

type ForgetCancelledStart struct{ SpaceID ID }

func (CancelStart) isCommand()          {}
func (MoveStart) isCommand()            {}
func (RetryStartLeft) isCommand()       {}
func (ForgetCancelledStart) isCommand() {}

type StartCancelled struct {
	PaneID  ID
	RemEnv  ID
	Restart bool
}

func (StartCancelled) isEvent() {}

func AlreadyStartedWords(agent string) string { return agent + " already started · use Close" }

const EditAndRetryLabel = "Edit and Retry…"

const StartRunsHere = "the start runs here"

func startedFrom(first NewWorktree, wt *Worktree) *NewWorktree {
	if first.Tab == PaneShell || first.NoTab || first.Moves || first.SpaceID == "" {
		return nil
	}
	f := first
	f.MovedFrom, f.For, f.Background = nil, "", false
	f.RemEnv = wt.RemEnv
	if f.FromDefault || f.PullRequest > 0 || f.Existing {
		f.Base = ""
	}
	f.Images = append([]PromptImage(nil), first.Images...)
	return &f
}

func startMovedNow(m *StartMoved, now time.Time) *StartMoved {
	if m == nil {
		return nil
	}
	out := *m
	out.At = now
	return &out
}

func startLeaves(wt Worktree, remEnv ID) bool {
	return wt.RemEnv != remEnv && (wt.Removing || wt.StartLeft != nil)
}

func (p Pane) StartRuns() bool {
	if p.Kind != PaneAgent || p.HasConversation() {
		return false
	}
	if p.Starting.Active() && !p.Starting.Wake && !p.Starting.Attach {
		return true
	}
	return p.StartUnderway()
}

func (p Pane) StartStopped() bool {
	if p.Kind != PaneAgent || p.HasConversation() || p.StartedFrom == nil || p.StartRuns() {
		return false
	}
	return p.Sandbox.Phase == PhaseBlocked || p.DidntStart()
}

func (s *State) CancelStartRefused(paneID ID) string {
	_, _, p, ok := s.Pane(paneID)
	if !ok {
		return "the tab is gone"
	}
	if p.Kind != PaneAgent {
		return "only an agent's start is cancelled"
	}
	if p.StartRuns() || p.StartStopped() {
		return ""
	}
	return AlreadyStartedWords(s.paneKind(paneID).Name())
}

func (s *State) StartSandbox(paneID ID) SandboxType {
	sp, wt, p, _ := s.Pane(paneID)
	return s.StartSandboxIn(sp, wt, p.SandboxPick)
}

func (s *State) StartSandboxIn(sp Space, wt Worktree, pick *SandboxType) SandboxType {
	switch {
	case s.WorktreePlace(wt).SandboxIsAContainer():
		return SandboxDocker
	case pick != nil:
		return *pick
	}
	return sp.Sandbox.Type
}

func (s *State) MoveStartRefused(paneID, remEnv ID, sandbox *SandboxType, now time.Time) string {
	sp, wt, p, ok := s.Pane(paneID)
	if !ok {
		return "the tab is gone"
	}
	if !p.StartRuns() && !p.StartStopped() {
		return AlreadyStartedWords(s.paneKind(paneID).Name()) + " or Move to ‹place›… from its menu"
	}
	if p.StartedFrom == nil {
		return "only a start that made its worktree moves this way: use its menu's Move to ‹place›…"
	}
	want := sp.Sandbox.Type
	if sandbox != nil {
		want = *sandbox
	}
	if remEnv != "" {
		h, ok := s.RemEnv(remEnv)
		if !ok {
			return "no remote environment " + string(remEnv)
		}
		if sp.NoGit {
			return NoGitWhy(sp.Name)
		}
		if why := s.RemEnvPlaceWhy(h, sp.ID, now); why != "" {
			return h.Name + " " + why
		}
		if f, ok := s.Reached(remEnv); ok && f.Down() {
			return h.Name + " doesn't answer"
		}
		if sandbox != nil && *sandbox != SandboxDocker {
			return RemEnvSandboxWhy(h)
		}
		want = SandboxDocker
	}
	if remEnv == wt.RemEnv && want == s.StartSandbox(paneID) && p.StartRuns() {
		return StartRunsHere
	}
	return ""
}

func (s *State) CancelledFootWords(paneID ID) string {
	_, wt, p, _ := s.Pane(paneID)
	words := "Cancelled on " + s.placeName(wt.RemEnv)
	if s.WorktreePlace(wt).StartIsItsServers() && s.startRemEnvSilent(wt.RemEnv, p) {
		words += " · its worktree goes when it answers"
	}
	return words
}

func (s *State) CancelledStartFoot(req NewWorktree) string {
	words := "Cancelled on " + s.placeName(req.RemEnv)
	if !s.PlaceIn(req.RemEnv).StartIsItsServers() {
		return words
	}
	left := s.StartLeftOn(req.RemEnv)
	for i := range left {
		if left[i].Branch == req.Branch {
			return words + " · its worktree goes when it answers"
		}
	}
	return words
}

func (s *State) startRemEnvSilent(remEnv ID, p Pane) bool {
	if p.RemEnvLinkDown || p.Starting.Waits != "" {
		return true
	}
	f, ok := s.Reached(remEnv)
	return ok && f.Down()
}

func (s *State) StartLeftOn(remEnv ID) []Worktree {
	var out []Worktree
	for i := range s.Spaces {
		sp := &s.Spaces[i]
		for j := range sp.Worktrees {
			if wt := &sp.Worktrees[j]; wt.RemEnv == remEnv && wt.StartLeft != nil {
				out = append(out, *wt)
			}
		}
	}
	return out
}

func (a *applier) applyStartOut(cmd Command) error {
	switch c := cmd.(type) {
	case CancelStart:
		if why := a.s.CancelStartRefused(c.PaneID); why != "" {
			return ValidationError{why}
		}
		req, err := a.endStart(c.PaneID, c.By, false)
		if err != nil {
			return err
		}
		if req != nil {
			sp := a.s.space(req.SpaceID)
			sp.CancelledStart = req
		}
		return nil
	case MoveStart:
		return a.moveStart(c)
	case RetryStartLeft:
		_, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		if wt.StartLeft == nil {
			return ValidationError{"no start left " + wt.DisplayName() + " behind"}
		}
		if wt.Removing {
			return nil
		}
		wt.StartLeft.Failed = ""
		return a.removeStartLeft(wt, "the start's Cancel")
	case ForgetCancelledStart:
		sp := a.s.space(c.SpaceID)
		if sp == nil {
			return NotFoundError{"space", c.SpaceID}
		}
		sp.CancelledStart = nil
		return nil
	}
	return ErrUnknownCommand
}

func (a *applier) endStart(paneID ID, by string, moving bool) (*NewWorktree, error) {
	sp, wt, p, _ := a.s.Pane(paneID)
	var req *NewWorktree
	if p.StartedFrom != nil {
		r := *p.StartedFrom
		r.RemEnv = wt.RemEnv
		if !r.InFolder {
			r.Branch = wt.Branch
		}
		if p.SandboxPick != nil {
			pick := *p.SandboxPick
			r.Sandbox = &pick
		}
		req = &r
	}
	silent := a.s.WorktreePlace(wt).StartIsItsServers() && a.s.startRemEnvSilent(wt.RemEnv, p)
	a.emit(StartCancelled{PaneID: paneID, RemEnv: wt.RemEnv})
	if err := a.closePane(ClosePane{PaneID: paneID, Now: true}); err != nil {
		return nil, err
	}
	if req == nil || sp.Worktrees[0].ID == wt.ID {
		return req, nil
	}
	_, left := a.s.worktree(wt.ID)
	if left == nil || len(left.Tabs) > 0 {
		return req, nil
	}
	if moving {
		by = "the start's Move"
	}
	if a.s.WorktreePlace(wt).FoldersOnThisMac() {
		_ = a.removeStartWorktree(left, req, by)
		return req, nil
	}
	left.StartLeft = &StartLeft{At: a.now}
	if !silent {
		if err := a.removeStartLeft(left, by); err != nil {
			left.StartLeft.Failed = err.Error()
		}
	}
	return req, nil
}

func (a *applier) removeStartWorktree(wt *Worktree, req *NewWorktree, by string) error {
	return a.removeWorktree(RemoveWorktree{ID: wt.ID, DeleteBranch: !req.Existing && req.PullRequest == 0, KeepDefaults: true, Undoable: true, Quiet: true, By: strings.TrimSpace(by)})
}

func (a *applier) removeStartLeft(wt *Worktree, by string) error {
	return a.removeWorktree(RemoveWorktree{ID: wt.ID, DeleteBranch: true, KeepDefaults: true, Undoable: true, Quiet: true, By: by})
}

func (a *applier) startLeftAnswers(remEnv ID) {
	for i := range a.s.Spaces {
		sp := &a.s.Spaces[i]
		for j := range sp.Worktrees {
			wt := &sp.Worktrees[j]
			if wt.RemEnv == remEnv && wt.StartLeft != nil && !wt.Removing && wt.StartLeft.Failed == "" {
				if err := a.removeStartLeft(wt, "the start's Cancel"); err != nil {
					wt.StartLeft.Failed = err.Error()
				}
			}
		}
	}
}

func startLeftFailed(wt *Worktree) {
	if wt.StartLeft != nil {
		wt.StartLeft.Failed = "the removal didn't go through: Retry tries again"
	}
}

func (a *applier) moveStart(c MoveStart) error {
	if why := a.s.MoveStartRefused(c.PaneID, c.RemEnv, c.Sandbox, a.now); why != "" {
		return ValidationError{why}
	}
	sp, wt, p, _ := a.s.Pane(c.PaneID)
	moved := &StartMoved{From: wt.RemEnv, FromBranch: wt.Branch}
	if p.SandboxPick != nil {
		pick := *p.SandboxPick
		moved.FromSandbox = &pick
	}
	if c.Undo {
		moved = nil
	}
	pick := c.Sandbox
	if a.s.PlaceIn(c.RemEnv).SandboxIsAContainer() || pick != nil && *pick == sp.Sandbox.Type {
		pick = nil
	}
	if c.RemEnv == wt.RemEnv {
		pp := a.s.pane(c.PaneID)
		pp.SandboxPick = pick
		pp.StartMoved = startMovedNow(moved, a.now)
		pp.Sandbox = PaneSandbox{}
		pp.StartedFrom.Sandbox = pick
		a.emit(StartCancelled{PaneID: c.PaneID, RemEnv: wt.RemEnv, Restart: true})
		a.emit(PaneChanged{c.PaneID})
		return nil
	}
	req := *p.StartedFrom
	if _, err := a.endStart(c.PaneID, c.By, true); err != nil {
		return err
	}
	req.RemEnv, req.Sandbox, req.Background, req.Sheet, req.MovedFrom = c.RemEnv, pick, false, true, moved
	req.Branch = a.s.FreeBranchAt(sp.ID, c.RemEnv, wt.Branch)
	return a.apply(req)
}

func (s *State) FreeBranchAt(space, remEnv ID, branch string) string {
	sp := s.space(space)
	taken := func(b string) bool {
		for i := range sp.Worktrees {
			if wt := &sp.Worktrees[i]; wt.Branch == b && !startLeaves(*wt, remEnv) {
				return true
			}
		}
		_, running := s.RunningCreate(space, b)
		return running
	}
	if !taken(branch) {
		return branch
	}
	for n := 2; ; n++ {
		if b := fmt.Sprintf("%s-%d", branch, n); !taken(b) {
			return b
		}
	}
}
