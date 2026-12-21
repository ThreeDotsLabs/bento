package clangd

import (
	"regexp"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/lang/docs"
)

func (Adapter) ReadDocs(md string) docs.Docs { return readDocs(md) }

func readDocs(md string) docs.Docs {
	d := docs.Docs{Read: true, Lang: "cpp"}
	cs := docs.Chunks(md)
	var text []string
	var types []docs.Row
	header := ""
	params := false
	for i, c := range cs {
		switch c.Kind {
		case docs.Fence:
			if i == len(cs)-1 || c.Lang == "" && d.Kind == "" && d.Signature == "" {
				readDecl(&d, c.Lang, c.Text)
			} else {
				text = append(text, docs.Fenced(c.Lang, c.Text))
			}
		case docs.Text:
			for _, p := range docs.Paragraphs(c.Text) {
				t := strings.TrimSpace(p)
				if params {
					params = false
					if strings.HasPrefix(t, "- ") {
						for _, l := range strings.Split(t, "\n") {
							types = append(types, aka(strings.TrimPrefix(strings.TrimSpace(l), "- "))...)
						}
						continue
					}
				}
				if m := headingRE.FindStringSubmatch(t); m != nil && i == 0 {
					d.Kind, d.Name = kindWord(m[1]), m[2]
					rest := strings.TrimSpace(t[len(m[0]):])
					if pm := providedRE.FindStringSubmatch(rest); pm != nil {
						header = pm[1]
					}
					continue
				}
				if pm := providedRE.FindStringSubmatch(t); pm != nil {
					header = pm[1]
					continue
				}
				switch {
				case strings.HasPrefix(t, "→ "):
					types = append(types, aka(strings.TrimPrefix(t, "→ "))...)
				case strings.HasPrefix(t, "Parameters:"):
					lines := strings.Split(t, "\n")[1:]
					params = len(lines) == 0
					for _, l := range lines {
						types = append(types, aka(strings.TrimPrefix(strings.TrimSpace(l), "- "))...)
					}
				case strings.HasPrefix(t, "Type: "):
					types = append(types, aka(strings.TrimPrefix(t, "Type: "))...)
				case sizeRE.MatchString(t):
				default:
					text = append(text, p)
				}
			}
		}
	}
	place(&d, header)
	body := docs.Tidy(strings.Join(text, "\n\n"))
	body, rows, since := docs.Tags(body)
	d.Text = strings.TrimSpace(docs.DoxygenMarks(docs.JoinLines(body)))
	for i := range rows {
		rows[i].Text = docs.DoxygenMarks(rows[i].Text)
	}
	d.Rows = docs.Grouped(append(rows, distinct(types)...))
	d.Since = since
	return d
}

var (
	headingRE  = regexp.MustCompile("^###\\s+(?:([\\w-]+)\\s+)?`([^`]+)`")
	providedRE = regexp.MustCompile("^provided by `([^`]+)`$")
	sizeRE     = regexp.MustCompile(`^(Size|Offset|Alignment): .*bytes`)
	inRE       = regexp.MustCompile(`^//\s*In (namespace )?(.+)$`)
	accessRE   = regexp.MustCompile(`^(public|private|protected):\s*`)
	akaRE      = regexp.MustCompile("^`(.+) \\(aka (.+)\\)`$")
)

func kindWord(k string) string {
	switch k {
	case "instance-method":
		return "method"
	case "static-method":
		return "static method"
	case "param":
		return "parameter"
	}
	return strings.ReplaceAll(k, "-", " ")
}

func readDecl(d *docs.Docs, lang, code string) {
	lines := strings.Split(strings.TrimRight(code, "\n"), "\n")
	if len(lines) > 0 {
		if m := inRE.FindStringSubmatch(strings.TrimSpace(lines[0])); m != nil {
			if m[1] != "" {
				d.Place = m[2]
			} else {
				d.Owner = templateOff(m[2])
			}
			lines = lines[1:]
		}
	}
	if len(lines) > 0 {
		lines[0] = accessRE.ReplaceAllString(lines[0], "")
	}
	d.Signature = strings.Join(lines, "\n")
	if lang == "" {
		d.Lang = ""
		if d.Kind == "" {
			d.Kind = "header"
		}
	}
}

func templateOff(s string) string {
	if i := strings.IndexByte(s, '<'); i > 0 {
		return s[:i]
	}
	return s
}

func place(d *docs.Docs, header string) {
	if d.Kind == "header" {
		d.Place = ""
		return
	}
	if header != "" && d.Owner != "" && !strings.Contains(d.Owner, "::") && standard(header) {
		d.Owner = "std::" + d.Owner
	}
	switch {
	case d.Place != "" && header != "":
		d.Place += " · " + header
	case header != "":
		d.Place = header
	}
}

func standard(h string) bool {
	return strings.HasPrefix(h, "<") && !strings.ContainsAny(h, "./")
}

func aka(s string) []docs.Row {
	m := akaRE.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return nil
	}
	name, is := m[1], m[2]
	if f := strings.Fields(name); len(f) > 1 && !strings.ContainsAny(f[len(f)-1], "&*>") {
		name = strings.Join(f[:len(f)-1], " ")
	}
	name, is = bare(name), bare(is)
	if name == is || name == "" {
		return nil
	}
	return []docs.Row{{Label: docs.Types, Name: name, Text: "is `" + is + "`"}}
}

func distinct(rows []docs.Row) []docs.Row {
	var out []docs.Row
	for _, r := range rows {
		seen := false
		for _, o := range out {
			seen = seen || o == r
		}
		if !seen {
			out = append(out, r)
		}
	}
	return out
}

func bare(t string) string {
	t = strings.TrimSpace(t)
	t = strings.TrimPrefix(t, "const ")
	for _, s := range []string{"&&", "&", "*"} {
		t = strings.TrimSpace(strings.TrimSuffix(t, s))
	}
	return strings.TrimSpace(strings.TrimPrefix(t, "typename "))
}
