package docs

import (
	"html"
	"regexp"
	"strings"
)

func Unescape(md string) string { return unescape(md, "[]\\`*_{}()#+-.!<>|~") }

func unescape(md, chars string) string {
	var b strings.Builder
	fence := false
	for _, line := range strings.SplitAfter(md, "\n") {
		if t := strings.TrimSpace(line); strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			fence = !fence
			b.WriteString(line)
			continue
		}
		if fence || strings.HasPrefix(line, "    ") || strings.HasPrefix(line, "\t") {
			b.WriteString(line)
			continue
		}
		code := false
		for j := 0; j < len(line); j++ {
			c := line[j]
			switch {
			case c == '`':
				code = !code
			case c == '\\' && !code && j+1 < len(line) && strings.IndexByte(chars, line[j+1]) >= 0:
				j++
				c = line[j]
			case c == '\\' && !code && j+1 < len(line):
				b.WriteByte(c)
				j++
				c = line[j]
			}
			b.WriteByte(c)
		}
	}
	return b.String()
}

func Tidy(md string) string {
	md = commentRE.ReplaceAllString(md, "")
	md = outsideCode(md, html.UnescapeString)
	md = unescape(md, "[](){}<>")
	md = OutsideFences(md, func(s string) string {
		return Links(javadocParens.ReplaceAllString(s, "$1%28$2%29"))
	})
	return strings.Trim(md, "\n ")
}

func OutsideFences(md string, f func(string) string) string {
	var b, run strings.Builder
	flush := func() {
		if run.Len() > 0 {
			b.WriteString(f(run.String()))
			run.Reset()
		}
	}
	fence := false
	for _, line := range strings.SplitAfter(md, "\n") {
		if t := strings.TrimSpace(line); strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			flush()
			fence = !fence
			b.WriteString(line)
			continue
		}
		if fence {
			b.WriteString(line)
			continue
		}
		run.WriteString(line)
	}
	flush()
	return b.String()
}

var javadocParens = regexp.MustCompile(`(\.html#[\w$]*)%28([^()\s]*)\)`)

var commentRE = regexp.MustCompile(`(?s)<!--.*?-->`)

var LinkRE = regexp.MustCompile(`\[([^\]]*)\]\(([^)\s]*)(?:\s+"[^"]*")?\)`)

func Links(md string) string {
	return LinkRE.ReplaceAllStringFunc(md, func(m string) string {
		sub := LinkRE.FindStringSubmatch(m)
		if Opens(sub[2]) {
			return strings.Replace(m, "("+sub[2], "("+Unescape(sub[2]), 1)
		}
		return sub[1]
	})
}

func Opens(link string) bool {
	return WebLink(link) || strings.HasPrefix(link, "file:") || strings.HasPrefix(link, "jdt:") || strings.HasPrefix(link, "jar:")
}

func WebLink(link string) bool {
	return strings.HasPrefix(link, "https://") || strings.HasPrefix(link, "http://") || strings.HasPrefix(link, "mailto:")
}

func outsideCode(md string, f func(string) string) string {
	var b strings.Builder
	fence := false
	for _, line := range strings.SplitAfter(md, "\n") {
		if t := strings.TrimSpace(line); strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			fence = !fence
			b.WriteString(line)
			continue
		}
		if fence {
			b.WriteString(line)
			continue
		}
		parts := strings.Split(line, "`")
		for i, p := range parts {
			if i > 0 {
				b.WriteByte('`')
			}
			if i%2 == 0 {
				p = f(p)
			}
			b.WriteString(p)
		}
	}
	return b.String()
}

func JoinLines(md string) string {
	lines := strings.Split(md, "\n")
	var out []string
	fence := false
	width := 0
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if t := strings.TrimSpace(line); strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			fence = !fence
			out = append(out, line)
			continue
		}
		if fence {
			out = append(out, line)
			continue
		}
		if i == 0 || strings.TrimSpace(lines[i-1]) == "" {
			width = 0
			for j := i; j < len(lines) && strings.TrimSpace(lines[j]) != ""; j++ {
				width = max(width, len([]rune(strings.TrimSpace(lines[j]))))
			}
		}
		for i+1 < len(lines) && joins(lines[i], lines[i+1], width) {
			line = strings.TrimRight(strings.TrimSuffix(strings.TrimRight(line, " "), "\\"), " ") + " " + strings.TrimSpace(lines[i+1])
			i++
		}
		if strings.TrimSpace(line) == "" {
			line = ""
		}
		out = append(out, line)
	}
	for i := range out {
		if i+1 == len(out) || out[i+1] == "" {
			out[i] = strings.TrimRight(strings.TrimSuffix(strings.TrimRight(out[i], " "), "\\"), " ")
		}
	}
	return strings.Join(out, "\n")
}

func joins(line, next string, width int) bool {
	if keepsLine(line) || keepsLine(next) || definition(line) || definition(next) {
		return false
	}
	last := strings.TrimSpace(line)
	word, _, _ := strings.Cut(strings.TrimSpace(next), " ")
	return len([]rune(last))+1+len([]rune(word)) > width-8
}

func keepsLine(line string) bool {
	t := strings.TrimRight(line, " ")
	return strings.TrimSpace(t) == "" || startsBlock(line) || strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") ||
		strings.HasPrefix(line, "\u00a0")
}

func definition(line string) bool {
	return strings.Contains(line, " -> ") || strings.Contains(line, " -- ")
}

var listItem = regexp.MustCompile(`^\s*([*+-]|\d+[.)])\s`)

func startsBlock(line string) bool {
	t := strings.TrimSpace(line)
	return listItem.MatchString(line) || strings.HasPrefix(t, ">>>") || strings.HasPrefix(t, "...") ||
		strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") || strings.HasPrefix(t, "#") || strings.HasPrefix(t, ">")
}

var (
	restRole    = regexp.MustCompile("(?::[a-z]+)?:[a-z]+:`~?([^`]+)`")
	restLiteral = regexp.MustCompile("``([^`]+)``")
)

func ReST(md string) string {
	return OutsideFences(md, func(s string) string {
		s = restRole.ReplaceAllString(s, "`$1`")
		return restLiteral.ReplaceAllString(s, "`$1`")
	})
}

var (
	doxyPercent = regexp.MustCompile(`(^|[\s(])%([A-Za-z_]\w*)`)
	doxyCode    = regexp.MustCompile(`[@\\]c\s+(\S+)`)
	doxyEmph    = regexp.MustCompile(`[@\\][aep]\s+(\S+)`)
	doxySpaced  = regexp.MustCompile("\\(\\s+`([^`]+)`\\s+\\)")
)

func DoxygenMarks(s string) string {
	s = doxyPercent.ReplaceAllString(s, "$1$2")
	s = doxyCode.ReplaceAllString(s, "`$1`")
	s = doxyEmph.ReplaceAllString(s, "*$1*")
	return doxySpaced.ReplaceAllString(s, "(`$1`)")
}

func Paragraphs(md string) []string {
	var out []string
	for _, p := range regexp.MustCompile(`\n[ \t]*\n`).Split(md, -1) {
		if p = strings.Trim(p, "\n"); strings.TrimSpace(p) != "" {
			out = append(out, p)
		}
	}
	return out
}
