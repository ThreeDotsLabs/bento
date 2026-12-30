package core

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
)

const PushKind = "push"

type NoticeProgress struct {
	Agent            ID
	Line             string
	Percent          int
	LineSince        time.Time
	Output           string
	Running          bool
	Cancel           Command
	CancelLabel      string
	BodyWhileRunning bool
	Opened           bool
	Steps            []ProgressStep
	Started          time.Time
	Ended            time.Time
	Waited           time.Duration
}

func (p NoticeProgress) Total(now time.Time) time.Duration {
	switch {
	case p.Started.IsZero():
		return 0
	case !p.Ended.IsZero():
		return max(p.Ended.Sub(p.Started)-p.Waited, 0)
	}
	return max(now.Sub(p.Started)-p.Waited, 0)
}

func (p NoticeProgress) Current() (ProgressStep, bool) {
	for _, s := range p.Steps {
		if s.UnderWay() || s.State == StepFailed {
			return s, true
		}
	}
	return ProgressStep{}, false
}

func (p NoticeProgress) WaitsForYou() bool {
	cur, ok := p.Current()
	return ok && p.Running && cur.State == StepWaitsForYou
}

func (p NoticeProgress) Failed() bool {
	return slices.ContainsFunc(p.Steps, func(s ProgressStep) bool { return s.State == StepFailed })
}

const (
	PushStepBring   = "bring"
	PushStepConnect = "connect"
	PushStepHook    = "pre-push"
	PushStepSend    = "send"
	PushStepRemote  = "origin"
)

const (
	PushConnectQuiet = 5 * time.Second
	PushBringQuiet   = 5 * time.Second
	PushHookQuiet    = 30 * time.Second
)

type ProgressStep struct {
	Kind, Name, Sub   string
	Asks              string
	State             StepState
	Start, End        time.Time
	Line              string
	Percent           int
	LineSince         time.Time
	Spoke             time.Time
	QuietAfter        time.Duration
	QuietText         string
	QuietAction       *NoticeAction
	Typical, Forecast time.Duration
	Count             StepWait
	Who               string
}

type UsualOf func(kind string) (typical, forecast time.Duration)

func (s ProgressStep) UnderWay() bool { return s.State == StepNow || s.State == StepWaitsForYou }

func (s ProgressStep) Took(now time.Time) time.Duration {
	switch {
	case s.Start.IsZero():
		return 0
	case !s.End.IsZero():
		return max(s.End.Sub(s.Start), 0)
	}
	return max(now.Sub(s.Start), 0)
}

func (s ProgressStep) Quiet(now time.Time) bool {
	if s.State != StepNow || s.QuietAfter <= 0 {
		return false
	}
	since := s.Start
	if s.Spoke.After(since) {
		since = s.Spoke
	}
	return now.Sub(since) >= s.QuietAfter
}

type NoticeAction struct {
	Label           string
	Cmd             Command
	Danger          bool
	Quiet           bool
	Plain           bool
	InDots, Variant bool
	Beside          bool
	Count           string
	Lead            bool
	Key             string
	Off             string
	Line            string
}

type PushTarget struct {
	Remote string `json:"remote,omitempty"`
	Branch string `json:"branch,omitempty"`
}

func (t PushTarget) String() string { return t.Remote + "/" + t.Branch }

type SetPushTarget struct {
	WorktreeID ID
	Target     PushTarget
}

type ClosePushDialog struct{}

type ConfirmPush struct {
	WorktreeID ID
	PullFirst  bool
	Force      bool
}

type AskForcePush struct {
	WorktreeID ID
	Upstream   string
	Commits    []OriginCommit
}

type OriginCommit struct {
	Short, Subject, Author string
	When                   time.Time
	Merge                  bool           `json:"merge,omitempty"`
	Brings                 []OriginCommit `json:"brings,omitempty"`
}

func BringsWords(brings []OriginCommit) string {
	var each []string
	for i, c := range brings {
		if i == 5 {
			each = append(each, fmt.Sprintf("and %d more", len(brings)-i))
			break
		}
		subject, pr := c.Subject, ""
		if m := prInSubject.FindStringSubmatch(subject); m != nil {
			subject, pr = strings.TrimSpace(strings.TrimSuffix(subject, m[0])), "#"+m[1]
		}
		if r := []rune(subject); len(r) > 32 {
			subject = strings.TrimSpace(string(r[:31])) + "…"
		}
		if pr == "" {
			pr = c.Short
		}
		each = append(each, pr+" "+subject)
	}
	return "brings " + strings.Join(each, " · ")
}

func BringsPRs(brings []OriginCommit) int {
	n := 0
	for _, c := range brings {
		if prInSubject.MatchString(c.Subject) {
			n++
		}
	}
	return n
}

var prInSubject = regexp.MustCompile(`\(#(\d+)\)\s*$`)

type CancelPush struct{ WorktreeID ID }

