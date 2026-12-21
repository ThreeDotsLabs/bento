package findview

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/lang"
	"github.com/ThreeDotsLabs/bento/internal/search/grep"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type Search struct {
	id                       string
	Query                    widget.Editor
	typedAt                  time.Time
	Mask                     kit.Combo
	maskWT                   core.ID
	maskVersion              uint64
	matchCase, words, regex  widget.Clickable
	caseOn, wordsOn, regexOn bool
	scopeThis, scopeAll      widget.Clickable
	all                      bool
	folders                  []string
	folderWT                 core.ID
	folder                   folderPick

	runID        int
	lastQ        grep.Query
	lastWTs      string
	due          time.Time
	run          grep.Run
	Stale        bool
	order        []core.ID
	usages       string
	severity     []lang.Severity
	made         []grep.Match
	madeSeverity []lang.Severity
	List         Results
	history      widget.Clickable
	histMenu     menus.Menu
}

func (s *Search) init(id string, st *core.State) {
	if s.id != "" {
		return
	}
	s.id = id
	s.Query.SingleLine, s.Query.Submit = true, true
	s.Mask.Ed.SingleLine = true
	s.caseOn, s.wordsOn, s.regexOn = st.Settings.FindCase, st.Settings.FindWords, st.Settings.FindRegex
}

func (s *Search) query() grep.Query {
	return grep.Query{Text: s.Query.Text(), Regex: s.regexOn, CaseSensitive: s.caseOn, WholeWord: s.wordsOn, Mask: strings.TrimSpace(s.Mask.Ed.Text()), Dirs: slices.Clone(s.folders)}
}

func (u *FindView) thisWorktree(s *Search) (core.Worktree, bool) {
	if s.folderWT != "" {
		if _, wt, ok := u.worktreeOf(s.folderWT); ok {
			return wt, true
		}
	}
	return u.DockWorktree()
}

func (u *FindView) thisSpace(s *Search) (core.Space, bool) {
	if wt, ok := u.thisWorktree(s); ok {
		if sp, _, ok := u.worktreeOf(wt.ID); ok {
			return sp, true
		}
	}
	return u.DockSpace()
}

func (u *FindView) worktreeOf(id core.ID) (core.Space, core.Worktree, bool) {
	for _, sp := range u.State().Spaces {
		for _, wt := range sp.Worktrees {
			if wt.ID == id {
				return sp, wt, true
			}
		}
	}
	return core.Space{}, core.Worktree{}, false
}

func (u *FindView) worktrees(s *Search) []core.ID {
	wt, ok := u.thisWorktree(s)
	if !ok {
		return nil
	}
	if !s.all {
		return []core.ID{wt.ID}
	}
	sp, _ := u.thisSpace(s)
	var out []core.ID
	for _, w := range sp.Worktrees {
		out = append(out, w.ID)
	}
	return out
}

const findMaskOptions = 12

func (u *FindView) syncMaskOptions(s *Search) {
	wt, ok := u.thisWorktree(s)
	if !ok || u.EditorSrc() == nil {
		return
	}
	paths, version, ok := u.EditorSrc().FileList(wt.ID)
	if !ok || (s.Mask.Options != nil && s.maskWT == wt.ID && s.maskVersion == version) {
		return
	}
	s.maskWT, s.maskVersion = wt.ID, version
	s.Mask.Options = grep.SuggestMasks(paths, findMaskOptions)
}

func (s *Search) toggleByChord(gtx layout.Context, chord FindOptions) {
	chord = settleOptionChords(gtx, &s.Query, s.typedAt, chord)
	s.caseOn, s.wordsOn, s.regexOn = s.caseOn != chord.MatchCase, s.wordsOn != chord.Words, s.regexOn != chord.Regex
}

func (s *Search) toggles(gtx layout.Context) {
	if s.matchCase.Clicked(gtx) {
		s.caseOn = !s.caseOn
	}
	if s.words.Clicked(gtx) {
		s.wordsOn = !s.wordsOn
	}
	if s.regex.Clicked(gtx) {
		s.regexOn = !s.regexOn
	}
	if s.scopeThis.Clicked(gtx) {
		s.all = false
	}
	if s.scopeAll.Clicked(gtx) {
		s.all = true
	}
}

func unmasked(q grep.Query) grep.Query {
	q.Mask = ""
	return q
}

