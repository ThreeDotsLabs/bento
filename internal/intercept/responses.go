package intercept

import (
	"encoding/json"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type Responses struct{ Now func() time.Time }

func (p Responses) Watch(req Request) Watch {
	if req.Method != http.MethodPost || !strings.HasSuffix(req.Path, "/responses") {
		return nil
	}
	now := time.Now
	if p.Now != nil {
		now = p.Now
	}
	return &responsesWatch{now: now}
}

type responsesWatch struct {
	now                      func() time.Time
	r                        Report
	sse                      SSE
	stream, tooBig, finished bool
	body                     []byte
}

func (w *responsesWatch) Head(status int, h http.Header) {
	w.r.Status = status
	ct, _, _ := mime.ParseMediaType(h.Get("Content-Type"))
	w.stream = status < 300 && ct == "text/event-stream"
	if enc := h.Get("Content-Encoding"); enc != "" && enc != "identity" {
		w.tooBig = true
		w.r.Unread = note(w.r.Unread, "body encoded as "+enc)
	}
	if status >= 300 {
		w.r.Trouble = responsesStatusTrouble(status, h, w.now())
	}
	w.sse.OnEvent = w.event
}

func (w *responsesWatch) Body(p []byte) {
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
		w.body, w.tooBig = nil, true
		w.r.Unread = note(w.r.Unread, "answer longer than "+strconv.Itoa(limit)+" bytes")
		return
	}
	w.body = append(w.body, p...)
}

func (w *responsesWatch) ID() string { return w.r.ID }

func (w *responsesWatch) End(err error) Report {
	if w.stream {
		w.sse.Flush()
		if w.sse.Skipped > 0 {
			w.r.Unread = note(w.r.Unread, strconv.Itoa(w.sse.Skipped)+" events longer than 1 MB")
		}
		w.r.Complete = w.finished && w.r.Trouble.None()
		if !w.finished && w.r.Trouble.None() && err != ErrAgentLeft {
			w.r.Trouble = core.APITrouble{Kind: core.TroubleCut, At: w.now()}
		}
	} else if w.r.Status >= 300 {
		w.readError(w.body)
	} else if err == nil && !w.tooBig && len(w.body) > 0 {
		var r responsesResponse
		if e := json.Unmarshal(w.body, &r); e != nil {
			w.r.Unread = note(w.r.Unread, "answer: "+e.Error())
		} else {
			w.response(r)
		}
	}
	if err == ErrAgentLeft {
		w.r.Trouble = core.APITrouble{}
	}
	return w.r
}

type responsesResponse struct {
	ID     string `json:"id"`
	Model  string `json:"model"`
	Status string `json:"status"`
	Usage  struct {
		Input        int64 `json:"input_tokens"`
		Output       int64 `json:"output_tokens"`
		InputDetails struct {
			Cached int64 `json:"cached_tokens"`
		} `json:"input_tokens_details"`
		Cost *float64 `json:"cost"`
	} `json:"usage"`
	Error *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func (w *responsesWatch) response(r responsesResponse) {
	if r.ID != "" {
		w.r.ID = r.ID
	}
	if r.Model != "" {
		w.r.Model = r.Model
	}
	w.r.Usage = Usage{Input: max(0, r.Usage.Input-r.Usage.InputDetails.Cached), Output: max(0, r.Usage.Output), CacheRead: max(0, r.Usage.InputDetails.Cached)}
	w.r.Usage.Cost, _ = price(r.Usage.Cost)
	switch r.Status {
	case "completed":
		w.finished, w.r.Complete = true, true
	case "failed", "incomplete", "cancelled":
		w.finished = true
		w.r.Trouble = core.APITrouble{Kind: core.TroubleServer, At: w.now()}
		if r.Error != nil {
			w.r.Trouble.Kind = responsesErrorKind(r.Error.Code)
			w.r.Trouble.Line = r.Error.Message
		}
	}
}

func (w *responsesWatch) event(name string, data []byte) {
	if string(data) == "[DONE]" {
		return
	}
	var e struct {
		Type     string            `json:"type"`
		Response responsesResponse `json:"response"`
	}
	if err := json.Unmarshal(data, &e); err != nil {
		w.r.Unread = note(w.r.Unread, "event: "+err.Error())
		return
	}
	if name == "message" {
		name = e.Type
	}
	switch name {
	case "response.created", "response.in_progress":
		if e.Response.ID != "" {
			w.r.ID = e.Response.ID
		}
		if e.Response.Model != "" {
			w.r.Model = e.Response.Model
		}
	case "response.completed", "response.failed", "response.incomplete":
		w.response(e.Response)
	case "error":
		w.readError(data)
	case "response.output_item.added", "response.output_item.done", "response.content_part.added", "response.content_part.done",
		"response.output_text.delta", "response.output_text.done", "response.output_text.annotation.added",
		"response.function_call_arguments.delta", "response.function_call_arguments.done",
		"response.custom_tool_call_input.delta", "response.custom_tool_call_input.done",
		"response.reasoning_summary_part.added", "response.reasoning_summary_part.done",
		"response.reasoning_summary_text.delta", "response.reasoning_summary_text.done",
		"response.reasoning_text.delta", "response.reasoning_text.done", "response.refusal.delta", "response.refusal.done",
		"response.queued", "ping":
	default:
		w.r.Unread = note(w.r.Unread, "event "+name)
	}
}

func responsesStatusTrouble(status int, h http.Header, now time.Time) core.APITrouble {
	t := core.APITrouble{At: now, RetryAt: retryAfter(h, now)}
	switch {
	case status == http.StatusTooManyRequests:
		t.Kind = core.TroubleRateLimited
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		t.Kind = core.TroubleKey
	case status >= 500:
		t.Kind = core.TroubleServer
	case status >= 400:
		t.Kind = core.TroubleRequest
	default:
		return core.APITrouble{}
	}
	return t
}

func responsesErrorKind(code string) string {
	switch code {
	case "rate_limit_exceeded":
		return core.TroubleRateLimited
	case "usage_limit_reached", "insufficient_quota":
		return core.TroublePlanLimit
	case "invalid_api_key", "authentication_error":
		return core.TroubleKey
	case "server_error", "overloaded_error":
		return core.TroubleServer
	default:
		return core.TroubleRequest
	}
}

func (w *responsesWatch) readError(data []byte) {
	var e struct {
		Code    string `json:"code"`
		Message string `json:"message"`
		Error   *struct {
			Code    string `json:"code"`
			Type    string `json:"type"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(data, &e) != nil {
		return
	}
	if e.Error != nil {
		e.Code, e.Message = e.Error.Code, e.Error.Message
		if e.Code == "" {
			e.Code = e.Error.Type
		}
	}
	if e.Code != "" && w.r.Status != http.StatusUnauthorized {
		w.r.Trouble.Kind = responsesErrorKind(e.Code)
	}
	if w.r.Trouble.None() {
		w.r.Trouble.Kind = core.TroubleServer
	}
	w.r.Trouble.Line, w.r.Trouble.At = e.Message, w.now()
}
