package gopls

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/lang/docs"
)

func (Adapter) ReadDocs(md string) docs.Docs { return readDocs(md) }

func readDocs(md string) docs.Docs {
	d := docs.Docs{Read: true, Lang: "go"}
	cs := docs.Chunks(md)
	if len(cs) == 1 && cs[0].Kind == docs.Text && unfencedCode(cs[0].Text) {
		d.Signature = docs.Unescape(strings.TrimSpace(cs[0].Text))
		return d
	}
	decl := ""
	var methods string
	var text []string
	for i, c := range cs {
		switch {
		case i == 0 && c.Kind == docs.Fence:
			decl = c.Text
		case c.Kind == docs.Fence && methodBlock(c.Text):
			methods = c.Text
		case c.Kind == docs.Fence:
			text = append(text, docs.Fenced(c.Lang, c.Text))
		case c.Kind == docs.Text:
			text = append(text, footer(&d, c.Text)...)
		}
	}
	pkg := pkgName(&d)
	readDecl(&d, decl, pkg)
	for _, m := range strings.Split(methods, "\n") {
		if m = strings.TrimSpace(m); m != "" {
			d.Methods = append(d.Methods, unqualified(dropReceiver(m), pkg))
		}
	}
	d.Text = docs.Tidy(goCode(strings.Join(text, "\n\n")))
	return d
}

var docLink = regexp.MustCompile(`\\\[(\*?[A-Za-z_][\w.]*)\\?\]`)

func goCode(text string) string {
	lines := strings.Split(text, "\n")
	var out, code []string
	flush := func() {
		for len(code) > 0 && strings.TrimSpace(code[len(code)-1]) == "" {
			code = code[:len(code)-1]
		}
		if len(code) > 0 {
			out = append(out, docs.Fenced("go", docs.Dedent(strings.Join(code, "\n"))))
		}
		code = code[:0]
	}
	fence := false
	for i, l := range lines {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			fence = !fence
		}
		switch {
		case fence || strings.HasPrefix(t, "```"):
			flush()
			out = append(out, l)
		case strings.HasPrefix(l, "\t"):
			code = append(code, l)
		case t == "" && len(code) > 0 && i+1 < len(lines) && strings.HasPrefix(lines[i+1], "\t"):
			code = append(code, "")
		default:
			flush()
			out = append(out, docLink.ReplaceAllString(l, "$1"))
		}
	}
	flush()
	return strings.Join(out, "\n")
}