type PushInTerminal struct {
	WorktreeID ID
	Force      bool
}

type SendToAgent struct {
	WorktreeID ID
	Text       string
}

type OpenURL struct{ URL string }

type SetPushSettings struct {
	NoCheck, NoReuse, ShowOutput bool
}

type UpdateNotice struct{ Notice Notice }

type SetNoticeHidden struct {
	ID     ID
	Hidden bool
}

func (SetPushTarget) isCommand()   {}
func (ClosePushDialog) isCommand() {}
func (ConfirmPush) isCommand()     {}
func (AskForcePush) isCommand()    {}
func (CancelPush) isCommand()      {}
func (PushInTerminal) isCommand()  {}
func (SendToAgent) isCommand()     {}
func (OpenURL) isCommand()         {}
func (SetPushSettings) isCommand() {}
func (UpdateNotice) isCommand()    {}
func (SetNoticeHidden) isCommand() {}

type PushConfirmed struct {
	WorktreeID ID
	PullFirst  bool
	Force      bool
}

type PushTargetChanged struct{ WorktreeID ID }

type PushCancelRequested struct{ WorktreeID ID }

type PushInTerminalRequested struct {
	WorktreeID ID
	Force      bool
}

type OpenURLRequested struct{ URL string }

func (PushConfirmed) isEvent()           {}
func (PushTargetChanged) isEvent()       {}
func (PushCancelRequested) isEvent()     {}
func (PushInTerminalRequested) isEvent() {}
func (OpenURLRequested) isEvent()        {}

func (s *State) RunningPush(wt ID) (Notice, bool) {
	for _, n := range s.Notices {
		if n.Kind == PushKind && n.WorktreeID == wt && n.Progress != nil && n.Progress.Running {
			return n, true
		}
	}
	return Notice{}, false
}

func (a *applier) applyPush(cmd Command) error {
	switch c := cmd.(type) {
	case SetPushTarget:
		_, wt := a.s.worktree(c.WorktreeID)
		if wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		t := c.Target
		if t.Remote == "" || t.Branch == "" {
			return ValidationError{"a push target needs a remote and a branch"}
		}
		if t.Remote == "origin" && t.Branch == wt.Branch {
			t = PushTarget{}
		}
		if wt.Push == t {
			return nil
		}
		wt.Push = t
		a.emit(PushTargetChanged{wt.ID})
		return nil
	case ClosePushDialog:
		a.s.PushDialog = ""
		return nil
	case ConfirmPush:
		if _, wt := a.s.worktree(c.WorktreeID); wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		if c.PullFirst && c.Force {
			return ValidationError{"pull first or force, not both"}
		}
		if a.s.PushDialog == c.WorktreeID {
			a.s.PushDialog = ""
		}
		a.emit(PushConfirmed{WorktreeID: c.WorktreeID, PullFirst: c.PullFirst, Force: c.Force})
		return nil
	case CancelPush:
		if _, ok := a.s.RunningPush(c.WorktreeID); !ok {
			return ValidationError{"no push is running"}
		}
		a.emit(PushCancelRequested{c.WorktreeID})
		return nil
	case PushInTerminal:
		if _, wt := a.s.worktree(c.WorktreeID); wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		a.emit(PushInTerminalRequested{WorktreeID: c.WorktreeID, Force: c.Force})
		return nil
	case SendToAgent:
		return ValidationError{"send to agent is run by the view"}
	case AskForcePush:
		return ValidationError{"a forced push is confirmed in the view"}
	case InstallBentoCommand:
		if c.Link == "" {
			return ValidationError{"no place for the bento command"}
		}
		a.emit(BentoCommandAsked{Link: c.Link})
		return nil
	case OpenDocs:
		a.emit(OpenURLRequested{DocsURL(c.Path)})
		return nil
	case OpenURL:
		if c.URL == "" {
			return ValidationError{"no URL to open"}
		}
		a.emit(OpenURLRequested{c.URL})
		return nil
	case SetPushSettings:
		st := &a.s.Settings
		st.PushNoCheck, st.PushNoReuse, st.PushShowOutput = c.NoCheck, c.NoReuse, c.ShowOutput
		a.emit(SettingsChanged{})
		return nil
	case UpdateNotice:
		i := slices.IndexFunc(a.s.Notices, func(n Notice) bool { return n.ID == c.Notice.ID })
		if i < 0 {
			return NotFoundError{"notice", c.Notice.ID}
		}
		a.s.Notices[i] = keepNoticeOutput(c.Notice)
		a.emit(NoticesChanged{})
		return nil
	case SetNoticeHidden:
		i := slices.IndexFunc(a.s.Notices, func(n Notice) bool { return n.ID == c.ID })
		if i < 0 {
			return NotFoundError{"notice", c.ID}
		}
		a.s.Notices[i].Hidden = c.Hidden
		a.emit(NoticesChanged{})
		return nil
	}
	return ErrUnknownCommand
}
