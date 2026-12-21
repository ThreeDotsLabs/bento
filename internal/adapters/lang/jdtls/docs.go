package jdtls

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/ThreeDotsLabs/bento/internal/lang/docs"
)

func (Adapter) ReadDocs(md string) docs.Docs { return readDocs(md) }

func readDocs(md string) docs.Docs {
	d := docs.Docs{Read: true, Lang: "java"}
	cs := docs.Chunks(md)
	start := 0
	if len(cs) > 0 && cs[0].Kind == docs.Fence {
		readDecl(&d, strings.TrimSpace(cs[0].Text))
		start = 1
	}
	text := docs.Rejoin(cs[start:])
	text, d.Origin, d.OriginLink = docs.SourceLine(text)
	text = docs.Tidy(text)
	d.Text, d.Rows, d.Since = javadoc(text, d.Name)
	return d
}

var (
	localDecl = regexp.MustCompile(`^(.+?) - ([\w.$]+)\(([^)]*)\)$`)
	dotted    = regexp.MustCompile(`^[\w$]+(\.[\w$]+)+$`)
)

func readDecl(d *docs.Docs, decl string) {
	if strings.Contains(decl, "\n") {
		d.Signature = decl
		return
	}
	if m := localDecl.FindStringSubmatch(decl); m != nil {
		d.Kind, d.Signature = "variable", m[1]
		d.Name = lastWord(m[1])
		_, owner, method := splitQualified(m[2])
		args := "()"
		if strings.TrimSpace(m[3]) != "" {
			args = "(…)"
		}
		d.Place = strings.TrimPrefix(owner+"."+method, ".") + args
		return
	}
	if dotted.MatchString(decl) {
		pkg, owner, name := splitQualified(decl)
		if owner == "" && !upper(name) {
			d.Kind, d.Place = "package", decl
			return
		}
		d.Kind, d.Name, d.Signature = "type", name, name
		d.Place = pkg
		if owner != "" {
			d.Place = strings.TrimPrefix(pkg+"."+owner, ".")
		}
		return
	}
	open := strings.IndexByte(decl, '(')
	if open < 0 {
		d.Kind, d.Signature, d.Name = "field", decl, lastWord(strings.SplitN(decl, " = ", 2)[0])
		return
	}
	head := decl[:open]
	sp := strings.LastIndexAny(head, " >")
	qualified := head[sp+1:]
	if !strings.Contains(qualified, ".") {
		d.Signature = decl
		return
	}
	pkg, owner, name := splitQualified(qualified)
	d.Name, d.Owner, d.Place = name, owner, pkg
	d.Kind = "method"
	if name == owner || owner == "" && upper(name) {
		d.Kind = "constructor"
	}
	d.Signature = strings.TrimSpace(head[:sp+1] + name + decl[open:])
}

func splitQualified(q string) (pkg, owner, name string) {
	parts := strings.Split(q, ".")
	name = parts[len(parts)-1]
	parts = parts[:len(parts)-1]
	i := 0
	for i < len(parts) && !upper(parts[i]) {
		i++
	}
	return strings.Join(parts[:i], "."), strings.Join(parts[i:], "."), name
}

func upper(s string) bool {
	for _, r := range s {
		return unicode.IsUpper(r)
	}
	return false
}

func lastWord(s string) string {
	f := strings.Fields(s)
	if len(f) == 0 {
		return ""
	}
	return f[len(f)-1]
}

var (
	boldInline = regexp.MustCompile(`^\*\*([A-Z][A-Za-z ]+):\*\*\s*(.*)$`)
	boldList   = regexp.MustCompile(`^[*-] \*\*([A-Z][A-Za-z ]+):\*\*\s*$`)
	listItem   = regexp.MustCompile(`^\s+[*-] (.*)$`)
	plainLabel = regexp.MustCompile(`^([A-Z][A-Za-z ]+):\s*$`)
	plainOne   = regexp.MustCompile(`^(Default):\s+(.+)$`)
	heading    = regexp.MustCompile(`^#{1,6}\s+(.+)$`)
)

