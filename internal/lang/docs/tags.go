package docs

import (
	"regexp"
	"strings"
)

func Tags(md string) (text string, rows []Row, since string) {
	var keep []string
	var cur *Row
	var curTag string
	end := func() {
		if cur == nil {
			return
		}
		cur.Text = strings.TrimSpace(cur.Text)
		if curTag == "since" {
			since = Unescape(strings.TrimSpace(cur.Name + " " + cur.Text))
		} else if cur.Label != "" && (cur.Name != "" || cur.Text != "") {
			rows = append(rows, *cur)
		}
		cur, curTag = nil, ""
	}
	fence := false
	for _, line := range strings.Split(md, "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			fence = !fence
		}
		if fence {
			end()
			keep = append(keep, line)
			continue
		}
		tag, rest, ok := tagOf(t)
		switch {
		case ok:
			end()
			switch label, named, known := tagLabel(tag); {
			case tag == "brief" || tag == "short" || tag == "details":
				keep = append(keep, rest)
			case !known:
			default:
				r := Row{Label: label}
				if named {
					r.Name, rest = tagName(rest)
				}
				r.Text = rest
				cur, curTag = &r, tag
			}
		case t == "":
			end()
			keep = append(keep, line)
		case cur != nil:
			cur.Text += " " + t
		default:
			keep = append(keep, line)
		}
	}
	end()
	return strings.Trim(strings.Join(keep, "\n"), "\n"), Grouped(rows), since
}

var tagRE = regexp.MustCompile(`^\*?[@\\]([A-Za-z]+|\{|\})\*?(?:\s+|$)(.*)$`)

func tagOf(line string) (tag, rest string, ok bool) {
	m := tagRE.FindStringSubmatch(line)
	if m == nil {
		return "", "", false
	}
	tag = strings.ToLower(m[1])
	if _, _, known := tagLabel(tag); !known && !dropped[tag] && tag != "brief" && tag != "short" && tag != "details" {
		return "", "", false
	}
	rest = strings.TrimSpace(m[2])
	rest = strings.TrimSpace(strings.TrimPrefix(rest, "—"))
	rest = strings.TrimSpace(strings.TrimPrefix(rest, "-"))
	return tag, rest, true
}

var dropped = map[string]bool{"headerfile": true, "relates": true, "related": true, "relatesalso": true, "ingroup": true,
	"addtogroup": true, "defgroup": true, "file": true, "internal": true, "{": true, "}": true, "name": true, "class": true}

func tagLabel(tag string) (label string, named, known bool) {
	switch tag {
	case "param", "arg", "argument", "property":
		return Parameters, true, true
	case "tparam", "typeparam", "template":
		return TypeParameters, true, true
	case "return", "returns", "result":
		return Returns, false, true
	case "throws", "throw", "exception", "raises":
		return Throws, true, true
	case "see", "sa", "seealso":
		return SeeAlso, false, true
	case "since":
		return "since", false, true
	case "deprecated":
		return "Deprecated", false, true
	case "note", "remark", "remarks":
		return "Note", false, true
	case "warning", "attention":
		return "Warning", false, true
	case "pre":
		return "Requires", false, true
	case "post":
		return "Ensures", false, true
	case "receiver":
		return "Receiver", false, true
	case "constructor":
		return "Constructor", false, true
	case "sample", "example":
		return "Example", false, true
	case "author":
		return "Author", false, true
	}
	return "", false, false
}

func tagName(rest string) (name, text string) {
	rest = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(rest, "[in]"), "[out]"))
	rest = strings.TrimSpace(strings.TrimPrefix(rest, "[in,out]"))
	if rest == "" {
		return "", ""
	}
	var n string
	switch rest[0] {
	case '`':
		if i := strings.IndexByte(rest[1:], '`'); i >= 0 {
			n, rest = rest[1:1+i], rest[2+i:]
		}
	case '{':
		if i := strings.IndexByte(rest, '}'); i >= 0 {
			n, rest = rest[1:i], rest[i+1:]
		}
	}
	if n == "" {
		n, rest, _ = strings.Cut(rest, " ")
		n = Unescape(n)
	}
	rest = strings.TrimSpace(rest)
	rest = strings.TrimSpace(strings.TrimPrefix(rest, "—"))
	rest = strings.TrimSpace(strings.TrimPrefix(rest, "- "))
	return n, rest
}

func Grouped(rows []Row) []Row {
	if len(rows) < 2 {
		return rows
	}
	var order []string
	by := map[string][]Row{}
	for _, r := range rows {
		if _, ok := by[r.Label]; !ok {
			order = append(order, r.Label)
		}
		by[r.Label] = append(by[r.Label], r)
	}
	out := make([]Row, 0, len(rows))
	for _, l := range order {
		out = append(out, by[l]...)
	}
	return out
}
