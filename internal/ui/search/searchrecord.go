package search

import (
	"slices"
	"strings"
)

func Set(verb string) string { return "set:" + verb }

func ReadAs(it SearchItem) string {
	var lines []string
	switch {
	case it.Setting != nil:
		lines = []string{it.Title + ": " + it.Setting.OldLabel + " → " + it.Setting.ValueLabel}
	case len(it.Steps) > 0:
		for _, st := range it.Steps {
			lines = append(lines, st.Line())
		}
	case len(it.Lines) > 0:
		for _, l := range it.Lines {
			lines = append(lines, readLine(l.Text, l.Names, l.Why))
		}
	default:
		why := ""
		if !Runs(it) {
			why = it.Detail
		}
		lines = []string{readLine(it.Title, it.Names, why)}
	}
	return strings.Join(lines, "\n")
}

func readLine(what string, names []CommandName, why string) string {
	for _, n := range names {
		what += " " + strings.TrimSpace(n.Before+" "+n.Text)
	}
	if why != "" {
		what += ": " + why
	}
	return what
}

func HasRow(items []SearchItem, query string) bool {
	return slices.ContainsFunc(items, func(it SearchItem) bool {
		if it.Kind == SearchFile {
			return len(titleWords(query)) > 0 && HasWords(query, it)
		}
		return it.Whole
	})
}
