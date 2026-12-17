package core

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

type ReminderKind string

const (
	RemindRemEnvUpdate ReminderKind = "remote-update"
	RemindHelperUpdate ReminderKind = "helper-update"
	RemindInterrupted  ReminderKind = "interrupted"
	RemindRolling      ReminderKind = "rolling"
)

type Reminder struct {
	Key      string       `json:"key"`
	Kind     ReminderKind `json:"kind"`
	Subject  ID           `json:"subject,omitempty"`
	Revision uint64       `json:"revision,omitempty"`
	Build    string       `json:"build,omitempty"`
	To       string       `json:"to,omitempty"`
	Due      time.Time    `json:"due"`
	Asked    time.Time    `json:"asked"`
	Late     bool         `json:"late,omitempty"`
}

func (r Reminder) KeyOf() string {
	switch r.Kind {
	case RemindHelperUpdate:
		return string(r.Kind)
	}
	return string(r.Kind) + ":" + string(r.Subject)
}

type RemindWhen uint8

const (
	RemindIn1Hour RemindWhen = iota + 1
	RemindIn4Hours
	RemindTomorrow
)

var RemindChoices = []RemindWhen{RemindIn1Hour, RemindIn4Hours, RemindTomorrow}

func (w RemindWhen) Label() string {
	switch w {
	case RemindIn1Hour:
		return "In 1 Hour"
	case RemindIn4Hours:
		return "In 4 Hours"
	case RemindTomorrow:
		return "Tomorrow at 9:00"
	}
	return ""
}

func (w RemindWhen) HideLabel() string {
	label := w.Label()
	if w != RemindTomorrow {
		label = strings.ToLower(label[:1]) + label[1:]
	}
	return "Remind Me " + label
}

const RemindMeLabel = "Remind Me…"

func RemindItemID(w RemindWhen) string { return "remind-" + strconv.Itoa(int(w)) }

const NotNowLabel = "Not Now · tomorrow 9:00"

const remindHour = 9

func RemindDue(now time.Time, w RemindWhen) time.Time {
	switch w {
	case RemindIn1Hour:
		return now.Add(time.Hour)
	case RemindIn4Hours:
		return now.Add(4 * time.Hour)
	}
	return time.Date(now.Year(), now.Month(), now.Day()+1, remindHour, 0, 0, 0, now.Location())
}

func RemindsWords(due, now time.Time) string {
	return "reminds " + dayAndClock(due, now)
}

func WasDueWords(due, now time.Time) string {
	return "was due " + dayAndClock(due, now)
}

func dayAndClock(at, now time.Time) string {
	l := at.In(now.Location())
	clock := fmt.Sprintf("at %d:%02d", l.Hour(), l.Minute())
	day := func(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location()) }
	switch days := int(day(l).Sub(day(now)).Round(24*time.Hour) / (24 * time.Hour)); {
	case days == 0:
		return clock
	case days == 1:
		return "tomorrow " + clock
	case days == -1:
		return "yesterday " + clock
	case days > 6 || days < -6:
		return l.Format("Jan 2") + " " + clock
	}
	return l.Format("Mon") + " " + clock
}

type RemindLater struct {
	Of       Reminder
	When     RemindWhen
	NoticeID ID
}

type BringReminder struct{ Key string }

type MoveReminder struct{ Of Reminder }

type ReminderCame struct{ Reminder Reminder }

type RemindersChanged struct{}

func (RemindLater) isCommand()    {}
func (BringReminder) isCommand()  {}
func (MoveReminder) isCommand()   {}
func (ReminderCame) isEvent()     {}
func (RemindersChanged) isEvent() {}

