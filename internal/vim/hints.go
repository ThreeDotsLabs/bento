package vim

import (
	"sort"
	"strings"
)

type Hints struct {
	Title  string
	Groups []HintGroup
}

type HintGroup struct {
	Title string
	Rows  []HintRow
}

type HintRow struct {
	Keys string
	Desc string
}

const wholeLine = "Whole line"

func (e *Engine) Hints() *Hints {
	if e.mode == Insert || e.mode == CmdLine {
		return nil
	}
	pending := e.Pending()
	switch {
	case e.argRow != nil:
		return &Hints{Title: pending + " · " + e.argRow.Desc + ": type a character"}
	case e.regWait:
		return &Hints{Title: pending + " · register", Groups: e.hintRows(func(r *row) ([]string, bool) {
			if r.Kind != KindRegister {
				return nil, false
			}
			return r.tokens[1:], true
		})}
	case e.op == nil && len(e.seq) == 0:
		return nil
	}
	ctx := e.context()
	desc := ""
	if len(e.seq) > 0 {
		for i := range table {
			r := &table[i]
			if r.Kind == KindPrefix && r.Modes&ctx != 0 && r.Keys == strings.Join(e.seq, "") {
				desc = r.Desc
			}
		}
	} else {
		desc = e.op.Desc
	}
	title := pending
	if desc != "" {
		title += " · " + desc
	}
	return &Hints{Title: title, Groups: e.hintRows(func(r *row) ([]string, bool) {
		if r.Modes&ctx == 0 || r.Kind == KindPrefix || r.Kind == KindRegister || r.Kind == KindEx {
			return nil, false
		}
		toks := r.tokens
		if r.Kind == KindLine {
			if e.op == nil || r.op != e.op.op {
				return nil, false
			}
			toks = toks[len(e.op.tokens):]
		}
		if len(toks) <= len(e.seq) || !hasPrefix(toks, e.seq) {
			return nil, false
		}
		return toks[len(e.seq):], true
	})}
}

func (e *Engine) hintRows(pick func(*row) ([]string, bool)) []HintGroup {
	byTitle := map[string]*HintGroup{}
	var order []string
	seen := map[HintRow]bool{}
	for i := range table {
		r := &table[i]
		rest, ok := pick(r)
		if !ok {
			continue
		}
		title := r.Group
		if r.Kind == KindLine {
			title = wholeLine
		}
		hr := HintRow{Keys: displayTokens(rest), Desc: r.Desc}
		if seen[hr] {
			continue
		}
		seen[hr] = true
		g := byTitle[title]
		if g == nil {
			g = &HintGroup{Title: title}
			byTitle[title] = g
			order = append(order, title)
		}
		g.Rows = append(g.Rows, hr)
	}
	rank := func(t string) int {
		if t == wholeLine {
			return len(groupOrder)
		}
		for i, g := range groupOrder {
			if g == t {
				return i
			}
		}
		return len(groupOrder) + 1
	}
	sort.SliceStable(order, func(i, j int) bool { return rank(order[i]) < rank(order[j]) })
	out := make([]HintGroup, 0, len(order))
	for _, t := range order {
		out = append(out, *byTitle[t])
	}
	return out
}

func (e *Engine) CheatSheet() []HintGroup { return cheatSheet() }

func cheatSheet() []HintGroup {
	byTitle := map[string]*HintGroup{}
	for i := range table {
		r := &table[i]
		g := byTitle[r.Group]
		if g == nil {
			g = &HintGroup{Title: r.Group}
			byTitle[r.Group] = g
		}
		g.Rows = append(g.Rows, HintRow{Keys: cheatKeys(r), Desc: r.Desc + modeNote(r)})
	}
	out := make([]HintGroup, 0, len(groupOrder))
	for _, t := range groupOrder {
		if g := byTitle[t]; g != nil {
			out = append(out, *g)
		}
	}
	return out
}

func cheatKeys(r *row) string {
	if r.Kind == KindEx {
		return r.Keys
	}
	return displayTokens(r.tokens)
}

func modeNote(r *row) string {
	switch {
	case r.Kind == KindPrefix:
		return " …"
	case r.Modes == inVisual:
		return " (Visual)"
	case r.Modes == inInsert:
		return " (Insert)"
	}
	return ""
}
