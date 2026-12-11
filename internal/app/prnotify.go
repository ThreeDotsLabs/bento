package app

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/notify"
)

const prAwayID core.ID = "pr:away"

func prChecksPingID(k core.PRKey) core.ID { return core.PRPingID(k) + ":checks" }

func (a *App) prNews(now time.Time, spaceID core.ID, r prRead) (hot bool) {
	sp, ok := a.State.Space(spaceID)
	if !ok {
		return false
	}
	mem := a.State.PRMemoryOf(spaceID)
	st := a.State.Settings
	next, events := prDetect(mem, r, st)
	a.apply(now, core.RememberPRs{Memory: next})
	open := map[int]bool{}
	for _, pr := range r.open {
		open[pr.Number] = true
	}
	for _, n := range slices.Clone(a.State.PRNews) {
		if n.PR.SpaceID == spaceID && !open[n.PR.Number] {
			a.apply(now, core.ReadPR{PR: n.PR})
		}
	}
	if st.PRNotifyOff {
		return false
	}
	hot = next.Push != nil
	for _, m := range next.PRs {
		hot = hot || m.Watched()
	}
	for _, pr := range r.open {
		hot = hot || (pr.OwnedBy(r.viewer) && (pr.Checks == "PENDING" || pr.ChecksSummary.Pending > 0))
	}
	var away time.Duration
	if gap := r.now.Sub(mem.ReadAt); !mem.ReadAt.IsZero() && gap > PRAwayAfter {
		away = gap
	}
	a.tellPRs(now, sp, events, away)
	return hot
}

func (a *App) tellPRs(now time.Time, sp core.Space, events []prEvent, away time.Duration) {
	seen := a.State.PRSeen()
	w := a.spaceWords(sp.ID)
	var loud, pushes []core.Ping
	prs := map[int]bool{}
	acts := map[core.ID]notify.ToastAction{}
	for _, ev := range events {
		key := core.PRKey{SpaceID: sp.ID, Number: ev.number}
		p := prPing(sp, ev)
		acts[p.ID] = prToastAction(sp, ev)
		if ev.push {
			if a.tellPush(now, p, ev) {
				pushes = append(pushes, p)
			}
			continue
		}
		switch {
		case ev.retract:
			a.apply(now, core.DismissPing{ID: p.ID})
			a.apply(now, core.EndHistory{Stack: core.PRPingID(key), News: core.NewsFailed, Gone: "Pushed again"})
			a.apply(now, core.DropPRNews{PR: key, Kind: core.NewsFailed})
			continue
		case ev.kind == core.NewsPassed:
			a.apply(now, core.EndHistory{Stack: core.PRPingID(key), News: core.NewsFailed, Gone: "Passing since " + now.Format("15:04")})
			a.apply(now, core.DropPRNews{PR: key, Kind: core.NewsFailed})
			if old, ok := a.pingOf(p.ID); ok && old.Shown {
				p.At, p.Shown, p.Until = now, true, now.Add(core.PingFade)
				a.apply(now, core.Ring{Ping: p})
			}
			continue
		case ev.quiet:
			if old, ok := a.pingOf(p.ID); ok {
				p.At, p.Shown, p.Until = old.At, old.Shown, old.Until
				a.apply(now, core.Ring{Ping: p})
			}
			continue
		case seen == key:
			continue
		}
		if !leftTheList(ev.kind) {
			a.apply(now, core.AddPRNews{PR: key, Text: ev.what, Kind: ev.kind, At: ev.at})
			if ev.kind == core.NewsApproved && len(sp.Worktrees) > 0 {
				wtID := sp.Worktrees[0].ID
				for i := range sp.Worktrees {
					if sp.Worktrees[i].PR.Number == ev.number {
						wtID = sp.Worktrees[i].ID
						break
					}
				}
				a.refreshPRDetail(wtID, ev.number)
			}
		}
		if a.State.PRMuted(key) {
			continue
		}
		loud = append(loud, p)
		prs[ev.number] = true
	}
	st := a.State.Settings
	for i, p := range pushes {
		a.ring(now, ringing{ping: p, sound: notify.PR, custom: st.SoundPR, silent: i > 0 || len(loud) > 0, toast: prToast(p, w)})
	}
	if len(loud) == 0 {
		return
	}
	if away > 0 && len(prs) > 1 {
		var cards []core.HistoryEntry
		var lines []string
		for _, p := range loud {
			cards = append(cards, historyOf(p, now))
			lines = append(lines, w.Ref(p.PR.Number)+" "+summaryWhat(p.What))
		}
		a.apply(now, core.RecordHistory{Entries: cards})
		p := core.Ping{ID: prAwayID, Kind: core.PingPR, News: core.NewsAway,
			Title: fmt.Sprintf("%d %s changed", len(prs), w.PRs), Where: sp.Name,
			What: "In the last " + agoText(away), Detail: nameList(lines)}
		parts := make([]notify.Part, len(loud))
		for i, l := range loud {
			parts[i] = a.toastPart(ringing{sound: notify.PR, toast: notify.Toast{ID: string(l.ID)}}, l)
		}
		a.ring(now, ringing{ping: p, sound: notify.PR, custom: st.SoundPR, unrecorded: true,
			toast: notify.GroupToast(string(p.ID), parts)})
		return
	}
	for i, p := range loud {
		t := prToast(p, w)
		t.Action = acts[p.ID]
		a.ring(now, ringing{ping: p, sound: notify.PR, custom: st.SoundPR, silent: i > 0, toast: t})
	}
}

