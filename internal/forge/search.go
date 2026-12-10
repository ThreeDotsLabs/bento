package forge

import (
	"slices"
	"strings"
	"unicode"
)

const maxIssueSearchTerms = 5

var issueSearchStopwords = map[string]struct{}{
	"a": {}, "about": {}, "after": {}, "all": {}, "also": {}, "an": {}, "and": {}, "any": {}, "are": {}, "as": {}, "at": {},
	"be": {}, "been": {}, "before": {}, "but": {}, "by": {},
	"can": {}, "cannot": {}, "cant": {}, "could": {},
	"did": {}, "didnt": {}, "do": {}, "does": {}, "doesnt": {}, "doesn": {}, "don": {}, "dont": {},
	"for": {}, "from": {},
	"get": {},
	"had": {}, "has": {}, "have": {}, "here": {}, "how": {},
	"if": {}, "in": {}, "into": {}, "is": {}, "isn": {}, "isnt": {}, "it": {}, "its": {},
	"just": {},
	"like": {},
	"me":   {}, "more": {}, "my": {},
	"no": {}, "not": {}, "now": {},
	"of": {}, "on": {}, "only": {}, "or": {}, "our": {}, "out": {},
	"should": {}, "so": {}, "some": {}, "still": {},
	"that": {}, "the": {}, "their": {}, "them": {}, "then": {}, "there": {}, "these": {}, "they": {}, "this": {}, "those": {}, "to": {}, "too": {},
	"up":   {},
	"very": {},
	"was":  {}, "we": {}, "were": {}, "what": {}, "when": {}, "where": {}, "which": {}, "while": {}, "who": {}, "why": {}, "will": {}, "with": {}, "won": {}, "wont": {}, "would": {},
	"you": {}, "your": {},
}

func IssueSearchTerms(words string) []string {
	raw := strings.FieldsFunc(strings.ToLower(words), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	var kept, fallback []string
	for _, w := range raw {
		if len(w) <= 1 {
			continue
		}
		if !slices.Contains(fallback, w) {
			fallback = append(fallback, w)
		}
		if _, stop := issueSearchStopwords[w]; stop {
			continue
		}
		if !slices.Contains(kept, w) {
			kept = append(kept, w)
			if len(kept) == maxIssueSearchTerms {
				break
			}
		}
	}
	if len(kept) > 0 {
		return kept
	}
	if len(fallback) > maxIssueSearchTerms {
		return fallback[:maxIssueSearchTerms]
	}
	return fallback
}

func IssueSearchQuery(words string) string {
	terms := IssueSearchTerms(words)
	switch len(terms) {
	case 0:
		return ""
	case 1:
		return terms[0]
	default:
		return "(" + strings.Join(terms, " OR ") + ")"
	}
}
