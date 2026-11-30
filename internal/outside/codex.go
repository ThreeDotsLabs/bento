package outside

import (
	"bytes"
	"encoding/json"
	"path"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type codexFormat struct{}

func (codexFormat) belongs(rel string) bool {
	return path.Ext(rel) == ".jsonl" && strings.Count(rel, "/") == 3
}

func (codexFormat) skips(rel string) bool { return strings.Count(rel, "/") >= 3 }

func (codexFormat) session(string) string { return "" }

func (codexFormat) primes() bool { return true }

var (
	codexTurn   = []byte(`"type":"turn_context"`)
	codexTokens = []byte(`"type":"token_usage_record"`)
)

type codexLine struct {
	Type      string    `json:"type"`
	Timestamp time.Time `json:"timestamp"`
	Payload   struct {
		Model      string `json:"model"`
		ResponseID string `json:"response_id"`
		SessionID  string `json:"session_id"`
		Usage      struct {
			Input  int64 `json:"input_tokens"`
			Cached int64 `json:"cached_input_tokens"`
			Output int64 `json:"output_tokens"`
		} `json:"usage"`
	} `json:"payload"`
}

func (codexFormat) line(b []byte, p *place) (answer, bool) {
	turn, tokens := bytes.Contains(b, codexTurn), bytes.Contains(b, codexTokens)
	if !turn && !tokens {
		return answer{}, false
	}
	var l codexLine
	if json.Unmarshal(b, &l) != nil {
		return answer{}, false
	}
	switch l.Type {
	case "turn_context":
		if l.Payload.Model != "" {
			p.Model = l.Payload.Model
		}
	case "token_usage_record":
		if l.Payload.ResponseID == "" {
			return answer{}, false
		}
		u := l.Payload.Usage
		return answer{
			id: l.Payload.ResponseID, session: l.Payload.SessionID, model: p.Model, at: l.Timestamp,
			tokens: core.Tokens{Input: max(0, u.Input-u.Cached), Output: max(0, u.Output), CacheRead: max(0, u.Cached)},
		}, true
	}
	return answer{}, false
}
