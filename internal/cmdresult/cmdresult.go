package cmdresult

import (
	"path/filepath"
	"strings"
	"unicode/utf8"
)

func Lines(raw []byte) []string {
	var out []string
	var line []rune
	col := 0
	put := func(r rune) {
		for len(line) < col {
			line = append(line, ' ')
		}
		if col < len(line) {
			line[col] = r
		} else {
			line = append(line, r)
		}
		col++
	}
	end := func() {
		out = append(out, strings.TrimRight(string(line), " "))
		line, col = line[:0], 0
	}
	for i := 0; i < len(raw); {
		c := raw[i]
		switch {
		case c == 0x1b:
			n, erase := escape(raw[i:])
			switch erase {
			case eraseRight:
				if col < len(line) {
					line = line[:col]
				}
			case eraseLine:
				line = line[:0]
			}
			i += n
			continue
		case c == '\n':
			end()
		case c == '\r':
			col = 0
		case c == '\b':
			if col > 0 {
				col--
			}
		case c == '\t':
			for {
				put(' ')
				if col%8 == 0 {
					break
				}
			}
		case c < 0x20 || c == 0x7f:
		default:
			r, size := utf8.DecodeRune(raw[i:])
			put(r)
			i += size
			continue
		}
		i++
	}
	if len(line) > 0 {
		end()
	}
	return out
}

type erase uint8

const (
	eraseNone erase = iota
	eraseRight
	eraseLine
)

func escape(b []byte) (int, erase) {
	if len(b) < 2 {
		return len(b), eraseNone
	}
	switch b[1] {
	case '[':
		for i := 2; i < len(b); i++ {
			if b[i] >= 0x40 && b[i] <= 0x7e {
				if b[i] == 'K' {
					if params := string(b[2:i]); params == "2" {
						return i + 1, eraseLine
					} else if params == "" || params == "0" {
						return i + 1, eraseRight
					}
				}
				return i + 1, eraseNone
			}
		}
		return len(b), eraseNone
	case ']', 'P', 'X', '^', '_':
		for i := 2; i < len(b); i++ {
			if b[i] == 0x07 {
				return i + 1, eraseNone
			}
			if b[i] == 0x1b && i+1 < len(b) && b[i+1] == '\\' {
				return i + 2, eraseNone
			}
		}
		return len(b), eraseNone
	case '(', ')', '#', '%':
		return min(3, len(b)), eraseNone
	}
	return 2, eraseNone
}

func Programs(line string) []string {
	var out []string
	for _, seg := range segments(line) {
		if p := program(seg); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func Program(line string) string {
	segs := segments(line)
	if len(segs) == 0 {
		return ""
	}
	return program(segs[len(segs)-1])
}

func segments(line string) []string {
	var out []string
	start := 0
	quote := byte(0)
	for i := 0; i < len(line); i++ {
		c := line[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '\'' || c == '"':
			quote = c
		case c == '|' || c == ';' || c == '&' && i+1 < len(line) && line[i+1] == '&':
			out = append(out, line[start:i])
			if i+1 < len(line) && (line[i+1] == '|' || line[i+1] == '&') {
				i++
			}
			start = i + 1
		}
	}
	return append(out, line[start:])
}

var runners = map[string]bool{"sudo": true, "env": true, "time": true, "command": true, "exec": true, "nohup": true, "builtin": true, "noglob": true, "nice": true}

func program(seg string) string {
	for _, w := range strings.Fields(seg) {
		w = strings.Trim(w, `'"()`)
		switch {
		case w == "":
			continue
		case strings.Contains(w, "=") && !strings.HasPrefix(w, "="):
			continue
		case strings.HasPrefix(w, "-"):
			continue
		}
		name := filepath.Base(w)
		if runners[name] {
			continue
		}
		return name
	}
	return ""
}

var plain = map[string]string{
	"grep":  "grep says exit 1 when nothing matched",
	"egrep": "egrep says exit 1 when nothing matched",
	"fgrep": "fgrep says exit 1 when nothing matched",
	"rg":    "rg says exit 1 when nothing matched",
	"ag":    "ag says exit 1 when nothing matched",
	"diff":  "diff says exit 1 when the files differ",
	"cmp":   "cmp says exit 1 when the files differ",
	"test":  "test says exit 1 when what it tests is false",
	"[":     "[ says exit 1 when what it tests is false",
	"[[":    "[[ says exit 1 when what it tests is false",
}

func PlainNo(line string) (why string, ok bool) {
	why, ok = plain[Program(line)]
	return why, ok
}
