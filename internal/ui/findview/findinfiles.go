package findview

import (
	"fmt"
	"image"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/search/grep"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type SearchSource interface {
	StartSearch(wts []core.ID, q grep.Query, overlays map[core.ID]map[string]string) int
	SearchRun(id int) grep.Run
	CancelSearch(id int)
}

func (u *FindView) SetSearchSource(s SearchSource) { u.SearchSrc = s }

const findDebounce = 150 * time.Millisecond

const findStaleOpacity = 0.45

const (
	popupID  = "find-in-files"
	windowID = "find-window"
)

const noMatchesFor = 2 * time.Second

type FindState struct {
	Popup, Window  Search
	focused        bool
	preview        previewState
	toWindow       widget.Clickable
	noMatchesUntil time.Time
	Win            findWindow
	frame          popupFrame
	recent         recentFolders
	names          map[core.ID]string
}

func (u *FindView) OpenFindInFiles() {
	u.OpenFindAt(FindAt{})
}

func (u *FindView) OpenFindInFilesFor(query string) {
	u.OpenFindAt(FindAt{Query: query, HasQuery: true})
}

type FindAt struct {
	Worktree core.ID
	Folders  []string
	Query    string
	HasQuery bool
}

func (u *FindView) OpenFindAt(at FindAt) {
	f := &u.Find
	s := &f.Popup
	if u.State().Settings.Editor.FindPanel {
		s = &f.Window
	}
	s.init(idOf(s == &f.Window), u.State())
	switch {
	case at.HasQuery:
		kit.SetEditorText(&s.Query, at.Query)
	default:
		if text, ok := u.ActiveSelectionLine(); ok {
			kit.SetEditorText(&s.Query, text)
		}
	}
	s.folders, s.folderWT = at.Folders, at.Worktree
	s.folder.close()
	if s == &f.Window {
		f.Win.restored = true
		u.ShowToolWindow(uiview.TwFind)
		u.SetFocusArea(uiview.AreaFind)
		f.Win.focusQuery = true
		return
	}
	u.SetPopupList(uiview.PopupList{Kind: uiview.PopupFindInFiles})
	f.focused = false
	s.due = time.Time{}
	if s.Query.Text() != "" {
		s.lastQ = grep.Query{}
	}
}

func idOf(window bool) string {
	if window {
		return windowID
	}
	return popupID
}

type openHow int

const (
	openGo openHow = iota
	openWalk
)

func (u *FindView) openHit(m grep.Match, how openHow) {
	target := core.ID(m.Worktree)
	if target == "" {
		wt, ok := u.DockWorktree()
		if !ok {
			return
		}
		target = wt.ID
	}
	cmd := core.OpenFile{WorktreeID: target, Path: m.Path, Line: m.Line, Col: m.Col}
	if how == openWalk {
		if len(m.Spans) > 0 && m.Spans[0][1] > m.Col {
			cmd.End = m.Spans[0][1]
		}
		u.walkTo(cmd)
		return
	}
	cmd.Pin = u.State().Settings.Editor.OpenInNewTab
	u.CountUse(func(c *reportpb.Usage) { c.Editor.FileOpenedFrom.SearchResult++ })
	if u.OverviewOpen() {
		u.LeaveOverview(true)
	}
	u.PushCmd(cmd)
	u.SetFocusArea(uiview.AreaPane)
	u.SetRefocus()
}

