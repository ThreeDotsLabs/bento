package ui

import (
	"path"
	"sort"
	"strings"
)

func shortDir(dir string) string {
	parts := strings.Split(dir, "/")
	if len(parts) <= 2 {
		return dir
	}
	return "…/" + strings.Join(parts[len(parts)-2:], "/")
}

type dirGroup struct {
	dir   string
	files []int
	best  int
}

func groupByDir(paths []string, points []int, byImportance bool) []dirGroup {
	index := map[string]int{}
	var groups []dirGroup
	for i, p := range paths {
		dir := path.Dir(p)
		if dir == "." {
			dir = ""
		}
		g, ok := index[dir]
		if !ok {
			g = len(groups)
			index[dir] = g
			groups = append(groups, dirGroup{dir: dir, best: points[i]})
		}
		groups[g].files = append(groups[g].files, i)
		groups[g].best = max(groups[g].best, points[i])
	}
	sort.SliceStable(groups, func(i, j int) bool {
		a, b := groups[i], groups[j]
		if byImportance && a.best != b.best {
			return a.best > b.best
		}
		if (a.dir == "") != (b.dir == "") {
			return b.dir == ""
		}
		return a.dir < b.dir
	})
	return groups
}
