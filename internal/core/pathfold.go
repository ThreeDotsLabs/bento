package core

import (
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

func FoldPath(p string) string {
	return norm.NFC.String(cases.Fold().String(norm.NFC.String(filepath.Clean(p))))
}

func PathWithin(dir, p string) bool { return PathWithinOn(dir, p, true) }

func PathWithinOn(dir, p string, folds bool) bool {
	dir, p = filepath.Clean(dir), filepath.Clean(p)
	if folds {
		dir, p = FoldPath(dir), FoldPath(p)
	}
	rel, err := filepath.Rel(dir, p)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, "../")
}

func SameName(a, b string) bool { return FoldPath(a) == FoldPath(b) }

var loadedFolders = []string{".agents", ".bento", ".claude", ".codex", ".config", ".cursor", ".devcontainer", ".gemini", ".git", ".github", ".husky", ".idea", ".opencode", ".vscode", ".windsurf", ".zed"}

func LoadedFolder(name string) bool {
	return slices.ContainsFunc(loadedFolders, func(f string) bool { return SameName(f, name) })
}

func HiddenStep(name string) bool { return strings.HasPrefix(name, ".") && name != "." && name != ".." }
