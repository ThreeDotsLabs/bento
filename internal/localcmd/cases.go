package localcmd

import "strings"

var (
	caseEndings      = set("a u owi em")
	spelled          = strings.NewReplacer("'", "", "\u2019", "", "ks", "x")
	softEndings      = map[byte]string{'t': "cie", 'd': "dzie", 'r': "rze"}
	adjectiveEndings = set("i y ego iego emu iemu im ym a ą ej iej ie e")
)

func declined(typed, word string) bool {
	if typed == word {
		return true
	}
	if word == "" || typed == "" {
		return false
	}
	if first := typed[0]; first != word[0] && (first != 'k' || word[0] != 'c') {
		return false
	}
	typed = spelled.Replace(typed)
	if word[0] == 'c' && typed[0] == 'k' {
		typed = "c" + typed[1:]
	}
	if typed == word {
		return true
	}
	if rest, ok := strings.CutPrefix(typed, word); ok && caseEndings[rest] {
		return true
	}
	stem := strings.TrimSuffix(word, "e")
	rest, ok := strings.CutPrefix(typed, stem)
	if stem == "" {
		return false
	}
	last := stem[len(stem)-1]
	if soft := softEndings[last]; soft != "" {
		return ok && caseEndings[rest] || typed == stem[:len(stem)-1]+soft
	}
	switch last {
	case 'k', 'g':
		return ok && (caseEndings[rest] && rest != "em" || rest == "iem")
	case 'c', 'l':
		return ok && caseEndings[rest]
	}
	return ok && (caseEndings[rest] || rest == "ie")
}

var (
	termNouns = [][2]string{{"docker", "docker"}, {"sandbox", "sandbox"}, {"effort", "effort"}, {"model", "model"},
		{"mac", "mac"}, {"macbook", "macbook"}, {"laptop", "laptop"}, {"komputer", "computer"}, {"kontener", "container"}}
	termAdjectives = [][2]string{{"wysok", "high"}, {"nisk", "low"}, {"średn", "medium"}, {"sredn", "medium"},
		{"maksymaln", "max"}, {"najwyższ", "max"}, {"najwyzsz", "max"}, {"wirtualn", "virtual"}, {"prywatn", "private"},
		{"dockerow", "docker"}, {"żadn", "any"}, {"zadn", "any"}}
	termWords = words2(`bardzo very; tym this; tej this; moim my; mojej my;
		maszyna machine; maszynie machine; maszyny machine; maszynę machine; maszyne machine;
		vmka vm; vmki vm; vmce vm; vmkę vm; vm-ka vm; vm-ce vm; vm-ki vm; vmie vm; wirtualce vm; wirtualka vm;
		wysiłek effort; wysiłku effort; wysiłkiem effort; wysilek effort; wysilku effort; wysilkiem effort;
		używając using; uzywajac using; z with; ze with; przy with; we w; bez without; w/ with; w/o without; w/out without`)
)

func words2(list string) map[string]string {
	out := map[string]string{}
	for _, pair := range strings.Split(list, ";") {
		f := strings.Fields(pair)
		out[f[0]] = f[1]
	}
	return out
}

func term(word string) string {
	if t := termWords[word]; t != "" {
		return t
	}
	for _, n := range termNouns {
		if declined(word, n[0]) {
			return n[1]
		}
	}
	for _, a := range termAdjectives {
		if rest, ok := strings.CutPrefix(word, a[0]); ok && adjectiveEndings[rest] {
			return a[1]
		}
	}
	return word
}
