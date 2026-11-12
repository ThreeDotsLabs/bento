package telemetry

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

var processStart = time.Now()

const DetailKey = attribute.Key("bento.detail")

func Detail(v string) attribute.KeyValue { return DetailKey.String(v) }

func Tracer(ctx context.Context, name string) trace.Tracer {
	return trace.SpanFromContext(ctx).TracerProvider().Tracer(name)
}

type Recorder struct {
	mu   sync.Mutex
	live []sdktrace.ReadWriteSpan
	done []sdktrace.ReadOnlySpan

	origin time.Time
	tp     *sdktrace.TracerProvider
	tracer trace.Tracer
	now    func() time.Time
}

func New() *Recorder {
	r := &Recorder{origin: processStart, now: time.Now}
	r.tp = sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(r))
	r.tracer = r.tp.Tracer("bento")
	return r
}

func (r *Recorder) Start(ctx context.Context, name string, detail string) (context.Context, trace.Span) {
	var opts []trace.SpanStartOption
	if detail != "" {
		opts = append(opts, trace.WithAttributes(Detail(detail)))
	}
	return r.tracer.Start(ctx, name, opts...)
}

func (r *Recorder) Tracer() trace.Tracer { return r.tracer }

func (r *Recorder) OnStart(_ context.Context, s sdktrace.ReadWriteSpan) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.live = append(r.live, s)
}

func (r *Recorder) OnEnd(s sdktrace.ReadOnlySpan) {
	r.mu.Lock()
	defer r.mu.Unlock()
	id := s.SpanContext().SpanID()
	for i, l := range r.live {
		if l.SpanContext().SpanID() == id {
			r.live = append(r.live[:i], r.live[i+1:]...)
			break
		}
	}
	r.done = append(r.done, s)
}

func (r *Recorder) Shutdown(context.Context) error { return nil }

func (r *Recorder) ForceFlush(context.Context) error { return nil }

type Span struct {
	Name       string
	Detail     string
	Attrs      []string
	Start, End time.Duration
	Live       bool
	Err        string
	Depth      int
	Parent     int
}

func (s Span) Duration() time.Duration { return s.End - s.Start }

type Timeline struct {
	Origin time.Time
	Now    time.Duration
	Spans  []Span
}

func (r *Recorder) Snapshot() Timeline {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.now()
	t := Timeline{Origin: r.origin, Now: now.Sub(r.origin)}
	ids := map[trace.SpanID]int{}
	parents := map[trace.SpanID]trace.SpanID{}
	add := func(s sdktrace.ReadOnlySpan, live bool) {
		sp := Span{Name: s.Name(), Start: s.StartTime().Sub(r.origin), Live: live, Parent: -1}
		if live {
			sp.End = t.Now
		} else {
			sp.End = s.EndTime().Sub(r.origin)
		}
		for _, kv := range s.Attributes() {
			if kv.Key == DetailKey {
				sp.Detail = kv.Value.AsString()
				continue
			}
			sp.Attrs = append(sp.Attrs, fmt.Sprintf("%s=%s", kv.Key, kv.Value.Emit()))
		}
		sort.Strings(sp.Attrs)
		if st := s.Status(); st.Code == codes.Error {
			sp.Err = st.Description
			if sp.Err == "" {
				sp.Err = "error"
			}
		}
		id := s.SpanContext().SpanID()
		if p := s.Parent(); p.IsValid() {
			parents[id] = p.SpanID()
		}
		ids[id] = len(t.Spans)
		t.Spans = append(t.Spans, sp)
	}
	for _, s := range r.done {
		add(s, false)
	}
	for _, s := range r.live {
		add(s, true)
	}
	order := make([]trace.SpanID, 0, len(ids))
	for id := range ids {
		order = append(order, id)
	}
	depth := map[trace.SpanID]int{}
	var depthOf func(id trace.SpanID) int
	depthOf = func(id trace.SpanID) int {
		if d, ok := depth[id]; ok {
			return d
		}
		d := 0
		if p, ok := parents[id]; ok {
			if _, known := ids[p]; known {
				d = depthOf(p) + 1
			}
		}
		depth[id] = d
		return d
	}
	sort.SliceStable(order, func(i, j int) bool {
		a, b := t.Spans[ids[order[i]]], t.Spans[ids[order[j]]]
		if a.Start != b.Start {
			return a.Start < b.Start
		}
		return depthOf(order[i]) < depthOf(order[j])
	})
	sorted := make([]Span, 0, len(order))
	index := map[trace.SpanID]int{}
	for i, id := range order {
		index[id] = i
		sp := t.Spans[ids[id]]
		sp.Depth = depthOf(id)
		sorted = append(sorted, sp)
	}
	for i, id := range order {
		if p, ok := parents[id]; ok {
			if pi, known := index[p]; known {
				sorted[i].Parent = pi
			}
		}
	}
	t.Spans = sorted
	return t
}

func (r *Recorder) Current() (Span, bool) {
	t := r.Snapshot()
	best := -1
	for i, s := range t.Spans {
		if s.Live && (best < 0 || s.Depth >= t.Spans[best].Depth) {
			best = i
		}
	}
	if best < 0 {
		return Span{}, false
	}
	return t.Spans[best], true
}

func (t Timeline) Duration() time.Duration {
	var end time.Duration
	for _, s := range t.Spans {
		if s.Depth == 0 && s.End > end {
			end = s.End
		}
	}
	return end
}

func (t Timeline) Children(i int) []int {
	var out []int
	for j, s := range t.Spans {
		if s.Parent == i {
			out = append(out, j)
		}
	}
	return out
}

func (t Timeline) Text() string {
	var b strings.Builder
	for _, s := range t.Spans {
		fmt.Fprintf(&b, "%s%s", strings.Repeat("  ", s.Depth), s.Name)
		if s.Detail != "" {
			fmt.Fprintf(&b, " · %s", s.Detail)
		}
		fmt.Fprintf(&b, "  %s  (at %s)", FormatDuration(s.Duration()), FormatDuration(s.Start))
		if s.Live {
			b.WriteString("  running")
		}
		if s.Err != "" {
			fmt.Fprintf(&b, "  error: %s", s.Err)
		}
		for _, a := range s.Attrs {
			fmt.Fprintf(&b, "  %s", a)
		}
		b.WriteString("\n")
	}
	return b.String()
}

func FormatDuration(d time.Duration) string {
	switch {
	case d >= 10*time.Second:
		return fmt.Sprintf("%.1f s", d.Seconds())
	case d >= time.Second:
		return fmt.Sprintf("%.2f s", d.Seconds())
	case d >= 10*time.Millisecond:
		return fmt.Sprintf("%d ms", d.Milliseconds())
	case d >= time.Millisecond:
		return fmt.Sprintf("%.1f ms", float64(d)/float64(time.Millisecond))
	default:
		return fmt.Sprintf("%d µs", d.Microseconds())
	}
}
