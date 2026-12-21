package highlight

import (
	"path/filepath"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
)

type Kind uint8

const (
	Plain Kind = iota
	Keyword
	Type
	Builtin
	String
	Escape
	Comment
	Preproc
	Number
	Constant
	Function
	Name
	Attribute
	Tag
	Operator
	Punctuation
	Heading
	Emphasis
	Strong
	Inserted
	Deleted
	Marker
	Done
	Namespace
)

var kindNames = [...]string{
	"Plain", "Keyword", "Type", "Builtin", "String", "Escape", "Comment",
	"Preproc", "Number", "Constant", "Function", "Name", "Attribute", "Tag",
	"Operator", "Punctuation", "Heading", "Emphasis", "Strong", "Inserted",
	"Deleted", "Marker", "Done", "Namespace",
}

func (k Kind) String() string {
	if int(k) < len(kindNames) {
		return kindNames[k]
	}
	return "Kind(?)"
}

type Style uint8

const (
	Bold Style = 1 << iota
	Italic
	Strike
)

type Span struct {
	Start, End int
	Kind       Kind
	Style      Style
}

type Highlighter interface {
	Highlight(lines []string) [][]Span
}

func ForPath(path string) Highlighter {
	if isAstro(path) {
		return Astro{}
	}
	if l := lexerFor(path); l != nil {
		if l.Config().Name == markdownLexer {
			return Markdown{Chroma: Chroma{Lexer: l}}
		}
		return Chroma{Lexer: l}
	}
	if isPlainText(path) {
		return None{}
	}
	return Chroma{Lexer: Generic}
}

func Lexer(path string) chroma.Lexer {
	if isAstro(path) {
		return astroMarkup.Lexer
	}
	if l := lexerFor(path); l != nil {
		return l
	}
	if isPlainText(path) {
		return nil
	}
	return Generic
}

func isAstro(path string) bool { return strings.EqualFold(filepath.Ext(path), ".astro") }

func isPlainText(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case "", ".txt", ".text", ".log":
		return true
	}
	return false
}

func Language(path string) string {
	base := filepath.Base(path)
	if name, ok := languages.Load(base); ok {
		return name.(string)
	}
	name := language(base)
	languages.Store(base, name)
	return name
}

var languages sync.Map

func language(path string) string {
	if isAstro(path) {
		return "Astro"
	}
	l := lexerFor(path)
	if l == nil {
		return "Plain text"
	}
	name := l.Config().Name
	if nice, ok := languageNames[name]; ok {
		return nice
	}
	return name
}

var languageNames = map[string]string{
	"markdown": "Markdown",
	"Docker":   "Dockerfile",
	"Bash":     "Shell",
}

func lexerFor(path string) chroma.Lexer {
	base := filepath.Base(path)
	l := match(base)
	if l == nil {
		if ext := strings.TrimPrefix(filepath.Ext(base), "."); ext != "" {
			l = lexers.Get(ext)
		}
	}
	if l == nil || l.Config().Name == "plaintext" {
		return nil
	}
	return l
}

type None struct{}

func (None) Highlight(lines []string) [][]Span { return nil }

type Chroma struct {
	Lexer chroma.Lexer
}

func (c Chroma) Highlight(lines []string) [][]Span {
	if c.Lexer == nil {
		return make([][]Span, len(lines))
	}
	name := c.Lexer.Config().Name
	return lexLines(c.Lexer, lines, func(toks []lexed, text string) []lexed {
		return applyRules(name, toks, text)
	})
}

func lexLines(l chroma.Lexer, lines []string, rules func([]lexed, string) []lexed) [][]Span {
	out := make([][]Span, len(lines))
	text := strings.Join(lines, "\n")
	it, err := l.Tokenise(&chroma.TokeniseOptions{State: "root"}, text)
	if err != nil {
		return out
	}
	var toks []lexed
	for t := it(); t != chroma.EOF; t = it() {
		toks = append(toks, lexed{typ: t.Type, kind: kindOf(t.Type), val: t.Value})
	}
	toks = rules(toks, text)
	line, col := 0, 0
	for _, t := range toks {
		kind := t.kind
		v := t.val
		for v != "" && line < len(lines) {
			part := v
			nl := strings.IndexByte(v, '\n')
			if nl >= 0 {
				part = v[:nl]
			}
			n := utf8.RuneCountInString(part)
			if n > 0 && kind != Plain {
				out[line] = addSpan(out[line], Span{Start: col, End: col + n, Kind: kind})
			}
			col += n
			if nl < 0 {
				break
			}
			v = v[nl+1:]
			line++
			col = 0
		}
	}
	return out
}

func addSpan(spans []Span, s Span) []Span {
	if n := len(spans); n > 0 && spans[n-1].End == s.Start && spans[n-1].Kind == s.Kind && spans[n-1].Style == s.Style {
		spans[n-1].End = s.End
		return spans
	}
	return append(spans, s)
}

func kindOf(t chroma.TokenType) Kind {
	switch t {
	case chroma.KeywordType, chroma.NameClass, chroma.NameException:
		return Type
	case chroma.KeywordConstant, chroma.NameConstant:
		return Constant
	case chroma.OperatorWord:
		return Keyword
	case chroma.LiteralStringEscape, chroma.LiteralStringInterpol:
		return Escape
	case chroma.CommentPreproc:
		return Preproc
	case chroma.CommentPreprocFile:
		return String
	case chroma.NameNamespace:
		return Namespace
	case chroma.NameFunction, chroma.NameFunctionMagic:
		return Function
	case chroma.NameBuiltin, chroma.NameBuiltinPseudo:
		return Builtin
	case chroma.NameAttribute, chroma.NameDecorator:
		return Attribute
	case chroma.NameTag:
		return Tag
	case chroma.GenericHeading, chroma.GenericSubheading:
		return Heading
	case chroma.GenericEmph:
		return Emphasis
	case chroma.GenericStrong:
		return Strong
	case chroma.GenericInserted:
		return Inserted
	case chroma.GenericDeleted:
		return Deleted
	}
	switch {
	case t.InCategory(chroma.Keyword):
		return Keyword
	case t.InSubCategory(chroma.LiteralString):
		return String
	case t.InSubCategory(chroma.LiteralNumber):
		return Number
	case t.InCategory(chroma.Comment):
		return Comment
	case t.InCategory(chroma.Name):
		return Name
	case t.InCategory(chroma.Operator):
		return Operator
	case t.InCategory(chroma.Punctuation):
		return Punctuation
	}
	return Plain
}
