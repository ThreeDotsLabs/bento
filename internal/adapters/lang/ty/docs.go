package ty

import (
	"regexp"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/lang/docs"
)

func (Adapter) ReadDocs(md string) docs.Docs { return readDocs(md) }

func readDocs(md string) docs.Docs {
	d := docs.Docs{Read: true, Lang: "python"}
	cs := docs.Chunks(md)
	start := 0
	if len(cs) > 0 && cs[0].Kind == docs.Fence {
		readDecl(&d, cs[0].Lang, strings.TrimRight(cs[0].Text, "\n"))
		start = 1
	}
	var parts []string
	for _, c := range cs[start:] {
		switch c.Kind {
		case docs.Text:
			parts = append(parts, c.Text)
		case docs.Fence:
			parts = append(parts, docs.Fenced(c.Lang, strings.TrimRight(docs.Dedent(c.Text), "\n ")))
		}
	}
	text := docs.Tidy(strings.Join(parts, "\n"))
	text = docs.ReST(text)
	text, d.Rows = sections(text)
	d.Text = strings.TrimSpace(docs.JoinLines(text))
	return d
}

var (
	angled = regexp.MustCompile(`^<([a-z][a-z-]*) '([^']+)'>$`)
	bound  = regexp.MustCompile(`^bound method ([\w.]+)\.(\w+)(\(|\[)`)
	param  = regexp.MustCompile(`^\((parameter|variable|attribute|property)\) (\w+)`)
	def    = regexp.MustCompile(`^(?:async )?(def|class) (\w+)`)
)

func readDecl(d *docs.Docs, lang, decl string) {
	t := strings.TrimSpace(decl)
	if m := angled.FindStringSubmatch(t); m != nil && lang == "xml" {
		kind, name := strings.ReplaceAll(m[1], "-", " "), m[2]
		switch kind {
		case "module", "package":
			d.Kind, d.Name, d.Place = kind, name, name
		case "class":
			d.Kind, d.Name, d.Signature = "class", name, "class "+name
		default:
			d.Kind, d.Name = kind, name
			if i := strings.LastIndexByte(name, '.'); i >= 0 {
				d.Place, d.Name = name[:i], name[i+1:]
			}
			d.Signature = d.Name
		}
		return
	}
	if m := bound.FindStringSubmatch(t); m != nil {
		d.Kind, d.Owner, d.Name = "method", m[1], m[2]
		t = "def " + m[2] + t[len(m[0])-1:]
	}
	if m := param.FindStringSubmatch(t); m != nil {
		d.Kind, d.Name = m[1], m[2]
		t = strings.TrimSpace(t[len("("+m[1]+")"):])
	}
	if m := def.FindStringSubmatch(t); m != nil && d.Kind == "" {
		d.Kind, d.Name = map[string]string{"def": "function", "class": "class"}[m[1]], m[2]
	}
	sigs := overloads(t)
	d.Signature = sigs[0]
	d.Overloads = sigs[1:]
}

func overloads(block string) []string {
	var out []string
	var cur []string
	for _, l := range strings.Split(block, "\n") {
		if (strings.HasPrefix(l, "def ") || strings.HasPrefix(l, "async def ")) && len(cur) > 0 {
			out = append(out, strings.Join(cur, "\n"))
			cur = nil
		}
		cur = append(cur, l)
	}
	return append(out, strings.Join(cur, "\n"))
}

var (
	sectionHead = regexp.MustCompile(`^(Args|Arguments|Parameters|Params|Keyword Args|Keyword Arguments|Returns|Return|Yields|Raises|Throws):\s*$`)
	sectionItem = regexp.MustCompile(`^\*{0,2}([\w\\]+)\*{0,2}\s*(?:\(([^)]*)\))?:\s*(.*)$`)
)

func sections(text string) (string, []docs.Row) {
	lines := strings.Split(text, "\n")
	var keep []string
	var rows []docs.Row
	for i := 0; i < len(lines); i++ {
		m := sectionHead.FindStringSubmatch(strings.TrimRight(lines[i], " "))
		if m == nil {
			keep = append(keep, lines[i])
			continue
		}
		j := i + 1
		var body []string
		for ; j < len(lines) && (indented(lines[j]) || strings.TrimSpace(lines[j]) == "" && j+1 < len(lines) && indented(lines[j+1])); j++ {
			body = append(body, lines[j])
		}
		got, ok := sectionRows(m[1], body)
		if !ok {
			keep = append(keep, lines[i])
			continue
		}
		rows = append(rows, got...)
		i = j - 1
	}
	return strings.Join(keep, "\n"), docs.Grouped(rows)
}

func indented(l string) bool {
	return strings.HasPrefix(l, " ") || strings.HasPrefix(l, "\t") || strings.HasPrefix(l, "\u00a0")
}

func sectionRows(head string, body []string) ([]docs.Row, bool) {
	if len(body) == 0 {
		return nil, false
	}
	label, named := docs.Parameters, true
	switch head {
	case "Returns", "Return", "Yields":
		label, named = docs.Returns, false
	case "Raises", "Throws":
		label = docs.Throws
	}
	trim := func(l string) string { return strings.Trim(strings.TrimRight(l, " "), " \t\u00a0") }
	depth := func(l string) int { return len(l) - len(strings.TrimLeft(l, " \t\u00a0")) }
	if !named {
		var parts []string
		for _, l := range body {
			if t := trim(l); t != "" {
				parts = append(parts, t)
			}
		}
		return []docs.Row{{Label: label, Text: strings.Join(parts, " ")}}, true
	}
	var rows []docs.Row
	first := depth(body[0])
	for _, l := range body {
		t := trim(l)
		if t == "" {
			continue
		}
		if depth(l) > first && len(rows) > 0 {
			rows[len(rows)-1].Text += " " + t
			continue
		}
		m := sectionItem.FindStringSubmatch(t)
		if m == nil {
			return nil, false
		}
		rows = append(rows, docs.Row{Label: label, Name: docs.Unescape(m[1]), Text: m[3]})
	}
	return rows, len(rows) > 0
}
