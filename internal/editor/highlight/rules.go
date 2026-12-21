package highlight

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/alecthomas/chroma/v2"
)

type lexed struct {
	typ  chroma.TokenType
	kind Kind
	val  string
}

func applyRules(lexer string, toks []lexed, text string) []lexed {
	switch lexer {
	case "Go":
		goRules(toks, text, goWraps)
	case "Java":
		toks = splitPaths(toks)
		javaRules(toks)
		cRules{ctorType: true}.run(toks)
	case "Kotlin":
		toks = splitPaths(toks)
		memberWords(toks)
		cRules{ctorType: true, trailingLambda: true}.run(toks)
	case "TypeScript":
		accessorWords(toks)
		memberWords(toks)
		generics(toks)
		cRules{modules: starImports(toks)}.run(toks)
	case "JavaScript":
		accessorWords(toks)
		memberWords(toks)
		cRules{modules: starImports(toks)}.run(toks)
	case "Python", "Python 2":
		toks = splitPaths(toks)
		cRules{ctorType: true, modules: pythonRules(toks)}.run(toks)
	case "C++", "C":
		cRules{scope: true}.run(toks)
	case "Bash":
		shellRules(toks)
	default:
		if strings.Contains(lexer, "SQL") {
			sqlRules(toks)
		}
	}
	return toks
}

type cRules struct {
	ctorType       bool
	scope          bool
	trailingLambda bool
	modules        map[string]bool
}

func (r cRules) run(toks []lexed) {
	for i := range toks {
		t := &toks[i]
		if !nameLike(*t) {
			continue
		}
		p, n := sig(toks, i, -1), sig(toks, i, 1)
		pv, nv := val(toks, p), val(toks, n)
		afterDot := pv == "." || pv == "?." || pv == "->"
		switch {
		case pv == "namespace" && p >= 0 && toks[p].kind == Keyword:
			t.kind = Namespace
		case nv == "(":
			if upperInitial(t.val) && (r.ctorType || pv == "new") {
				t.kind = Type
			} else {
				t.kind = Function
			}
		case nv == "<" && !upperInitial(t.val) && genericCall(toks, n):
			t.kind = Function
		case r.scope && scopeAt(toks, n):
			if capitalised(t.val) {
				t.kind = Type
			} else {
				t.kind = Namespace
			}
		case nv == "." && !afterDot && r.modules[t.val]:
			t.kind = Namespace
		case r.trailingLambda && afterDot && nv == "{":
			t.kind = Function
		case capitalised(t.val):
			t.kind = Type
		}
	}
}

func nameLike(t lexed) bool {
	return (t.kind == Name || t.kind == Plain) && isIdent(t.val)
}

func isIdent(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		if r == '_' || r == '$' || unicode.IsLetter(r) || i > 0 && unicode.IsDigit(r) {
			continue
		}
		return false
	}
	return true
}

func upperInitial(s string) bool {
	r, _ := utf8.DecodeRuneInString(s)
	return unicode.IsUpper(r)
}

func capitalised(s string) bool {
	if !upperInitial(s) {
		return false
	}
	if utf8.RuneCountInString(s) == 1 {
		return true
	}
	for _, r := range s {
		if unicode.IsLower(r) {
			return true
		}
	}
	return false
}

func sig(toks []lexed, i, dir int) int {
	for j := i + dir; j >= 0 && j < len(toks); j += dir {
		if strings.TrimSpace(toks[j].val) != "" {
			return j
		}
	}
	return -1
}

func val(toks []lexed, i int) string {
	if i < 0 {
		return ""
	}
	return strings.TrimSpace(toks[i].val)
}

func genericCall(toks []lexed, i int) bool {
	depth := 0
	for j := i; j < len(toks) && j < i+64; j++ {
		v := strings.TrimSpace(toks[j].val)
		switch {
		case v == "":
		case v == "<":
			depth++
		case v == ">" || v == ">>":
			depth -= len(v)
			if depth <= 0 {
				return depth == 0 && val(toks, sig(toks, j, 1)) == "("
			}
		case v == "," || v == "." || v == "?" || v == "::" || v == ":" || v == "*" || v == "&" || isIdent(v):
		default:
			return false
		}
	}
	return false
}

func scopeAt(toks []lexed, i int) bool {
	if i < 0 {
		return false
	}
	return toks[i].val == "::" || toks[i].val == ":" && i+1 < len(toks) && toks[i+1].val == ":"
}

