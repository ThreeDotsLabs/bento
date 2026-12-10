package statusline

import (
	"path/filepath"
	"strings"
)

func Paths(cmd, home string) []string {
	home = filepath.Clean(home)
	var out []string
	for _, w := range splitDeep(cmd, 3) {
		if w.written {
			continue
		}
		for _, at := range starts(w.text) {
			if p, ok := homePath(w.text[at:], home); ok {
				out = append(out, p)
			}
		}
	}
	return out
}

func starts(w string) []int {
	out := []int{0}
	for i, r := range w {
		if r == '=' || r == ':' {
			out = append(out, i+1)
		}
	}
	return out
}

func homePath(s, home string) (string, bool) {
	rest := ""
	switch {
	case strings.HasPrefix(s, "~/"):
		rest = s[2:]
	case strings.HasPrefix(s, "$HOME/"):
		rest = s[6:]
	case strings.HasPrefix(s, "${HOME}/"):
		rest = s[8:]
	case strings.HasPrefix(s, home+"/"):
		rest = s[len(home)+1:]
	default:
		return "", false
	}
	if i := strings.IndexAny(rest, ":;|&<>()`'\"$ \t\n"); i >= 0 {
		rest = rest[:i]
	}
	rest = strings.TrimRight(rest, "/")
	if rest == "" {
		return "", false
	}
	p := filepath.Join(home, filepath.FromSlash(rest))
	if p == home || !strings.HasPrefix(p, home+"/") {
		return "", false
	}
	return p, true
}

type word struct {
	text    string
	written bool
}

func splitDeep(line string, depth int) []word {
	var out []word
	for _, w := range splitWords(line) {
		out = append(out, w)
		if depth > 0 && strings.ContainsAny(w.text, " \t\n;|&()`") {
			out = append(out, splitDeep(w.text, depth-1)...)
		}
	}
	return out
}

func split(line string) []string {
	var out []string
	for _, w := range splitWords(line) {
		out = append(out, w.text)
	}
	return out
}

func splitWords(line string) []word {
	var out []word
	var cur strings.Builder
	in, written, redirect := false, false, false
	var quote rune
	escaped := false
	begin := func() {
		if !in {
			in, written, redirect = true, redirect, false
		}
	}
	end := func() {
		if in {
			out = append(out, word{cur.String(), written})
			cur.Reset()
			in, written = false, false
		}
	}
	for _, r := range line {
		switch {
		case escaped:
			cur.WriteRune(r)
			escaped = false
		case r == '\\' && quote != '\'':
			begin()
			escaped = true
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
		case r == '\'' || r == '"':
			begin()
			quote = r
		case r == '>':
			end()
			redirect = true
		case r == ' ' || r == '\t':
			end()
		case strings.ContainsRune("\n;|&<()`", r):
			end()
			redirect = false
		default:
			begin()
			cur.WriteRune(r)
		}
	}
	end()
	return out
}

func Program(cmd string) string {
	for _, w := range split(firstCommand(cmd)) {
		if i := strings.IndexByte(w, '='); i > 0 && !strings.ContainsAny(w[:i], "/$~") {
			continue
		}
		if shellOwn[w] {
			return ""
		}
		return w
	}
	return ""
}

func firstCommand(cmd string) string {
	var quote rune
	escaped := false
	for i, r := range cmd {
		switch {
		case escaped:
			escaped = false
		case r == '\\' && quote != '\'':
			escaped = true
		case quote != 0:
			if r == quote {
				quote = 0
			}
		case r == '\'' || r == '"':
			quote = r
		case strings.ContainsRune(";|&<>()`\n", r):
			return cmd[:i]
		}
	}
	return cmd
}

var shellOwn = map[string]bool{
	"if": true, "then": true, "else": true, "elif": true, "fi": true, "for": true, "while": true, "until": true,
	"do": true, "done": true, "case": true, "esac": true, "{": true, "}": true, "!": true, "[": true, "[[": true,
	"test": true, "echo": true, "printf": true, "cd": true, "exec": true, "eval": true, ".": true, "source": true,
	"export": true, "set": true, "unset": true, "read": true, "true": true, "false": true, ":": true, "command": true,
	"local": true, "return": true, "exit": true, "shift": true, "trap": true, "wait": true, "type": true, "ulimit": true,
	"umask": true, "alias": true, "times": true, "readonly": true,
}