var prSendAction = notify.ToastAction{ID: "send", Title: "Send to Agent…"}

var prStartAction = notify.ToastAction{ID: "start", Title: "Start Work on This…"}

func prToastAction(sp core.Space, ev prEvent) notify.ToastAction {
	if ev.kind != core.NewsFailed || ev.push || ev.branch == "" {
		return notify.ToastAction{}
	}
	for _, w := range sp.Worktrees {
		if w.Branch == ev.branch {
			return prSendAction
		}
	}
	return prStartAction
}

func (a *App) tellPush(now time.Time, p core.Ping, ev prEvent) (rings bool) {
	switch {
	case ev.retract:
		a.apply(now, core.DismissPing{ID: p.ID})
		a.apply(now, core.EndHistory{Stack: p.ID, News: core.NewsPushFailed, Gone: "Pushed again"})
	case ev.quiet:
		if old, ok := a.pingOf(p.ID); ok {
			p.At, p.Shown, p.Until = old.At, old.Shown, old.Until
			a.apply(now, core.Ring{Ping: p})
		}
	default:
		return true
	}
	return false
}

func leftTheList(k core.NewsKind) bool {
	switch k {
	case core.NewsMerged, core.NewsClosed, core.NewsAfterMerge, core.NewsMergePassed:
		return true
	}
	return false
}

func prPing(sp core.Space, ev prEvent) core.Ping {
	key := core.PRKey{SpaceID: sp.ID, Number: ev.number}
	p := core.Ping{ID: core.PRPingID(key), Kind: core.PingPR, News: ev.kind, PR: key, Focus: ev.focus,
		Title: ev.title, Where: sp.Name, What: ev.what, Detail: ev.detail, Quote: ev.quote}
	if ev.branch != "" {
		p.Where += " · " + ev.branch
	}
	if ev.push {
		p.ID, p.PR, p.URL = core.PushPingID(sp.ID), core.PRKey{}, ev.url
		return p
	}
	switch ev.kind {
	case core.NewsFailed, core.NewsPassed, core.NewsChecksPassed, core.NewsAfterMerge, core.NewsMergePassed:
		p.ID = prChecksPingID(key)
	}
	return p
}

func prToast(p core.Ping, w forge.Words) notify.Toast {
	body := p.Detail
	if body == "" {
		body = p.Where
	}
	sub := p.Title
	if !p.PR.IsZero() {
		sub = w.Ref(p.PR.Number) + " " + p.Title
	}
	return notify.Toast{ID: string(p.ID), Title: upperFirst(p.What), Subtitle: sub, Body: body}
}

func (a *App) pingOf(id core.ID) (core.Ping, bool) {
	for _, p := range a.State.Pings {
		if p.ID == id {
			return p, true
		}
	}
	return core.Ping{}, false
}

func historyOf(p core.Ping, now time.Time) core.HistoryEntry {
	return core.HistoryEntry{Stack: p.Stack(), Kind: p.Kind, News: p.News, At: now, Title: p.Title, Where: p.Where, What: p.What, Detail: p.Detail,
		AgentID: p.AgentID, CardID: p.CardID, Concierge: p.Concierge, PR: p.PR, Focus: p.Focus, URL: p.URL, Asks: p.Asks, PaneID: p.PaneID}
}

func summaryWhat(s string) string {
	if s == "" || strings.HasPrefix(s, "Checks") {
		return strings.ToLower(s)
	}
	return s
}

func upperFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
