package docs

import (
	"regexp"
	"strings"
)

func Fallback(md string) Docs {
	d := Docs{Read: true}
	cs := Chunks(md)
	var sigs []string
	i := 0
	for ; i < len(cs) && cs[i].Kind == Fence; i++ {
		if d.Lang == "" {
			d.Lang = cs[i].Lang
		}
		sigs = append(sigs, strings.TrimRight(cs[i].Text, "\n"))
	}
	d.Signature = strings.Join(sigs, "\n")
	text := Rejoin(cs[i:])
	text, d.Origin, d.OriginLink = SourceLine(text)
	d.Text = Tidy(text)
	return d
}

func Rejoin(cs []Chunk) string {
	var parts []string
	for _, c := range cs {
		switch c.Kind {
		case Text:
			parts = append(parts, c.Text)
		case Fence:
			parts = append(parts, Fenced(c.Lang, c.Text))
		}
	}
	return strings.Join(parts, "\n\n")
}

var sourceRE = regexp.MustCompile(`^[*_]{0,2}Source:[*_]{0,2}\s*[*_]{0,2}(?:\[([^\]]*)\]\(([^)\s]*)\)|([^*_\[][^*]*?))[*_]{0,2}\s*$`)

func SourceLine(md string) (rest, origin, link string) {
	lines := strings.Split(strings.TrimRight(md, "\n "), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		t := strings.TrimSpace(lines[i])
		if t == "" {
			continue
		}
		m := sourceRE.FindStringSubmatch(t)
		if m == nil {
			return md, "", ""
		}
		origin, link = m[1], m[2]
		if origin == "" && link == "" {
			origin = m[3]
		}
		if j := javaRuntime.FindStringSubmatch(origin); j != nil {
			origin = "Java " + j[1] + " (" + j[2] + ")"
		}
		return strings.Join(lines[:i], "\n"), strings.TrimSpace(origin), link
	}
	return md, "", ""
}

var javaRuntime = regexp.MustCompile(`^Java (\d+)[\d.]* \(module: ([^)]+)\)$`)
