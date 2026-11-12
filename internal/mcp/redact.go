package mcp

import (
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/ThreeDotsLabs/bento/internal/secrets"
)

const Redacted = "‹redacted›"

const (
	summaryChars = 32
	bulkBytes    = 2048
)

var secretName = regexp.MustCompile(`(?i)(pass(word)?|secret|token|api[-_]?key|auth|credential|cookie|private[-_]?key)`)

func Redact(args json.RawMessage) string {
	var m map[string]any
	if len(args) == 0 || json.Unmarshal(args, &m) != nil {
		return ""
	}
	var parts []string
	for _, k := range slices.Sorted(maps.Keys(m)) {
		parts = append(parts, k+": "+redactValue(k, m[k]))
	}
	return strings.Join(parts, ", ")
}

func redactValue(name string, v any) string {
	if secretName.MatchString(name) {
		return Redacted
	}
	switch x := v.(type) {
	case nil:
		return "null"
	case bool:
		return strconv.FormatBool(x)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case string:
		return redactText(x)
	case []any:
		return fmt.Sprintf("[%d items]", len(x))
	case map[string]any:
		b, _ := json.Marshal(x)
		if len(b) >= bulkBytes || looksSecret(string(b)) {
			return Redacted + " (" + size(len(b)) + ")"
		}
		return fmt.Sprintf("{%d keys}", len(x))
	}
	return "?"
}

func redactText(s string) string {
	if len(s) >= bulkBytes {
		return Redacted + " (" + size(len(s)) + ")"
	}
	if looksSecret(s) {
		return Redacted
	}
	n := utf8.RuneCountInString(s)
	if n <= summaryChars {
		return strconv.Quote(s)
	}
	cut := []rune(s)[:summaryChars]
	return strconv.Quote(strings.TrimSpace(string(cut))+"…") + fmt.Sprintf(" (%d chars)", n)
}

func looksSecret(s string) bool {
	return len(secrets.Default().Scan("mcp-arguments", []secrets.Line{{N: 1, Text: s}})) > 0
}

func size(n int) string {
	if n < 1024 {
		return strconv.Itoa(n) + " B"
	}
	return strconv.FormatFloat(float64(n)/1024, 'f', 1, 64) + " KB"
}
