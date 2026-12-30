package app

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/notify"
)

type toasts struct {
	open  *toastGroup
	shows map[string]bannerShows
	order []string
	rest  int
}

const showsMax = 64

type bannerShows struct {
	click string
	one   bool
}

type toastGroup struct {
	id       string
	opened   time.Time
	replaces bool
	parts    []gathered
	shown    []string
	asked    bool
	ask      *ringing
}

type gathered struct {
	part   notify.Part
	toast  notify.Toast
	stack  core.ID
	hist   core.ID
	ping   core.Ping
	notice bool
}

func (a *App) joins(now time.Time) bool {
	g := a.toasts.open
	return g != nil && !now.Before(g.opened) && now.Before(g.opened.Add(notify.GroupWindow))
}

func (a *App) gather(now time.Time, r ringing, p core.Ping, hist core.ID) (result string, err error) {
	if a.cardOver(hist) {
		hist = ""
	}
	g := gathered{part: a.toastPart(r, p), toast: r.toast, stack: p.Stack(), hist: hist, ping: p, notice: !r.balloon}
	if !a.joins(now) {
		a.endToastGroup(now)
		a.toasts.open = &toastGroup{id: r.toast.ID, opened: now, replaces: notify.Replaces(a.Toaster),
			parts: []gathered{g}, shown: []string{g.part.Key}, asked: g.part.Asks}
		a.toasts.forget(r.toast.ID)
		return a.postToast(now, r.toast)
	}
	open := a.toasts.open
	if i := slices.IndexFunc(open.parts, func(o gathered) bool { return o.part.Key == g.part.Key }); i >= 0 {
		open.parts[i] = g
	} else {
		open.parts = append(open.parts, g)
	}
	if !open.replaces {
		return "held", nil
	}
	return a.showToastGroup(now, open, true)
}

func (a *App) showToastGroup(now time.Time, g *toastGroup, force bool) (string, error) {
	live := a.liveParts(g.parts)
	keys := make([]string, len(live))
	for i, p := range live {
		keys[i] = p.part.Key
	}
	if !force && slices.Equal(keys, g.shown) {
		return "grouped", nil
	}
	g.shown = keys
	switch len(live) {
	case 0:
		a.toasts.forget(g.id)
		if w, ok := a.Toaster.(notify.Withdrawer); ok {
			w.Withdraw(g.id)
			return "withdrawn", nil
		}
		return "grouped", nil
	case 1:
		t := live[0].toast
		a.toasts.remember(g.id, bannerShows{click: t.ID, one: true})
		t.ID = g.id
		return a.postGroupToast(now, t)
	}
	a.toasts.remember(g.id, bannerShows{click: core.NotificationsClick(stacksOf(live))})
	return a.postGroupToast(now, notify.GroupToast(g.id, partsOf(live)))
}

func (a *App) postGroupToast(now time.Time, t notify.Toast) (string, error) {
	result, err := a.postToast(now, t)
	if result == "sent" {
		result = "grouped"
	}
	return result, err
}

func (a *App) liveParts(parts []gathered) []gathered {
	var live []gathered
	for _, p := range parts {
		if !a.cardOver(p.hist) {
			live = append(live, p)
		}
	}
	return live
}

func (a *App) cardOver(hist core.ID) bool {
	if hist == "" {
		return false
	}
	i := slices.IndexFunc(a.State.History, func(e core.HistoryEntry) bool { return e.ID == hist })
	return i < 0 || a.State.History[i].Dealt()
}

func (a *App) tickToasts(now time.Time) {
	g := a.toasts.open
	if g == nil {
		return
	}
	if !a.joins(now) {
		a.endToastGroup(now)
		return
	}
	if g.replaces && len(g.parts) > 1 {
		a.logGroup(now, g, a.showToastGroup)
	}
}

func (a *App) logGroup(now time.Time, g *toastGroup, show func(time.Time, *toastGroup, bool) (string, error)) {
	result, err := show(now, g, false)
	if result == "grouped" && err == nil {
		return
	}
	e := notify.Entry{At: now, Event: "group", Key: g.id, Toast: result, Focused: a.windowFocused}
	if err != nil {
		e.Error = err.Error()
	}
	a.Notify.Log.Record(e)
}

func (a *App) nextToastsWake() (time.Time, bool) {
	if g := a.toasts.open; g != nil && !g.replaces {
		return g.opened.Add(notify.GroupWindow), true
	}
	return time.Time{}, false
}

