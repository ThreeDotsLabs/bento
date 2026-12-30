package markdown

import (
	"bytes"
	"strings"

	"github.com/yuin/goldmark/text"
)

func ParseFile(src string) []Block {
	all := []byte(src)
	front, body := cutFrontMatter(all)
	if front == nil {
		return parse(all, false)
	}
	doc := md.Parser().Parse(text.NewReader(body))
	return append([]Block{*front}, blocks(doc, body, newLines(body), front.To+1, nil)...)
}

func cutFrontMatter(all []byte) (*Block, []byte) {
	n, lang := frontMatterOf(all)
	if n == 0 {
		return nil, all
	}
	body := bytes.Clone(all)
	for i := range n {
		if body[i] != '\n' && body[i] != '\r' {
			body[i] = ' '
		}
	}
	end := bytes.Count(all[:n], []byte("\n"))
	if all[n-1] != '\n' {
		end++
	}
	lines := strings.Split(string(all[:n]), "\n")[:end]
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, "\r")
	}
	return &Block{Kind: Code, Front: true, Lang: lang, Text: strings.Join(lines, "\n"), From: 1, To: end, TextLine: 1}, body
}

func frontMatterOf(src []byte) (int, string) {
	fence, lang := "", ""
	for _, f := range [...][2]string{{"---", "yaml"}, {"+++", "toml"}} {
		if bytes.HasPrefix(src, []byte(f[0]+"\n")) || bytes.HasPrefix(src, []byte(f[0]+"\r\n")) {
			fence, lang = f[0], f[1]
		}
	}
	if fence == "" {
		return 0, ""
	}
	at := bytes.IndexByte(src, '\n') + 1
	for at < len(src) {
		end := len(src)
		if nl := bytes.IndexByte(src[at:], '\n'); nl >= 0 {
			end = at + nl + 1
		}
		if string(bytes.TrimRight(src[at:end], "\r\n")) == fence {
			return end, lang
		}
		at = end
	}
	return 0, ""
}
