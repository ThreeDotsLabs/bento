package gitlab

//go:generate go run ./gen

import (
	"maps"
	"strings"
	"sync"
)

var optionalFields = map[string]string{
	"MergeRequest.approvalsLeft":       "Community Edition",
	"MergeRequest.approvalsRequired":   "Community Edition",
	"MergeRequest.resourceLabelEvents": "an older GitLab",
	"MergeRequest.stack":               "GitLab before 19.1",
}

var lacks = lackedFields{of: map[string]map[string]bool{}}

type lackedFields struct {
	mu sync.Mutex
	of map[string]map[string]bool
}

func (l *lackedFields) at(base string) map[string]bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.of[base]
}

func (l *lackedFields) add(base string, fields []string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	next := map[string]bool{}
	maps.Copy(next, l.of[base])
	for _, f := range fields {
		next[f] = true
	}
	l.of[base] = next
}

func canDrop(undefined []string, dropped map[string]bool) bool {
	fresh := false
	for _, f := range undefined {
		if _, ok := optionalFields[f]; !ok {
			return false
		}
		fresh = fresh || !dropped[f]
	}
	return fresh
}

func without(query string, fields map[string]bool) string {
	for f := range fields {
		_, name, _ := strings.Cut(f, ".")
		query = dropField(query, name)
	}
	return query
}

func dropField(q, name string) string {
	var out strings.Builder
	for i := 0; i < len(q); {
		if !isName(q[i]) {
			out.WriteByte(q[i])
			i++
			continue
		}
		start := i
		for i < len(q) && isName(q[i]) {
			i++
		}
		variable := start > 0 && q[start-1] == '$'
		if q[start:i] != name || variable || strings.HasPrefix(strings.TrimLeft(q[i:], blank), ":") {
			out.WriteString(q[start:i])
			continue
		}
		i = skipBlock(q, i, '(', ')')
		i = skipBlock(q, i, '{', '}')
	}
	return out.String()
}

const blank = " \t\n"

func skipBlock(q string, i int, open, end byte) int {
	at := len(q) - len(strings.TrimLeft(q[i:], blank))
	if at == len(q) || q[at] != open {
		return i
	}
	depth := 0
	for ; at < len(q); at++ {
		switch q[at] {
		case open:
			depth++
		case end:
			if depth--; depth == 0 {
				return at + 1
			}
		}
	}
	return at
}

func isName(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}
