package appsettings

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
)

const (
	neutralDir = spacesettings.Neutral
	tighter    = spacesettings.Tighter
	looser     = spacesettings.Looser
)

func neutral(Row, string, string) Direction { return neutralDir }

func onLooser(_ Row, old, new string) Direction {
	a, errA := parseBool(old)
	b, errB := parseBool(new)
	switch {
	case errA != nil || errB != nil:
		return looser
	case b && !a:
		return looser
	case a && !b:
		return tighter
	}
	return neutralDir
}

func onTighter(_ Row, old, new string) Direction {
	a, errA := parseBool(old)
	b, errB := parseBool(new)
	switch {
	case errA != nil || errB != nil:
		return looser
	case a && !b:
		return looser
	case b && !a:
		return tighter
	}
	return neutralDir
}

func switchNeutral(_ Row, old, new string) Direction {
	if _, err := parseBool(old); err != nil {
		return looser
	}
	if _, err := parseBool(new); err != nil {
		return looser
	}
	return neutralDir
}

func choiceNeutral(r Row, old, new string) Direction {
	vals := r.Values()
	if !slices.Contains(vals, old) || !slices.Contains(vals, new) {
		return looser
	}
	return neutralDir
}

func ranked(words ...string) func(Row, string, string) Direction {
	return func(_ Row, old, new string) Direction {
		a, b := slices.Index(words, old), slices.Index(words, new)
		switch {
		case a < 0 || b < 0 || b > a:
			return looser
		case b < a:
			return tighter
		}
		return neutralDir
	}
}

func towards(loose string) func(Row, string, string) Direction {
	return func(r Row, old, new string) Direction {
		vals := r.Values()
		switch {
		case !slices.Contains(vals, old) || !slices.Contains(vals, new):
			return looser
		case new == loose:
			return looser
		case old == loose:
			return tighter
		}
		return neutralDir
	}
}

func file(_ Row, _, new string) Direction {
	if new == "" {
		return tighter
	}
	return looser
}

func rebinds(_ Row, _, new string) Direction {
	if new == "" || strings.EqualFold(new, "default") {
		return neutralDir
	}
	return looser
}

func typed(Row, string, string) Direction { return looser }

func numberNeutral(_ Row, old, new string) Direction {
	for _, v := range []string{old, new} {
		if _, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err != nil && strings.TrimSpace(v) != "" {
			return looser
		}
	}
	return neutralDir
}

func parseBool(v string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "true", "on", "yes", "1":
		return true, nil
	case "false", "off", "no", "0":
		return false, nil
	}
	return false, fmt.Errorf("%q is not true or false", v)
}
