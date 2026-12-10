package core

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

const BranchMax = 40

const BranchWords = 5

func BranchFromTask(task string, taken func(string) bool) string {
	var words []string
	length := 0
clauses:
	for _, clause := range taskClauses(DropPromptImages(task)) {
		if len(words) >= 2 {
			break
		}
		for _, w := range strings.FieldsFunc(plainLetters(strings.ToLower(clause)), func(r rune) bool { return !isBranchRune(r) }) {
			if len(words) == BranchWords || (w == "and" && len(words) >= 3) {
				break clauses
			}
			if taskFiller[w] {
				continue
			}
			next := length + len(w)
			if len(words) > 0 {
				next++
			}
			if next > BranchMax {
				if len(words) == 0 {
					words = append(words, w[:BranchMax])
				}
				break clauses
			}
			words, length = append(words, w), next
		}
	}
	return branchOf(words, taken)
}

func BranchFromWords(picked []string, taken func(string) bool) string {
	var words []string
	length := 0
	for _, p := range picked {
		for _, w := range strings.FieldsFunc(plainLetters(strings.ToLower(p)), func(r rune) bool { return !isBranchRune(r) }) {
			next := length + len(w)
			if len(words) > 0 {
				next++
			}
			if next > BranchMax {
				if len(words) == 0 {
					words = append(words, w[:BranchMax])
				}
				return branchOf(words, taken)
			}
			words, length = append(words, w), next
		}
	}
	return branchOf(words, taken)
}

func branchOf(words []string, taken func(string) bool) string {
	if len(words) == 0 {
		for n := 1; ; n++ {
			if b := "new-" + strconv.Itoa(n); taken == nil || !taken(b) {
				return b
			}
		}
	}
	branch := strings.Join(words, "-")
	if taken == nil || !taken(branch) {
		return branch
	}
	for n := 2; ; n++ {
		if b := branch + "-" + strconv.Itoa(n); !taken(b) {
			return b
		}
	}
}

var promptImages = regexp.MustCompile(`(?i)\[image #?\d+\]|/\S+\.(?:png|jpg|jpeg)|\[image(?: #?\d*)?$`)

func DropPromptImages(task string) string {
	return promptImages.ReplaceAllString(task, " ")
}

func taskClauses(task string) []string {
	var out []string
	runes := []rune(task)
	start := 0
	for i, r := range runes {
		end := r == '\n'
		if strings.ContainsRune(";,.:?!", r) {
			end = i+1 == len(runes) || unicode.IsSpace(runes[i+1])
		}
		if end {
			out = append(out, string(runes[start:i]))
			start = i + 1
		}
	}
	return append(out, string(runes[start:]))
}

var taskFiller = func() map[string]bool {
	m := map[string]bool{}
	for w := range branchStopWords {
		m[w] = true
	}
	for _, w := range strings.Fields(`please can you could would lets we i need want to the a an for of in on with it this that
		w z na do i oraz sie ze`) {
		m[w] = true
	}
	return m
}()

func isBranchRune(r rune) bool {
	return r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r))
}

func plainLetters(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r == '\'' || r == '’' {
			continue
		}
		if p, ok := plainLetter[r]; ok {
			b.WriteString(p)
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

var plainLetter = map[rune]string{
	'ą': "a", 'ć': "c", 'ę': "e", 'ł': "l", 'ń': "n", 'ó': "o", 'ś': "s", 'ź': "z", 'ż': "z",
	'à': "a", 'á': "a", 'â': "a", 'ã': "a", 'ä': "a", 'å': "a", 'æ': "ae",
	'ç': "c", 'č': "c", 'ď': "d", 'è': "e", 'é': "e", 'ê': "e", 'ë': "e", 'ě': "e",
	'ì': "i", 'í': "i", 'î': "i", 'ï': "i", 'ñ': "n", 'ň': "n",
	'ò': "o", 'ô': "o", 'õ': "o", 'ö': "o", 'ø': "o", 'ő': "o", 'œ': "oe",
	'ř': "r", 'š': "s", 'ß': "ss", 'ť': "t", 'ù': "u", 'ú': "u", 'û': "u", 'ü': "u", 'ů': "u", 'ű': "u",
	'ý': "y", 'ÿ': "y", 'ž': "z",
}