func (a *applier) applyReminders(cmd Command) error {
	switch c := cmd.(type) {
	case RemindLater:
		r := c.Of
		if !slices.Contains(RemindChoices, c.When) {
			return ValidationError{fmt.Sprintf("unknown reminder time %d", c.When)}
		}
		if !a.s.reminderHolds(r) {
			return NotFoundError{string(r.Kind), r.Subject}
		}
		r.Key, r.Due, r.Asked, r.Late = r.KeyOf(), RemindDue(a.now, c.When), a.now, false
		if ag := a.s.agent(r.Subject); r.Kind == RemindInterrupted && ag != nil {
			ag.WasDue = time.Time{}
		}
		a.s.Reminders = slices.DeleteFunc(a.s.Reminders, func(o Reminder) bool { return o.Key == r.Key })
		a.s.Reminders = append(a.s.Reminders, r)
		a.emit(RemindersChanged{})
		if i := slices.IndexFunc(a.s.Notices, func(n Notice) bool { return n.ID == c.NoticeID }); c.NoticeID != "" && i >= 0 {
			if a.s.Notices[i].Kind == RollingNoticeKind {
				a.s.Notices[i].Hidden, a.s.Notices[i].WasDue = true, time.Time{}
			} else {
				a.s.Notices = slices.Delete(a.s.Notices, i, i+1)
			}
			a.emit(NoticesChanged{})
		}
		return nil
	case MoveReminder:
		key := c.Of.KeyOf()
		i := slices.IndexFunc(a.s.Reminders, func(r Reminder) bool { return r.Key == key })
		if i < 0 {
			return nil
		}
		r := &a.s.Reminders[i]
		r.Revision, r.Build, r.To = c.Of.Revision, c.Of.Build, c.Of.To
		a.emit(RemindersChanged{})
		return nil
	case BringReminder:
		i := slices.IndexFunc(a.s.Reminders, func(r Reminder) bool { return r.Key == c.Key })
		if i < 0 {
			return nil
		}
		r := a.s.Reminders[i]
		a.s.Reminders = slices.Delete(a.s.Reminders, i, i+1)
		a.emit(RemindersChanged{})
		switch r.Kind {
		case RemindRolling:
			if j := slices.IndexFunc(a.s.Notices, func(n Notice) bool { return n.Kind == RollingNoticeKind && n.RemEnvID == r.Subject }); j >= 0 {
				n := &a.s.Notices[j]
				n.Hidden = false
				if r.Late {
					n.WasDue = r.Due
				}
				a.emit(NoticesChanged{})
			}
		case RemindInterrupted:
			if ag := a.s.agent(r.Subject); ag != nil && r.Late {
				ag.WasDue = r.Due
			}
			a.emit(PaneChanged{a.s.agentPane(r.Subject)})
		default:
			a.emit(ReminderCame{Reminder: r})
		}
		return nil
	}
	return ErrUnknownCommand
}

func (s *State) agentPane(id ID) ID {
	if ag := s.agent(id); ag != nil {
		return ag.PaneID
	}
	return ""
}

func (s *State) reminderHolds(r Reminder) bool {
	switch r.Kind {
	case RemindRemEnvUpdate:
		h := s.remEnv(r.Subject)
		if h == nil || h.Revision == 0 || h.UpdateWhenIdle {
			return false
		}
		if r.Build != "" {
			return h.Revision == r.Revision && !h.sentLast(r.Build)
		}
		return h.Revision < r.Revision
	case RemindHelperUpdate:
		return s.HelperWaits == ""
	case RemindInterrupted:
		ag := s.agent(r.Subject)
		return ag != nil && ag.Status == Interrupted && !ag.Resuming
	case RemindRolling:
		v, ok := s.RollingAt(r.Subject)
		return ok && !v.Finished()
	}
	return false
}

func (a *applier) dropReminder(key string) {
	before := len(a.s.Reminders)
	a.s.Reminders = slices.DeleteFunc(a.s.Reminders, func(r Reminder) bool { return r.Key == key })
	if len(a.s.Reminders) != before {
		a.emit(RemindersChanged{})
	}
}

func (a *applier) settleReminders() {
	if len(a.s.Reminders) == 0 {
		return
	}
	before := len(a.s.Reminders)
	a.s.Reminders = slices.DeleteFunc(a.s.Reminders, func(r Reminder) bool { return !a.s.reminderHolds(r) })
	if len(a.s.Reminders) != before {
		a.emit(RemindersChanged{})
	}
}

func (a *applier) remindersRestarted() {
	for i := range a.s.Reminders {
		if r := &a.s.Reminders[i]; !r.Due.After(a.now) {
			r.Late = true
		}
	}
}

func (s *State) ReminderOf(kind ReminderKind, subject ID) (Reminder, bool) {
	for _, r := range s.Reminders {
		if r.Kind == kind && r.Subject == subject {
			return r, true
		}
	}
	return Reminder{}, false
}

func (s *State) remindsOf(kind ReminderKind, subject ID) bool {
	_, ok := s.ReminderOf(kind, subject)
	return ok
}

func (s *State) RemindersDue(now time.Time) []Reminder {
	var out []Reminder
	for _, r := range s.Reminders {
		if !r.Due.After(now) {
			out = append(out, r)
		}
	}
	slices.SortStableFunc(out, func(a, b Reminder) int { return a.Due.Compare(b.Due) })
	return out
}

func (s *State) NextReminder() (time.Time, bool) {
	return s.NextReminderAfter(time.Time{})
}

func (s *State) NextReminderAfter(now time.Time) (time.Time, bool) {
	var at time.Time
	for _, r := range s.Reminders {
		if r.Due.After(now) && (at.IsZero() || r.Due.Before(at)) {
			at = r.Due
		}
	}
	return at, !at.IsZero()
}
