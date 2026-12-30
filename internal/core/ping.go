package core

import (
	"slices"
	"time"
)

type PingKind int

const (
	PingDone PingKind = iota
	PingInput
	PingApproval
	PingUsage
	PingTest
	PingMessage
	PingPR
	PingMute
	PingShell
	PingChange
	PingSlept
)

const ComputerSleptPingID ID = "computer-slept"

func (k PingKind) String() string {
	switch k {
	case PingDone:
		return "done"
	case PingInput:
		return "input"
	case PingApproval:
		return "approval"
	case PingUsage:
		return "usage"
	case PingTest:
		return "test"
	case PingMessage:
		return "message"
	case PingPR:
		return "pr"
	case PingMute:
		return "mute"
	case PingShell:
		return "shell"
	case PingChange:
		return "change"
	case PingSlept:
		return "slept"
	}
	return "unknown"
}

const (
	PingPulse  = 3500 * time.Millisecond
	PingFade   = 6 * time.Second
	PingLinger = 2 * time.Second
)

type Ping struct {
	ID                 ID
	Kind               PingKind
	AgentID            ID
	CardID             ID
	Concierge          bool
	Title, Where, What string
	At                 time.Time
	Shown              bool
	Until              time.Time
	Held               bool
	Asks               bool
	HoldAsks           bool `json:"holdAsks,omitempty"`
	News               NewsKind
	PR                 PRKey
	Focus              string
	Detail             string
	Quote              bool
	Foot               bool
	URL                string
	PaneID             ID
	Shell              *ShellNews
}

func (p Ping) Status() Status {
	switch {
	case p.Kind == PingDone, p.Kind == PingInput && p.Asks:
		return Done
	case p.Kind == PingInput, p.Kind == PingApproval:
		return Blocked
	}
	return Idle
}

type Ring struct{ Ping Ping }

type DismissPing struct{ ID ID }

type HoverPing struct {
	ID    ID
	Hover bool
	Back  bool
	At    time.Time
}

type ExpirePings struct{ At time.Time }

type SetAnnounce struct{ Notice, Pulse bool }

type SetDockBadge struct{ On bool }

type TestNotifications struct{}

type OpenNotificationSettings struct{}

type PingsChanged struct{}

type PingsGone struct {
	Pings []Ping
	Why   string
}

type NotificationTestRequested struct{}

type NotificationSettingsRequested struct{}

func (Ring) isCommand()                     {}
func (DismissPing) isCommand()              {}
func (HoverPing) isCommand()                {}
func (ExpirePings) isCommand()              {}
func (SetAnnounce) isCommand()              {}
func (SetDockBadge) isCommand()             {}
func (TestNotifications) isCommand()        {}
func (OpenNotificationSettings) isCommand() {}

func (PingsChanged) isEvent()                  {}
func (PingsGone) isEvent()                     {}
func (NotificationTestRequested) isEvent()     {}
func (NotificationSettingsRequested) isEvent() {}

func (a *applier) applyPing(cmd Command) error {
	switch c := cmd.(type) {
	case Ring:
		if c.Ping.ID == "" {
			return ValidationError{"a ping needs an ID"}
		}
		a.s.Pings = slices.DeleteFunc(a.s.Pings, func(p Ping) bool { return p.ID == c.Ping.ID })
		a.s.Pings = append(a.s.Pings, c.Ping)
		if c.Ping.Foot && !a.s.Settings.PRNotifyIntroduced {
			a.s.Settings.PRNotifyIntroduced = true
			a.emit(SettingsChanged{})
		}
		a.emit(PingsChanged{})
		return nil
	case DismissPing:
		a.dropPings("dismissed", func(p Ping) bool { return p.ID == c.ID })
		return nil
	case DismissPings:
		a.dismissPings()
		return nil
	case RestorePings:
		a.restorePings(c)
		return nil
	case HoverPing:
		i := slices.IndexFunc(a.s.Pings, func(p Ping) bool { return p.ID == c.ID })
		if i < 0 {
			return nil
		}
		p := &a.s.Pings[i]
		p.Held = c.Hover
		linger := PingLinger
		if c.Back {
			linger = PingFade
		}
		if !c.Hover && !p.Until.IsZero() && p.Until.Before(c.At.Add(linger)) {
			p.Until = c.At.Add(linger)
		}
		a.emit(PingsChanged{})
		return nil
	case ExpirePings:
		a.dropPings("expired", func(p Ping) bool {
			end, ok := p.expiry()
			return ok && !c.At.Before(end)
		})
		return nil
	case SetAnnounce:
		a.s.Settings.NoticeOff, a.s.Settings.PulseOff = !c.Notice, !c.Pulse
		a.emit(SettingsChanged{})
		return nil
	case SetDockBadge:
		a.s.Settings.DockBadgeOff = !c.On
		a.emit(SettingsChanged{})
		return nil
	case TestNotifications:
		a.emit(NotificationTestRequested{})
		return nil
	case OpenNotificationSettings:
		a.emit(NotificationSettingsRequested{})
		return nil
	case TurnOnNotifications:
		a.emit(NotificationsTurnOnRequested{})
		return nil
	case SetNotifyPermission:
		a.s.NotifyPermission = c.To
		return nil
	}
	return ErrUnknownCommand
}

