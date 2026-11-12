package secrets

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"strings"
	"sync"
	"unicode"
)

type Line struct {
	N    int
	Text string
}

type Finding struct {
	RuleID      string
	Name        string
	Path        string
	Line        int
	Fingerprint string
}

type Scanner interface {
	Scan(path string, lines []Line) []Finding
}

//go:embed gitleaks/gitleaks.toml
var gitleaksTOML []byte

var (
	defaultOnce  sync.Once
	defaultRules *ruleset
)

func Default() Scanner {
	defaultOnce.Do(func() {
		rs, err := parse(gitleaksTOML)
		if err != nil {
			panic("secrets: the embedded gitleaks.toml does not load: " + err.Error())
		}
		defaultRules = rs
	})
	return defaultRules
}

func Words(f Finding) string {
	return "Looks like " + withArticle(f.Name)
}

func withArticle(name string) string {
	if name == "" {
		return "a secret"
	}
	if strings.HasSuffix(name, "s") && !strings.HasSuffix(name, "ss") {
		return name
	}
	first, _, _ := strings.Cut(name, " ")
	vowel := strings.ContainsRune("aeiou", unicode.ToLower(rune(first[0])))
	if initialism(first) {
		vowel = strings.ContainsRune("aefhilmnorsx", unicode.ToLower(rune(first[0])))
	}
	if vowel {
		return "an " + name
	}
	return "a " + name
}

func initialism(w string) bool {
	if len(w) < 2 {
		return false
	}
	return w == strings.ToUpper(w) && w != strings.ToLower(w) || !strings.ContainsAny(strings.ToLower(w), "aeiouy")
}

func fingerprint(ruleID, secret string) string {
	sum := sha256.Sum256([]byte(ruleID + "\x00" + secret))
	return hex.EncodeToString(sum[:])[:16]
}
