package core

import (
	"strconv"
	"time"
)

type EndKind uint8

const (
	EndNone EndKind = iota
	EndPassed
	EndFailed
	EndKilled
	EndStopped
	EndPlain
	EndUnknown
)

func (k EndKind) Failure() bool {
	return k == EndFailed || k == EndKilled || k == EndStopped
}

func (k EndKind) Fades() bool { return !k.Failure() }

const ExitInterrupted = 130

const sigint = 2

func KindOf(run, hasCode bool, code, signal int, plain bool) EndKind {
	switch {
	case signal > 0 || code > 128 && code <= 128+64:
		return EndKilled
	case !hasCode:
		return EndUnknown
	case run:
		return EndStopped
	case code == 0:
		return EndPassed
	case code == 1 && plain:
		return EndPlain
	}
	return EndFailed
}

type CommandEnd struct {
	Line        string    `json:"line"`
	Start       time.Time `json:"start"`
	End         time.Time `json:"end"`
	Code        int       `json:"code,omitempty"`
	HasCode     bool      `json:"hasCode,omitempty"`
	Signal      int       `json:"signal,omitempty"`
	Kind        EndKind
	Rows        []string `json:"rows,omitempty"`
	Picked      []int    `json:"picked,omitempty"`
	Why         string   `json:"why,omitempty"`
	Lines       int      `json:"lines,omitempty"`
	Shell       string   `json:"shell,omitempty"`
	Process     bool     `json:"process,omitempty"`
	Seq         int      `json:"seq,omitempty"`
	Again       bool     `json:"again,omitempty"`
	Told        bool     `json:"told,omitempty"`
	Unread      bool     `json:"unread,omitempty"`
	Looked      bool     `json:"looked,omitempty"`
	Stale       bool     `json:"stale,omitempty"`
	WhileClosed bool     `json:"whileClosed,omitempty"`
}

func (e CommandEnd) Ran() time.Duration { return e.End.Sub(e.Start) }

func (e CommandEnd) RanWords() string {
	if e.WhileClosed {
		return "ended while bento was closed"
	}
	return "ran " + ShortDuration(e.Ran())
}

func (e CommandEnd) Verdict() string {
	switch e.Kind {
	case EndPassed:
		return "passed"
	case EndFailed:
		if e.Again {
			return "failed again"
		}
		return "failed"
	case EndKilled:
		return "killed"
	case EndStopped:
		return "stopped by itself"
	case EndPlain, EndUnknown:
		return "ended"
	}
	return ""
}

func (e CommandEnd) CodeWord() string {
	switch {
	case e.Kind == EndPassed || e.Kind == EndUnknown:
		return ""
	case e.Signal > 0:
		return "signal " + strconv.Itoa(e.Signal)
	case e.Kind == EndKilled && e.Code > 128:
		return "signal " + strconv.Itoa(e.Code-128)
	case e.HasCode:
		return "exit " + strconv.Itoa(e.Code)
	}
	return ""
}

func (e CommandEnd) Word() string {
	if c := e.CodeWord(); c != "" {
		return e.Verdict() + " · " + c
	}
	return e.Verdict()
}

func (e *CommandEnd) Mark() bool { return e != nil && e.Kind.Failure() && e.Unread }

type ShellNews struct {
	End                      CommandEnd
	Wait                     string
	Shell, Worktree, Sandbox string
}

func (s *State) shellNewsHolds(p Ping) bool {
	pane := s.pane(p.PaneID)
	switch {
	case pane == nil || p.Shell == nil:
		return false
	case p.Shell.Wait != "":
		return pane.Waiting != nil
	case p.Shell.End.Kind.Failure():
		return pane.Ended.Mark()
	}
	return true
}

type MayWait struct {
	Line  string
	Since time.Time
}

type RunningCmd struct {
	Line string
	At   time.Time
}

const (
	ShellReportAfter = 10 * time.Second
	ShellKeyQuiet    = 10 * time.Second
	ShellAway        = 60 * time.Second
	ShellQuiet       = 20 * time.Second
)

type EndFacts struct {
	End      time.Time
	Ran      time.Duration
	Kind     EndKind
	Code     int
	Signal   int
	Stopped  bool
	KeyAt    time.Time
	OnScreen bool
	Front    bool
	HandsAt  time.Time
}

func (f EndFacts) ByUser() bool {
	switch {
	case f.Code == ExitInterrupted && f.Kind != EndUnknown, f.Signal == sigint, f.Stopped:
		return true
	}
	return !f.KeyAt.IsZero() && f.End.Sub(f.KeyAt) <= ShellKeyQuiet
}

