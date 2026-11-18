package uiview

import (
	"path"
	"sort"
	"strings"
)

func ShortDir(dir string) string {
	parts := strings.Split(dir, "/")
	if len(parts) <= 2 {
		return dir
	}
	return "…/" + strings.Join(parts[len(parts)-2:], "/")
}

type DirGroup struct {
	Dir   string
	Files []int
	Best  int
}

func GroupByDir(paths []string, points []int, byImportance bool) []DirGroup {
	index := map[string]int{}
	var groups []DirGroup
	for i, p := range paths {
		dir := path.Dir(p)
		if dir == "." {
			dir = ""
		}
		g, ok := index[dir]
		if !ok {
			g = len(groups)
			index[dir] = g
			groups = append(groups, DirGroup{Dir: dir, Best: points[i]})
		}
		groups[g].Files = append(groups[g].Files, i)
		groups[g].Best = max(groups[g].Best, points[i])
	}
	sort.SliceStable(groups, func(i, j int) bool {
		a, b := groups[i], groups[j]
		if byImportance && a.Best != b.Best {
			return a.Best > b.Best
		}
		if (a.Dir == "") != (b.Dir == "") {
			return b.Dir == ""
		}
		return a.Dir < b.Dir
	})
	return groups
}
