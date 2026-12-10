package core

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

const RollingNoticeKind = "rolling-restart"

const RollingDoneFor = 10 * time.Second

const RollingMark = "· restarts when idle"

type RollingWords struct {
	S    *State
	View RollingView
	App  string
	Home string
	Now  time.Time
}

func (w RollingWords) For() string {
	if w.View.Place != "" {
		return w.View.Version.String()
	}
	if w.App == "" {
		return "this bento"
	}
	return "bento " + w.App
}

func (w RollingWords) Title() string {
	return "Restarting on " + w.S.placeName(w.View.Place) + " for " + w.For()
}

func (w RollingWords) Body() string {
	if w.View.Words == "" {
		return fmt.Sprintf("What ran there can't go on under %s, so each restarts. %d of %d done.", w.For(), len(w.View.Done), w.total())
	}
	return fmt.Sprintf("Each restarts when it is idle, to get %s. %d of %d done.", w.View.Words, len(w.View.Done), w.total())
}

func (w RollingWords) total() int { return len(w.View.Done) + len(w.View.Waiting) }

func (w RollingWords) DoneTitle() string {
	return "Everything on " + w.S.placeName(w.View.Place) + " restarted for " + w.For()
}

func (w RollingWords) DoneBody() string {
	n := len(w.View.Done)
	var last time.Time
	for _, d := range w.View.Done {
		if d.At.After(last) {
			last = d.At
		}
	}
	if w.View.Words == "" {
		return fmt.Sprintf("%d of %d restarted, the last at %s. Each runs under %s now.", n, n, clockOf(last), w.For())
	}
	return fmt.Sprintf("%d of %d restarted, the last at %s. Each has %s now.", n, n, clockOf(last), w.View.Words)
}

func (w RollingWords) Bar(p RollingPane) string {
	return "Restarts when " + RollWaitWords(p) + ", " + w.BarNote(p)
}

func (w RollingWords) BarNote(p RollingPane) string {
	what := "for " + w.S.placeName(w.View.Place) + "'s update to " + w.For()
	if w.View.Place == "" {
		what = "for " + w.For()
	}
	if p.Words == "" {
		return what + " (" + clockOf(w.View.StartedAt) + ")"
	}
	return what + " (" + clockOf(w.View.StartedAt) + "): " + p.Words
}

func RollWaitWords(p RollingPane) string {
	switch {
	case p.Major:
		return "everything there restarts"
	case p.Waits == RollWaitsTurn:
		return "its turn ends"
	case p.Waits == RollWaitsAnswer:
		return "you answer its question"
	case p.Waits == RollWaitsProgram && p.Program != "":
		return p.Program + " ends"
	case p.Waits == RollWaitsProgram:
		return "what runs in it ends"
	case p.Waits == RollWaitsStart:
		return "its start is done"
	case p.Waits == RollWaitsWork && p.Work == ScheduledWork:
		return "its /loop or cron ends"
	case p.Waits == RollWaitsWork:
		return "its background work ends"
	case p.Waits == RollWaitsUnsent:
		return "you send what you typed"
	case p.Waits == RollWaitsReach:
		return "it can be reached"
	}
	return "it is idle"
}

func (w RollingWords) Who(pane ID) string {
	name := "shell"
	if ag, ok := w.S.AgentForPane(pane); ok && ag.Name != "" {
		name = ag.Name
	}
	return name + " in " + w.where(pane)
}

func (w RollingWords) where(pane ID) string {
	sp, wt, _, ok := w.S.Pane(pane)
	if !ok {
		return "a closed tab"
	}
	return sp.Name + " / " + wt.DisplayName()
}

type RollingRow struct {
	PaneID ID
	Done   bool
	Who    string
	State  string
}

func (w RollingWords) Rows() []RollingRow {
	out := make([]RollingRow, 0, w.total())
	for _, d := range w.View.Done {
		if _, _, _, ok := w.S.Pane(d.PaneID); !ok {
			continue
		}
		out = append(out, RollingRow{PaneID: d.PaneID, Done: true, Who: w.Who(d.PaneID), State: "restarted " + clockOf(d.At)})
	}
	for _, p := range w.View.Waiting {
		out = append(out, RollingRow{PaneID: p.PaneID, Who: w.Who(p.PaneID), State: w.rowState(p)})
	}
	return out
}

