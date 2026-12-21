package findview

import (
	"fmt"
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/lang"
	"github.com/ThreeDotsLabs/bento/internal/search/grep"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type findWindow struct {
	focusQuery, focusList bool
	walked                walkPlace
	walkAt                time.Time
	restored              bool
}

type walkPlace struct {
	wt   core.ID
	path string
}

const walkDelay = 120 * time.Millisecond

const wideFrom unit.Dp = 720

func (u *FindView) walkTo(cmd core.OpenFile) {
	if u.OverviewOpen() {
		return
	}
	cmd.Preview = true
	cmd.Browse = u.walkGoesOn()
	cmd.Step = !cmd.Browse
	u.Find.Win.walked = walkPlace{wt: cmd.WorktreeID, path: cmd.Path}
	u.PushCmd(cmd)
}

func (u *FindView) walkGoesOn() bool {
	w := u.Find.Win.walked
	if w.wt == "" {
		return false
	}
	cur, ok := u.State().Nav.Current()
	return ok && cur.WorktreeID == w.wt && cur.Kind == core.PaneEditor && cur.Path == w.path
}

func (u *FindView) LayoutFindWindow(gtx layout.Context) layout.Dimensions {
	f := &u.Find
	s := &f.Window
	s.init(windowID, u.State())
	u.restoreWindowSearch(s)
	s.List.grouped = true
	switch {
	case f.Win.focusQuery:
		f.Win.focusQuery = false
		gtx.Execute(key.FocusCmd{Tag: &s.Query})
	case f.Win.focusList:
		f.Win.focusList = false
		u.FocusToolWindowOf(gtx, uiview.AreaFind)
	}
	u.TextField(&s.Query, uiview.AreaFind)
	u.TextField(&s.Mask.Ed, uiview.AreaFind)
	u.syncMaskOptions(s)
	s.Mask.Update(gtx)
	var chord FindOptions
	for {
		ev, ok := gtx.Event(
			key.Filter{Focus: &s.Query, Name: key.NameUpArrow},
			key.Filter{Focus: &s.Query, Name: key.NameDownArrow},
			key.Filter{Focus: &s.Query, Name: key.NamePageUp},
			key.Filter{Focus: &s.Query, Name: key.NamePageDown},
			key.Filter{Focus: &s.Query, Name: key.NameReturn},
			key.Filter{Focus: &s.Query, Name: "C", Required: key.ModAlt},
			key.Filter{Focus: &s.Query, Name: "W", Required: key.ModAlt},
			key.Filter{Focus: &s.Query, Name: "X", Required: key.ModAlt},
		)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		switch e.Name {
		case "C":
			chord.MatchCase = !chord.MatchCase
		case "W":
			chord.Words = !chord.Words
		case "X":
			chord.Regex = !chord.Regex
		default:
			u.findWindowKey(gtx.Now, e.Name)
		}
	}
	for {
		ev, ok := s.Query.Update(gtx)
		if !ok {
			break
		}
		switch ev.(type) {
		case widget.ChangeEvent:
			s.typedAt = gtx.Now
		case widget.SubmitEvent:
			u.findWindowKey(gtx.Now, key.NameReturn)
		}
	}
	s.toggleByChord(gtx, chord)
	s.toggles(gtx)
	u.folderInput(gtx, s)
	u.windowClicks(gtx, s)
	if _, started := u.tick(gtx, s); started && s.usages == "" {
		u.keepWindowSearch(s)
	}
	s.List.sync(s.run.Matches, s.order)
	if !f.Win.walkAt.IsZero() {
		if gtx.Now.Before(f.Win.walkAt) {
			u.WakeAt(f.Win.walkAt)
		} else {
			f.Win.walkAt = time.Time{}
			if m, ok := s.List.Selected(); ok && !s.Stale && !u.fileGone(s, m.Worktree, m.Path) {
				u.openHit(m, openWalk)
			}
		}
	}
	title := "Find"
	if s.usages != "" {
		title = s.usages
	}
	count, warn := u.countLine(s, false)
	sub := func(gtx layout.Context) layout.Dimensions {
		if count == "" {
			return layout.Dimensions{}
		}
		ink := theme.TextDim
		if warn {
			ink = warnInk()
		}
		return kit.LabelledBox("find-window:count", u.Label(theme.FontUI, theme.TextSizeSmall, ink, "· "+count).Layout)(gtx)
	}
	noToolbar := func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{} }
	return u.ToolWindowSub(gtx, title, sub, uiview.AreaFind, noToolbar, func(gtx layout.Context) layout.Dimensions {
		kit.Fill(gtx, theme.Bg)
		gtx = kit.OnPane(gtx)
		wide := gtx.Constraints.Max.X >= gtx.Dp(wideFrom)
		children := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: theme.Pad, Right: theme.Pad, Top: theme.PadSmall, Bottom: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					if !wide {
						return u.queryBox(gtx, s)
					}
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Max.X = gtx.Constraints.Max.X * 2 / 5
							gtx.Constraints.Min.X = gtx.Constraints.Max.X
							return u.queryBox(gtx, s)
						}),
						kit.Hspace(theme.Pad),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.whereRow(gtx, s) }),
						layout.Flexed(1, layout.Spacer{}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.maskField(gtx, s) }),
					)
				})
			}),
		}
		if !wide {
			children = append(children,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: theme.Pad, Right: theme.Pad, Bottom: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.whereRow(gtx, s)
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: theme.Pad, Right: theme.Pad, Bottom: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.maskField(gtx, s)
					})
				}),
			)
		}
		children = append(children,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.troubleLine(gtx, s) }),
			layout.Rigid(kit.Hline(theme.BorderLight)),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return u.windowList(gtx, s) }),
		)
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (u *FindView) queryBox(gtx layout.Context, s *Search) layout.Dimensions {
	border := theme.BorderLight
	if gtx.Source.Focused(&s.Query) {
		border = theme.Accent
	}
	return u.InputBox(gtx, border, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return u.queryRow(gtx, s)
	})
}

