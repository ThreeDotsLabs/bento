package gitlab

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/forge"
)

func unreached(ctx context.Context, machine string, err error, start time.Time) error {
	return forge.NotAnswered(ctx, "GitLab", machine, err, start)
}

func messageWords(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var list []string
	if json.Unmarshal(raw, &list) == nil {
		return strings.Join(list, "; ")
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil {
		return ""
	}
	names := make([]string, 0, len(fields))
	for name := range fields {
		names = append(names, name)
	}
	sort.Strings(names)
	var words []string
	for _, name := range names {
		if w := messageWords(fields[name]); w != "" {
			words = append(words, name+" "+w)
		}
	}
	return strings.Join(words, "; ")
}

func bodyWords(raw []byte, status int) string {
	s := strings.TrimSpace(string(raw))
	if s != "" && len(s) < 200 && !strings.ContainsAny(s[:1], "<{[") && !strings.Contains(s, "\n") {
		return s
	}
	if t := http.StatusText(status); t != "" {
		return fmt.Sprintf("%d %s", status, t)
	}
	return fmt.Sprintf("an answer bento can't read (HTTP %d)", status)
}