func splitPaths(toks []lexed) []lexed {
	n := 0
	for _, t := range toks {
		if t.typ == chroma.NameNamespace && strings.Contains(t.val, ".") {
			n++
		}
	}
	if n == 0 {
		return toks
	}
	out := make([]lexed, 0, len(toks)+n*4)
	for _, t := range toks {
		if t.typ != chroma.NameNamespace || !strings.Contains(t.val, ".") {
			out = append(out, t)
			continue
		}
		class := false
		for part := range strings.SplitSeq(t.val, ".") {
			if len(out) > 0 && out[len(out)-1].typ == chroma.NameNamespace {
				out = append(out, lexed{typ: chroma.Punctuation, kind: Punctuation, val: "."})
			}
			kind := Namespace
			switch {
			case class || part == "*":
				kind = Name
			case upperInitial(part):

				kind, class = Type, true
			}
			out = append(out, lexed{typ: chroma.NameNamespace, kind: kind, val: part})
		}
	}
	return out
}

func javaRules(toks []lexed) {
	for i := range toks {
		if toks[i].typ == chroma.NameAttribute {
			toks[i].kind = Name
		}
	}
}

func memberWords(toks []lexed) {
	for i := range toks {
		if toks[i].kind != Keyword || !isIdent(toks[i].val) {
			continue
		}
		if pv := val(toks, sig(toks, i, -1)); pv == "." || pv == "?." {
			toks[i].kind = Name
		}
	}
}

func accessorWords(toks []lexed) {
	for i := range toks {
		t := &toks[i]
		if t.kind == Keyword && (t.val == "get" || t.val == "set") && val(toks, sig(toks, i, 1)) == "(" {
			t.kind = Name
		}
	}
}

var tsTypes = map[string]bool{
	"string": true, "number": true, "boolean": true, "any": true, "unknown": true, "never": true,
	"void": true, "object": true, "bigint": true, "symbol": true, "undefined": true, "null": true,
}

func generics(toks []lexed) {
	depth := 0
	for i := range toks {
		t := &toks[i]
		switch v := t.val; {
		case v == "<" && i > 0 && (nameLike(toks[i-1]) || toks[i-1].kind == Type || depth > 0 && toks[i-1].typ == chroma.NameTag):
			depth++
		case depth > 0 && v == ">":
			depth--
		case depth > 0 && (t.typ == chroma.NameTag || t.typ == chroma.NameAttribute):
			if tsTypes[v] {
				t.kind = Type
			} else {
				t.kind = Name
			}
		}
	}
}

func starImports(toks []lexed) map[string]bool {
	var mods map[string]bool
	for i := range toks {
		if toks[i].val != "as" || !nameLike(nameAt(toks, sig(toks, i, 1))) || val(toks, sig(toks, i, -1)) != "*" {
			continue
		}
		n := sig(toks, i, 1)
		toks[n].kind = Namespace
		if mods == nil {
			mods = map[string]bool{}
		}
		mods[toks[n].val] = true
	}
	return mods
}

func nameAt(toks []lexed, i int) lexed {
	if i < 0 {
		return lexed{}
	}
	return toks[i]
}

var pyTypes = map[string]bool{
	"str": true, "int": true, "float": true, "bool": true, "bytes": true, "bytearray": true,
	"dict": true, "list": true, "set": true, "frozenset": true, "tuple": true, "object": true,
	"type": true, "complex": true, "memoryview": true,
}

func pythonRules(toks []lexed) map[string]bool {
	var mods map[string]bool
	add := func(name string) {
		if mods == nil {
			mods = map[string]bool{}
		}
		mods[name] = true
	}
	for i := range toks {
		t := &toks[i]
		switch {
		case t.typ == chroma.NameBuiltin && pyTypes[t.val]:
			t.kind = Type
		case t.typ == chroma.NameBuiltinPseudo && (t.val == "self" || t.val == "cls"):
			t.kind = Name
		case t.typ == chroma.NameNamespace && t.kind == Namespace:
			if val(toks, sig(toks, i, -1)) != "." {
				add(t.val)
			}
		case t.val == "as" && t.kind == Keyword:
			p := sig(toks, i, -1)
			if p < 0 || toks[p].typ != chroma.NameNamespace {
				continue
			}
			if n := sig(toks, i, 1); n >= 0 && isIdent(toks[n].val) {
				toks[n].kind = Namespace
				add(toks[n].val)
			}
		}
	}
	return mods
}

func shellRules(toks []lexed) {
	for i := range toks {
		t := &toks[i]
		if t.kind != Plain || !isIdent(t.val) {
			continue
		}
		n := sig(toks, i, 1)
		if val(toks, n) == "(" && val(toks, sig(toks, n, 1)) == ")" || val(toks, sig(toks, i, -1)) == "function" {
			t.kind = Function
		}
	}
}

var sqlTableWords = map[string]bool{
	"TABLE": true, "REFERENCES": true, "INTO": true, "EXISTS": true, "JOIN": true,
	"FROM": true, "UPDATE": true, "ON": true,
}

func sqlRules(toks []lexed) {
	for i := range toks {
		if toks[i].kind == Function && sqlTableWords[strings.ToUpper(val(toks, sig(toks, i, -1)))] {
			toks[i].kind = Name
		}
	}
}
