package agent

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type ScheduleReader interface {
	Schedule(ctx context.Context) (core.AgentSchedule, error)
}

func ReadsSchedule(tool string) bool { return strings.HasPrefix(tool, "automation_") }

type opencodeAutomation struct {
	ID      string `json:"id"`
	Status  string `json:"status"`
	Trigger struct {
		Type string `json:"type"`
		Cron string `json:"cron"`
	} `json:"trigger"`
	NextDueAt int64 `json:"nextDueAt"`
	Expires   int64 `json:"expires"`
}

func opencodeSchedule(list []opencodeAutomation) core.AgentSchedule {
	sc := core.AgentSchedule{Called: "automation"}
	for _, a := range list {
		if a.Status != "active" || a.ID == "" {
			continue
		}
		job := core.ScheduledJob{ID: a.ID, Cron: a.Trigger.Cron}
		switch {
		case a.Trigger.Type == "at" && a.NextDueAt > 0:
			job.Ends = time.UnixMilli(a.NextDueAt)
		case a.Trigger.Type != "at" && a.Expires > 0:
			job.Ends = time.UnixMilli(a.Expires)
		}
		if a.NextDueAt > 0 {
			job.Next = time.UnixMilli(a.NextDueAt)
		}
		sc.Jobs = append(sc.Jobs, job)
	}
	return sc
}

func (s *OpencodeServer) Schedule(ctx context.Context) (core.AgentSchedule, error) {
	s.mu.Lock()
	id := s.snapshot.ThreadID
	s.mu.Unlock()
	if id == "" {
		return core.AgentSchedule{}, errors.New("OpenCode has no conversation open")
	}
	var list []opencodeAutomation
	if err := s.call(ctx, http.MethodGet, "/api/experimental/automation?sessionID="+url.QueryEscape(id), nil, &opencodeData{Data: &list}); err != nil {
		return core.AgentSchedule{}, err
	}
	return opencodeSchedule(list), nil
}