func (w RollingWords) rowState(p RollingPane) string {
	switch {
	case p.Major:
		return "waits for everything there to restart"
	case p.Waits == RollWaitsTurn:
		st := "at its turn's end"
		if ag, ok := w.S.AgentForPane(p.PaneID); ok && !ag.TurnAt.IsZero() {
			st += " · working " + minutesWords(w.Now.Sub(ag.TurnAt))
		}
		return st
	case p.Waits == RollWaitsAnswer:
		return "waits for your answer"
	case p.Waits == RollWaitsProgram && p.Program != "":
		return p.Program + " runs · waits"
	case p.Waits == RollWaitsProgram:
		return "a program runs · waits"
	case p.Waits == RollWaitsStart:
		return "starting · waits"
	case p.Waits == RollWaitsWork:
		return p.Work + " · waits"
	case p.Waits == RollWaitsUnsent:
		return "waits for you to send what you typed"
	case p.Waits == RollWaitsReach:
		return "can't be reached · waits"
	}
	return "waits until it is idle"
}

func (w RollingWords) Waits() []string {
	out := make([]string, 0, len(w.View.Waiting))
	for _, p := range w.View.Waiting {
		if !p.Agent && p.Program != "" {
			out = append(out, p.Program+" in "+w.where(p.PaneID))
			continue
		}
		out = append(out, w.Who(p.PaneID))
	}
	return out
}

func (w RollingWords) Row() string {
	n := len(w.View.Waiting)
	verb := "wait"
	if n == 1 {
		verb = "waits"
	}
	return fmt.Sprintf("%s since %s · %d of %d restarted, %d %s: %s", w.For(), clockOf(w.View.StartedAt),
		len(w.View.Done), w.total(), n, verb, strings.Join(w.Waits(), ", "))
}

func (w RollingWords) Force(only ID) string {
	var out []string
	for _, p := range w.View.Waiting {
		if only != "" && p.PaneID != only {
			continue
		}
		out = append(out, w.forceSentence(p))
	}
	return strings.Join(out, " ")
}

func (w RollingWords) forceSentence(p RollingPane) string {
	who := w.Who(p.PaneID)
	switch {
	case p.Waits == RollWaitsAnswer:
		return who + " waits for your answer: it restarts once you answer."
	case p.Waits == RollWaitsStart:
		return who + " is starting: it restarts once it has started."
	case p.Waits == RollWaitsUnsent:
		return who + " has what you typed into it, not sent: it restarts once you send it."
	case p.Waits == RollWaitsReach:
		return who + " can't be reached now: it restarts once it can."
	case p.Waits == RollWaitsWork && p.Work == ScheduledWork:
		return who + " has work scheduled for later (a /loop or a cron): it starts again with its conversation, and the work with it."
	case p.Waits == RollWaitsWork:
		return who + "'s work in the background ends (" + p.Work + "); it starts again with its conversation."
	case p.Agent && p.Waits == RollWaitsTurn:
		return who + " is in its turn: it stops, starts again with its conversation and gets the Resume prompt at once."
	case p.Agent:
		return who + " starts again with its conversation."
	case p.Program != "":
		return p.Program + " in " + w.where(p.PaneID) + " ends; its tab opens a new shell in " + w.folder(p.PaneID) + "."
	case p.Waits == RollWaitsProgram:
		return "What runs in the shell in " + w.where(p.PaneID) + " ends; its tab opens a new shell in " + w.folder(p.PaneID) + "."
	}
	return "The shell in " + w.where(p.PaneID) + " opens again in " + w.folder(p.PaneID) + "."
}

func (w RollingWords) folder(pane ID) string {
	_, wt, p, ok := w.S.Pane(pane)
	if !ok {
		return "its folder"
	}
	dir := p.Cwd
	if dir == "" {
		dir = wt.Path
	}
	home := w.Home
	_, root, remote := remenv.SplitRemEnvPath(wt.Path)
	if id, there, ok := remenv.SplitRemEnvPath(dir); ok {
		dir, home = there, ""
		if h, ok := w.S.RemEnv(ID(id)); ok {
			home = h.Facts.Home
		}
	}
	if remote && dir != root && !strings.HasPrefix(dir, strings.TrimSuffix(root, "/")+"/") {
		dir = root
	}
	if home != "" && (dir == home || strings.HasPrefix(dir, home+"/")) {
		return "~" + strings.TrimPrefix(dir, home)
	}
	return dir
}

