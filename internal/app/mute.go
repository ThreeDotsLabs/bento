package app

import (
	"fmt"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/notify"
)

func (a *App) tickMute(now time.Time) {
	st := a.State.Settings
	if !st.MuteEnded(now) {
		return
	}
	cards := a.State.CameWhileMuted()
	began, ended := st.MutedAt, st.MutedUntil
	a.apply(now, core.MuteNotifications{})
	if len(cards) == 0 {
		return
	}
	var waiting, news []string
	for _, e := range cards {
		if e.Waiting() {
			waiting = append(waiting, e.Title)
		} else {
			news = append(news, e.Title)
		}
	}
	p := core.Ping{ID: core.MuteEndedPingID, Kind: core.PingMute,
		Title: plural(len(cards), "notification", "notifications") + " while muted",
		What:  muteSpan(began, ended), Detail: muteDetail(waiting, news)}
	sound, custom := notify.Done, st.SoundDone
	if len(waiting) > 0 {
		sound, custom = notify.Input, st.SoundInput
	}
	a.ring(now, ringing{ping: p, sound: sound, custom: custom, unrecorded: true,
		toast: notify.Toast{ID: string(p.ID), Title: p.Title, Subtitle: p.What, Body: p.Detail}})
}

func (a *App) nextMuteWake() (time.Time, bool) {
	st := a.State.Settings
	return st.MutedUntil, !st.MuteNoEnd && !st.MutedUntil.IsZero()
}

func (a *App) remindMuted(now time.Time) {
	st := a.State.Settings
	if !st.MuteNoEnd || st.NoticeOff {
		return
	}
	detail := "Nothing will sound until you turn them back on."
	if n := len(a.State.CameWhileMuted()); n > 0 {
		detail = fmt.Sprintf("%d came since. %s", n, detail)
	}
	p := core.Ping{ID: core.StillMutedPingID, Kind: core.PingMute, Title: "Notifications are still muted",
		What: "Since " + sinceText(st.MutedAt, now), Detail: detail, At: now, Shown: true}
	if a.Notify.Log != nil {
		a.Notify.Log.Record(notify.Entry{At: now, Event: "ring", Key: string(p.ID), Kind: p.Kind.String(), Title: p.Title,
			Focused: a.windowFocused, Sound: "off", Toast: "off", Notice: "shown", Pulse: "off", Result: "muted"})
	}
	a.apply(now, core.Ring{Ping: p})
}

func muteDetail(waiting, news []string) string {
	var lines string
	if n := len(waiting); n > 0 {
		verb := "wait"
		if n == 1 {
			verb = "waits"
		}
		lines = fmt.Sprintf("%d %s for you · %s", n, verb, nameList(waiting))
	}
	if n := len(news); n > 0 {
		if lines != "" {
			lines += "\n"
		}
		lines += fmt.Sprintf("%d news · %s", n, nameList(news))
	}
	return lines
}

func muteSpan(began, ended time.Time) string {
	began, ended = began.Local(), ended.Local()
	from := began.Format("15:04")
	if y, m, d := began.Date(); began.IsZero() {
		return "Until " + ended.Format("15:04")
	} else if ey, em, ed := ended.Date(); y != ey || m != em || d != ed {
		from = began.Format("Jan 2, 15:04")
	}
	return from + " – " + ended.Format("15:04")
}

func sinceText(at, now time.Time) string {
	at, now = at.Local(), now.Local()
	day := func(t time.Time) time.Time {
		y, m, d := t.Date()
		return time.Date(y, m, d, 0, 0, 0, 0, time.Local)
	}
	switch days := int(day(now).Sub(day(at)).Hours()/24 + 0.5); {
	case days <= 0:
		return at.Format("15:04")
	case days == 1:
		return "yesterday, " + at.Format("15:04")
	}
	return at.Format("Jan 2, 15:04")
}