func (u *FindView) LayoutFindInFiles(gtx layout.Context) {
	f := &u.Find
	s := &f.Popup
	s.init(popupID, u.State())
	if !f.focused {
		f.focused = true
		gtx.Execute(key.FocusCmd{Tag: &s.Query})
	}
	u.frameInput(gtx)
	u.syncMaskOptions(s)
	s.Mask.Update(gtx)
	n := s.live()
	var chord FindOptions
	for {
		filters := []event.Filter{
			key.Filter{Focus: &s.Query, Name: key.NameUpArrow},
			key.Filter{Focus: &s.Query, Name: key.NameDownArrow},
			key.Filter{Focus: &s.Query, Name: key.NamePageUp},
			key.Filter{Focus: &s.Query, Name: key.NamePageDown},
			key.Filter{Focus: &s.Query, Name: key.NameReturn, Optional: keymap.Shortcut()},
			key.Filter{Focus: &s.Query, Name: key.NameEscape},
			key.Filter{Focus: &s.Mask.Ed, Name: key.NameEscape},
			key.Filter{Focus: &s.Query, Name: "C", Required: key.ModAlt},
			key.Filter{Focus: &s.Query, Name: "W", Required: key.ModAlt},
			key.Filter{Focus: &s.Query, Name: "X", Required: key.ModAlt},
		}
		if n > 0 {
			filters = append(filters, key.Filter{Focus: &s.Query, Name: key.NameHome}, key.Filter{Focus: &s.Query, Name: key.NameEnd})
		}
		ev, ok := gtx.Event(filters...)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		switch e.Name {
		case key.NameEscape:
			if u.CancelFindDrag() || s.Mask.CloseCombo() || s.folder.close() {
				continue
			}
			u.Escape()
			return
		case key.NameUpArrow, key.NameDownArrow, key.NamePageUp, key.NamePageDown, key.NameHome, key.NameEnd:
			if n > 0 {
				s.List.Key(e.Name)
			}
		case key.NameReturn:
			if e.Modifiers.Contain(keymap.Shortcut()) {
				u.moveToWindow(gtx)
				return
			}
			if m, ok := s.List.Selected(); ok && n > 0 {
				u.closePopup()
				u.openHit(m, openGo)
				return
			}
		case "C":
			chord.MatchCase = !chord.MatchCase
		case "W":
			chord.Words = !chord.Words
		case "X":
			chord.Regex = !chord.Regex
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
			if m, ok := s.List.Selected(); ok && n > 0 {
				u.closePopup()
				u.openHit(m, openGo)
				return
			}
		}
	}
	s.toggleByChord(gtx, chord)
	s.toggles(gtx)
	u.folderInput(gtx, s)
	if f.toWindow.Clicked(gtx) {
		u.moveToWindow(gtx)
		return
	}
	if click := s.List.takeClicks(gtx, u, s.id); click.row >= 0 && !s.Stale {
		s.List.selectRow(click.row)
		if m, ok := s.List.Selected(); ok {
			u.closePopup()
			u.openHit(m, openGo)
			return
		}
	}
	u.tick(gtx, s)
	s.List.grouped = false
	s.List.sync(s.run.Matches, s.order)
	f.frame.room = gtx.Constraints.Max
	u.layoutPopup(gtx, s)
}

const (
	findListRows     = 8
	findPreviewLines = 5
)

func (u *FindView) closePopup() {
	u.ClearPopup()
}

func (u *FindView) layoutPopup(gtx layout.Context, s *Search) {
	f := &u.Find
	room := gtx.Constraints.Max
	width := f.frame.place(gtx, room, 0).Dx()
	g := gtx
	g.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, room.Y)}
	head, headH := record(g, func(gtx layout.Context) layout.Dimensions { return u.popupHead(gtx, s) })
	query, queryH := record(g, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 14, Right: 14, Top: 8, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.queryRow(gtx, s)
		})
	})
	where, whereH := record(g, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 14, Right: 14, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.whereRow(gtx, s)
		})
	})
	foot, footH := record(g, func(gtx layout.Context) layout.Dimensions { return u.popupFoot(gtx, s) })
	chrome := headH + queryH + whereH + footH + 3
	natural := chrome + gtx.Dp(theme.MenuRowHeight)*findListRows + 1 + gtx.Dp(previewHeadHeight) + gtx.Dp(previewLineHeight)*findPreviewLines + gtx.Dp(4)
	rect := f.frame.place(gtx, room, natural)
	f.frame.drawn = rect
	middle := rect.Dy() - chrome
	listH := u.listHeight(gtx, middle)
	previewH := max(middle-listH-1, 0)
	p := u.PopupList()
	u.popupAt(gtx, rect, func(gtx layout.Context) layout.Dimensions {
		size := gtx.Constraints.Max
		defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &p.Tag)
		u.headHandle(gtx, image.Pt(size.X, headH))
		y := 0
		put := func(c op.CallOp, h int) {
			at := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
			c.Add(gtx.Ops)
			at.Pop()
			y += h
		}
		hline := func() {
			kit.FillRectAt(gtx, image.Rect(0, y, size.X, y+1), theme.BorderLight)
			y++
		}
		put(head, headH)
		put(query, queryH)
		put(where, whereH)
		hline()
		list, _ := record(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(image.Pt(size.X, listH))
			return u.popupList(gtx, s)
		})
		put(list, listH)
		f.frame.lineY, f.frame.listH = y, listH
		hline()
		preview, _ := record(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(image.Pt(size.X, previewH))
			m, ok := s.List.Selected()
			if !ok || s.live() == 0 {
				return layout.Dimensions{Size: gtx.Constraints.Max}
			}
			return u.layoutPreview(gtx, s, &f.preview, m)
		})
		put(preview, previewH)
		u.lineHandle(gtx, size.X, f.frame.lineY)
		y = size.Y - footH - 1
		hline()
		put(foot, footH)
		return layout.Dimensions{Size: size}
	})
}