func (u *FindView) troubleLine(gtx layout.Context, s *Search) layout.Dimensions {
	var words string
	for _, n := range s.run.Notes {
		w := ""
		switch {
		case n.Failed != "":
			w = n.Name + " wasn't searched: " + n.Failed
		case n.Waiting:
			w = "listing " + n.Name + "'s files…"
		}
		if w == "" {
			continue
		}
		if words != "" {
			words += " · "
		}
		words += w
	}
	for _, w := range u.removedSaid(s) {
		if words != "" {
			words += " · "
		}
		words += w
	}
	if words == "" {
		return layout.Dimensions{}
	}
	return layout.Inset{Left: theme.Pad, Right: theme.Pad, Bottom: theme.PadSmall}.Layout(gtx, kit.LabelledBox(s.id+":trouble", u.Label(theme.FontUI, theme.TextSizeSmall, warnInk(), words).Layout))
}

func (u *FindView) windowList(gtx layout.Context, s *Search) layout.Dimensions {
	if s.List.count() == 0 {
		layout.Inset{Left: theme.Pad + theme.PadSmall, Top: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.emptyWords(gtx, s)
		})
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
	return s.List.layout(gtx, theme.RowHeight, s.Stale, func(gtx layout.Context, i int, row resultRow, c *widget.Clickable) layout.Dimensions {
		if row.match < 0 {
			return u.fileRow(gtx, s, i, row, c)
		}
		return u.hitRow(gtx, s, i, row, c)
	})
}

func (u *FindView) windowClicks(gtx layout.Context, s *Search) {
	click := s.List.takeClicks(gtx, u, s.id)
	if click.row < 0 || s.Stale {
		return
	}
	row := s.List.rows[click.row]
	if row.match < 0 {
		s.List.fold(row.group)
		return
	}
	s.List.selectRow(click.row)
	m, _ := s.List.Selected()
	if u.fileGone(s, m.Worktree, m.Path) {
		return
	}
	u.Find.Win.walkAt = time.Time{}
	if click.count >= 2 {
		u.openHit(m, openGo)
	} else {
		u.openHit(m, openWalk)
	}
}

func (u *FindView) findWindowKey(now time.Time, name key.Name) {
	s := &u.Find.Window
	if s.live() == 0 {
		return
	}
	if name == key.NameReturn {
		u.Find.Win.walkAt = time.Time{}
		if m, ok := s.List.Selected(); ok && !u.fileGone(s, m.Worktree, m.Path) {
			u.openHit(m, openGo)
		}
		return
	}
	before := s.List.sel
	s.List.Key(name)
	if s.List.sel != before {
		u.Find.Win.walkAt = now.Add(walkDelay)
		u.WakeAt(u.Find.Win.walkAt)
	}
}

