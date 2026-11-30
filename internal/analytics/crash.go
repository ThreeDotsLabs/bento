package analytics

import (
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
)

const stackKept = 16

func PreviousRun(log string) string {
	const started = " bento started, "
	lines := strings.SplitAfter(log, "\n")
	var starts []int
	for i, l := range lines {
		if strings.Contains(l, started) {
			starts = append(starts, i)
		}
	}
	if len(starts) < 2 {
		return ""
	}
	return strings.Join(lines[starts[len(starts)-2]+1:starts[len(starts)-1]], "")
}

func CrashOf(run string) (*reportpb.Crash, bool) {
	kind := crashKind(run)
	if kind == reportpb.CrashKind_CRASH_KIND_UNSPECIFIED {
		return nil, false
	}
	c := &reportpb.Crash{Kind: kind}
	_, stack, ok := strings.Cut(run, "\ngoroutine ")
	if !ok {
		return c, true
	}
	lines := strings.Split(stack, "\n")
	for i := 1; i+1 < len(lines) && len(c.Stack) < stackKept; i += 2 {
		if lines[i] == "" || strings.HasPrefix(lines[i], "goroutine ") {
			break
		}
		function := lines[i]
		if open := strings.LastIndex(function, "("); open > 0 {
			function = function[:open]
		}
		file, line, ok := fileLine(lines[i+1])
		if !ok {
			continue
		}
		if p, ok := placeOf(function, file, line); ok {
			c.Stack = append(c.Stack, p.proto())
		}
	}
	return c, true
}

func crashKind(run string) reportpb.CrashKind {
	switch {
	case strings.Contains(run, "fatal error: runtime: out of memory"):
		return reportpb.CrashKind_CRASH_KIND_OUT_OF_MEMORY
	case strings.Contains(run, "fatal error: unexpected signal"), strings.Contains(run, "\nSIG"):
		return reportpb.CrashKind_CRASH_KIND_SIGNAL
	case strings.Contains(run, "fatal error: "):
		return reportpb.CrashKind_CRASH_KIND_FATAL_ERROR
	case strings.Contains(run, "panic: "):
		return reportpb.CrashKind_CRASH_KIND_PANIC
	}
	return reportpb.CrashKind_CRASH_KIND_UNSPECIFIED
}

func fileLine(s string) (file string, line int, ok bool) {
	s = strings.TrimSpace(s)
	if sp := strings.IndexByte(s, ' '); sp > 0 {
		s = s[:sp]
	}
	colon := strings.LastIndexByte(s, ':')
	if colon < 0 {
		return "", 0, false
	}
	n, err := strconv.Atoi(s[colon+1:])
	if err != nil {
		return "", 0, false
	}
	return s[:colon], n, true
}

func (r *Recorder) Crashed(c *reportpb.Crash) {
	if r == nil || c == nil {
		return
	}
	r.withCounts(func(cs *counts) { cs.crashes = append(cs.crashes, c) })
}