func (u *FindView) tick(gtx layout.Context, s *Search) (changed, started bool) {
	if u.SearchSrc == nil {
		return false, false
	}
	wts := u.worktrees(s)
	key := fmtWTs(wts)
	if u.removedFrom(s, wts) {
		wts, key = s.order, s.lastWTs
	}
	q := s.query()
	if !q.Equal(s.lastQ) || key != s.lastWTs {
		changed = true
		if s.usages != "" && (s.problems() || unmasked(q).Equal(unmasked(s.lastQ)) && !s.all) {
			if q.Mask != s.lastQ.Mask {
				s.narrowMade(q.Mask)
			}
			s.lastQ, s.lastWTs = q, key
			changed = false
		} else {
			s.usages, s.made, s.madeSeverity = "", nil, nil
			s.lastQ, s.lastWTs = q, key
			s.due = gtx.Now.Add(findDebounce)
			s.run.Err, s.run.Running, s.run.Notes = "", false, nil
			s.Stale = len(s.run.Matches) > 0
			s.List.moved = false
			if strings.TrimSpace(q.Text) == "" {
				s.dropResults()
			}
			u.cancelRun(s)
		}
	}
	if !s.due.IsZero() {
		if gtx.Now.Before(s.due) {
			u.WakeAt(s.due)
			return changed, false
		}
		s.due = time.Time{}
		if strings.TrimSpace(q.Text) == "" || len(wts) == 0 {
			s.dropResults()
			return changed, false
		}
		overlays := map[core.ID]map[string]string{}
		for _, wt := range wts {
			overlays[wt] = u.FindOverlay(wt)
			u.noteName(wt)
		}
		s.order = wts
		s.runID = u.SearchSrc.StartSearch(wts, q, overlays)
		s.run.Running = true
		started = true
	}
	if s.runID != 0 {
		run := u.SearchSrc.SearchRun(s.runID)
		if s.Stale && run.Running && len(run.Matches) == 0 && run.Err == "" {
			s.run.Running, s.run.Notes = true, run.Notes
		} else {
			s.Stale = false
			s.run = run
		}
		if run.Running {
			u.WakeAt(gtx.Now.Add(50 * time.Millisecond))
		}
	}
	return changed, started
}

func (u *FindView) removedFrom(s *Search, wts []core.ID) bool {
	gone := false
	for _, wt := range s.order {
		if !u.worktreeThere(wt) {
			gone = true
		}
	}
	if !gone {
		return false
	}
	if !s.all {
		return len(s.order) == 1
	}
	for _, wt := range wts {
		if !slices.Contains(s.order, wt) {
			return false
		}
	}
	return true
}

func (u *FindView) worktreeThere(id core.ID) bool {
	_, _, ok := u.worktreeOf(id)
	return ok
}

func (u *FindView) noteName(id core.ID) {
	if _, wt, ok := u.worktreeOf(id); ok {
		if u.Find.names == nil {
			u.Find.names = map[core.ID]string{}
		}
		u.Find.names[id] = wt.DisplayName()
	}
}

func fmtWTs(wts []core.ID) string { return fmt.Sprint(wts) }

func (u *FindView) cancelRun(s *Search) {
	if s.runID != 0 && u.SearchSrc != nil {
		u.SearchSrc.CancelSearch(s.runID)
	}
	s.runID = 0
}

func (s *Search) dropResults() {
	s.run.Matches, s.Stale = nil, false
	s.List.reset()
}

func (s *Search) searching() bool {
	return strings.TrimSpace(s.lastQ.Text) != "" && s.run.Err == "" && (!s.due.IsZero() || s.run.Running)
}

func (s *Search) searched() bool {
	return strings.TrimSpace(s.lastQ.Text) != "" && (s.runID != 0 || s.usages != "")
}

func (s *Search) live() int {
	if s.Stale {
		return 0
	}
	return len(s.run.Matches)
}

func (s *Search) several() bool { return len(s.order) > 1 }

func (u *FindView) countLine(s *Search, trouble bool) (line string, warn bool) {
	r := s.run
	switch {
	case r.Err != "":
		return r.Err, true
	case s.searching() && s.live() == 0:
		return "Searching…", false
	case s.usages != "" || s.lastQ.Text != "" && s.runID != 0:
		files := kit.Plural(r.Stats.Files, "file", "files")
		line = fmt.Sprintf("%s in %s", s.counted(r.Stats.Matches), files)
		said := u.notesSaid(s, trouble)
		if r.Stats.Matches == 0 && !r.Running {
			return strings.Join(said, " · "), false
		}
		if r.Running {
			line = fmt.Sprintf("Searching… %s", line)
		}
		if r.Stats.Truncated {
			line += " · more not shown"
		}
		for _, w := range said {
			line += " · " + w
		}
		return line, false
	}
	return "", false
}

