package app

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/localcmd"
	"github.com/ThreeDotsLabs/bento/internal/notify"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
)

type ringing struct {
	ping               core.Ping
	sound              notify.Kind
	custom             string
	toast              notify.Toast
	test               bool
	silent, unrecorded bool
	balloon, always    bool
}

const SoundGap = time.Second

func (a *App) ring(now time.Time, r ringing) {
	st := a.State.Settings
	p := r.ping
	e := notify.Entry{At: now, Event: "ring", Key: string(p.ID), Kind: p.Kind.String(), Title: p.Title, Where: p.Where,
		Focused: a.windowFocused, Test: r.test, Sound: "off", Toast: "off", Notice: "off", Pulse: "off"}
	var hist core.ID
	if !r.test && !r.unrecorded {
		a.apply(now, core.RecordHistory{Entries: []core.HistoryEntry{historyOf(p, now)}})
		if h := a.State.History; len(h) > 0 {
			hist = h[len(h)-1].ID
		}
	}
	if !r.test && st.Muted(now) {
		e.Result = "paused"
		a.Notify.Log.Record(e)
		if p.Kind == core.PingShell && a.mutedShellNotice(now, r) {
			e.Notice = "shown"
		}
		return
	}
	toasts := a.Toaster != nil && !r.test && !st.ToastOff && !a.windowFocused
	joins := toasts && a.joins(now)
	switch {
	case (!r.test && st.SoundOff) || r.silent || a.Player == nil:
	case joins && (r.sound != notify.Input || a.toasts.open.asked):
		e.Sound = "together"
	case joins && !a.toasts.open.replaces:
		later := r
		a.toasts.open.asked, a.toasts.open.ask = true, &later
		e.Sound = "with the rest"
	case !joins && !r.test && !a.soundAt.IsZero() && now.Sub(a.soundAt) >= 0 && now.Sub(a.soundAt) < SoundGap:
		e.Sound = "together"
	default:
		if joins {
			a.toasts.open.asked = true
		}
		e.Sound, a.soundAt = "played", now
		if err := a.Player.Play(r.sound, r.custom); err != nil {
			e.Sound, e.Error = "failed", err.Error()
		}
	}
	var err error
	switch {
	case a.Toaster == nil:
	case r.test:
		e.Toast, err = a.postToast(now, r.toast)
	case toasts:
		e.Toast, err = a.gather(now, r, p, hist)
	case !st.ToastOff:
		e.Toast = "in-front"
	}
	if err != nil {
		e.Error = err.Error()
	}
	p.At = now
	p.Shown = r.test || ((a.windowFocused || r.always) && !st.NoticeOff && !r.balloon)
	if p.Shown && fades(p) {
		p.Until = now.Add(core.PingFade)
	}
	p.Foot = p.Kind == core.PingPR && p.Shown && !st.PRNotifyIntroduced
	pulses := !st.PulseOff && (p.AgentID != "" || p.Concierge || !p.PR.IsZero())
	if p.Shown {
		e.Notice = "shown"
	}
	if pulses {
		e.Pulse = "on"
	}
	a.Notify.Log.Record(e)
	a.PerfEvent(now, "notification", p.Title)
	if !p.Shown && !pulses {
		return
	}
	a.apply(now, core.Ring{Ping: p})
}

func (a *App) tickDock() {
	if a.DockBadge == nil {
		return
	}
	n := 0
	if !a.State.Settings.DockBadgeOff {
		n = a.State.WaitingCount()
	}
	if a.dockSaid && n == a.dockShown {
		return
	}
	a.dockSaid, a.dockShown = true, n
	a.DockBadge(n)
}

func (a *App) NoticesDrawn(now time.Time, ids []core.ID) {
	for _, id := range ids {
		i := slices.IndexFunc(a.State.Pings, func(p core.Ping) bool { return p.ID == id })
		if i < 0 {
			a.accountNoticeDrawn(now, id)
			continue
		}
		p := a.State.Pings[i]
		if at, ok := a.noticesDrawn[id]; ok && at.Equal(p.At) {
			continue
		}
		if a.noticesDrawn == nil {
			a.noticesDrawn = map[core.ID]time.Time{}
		}
		a.noticesDrawn[id] = p.At
		a.Notify.Log.Record(notify.Entry{At: now, Event: "notice", Key: string(id), Kind: p.Kind.String(), Title: p.Title, Result: "drawn", Focused: a.windowFocused})
	}
}

