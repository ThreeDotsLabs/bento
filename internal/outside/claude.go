package outside

import (
	"bytes"
	"encoding/json"
	"path"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type claudeFormat struct{}

func (claudeFormat) belongs(rel string) bool {
	if path.Ext(rel) != ".jsonl" {
		return false
	}
	parts := strings.Split(rel, "/")
	return len(parts) == 2 || len(parts) >= 4 && parts[2] == "subagents"
}

func (claudeFormat) skips(rel string) bool {
	parts := strings.Split(rel, "/")
	return len(parts) == 2 && parts[1] == "memory" || len(parts) == 3 && parts[2] != "subagents"
}

func (claudeFormat) session(rel string) string {
	parts := strings.Split(rel, "/")
	if len(parts) < 2 {
		return ""
	}
	return strings.TrimSuffix(parts[1], ".jsonl")
}

func (claudeFormat) primes() bool { return false }

var claudeAssistant = []byte(`"type":"assistant"`)

type claudeLine struct {
	Type      string    `json:"type"`
	Timestamp time.Time `json:"timestamp"`
	Message   struct {
		ID    string `json:"id"`
		Model string `json:"model"`
		Usage struct {
			Input      int64 `json:"input_tokens"`
			Output     int64 `json:"output_tokens"`
			CacheRead  int64 `json:"cache_read_input_tokens"`
			CacheWrite int64 `json:"cache_creation_input_tokens"`
		} `json:"usage"`
	} `json:"message"`
}

func (claudeFormat) line(b []byte, _ *place) (answer, bool) {
	if !bytes.Contains(b, claudeAssistant) {
		return answer{}, false
	}
	var l claudeLine
	if json.Unmarshal(b, &l) != nil || l.Type != "assistant" || l.Message.ID == "" {
		return answer{}, false
	}
	if l.Message.Model == "<synthetic>" {
		return answer{}, false
	}
	u := l.Message.Usage
	return answer{
		id: l.Message.ID, model: l.Message.Model, at: l.Timestamp,
		tokens: core.Tokens{Input: max(0, u.Input), Output: max(0, u.Output), CacheRead: max(0, u.CacheRead), CacheWrite: max(0, u.CacheWrite)},
	}, true
}
