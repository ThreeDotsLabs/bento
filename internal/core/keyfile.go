package core

import (
	"path/filepath"
	"slices"
	"strings"
	"unicode"
)

var keyFileEndings = []string{".pem", ".key", ".keys", ".p8", ".p12", ".pfx", ".ppk", ".jks", ".keystore", ".kdbx", ".enc"}

var keyFileNames = []string{"id_rsa", "id_dsa", "id_ecdsa", "id_ed25519"}

var signInFiles = []string{".netrc", "_netrc", ".pgpass", ".pypirc"}

var signInWords = []string{"token", "tokens", "credential", "credentials", "cookie", "cookies", "secret", "secrets"}

func LooksLikeKey(path string) bool {
	name := filepath.Base(filepath.Clean(path))
	low := strings.ToLower(name)
	hasEnding := func(end string) bool { return strings.HasSuffix(low, end) }
	hasStart := func(start string) bool { return strings.HasPrefix(low, start) }
	switch {
	case slices.ContainsFunc(keyFileEndings, hasEnding):
		return true
	case low == ".env" || strings.HasPrefix(low, ".env."):
		return false
	case slices.ContainsFunc(keyFileNames, hasStart), slices.Contains(signInFiles, low):
		return true
	}
	return slices.ContainsFunc(fileNameWords(name), func(word string) bool {
		return slices.ContainsFunc(signInWords, func(w string) bool { return strings.HasSuffix(word, w) })
	})
}

func fileNameWords(name string) []string {
	var words []string
	var word []rune
	end := func() {
		if len(word) > 0 {
			words = append(words, strings.ToLower(string(word)))
			word = nil
		}
	}
	for _, r := range name {
		switch {
		case !unicode.IsLetter(r):
			end()
			continue
		case unicode.IsUpper(r) && len(word) > 0 && unicode.IsLower(word[len(word)-1]):
			end()
		}
		word = append(word, r)
	}
	end()
	return words
}