func (a *App) accountNoticeDrawn(now time.Time, id core.ID) {
	i := slices.IndexFunc(a.State.Notices, func(n core.Notice) bool { return n.ID == id && n.Kind == core.AccountKeyNotice })
	if i < 0 || a.Notify == nil {
		return
	}
	n := a.State.Notices[i]
	said := n.Title + "\n" + n.Body
	if a.accountNoticesDrawn[id] == said {
		return
	}
	if a.accountNoticesDrawn == nil {
		a.accountNoticesDrawn = map[core.ID]string{}
	}
	a.accountNoticesDrawn[id] = said
	a.Notify.Log.Record(notify.Entry{At: now, Event: "notice", Key: string(n.AccountID), Kind: core.AccountKeyNotice, Title: n.Title, Result: "drawn", Focused: a.windowFocused})
}

func (a *App) noticesGone(now time.Time, ev core.PingsGone) {
	for _, p := range ev.Pings {
		at, drawn := a.noticesDrawn[p.ID]
		drawn = drawn && at.Equal(p.At)
		delete(a.noticesDrawn, p.ID)
		if !p.Shown {
			continue
		}
		e := notify.Entry{At: now, Event: "notice", Key: string(p.ID), Kind: p.Kind.String(), Title: p.Title, Result: ev.Why, Notice: "never drawn", Focused: a.windowFocused}
		if drawn {
			e.Notice = "drawn"
		}
		a.Notify.Log.Record(e)
	}
}

func fades(p core.Ping) bool {
	if p.Kind == core.PingPR {
		return !p.News.Stays()
	}
	if p.Kind == core.PingShell {
		return p.Shell != nil && p.Shell.Wait == "" && p.Shell.End.Kind.Fades()
	}
	return p.Kind == core.PingDone || p.Kind == core.PingUsage || p.Kind == core.PingTest
}

func (a *App) toastFailed(now time.Time, err error) {
	a.PerfEvent(now, "notification failed", err.Error())
	if a.toastFailedSaid {
		return
	}
	a.toastFailedSaid = true
	if refused := (*notify.RefusedError)(nil); errors.As(err, &refused) {
		a.apply(now, core.AddNotice{Notice: core.Notice{
			Title: "System notifications aren't showing",
			Body:  "macOS refused them" + notify.Because(refused.Why) + ". Allow Bento in System Settings › Notifications.",
		}})
		return
	}
	a.apply(now, core.AddNotice{Notice: core.Notice{
		Title: "Desktop notification failed",
		Body:  errThen(err, "Settings › Notifications › Send a Test checks them."),
	}})
}

