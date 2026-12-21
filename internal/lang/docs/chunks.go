package docs

import "strings"

type ChunkKind int

const (
	Text ChunkKind = iota
	Fence
	Rule
)

type Chunk struct {
	Kind ChunkKind
	Lang string
	Text string
}

func Chunks(md string) []Chunk {
	var out []Chunk
	var text []string
	flush := func() {
		t := strings.Trim(strings.Join(text, "\n"), "\n")
		if strings.TrimSpace(t) != "" {
			out = append(out, Chunk{Kind: Text, Text: t})
		}
		text = text[:0]
	}
	lines := strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n")
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if ch, n, info, ok := fenceOpen(line); ok {
			flush()
			var code []string
			j := i + 1
			for ; j < len(lines); j++ {
				if fenceCloses(lines[j], ch, n) {
					break
				}
				code = append(code, lines[j])
			}
			out = append(out, Chunk{Kind: Fence, Lang: info, Text: strings.Join(code, "\n")})
			i = j
			continue
		}
		if isRule(line) {
			flush()
			out = append(out, Chunk{Kind: Rule})
			continue
		}
		text = append(text, line)
	}
	flush()
	return out
}

func fenceOpen(line string) (ch byte, n int, info string, ok bool) {
	t := strings.TrimLeft(line, " ")
	if len(line)-len(t) > 3 || len(t) < 3 || (t[0] != '`' && t[0] != '~') {
		return 0, 0, "", false
	}
	ch = t[0]
	for n < len(t) && t[n] == ch {
		n++
	}
	if n < 3 {
		return 0, 0, "", false
	}
	info = strings.TrimSpace(t[n:])
	if ch == '`' && strings.ContainsRune(info, '`') {
		return 0, 0, "", false
	}
	if f := strings.Fields(info); len(f) > 0 {
		info = f[0]
	}
	return ch, n, info, true
}

func fenceCloses(line string, ch byte, n int) bool {
	t := strings.TrimSpace(line)
	if len(t) < n {
		return false
	}
	for i := 0; i < len(t); i++ {
		if t[i] != ch {
			return false
		}
	}
	return true
}

func isRule(line string) bool {
	t := strings.TrimSpace(line)
	if len(t) < 3 || len(line)-len(strings.TrimLeft(line, " ")) > 3 {
		return false
	}
	for _, c := range []byte(t) {
		if c != '-' && c != ' ' {
			return false
		}
	}
	return strings.Count(t, "-") >= 3
}

func Fenced(lang, code string) string {
	fence := "```"
	for strings.Contains(code, fence) {
		fence += "`"
	}
	return fence + lang + "\n" + code + "\n" + fence
}

func Dedent(s string) string {
	lines := strings.Split(s, "\n")
	cut := -1
	for _, l := range lines {
		if strings.TrimSpace(l) == "" {
			continue
		}
		n := len(l) - len(strings.TrimLeft(l, " \t"))
		if cut < 0 || n < cut {
			cut = n
		}
	}
	if cut <= 0 {
		return s
	}
	for i, l := range lines {
		if len(l) >= cut {
			lines[i] = l[cut:]
		} else {
			lines[i] = strings.TrimLeft(l, " \t")
		}
	}
	return strings.Join(lines, "\n")
}