func (a *App) endToastGroup(now time.Time) {
	g := a.toasts.open
	a.toasts.open = nil
	if g == nil || g.replaces || len(g.parts) < 2 {
		return
	}
	rest := a.liveParts(g.parts[1:])
	if len(rest) == 0 {
		return
	}
	st := a.State.Settings
	e := notify.Entry{At: now, Event: "group", Key: g.id, Focused: a.windowFocused, Sound: "off", Toast: "off", Notice: "off"}
	defer func() { a.Notify.Log.Record(e) }()
	switch {
	case st.Muted(now):
		e.Result = "paused"
		return
	case a.windowFocused:
		e.Result = "in-front"
		a.restAsNotices(now, rest)
		e.Notice = "shown"
		return
	case st.ToastOff || a.Toaster == nil:
		return
	}
	if r := g.ask; r != nil && !st.SoundOff && a.Player != nil && slices.ContainsFunc(rest, func(p gathered) bool { return p.part.Asks }) {
		e.Sound, a.soundAt = "played", now
		if err := a.Player.Play(r.sound, r.custom); err != nil {
			e.Sound, e.Error = "failed", err.Error()
		}
	}
	t := rest[0].toast
	if len(rest) > 1 {
		a.toasts.rest++
		id := fmt.Sprintf("group-%d", a.toasts.rest)
		t = notify.GroupToast(id, partsOf(rest))
		a.toasts.remember(id, bannerShows{click: core.NotificationsClick(stacksOf(rest))})
	} else {
		a.toasts.forget(t.ID)
	}
	var err error
	e.Toast, err = a.postToast(now, t)
	if err != nil {
		e.Error = err.Error()
	}
}

func (a *App) restAsNotices(now time.Time, rest []gathered) {
	if a.State.Settings.NoticeOff {
		return
	}
	for _, g := range rest {
		if !g.notice {
			continue
		}
		p := g.ping
		p.At, p.Shown, p.Until = now, true, time.Time{}
		if fades(p) {
			p.Until = now.Add(core.PingFade)
		}
		a.apply(now, core.Ring{Ping: p})
	}
}

func (a *App) toastsInFront(now time.Time) {
	if a.toasts.open != nil {
		a.endToastGroup(now)
	}
}

func (a *App) postToast(now time.Time, t notify.Toast) (string, error) {
	var refused *notify.RefusedError
	switch err := a.Toaster.Toast(t); {
	case errors.Is(err, notify.ErrDenied):
		return "denied", nil
	case errors.Is(err, notify.ErrNoBundle):
		return "no bundle", nil
	case errors.As(err, &refused):
		a.toastFailed(now, err)
		return "refused", err
	case errors.Is(err, notify.ErrNotAsked):
		return "not asked", nil
	case err != nil:
		a.toastFailed(now, err)
		return "failed", err
	}
	return "sent", nil
}

func (a *App) ToastClicked(now time.Time, click string) string {
	a.toastsInFront(now)
	id, action := notify.CutAction(click)
	s, ok := a.toasts.shows[id]
	switch {
	case !ok:
		return click
	case s.one && action != "":
		return notify.ActionClick(s.click, action)
	}
	return s.click
}

func (a *App) withdrawToastOf(click string) {
	w, ok := a.Toaster.(notify.Withdrawer)
	if !ok {
		return
	}
	w.Withdraw(click)
	for id, s := range a.toasts.shows {
		if s.one && s.click == click {
			a.toasts.forget(id)
			w.Withdraw(id)
		}
	}
}

func (t *toasts) remember(id string, s bannerShows) {
	if t.shows == nil {
		t.shows = map[string]bannerShows{}
	}
	t.forget(id)
	t.shows[id] = s
	t.order = append(t.order, id)
	if len(t.order) > showsMax {
		delete(t.shows, t.order[0])
		t.order = t.order[1:]
	}
}

func (t *toasts) forget(id string) {
	if _, ok := t.shows[id]; !ok {
		return
	}
	delete(t.shows, id)
	t.order = slices.DeleteFunc(t.order, func(o string) bool { return o == id })
}

func partsOf(gs []gathered) []notify.Part {
	out := make([]notify.Part, len(gs))
	for i, g := range gs {
		out[i] = g.part
	}
	return notify.Ordered(out)
}

