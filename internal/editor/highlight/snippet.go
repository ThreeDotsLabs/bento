package highlight

import (
	"strings"
	"sync"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
)

func Snippet(lang, text string) [][]Span {
	l := ForLanguage(lang)
	if l == nil {
		return nil
	}
	return Chroma{Lexer: l}.Highlight(strings.Split(text, "\n"))
}

func GoMethod(line string) []Span {
	l := ForLanguage("go")
	return lexLines(l, []string{line}, func(toks []lexed, text string) []lexed {
		goRules(toks, text, goMethodWraps)
		return toks
	})[0]
}

func Line(l chroma.Lexer, text string) []Span {
	if l == nil {
		return nil
	}
	return Chroma{Lexer: l}.Highlight([]string{text})[0]
}

var languageLexers sync.Map

func ForLanguage(lang string) chroma.Lexer {
	if l, ok := languageLexers.Load(lang); ok {
		lexer, _ := l.(chroma.Lexer)
		return lexer
	}
	lexer := Named(lang)
	if lexer == nil && lang != "" {
		lexer = lexers.Get(lang)
	}
	if lexer != nil && lexer.Config().Name == "plaintext" {
		lexer = nil
	}
	languageLexers.Store(lang, lexer)
	return lexer
}
