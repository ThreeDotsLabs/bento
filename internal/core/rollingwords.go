package core

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

const RollingNoticeKind = "rolling-restart"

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
	return RollingTitle(w.S, w.View) + " restart when idle"
}

func RollingTitle(s *State, v RollingView) string {
	agents, shells := v.counts(s)
	who := "Agents"
	switch {
	case agents == 0 && shells > 0:
		who = "Shells"
	case agents > 0 && shells > 0:
		who = "Agents and shells"
	}
	return who + " on " + s.placeName(v.Place)
}

func (v RollingView) counts(s *State) (agents, shells int) {
	for _, p := range v.Waiting {
		if p.Agent {
			agents++
		} else {
			shells++
		}
	}
	for _, d := range v.Done {
		if pane := s.spacePane(d.PaneID); pane != nil && pane.Kind == PaneShell && s.agentByPane(d.PaneID) == nil {
			shells++
		} else {
			agents++
		}
	}
	return agents, shells
}

func (w RollingWords) Head() string {
	what := "bento's server's update"
	switch {
	case w.View.MCP:
		what = "the change to MCP servers"
	case w.View.Place == "" && w.App != "":
		what = "the update to bento " + w.App
	case w.View.Place == "":
		what = "bento's update"
	}
	s := "for " + what + " at " + clockOf(w.View.StartedAt)
	gets, without := w.View.Gets, w.View.Without
	if gets == "" && without == "" {
		gets = w.View.Words
	}
	switch {
	case gets == "" && without == "":
		return s + ": what ran there can't go on under it"
	case gets != "" && without != "":
		return s + ", to get " + gets + " and go without " + without
	case without != "":
		return s + ", to go without " + without
	}
	return s + ", to get " + gets
}

func (w RollingWords) total() int { return len(w.View.Done) + len(w.View.Waiting) }

func (w RollingWords) StatusLine() string {
	return fmt.Sprintf("Restarting %d of %d on %s", len(w.View.Done), w.total(), w.S.placeName(w.View.Place))
}

func (w RollingWords) Follows(named bool) string {
	n := fmt.Sprint(w.total())
	if named {
		agents, shells := w.View.counts(w.S)
		n = rollCount(agents, "agent") + " and " + rollCount(shells, "shell")
		switch {
		case shells == 0:
			n = rollCount(agents, "agent")
		case agents == 0:
			n = rollCount(shells, "shell")
		}
	}
	s := n + " restart when idle"
	if w.total() == 1 {
		s = n + " restarts when idle"
	}
	switch gets := cmp.Or(w.View.Gets, w.View.Words); {
	case w.View.Gets == "" && w.View.Without != "":
	case gets != "":
		s += " to get " + gets
	}
	return s
}

type RollingFigure struct {
	N     int
	Label string
	Amber bool
}

func (w RollingWords) Figures() []RollingFigure {
	if w.total() <= 1 {
		return nil
	}
	var waiting, cant, didnt int
	for _, p := range w.View.Waiting {
		switch {
		case p.Waits == RollCant:
			cant++
		case p.Waits == RollDidntStart:
			didnt++
		case w.S.RollHolds(p):
			waiting++
		}
	}
	out := make([]RollingFigure, 0, 4)
	for _, f := range []RollingFigure{{len(w.View.Done), "Restarted", false}, {waiting, "Waiting", false}, {cant, "Can't restart", true}, {didnt, "Didn't start", true}} {
		if f.N > 0 {
			out = append(out, f)
		}
	}
	return out
}

type RollingGroup struct {
	Key                  string
	NeedsYou, DidntStart bool
	Title, Line          string
	PaneIDs              []ID
	Way                  RollCantWhy
}

var waitOrder = []string{"answer", "unsent", "turn", "loop", "work", "program", "reach", "major", "now"}

