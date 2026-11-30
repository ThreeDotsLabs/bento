package appsettings

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type change = func(Row, string, string) Direction

func switchRow(key, page, label, help string, effect Effect, dir change, get func(core.Settings) bool, cmd func(*core.State, bool) core.Command) Row {
	return Row{Key: key, Page: page, Label: label, Help: help, Type: Switch, Effect: effect, change: dir,
		get: func(s *core.State, _ string) string { return strconv.FormatBool(get(s.Settings)) },
		set: func(s *core.State, _, v string) (core.Command, error) {
			b, err := parseBool(v)
			if err != nil {
				return nil, err
			}
			return cmd(s, b), nil
		},
	}
}

func choiceRow(key, page, label, help string, effect Effect, dir change, choices []Choice, get func(*core.State) string, cmd func(*core.State, string) core.Command) Row {
	return pick(false, key, page, label, help, effect, dir, choices, get, cmd)
}

func defaultChoiceRow(key, page, label, help string, effect Effect, dir change, choices []Choice, empty string, get func(*core.State) string, cmd func(*core.State, string) core.Command) Row {
	r := pick(true, key, page, label, help, effect, emptyIsDefault(dir), choices, get, cmd)
	r.words = func(v string) (string, bool) { return empty, strings.TrimSpace(v) == "" }
	return r
}

func emptyIsDefault(dir change) change {
	return func(r Row, old, new string) Direction {
		if old == "" || new == "" {
			r.Choices = append(slices.Clone(r.Choices), Choice{})
		}
		return dir(r, old, new)
	}
}

func pick(emptyOK bool, key, page, label, help string, effect Effect, dir change, choices []Choice, get func(*core.State) string, cmd func(*core.State, string) core.Command) Row {
	r := Row{Key: key, Page: page, Label: label, Help: help, Type: OneOf, Choices: choices, Effect: effect, change: dir,
		get: func(s *core.State, _ string) string { return get(s) },
	}
	values := r.Values()
	r.set = func(s *core.State, _, v string) (core.Command, error) {
		if emptyOK && v == "" {
			return cmd(s, ""), nil
		}
		v, err := oneOf(v, values)
		if err != nil {
			return nil, err
		}
		return cmd(s, v), nil
	}
	return r
}

func grouped(group string, r Row) Row {
	r.Group = group
	return r
}

func movedFrom(page string, r Row) Row {
	r.Was = page
	return r
}

func (r Row) PlaceOf(label string) string {
	for _, p := range []string{r.Page, r.Was} {
		if rest, ok := strings.CutPrefix(label, p+" › "); ok && p != "" {
			return rest
		}
	}
	return label
}

func oneOf(v string, values []string) (string, error) {
	for _, w := range values {
		if strings.EqualFold(v, w) {
			return w, nil
		}
	}
	return "", fmt.Errorf("%q is not one of %s", v, wordList(values))
}

func wordList(values []string) string {
	if len(values) < 2 {
		return strings.Join(values, "")
	}
	return strings.Join(values[:len(values)-1], ", ") + " or " + values[len(values)-1]
}

func number(v, unit string, min, max float64) (n float64, empty bool, err error) {
	v = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(v), unit))
	if v == "" {
		return 0, true, nil
	}
	n, err = strconv.ParseFloat(v, 64)
	if err != nil || n < min || n > max {
		return 0, false, fmt.Errorf("%q is not a size between %g and %g", v, min, max)
	}
	return n, false, nil
}

func whole(n float64) string { return strconv.FormatFloat(n, 'f', -1, 64) }

func sizeText(n float64) string {
	if n == 0 {
		return ""
	}
	return whole(n)
}

func word[T comparable](words map[T]string, v T, fallback string) string {
	if w, ok := words[v]; ok {
		return w
	}
	return fallback
}

func valueOf[T comparable](words map[T]string, w string) T {
	for v, x := range words {
		if x == w {
			return v
		}
	}
	var zero T
	return zero
}

func choices(pairs ...string) []Choice {
	out := make([]Choice, 0, len(pairs)/2)
	for i := 0; i+1 < len(pairs); i += 2 {
		out = append(out, Choice{Value: pairs[i], Label: pairs[i+1]})
	}
	return slices.Clip(out)
}
