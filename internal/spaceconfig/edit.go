package spaceconfig

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

func setKey(src, table, key, value string) (string, error) {
	if value == "" {
		return setLine(src, table, key, ""), nil
	}
	return setLine(src, table, key, quote(value)), nil
}

func setLine(src, table, key, value string) string {
	lines := splitLines(src)
	start, end := section(lines, table)
	if start < 0 {
		if value == "" {
			return src
		}
		var b strings.Builder
		b.WriteString(src)
		if src != "" && !strings.HasSuffix(src, "\n") {
			b.WriteString("\n")
		}
		if strings.TrimSpace(src) != "" {
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, "[%s]\n%s = %s\n", table, key, value)
		return b.String()
	}
	i := findKey(lines, start, end, key)
	switch {
	case i >= 0 && value == "":
		lines = slices.Delete(lines, i, i+1)
	case i >= 0:
		indent := lines[i][:len(lines[i])-len(strings.TrimLeft(lines[i], " \t"))]
		lines[i] = indent + key + " = " + value + trailingComment(lines[i])
	case value == "":
		return strings.Join(lines, "\n")
	default:
		at := start + 1
		for i := start + 1; i < end; i++ {
			if l := strings.TrimSpace(lines[i]); l != "" && !strings.HasPrefix(l, "#") {
				at = i + 1
			}
		}
		line := key + " = " + value
		lines = slices.Insert(lines, at, line)
	}
	return strings.Join(lines, "\n")
}

func splitLines(src string) []string { return strings.Split(src, "\n") }

func section(lines []string, table string) (start, end int) {
	start = -1
	for i, l := range lines {
		name, ok := header(l)
		if !ok {
			continue
		}
		if start >= 0 {
			return start, i
		}
		if name == table {
			start = i
		}
	}
	return start, len(lines)
}

func header(line string) (string, bool) {
	l := strings.TrimSpace(line)
	if !strings.HasPrefix(l, "[") {
		return "", false
	}
	end := strings.Index(l, "]")
	if end < 0 {
		return "", false
	}
	return strings.TrimSpace(strings.Trim(l[:end+1], "[]")), true
}

func findKey(lines []string, start, end int, key string) int {
	for i := start + 1; i < end; i++ {
		l := strings.TrimSpace(lines[i])
		if !strings.HasPrefix(l, key) {
			continue
		}
		if rest := strings.TrimSpace(l[len(key):]); strings.HasPrefix(rest, "=") {
			return i
		}
	}
	return -1
}

func trailingComment(line string) string {
	eq := strings.Index(line, "=")
	if eq < 0 {
		return ""
	}
	v := line[eq+1:]
	lead := len(v) - len(strings.TrimLeft(v, " \t"))
	i := lead
	switch {
	case strings.HasPrefix(v[i:], `"`):
		i++
		for i < len(v) && v[i] != '"' {
			if v[i] == '\\' {
				i++
			}
			i++
		}
		i++
	case strings.HasPrefix(v[i:], "'"):
		if j := strings.Index(v[i+1:], "'"); j >= 0 {
			i += j + 2
		} else {
			i = len(v)
		}
	default:
		if j := strings.Index(v[i:], "#"); j >= 0 {
			i += j
		} else {
			i = len(v)
		}
		for i > lead && (v[i-1] == ' ' || v[i-1] == '\t') {
			i--
		}
	}
	if i >= len(v) {
		return ""
	}
	return v[i:]
}

func quote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r == '\t':
			b.WriteString(`\t`)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case r < 0x20 || r == 0x7f || r == utf8.RuneError:
			fmt.Fprintf(&b, `\u%04X`, r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}