func (w RollingWords) Groups() []RollingGroup {
	var cants, didnts []RollingGroup
	waits := map[string]*RollingGroup{}
	for _, p := range w.View.Waiting {
		switch {
		case p.Waits == RollCant:
			i := slices.IndexFunc(cants, func(g RollingGroup) bool { return g.Key == "cant:"+p.Cant.Key })
			if i < 0 {
				cants = append(cants, RollingGroup{Key: "cant:" + p.Cant.Key, NeedsYou: true, Way: p.Cant})
				i = len(cants) - 1
			}
			cants[i].PaneIDs = append(cants[i].PaneIDs, p.PaneID)
		case p.Waits == RollDidntStart:
			didnts = append(didnts, RollingGroup{Key: "didnt:" + string(p.PaneID), NeedsYou: true, DidntStart: true,
				Title: w.Who(p.PaneID), Line: "Didn't start", PaneIDs: []ID{p.PaneID},
				Way: RollCantWhy{Way: RollWayTab, Label: "Open Its Tab", Pane: p.PaneID}})
		case w.S.RollHolds(p):
			k := waitKey(p)
			g, ok := waits[k]
			if !ok {
				g = &RollingGroup{Key: k}
				waits[k] = g
			}
			g.PaneIDs = append(g.PaneIDs, p.PaneID)
		}
	}
	for i := range cants {
		g := &cants[i]
		old := w.keepsRunning(len(g.PaneIDs))
		if len(g.PaneIDs) == 1 {
			g.Title = w.Who(g.PaneIDs[0]) + " can't restart"
		} else {
			g.Title = w.many(g.PaneIDs) + " can't restart"
		}
		g.Line = g.Way.Why + ". " + old
	}
	out := append(cants, didnts...)
	for _, k := range waitOrder {
		if g, ok := waits[k]; ok {
			w.waitWords(g)
			out = append(out, *g)
		}
	}
	return out
}

func (w RollingWords) keepsRunning(n int) string {
	what := "the old version"
	switch {
	case w.View.MCP:
		what = "as they started"
	case strings.HasPrefix(w.View.Version.Words(), "revision"):
		what = "the old revision"
	}
	if n == 1 {
		return "It keeps running " + strings.Replace(what, "they", "it", 1) + "."
	}
	return "They keep running " + what + "."
}

func (w RollingWords) answers(place ID) string {
	if place == "" {
		return "bento's daemon"
	}
	return w.S.placeName(place)
}

func waitKey(p RollingPane) string {
	switch {
	case p.Major:
		return "major"
	case p.Waits == RollWaitsAnswer:
		return "answer"
	case p.Waits == RollWaitsUnsent:
		return "unsent"
	case p.Waits == RollWaitsTurn:
		return "turn"
	case p.Waits == RollWaitsWork && p.Work == ScheduledWork:
		return "loop"
	case p.Waits == RollWaitsWork:
		return "work"
	case p.Waits == RollWaitsProgram:
		return "program"
	case p.Waits == RollWaitsReach:
		return "reach"
	}
	return "now"
}

func (w RollingWords) waitWords(g *RollingGroup) {
	if len(g.PaneIDs) == 1 {
		for _, p := range w.View.Waiting {
			if p.PaneID == g.PaneIDs[0] {
				g.Title, g.Line = w.Who(p.PaneID), w.RowState(p)
			}
		}
		return
	}
	many := w.many(g.PaneIDs)
	switch g.Key {
	case "answer":
		g.Title = many + " wait for your answer"
	case "unsent":
		g.Title = many + " wait for you to send what you typed"
	case "turn":
		g.Title = many + " at their turn's end"
		var first time.Time
		for _, id := range g.PaneIDs {
			if ag, ok := w.S.AgentForPane(id); ok && !ag.TurnAt.IsZero() && (first.IsZero() || ag.TurnAt.Before(first)) {
				first = ag.TurnAt
			}
		}
		if !first.IsZero() {
			g.Line = "the longest " + minutesWords(w.Now.Sub(first))
		}
	case "loop":
		g.Title = many + " wait for their /loop or cron"
	case "work":
		g.Title = many + " wait for their work in the background"
	case "program":
		g.Title = many + " wait for what runs in them to end"
	case "reach":
		g.Title = many + " wait for " + w.answers(w.View.Place) + " to answer"
	case "major":
		g.Title = many + " wait for everything there to restart"
	default:
		g.Title = many + " restart now"
	}
}

