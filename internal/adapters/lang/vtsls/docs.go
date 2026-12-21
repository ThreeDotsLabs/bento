package vtsls

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/lang/docs"
)

func (Adapter) ReadDocs(md string) docs.Docs { return readDocs(md) }

func readDocs(md string) docs.Docs {
	d := docs.Docs{Read: true, Lang: "typescript"}
	cs := docs.Chunks(md)
	start := 0
	if len(cs) > 0 && cs[0].Kind == docs.Fence {
		readDecl(&d, cs[0].Text)
		start = 1
	}
	var keep []string
	for _, line := range strings.Split(docs.Rejoin(cs[start:]), "\n") {
		if m := mdn.FindStringSubmatch(strings.TrimSpace(line)); m != nil {
			d.Origin, d.OriginLink = "MDN", m[1]
			continue
		}
		keep = append(keep, line)
	}
	text, rows, since := docs.Tags(docs.Tidy(strings.Join(keep, "\n")))
	d.Text, d.Rows, d.Since = strings.TrimSpace(text), rows, since
	return d
}

var (
	mdn      = regexp.MustCompile(`^\[MDN Reference\]\((https?://[^)\s]+)\)$`)
	bracket  = regexp.MustCompile(`^\(([a-z][a-z ]*)\) (.*)$`)
	keyword  = regexp.MustCompile(`^(const|let|var|function|class|interface|type|enum|namespace|module|constructor|import|alias)\s+([\w$]+)`)
	owned    = regexp.MustCompile(`^((?:[\w$]+\.)+)([\w$]+)`)
	overload = regexp.MustCompile(`\s*\(\+(\d+) overloads?\)\s*$`)
)

func readDecl(d *docs.Docs, decl string) {
	lines := strings.Split(strings.TrimSpace(decl), "\n")
	for i, l := range lines {
		if m := overload.FindStringSubmatch(l); m != nil {
			n, _ := strconv.Atoi(m[1])
			d.Unsent += n
			lines[i] = l[:len(l)-len(m[0])]
		}
	}
	first := lines[0]
	switch {
	case bracket.MatchString(first):
		m := bracket.FindStringSubmatch(first)
		d.Kind, first = m[1], m[2]
		if o := owned.FindStringSubmatch(first); o != nil {
			d.Owner = strings.TrimSuffix(o[1], ".")
			d.Name = o[2]
			first = first[len(o[1]):]
		} else {
			d.Name = nameOf(first)
		}
	case keyword.MatchString(first):
		m := keyword.FindStringSubmatch(first)
		d.Kind, d.Name = m[1], m[2]
	}
	lines[0] = first
	d.Signature = strings.Join(lines, "\n")
}

func nameOf(s string) string {
	end := strings.IndexAny(s, "(:<? ")
	if end < 0 {
		return s
	}
	return s[:end]
}
