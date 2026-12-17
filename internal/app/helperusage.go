package app

import (
	"context"
	"log/slog"
	"math"
	"slices"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/helper"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

const helperUsageWait = 20 * time.Second

func (a *App) takeHelperUsage(reports []remenv.UsageReport) error {
	ctx, cancel := context.WithTimeout(a.closing, helperUsageWait)
	defer cancel()
	saved := func() error { return nil }
	err := a.onLoop(ctx, func() {
		fresh := afterReading(reports, a.State.HelperUsageTaken)
		if len(fresh) == 0 {
			return
		}
		a.countHelperUsage(fresh)
		a.takeCounts()
		last := fresh[len(fresh)-1]
		a.apply(a.now(), core.TookHelperUsage{Last: core.HelperReading{Seq: last.Seq, At: last.At, Term: last.TerminalID}})
		saved = a.flushSyncedPaced()
	})
	if err != nil {
		return err
	}
	return saved()
}

func (a *App) takeLiveHelperUsage(rel helper.Relay) {
	for {
		select {
		case <-rel.Gone:
			return
		case <-a.closing.Done():
			return
		case batch := <-rel.Usage:
			if len(batch) == 0 {
				continue
			}
			if err := a.takeHelperUsage(batch); err != nil {
				slog.Warn("bento couldn't count its helper's usage readings now: the helper keeps them", "err", err)
				continue
			}
			if rel.TookUsage != nil {
				_ = rel.TookUsage(batch[len(batch)-1].Seq)
			}
		}
	}
}

func afterReading(reports []remenv.UsageReport, last core.HelperReading) []remenv.UsageReport {
	if last.Seq == 0 && last.Term == "" {
		return reports
	}
	for i, r := range reports {
		if r.Seq == last.Seq && r.TerminalID == last.Term && r.At.Equal(last.At) {
			return reports[i+1:]
		}
	}
	return reports
}

func (a *App) countHelperUsage(reports []remenv.UsageReport) {
	if slices.ContainsFunc(reports, func(r remenv.UsageReport) bool { return r.Lost > 0 }) {
		a.Analytics.CountBy(analytics.Bento, func(u *reportpb.Usage) { u.KeepRunning.UsageReadingsDropped++ })
	}
	for _, r := range reports {
		if r.Lost > 0 {
			slog.Warn("bento's helper dropped usage readings over its bound while bento was closed", "lost", r.Lost)
		}
		a.countReport(a.helperPaneOfTerm(r.TerminalID), "", r)
	}
}

func (a *App) helperPaneOfTerm(term string) core.ID {
	if term == "" {
		return ""
	}
	for _, p := range a.State.KeptPanes() {
		if p.HelperTerm == term {
			return p.ID
		}
	}
	return ""
}

func (a *App) helperAllowances() []remenv.Allowance {
	var out []remenv.Allowance
	for _, p := range a.State.KeptPanes() {
		ag, ok := a.State.AgentForPane(p.ID)
		if !ok || p.HelperTerm == "" {
			continue
		}
		c := a.State.RemEnvAllowance(ag.ID, a.now())
		al := remenv.Allowance{TerminalID: p.HelperTerm, Held: c.Held, Sentence: c.Sentence, Limitless: c.Limitless, Left: math.Round(c.Left), AtLimit: c.AtLimit, Ended: c.Ended}
		if al.Limitless && a.budgetHolds(p.ID) {
			al = remenv.Allowance{TerminalID: p.HelperTerm, Held: true, Sentence: helperUnweighed}
		}
		out = append(out, al)
	}
	return out
}

const helperUnweighed = "bento: held at its budget, which bento can't weigh while it is closed. It goes on when bento opens."

func (a *App) tickHelperAllowances() {
	h := &a.helperRun
	h.relayMu.Lock()
	allow, sent := h.allow, h.allowSent
	h.relayMu.Unlock()
	if allow == nil {
		return
	}
	now := a.helperAllowances()
	if now == nil {
		now = []remenv.Allowance{}
	}
	if sent != nil && slices.Equal(now, sent) {
		return
	}
	h.relayMu.Lock()
	h.allowSent = now
	h.relayMu.Unlock()
	a.background(func() {
		h.sendMu.Lock()
		defer h.sendMu.Unlock()
		h.relayMu.Lock()
		latest, allow := h.allowSent, h.allow
		h.relayMu.Unlock()
		if allow != nil {
			_ = allow(latest)
		}
	})
}

func (a *App) handOverAllowances() {
	h := &a.helperRun
	h.relayMu.Lock()
	allow := h.allow
	h.relayMu.Unlock()
	if allow == nil || !a.keepsRunning() {
		return
	}
	now := a.helperAllowances()
	h.sendMu.Lock()
	defer h.sendMu.Unlock()
	_ = allow(now)
}
