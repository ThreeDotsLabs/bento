package settingsview

import (
	"time"

	"github.com/ThreeDotsLabs/bento/internal/perf"
	"github.com/ThreeDotsLabs/bento/internal/telemetry"
)

func (v *PerfView) StartChart(id string, st perf.StartTrace, now time.Time) *flameChart {
	if v.startCharts == nil {
		v.startCharts = map[string]*flameChart{}
	}
	if c, ok := v.startCharts[id]; ok && !st.End.IsZero() {
		return c
	}
	c := NewFlameChart(StartTimeline(st, now))
	v.startCharts[id] = c
	return c
}

func StartTimeline(st perf.StartTrace, now time.Time) telemetry.Timeline {
	end := st.End
	if end.IsZero() {
		end = now
	}
	tl := telemetry.Timeline{Origin: st.Start, Now: end.Sub(st.Start)}
	root := telemetry.Span{Name: "Sandbox start", Detail: st.Worktree + " · " + st.Kind, End: end.Sub(st.Start),
		Live: st.End.IsZero(), Err: st.Err, Parent: -1}
	tl.Spans = append(tl.Spans, root)
	depth := make([]int, len(st.Steps))
	for i, s := range st.Steps {
		parent := 0
		depth[i] = 1
		if s.Parent >= 0 {
			parent = s.Parent + 1
			depth[i] = depth[s.Parent] + 1
		}
		stepEnd := s.End
		live := false
		if stepEnd.IsZero() {
			stepEnd, live = end, true
		}
		tl.Spans = append(tl.Spans, telemetry.Span{
			Name: s.Name, Detail: s.Detail, Start: s.Start.Sub(st.Start), End: stepEnd.Sub(st.Start),
			Live: live, Err: s.Err, Depth: depth[i], Parent: parent,
		})
	}
	return tl
}
