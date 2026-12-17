package lsp

type Token struct {
	Line      int
	StartChar int
	Length    int
	Type      string
	Modifiers []string
}

func DecodeTokens(data []int, legend SemanticTokensLegend) []Token {
	out := make([]Token, 0, len(data)/5)
	line, start := 0, 0
	for i := 0; i+5 <= len(data); i += 5 {
		dLine, dStart := data[i], data[i+1]
		if dLine != 0 {
			line += dLine
			start = dStart
		} else {
			start += dStart
		}
		if start < 0 || data[i+2] < 0 || line < 0 {
			continue
		}
		t := Token{Line: line, StartChar: start, Length: data[i+2]}
		if idx := data[i+3]; idx >= 0 && idx < len(legend.TokenTypes) {
			t.Type = legend.TokenTypes[idx]
		}
		for bits, bit := data[i+4], 0; bits != 0 && bit < len(legend.TokenModifiers); bit++ {
			if bits&(1<<bit) != 0 {
				t.Modifiers = append(t.Modifiers, legend.TokenModifiers[bit])
				bits &^= 1 << bit
			}
		}
		out = append(out, t)
	}
	return out
}
