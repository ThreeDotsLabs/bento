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

type FolderOwners struct {
	byName     map[string]int
	cut, mains []ownedPrefix
}

type ownedPrefix struct {
	prefix, path string
	space        int
}

func NewFolderOwners(spaces []SpaceFolders) FolderOwners {
	o := FolderOwners{byName: map[string]int{}}
	for i, s := range spaces {
		for _, p := range slices.Concat(s.Mains, s.Worktrees, s.Removed) {
			name := ProjectDirName(p)
			if _, ok := o.byName[name]; !ok {
				o.byName[name] = i
			}
			if len(name) > maxProjectDirName {
				o.cut = append(o.cut, ownedPrefix{name[:maxProjectDirName] + "-", p, i})
			}
		}
		for _, m := range s.Mains {
			name := dashed(m)
			o.mains = append(o.mains, ownedPrefix{name[:min(len(name), maxProjectDirName)] + "-", m, i})
		}
	}
	return o
}

func (o FolderOwners) Of(folder string, cwds func() []Cwd) int {
	if i, ok := o.byName[folder]; ok {
		return i
	}
	for _, c := range o.cut {
		if strings.HasPrefix(folder, c.prefix) {
			return c.space
		}
	}
	var named []ownedPrefix
	for _, m := range o.mains {
		if strings.HasPrefix(folder, m.prefix) {
			named = append(named, m)
		}
	}
	if len(named) == 0 {
		return -1
	}
	began := cwds()
	if len(began) == 0 {
		return -1
	}
	sort.SliceStable(named, func(a, b int) bool { return len(named[a].prefix) > len(named[b].prefix) })
	for _, m := range named {
		if !slices.ContainsFunc(began, func(cwd Cwd) bool { return !mainHolds(m.path, cwd) }) {
			return m.space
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
