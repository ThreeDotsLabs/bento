package term

import (
	"sort"
	"strings"
)

func ElidedSuffix(text string) (string, bool) {
	for _, lead := range []string{"…/", ".../"} {
		if rest, ok := strings.CutPrefix(text, lead); ok && rest != "" {
			return rest, true
		}
	}
	return "", false
}

func elisionBefore(runes []rune, start int, text string) bool {
	switch {
	case start == 0:
		return false
	case strings.HasPrefix(text, "/") && runes[start-1] == '…':
	case strings.HasPrefix(text, "../") && runes[start-1] == '.':
	default:
		return false
	}
	return start < 2 || !wordRune(runes[start-2])
}

func Unrooted(text string) bool {
	if _, elided := ElidedSuffix(text); elided {
		return true
	}
	if text == "" || text[0] == '/' || text[0] == '.' || strings.ContainsAny(text, "~$") {
		return false
	}
	if strings.Contains(text, "/") {
		return true
	}
	dot := strings.LastIndex(text, ".")
	return dot > 0 && dot < len(text)-1
}

func Completions(snap Snapshot, l Link) []string {
	if len(l.Spans) == 0 || !Unrooted(l.Text) {
		return nil
	}
	at := l.Spans[0].Row
	away := func(row int) int { return max(row-at, at-row) }
	paths := rootedPaths(snap)
	sort.SliceStable(paths, func(i, j int) bool { return away(paths[i].row) < away(paths[j].row) })
	var out []string
	seen := map[string]bool{}
	add := func(p string) {
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	under := func(rest string, levels int) {
		for _, p := range paths {
			dir := strings.TrimRight(p.text, "/")
			for n := 0; dir != "" && n != levels; n++ {
				add(dir + "/" + rest)
				i := strings.LastIndex(dir, "/")
				if i < 0 {
					break
				}
				dir = dir[:i]
			}
		}
	}
	rest, elided := ElidedSuffix(l.Text)
	switch {
	case elided:
		under(rest, -1)
		add(rest)
	case strings.Contains(l.Text, "/"):
		under(l.Text, -1)
	default:
		if beside, ok := besidePathBefore(snap, l); ok {
			add(beside)
			if Unrooted(beside) {
				under(beside, -1)
			}
		}
		under(l.Text, 2)
	}
	return out
}

func besidePathBefore(snap Snapshot, name Link) (string, bool) {
	first := name.Spans[0]
	line, _, _, at, ok := lineAt(snap, first.StartCol, first.Row, -1)
	if !ok {
		return "", false
	}
	dir := ""
	for _, m := range MatchLinks(line) {
		if m.End > at {
			break
		}
		if m.Kind != LinkPath {
			continue
		}
		dir = ""
		if _, elided := ElidedSuffix(m.Text); elided {
			continue
		}
		if i := strings.LastIndex(m.Text, "/"); i > 0 {
			dir = m.Text[:i]
		}
	}
	if dir == "" {
		return "", false
	}
	return dir + "/" + name.Text, true
}

type rowPath struct {
	row  int
	text string
}

func rootedPaths(snap Snapshot) []rowPath {
	var out []rowPath
	for _, cutCol := range []int{snap.Cols - 1, snap.Cols - 1 - hardWrapMargin, -1} {
		for row := 0; row < snap.Rows; row++ {
			start, end := snap.textBounds(row)
			if end < 0 {
				continue
			}
			line, owners, cuts, _, ok := lineAt(snap, start, row, cutCol)
			if !ok || owners[0]/snap.Cols != row || (cutCol >= 0 && len(cuts) == 0) {
				continue
			}
			for _, m := range MatchLinks(line) {
				if m.Kind == LinkPath && (strings.HasPrefix(m.Text, "/") || strings.HasPrefix(m.Text, "~/")) {
					out = append(out, rowPath{row: owners[m.Start] / snap.Cols, text: m.Text})
				}
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].row < out[j].row })
	return out
}