func record(gtx layout.Context, w layout.Widget) (op.CallOp, int) {
	m := op.Record(gtx.Ops)
	d := w(gtx)
	return m.Stop(), d.Size.Y
}

func (u *FindView) popupHead(gtx layout.Context, s *Search) layout.Dimensions {
	f := &u.Find
	count, warn := u.countLine(s, true)
	if gtx.Now.Before(f.noMatchesUntil) {
		count, warn = "No matches to open in the Find window", true
		u.WakeAt(f.noMatchesUntil)
	}
	return kit.Hbar(gtx, 40, theme.SurfaceRaised, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 14, Right: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			ink := theme.TextDim
			if warn {
				ink = warnInk()
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.Label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, "Find in Files").Layout),
				kit.Hspace(theme.Pad),
				layout.Flexed(1, kit.LabelledBox("find-in-files:count", u.Label(theme.FontUI, theme.TextSize, ink, count).Layout)),
				kit.Hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.maskField(gtx, s) }),
			)
		})
	})
}

func (u *FindView) popupFoot(gtx layout.Context, s *Search) layout.Dimensions {
	f := &u.Find
	return layout.Inset{Left: 14, Right: 14, Top: 8, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		btn, btnDims := recordDims(gtx, func(gtx layout.Context) layout.Dimensions {
			if s.live() == 0 {
				return u.DisabledButton(gtx, "find-in-files:to-window", "Open in Find Window", "No matches to open")
			}
			return u.Button(gtx, &f.toWindow, "find-in-files:to-window", "Open in Find Window", false)
		})
		room := gtx.Constraints.Max.X - btnDims.Size.X - gtx.Dp(theme.Pad)
		hint := u.footHint(gtx, room)
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				if hint == "" {
					return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
				}
				return kit.LabelledBox("find-in-files:foot", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, hint).Layout)(gtx)
			}),
			kit.Hspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				btn.Add(gtx.Ops)
				return btnDims
			}),
		)
	})
}

var footParts = []string{"↑↓ move", "↩ opens", "⌘↩ opens the results in the Find window", "Esc closes"}

func (u *FindView) footHint(gtx layout.Context, room int) string {
	for n := len(footParts); n > 0; n-- {
		text := keymap.Spell(strings.Join(footParts[:n], " · "))
		if u.widthOf(gtx, theme.FontUI, theme.TextSizeSmall, text) <= room {
			return text
		}
	}
	return ""
}

func recordDims(gtx layout.Context, w layout.Widget) (op.CallOp, layout.Dimensions) {
	m := op.Record(gtx.Ops)
	g := gtx
	g.Constraints.Min = image.Point{}
	d := w(g)
	return m.Stop(), d
}

func (u *FindView) popupList(gtx layout.Context, s *Search) layout.Dimensions {
	size := gtx.Constraints.Max
	if s.List.count() == 0 {
		layout.Inset{Left: 14, Top: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.emptyWords(gtx, s)
		})
		return layout.Dimensions{Size: size}
	}
	return s.List.layout(gtx, theme.MenuRowHeight, s.Stale, func(gtx layout.Context, i int, row resultRow, c *widget.Clickable) layout.Dimensions {
		return u.flatRow(gtx, s, i, row, c)
	})
}

func (u *FindView) emptyWords(gtx layout.Context, s *Search) layout.Dimensions {
	if words, all, wt := s.emptyFolderWords(); words != "" {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(kit.LabelledBox(s.id+":empty", u.Label(theme.FontUI, theme.TextSize, theme.TextDim, words).Layout)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !all {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.Link(gtx, &s.folder.all, s.id+":search-all", "Search All of "+wt)
				})
			}),
		)
	}
	msg := "type to search"
	switch {
	case s.searching():
		msg = "Searching…"
	case s.searched():
		msg = "nothing found"
	}
	empty := kit.LabelledBox(s.id+":empty", u.Label(theme.FontUI, theme.TextSize, theme.TextDim, msg).Layout)
	if !s.searching() {
		return empty(gtx)
	}
	q := strings.TrimSpace(s.lastQ.Text)
	return u.UnderLoad(gtx, s.id+":search-wait", kit.Load{What: "bento is searching the files for “" + q + "”", Op: "find/search"}, layout.Inset{}, empty)
}