func (a *App) ringDue(now time.Time, ev notify.Event) {
	st := a.State.Settings
	custom := st.SoundInput
	if ev.Kind == notify.Done {
		custom = st.SoundDone
	}
	asks := false
	if ag, ok := a.State.Agent(ev.Key); ok && ev.Kind == notify.Done && ag.Verdict == localcmd.VerdictAsks {
		asks, custom = true, st.SoundInput
	}
	refused, isRefused := core.RefusedView{}, false
	if ag, ok := a.State.Agent(ev.Key); ok && ev.Kind == notify.Done {
		if refused, isRefused = a.State.RefusedTurn(&ag); isRefused {
			asks, custom = true, st.SoundInput
		}
	}
	skipped := func() {
		a.Notify.Log.Record(notify.Entry{At: now, Event: "skip", Key: string(ev.Key), Kind: ev.Kind.String(), Result: "gone"})
	}
	t, ok := a.toast(ev)
	if !ok {
		skipped()
		return
	}
	r := ringing{sound: ev.Kind, custom: custom, toast: t}
	if asks {
		r.sound = notify.Input
	}
	if cardID, ok := strings.CutPrefix(string(ev.Key), "card:"); ok {
		p, ok := a.cardPing(core.ID(cardID))
		if !ok {
			skipped()
			return
		}
		r.ping = p
		a.overviewRinging(now, &r, true)
		a.ring(now, r)
		return
	}
	ag, ok := a.State.Agent(ev.Key)
	if !ok {
		skipped()
		return
	}
	title, where := a.agentPlace(ag)
	what, detail := a.State.WaitingFor(&ag).Words()
	if what == "" {
		what = "Needs your input"
	}
	r.ping = core.Ping{ID: ag.ID, AgentID: ag.ID, Kind: core.PingInput, Title: title, Where: where, What: what, Detail: detail}
	if ev.Kind != notify.Done && a.State.WaitKindOf(&ag) == core.WaitHold {
		r.ping.HoldAsks = true
		a.holdRang(ag)
	}
	if ev.Kind == notify.Done {
		r.ping.Kind, r.ping.What, r.ping.Detail = core.PingDone, "Finished", ""
	}
	if asks {
		r.ping.Kind, r.ping.Asks = core.PingInput, true
		r.ping.What, r.ping.Detail = core.Waiting{Kind: core.WaitQuestion, Detail: ag.LeftLine}.Words()
	}
	if isRefused {
		r.ping.What, r.ping.Detail = "Needs you", oswords.Say(refused.Says)
	}
	a.overviewRinging(now, &r, ev.Kind == notify.Input || asks)
	a.ring(now, r)
}

const overviewQuiet = 30 * time.Second

func (a *App) overviewRinging(now time.Time, r *ringing, ask bool) {
	if !a.State.Overview.Open {
		return
	}
	if !a.windowFocused {
		if ask && a.DockBounce != nil {
			a.DockBounce()
		}
		return
	}
	r.balloon = true
	if !ask || a.State.InFront() != "" || now.Sub(a.OverviewHandsAt) < overviewQuiet {
		r.silent = true
	}
}

func (a *App) describeNotification(key core.ID) notify.Detail {
	d := notify.Detail{Active: a.activePlace()}
	if cardID, ok := strings.CutPrefix(string(key), "card:"); ok {
		if p, ok := a.cardPing(core.ID(cardID)); ok {
			d.Title, d.Where = p.Title, p.Where
		}
		return d
	}
	ag, ok := a.State.Agent(key)
	if !ok {
		return d
	}
	d.Title, d.Where = a.agentPlace(ag)
	d.Waiting = ag.Waiting.Kind.String()
	d.Tab = string(ag.WorktreeID) + "/" + string(ag.TabID)
	return d
}

func (a *App) activePlace() string {
	if a.State.Overview.Open {
		if tab, ok := a.State.TabOfPane(a.State.InFront()); ok {
			if _, wt, _, ok := a.State.Pane(a.State.InFront()); ok {
				return string(wt.ID) + "/" + string(tab.ID)
			}
		}
		return "overview/"
	}
	place := string(a.State.ActiveWorktreeID) + "/"
	if tab, ok := a.State.ActiveTab(); ok {
		place += string(tab.ID)
	}
	return place
}

func (a *App) logHook(now time.Time, ev agent.Event, ag core.Agent, st core.Status, result string) {
	if a.Notify.Log == nil || (result == "applied" && st == ag.Status) {
		return
	}
	e := notify.Entry{At: now, Event: "hook", Key: string(ag.ID), Hook: ev.Hook, Notification: ev.Notification,
		Tool: ev.ToolName, Session: ev.SessionID, Subagent: ev.AgentID, From: ag.Status.String(), Status: st.String(), Result: result}
	a.Notify.Log.Record(e)
}

func (a *App) agentPlace(ag core.Agent) (title, where string) {
	sp, _ := a.State.Space(ag.SpaceID)
	where = sp.Name
	for _, wt := range sp.Worktrees {
		if wt.ID != ag.WorktreeID {
			continue
		}
		where += " · " + wt.DisplayName()
		for _, t := range wt.Tabs {
			if t.ID == ag.TabID {
				title = t.Title
			}
		}
	}
	if title == "" {
		title = where
	}
	return title, where
}

