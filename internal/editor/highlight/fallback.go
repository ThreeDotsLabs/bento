package highlight

import (
	"strings"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
)

type Astro struct{}

var (
	astroScript = Chroma{Lexer: lexers.Get("typescript")}
	astroMarkup = Chroma{Lexer: lexers.Get("html")}
)

func (Astro) Highlight(lines []string) [][]Span {
	out := make([][]Span, len(lines))
	body := 0
	if end := frontmatterEnd(lines); end > 0 {
		copy(out[1:end], astroScript.Highlight(lines[1:end]))
		out[0] = []Span{{Start: 0, End: len([]rune(lines[0])), Kind: Punctuation}}
		out[end] = []Span{{Start: 0, End: len([]rune(lines[end])), Kind: Punctuation}}
		body = end + 1
	}
	copy(out[body:], astroMarkup.Highlight(lines[body:]))
	return out
}

func frontmatterEnd(lines []string) int {
	if len(lines) == 0 || strings.TrimRight(lines[0], " \t\r") != "---" {
		return 0
	}
	for i := 1; i < len(lines); i++ {
		if strings.TrimRight(lines[i], " \t\r") == "---" {
			return i
		}
	}
	return 0
}

var Generic = chroma.MustNewLexer(&chroma.Config{Name: "Text"}, func() chroma.Rules {
	return chroma.Rules{
		"root": {
			{Pattern: `\s+`, Type: chroma.TextWhitespace},
			{Pattern: `<!--[\s\S]*?-->`, Type: chroma.CommentMultiline},
			{Pattern: `/\*[\s\S]*?\*/`, Type: chroma.CommentMultiline},
			{Pattern: `(?<![^\s])(?://|#|--)(?=\s|$)[^\n]*`, Type: chroma.CommentSingle},
			{Pattern: `"(?:\\.|[^"\\\n])*"`, Type: chroma.LiteralStringDouble},
			{Pattern: `(?<![\p{L}\p{N}])'(?:\\.|[^'\\\n])*'`, Type: chroma.LiteralStringSingle},
			{Pattern: "`[^`\\n]*`", Type: chroma.LiteralStringBacktick},
			{Pattern: `(?:true|false|null|nil|undefined|None|True|False)(?![\p{L}\p{N}_])`, Type: chroma.KeywordConstant},
			{Pattern: `(?:0[xX][0-9a-fA-F]+|\d+(?:\.\d+)?(?:[eE][+-]?\d+)?)(?![\p{L}\p{N}_])`, Type: chroma.LiteralNumber},
			{Pattern: `</?[A-Za-z][\w:.-]*|/?>`, Type: chroma.NameTag},
			{Pattern: `[\p{L}\p{N}_]+`, Type: chroma.Text},
			{Pattern: `[{}\[\]()]`, Type: chroma.Punctuation},
			{Pattern: `.`, Type: chroma.Text},
		},
	}
})