func stacksOf(gs []gathered) []core.ID {
	ordered := slices.Clone(gs)
	slices.SortStableFunc(ordered, func(x, y gathered) int {
		switch {
		case x.part.Asks == y.part.Asks:
			return 0
		case x.part.Asks:
			return -1
		}
		return 1
	})
	var out []core.ID
	for _, g := range ordered {
		if !slices.Contains(out, g.stack) {
			out = append(out, g.stack)
		}
	}
	return out
}

func (a *App) toastPart(r ringing, p core.Ping) notify.Part {
	part := notify.Part{Key: r.toast.ID, Asks: r.sound == notify.Input, Space: a.pingSpace(p), Name: p.Title, Detail: lowerFirst(p.What)}
	switch p.Kind {
	case core.PingInput:
		if p.AgentID == "" {
			part.Count, part.Detail = notify.Count{One: "alert", Many: "alerts"}, p.What
			break
		}
		part.Count = waitCount(p.What)
		if p.Detail != "" {
			part.Detail = p.Detail
		} else {
			part.Plain = true
		}
	case core.PingDone:
		part.Count, part.Detail, part.Plain = notify.Count{One: "finished", Many: "finished"}, "finished", true
	case core.PingApproval:
		part.Count = notify.Count{One: "wants to make changes", Many: "want to make changes"}
	case core.PingPR:
		part.Count, part.Plain = a.prCount(p)
		if !p.PR.IsZero() {
			part.Name = a.spaceWords(p.PR.SpaceID).Ref(p.PR.Number) + " " + p.Title
		}
		part.Detail = summaryWhat(p.What)
	case core.PingShell:
		part.Count = notify.Count{One: "command finished", Many: "commands finished"}
		switch {
		case p.Shell != nil && p.Shell.Wait != "":
			part.Count = notify.Count{One: "command may be waiting", Many: "commands may be waiting"}
		case p.Shell != nil && p.Shell.End.Kind.Failure():
			part.Count = notify.Count{One: "command failed", Many: "commands failed"}
		}
		part.Detail = p.What
	case core.PingUsage:
		part.Count, part.Detail = notify.Count{One: "usage alert", Many: "usage alerts"}, p.What
	case core.PingMessage:
		part.Count, part.Detail = notify.Count{One: "message", Many: "messages"}, p.What
	default:
		part.Count, part.Detail = notify.Count{One: "notification", Many: "notifications"}, p.What
	}
	return part
}

func waitCount(what string) notify.Count {
	switch {
	case what == "Needs permission":
		return notify.Count{One: "needs permission", Many: "need permission"}
	case strings.HasPrefix(what, "Asks"):
		return notify.Count{One: "asks a question", Many: "ask questions"}
	case what == "Plan ready":
		return notify.Count{One: "plan ready", Many: "plans ready"}
	case what == "Needs a sign-in":
		return notify.Count{One: "needs a sign-in", Many: "need a sign-in"}
	}
	return notify.Count{One: "needs you", Many: "need you"}
}

func (a *App) prCount(p core.Ping) (notify.Count, bool) {
	prs := a.spaceWords(p.PR.SpaceID).PRs
	switch p.News {
	case core.NewsFailed:
		return notify.Count{One: "checks failed", Many: "checks failed", On: prs}, true
	case core.NewsChecksPassed, core.NewsPassed, core.NewsMergePassed:
		return notify.Count{One: "checks passed", Many: "checks passed", On: prs}, true
	case core.NewsPushFailed:
		return notify.Count{One: "push failed checks", Many: "pushes failed checks"}, false
	case core.NewsPushPassed:
		return notify.Count{One: "push passed checks", Many: "pushes passed checks"}, false
	}
	w := a.spaceWords(p.PR.SpaceID)
	return notify.Count{One: w.PR + " update", Many: w.PR + " updates"}, false
}

func (a *App) pingSpace(p core.Ping) string {
	var id core.ID
	switch {
	case !p.PR.IsZero():
		id = p.PR.SpaceID
	case p.AgentID != "":
		if ag, ok := a.State.Agent(p.AgentID); ok {
			id = ag.SpaceID
		}
	case p.PaneID != "":
		if sp, _, _, ok := a.State.Pane(p.PaneID); ok {
			id = sp.ID
		}
	default:
		if s, ok := strings.CutPrefix(string(p.ID), "push:"); ok {
			id = core.ID(s)
		}
	}
	if sp, ok := a.State.Space(id); ok {
		return sp.Name
	}
	return ""
}
