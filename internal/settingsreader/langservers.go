package settingsreader

import (
	"sort"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/lang"
)

func init() {
	taken := singleWords()
	for _, l := range lang.ServerGroups() {
		server := l.Server.Name()
		if _, ok := lexicon[server]; !ok {
			lexicon[server] = strings.Join(serverWords(l), "|")
		}
		if _, ok := weights[server]; !ok {
			weights[server] = 3
		}
		var own []string
		for _, w := range languageWords(l) {
			if len(taken[w]) == 0 {
				own = append(own, w)
			}
		}
		if len(own) > 0 {
			lexicon[langConcept(l)] = strings.Join(own, "|")
		}
	}
}

func langConcept(l lang.Language) string { return "lang " + l.ID }

func languageTargets() []target {
	taken := singleWords()
	var out []target
	for _, l := range lang.ServerGroups() {
		server := l.Server.Name()
		need := [][]string{{server}}
		also := []string{"editor", "server"}
		for _, c := range languageConcepts(l, taken) {
			need = append(need, []string{"server", c})
			also = append(also, c)
		}
		out = append(out, target{key: "editor.language_servers." + l.ID, kind: vSwitch, need: need, also: also, bare: true})
	}
	return out
}

func languageConcepts(l lang.Language, taken map[string][]string) []string {
	seen := map[string]bool{}
	var out []string
	add := func(c string) {
		if !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	for _, w := range languageWords(l) {
		if cs := taken[w]; len(cs) > 0 {
			for _, c := range cs {
				add(c)
			}
			continue
		}
		add(langConcept(l))
	}
	return out
}

func serverWords(l lang.Language) []string {
	var words []string
	for _, w := range []string{l.Server.Name(), strings.ToLower(lang.TitleOf(l.Server))} {
		if len(w) > 2 || strings.Contains(w, " ") {
			words = append(words, w)
		} else {
			words = append(words, w+" lsp", w+" server", w+" language server")
		}
	}
	for _, name := range groupNames(l) {
		for _, form := range []string{"%s lsp", "%s language server", "%s navigation", "%s server"} {
			words = append(words, strings.Replace(form, "%s", name, 1))
		}
	}
	return unique(words)
}

func languageWords(l lang.Language) []string {
	var words []string
	for _, x := range lang.All() {
		if x.Server == nil || lang.ServerGroup(x) != lang.ServerGroup(l) {
			continue
		}
		words = append(words, strings.ToLower(x.Name), x.ID)
		for _, e := range x.Extensions {
			words = append(words, strings.TrimPrefix(e, "."))
		}
	}
	var out []string
	for _, w := range unique(words) {
		if len(w) >= 2 {
			out = append(out, fold(w))
		}
	}
	return out
}

func groupNames(l lang.Language) []string {
	names := []string{strings.ToLower(lang.GroupName(l))}
	for _, x := range lang.All() {
		if x.Server != nil && lang.ServerGroup(x) == lang.ServerGroup(l) {
			names = append(names, strings.ToLower(x.Name))
		}
	}
	return unique(names)
}

func singleWords() map[string][]string {
	out := map[string][]string{}
	names := make([]string, 0, len(lexicon))
	for c := range lexicon {
		if !strings.HasPrefix(c, "lang ") {
			names = append(names, c)
		}
	}
	sort.Strings(names)
	for _, c := range names {
		for _, form := range strings.Split(lexicon[c], "|") {
			form = strings.TrimSpace(fold(form))
			if form != "" && !strings.Contains(form, " ") && !strings.HasSuffix(form, "*") {
				out[wordForm(form)] = append(out[wordForm(form)], c)
			}
		}
	}
	return out
}

func unique(words []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, w := range words {
		if w != "" && !seen[w] {
			seen[w] = true
			out = append(out, w)
		}
	}
	return out
}
