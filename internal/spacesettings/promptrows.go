package spacesettings

import (
	"slices"
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
)

type PromptFold int

const (
	FoldNone PromptFold = iota
	FoldVariables
	FoldPlain
	FoldLeftOut
)

type PromptRow struct {
	Group            PromptGroup
	Kind, Value, Sub string
	Caution          bool
	Fold             PromptFold
	Changes          []core.TeamChange
}

const foldShown = 4

func PromptRows(space string, cs []core.TeamChange, sb core.SandboxType, remote string) []PromptRow {
	var out []PromptRow
	for _, g := range PromptGroups {
		var strong, rest []PromptRow
		folds := map[PromptFold][]core.TeamChange{}
		for _, c := range cs {
			if PromptGroupOf(c.Key, c.Now, sb) != g {
				continue
			}
			row := promptRowOf(space, c, sb, remote)
			switch f, s := variableFold(c); {
			case s:
				strong = append(strong, row)
			case f != FoldNone:
				folds[f] = append(folds[f], c)
			default:
				rest = append(rest, row)
			}
		}
		slices.SortStableFunc(strong, func(a, b PromptRow) int { return firstRank(a) - firstRank(b) })
		out = append(append(out, strong...), rest...)
		for _, f := range []PromptFold{FoldVariables, FoldPlain, FoldLeftOut} {
			switch fcs := folds[f]; len(fcs) {
			case 0:
			case 1:
				out = append(out, promptRowOf(space, fcs[0], sb, remote))
			default:
				out = append(out, foldRow(space, g, f, fcs, len(strong) > 0))
			}
		}
	}
	return out
}

func promptRowOf(space string, c core.TeamChange, sb core.SandboxType, remote string) PromptRow {
	kind := c.Label
	if kind == "" {
		kind = Name(c.Key)
	}
	return PromptRow{Group: PromptGroupOf(c.Key, c.Now, sb), Kind: kind, Value: PromptValueOf(c.Key, c.Now),
		Sub: PromptSub(space, c, sb, remote), Caution: PromptCaution(c), Changes: []core.TeamChange{c}}
}

func variableFold(c core.TeamChange) (PromptFold, bool) {
	if r, _ := Find(c.Key); r.Key != "sandbox.env.*" || strings.TrimSpace(c.Now) == "" || len(readsFromMac(c.Key, c.Now)) > 0 {
		return FoldNone, false
	}
	parts := spacefile.SplitPath(c.Key)
	k := core.EnvClassOf(parts[len(parts)-1])
	switch {
	case k == core.EnvBentoSets:
		return FoldLeftOut, false
	case k.Strongest(), core.ValueRunsCommand(scriptText(c.Now)),
		k == core.EnvMoves, k == core.EnvLoadsCode,
		k != core.EnvPlain && core.EnvAgentOwn(parts[len(parts)-1]):
		return FoldNone, true
	case k == core.EnvPlain:
		return FoldPlain, false
	}
	return FoldVariables, false
}

func foldRow(space string, g PromptGroup, f PromptFold, cs []core.TeamChange, more bool) PromptRow {
	var names []string
	for _, c := range cs {
		parts := spacefile.SplitPath(c.Key)
		names = append(names, said.Marked(parts[len(parts)-1]))
	}
	value := strings.Join(names, ", ")
	if len(names) > foldShown {
		value = strings.Join(names[:foldShown], ", ") + " and " + strconv.Itoa(len(names)-foldShown) + " more"
	}
	n := counted(len(cs), "variable", "variables")
	agents := "agents in " + space + " get "
	if more {
		agents = "agents in " + space + " also get "
	}
	row := PromptRow{Group: g, Kind: "Variables", Value: value, Fold: f, Changes: cs}
	switch f {
	case FoldVariables:
		row.Sub, row.Caution = agents+n+", each of which may make a program they start run code", true
	case FoldPlain:
		row.Sub = agents + n + " known to change nothing a program runs"
	case FoldLeftOut:
		row.Sub = "Bento leaves out " + n + " of the file's: it sets " + plural(len(cs), "it", "them") + " for the agent itself"
	}
	return row
}

func FoldNames(r PromptRow) string {
	var names []string
	for _, c := range r.Changes {
		parts := spacefile.SplitPath(c.Key)
		names = append(names, said.Marked(parts[len(parts)-1]))
	}
	return strings.Join(names, ", ")
}

func PromptText(space string, cs []core.TeamChange, sb core.SandboxType, remote string) string {
	var b strings.Builder
	b.WriteString(PromptTitle(space, cs, sb) + "\n")
	last := PromptGroup(-1)
	for _, r := range PromptRows(space, cs, sb, remote) {
		if r.Group != last {
			b.WriteString("\n" + PromptGroupTitle(r.Group, space, sb) + "\n")
			last = r.Group
		}
		mark := "  "
		if r.Caution {
			mark = "! "
		}
		b.WriteString(mark + r.Kind + ": " + r.Value + "\n    " + r.Sub + "\n")
	}
	return b.String()
}

func strongVariables(cs []core.TeamChange) int {
	n := 0
	for _, c := range cs {
		if r, _ := Find(c.Key); r.Key != "sandbox.env.*" || strings.TrimSpace(c.Now) == "" || len(readsFromMac(c.Key, c.Now)) > 0 {
			continue
		}
		parts := spacefile.SplitPath(c.Key)
		if core.EnvClassOf(parts[len(parts)-1]).Strongest() || core.ValueRunsCommand(scriptText(c.Now)) {
			n++
		}
	}
	return n
}

func firstRank(r PromptRow) int {
	c := r.Changes[0]
	parts := spacefile.SplitPath(c.Key)
	switch k := core.EnvClassOf(parts[len(parts)-1]); {
	case k.Strongest(), core.ValueRunsCommand(scriptText(c.Now)):
		return 0
	case k == core.EnvLoadsCode:
		return 1
	case k == core.EnvMoves:
		return 2
	}
	return 3
}
