package settingsreader

import (
	"slices"
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/appsettings"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
)

func Quick(space, key string) bool {
	if space != "" {
		return false
	}
	r, ok := appsettings.Find(key)
	return ok && quickRow(r)
}

var quickPagesOut = []string{"Sandboxing", "Permissions", "GitHub", "Accounts", "Concierge", "Beta"}

func quickRow(r appsettings.Row) bool {
	if strings.Contains(r.Key, "*") || slices.Contains(quickPagesOut, r.Page) {
		return false
	}
	values := quickValues(r)
	if len(values) == 0 {
		return false
	}
	for _, old := range values {
		for _, new := range values {
			if r.Direction(old, new) != spacesettings.Neutral {
				return false
			}
		}
	}
	return true
}

func quickValues(r appsettings.Row) []string {
	switch r.Type {
	case appsettings.Switch, appsettings.OneOf:
		return r.Values()
	case appsettings.Number:
		num := func(n float64) string { return strconv.FormatFloat(n, 'f', -1, 64) }
		return []string{num(r.Min), num((r.Min + r.Max) / 2), num(r.Max)}
	}
	return nil
}
