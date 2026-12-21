package kotlinlsp

import (
	"regexp"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/lang/docs"
)

func (Adapter) ReadDocs(md string) docs.Docs { return readDocs(md) }

func readDocs(md string) docs.Docs {
	d := docs.Docs{Read: true, Lang: "kotlin"}
	var text []string
	for _, c := range docs.Chunks(md) {
		switch {
		case c.Kind == docs.Fence && d.Signature == "":
			d.Signature = strings.TrimRight(c.Text, "\n")
			if c.Lang != "" {
				d.Lang = c.Lang
			}
		case c.Kind == docs.Fence:
			text = append(text, docs.Fenced(c.Lang, c.Text))
		case c.Kind == docs.Text:
			text = append(text, c.Text)
		}
	}
	if m := declKind.FindStringSubmatch(d.Signature); m != nil {
		d.Kind, d.Name = kindOf(strings.Fields(m[1])), m[2]
	}
	body, rows, since := docs.Tags(docs.Tidy(strings.Join(text, "\n\n")))
	d.Text, d.Rows, d.Since = strings.TrimSpace(body), rows, since
	return d
}

var declKind = regexp.MustCompile(`^((?:(?:public|private|protected|internal|open|abstract|sealed|data|enum|annotation|inline|value|const|override|suspend|operator|infix|tailrec|external|lateinit|companion|fun)\s+)*(?:class|interface|object|fun|val|var|typealias))\s+(?:<[^>]*>\s*)?([\w.]+)`)

func kindOf(words []string) string {
	kind := words[len(words)-1]
	has := func(w string) bool {
		for _, x := range words {
			if x == w {
				return true
			}
		}
		return false
	}
	switch {
	case kind == "fun":
		return "function"
	case kind == "val" && has("const"):
		return "constant"
	case kind == "val" || kind == "var":
		return "property"
	case kind == "class" && has("enum"):
		return "enum"
	case kind == "class" && has("data"):
		return "data class"
	case kind == "interface" && has("fun"):
		return "fun interface"
	}
	return kind
}
