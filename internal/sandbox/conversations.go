package sandbox

import (
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

type ConversationFolder struct {
	Name, Path string
	Of         ConversationsOf
}

type ConversationsOf uint8

const (
	OfThisWorktree ConversationsOf = iota
	OfTheFork
	OfAWorktree
	OfARemovedWorktree
)

type SpaceFolders struct {
	Mains, Worktrees, Removed []string
}

type Cwd struct {
	Path   string
	Exists bool
}

func FolderOwner(spaces []SpaceFolders, folder string, cwds func() []Cwd) int {
	all := func(s SpaceFolders) []string {
		return slices.Concat(s.Mains, s.Worktrees, s.Removed)
	}
	for i, s := range spaces {
		for _, p := range all(s) {
			if ProjectDirName(p) == folder {
				return i
			}
		}
	}
	for i, s := range spaces {
		for _, p := range all(s) {
			if d := dashed(p); len(d) > maxProjectDirName && strings.HasPrefix(folder, d[:maxProjectDirName]+"-") {
				return i
			}
		}
	}
	type byName struct {
		space int
		main  string
		n     int
	}
	var named []byName
	for i, s := range spaces {
		for _, m := range s.Mains {
			p := dashed(m)
			if len(p) > maxProjectDirName {
				p = p[:maxProjectDirName]
			}
			p += "-"
			if strings.HasPrefix(folder, p) {
				named = append(named, byName{i, m, len(p)})
			}
		}
	}
	if len(named) == 0 {
		return -1
	}
	began := cwds()
	if len(began) == 0 {
		return -1
	}
	sort.SliceStable(named, func(a, b int) bool { return named[a].n > named[b].n })
	for _, c := range named {
		if !slices.ContainsFunc(began, func(cwd Cwd) bool { return !mainHolds(c.main, cwd) }) {
			return c.space
		}
	}
	return -1
}

func mainHolds(main string, cwd Cwd) bool {
	main, p := filepath.Clean(main), filepath.Clean(cwd.Path)
	if p == main || strings.HasPrefix(p, strings.TrimSuffix(main, "/")+"/") {
		return true
	}
	if cwd.Exists || filepath.Dir(p) != filepath.Dir(main) {
		return false
	}
	base, name := filepath.Base(main), filepath.Base(p)
	return len(name) > len(base)+1 && strings.HasPrefix(name, base) && strings.ContainsRune("._-", rune(name[len(base)]))
}

var conversationsWhy = map[ConversationsOf]string{
	OfThisWorktree:     "conversations of this worktree, shared with your Mac",
	OfTheFork:          "conversations of the worktree its conversation comes from, shared with your Mac",
	OfAWorktree:        "conversations of every worktree in %s, shared with your Mac",
	OfARemovedWorktree: "conversations of removed worktrees in %s, shared with your Mac",
}

func ConversationsWhy(of ConversationsOf, space string) string {
	why := conversationsWhy[of]
	if strings.Contains(why, "%s") {
		return fmt.Sprintf(why, space)
	}
	return why
}
