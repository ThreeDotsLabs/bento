package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/forge"
)

func unreached(ctx context.Context, machine string, err error, start time.Time) error {
	return forge.NotAnswered(ctx, "GitHub", machine, err, start)
}

func restWords(raw []byte, status int) string {
	var ge struct {
		Message string            `json:"message"`
		Errors  []json.RawMessage `json:"errors"`
	}
	if json.Unmarshal(raw, &ge) == nil {
		var why []string
		for _, e := range ge.Errors {
			if w := fieldError(e); w != "" {
				why = append(why, w)
			}
		}
		if len(why) > 0 {
			return strings.Join(why, "; ")
		}
		if ge.Message != "" {
			return ge.Message
		}
	}
	return bodyWords(raw, status)
}

func fieldError(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var f struct {
		Message, Field, Code, Resource string
		Value                          any
	}
	if json.Unmarshal(raw, &f) != nil {
		return ""
	}
	switch {
	case f.Message != "":
		return f.Message
	case f.Field != "" && f.Code != "":
		w := f.Field + " is " + strings.ReplaceAll(f.Code, "_", " ")
		if v, ok := f.Value.(string); ok && v != "" {
			w += ": " + v
		}
		return w
	}
	return ""
}

func bodyWords(raw []byte, status int) string {
	s := strings.TrimSpace(string(raw))
	if s != "" && len(s) < 200 && !strings.ContainsAny(s[:1], "<{[") && !strings.Contains(s, "\n") {
		return s
	}
	if t := http.StatusText(status); t != "" {
		return t
	}
	return fmt.Sprintf("an answer bento can't read (HTTP %d)", status)
}
