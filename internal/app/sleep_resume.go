package app

import (
	"context"
	"log/slog"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
)

const ScheduleReadWait = time.Minute

func (a *App) readResumedSchedule(pane core.ID, session string) {
	ag, ok := a.State.AgentForPane(pane)
	if !ok || !core.PlainSessionID(session) {
		return
	}
	c, ok := a.convPlaceOf(pane)
	if !ok {
		return
	}
	tail, was := a.convTailAt(c, session+".jsonl"), ag.Schedule
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), ScheduleReadWait)
		defer cancel()
		sc, err := scheduleOfConversation(ctx, tail)
		if err != nil {
			slog.Warn("reading a resumed conversation's work for later", "pane", pane, "session", session, "err", err)
			return
		}
		a.post(func() { a.resumedSchedule(a.now(), pane, session, was, sc) })
	})
}

func scheduleOfConversation(ctx context.Context, tail convTail) (core.AgentSchedule, error) {
	var r agent.TranscriptSchedule
	var offset int64
	for {
		b, end, err := tail(ctx, offset)
		if err != nil {
			return core.AgentSchedule{}, err
		}
		if len(b) == 0 {
			return r.Schedule(), nil
		}
		_, _ = r.Write(b)
		offset = end
	}
}

func (a *App) resumedSchedule(now time.Time, pane core.ID, session string, was, sc core.AgentSchedule) {
	ag, ok := a.State.AgentForPane(pane)
	if !ok || a.paneSession(pane) != session || !ag.Schedule.Equal(was) {
		return
	}
	sc = sc.Until(now)
	if sc.Equal(ag.Schedule) {
		return
	}
	a.apply(now, core.AgentSetSchedule{AgentID: ag.ID, Schedule: sc})
}

func (a *App) readControllerSchedule(pane core.ID) {
	s := a.sessions.get(pane)
	ag, ok := a.State.AgentForPane(pane)
	if s == nil || !ok {
		return
	}
	r, ok := s.codex.(agent.ScheduleReader)
	if !ok {
		return
	}
	session, was := a.paneSession(pane), ag.Schedule
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), ScheduleReadWait)
		defer cancel()
		sc, err := r.Schedule(ctx)
		if err != nil {
			slog.Warn("reading an agent's work for later from its program", "pane", pane, "err", err)
			return
		}
		a.post(func() { a.resumedSchedule(a.now(), pane, session, was, sc) })
	})
}