func (u *FindView) notesSaid(s *Search, trouble bool) []string {
	var out []string
	several := s.several()
	for _, n := range s.run.Notes {
		if several {
			if len(n.Missing) > 0 {
				out = append(out, fmt.Sprintf("%s has no %s", n.Name, folderWords(n.Missing)))
			}
			if len(n.Ignored) > 0 {
				out = append(out, fmt.Sprintf("%s ignores %s", n.Name, folderWords(n.Ignored)))
			}
		}
		if n.TooLarge > 0 {
			w := fmt.Sprintf("%s over %d MB not searched", kit.Plural(n.TooLarge, "file", "files"), grep.MaxRegexFileSize>>20)
			if several {
				w = n.Name + ": " + w
			}
			out = append(out, w)
		}
		if n.LinksOut > 0 {
			w := kit.Plural(n.LinksOut, "link", "links") + " out of the worktree not searched"
			if several {
				w = n.Name + ": " + w
			}
			out = append(out, w)
		}
		if trouble {
			switch {
			case n.Failed != "":
				out = append(out, n.Name+" wasn't searched: "+n.Failed)
			case n.Waiting:
				out = append(out, "listing "+n.Name+"'s files…")
			}
		}
	}
	if trouble {
		out = append(out, u.removedSaid(s)...)
	}
	return out
}

func (u *FindView) removedSaid(s *Search) []string {
	var out []string
	for _, wt := range s.order {
		if !u.worktreeThere(wt) {
			out = append(out, u.name(string(wt))+" was removed")
		}
	}
	return out
}

func (u *FindView) name(id string) string {
	if _, wt, ok := u.worktreeOf(core.ID(id)); ok {
		return wt.DisplayName()
	}
	if n, ok := u.Find.names[core.ID(id)]; ok {
		return n
	}
	return id
}

func (u *FindView) queryRow(gtx layout.Context, s *Search) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if s.id == windowID {
				return u.queryHistory(gtx, s)
			}
			return kit.SmallIconColour(gtx, u.Icons().Search, theme.IconInline, theme.TextDim)
		}),
		kit.Hspace(theme.Pad),
		layout.Flexed(1, u.Area("field:"+s.id, func(gtx layout.Context) layout.Dimensions {
			es := u.Editor(&s.Query, "Search")
			es.Font = theme.FontMono
			return es.Layout(gtx)
		})),
		kit.Hspace(theme.Pad),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.findToggle(gtx, &s.matchCase, s.id+":case", "Cc", keymap.Spell("Match case (⌥C)"), s.caseOn)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.findToggle(gtx, &s.words, s.id+":words", "W", keymap.Spell("Words (⌥W)"), s.wordsOn)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.findToggle(gtx, &s.regex, s.id+":regex", ".*", keymap.Spell("Regex (⌥X)"), s.regexOn)
		}),
	)
}

func (u *FindView) whereRow(gtx layout.Context, s *Search) layout.Dimensions {
	wt, _ := u.thisWorktree(s)
	sp, _ := u.thisSpace(s)
	in := wt.DisplayName()
	if !s.all && len(s.order) == 1 && !u.worktreeThere(s.order[0]) {
		in = u.name(string(s.order[0]))
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.Chip(gtx, &s.scopeThis, s.id+":scope-this", "In "+in, !s.all)
		}),
		kit.Hspace(theme.PadSmall),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.Chip(gtx, &s.scopeAll, s.id+":scope-all", "All worktrees of "+sp.Name, s.all)
		}),
		kit.Hspace(theme.Pad),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.folderChip(gtx, s) }),
	)
}

func (s *Search) maskID() string {
	if s.id == popupID {
		return "find-mask"
	}
	return s.id + "-mask"
}

func (u *FindView) maskField(gtx layout.Context, s *Search) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(u.Label(theme.FontUI, theme.TextSize, theme.Text, "File mask:").Layout),
		kit.Hspace(theme.Pad),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(200))
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return u.ComboBox(s.maskID(), &s.Mask, "*.go, !*_test.go")(gtx)
		}),
	)
}

func (u *FindView) queryHistory(gtx layout.Context, s *Search) layout.Dimensions {
	var hist []menus.MenuItem
	for _, q := range u.State().Settings.FindHistory {
		hist = append(hist, menus.MenuItem{Id: "find-window-history:" + q, Label: q, Action: func() {
			kit.SetEditorText(&s.Query, q)
			u.Find.Win.focusQuery = true
		}})
	}
	if len(hist) == 0 {
		hist = []menus.MenuItem{{Id: "find-window-history-empty", Label: "No recent searches", Disabled: true}}
	}
	s.histMenu.Area.Activation = pointer.ButtonPrimary
	return s.histMenu.Layout(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
		return s.history.Layout(gtx, kit.Labelled(s.id+":history", func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return kit.SmallIconColour(gtx, u.Icons().Search, theme.IconInline, theme.TextDim)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return kit.SmallIconColour(gtx, u.Icons().Dropdown, theme.IconChevron, theme.TextDim)
				}),
			)
		}))
	}, hist)
}
