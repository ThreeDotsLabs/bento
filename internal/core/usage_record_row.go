package core

import "time"

type UsageRecordKind string

const (
	UsageReadingRow UsageRecordKind = "reading"
	UsageAgentRow   UsageRecordKind = "agent"
)

type UsageRecordRow struct {
	Kind    UsageRecordKind `json:"kind"`
	Account string          `json:"account,omitempty"`

	At       time.Time          `json:"at,omitzero"`
	LimitKey string             `json:"limit,omitempty"`
	Percent  float64            `json:"percent,omitempty"`
	ResetsAt time.Time          `json:"resetsAt,omitzero"`
	Sources  bool               `json:"sources,omitempty"`
	Surfaces map[string]float64 `json:"surfaces,omitempty"`

	Hour       time.Time   `json:"hour,omitzero"`
	Agent      string      `json:"agent,omitempty"`
	Worktree   string      `json:"worktree,omitempty"`
	Space      string      `json:"space,omitempty"`
	Title      string      `json:"title,omitempty"`
	Source     UsageSource `json:"source,omitempty"`
	Program    AgentKind   `json:"program,omitempty"`
	Model      string      `json:"model,omitempty"`
	Units      float64     `json:"units,omitempty"`
	Input      int64       `json:"input,omitempty"`
	Output     int64       `json:"output,omitempty"`
	CacheRead  int64       `json:"cacheRead,omitempty"`
	CacheWrite int64       `json:"cacheWrite,omitempty"`
}

func (r UsageRecordRow) When() time.Time {
	switch r.Kind {
	case UsageReadingRow:
		return r.At
	case UsageAgentRow:
		return r.Hour
	}
	return time.Time{}
}

func UsageHourOf(at time.Time) time.Time { return at.UTC().Truncate(time.Hour) }
