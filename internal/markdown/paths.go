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

func markPaths(doc []Block) {
	first := ""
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
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func appendTextPaths(out []Inline, x Inline, named func(file string)) []Inline {
	rest := x.Text
	for rest != "" {
		m := textPathRE.FindStringSubmatchIndex(rest)
		if m == nil {
			break
		}
		start, end := m[4], m[5]
		if end < len(rest) && (rest[end] == '/' || rest[end] == '@') {
			y := x
			y.Text = rest[:end]
			out = append(out, y)
			rest = rest[end:]
			continue
		}
		if start > 0 {
			y := x
			y.Text = rest[:start]
			out = append(out, y)
		}
		y := x
		y.Text, y.Path = rest[start:end], rest[start:end]
		out = append(out, y)
		if m[6] >= 0 {
			named(rest[start:m[6]])
		}
		rest = rest[end:]
	}
	if rest != "" {
		y := x
		y.Text = rest
		out = append(out, y)
	}
	return joinPlain(out)
}

func joinPlain(in []Inline) []Inline {
	out := in[:0]
	for _, x := range in {
		if n := len(out); n > 0 && x.Path == "" && out[n-1].Path == "" && out[n-1].Link == "" && !out[n-1].Code && !x.Code && x.Link == "" && !x.Image && !out[n-1].Image {
			p := out[n-1]
			p.Text = ""
			q := x
			q.Text = ""
			if p == q {
				out[n-1].Text += x.Text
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
