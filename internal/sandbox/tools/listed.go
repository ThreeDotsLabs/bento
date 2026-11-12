package tools

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

func ListedVersions(page []byte, pattern, path string) ([]string, error) {
	var found []string
	switch {
	case pattern != "" && path != "":
		return nil, errors.New("a pattern or a JSON path, not both")
	case pattern != "":
		re, err := regexp.Compile(pattern)
		if err != nil {
			return nil, fmt.Errorf("the pattern isn't one: %w", err)
		}
		for _, m := range re.FindAllSubmatch(page, -1) {
			v := m[0]
			if len(m) > 1 {
				v = m[1]
			}
			found = append(found, string(v))
		}
	case path != "":
		var doc any
		if err := json.Unmarshal(page, &doc); err != nil {
			return nil, fmt.Errorf("the address doesn't answer JSON: %w", err)
		}
		vals, err := atPath(doc, path)
		if err != nil {
			return nil, err
		}
		found = vals
	default:
		return nil, errors.New("no pattern and no JSON path")
	}
	var out []string
	for _, v := range found {
		v = strings.TrimPrefix(strings.TrimSpace(v), "v")
		if stableRe.MatchString(v) && !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	slices.SortFunc(out, func(a, b string) int { return Compare(b, a) })
	return out, nil
}

func atPath(doc any, path string) ([]string, error) {
	path = strings.TrimPrefix(strings.TrimSpace(path), ".")
	var steps []string
	for part := range strings.SplitSeq(path, ".") {
		if part == "" {
			continue
		}
		for {
			i := strings.IndexByte(part, '[')
			if i < 0 {
				steps = append(steps, part)
				break
			}
			if i > 0 {
				steps = append(steps, part[:i])
			}
			j := strings.IndexByte(part, ']')
			if j < i {
				return nil, fmt.Errorf("the JSON path %q has a [ without its ]", path)
			}
			steps = append(steps, part[i:j+1])
			part = part[j+1:]
			if part == "" {
				break
			}
		}
	}
	cur := []any{doc}
	for _, s := range steps {
		var next []any
		for _, v := range cur {
			switch {
			case s == "[]" || s == "*":
				switch x := v.(type) {
				case []any:
					next = append(next, x...)
				case map[string]any:
					for _, k := range sortedKeysOf(x) {
						next = append(next, x[k])
					}
				}
			case strings.HasPrefix(s, "["):
				n, err := strconv.Atoi(s[1 : len(s)-1])
				if err != nil {
					return nil, fmt.Errorf("the JSON path %q has %s, not a number", path, s)
				}
				if x, ok := v.([]any); ok && n >= 0 && n < len(x) {
					next = append(next, x[n])
				}
			default:
				if x, ok := v.(map[string]any); ok {
					if y, ok := x[s]; ok {
						next = append(next, y)
					}
				}
			}
		}
		cur = next
	}
	var out []string
	for _, v := range cur {
		switch x := v.(type) {
		case string:
			out = append(out, x)
		case float64:
			out = append(out, strconv.FormatFloat(x, 'f', -1, 64))
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("nothing at %s", path)
	}
	return out, nil
}

func sortedKeysOf(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

func NewerListed(listed []string, version string) string {
	if len(listed) > 0 && Compare(listed[0], version) > 0 {
		return listed[0]
	}
	return ""
}