func (p Ping) expiry() (time.Time, bool) {
	switch {
	case !p.Shown:
		return p.At.Add(PingPulse), true
	case p.Held || p.Until.IsZero():
		return time.Time{}, false
	}
	return p.Until, true
}

func (s *State) NextPingExpiry() (t time.Time, ok bool) {
	for _, p := range s.Pings {
		if end, due := p.expiry(); due && (!ok || end.Before(t)) {
			t, ok = end, true
		}
	}
	return t, ok
}

func (a *applier) dropPings(why string, match func(Ping) bool) {
	var gone []Ping
	for _, p := range a.s.Pings {
		if match(p) {
			gone = append(gone, p)
		}
	}
	if len(gone) == 0 {
		return
	}
	a.s.Pings = slices.DeleteFunc(a.s.Pings, match)
	a.emit(PingsChanged{})
	a.emit(PingsGone{Pings: gone, Why: why})
}

func (a *applier) prunePings() {
	if len(a.s.Pings) == 0 {
		return
	}
	a.dropPings("status", func(p Ping) bool {
		if p.Kind == PingShell {
			return !a.s.shellNewsHolds(p)
		}
		if p.CardID != "" {
			card, ok := a.s.Card(p.CardID)
			return !ok || !card.Open()
		}
		if p.AgentID == "" {
			return false
		}
		ag := a.s.agent(p.AgentID)
		return ag == nil || !a.s.announced(p.Kind, p.Asks, ag)
	})
}

func (s *State) announced(kind PingKind, asks bool, ag *Agent) bool {
	switch {
	case kind == PingDone, kind == PingInput && asks:
		return ag.Status == Done
	case kind == PingInput:
		return s.Waits(ag)
	}
	return true
}

func (a *applier) dropViewedPings(tabID ID) {
	if len(a.s.Pings) == 0 {
		return
	}
	pr := a.s.PROfTab(tabID)
	a.dropPings("viewed", func(p Ping) bool { return a.s.viewedPing(p, tabID, pr) })
}

func (s *State) hasViewedPing(tabID ID) bool {
	if len(s.Pings) == 0 {
		return false
	}
	pr := s.PROfTab(tabID)
	return slices.ContainsFunc(s.Pings, func(p Ping) bool { return s.viewedPing(p, tabID, pr) })
}

func (s *State) viewedPing(p Ping, tabID ID, pr PRKey) bool {
	if p.Kind == PingPR {
		return !pr.IsZero() && p.PR == pr
	}
	if p.PaneID != "" {
		tab, ok := s.TabOfPane(p.PaneID)
		return ok && tab.ID == tabID && !p.At.After(s.SeenSince)
	}
	if p.AgentID == "" {
		return false
	}
	if p.Kind == PingApproval {
		if card, ok := s.Card(p.CardID); ok && s.ShowsShip(tabID, &card) {
			return true
		}
	}
	ag := s.agent(p.AgentID)
	return ag != nil && ag.TabID == tabID && (!p.HoldAsks || !p.At.After(s.SeenSince))
}

type NotifyPermission uint8

const (
	NotifyNoQuestion NotifyPermission = iota
	NotifyNotAsked
	NotifyDenied
	NotifyAllowed
)

type SetNotifyPermission struct{ To NotifyPermission }

type TurnOnNotifications struct{}

const TurnOnNotificationsLabel = "Turn On Notifications"

type NotificationsTurnOnRequested struct{}

func (SetNotifyPermission) isCommand()        {}
func (TurnOnNotifications) isCommand()        {}
func (NotificationsTurnOnRequested) isEvent() {}