func (u *FindView) moveToWindow(gtx layout.Context) {
	f := &u.Find
	p := &f.Popup
	if p.live() == 0 {
		f.noMatchesUntil = gtx.Now.Add(noMatchesFor)
		return
	}
	w := &f.Window
	w.init(windowID, u.State())
	sel, hasSel := p.List.Selected()
	u.cancelRun(w)
	if q := strings.TrimSpace(w.Query.Text()); q != "" && w.usages == "" {
		u.PushCmd(core.RememberFind{Query: q})
	}
	kit.SetEditorText(&w.Query, p.Query.Text())
	w.caseOn, w.wordsOn, w.regexOn, w.all = p.caseOn, p.wordsOn, p.regexOn, p.all
	w.folders, w.folderWT = append([]string(nil), p.folders...), p.folderWT
	w.Mask.SetText(p.Mask.Ed.Text())
	w.runID, w.run, w.order, w.lastWTs, w.due, w.Stale, w.usages = p.runID, p.run, p.order, p.lastWTs, p.due, false, ""
	w.lastQ = w.query()
	p.runID, p.lastQ = 0, grep.Query{}
	w.List.reset()
	w.List.grouped = true
	w.List.sync(w.run.Matches, w.order)
	if hasSel {
		w.List.selectRow(w.List.rowOf(sel))
		w.List.showWithFile(w.List.sel)
	}
	u.keepWindowSearch(w)
	u.closePopup()
	u.ShowToolWindow(uiview.TwFind)
	u.SetFocusArea(uiview.AreaFind)
	f.Win.focusList = true
	if hasSel && !u.fileGone(w, sel.Worktree, sel.Path) {
		f.Win.walked = walkPlace{}
		u.openHit(sel, openWalk)
	}
}

func (u *FindView) FindCloseCombos() bool {
	return u.Find.Popup.Mask.CloseCombo() || u.Find.Popup.folder.close()
}

func (u *FindView) findToggle(gtx layout.Context, c *widget.Clickable, id, glyph, tip string, on bool) layout.Dimensions {
	return u.Tipped(gtx, "tip:"+id, tip, func(gtx layout.Context) layout.Dimensions {
		return c.Layout(gtx, kit.Labelled(fmt.Sprintf("%s:%t", id, on), func(gtx layout.Context) layout.Dimensions {
			return layout.Background{}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					kit.ChipFace(gtx, gtx.Constraints.Min, on, c.Hovered(), u.Held(c, fmt.Sprintf("%s:%t", id, on)))
					return layout.Dimensions{Size: gtx.Constraints.Min}
				},
				func(gtx layout.Context) layout.Dimensions {
					colour := theme.TextDim
					if on {
						colour = theme.Accent
					}
					return layout.Inset{Left: 6, Right: 6, Top: 2, Bottom: 2}.Layout(gtx, u.Label(theme.FontMono, theme.TextSizeSmall, colour, glyph).Layout)
				},
			)
		}))
	})
}

func (u *FindView) matchLine(gtx layout.Context, m grep.Match) layout.Dimensions {
	text := strings.TrimLeft(m.Text, " \t")
	cut := len([]rune(m.Text)) - len([]rune(text))
	const maxLen = 160
	runes := []rune(text)
	if len(runes) > maxLen {
		runes = append(runes[:maxLen], '…')
	}
	pieces := []layout.FlexChild{}
	pos := 0
	for _, sp := range m.Spans {
		s, e := sp[0]-cut, sp[1]-cut
		if s < pos || s >= len(runes) {
			continue
		}
		e = min(e, len(runes))
		if s > pos {
			pieces = append(pieces, layout.Rigid(u.Label(theme.FontMono, theme.TextSizeMono, theme.Text, string(runes[pos:s])).Layout))
		}
		lit := string(runes[s:e])
		pieces = append(pieces, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Background{}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					kit.FillRoundRect(gtx, gtx.Constraints.Min, theme.DiffAddWord, gtx.Dp(2))
					return layout.Dimensions{Size: gtx.Constraints.Min}
				},
				u.Label(theme.FontMono, theme.TextSizeMono, theme.Text, lit).Layout)
		}))
		pos = e
	}
	if pos < len(runes) {
		pieces = append(pieces, layout.Rigid(u.Label(theme.FontMono, theme.TextSizeMono, theme.Text, string(runes[pos:])).Layout))
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, pieces...)
}
