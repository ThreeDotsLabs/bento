package ui

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type moveSection uint8

const (
	moveGoes moveSection = iota
	moveThere
	moveStays
	moveOptions
)

func moveSectionOf(id string) moveSection {
	kind, _, _ := strings.Cut(id, ":")
	switch kind {
	case "move-held", "move-taken", "move-there", "move-signin", "move-then":
		return moveThere
	case "move-joined", "move-ends", "move-ends-subagents", "move-compose", "move-stash", "move-card", "move-shells-run":
		return moveStays
	case "move-remove", "move-end-typed", "move-stop-typed":
		return moveOptions
	}
	return moveGoes
}

var moveCols = []asksheet.Col{{}, {W: 124}, {W: 92, End: true}}

func groupMoveRows(spec *uiview.ConfirmSpec, from, to string) {
	slices.SortStableFunc(spec.Rows, func(a, b uiview.ConfirmRow) int {
		return int(moveSectionOf(a.Id)) - int(moveSectionOf(b.Id))
	})
	heads := map[moveSection]string{moveGoes: "Goes along", moveThere: "On " + to, moveStays: "Stops or stays on " + from}
	for i := range spec.Rows {
		r := &spec.Rows[i]
		s := moveSectionOf(r.Id)
		if h := heads[s]; h != "" {
			r.Group = h
			delete(heads, s)
		}
		r.Option = s == moveOptions
		if r.Id == "move-branch" && r.What == branchComes {
			r.Name, r.What = r.Name+", with its commits", ""
		}
		if !strings.HasPrefix(r.Id, "move-ignored:") {
			r.Warn = r.Id == "move-secrets" && r.Warn
		}
	}
	spec.Cols = moveCols
}

func groupMoveMany(spec *uiview.ConfirmSpec) {
	for i := range spec.Rows {
		r := &spec.Rows[i]
		r.Apart = strings.HasPrefix(r.Id, "move-wt:") || r.Id == "move-folded"
		r.Option = r.Id == "move-remove"
	}
	spec.Cols = moveCols
}

const branchComes = "its commits come along"

func moveSafe(rows []uiview.ConfirmRow) bool {
	return !slices.ContainsFunc(rows, func(r uiview.ConfirmRow) bool {
		return moveSectionOf(r.Id) == moveStays || r.Id == "move-there" || r.Id == "move-held" || r.Reading || r.Block != nil || r.Greyed != ""
	})
}

func safeWords(safe bool, spec uiview.ConfirmSpec, t sheetTicks) func(on []bool) map[string]uiview.RowWords {
	if !safe {
		return nil
	}
	return func(on []bool) map[string]uiview.RowWords {
		for id := range t {
			if strings.HasPrefix(id, "move-ignored:") && !t.on(on, id) {
				return nil
			}
		}
		return map[string]uiview.RowWords{uiview.ConfirmMessageRow: {What: spec.Message + " Nothing is lost."}}
	}
}

func sentences(s string, names []string) string {
	if s == "" {
		return ""
	}
	parts := strings.Split(s, "; ")
	for i, p := range parts {
		p = strings.TrimSpace(p)
		if r, n := utf8.DecodeRuneInString(p); unicode.IsLower(r) && !namesFirst(p, names) {
			p = string(unicode.ToUpper(r)) + p[n:]
		}
		if !strings.HasSuffix(p, ".") && !strings.HasSuffix(p, "…") && !strings.HasSuffix(p, "?") {
			p += "."
		}
		parts[i] = p
	}
	return strings.Join(parts, " ")
}

func namesFirst(s string, names []string) bool {
	word, _, _ := strings.Cut(s, " ")
	if strings.ContainsAny(word, "/._=") {
		return true
	}
	return slices.ContainsFunc(names, func(n string) bool {
		if n == "" || !strings.HasPrefix(s, n) {
			return false
		}
		next, _ := utf8.DecodeRuneInString(s[len(n):])
		return s == n || !unicode.IsLetter(next)
	})
}

func moveNames(names ...string) []string {
	names = append(names, "bento", "git")
	for _, k := range core.BuiltInAgents {
		names = append(names, string(k))
	}
	return names
}

func (u *UI) saveMoveFiles(own core.Worktree, readAgain func()) func() {
	return func() {
		u.SaveBuffers(own.Tabs, []core.ID{own.ID})
		if readAgain != nil {
			readAgain()
		}
	}
}

func (u *UI) unsavedBlock(files []string, own core.Worktree, readAgain func()) *uiview.ConfirmBlock {
	n := len(files)
	title, save := grouped(n)+" files are not saved", "Save All"
	switch n {
	case 1:
		title, save = "1 file is not saved", "Save It"
	case 2:
		save = "Save Both"
	}
	return &uiview.ConfirmBlock{Title: title, Text: core.JoinNames(capped(files, 3)) + ". The move takes what is on disk.", Action: save, Do: u.saveMoveFiles(own, readAgain)}
}
