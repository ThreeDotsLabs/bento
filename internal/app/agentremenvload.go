package app

import (
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

type remEnvLoadOut struct {
	CoresBusy       float64   `json:"cores_busy"`
	Cores           int       `json:"cores"`
	Last10Min       []float64 `json:"cores_busy_last_10_min,omitempty"`
	MemoryUsed      int64     `json:"memory_used_bytes,omitempty"`
	MemoryTotal     int64     `json:"memory_total_bytes,omitempty"`
	DiskFree        int64     `json:"disk_free_bytes,omitempty"`
	PingMs          *float64  `json:"ping_ms,omitempty"`
	UpBytesPerSec   int64     `json:"up_bytes_per_second,omitempty"`
	DownBytesPerSec int64     `json:"down_bytes_per_second,omitempty"`
	ReadAt          time.Time `json:"read_at"`
	LastReadFailed  string    `json:"last_read_failed,omitempty"`
}

func (a *App) agentRemEnvLoad(ag core.Agent) *remEnvLoadOut {
	h, down, ok := a.State.AgentRemEnvOf(&ag)
	if !ok {
		return nil
	}
	l, ok := a.RemEnvLive(h.ID)
	if !ok || l.At.IsZero() {
		return nil
	}
	st := l.Stats
	out := &remEnvLoadOut{CoresBusy: st.Load, Cores: st.Cores, Last10Min: loadsSince(l.Loads, a.now().Add(-remenv.LoadWindow)), ReadAt: l.At, LastReadFailed: l.Problem}
	if st.MemoryTotal > 0 {
		out.MemoryUsed, out.MemoryTotal = st.MemoryTotal-min(st.MemoryAvailable, st.MemoryTotal), st.MemoryTotal
	}
	switch {
	case st.DiskTotal > 0:
		out.DiskFree = st.DiskFree
	case l.Disk.Free > 0:
		out.DiskFree = l.Disk.Free
	}
	if p, ok := l.Ping(); ok && !down && l.Problem == "" {
		ms := float64(p) / float64(time.Millisecond)
		out.PingMs = &ms
		out.UpBytesPerSec, out.DownBytesPerSec = int64(l.Up), int64(l.Down)
	}
	return out
}

func loadsSince(loads []remenv.LoadAt, since time.Time) []float64 {
	var out []float64
	for _, l := range loads {
		if !l.At.Before(since) {
			out = append(out, l.Load)
		}
	}
	return out
}