func (f EndFacts) Missable() bool {
	return !f.OnScreen || !f.Front || f.HandsAt.IsZero() || f.End.Sub(f.HandsAt) >= ShellAway
}

func (f EndFacts) Reported() bool {
	return f.Ran >= ShellReportAfter && !f.ByUser() && f.Missable()
}

type (
	ShellCommandStarted struct {
		PaneID ID
		Line   string
		Since  time.Time
	}
	ShellCommandEnded struct {
		PaneID ID
		End    CommandEnd
	}
	ShellMayWait struct {
		PaneID ID
		Line   string
	}
	ShellEndHandled     struct{ PaneID ID }
	MarkShellUnread     struct{ PaneID ID }
	ShellRunAgain       struct{ PaneID ID }
	RestoreShellEnds    struct{ Ends []PaneEnd }
	SetShellIntegration struct{ Off bool }
	ShellEndRows        struct {
		PaneID ID
		Seq    int
		Rows   []string
		Picked []int
		Lines  int
	}
	OfferRerun struct {
		PaneID ID
		Line   string
	}
	RunStopping struct {
		PaneID ID
		On     bool
	}
)

type PaneEnd struct {
	PaneID ID
	End    CommandEnd
}

func (ShellCommandStarted) isCommand() {}
func (ShellCommandEnded) isCommand()   {}
func (ShellMayWait) isCommand()        {}
func (ShellEndHandled) isCommand()     {}
func (MarkShellUnread) isCommand()     {}
func (ShellRunAgain) isCommand()       {}
func (RestoreShellEnds) isCommand()    {}
func (SetShellIntegration) isCommand() {}
func (ShellEndRows) isCommand()        {}
func (OfferRerun) isCommand()          {}
func (RunStopping) isCommand()         {}

type ShellRunAgainRequested struct {
	PaneID ID
	Line   string
}

func (ShellRunAgainRequested) isEvent() {}

func (a *applier) applyShellEnd(cmd Command) error {
	switch c := cmd.(type) {
	case RunStopping:
		if p := a.s.pane(c.PaneID); p != nil && p.RunStopping != c.On {
			p.RunStopping = c.On
			a.emit(PaneChanged{p.ID})
		}
		return nil
	case ShellCommandStarted:
		p := a.s.pane(c.PaneID)
		if p == nil || p.Kind != PaneShell && p.Kind != PaneRun {
			return nil
		}
		p.Cmd = &RunningCmd{Line: c.Line, At: a.now}
		if !c.Since.IsZero() {
			p.Cmd.At = c.Since
		}
		p.KeptCmd = nil
		if p.HelperTerm != "" {
			kept := *p.Cmd
			p.KeptCmd = &kept
		}
		p.Waiting = nil
		p.PastBento = nil
		if p.Ended != nil {
			p.Ended.Unread, p.Ended.Stale = false, true
		}
		a.emit(PaneChanged{c.PaneID})
		return nil
	case ShellCommandEnded:
		p := a.s.pane(c.PaneID)
		if p == nil || p.Kind != PaneShell && p.Kind != PaneRun {
			return nil
		}
		p.Cmd, p.Waiting, p.KeptCmd = nil, nil, nil
		p.PastBento = nil
		end := c.End
		if prev := p.Ended; prev != nil {
			end.Seq = prev.Seq + 1
			end.Again = end.Kind == EndFailed && prev.Kind.Failure() && prev.Line == end.Line && !prev.Looked && prev.Told
		} else {
			end.Seq = 1
		}
		end.Unread = end.Told && end.Kind.Failure()
		if !end.Told && end.Ran() < ShellReportAfter && p.Ended != nil {
			p.Ended.Stale = true
			a.emit(PaneChanged{c.PaneID})
			return nil
		}
		p.Ended = &end
		a.emit(PaneChanged{c.PaneID})
		return nil
	case ShellMayWait:
		p := a.s.pane(c.PaneID)
		if p == nil {
			return nil
		}
		switch {
		case c.Line == "" && p.Waiting == nil:
			return nil
		case c.Line == "":
			p.Waiting = nil
		default:
			p.Waiting = &MayWait{Line: c.Line, Since: a.now}
		}
		a.emit(PaneChanged{c.PaneID})
		return nil
	case ShellEndHandled:
		p := a.s.pane(c.PaneID)
		if p == nil || p.Ended == nil || !p.Ended.Unread {
			return nil
		}
		p.Ended.Unread = false
		a.emit(PaneChanged{c.PaneID})
		return nil
	case MarkShellUnread:
		p := a.s.pane(c.PaneID)
		if p == nil || p.Ended == nil || !p.Ended.Kind.Failure() || p.Ended.Unread {
			return nil
		}
		p.Ended.Unread, p.Ended.Stale = true, false
		if tab, ok := a.s.TabOfPane(p.ID); ok && tab.ID == a.s.visibleTab() {
			a.s.KeptUnread = p.ID
		}
		a.emit(PaneChanged{c.PaneID})
		return nil
	case ShellRunAgain:
		p := a.s.pane(c.PaneID)
		if p == nil || p.Ended == nil {
			return NotFoundError{"command to run again", c.PaneID}
		}
		p.Ended.Unread = false
		a.emit(PaneChanged{c.PaneID})
		a.emit(ShellRunAgainRequested{PaneID: c.PaneID, Line: p.Ended.Line})
		return nil
	case RestoreShellEnds:
		for _, x := range c.Ends {
			if p := a.s.pane(x.PaneID); p != nil {
				end := x.End
				p.Ended = &end
				a.emit(PaneChanged{x.PaneID})
			}
		}
		return nil
	case ShellEndRows:
		p := a.s.pane(c.PaneID)
		if p == nil || p.Ended == nil || p.Ended.Seq != c.Seq {
			return nil
		}
		p.Ended.Rows, p.Ended.Picked, p.Ended.Lines = c.Rows, c.Picked, c.Lines
		a.emit(PaneChanged{c.PaneID})
		return nil
	case OfferRerun:
		p := a.s.pane(c.PaneID)
		if p == nil || p.Kind != PaneShell || c.Line == "" {
			return nil
		}
		p.Rerun = Rerun{Line: c.Line, At: a.now}
		a.emit(PaneChanged{c.PaneID})
		return nil
	case SetShellIntegration:
		if a.s.Settings.ShellIntegrationOff == c.Off {
			return nil
		}
		a.s.Settings.ShellIntegrationOff = c.Off
		a.emit(SettingsChanged{})
		return nil
	}
	return ErrUnknownCommand
}

