package intercept

import (
	"encoding/json"
	"math"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

type Claude struct {
	Now func() time.Time
}

const maxErrorBody = 64 << 10

const maxJSONBody = 8 << 20

var claudeEvents = map[string]bool{
	"message_start": true, "message_delta": true, "message_stop": true,
	"content_block_start": true, "content_block_delta": true, "content_block_stop": true,
	"ping": true, "error": true,
}

func (c Claude) Watch(req Request) Watch {
	now := time.Now
	if c.Now != nil {
		now = c.Now
	}
	return &claudeWatch{now: now, model: req.Method == http.MethodPost && req.Path == "/v1/messages"}
}

type claudeWatch struct {
	now              func() time.Time
	model            bool
	r                Report
	stream           bool
	sse              SSE
	body             []byte
	tooBig           bool
	started, stopped bool
}

func (w *claudeWatch) Head(status int, h http.Header) {
	w.r.Status = status
	w.r.Plan = Plan{
		Status:   h.Get("Anthropic-Ratelimit-Unified-Status"),
		Claim:    h.Get("Anthropic-Ratelimit-Unified-Representative-Claim"),
		Fallback: h.Get("Anthropic-Ratelimit-Unified-Fallback"),
		Overage:  h.Get("Anthropic-Ratelimit-Unified-Overage-Status"),
	}
	refusedOn := ""
	if planRefusal(status, h) {
		refusedOn = w.r.Plan.Claim
	}
	w.r.Limits = claudeLimits(h, refusedOn)
	if !w.model {
		w.tooBig = true
		return
	}
	ct, _, _ := mime.ParseMediaType(h.Get("Content-Type"))
	w.stream = status < 300 && ct == "text/event-stream"
	if enc := h.Get("Content-Encoding"); enc != "" && enc != "identity" {
		w.r.Unread = note(w.r.Unread, "body encoded as "+enc)
		w.tooBig = true
	}
	if status >= 300 {
		w.r.Trouble = claudeStatusTrouble(status, h, w.now())
	}
	if w.stream {
		w.sse.OnEvent = w.event
	}
}

func (w *claudeWatch) Body(p []byte) {
	if w.tooBig {
		return
	}
	if w.stream {
		w.sse.Write(p)
		return
	}
	limit := maxJSONBody
	if w.r.Status >= 300 {
		limit = maxErrorBody
	}
	if len(w.body)+len(p) > limit {
		w.tooBig = true
		w.body = nil
		if w.r.Status < 300 {
			w.r.Unread = note(w.r.Unread, "answer longer than "+strconv.Itoa(limit>>20)+" MB")
		}
		return
	}
	w.body = append(w.body, p...)
}

func (w *claudeWatch) ID() string { return w.r.ID }

func (w *claudeWatch) End(err error) Report {
	switch {
	case w.stream:
		w.sse.Flush()
		if w.sse.Skipped > 0 {
			w.r.Unread = note(w.r.Unread, strconv.Itoa(w.sse.Skipped)+" events longer than 1 MB")
		}
		w.r.Complete = w.stopped
		if !w.stopped && w.r.Trouble.None() && err != ErrAgentLeft {
			w.r.Trouble = core.APITrouble{Kind: core.TroubleCut, At: w.now()}
			if err != nil {
				w.r.Trouble.Line = said.Of(err)
			}
		}
	case w.r.Status >= 300:
		if line := claudeErrorLine(w.body); line != "" {
			w.r.Trouble.Line = line
		}
	case err == nil && !w.tooBig && len(w.body) > 0:
		var m claudeMessage
		if jerr := json.Unmarshal(w.body, &m); jerr != nil {
			w.r.Unread = note(w.r.Unread, "answer: "+jerr.Error())
			break
		}
		w.r.ID = m.ID
		w.r.Model = m.Model
		w.r.Usage = m.Usage.usage()
		w.r.Complete = true
	}
	if err == ErrAgentLeft {
		w.r.Trouble = core.APITrouble{}
	}
	return w.r
}

func (w *claudeWatch) event(name string, data []byte) {
	if !claudeEvents[name] {
		w.r.Unread = note(w.r.Unread, "event "+name)
		return
	}
	switch name {
	case "message_start":
		var e struct {
			Message claudeMessage `json:"message"`
		}
		if err := json.Unmarshal(data, &e); err != nil {
			w.r.Unread = note(w.r.Unread, "message_start: "+err.Error())
			return
		}
		w.started = true
		w.r.ID = e.Message.ID
		w.r.Model = e.Message.Model
		w.r.Usage = e.Message.Usage.usage()
	case "message_delta":
		var e struct {
			Usage claudeUsage `json:"usage"`
		}
		if err := json.Unmarshal(data, &e); err != nil {
			w.r.Unread = note(w.r.Unread, "message_delta: "+err.Error())
			return
		}
		e.Usage.over(&w.r.Usage)
	case "message_stop":
		w.stopped = true
	case "error":
		kind, line := claudeErrorKind(data)
		w.r.Trouble = core.APITrouble{Kind: kind, Line: line, At: w.now()}
	}
}

type claudeMessage struct {
	ID    string      `json:"id"`
	Model string      `json:"model"`
	Usage claudeUsage `json:"usage"`
}

type claudeUsage struct {
	Input      *int64   `json:"input_tokens"`
	Output     *int64   `json:"output_tokens"`
	CacheRead  *int64   `json:"cache_read_input_tokens"`
	CacheWrite *int64   `json:"cache_creation_input_tokens"`
	Cost       *float64 `json:"cost"`
}

func (u claudeUsage) usage() Usage {
	var out Usage
	u.over(&out)
	return out
}

func (u claudeUsage) over(out *Usage) {
	for _, f := range []struct {
		from *int64
		to   *int64
	}{{u.Input, &out.Input}, {u.Output, &out.Output}, {u.CacheRead, &out.CacheRead}, {u.CacheWrite, &out.CacheWrite}} {
		if f.from != nil && *f.from >= 0 {
			*f.to = *f.from
		}
	}
	if c, ok := price(u.Cost); ok {
		out.Cost = c
	}
}

func claudeLimits(h http.Header, refusedOn string) []core.UsageLimit {
	var out []core.UsageLimit
	for _, w := range []struct{ window, kind, claim string }{
		{"5h", "session", "five_hour"},
		{"7d", "weekly_all", "seven_day"},
		{"7d_oi", "weekly_scoped", "seven_day_overage_included"},
		{"overage", "overage", "overage"},
	} {
		l := core.UsageLimit{Kind: w.kind, ResetsAt: unixHeader(h, "Anthropic-Ratelimit-Unified-"+w.window+"-Reset")}
		used, err := strconv.ParseFloat(h.Get("Anthropic-Ratelimit-Unified-"+w.window+"-Utilization"), 64)
		switch {
		case refusedOn == w.claim:
			l.Percent = 100
			if reset := unixHeader(h, "Anthropic-Ratelimit-Unified-Reset"); !reset.IsZero() {
				l.ResetsAt = reset
			}
		case err == nil && !math.IsNaN(used) && !math.IsInf(used, 0):
			l.Percent = math.Round(used * 100)
		default:
			continue
		}
		out = append(out, l)
	}
	return out
}

func unixHeader(h http.Header, name string) time.Time {
	if s, err := strconv.ParseInt(h.Get(name), 10, 64); err == nil && s > 0 {
		return time.Unix(s, 0)
	}
	return time.Time{}
}

func planRefusal(status int, h http.Header) bool {
	return status == http.StatusTooManyRequests && strings.EqualFold(h.Get("Anthropic-Ratelimit-Unified-Status"), "rejected")
}

func claudeStatusTrouble(status int, h http.Header, now time.Time) core.APITrouble {
	t := core.APITrouble{At: now, RetryAt: retryAfter(h, now)}
	switch {
	case planRefusal(status, h):
		t.Kind = core.TroublePlanLimit
		if reset := unixHeader(h, "Anthropic-Ratelimit-Unified-Reset"); !reset.IsZero() {
			t.RetryAt = reset
		}
	case status == http.StatusTooManyRequests:
		t.Kind = core.TroubleRateLimited
	case status == 529:
		t.Kind = core.TroubleOverloaded
	case status >= 500:
		t.Kind = core.TroubleServer
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		t.Kind = core.TroubleKey
	case status >= 400:
		t.Kind = core.TroubleRequest
	default:
		return core.APITrouble{}
	}
	return t
}

func claudeErrorKind(data []byte) (string, string) {
	var e claudeError
	_ = json.Unmarshal(data, &e)
	switch e.Error.Type {
	case "overloaded_error":
		return core.TroubleOverloaded, e.Error.Message
	case "rate_limit_error":
		return core.TroubleRateLimited, e.Error.Message
	case "api_error", "timeout_error":
		return core.TroubleServer, e.Error.Message
	case "authentication_error", "permission_error":
		return core.TroubleKey, e.Error.Message
	case "":
		return core.TroubleServer, ""
	}
	return core.TroubleRequest, e.Error.Message
}

func claudeErrorLine(body []byte) string {
	var e claudeError
	if json.Unmarshal(body, &e) == nil && e.Error.Message != "" {
		return e.Error.Message
	}
	if s := strings.TrimSpace(string(body)); s != "" && len(s) < 200 && !strings.HasPrefix(s, "<") && !strings.HasPrefix(s, "{") {
		return s
	}
	return ""
}

type claudeError struct {
	Error struct {
		Type    string `json:"type"`
		Message string `json:"message"`
	} `json:"error"`
}
