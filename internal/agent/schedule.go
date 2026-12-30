package agent

import (
	"encoding/json"
	"slices"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

const (
	toolCronCreate     = "CronCreate"
	toolCronDelete     = "CronDelete"
	toolCronList       = "CronList"
	toolScheduleWakeup = "ScheduleWakeup"
)

func Schedules(tool string) bool {
	switch tool {
	case toolCronCreate, toolCronDelete, toolCronList, toolScheduleWakeup:
		return true
	}
	return false
}

func ScheduleAfter(ev Event, sc core.AgentSchedule) (core.AgentSchedule, bool) {
	if ev.Hook != HookPostToolUse || !Schedules(ev.ToolName) || len(ev.ToolResponse) == 0 {
		return sc, false
	}
	switch ev.ToolName {
	case toolCronCreate:
		var r cronJob
		if json.Unmarshal(ev.ToolResponse, &r) != nil || r.ID == "" {
			return sc, false
		}
		r.Cron = ev.ToolCron
		sc.Jobs = append(slices.DeleteFunc(slices.Clone(sc.Jobs), r.same), r.job(ev.At))
	case toolCronDelete:
		var r cronJob
		if json.Unmarshal(ev.ToolResponse, &r) != nil || r.ID == "" {
			return sc, false
		}
		sc.Jobs = slices.DeleteFunc(slices.Clone(sc.Jobs), r.same)
	case toolCronList:
		var r struct {
			Jobs *[]cronJob `json:"jobs"`
		}
		if json.Unmarshal(ev.ToolResponse, &r) != nil || r.Jobs == nil {
			return sc, false
		}
		was := sc.Jobs
		sc.Jobs = nil
		for _, j := range *r.Jobs {
			job := j.job(ev.At)
			if i := slices.IndexFunc(was, j.same); i >= 0 && j.Recurring {
				job.Ends = was[i].Ends
				if job.Cron == "" {
					job.Cron = was[i].Cron
				}
			}
			sc.Jobs = append(sc.Jobs, job)
		}
	case toolScheduleWakeup:
		var r struct {
			ScheduledFor float64 `json:"scheduledFor"`
			Stopped      bool    `json:"stopped"`
		}
		if json.Unmarshal(ev.ToolResponse, &r) != nil {
			return sc, false
		}
		switch {
		case r.Stopped:
			sc.Wakeup = time.Time{}
		case r.ScheduledFor > 0:
			sc.Wakeup = millis(r.ScheduledFor)
		default:
			return sc, false
		}
	}
	return sc, true
}

type cronJob struct {
	ID         string  `json:"id"`
	Cron       string  `json:"cron"`
	Recurring  bool    `json:"recurring"`
	NextFireAt float64 `json:"nextFireAt"`
	MaxAgeMs   float64 `json:"maxAgeMs"`
}

func (j cronJob) same(o core.ScheduledJob) bool { return o.ID == j.ID }

func (j cronJob) job(now time.Time) core.ScheduledJob {
	out := core.ScheduledJob{ID: j.ID}
	switch {
	case !j.Recurring && j.NextFireAt > 0:
		out.Ends = millis(j.NextFireAt)
	case j.Recurring && j.MaxAgeMs > 0:
		out.Ends = now.Add(time.Duration(j.MaxAgeMs * float64(time.Millisecond)))
	}
	if j.NextFireAt > 0 {
		out.Next = millis(j.NextFireAt)
	}
	if j.Recurring {
		out.Cron = j.Cron
	}
	return out
}

func millis(ms float64) time.Time { return time.UnixMilli(int64(ms)) }