func unfencedCode(s string) bool {
	s = strings.TrimSpace(s)
	if strings.Contains(s, "\n") {
		return false
	}
	for _, p := range []string{"struct{", "interface{", "func(", "map\\[", "map[", "chan "} {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

func methodBlock(code string) bool {
	n := 0
	for _, l := range strings.Split(code, "\n") {
		if l = strings.TrimSpace(l); l == "" {
			continue
		}
		if !strings.HasPrefix(l, "func (") {
			return false
		}
		n++
	}
	return n > 0
}

var (
	addedIn  = regexp.MustCompile(`^Added in (go[\d.]+\w*)$`)
	pkgGoDev = regexp.MustCompile("^\\[`([^`]+)` on pkg\\.go\\.dev\\]\\((https://pkg\\.go\\.dev/[^)\\s]+)\\)$")
	pkgFact  = regexp.MustCompile(`^\s*[-*]\s+(Package path|Module|Language version):\s*(.+)$`)
)

func footer(d *docs.Docs, text string) []string {
	var keep []string
	for _, p := range docs.Paragraphs(text) {
		t := strings.TrimSpace(p)
		if m := addedIn.FindStringSubmatch(t); m != nil {
			d.Since = m[1]
			continue
		}
		if m := pkgGoDev.FindStringSubmatch(t); m != nil {
			d.Origin, d.OriginLink, d.Name = "pkg.go.dev", m[2], m[1]
			continue
		}
		var facts []string
		for _, l := range strings.Split(p, "\n") {
			m := pkgFact.FindStringSubmatch(l)
			if m == nil {
				facts = nil
				break
			}
			facts = append(facts, l)
			switch m[1] {
			case "Package path":
				d.Place = m[2]
			case "Module":
				d.Rows = append(d.Rows, docs.Row{Label: "Module", Name: m[2]})
			case "Language version":
				d.Rows = append(d.Rows, docs.Row{Label: "Go version", Name: m[2]})
			}
		}
		if facts != nil {
			continue
		}
		keep = append(keep, p)
	}
	return keep
}

func pkgName(d *docs.Docs) string {
	label := d.Name
	d.Name = ""
	if d.OriginLink == "" {
		return ""
	}
	u, err := url.Parse(d.OriginLink)
	if err != nil {
		return ""
	}
	d.Place = strings.Trim(u.Path, "/")
	if before, _, ok := strings.Cut(u.Fragment, "."); ok {
		d.Owner = before
	}
	if d.Place == "builtin" {
		return ""
	}
	label = strings.TrimPrefix(label, "(")
	if name, _, ok := strings.Cut(label, "."); ok {
		return strings.TrimPrefix(name, "*")
	}
	return ""
}

var (
	sizeNote = regexp.MustCompile(`\s*// size=\d+.*$`)
	declKind = regexp.MustCompile(`^(package|type|func|field|var|const)\s+(?:\(([^)]*)\)\s*)?([\w.]+)`)
)

func readDecl(d *docs.Docs, decl, pkg string) {
	if strings.TrimSpace(decl) == "" {
		return
	}
	lines := strings.Split(decl, "\n")
	commented := false
	for i, l := range lines {
		if s := sizeNote.ReplaceAllString(l, ""); s != l {
			lines[i] = s
		}
		if strings.Contains(lines[i], "//") {
			commented = true
		}
	}
	head := lines[0]
	if m := declKind.FindStringSubmatch(head); m != nil {
		name := m[3]
		if i := strings.LastIndexByte(name, '.'); i >= 0 {
			name = name[i+1:]
		}
		d.Name = name
		switch m[1] {
		case "package":
			d.Kind = "package"
			if d.Place == "" || d.Place == name {
				d.Place = ""
			}
		case "type":
			d.Kind = "type"
			switch rest := strings.TrimSpace(head[len(m[0]):]); {
			case strings.HasPrefix(rest, "struct"), typeParams(rest, "struct"):
				d.Kind = "struct"
			case strings.HasPrefix(rest, "interface"), typeParams(rest, "interface"):
				d.Kind = "interface"
			}
		case "func":
			d.Kind = "func"
			if m[2] != "" {
				d.Kind = "method"
			}
		case "field":
			d.Kind = "field"
			lines[0] = strings.TrimPrefix(head, "field ")
		default:
			d.Kind = m[1]
		}
	}
	for i := range lines {
		lines[i] = unqualified(lines[i], pkg)
	}
	n := len(lines)
	if n > 2 && strings.HasSuffix(strings.TrimSpace(lines[0]), "{") && strings.TrimSpace(lines[n-1]) == "}" && (d.Kind == "struct" || d.Kind == "interface") {
		d.Signature = strings.TrimRight(lines[0], " ")
		d.Close = lines[n-1]
		d.Members = members(lines[1:n-1], d.Kind == "struct")
		if commented {
			d.Commented = strings.Join(lines, "\n")
		}
		return
	}
	d.Signature = strings.Join(lines, "\n")
}

func typeParams(rest, kind string) bool {
	if !strings.HasPrefix(rest, "[") {
		return false
	}
	if i := strings.LastIndexByte(rest, ']'); i >= 0 {
		return strings.HasPrefix(strings.TrimSpace(rest[i+1:]), kind)
	}
	return false
}

func members(body []string, aligned bool) []string {
	type field struct{ name, rest string }
	var fs []field
	width := 0
	for _, l := range body {
		t := strings.TrimSpace(stripComment(l))
		if t == "" {
			continue
		}
		f := field{rest: t}
		if aligned {
			if i := nameEnd(t); i > 0 && i < len(t) {
				f.name, f.rest = t[:i], strings.TrimSpace(t[i:])
				width = max(width, len([]rune(f.name)))
			}
		}
		fs = append(fs, f)
	}
	out := make([]string, 0, len(fs))
	for _, f := range fs {
		if f.name == "" {
			out = append(out, f.rest)
			continue
		}
		out = append(out, f.name+strings.Repeat(" ", width-len([]rune(f.name))+1)+f.rest)
	}
	return out
}

func nameEnd(t string) int {
	for i := 0; i < len(t); i++ {
		if t[i] == ' ' || t[i] == '\t' {
			if i > 0 && t[i-1] == ',' {
				continue
			}
			return i
		}
		if t[i] == '*' || t[i] == '(' || t[i] == '[' || t[i] == '.' {
			return 0
		}
	}
	return 0
}

func stripComment(l string) string {
	var q byte
	for i := 0; i < len(l); i++ {
		c := l[i]
		switch {
		case q != 0:
			if c == q {
				q = 0
			} else if c == '\\' && q == '"' {
				i++
			}
		case c == '"' || c == '`' || c == '\'':
			q = c
		case c == '/' && i+1 < len(l) && l[i+1] == '/':
			return l[:i]
		}
	}
	return l
}

func dropReceiver(m string) string {
	m = strings.TrimPrefix(m, "func ")
	if !strings.HasPrefix(m, "(") {
		return m
	}
	depth := 0
	for i := 0; i < len(m); i++ {
		switch m[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return strings.TrimSpace(m[i+1:])
			}
		}
	}
	return m
}

func unqualified(l, pkg string) string {
	if pkg == "" || !strings.Contains(l, pkg+".") {
		return l
	}
	var b strings.Builder
	var q byte
	for i := 0; i < len(l); i++ {
		c := l[i]
		if q != 0 {
			if c == q {
				q = 0
			} else if c == '\\' && q == '"' && i+1 < len(l) {
				b.WriteByte(c)
				i++
				c = l[i]
			}
			b.WriteByte(c)
			continue
		}
		if c == '"' || c == '`' || c == '\'' {
			q = c
			b.WriteByte(c)
			continue
		}
		if strings.HasPrefix(l[i:], pkg+".") && (i == 0 || !ident(l[i-1])) && i+len(pkg)+1 < len(l) && ident(l[i+len(pkg)+1]) {
			i += len(pkg)
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}

func ident(c byte) bool {
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c >= 0x80
}
