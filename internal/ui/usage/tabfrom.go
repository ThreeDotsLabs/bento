package usage

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type fromKind int

const (
	fromItself fromKind = iota
	fromOutside
	fromSource
	fromLegacy
)

type fromRow struct {
	Kind    fromKind
	Key     string
	Label   string
	Sub     string
	Tip     string
	Part    float64
	Group   bool
	Source  core.UsageSource
	Program core.AgentKind
}

const fromSeen = 0.05

type fromWords struct {
	agent      core.AgentKind
	now        time.Time
	trouble    core.OutsideReader
	hasTrouble bool
}

func fromWordsOf(s *core.State, acc core.Account, now time.Time) fromWords {
	w := fromWords{agent: acc.Agent, now: now}
	if acc.ID == core.TerminalAccountID(acc.Agent) {
		w.trouble, w.hasTrouble = s.OutsideReaderTrouble(acc.Agent)
	}
	return w
}

func fromRows(f core.UsageFrom, w fromWords) []fromRow {
	var out []fromRow
	if f.Itself >= fromSeen {
		out = append(out, fromRow{Kind: fromItself, Key: "itself", Label: core.UsageItselfWords, Sub: core.UsageItselfAbout, Part: f.Itself, Source: core.UsageSourceBento})
	}
	var parts []core.UsageSourcePart
	untold := true
	for _, p := range f.Parts {
		if p.Percent < fromSeen {
			continue
		}
		parts = append(parts, p)
		untold = untold && (p.Source == core.UsageSourceElsewhere || p.Source == core.UsageSourceUntold)
	}
	slices.SortStableFunc(parts, func(a, b core.UsageSourcePart) int {
		if (a.Source == core.UsageSourceUntold) != (b.Source == core.UsageSourceUntold) {
			if a.Source == core.UsageSourceUntold {
				return 1
			}
			return -1
		}
		return cmp.Compare(b.Percent, a.Percent)
	})
	switch {
	case f.Outside < fromSeen:
	case len(parts) >= 2 && !untold:
		out = append(out, fromRow{Kind: fromOutside, Key: "outside", Label: core.UsageOutsideWords, Part: f.Outside, Group: true})
		for _, p := range parts {
			name, about := f.SourceWords(p, w.agent, w.now)
			out = append(out, fromRow{Kind: fromSource, Key: sourceKey(p), Label: name, Sub: about, Tip: w.tip(f, p.Source), Part: p.Percent, Source: p.Source, Program: p.Program})
		}
	default:
		row := fromRow{Kind: fromOutside, Key: "outside", Label: core.UsageOutsideWords, Part: f.Outside}
		for _, p := range parts {
			if len(parts) == 1 || p.Source == core.UsageSourceUntold {
				row.Sub = soleWords(f.SourceWords(p, w.agent, w.now))
			}
			row.Tip = joinLines(row.Tip, w.tip(f, p.Source))
		}
		out = append(out, row)
	}
	if f.Legacy >= fromSeen {
		out = append(out, fromRow{Kind: fromLegacy, Key: "other", Label: otherWords, Part: f.Legacy})
	}
	return out
}

func sourceKey(p core.UsageSourcePart) string {
	if p.Source == core.UsageSourceTerminal {
		return "source:terminal:" + p.Program.Name()
	}
	return "source:" + string(p.Source)
}

func soleWords(name, about string) string {
	switch {
	case about == "":
		return name
	case name == "elsewhere":
		return about
	}
	return name + " · " + about
}

func (w fromWords) tip(f core.UsageFrom, src core.UsageSource) string {
	trouble := ""
	if w.hasTrouble {
		trouble = "bento can't read " + w.trouble.Folder + ": " + w.trouble.Trouble + "."
	}
	switch src {
	case core.UsageSourceTerminal:
		return trouble
	case core.UsageSourceElsewhere:
		return joinLines(elsewhereWhy(w.agent, f.Split), trouble)
	}
	return ""
}

func elsewhereWhy(agent core.AgentKind, split bool) string {
	what := "Claude Code that neither bento's agents nor this Mac's transcripts explain: another computer, or here without a transcript."
	switch {
	case agent == core.AgentCodex:
		what = "Codex that neither bento's agents nor this Mac's sessions explain: the Codex app, cloud tasks, another computer."
	case !split:
		what = "Use that neither bento's agents nor this Mac's transcripts explain: chats, or Claude Code on another computer."
	}
	return what + "\nWhile bento's agents ran in the same hour, it is counted in their parts: bento can't tell it apart."
}

func joinLines(lines ...string) string {
	var out []string
	for _, l := range lines {
		if l != "" {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}

func partOf(f core.UsageFrom, r fromRow) float64 {
	switch r.Kind {
	case fromItself:
		return f.Itself
	case fromOutside:
		return f.Outside
	case fromLegacy:
		return f.Legacy
	}
	var sum float64
	for _, p := range f.Parts {
		if p.Source == r.Source && (p.Source != core.UsageSourceTerminal || p.Program == r.Program) {
			sum += p.Percent
		}
	}
	return sum
}

func fromTreeRows(rows []fromRow, folded map[string]bool, hour, today func(fromRow) float64) []treeRow {
	var out []treeRow
	groupFolded := false
	for _, r := range rows {
		row := treeRow{ID: "usage-row:" + r.Key, Label: r.Label, Sub: r.Sub, Tip: r.Tip, Part: r.Part, Colour: colourOther, Lately: hour != nil}
		if r.Tip != "" {
			row.TipID = "tooltip:" + row.ID + ":name"
		}
		if hour != nil {
			row.Hour, row.Today = hour(r), today(r)
		}
		switch r.Kind {
		case fromItself:
			row.Kind, row.Colour = rowItself, colourItself
		case fromOutside:
			row.Kind = rowOutside
			if r.Group {
				row.Fold, row.Foldable = "outside", true
				row.Folded = folded[row.Fold]
				groupFolded = row.Folded
			}
		case fromSource:
			if groupFolded {
				continue
			}
			row.Kind, row.Depth = rowSource, 1
		case fromLegacy:
			row.Kind = rowOther
		}
		out = append(out, row)
	}
	return out
}
