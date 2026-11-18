package kit

import (
	"sort"
	"strings"
)

func FilterOptions(options []string, query string) []string {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return options
	}
	type scored struct {
		option string
		score  int
	}
	var hits []scored
	for _, o := range options {
		text := strings.ToLower(o)
		s, ok := MatchScore(text, q)
		if !ok {
			s, ok = SubsequenceScore(text, q)
		}
		if ok {
			hits = append(hits, scored{o, s})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].score > hits[j].score })
	out := make([]string, len(hits))
	for i, h := range hits {
		out[i] = h.option
	}
	return out
}

func MatchScore(text, q string) (int, bool) {
	switch {
	case text == q:
		return 100, true
	case strings.HasPrefix(text, q):
		return 80, true
	}
	if idx := strings.Index(text, q); idx >= 0 {
		return max(60-idx, 41), true
	}
	words := strings.Fields(q)
	if len(words) > 1 {
		for _, w := range words {
			if !strings.Contains(text, w) {
				return 0, false
			}
		}
		return 40, true
	}
	return 0, false
}

func SubsequenceScore(text, q string) (int, bool) {
	score, j := 20, 0
	for i := 0; i < len(text) && j < len(q); i++ {
		if text[i] != q[j] {
			continue
		}
		if i == 0 || strings.IndexByte("/-_.", text[i-1]) >= 0 {
			score++
		}
		j++
	}
	if j < len(q) {
		return 0, false
	}
	return min(score, 40), true
}