func (a *App) cardPing(id core.ID) (core.Ping, bool) {
	card, ok := a.State.Card(id)
	if !ok || !card.Open() {
		return core.Ping{}, false
	}
	n := len(card.Items)
	what := fmt.Sprintf("Wants to make changes · %d item", n)
	if n != 1 {
		what += "s"
	}
	p := core.Ping{ID: "card:" + id, Kind: core.PingApproval, CardID: id, What: what}
	switch {
	case card.Caller == core.CallerConcierge:
		p.Concierge, p.Title = true, "Concierge"
	default:
		p.Title = card.CallerName
		if ag, ok := a.State.AgentForPane(card.Caller); ok {
			var title string
			title, p.Where = a.agentPlace(ag)
			p.AgentID = ag.ID
			if p.Title == "" {
				p.Title = title
			}
		}
		if p.Title == "" {
			p.Title = a.callerName(card.Caller)
		}
	}
	return p, true
}

func (a *App) ringUsage(now time.Time, ev core.UsageAlert) {
	title, body := ev.Text(now)
	id := usagePingID(ev.AccountID)
	a.ring(now, ringing{
		ping:  core.Ping{ID: core.ID(id), Kind: core.PingUsage, Title: title, What: body},
		sound: notify.Usage, custom: a.State.Settings.SoundUsage,
		toast: notify.Toast{ID: id, Title: title, Body: body},
	})
}

func usagePingID(account core.ID) string {
	if account == "" || account == core.TerminalAccountID(core.AgentClaude) {
		return "usage"
	}
	return "usage:" + string(account)
}

func (a *App) ringTest(now time.Time) {
	const what = "This is how an agent tells you it finished"
	a.ring(now, ringing{
		ping:  core.Ping{ID: "test", Kind: core.PingTest, Title: "Test notification", What: what},
		sound: notify.Done, custom: a.State.Settings.SoundDone,
		toast: notify.Toast{ID: "test", Title: "bento", Body: what}, test: true,
	})
}

func (a *App) tickPings(now time.Time) {
	if end, ok := a.State.NextPingExpiry(); ok && !now.Before(end) {
		a.apply(now, core.ExpirePings{At: now})
	}
	if !a.ConciergeShown {
		return
	}
	for _, p := range a.State.Pings {
		if p.Concierge {
			a.apply(now, core.DismissPing{ID: p.ID})
			return
		}
	}
}

var notifyPermissions = map[notify.Permission]core.NotifyPermission{
	notify.PermissionNotAsked: core.NotifyNotAsked,
	notify.PermissionDenied:   core.NotifyDenied,
	notify.PermissionGranted:  core.NotifyAllowed,
}

func (a *App) readNotifyPermission(now time.Time) {
	if to := notifyPermissions[notify.PermissionOf(a.Toaster)]; to != a.State.NotifyPermission {
		a.apply(now, core.SetNotifyPermission{To: to})
	}
}

func (a *App) tickNotifyPermission(now time.Time) {
	listed := a.ConciergeShown && a.State.SuggestionListed(core.SuggestMissedWait)
	if listed || a.State.SuggestionWaits(core.SuggestMissedWait) {
		a.readNotifyPermission(now)
	}
}

func (a *App) turnOnNotifications(now time.Time) {
	switch notify.PermissionOf(a.Toaster) {
	case notify.PermissionGranted, notify.PermissionNotNeeded:
	case notify.PermissionNotAsked, notify.PermissionPending:
		a.Toaster.(notify.Asker).Ask()
	default:
		a.openNotificationSettings(now)
	}
}

func (a *App) openNotificationSettings(now time.Time) {
	if a.NotificationSettings == nil {
		return
	}
	if err := a.NotificationSettings(); err != nil {
		a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Notification settings did not open", Body: errSentence(err)}})
	}
}