func minutesWords(d time.Duration) string {
	m := max(int(d/time.Minute), 1)
	if m < 60 {
		return fmt.Sprintf("%d min", m)
	}
	return fmt.Sprintf("%d h %d min", m/60, m%60)
}

func clockOf(t time.Time) string { return t.Local().Format("15:04") }

func (a *applier) syncRollingNotices() {
	changed := false
	for _, r := range a.s.Rolling {
		i := slices.IndexFunc(a.s.Notices, func(n Notice) bool { return n.Kind == RollingNoticeKind && n.RemEnvID == r.Place })
		title := "Restarting on " + a.s.placeName(r.Place)
		if r.Place != "" {
			title += " for " + r.Version.String()
		}
		switch {
		case len(r.Waiting) > 0 && (i < 0 || a.s.Notices[i].Info || a.s.Notices[i].Title != title):
			n := Notice{Kind: RollingNoticeKind, RemEnvID: r.Place, Title: title, NoNotNow: true,
				Actions: []NoticeAction{
					{Label: "Hide", Cmd: SetNoticeHidden{Hidden: true}, Plain: true},
					{Label: "Force Now…", Cmd: AskForceRolling{Place: r.Place}},
				},
				Remind: &Reminder{Kind: RemindRolling, Subject: r.Place, To: r.Version.String()}}
			if _, put := a.s.ReminderOf(RemindRolling, r.Place); put {
				n.Hidden = true
			}
			if i < 0 {
				n.ID = a.s.newID("notice")
				a.s.Notices = append(a.s.Notices, n)
			} else {
				n.ID = a.s.Notices[i].ID
				a.s.Notices[i] = n
			}
			changed = true
		case len(r.Waiting) == 0 && i >= 0 && !a.s.Notices[i].Info:
			n := &a.s.Notices[i]
			if len(r.Done) == 0 {
				a.s.Notices = slices.Delete(a.s.Notices, i, i+1)
			} else {
				n.Info, n.Hidden, n.Actions, n.NoNotNow, n.Remind, n.WasDue = true, false, nil, false, nil, time.Time{}
				n.Title = "Everything on " + a.s.placeName(r.Place) + " restarted"
				n.Until = a.now.Add(RollingDoneFor)
			}
			changed = true
		}
	}
	before := len(a.s.Notices)
	a.s.Notices = slices.DeleteFunc(a.s.Notices, func(n Notice) bool {
		return n.Kind == RollingNoticeKind && !slices.ContainsFunc(a.s.Rolling, func(r RollingRestart) bool { return r.Place == n.RemEnvID })
	})
	if changed || len(a.s.Notices) != before {
		a.emit(NoticesChanged{})
	}
}

func (w RollingWords) Tool(p RollingPane) string {
	place := w.S.placeName(w.View.Place) + " " + w.For()
	if w.View.Place == "" {
		place = ThisMac + ", " + w.For()
	}
	s := "restarts when idle: " + p.Words + " (" + place + ")"
	if p.Words == "" {
		s = "restarts when idle (" + place + ")"
	}
	if p.Major {
		s = "restarts with everything there: " + p.Words + " (" + place + ")"
	} else {
		s += " · waits until " + RollWaitWords(p)
	}
	if r, ok := w.S.ReminderOf(RemindRolling, w.View.Place); ok {
		s += " · " + RemindsWords(r.Due, w.Now)
	}
	return s
}

func (w RollingWords) ToolRow() string {
	if w.View.Finished() {
		return fmt.Sprintf("%s since %s · all %d restarted", w.For(), clockOf(w.View.StartedAt), len(w.View.Done))
	}
	s := w.Row()
	if r, ok := w.S.ReminderOf(RemindRolling, w.View.Place); ok {
		s += " · " + RemindsWords(r.Due, w.Now)
	}
	return s
}
