package app

import (
	"context"
	"slices"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/remenvapi"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

func (a *App) handleRemEnvs(now time.Time, e core.Event) {
	switch e.(type) {
	case core.SettingsChanged, core.RemEnvAdded, core.RemEnvRemoved:
		a.remEnvFiles.dir.set(a.State.Settings.RemEnvs)
		a.remEnvFiles.clients.keepOnly(a.State.Settings.RemEnvs)
	}
	switch e.(type) {
	case core.UsageHoldChanged, core.BudgetsChanged, core.AccountUsageChanged:
		if len(a.State.Settings.RemEnvs) > 0 {
			a.sendAllowances()
		}
	}
	switch ev := e.(type) {
	case core.RemEnvChoreRetried:
		a.retryRemEnvChore(ev.ID)
	case core.RemoveServerAnywayAsked:
		a.askRemoveServerAnyway(ev.ID)
	case core.RemEnvChatGPTSignInAsked:
		a.HandOverRemEnvKey(ev.ID, ev.Account)
	case core.RemEnvOpencodeSignOutAsked:
		a.signOutRemEnvOpencode(a.now(), ev.ID)
	case core.RemEnvStartAsked:
		a.remEnvStartAsked(ev)
	case core.RemEnvUpdateWaitStopped:
		a.stopRemEnvWait(ev.ID)
	case core.RemEnvChoreCancelled:
		a.cancelRemEnvChore(ev.ID)
	case core.ReminderCame:
		if ev.Reminder.Kind == core.RemindRemEnvUpdate {
			a.remEnvReminderCame(ev.Reminder)
		}
	case core.RemEnvUpdateAsked:
		if ev.WhenIdle {
			a.refreshRemEnvAsked(ev.ID)
			return
		}
		a.UpdateRemEnvServer(ev.ID)
	}
}

func (a *App) CheckRemEnvUpdates() {
	for _, h := range a.State.Settings.RemEnvs {
		if h.Device == "" {
			a.apply(a.now(), core.GiveRemEnvDevice{ID: h.ID})
			h, _ = a.State.RemEnv(h.ID)
		}
		a.offerRemEnvUpdate(h)
		a.checkRemEnvSignIn(h)
	}
}

func (a *App) offerRemEnvUpdate(h core.RemEnv) {
	if h.Revision == 0 || a.RemEnvs.Carried == nil {
		return
	}
	c := a.RemEnvCarried(h.Facts.Arch)
	l, read := a.RemEnvLive(h.ID)
	switch due, other := remenv.UpdateDue(c, h.Revision, l.Hello); {
	case !due, !other && h.UpdateOffered >= c.Revision:
		return
	case other && (c.Signed || h.UpdateOfferedBuild == c.SHA256):
		return
	}
	if l.Doing != "" {
		return
	}
	now := a.now()
	u := a.remEnvUpdate(h, c, l, read)
	offered := core.OfferRemEnvUpdate{ID: h.ID, Revision: c.Revision}
	if c.Revision == h.Revision {
		u.OtherBuild, offered.SHA256 = c.SHA256, c.SHA256
	}
	n := core.RemEnvUpdateNotice(h, u)
	if _, put := a.State.ReminderOf(core.RemindRemEnvUpdate, h.ID); put {
		a.apply(now, core.MoveReminder{Of: *n.Remind})
	} else {
		a.apply(now, core.AddNotice{Notice: n})
	}
	a.apply(now, offered)
}

func (a *App) remEnvReminderCame(r core.Reminder) {
	h, ok := a.State.RemEnv(r.Subject)
	if !ok || h.Revision == 0 || a.RemEnvs.Carried == nil {
		return
	}
	c := a.RemEnvCarried(h.Facts.Arch)
	l, read := a.RemEnvLive(h.ID)
	if due, _ := remenv.UpdateDue(c, h.Revision, l.Hello); !due || l.Doing != "" {
		return
	}
	u := a.remEnvUpdate(h, c, l, read)
	if c.Revision == h.Revision {
		u.OtherBuild = c.SHA256
	}
	n := core.RemEnvUpdateNotice(h, u)
	if r.Late {
		n.WasDue = r.Due
	}
	a.apply(a.now(), core.AddNotice{Notice: n})
	a.RefreshRemEnv(h.ID)
}

func (a *App) remEnvUpdate(h core.RemEnv, c remenv.Carried, l remenv.Live, read bool) core.RemEnvUpdate {
	from := h.ServerVersion()
	if read && l.Hello.Revision != 0 {
		from = l.Hello.VersionOf()
	}
	handsOver := remenvapi.HandsOver(h.Revision, l.Hello.Capabilities, read)
	return core.RemEnvUpdate{Revision: c.Revision, To: c.VersionOf(), Signed: c.Signed,
		Effect:       a.State.UpdateEffectOf(h.ID, from, c.VersionOf(), core.RemEnvChanges, handsOver),
		CantHandOver: !handsOver,
		Agents:       l.Stats.Agents,
		Whose:        remenv.WhoseWords(remenv.MacsOf(l.Agents, h.Device))}
}

func (a *App) checkRemEnvSignIn(h core.RemEnv) {
	if h.Revision >= core.RemEnvUsageSince && a.RemEnvs.Link != nil {
		a.watchUsage(h)
		a.sendAllowances()
	}
	if h.Revision == 0 || a.RemEnvs.Link == nil {
		return
	}
	if a.State.PlaceIn(h.ID).PlansSignInHere() {
		a.readRemEnvPlans(h)
	}
	accounts := a.remEnvKeyBindings(a.State.RemEnvKeyAccounts())
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		if api, release, err := a.remEnvAPI(h); err == nil {
			defer release()
			a.checkKeys(ctx, api, h, accounts, false)
			a.checkRemEnvOpencode(ctx, api, h)
		}
	})
}

func (a *App) settleRemEnvRuns(at time.Time) {
	hold := core.RemEnvRunsHold(a.State.Notices)
	for _, n := range slices.Clone(a.State.Notices) {
		if n.Kind != core.RemEnvUpdateKind || n.RemEnvID == "" {
			continue
		}
		if p := n.Progress; p != nil && (p.Running || p.Failed()) {
			continue
		}
		switch {
		case hold && !n.Until.IsZero():
			n.Until, n.Held, n.Left = time.Time{}, false, 0
		case !hold && n.Until.IsZero():
			n.Until = at.Add(DoneNoticeFor)
		default:
			continue
		}
		a.apply(at, core.UpdateNotice{Notice: n})
	}
}