func (u *FindView) NavigateFind(now time.Time, e key.Event) bool {
	if e.Modifiers != 0 {
		return false
	}
	switch e.Name {
	case key.NameUpArrow, key.NameDownArrow, key.NamePageUp, key.NamePageDown, key.NameHome, key.NameEnd, key.NameReturn:
		u.findWindowKey(now, e.Name)
		return true
	}
	return false
}

func (u *FindView) ShowUsages(word string, matches []grep.Match) {
	u.showList("Usages of "+word, word, matches, nil)
}

func (u *FindView) ShowProblems(title string, list []lang.Diagnostic) {
	var matches []grep.Match
	var severity []lang.Severity
	for _, d := range list {
		words, _, _ := strings.Cut(d.Message, "\n")
		matches = append(matches, grep.Match{Worktree: d.WorktreeID, Path: d.Path, Line: d.Line + 1, Col: d.Col, Text: words})
		severity = append(severity, d.Severity)
	}
	u.showList(title, "", matches, severity)
}

func (s *Search) counted(n int) string {
	if s.problems() {
		return kit.Plural(n, "problem", "problems")
	}
	return kit.Plural(n, "match", "matches")
}

func (s *Search) problems() bool { return s.usages != "" && s.severity != nil }

func (u *FindView) showList(title, query string, matches []grep.Match, severity []lang.Severity) {
	f := &u.Find
	s := &f.Window
	s.init(windowID, u.State())
	u.cancelRun(s)
	f.Win.restored = true
	s.folders, s.folderWT, s.all = nil, "", false
	s.folder.close()
	s.Mask.SetText("")
	s.Mask.Ed.SetText("")
	kit.SetEditorText(&s.Query, query)
	s.lastQ, s.lastWTs = s.query(), fmtWTs(u.worktrees(s))
	s.due, s.Stale = time.Time{}, false
	s.usages = title
	s.made, s.madeSeverity = matches, severity
	var order []core.ID
	for _, m := range matches {
		if !containsID(order, core.ID(m.Worktree)) {
			order = append(order, core.ID(m.Worktree))
		}
	}
	s.order = order
	s.narrowMade("")
	u.ShowToolWindow(uiview.TwFind)
	u.SetFocusArea(uiview.AreaFind)
	f.Win.focusList = true
	f.Win.walked = walkPlace{}
}

func (s *Search) narrowMade(mask string) {
	allows, err := grep.MaskAllows(mask)
	if err != nil {
		s.run.Err = fmt.Sprintf("the file mask %q: %v", mask, err)
		return
	}
	var matches []grep.Match
	var severity []lang.Severity
	if s.madeSeverity != nil {
		severity = []lang.Severity{}
	}
	files := map[string]bool{}
	for i, m := range s.made {
		if !allows(m.Path) {
			continue
		}
		matches = append(matches, m)
		if severity != nil {
			severity = append(severity, s.madeSeverity[i])
		}
		files[m.Worktree+"\x00"+m.Path] = true
	}
	s.severity = severity
	s.run = grep.Run{Matches: matches, Stats: grep.Stats{Matches: len(matches), Files: len(files)}}
	s.List.reset()
	s.List.grouped = true
	s.List.sync(s.run.Matches, s.order)
}

func containsID(ids []core.ID, id core.ID) bool {
	for _, i := range ids {
		if i == id {
			return true
		}
	}
	return false
}

func (u *FindView) keepWindowSearch(s *Search) {
	u.Find.Win.restored = true
	k := core.FindSearch{
		Query: s.Query.Text(), Case: s.caseOn, Words: s.wordsOn, Regex: s.regexOn, All: s.all,
		Folders: s.folders, FolderWorktree: s.folderWT, Mask: s.Mask.Ed.Text(),
	}
	if k.Equal(core.FindSearch{}) && u.State().FindWindow == nil {
		return
	}
	u.PushCmd(core.SetFindWindowSearch{Search: k})
}

func (u *FindView) restoreWindowSearch(s *Search) {
	w := &u.Find.Win
	if w.restored {
		return
	}
	w.restored = true
	k := u.State().FindWindow
	if k == nil || s.Query.Text() != "" {
		return
	}
	kit.SetEditorText(&s.Query, k.Query)
	s.caseOn, s.wordsOn, s.regexOn, s.all = k.Case, k.Words, k.Regex, k.All
	s.folders, s.folderWT = append([]string(nil), k.Folders...), k.FolderWorktree
	s.Mask.SetText(k.Mask)
}
