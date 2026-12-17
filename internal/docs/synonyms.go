package docs

import "strings"

var synonymGroups = [][]string{
	{"remove", "delete"},
	{"credential", "key", "token", "secret"},
	{"container", "docker"},
}

var synonyms = func() map[string][]string {
	m := map[string][]string{}
	for _, g := range synonymGroups {
		var terms []string
		for _, w := range g {
			if t := term(strings.ToLower(w)); t != "" {
				terms = append(terms, t)
			}
		}
		for _, t := range terms {
			for _, o := range terms {
				if o != t {
					m[t] = append(m[t], o)
				}
			}
		}
	}
	return m
}()

func synonymsOf(t string) []string { return synonyms[t] }
