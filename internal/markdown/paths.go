package markdown

import (
	"regexp"
	"strings"
)

var (
	codePathRE  = regexp.MustCompile(`^((?:\./)?[\w.\-+@]+(?:/[\w.\-+@]+)*/?)(:\d+(?:[:-]\d+)?)?$`)
	codeLinesRE = regexp.MustCompile(`^:\d+(?:[:-]\d+)?$`)
	textPathRE  = regexp.MustCompile(`(^|[\s(\["'])((?:[\w.\-+]+/)*[\w\-+][\w.\-+]*\.[A-Za-z]\w*(:\d+(?:[:-]\d+)?)?)`)
)

func markPaths(doc []Block, first string) string {
	eachInlines(doc, func(in []Inline, heading bool) []Inline {
		if heading {
			first = ""
			return in
		}
		last := ""
		named := func(file string) {
			last = file
			if first == "" {
				first = file
			}
		}
		var out []Inline
		for _, x := range in {
			switch {
			case x.Link != "" || x.Image:
				out = append(out, x)
			case x.Code:
				if m := codePathRE.FindStringSubmatch(x.Text); m != nil && (m[2] != "" || strings.ContainsAny(strings.TrimPrefix(m[1], "./"), "/.")) {
					x.Path = x.Text
					if m[2] != "" {
						named(m[1])
					}
				} else if file := cmpOr(last, first); file != "" && codeLinesRE.MatchString(x.Text) {
					x.Path = file + x.Text
				}
				out = append(out, x)
			default:
				out = appendTextPaths(out, x, named)
			}
		}
		return out
	})
	return first
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func appendTextPaths(out []Inline, x Inline, named func(file string)) []Inline {
	from := 0
	for from < len(x.Text) {
		rest := x.Text[from:]
		m := textPathRE.FindStringSubmatchIndex(rest)
		if m == nil {
			break
		}
		start, end := m[4], m[5]
		if end < len(rest) && (rest[end] == '/' || rest[end] == '@') {
			out = append(out, cut(x, from, from+end))
			from += end
			continue
		}
		if start > 0 {
			out = append(out, cut(x, from, from+start))
		}
		y := cut(x, from+start, from+end)
		y.Path = y.Text
		out = append(out, y)
		if m[6] >= 0 {
			named(rest[start:m[6]])
		}
		from += end
	}
	if from < len(x.Text) {
		out = append(out, cut(x, from, len(x.Text)))
	}
	return joinPlain(out)
}

func joinPlain(in []Inline) []Inline {
	out := in[:0]
	for _, x := range in {
		if n := len(out); n > 0 && x.Path == "" && out[n-1].Path == "" && out[n-1].Link == "" && !out[n-1].Code && !x.Code && x.Link == "" && !x.Image && !out[n-1].Image {
			if sameStyle(out[n-1], x) {
				join(&out[n-1], x)
				continue
			}
		}
		out = append(out, x)
	}
	return out
}

func eachInlines(doc []Block, fn func(in []Inline, heading bool) []Inline) {
	for i := range doc {
		b := &doc[i]
		switch b.Kind {
		case Paragraph, Heading:
			b.Inlines = fn(b.Inlines, b.Kind == Heading)
		case List:
			for j := range b.Items {
				eachInlines(b.Items[j].Blocks, fn)
			}
		case Quote, Details:
			eachInlines(b.Children, fn)
		case Table:
			for _, row := range b.Rows {
				for c := range row {
					row[c] = fn(row[c], false)
				}
			}
		}
	}
}
