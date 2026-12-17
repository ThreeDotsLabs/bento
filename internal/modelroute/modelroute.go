package modelroute

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
)

const StandIn = "bento-puts-this-macs-sign-in-here"

var modelIDRe = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

func Answer(method, path string) bool {
	if method != http.MethodPost {
		return false
	}
	for _, suffix := range []string{"/v1/messages", "/v1/responses", "/v1/responses/compact"} {
		if strings.HasSuffix(path, suffix) {
			return true
		}
	}
	return false
}

func ModelCall(method, path string) bool {
	switch {
	case path == "/v1/messages" || path == "/v1/messages/count_tokens":
		return method == http.MethodPost
	case path == "/v1/models":
		return method == http.MethodGet
	case path == "/api/hello":
		return method == http.MethodGet || method == http.MethodHead
	}
	id, ok := strings.CutPrefix(path, "/v1/models/")
	return ok && method == http.MethodGet && id != "." && id != ".." && modelIDRe.MatchString(id)
}

type Models struct{ Opus, Sonnet, Haiku string }

func GatewayBody(m Models, path string, body []byte) ([]byte, error) {
	if path != "/v1/messages" {
		return body, nil
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(body, &fields); err != nil || fields == nil {
		return nil, errors.New("the Messages request must be a JSON object")
	}
	var model string
	_ = json.Unmarshal(fields["model"], &model)
	var mapped string
	switch {
	case strings.Contains(strings.ToLower(model), "opus"):
		mapped = m.Opus
	case strings.Contains(strings.ToLower(model), "sonnet"):
		mapped = m.Sonnet
	case strings.Contains(strings.ToLower(model), "haiku"):
		mapped = m.Haiku
	}
	if mapped == "" {
		return body, nil
	}
	fields["model"], _ = json.Marshal(mapped)
	return json.Marshal(fields)
}

func Outgoing(ctx context.Context, req *http.Request, base, path string, body []byte, apiKey bool, key string) (*http.Request, error) {
	out, err := http.NewRequestWithContext(ctx, req.Method, base+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	out.URL.RawQuery = req.URL.RawQuery
	for k, vs := range req.Header {
		switch http.CanonicalHeaderKey(k) {
		case "Authorization", "X-Api-Key", "Host", "Content-Length":
			continue
		case "Accept-Encoding":
			continue
		}
		if !HopByHop(k) {
			out.Header[k] = vs
		}
	}
	if apiKey {
		out.Header.Set("X-Api-Key", key)
	} else {
		out.Header.Set("Authorization", "Bearer "+key)
	}
	return out, nil
}

func HopByHop(k string) bool {
	switch http.CanonicalHeaderKey(k) {
	case "Connection", "Keep-Alive", "Proxy-Authenticate", "Proxy-Authorization", "Te", "Trailer", "Transfer-Encoding", "Upgrade":
		return true
	}
	return false
}

func Refusal(kind, msg string) []byte {
	b, _ := json.Marshal(map[string]any{"type": "error", "error": map[string]string{"type": kind, "message": msg}})
	return b
}

func Refuse(w http.ResponseWriter, code int, kind, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_, _ = w.Write(Refusal(kind, msg))
}

func StreamError(w http.ResponseWriter, body []byte, kind, msg string) {
	body = bytes.TrimSpace(body)
	if !json.Valid(body) || len(body) == 0 {
		body = Refusal(kind, msg)
	}
	_, _ = w.Write([]byte("event: error\ndata: "))
	_, _ = w.Write(body)
	_, _ = w.Write([]byte("\n\n"))
	_ = http.NewResponseController(w).Flush()
}

func ResponsesCall(method, path string) bool {
	return method == http.MethodPost && (path == "/v1/responses" || path == "/v1/responses/compact") ||
		method == http.MethodGet && path == "/v1/models"
}

func ResponsesBody(model string, keep []string, body []byte) ([]byte, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(body, &fields); err != nil || fields == nil {
		return nil, errors.New("the Responses request must be a JSON object")
	}
	if id := fields["previous_response_id"]; len(id) > 0 && string(id) != "null" && string(id) != `""` {
		return nil, errors.New("account-independent requests require full conversation input, not previous_response_id")
	}
	if model != "" {
		var asked string
		if json.Unmarshal(fields["model"], &asked) != nil || !slices.Contains(keep, asked) {
			fields["model"], _ = json.Marshal(model)
		}
	}
	return json.Marshal(fields)
}

func ResponsesOutgoing(ctx context.Context, req *http.Request, base, path string, body []byte, key, accountID string) (*http.Request, error) {
	out, err := http.NewRequestWithContext(ctx, req.Method, base+strings.TrimPrefix(path, "/v1"), bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	out.URL.RawQuery = req.URL.RawQuery
	for _, name := range []string{"Content-Type", "Accept", "OpenAI-Beta", "Session-Id", "X-Client-Request-Id", "Originator", "Version", "User-Agent"} {
		if vs := req.Header.Values(name); len(vs) > 0 {
			out.Header[name] = append([]string(nil), vs...)
		}
	}
	out.Header.Set("Authorization", "Bearer "+key)
	if accountID != "" {
		out.Header.Set("ChatGPT-Account-Id", accountID)
	}
	return out, nil
}

func ResponsesRefusal(kind, msg string) []byte {
	b, _ := json.Marshal(map[string]any{"error": map[string]string{"type": kind, "message": msg}})
	return b
}

func Theirs(said []byte) string {
	var e struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
		Detail string `json:"detail"`
	}
	if json.Unmarshal(said, &e) == nil {
		if e.Error.Message != "" {
			return e.Error.Message
		}
		if e.Detail != "" {
			return e.Detail
		}
	}
	line, _, _ := strings.Cut(strings.TrimSpace(string(said)), "\n")
	if line == "" {
		return "401 Unauthorized"
	}
	return line
}

func KeyRefused(name, who, theirs string) string {
	return name + "'s key was refused by " + who + " (\"" + theirs + "\"). Check the key in Settings › Accounts."
}