func (w RollingWords) many(panes []ID) string {
	agents, shells := 0, 0
	space, one := "", true
	for _, id := range panes {
		if w.S.agentByPane(id) != nil {
			agents++
		} else {
			shells++
		}
		at, ok := w.S.idxPane(id)
		switch {
		case !ok:
		case space == "":
			space = w.S.Spaces[at.sp].Name
		case space != w.S.Spaces[at.sp].Name:
			one = false
		}
	}
	noun := "tabs"
	switch {
	case shells == 0:
		noun = "agents"
	case agents == 0:
		noun = "shells"
	}
	s := fmt.Sprintf("%d %s", len(panes), noun)
	if one && space != "" {
		s += " in " + space
	}
	return s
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
	case p.Waits == RollCant:
		return p.Cant.Until
	case p.Waits == RollDidntStart:
		return "its start goes through"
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

func (w RollingWords) Who(pane ID) string { return w.S.rollWho(pane) }

func (w RollingWords) where(pane ID) string {
	sp, wt, _, ok := w.S.Pane(pane)
	if !ok {
		return "a closed tab"
	}
	return sp.Name + " / " + wt.DisplayName()
}

func (w RollingWords) RowState(p RollingPane) string {
	switch {
	case p.Waits == RollCant:
		return "can't restart: " + p.Cant.Why
	case p.Waits == RollDidntStart:
		return "Didn't start"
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
		return "starting again"
	case p.Waits == RollWaitsWork && p.Work == ScheduledWork:
		return "waits for its /loop or cron"
	case p.Waits == RollWaitsWork:
		return p.Work + " · waits"
	case p.Waits == RollWaitsUnsent:
		return "waits for you to send what you typed"
	case p.Waits == RollWaitsReach:
		return "waits for " + w.answers(w.S.placeOfPane(p.PaneID)) + " to answer"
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
	case p.Waits == RollCant:
		return who + " can't restart: " + p.Cant.Why + ". It keeps running."
	case p.Waits == RollDidntStart:
		return who + " didn't start after its restart: its tab has Try Again."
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
	for k := range a.s.Rolling {
		r := &a.s.Rolling[k]
		i := slices.IndexFunc(a.s.Notices, func(n Notice) bool { return n.Kind == RollingNoticeKind && n.RemEnvID == r.Place })
		if len(r.Waiting) == 0 {
			if i >= 0 {
				a.s.Notices = slices.Delete(a.s.Notices, i, i+1)
				changed = true
			}
			continue
		}
		v := a.s.rollingView(*r)
		title := RollingTitle(a.s, v) + " restart when idle"
		remind := &Reminder{Kind: RemindRolling, Subject: r.Place, To: r.Version.String()}
		if i < 0 {
			a.s.Notices = append(a.s.Notices, Notice{ID: a.s.newID("notice"), Kind: RollingNoticeKind, RemEnvID: r.Place, Hidden: true})
			i = len(a.s.Notices) - 1
			changed = true
		}
		n := &a.s.Notices[i]
		if n.Title != title || n.Info || n.Remind == nil || *n.Remind != *remind {
			n.Title, n.Info, n.NoNotNow, n.Remind, n.Until = title, false, true, remind, time.Time{}
			n.Actions = []NoticeAction{
				{Label: "Hide", Cmd: SetNoticeHidden{Hidden: true}, Plain: true},
				{Label: RestartNowLabel, Cmd: AskForceRolling{Place: r.Place}},
			}
			changed = true
		}
		tell := false
		for _, p := range v.Waiting {
			if !p.NeedsYou() {
				continue
			}
			key := ID("cant:" + string(p.PaneID))
			if p.Waits == RollDidntStart {
				key = ID("didnt:" + string(p.PaneID))
			}
			if !slices.Contains(r.Told, key) {
				r.Told = append(r.Told, key)
				tell = true
			}
		}
		if !r.EndTold && rollLeft(v) {
			r.EndTold, tell = true, true
		}
		if _, put := a.s.ReminderOf(RemindRolling, r.Place); tell && n.Hidden && !put {
			n.Hidden = false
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

const RestartNowLabel = "Restart Now…"

func rollLeft(v RollingView) bool {
	need := false
	for _, p := range v.Waiting {
		if !p.left() {
			return false
		}
		need = need || !p.Major
	}
	return need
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

func (s *State) updateFollows(n Notice) Notice {
	p := n.Progress
	if n.Kind != RemEnvUpdateKind || n.RemEnvID == "" || p == nil || p.Running || p.Failed() || n.Body == "" {
		return n
	}
	v, ok := s.RollingAt(n.RemEnvID)
	if !ok || v.Finished() || v.Version != s.PlaceVersionNow(n.RemEnvID) || v.StartedAt.Before(p.Started) {
		return n
	}
	w := RollingWords{S: s, View: v}
	if body, ok := strings.CutSuffix(n.Body, " kept working."); ok {
		n.Body = body + " kept working; " + w.Follows(false) + "."
		return n
	}
	n.Body += " " + w.Follows(true) + "."
	return n
}

func rollCount(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}
