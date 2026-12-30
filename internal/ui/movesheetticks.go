package ui

import (
	"slices"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type movedIgnored struct {
	Rowed, Folded []string
	prefix        string
	order         []string
	mode          core.IgnoredMode
	keysStay      []string
	keysLeft      []string
	listed        bool
	choice        core.IgnoredChoice
	over          map[string]bool
	words         []ignoredRowWords
	to, staysOn   string
}

type ignoredRowWords struct {
	id, name, size string
	keys, over     bool
}

func (w ignoredRowWords) said() string {
	if w.over {
		return "Over " + sizeWords(core.MoveIgnoredCap) + ", so it starts unticked."
	}
	return ""
}

func (w ignoredRowWords) cells(goes bool) []asksheet.Cell {
	first := asksheet.Cell{}
	switch {
	case !goes:
		first = asksheet.Cell{Text: goesKind(false), Dim: true}
	case w.keys:
		first = asksheet.Cell{Text: "Keys or tokens", Caution: true}
	}
	return []asksheet.Cell{first, {Text: w.size, Dim: true}}
}

func goesKind(goes bool) string {
	if goes {
		return "Goes"
	}
	return "Stays"
}

func (m movedIgnored) rewords(t sheetTicks, on []bool) map[string]uiview.RowWords {
	if len(m.words) == 0 || m.mode == core.IgnoredNone {
		return nil
	}
	out := make(map[string]uiview.RowWords, len(m.words))
	for _, w := range m.words {
		goes := m.mode == core.IgnoredAll || t.on(on, w.id)
		out[w.id] = uiview.RowWords{Name: w.name, What: w.said(), Cells: w.cells(goes)}
	}
	return out
}

func (m movedIgnored) rewordOf(t sheetTicks) func(on []bool) map[string]uiview.RowWords {
	if len(m.words) == 0 || m.mode == core.IgnoredNone {
		return nil
	}
	return func(on []bool) map[string]uiview.RowWords { return m.rewords(t, on) }
}

func mergeRewords(fns ...func(on []bool) map[string]uiview.RowWords) func(on []bool) map[string]uiview.RowWords {
	fns = slices.DeleteFunc(fns, func(f func(on []bool) map[string]uiview.RowWords) bool { return f == nil })
	if len(fns) == 0 {
		return nil
	}
	return func(on []bool) map[string]uiview.RowWords {
		out := map[string]uiview.RowWords{}
		for _, f := range fns {
			for id, w := range f(on) {
				out[id] = w
			}
		}
		return out
	}
}

func (m movedIgnored) paths(t sheetTicks, on []bool) []string {
	var out []string
	switch m.mode {
	case core.IgnoredNone:
		return nil
	case core.IgnoredAll:
		for _, p := range m.order {
			if !slices.Contains(m.keysStay, p) {
				out = append(out, p)
			}
		}
		return out
	}
	for _, p := range m.order {
		if slices.Contains(m.Folded, p) || slices.Contains(m.Rowed, p) && t.on(on, m.prefix+p) {
			out = append(out, p)
		}
	}
	return out
}

func moveIgnoredRows(spec *uiview.ConfirmSpec, f core.MoveFacts, remEnv core.ID, to, staysOn string) movedIgnored {
	m := ignoredRowsChose(spec, f, remEnv, to, staysOn, moveIgnoredShown, "move-ignored:", core.IgnoredChoice{}, core.Place{})
	m.foldedLine(spec, f)
	return m
}

func manyIgnoredRows(spec *uiview.ConfirmSpec, f core.MoveFacts, remEnv core.ID, to, staysOn, block string, keep core.Place) movedIgnored {
	m := ignoredRowsChose(spec, f, remEnv, to, staysOn, 0, "move-ignored:"+block+":", core.IgnoredChoice{}, keep)
	if keep.TakesNoKeys() {
		m.keysLeft = append(slices.Clone(m.keysStay), keysInside(f, m)...)
	}
	return m
}

func ignoredRowsChose(spec *uiview.ConfirmSpec, f core.MoveFacts, remEnv core.ID, to, staysOn string, shown int, prefix string, c core.IgnoredChoice, keep core.Place) movedIgnored {
	m := movedIgnored{prefix: prefix, choice: c, over: map[string]bool{}, to: to, staysOn: staysOn}
	for _, ig := range f.Ignored {
		keys := remEnv != "" && slices.Contains(f.Secrets, ig.Path)
		m.order = append(m.order, ig.Path)
		m.over[ig.Path] = ig.Over
		if len(m.Rowed) >= shown && !keys && !c.Remembers(ig.Path, ig.Over) {
			if !ig.Over {
				m.Folded = append(m.Folded, ig.Path)
			}
			continue
		}
		sz := sizeWords(ig.Size)
		if ig.Over {
			sz = ""
		}
		row := uiview.ConfirmRow{Id: prefix + ig.Path, Name: middle(ig.Path, 52), Tick: true, On: c.Starts(ig.Path, ig.Over)}
		w := ignoredRowWords{id: row.Id, name: row.Name, size: sz, keys: keys, over: ig.Over}
		row.What, row.Cells = w.said(), w.cells(row.On)
		switch {
		case keys && keep.TakesNoKeys():
			row.Greyed, row.On, row.What = "stays on "+staysOn+": "+keep.NoKeysWhy(), false, ""
			row.Cells = w.cells(false)
			m.keysStay = append(m.keysStay, ig.Path)
		default:
			m.words = append(m.words, w)
		}
		spec.Rows = append(spec.Rows, row)
		m.Rowed = append(m.Rowed, ig.Path)
	}
	return m
}

func (m movedIgnored) foldedLine(spec *uiview.ConfirmSpec, f core.MoveFacts) {
	var restN, restOn int
	var restSize int64
	for _, ig := range f.Ignored {
		if slices.Contains(m.Rowed, ig.Path) {
			continue
		}
		restN++
		restSize += ig.Size
		if !ig.Over {
			restOn++
		}
	}
	if restN > 0 {
		what := kit.Plural(restOn, "comes", "come") + " along"
		if restN > restOn {
			what += ", " + kit.Plural(restN-restOn, "big one (over 200 MB) stays", "big ones (over 200 MB) stay")
		}
		spec.Rows = append(spec.Rows, uiview.ConfirmRow{Id: "move-ignored-more", Kind: goesKind(restOn > 0), KindAccent: restOn > 0, Name: kit.Plural(restN, "more folder git ignores", "more folders git ignores") + " · " + sizeWords(restSize), What: what, Prose: true})
	}
}

type sheetTicks map[string]int

func ticksOf(rows []uiview.ConfirmRow) sheetTicks {
	t := sheetTicks{}
	i := 0
	for _, r := range rows {
		if r.Tick {
			t[r.Id] = i
			i++
		}
	}
	return t
}

func (t sheetTicks) on(on []bool, id string) bool {
	i, ok := t[id]
	return ok && i < len(on) && on[i]
}