func (a *applier) seeShellEnds(tabID ID) {
	_, tab := a.s.tabHome(tabID)
	if tab == nil {
		return
	}
	for i := range tab.Panes {
		p := &tab.Panes[i]
		if p.Ended == nil || p.ID == a.s.KeptUnread || p.Ended.Told && p.Ended.End.After(a.s.SeenSince) {
			continue
		}
		if p.Ended.Unread || !p.Ended.Looked {
			p.Ended.Unread, p.Ended.Looked = false, true
			a.emit(PaneChanged{p.ID})
		}
	}
}

func (s *State) shellLookDue(tabID ID) bool {
	_, _, tab := s.tab(tabID)
	if tab == nil {
		return false
	}
	for i := range tab.Panes {
		if p := &tab.Panes[i]; p.Ended != nil && p.ID != s.KeptUnread && !(p.Ended.Told && p.Ended.End.After(s.SeenSince)) && (p.Ended.Unread || !p.Ended.Looked) {
			return true
		}
	}
	return false
}

type ShellTabMark uint8

const (
	ShellMarkNone ShellTabMark = iota
	ShellMarkBusy
	ShellMarkFailed
	ShellMarkWaiting
	ShellMarkPassword
)

func ShellMarkOf(p *Pane, now time.Time) ShellTabMark {
	if p.Kind != PaneShell && p.Kind != PaneRun {
		return ShellMarkNone
	}
	if p.PasswordPrompt {
		return ShellMarkPassword
	}
	if p.Waiting != nil {
		return ShellMarkWaiting
	}
	if at, ok := p.BusySince(); ok && now.Sub(at) >= ShellReportAfter && !p.Running.Endless() {
		return ShellMarkBusy
	}
	if p.Ended.Mark() {
		return ShellMarkFailed
	}
	return ShellMarkNone
}

func (p *Pane) BusySince() (time.Time, bool) {
	if p.Cmd != nil {
		return p.Cmd.At, true
	}
	if !p.Running.None() {
		return p.Running.At, true
	}
	return time.Time{}, false
}

func (t *Tab) ShellMark(now time.Time) ShellTabMark {
	best := ShellMarkNone
	for i := range t.Panes {
		m := ShellMarkOf(&t.Panes[i], now)
		if m > best {
			best = m
		}
	}
	return best
}