var labels = map[string]struct {
	label string
	named bool
}{
	"Parameters":                  {docs.Parameters, true},
	"Type Parameters":             {docs.TypeParameters, true},
	"Returns":                     {docs.Returns, false},
	"Throws":                      {docs.Throws, true},
	"See Also":                    {docs.SeeAlso, false},
	"Specified by":                {docs.SpecifiedBy, false},
	"Overrides":                   {"Overrides", false},
	"API Note":                    {"API note", false},
	"Implementation Note":         {"Implementation", false},
	"Implementation Requirements": {"Requirements", false},
	"Author":                      {"Author", false},
	"Version":                     {"Version", false},
	"Default":                     {"Default", false},
	"Deprecated":                  {"Deprecated", false},
	"Since":                       {"since", false},
}

func javadoc(text, name string) (string, []docs.Row, string) {
	lines := strings.Split(text, "\n")
	var keep []string
	var rows []docs.Row
	since := ""
	var label string
	var named bool
	var items []string
	end := func() {
		if label == "" {
			return
		}
		if label == "since" {
			since = strings.TrimSpace(strings.Join(items, " "))
		} else {
			rows = append(rows, rowsOf(label, named, items)...)
		}
		label, named, items = "", false, nil
	}
	list := false
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		t := strings.TrimSpace(line)
		if i == firstNonBlank(lines) {
			if m := heading.FindStringSubmatch(t); m != nil && strings.TrimSpace(m[1]) == name {
				j := i + 1
				for j < len(lines) && strings.TrimSpace(lines[j]) == "" {
					j++
				}
				if j < len(lines) && strings.Contains(lines[j], name) {
					lines[j] = ""
				}
				continue
			}
		}
		if m := boldInline.FindStringSubmatch(t); m != nil {
			if l, ok := labels[m[1]]; ok && m[2] != "" {
				end()
				label, named, items = l.label, l.named, []string{m[2]}
				end()
				continue
			}
		}
		if m := boldList.FindStringSubmatch(t); m != nil {
			if l, ok := labels[m[1]]; ok {
				end()
				label, named, list = l.label, l.named, true
				continue
			}
		}
		if m := plainOne.FindStringSubmatch(t); m != nil {
			end()
			label, items = labels[m[1]].label, []string{"`" + m[2] + "`"}
			end()
			continue
		}
		if m := plainLabel.FindStringSubmatch(t); m != nil {
			if l, ok := labels[strings.TrimSpace(m[1])]; ok {
				end()
				label, named, list = l.label, l.named, false
				continue
			}
		}
		if label != "" {
			switch {
			case t == "":
				if !list {
					end()
					keep = append(keep, "")
				}
			case list && listItem.MatchString(line) && indent(line) <= 2:
				items = append(items, listItem.FindStringSubmatch(line)[1])
			case list && indent(line) > 0:
				if len(items) > 0 {
					items[len(items)-1] += " " + t
				}
			case list:
				end()
				keep = append(keep, line)
			default:
				if len(items) > 0 && (indent(line) > 0 || !named) {
					items[len(items)-1] += " " + t
				} else {
					items = append(items, t)
				}
			}
			continue
		}
		keep = append(keep, line)
	}
	end()
	return strings.TrimSpace(docs.JoinLines(strings.Join(keep, "\n"))), docs.Grouped(rows), since
}

func firstNonBlank(lines []string) int {
	for i, l := range lines {
		if strings.TrimSpace(l) != "" {
			return i
		}
	}
	return -1
}

func indent(l string) int { return len(l) - len(strings.TrimLeft(l, " \t")) }

var itemName = regexp.MustCompile("^(?:\\*\\*([^*]+)\\*\\*|`([^`]+)`|\\[([^\\]]+)\\]\\([^)]*\\)|([\\w.$<>]+))\\s*(?:-\\s+)?(.*)$")

func rowsOf(label string, named bool, items []string) []docs.Row {
	var out []docs.Row
	if !named {
		var texts []string
		for _, it := range items {
			if it = strings.TrimSpace(it); it != "" {
				texts = append(texts, it)
			}
		}
		if len(texts) == 0 {
			return nil
		}
		sep := " "
		if label == "Author" {
			sep = ", "
		}
		return []docs.Row{{Label: label, Text: strings.Join(texts, sep)}}
	}
	for _, it := range items {
		it = strings.TrimSpace(it)
		if it == "" {
			continue
		}
		m := itemName.FindStringSubmatch(it)
		if m == nil {
			out = append(out, docs.Row{Label: label, Text: it})
			continue
		}
		name := m[1] + m[2] + m[3] + m[4]
		out = append(out, docs.Row{Label: label, Name: name, Text: strings.TrimSpace(m[5])})
	}
	return out
}
