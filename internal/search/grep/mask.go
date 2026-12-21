package grep

import (
	"cmp"
	"path"
	"slices"
	"strings"
)

type mask struct {
	include, exclude []string
}

func parseMask(s string) (mask, error) {
	var m mask
	for g := range strings.SplitSeq(s, ",") {
		g = strings.TrimSpace(g)
		neg := strings.HasPrefix(g, "!")
		g = strings.TrimSpace(strings.TrimPrefix(g, "!"))
		if g == "" {
			continue
		}
		if _, err := path.Match(g, ""); err != nil {
			return mask{}, err
		}
		if neg {
			m.exclude = append(m.exclude, g)
		} else {
			m.include = append(m.include, g)
		}
	}
	return m, nil
}

func MaskAllows(s string) (func(path string) bool, error) {
	m, err := parseMask(s)
	if err != nil {
		return nil, err
	}
	return m.allows, nil
}

func (m mask) allows(p string) bool {
	for _, g := range m.exclude {
		if globMatch(g, p) {
			return false
		}
	}
	if len(m.include) == 0 {
		return true
	}
	for _, g := range m.include {
		if globMatch(g, p) {
			return true
		}
	}
	return false
}

func globMatch(g, p string) bool {
	if !strings.Contains(g, "/") {
		p = path.Base(p)
	}
	ok, _ := path.Match(g, p)
	return ok
}

func SuggestMasks(paths []string, limit int) []string {
	count := map[string]int{}
	for _, p := range paths {
		base := path.Base(p)
		ext := path.Ext(base)
		if ext == "" || ext == "." || ext == base {
			continue
		}
		count["*"+ext]++
	}
	masks := make([]string, 0, len(count))
	for m := range count {
		masks = append(masks, m)
	}
	slices.SortFunc(masks, func(a, b string) int {
		return cmp.Or(cmp.Compare(count[b], count[a]), cmp.Compare(a, b))
	})
	return masks[:min(limit, len(masks))]
}
