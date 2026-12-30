package ui

import (
	"fmt"
	"image"
	"image/color"
	"slices"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/adapters/selfupdate"
	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/changelog"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type WhatsNewSource interface {
	WhatsNewFeed(refresh bool) changelog.Fetched
}

func (u *UI) SetWhatsNewSource(s WhatsNewSource) { u.whatsNewSrc = s }

func (u *UI) OpenWhatsNewFromHelp() {
	u.CountAction(keymap.WhatsNew, analytics.Menu)
	u.sink.Push(core.OpenWhatsNew{})
}

func (u *UI) OpenDocsFromHelp() {
	u.CountAction(keymap.BentoDocs, analytics.Menu)
	u.sink.Push(core.OpenDocs{Path: core.DocsHome})
}

const (
	whatsNewFoldAfter         = 10
	whatsNewPerRow            = 3
	whatsNewThumb     unit.Dp = 220
	whatsNewColumn    unit.Dp = 110
	whatsNewMost      unit.Dp = 900
)

type whatsNewView struct {
	list      widget.List
	opened    bool
	scrolled  string
	tryAgain  widget.Clickable
	browser   widget.Clickable
	update    widget.Clickable
	moreHL    widget.Clickable
	showAllHL bool
	more      map[string]*widget.Clickable
	unfolded  map[string]bool
	pics      map[string]*widget.Clickable
	big       string
	closeBig  widget.Clickable
	ops       map[image.Image]paint.ImageOp
	gap       changelog.Gap
	gapKey    string
}

func (u *UI) whatsNewGap(f changelog.Feed, have, newest string) changelog.Gap {
	v := &u.whatsNew
	first := ""
	if len(f.Releases) > 0 {
		first = f.Releases[0].Version
	}
	key := fmt.Sprintf("%s|%s|%d|%s|%s", have, newest, len(f.Releases), first, f.Before)
	if key != v.gapKey {
		v.gap, v.gapKey = changelog.Missing(f, have, newest), key
	}
	return v.gap
}

type whatsNewMode int

const (
	whatsNewAll whatsNewMode = iota
	whatsNewMissing
	whatsNewCheckout
)

func (u *UI) updateStatus() selfupdate.Status {
	if u.updates.source == nil {
		return selfupdate.Status{}
	}
	return u.updates.source.Snapshot()
}

func whatsNewModeOf(s selfupdate.Status) whatsNewMode {
	switch {
	case s.Commits > 0:
		return whatsNewCheckout
	case s.Latest != "" && (s.Available || s.Busy || s.Ready):
		return whatsNewMissing
	}
	return whatsNewAll
}

func whatsNewCount(appVersion string, s selfupdate.Status, f changelog.Fetched, gap func(changelog.Feed, string, string) changelog.Gap) string {
	if s.Commits > 0 {
		return nounCount(s.Commits, "commit", "commits")
	}
	if !f.Have || appVersion == "" || s.Latest == "" {
		return ""
	}
	g := gap(f.Feed, appVersion, s.Latest)
	n := len(g.Index) + len(g.NotOut)
	if n == 0 {
		return ""
	}
	return nounCount(n, "version", "versions")
}

func nounCount(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

func (u *UI) whatsNewFetched(refresh bool) changelog.Fetched {
	if u.whatsNewSrc == nil {
		return changelog.Fetched{Err: "bento can't read the changelog here"}
	}
	return u.whatsNewSrc.WhatsNewFeed(refresh)
}

func (u *UI) layoutWhatsNewTab(gtx layout.Context) layout.Dimensions {
	v := &u.whatsNew
	refresh := !v.opened
	v.opened = true
	u.whatsNewDrawn = true
	if v.tryAgain.Clicked(gtx) {
		refresh = true
	}
	f := u.whatsNewFetched(refresh)
	s := u.updateStatus()
	mode := whatsNewModeOf(s)
	kit.Fill(gtx, theme.Bg)
	if v.big != "" {
		return u.whatsNewBig(gtx)
	}
	if mode != whatsNewCheckout && !f.Have {
		if f.Loading || (f.Err == "" && u.whatsNewSrc != nil) {
			return u.LoadingHint(gtx, "Reading the changelog…", kit.Load{What: "the changelog", Op: "load/changelog", Place: "bento.threedots.tech"})
		}
		return u.whatsNewOffline(gtx)
	}
	blocks := u.whatsNewBlocks(gtx, mode, s, f)
	if v.list.Axis != layout.Vertical {
		v.list.Axis = layout.Vertical
	}
	return u.PageList(kit.OnPane(gtx), &v.list, len(blocks), func(gtx layout.Context, i int) layout.Dimensions {
		return layout.Inset{Left: kit.TabEdge, Right: kit.TabEdge}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(whatsNewMost))
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return blocks[i](gtx)
		})
	})
}

func (u *UI) noteWhatsNewHidden() {
	if !u.whatsNewDrawn {
		u.whatsNew.opened = false
	}
	u.whatsNewDrawn = false
}

func (u *UI) whatsNewOffline(gtx layout.Context) layout.Dimensions {
	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSizeTitle, theme.Text, "Can't reach bento.threedots.tech to read the changelog.").Layout),
			kit.Vspace(theme.PadSmall),
			layout.Rigid(u.Label(theme.FontUI, theme.TextSize, theme.TextDim, "Update still works: it downloads from the same place when it can.").Layout),
			kit.Vspace(theme.Pad*2),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.Button(gtx, &u.whatsNew.tryAgain, "btn:whats-new-try-again", "Try Again", false)
			}),
		)
	})
}

func (u *UI) whatsNewBlocks(gtx layout.Context, mode whatsNewMode, s selfupdate.Status, f changelog.Fetched) []layout.Widget {
	v := &u.whatsNew
	if v.browser.Clicked(gtx) {
		target := ""
		if mode == whatsNewMissing {
			target = s.Latest
		} else if mode == whatsNewAll {
			target = u.appVersion
		}
		u.sink.Push(core.OpenURL{URL: changelog.DocsURL(target)})
	}
	if v.update.Clicked(gtx) {
		u.pressUpdate(s)
	}
	blocks := []layout.Widget{func(gtx layout.Context) layout.Dimensions { return u.whatsNewHeader(gtx, mode, s, f) }}
	switch mode {
	case whatsNewCheckout:
		r := s.Pending
		lines := len(r.New) + len(r.Changed) + len(r.Fixed)
		if lines == 0 {
			blocks = append(blocks, u.whatsNewFoot(fmt.Sprintf("None of the %s has a Changelog line: nothing a user notices.", nounCount(s.Commits, "commit", "commits"))))
			break
		}
		blocks = append(blocks, u.whatsNewList(gtx, whatsNewLines{new: r.New, changed: r.Changed, fixed: r.Fixed}),
			u.whatsNewFoot(fmt.Sprintf("%s from %s; a commit without one changes nothing a user notices.", nounCount(lines, "Changelog line", "Changelog lines"), nounCount(s.Commits, "commit", "commits"))))
	case whatsNewMissing:
		g := u.whatsNewGap(f.Feed, u.appVersion, s.Latest)
		if v.moreHL.Clicked(gtx) {
			v.showAllHL = true
		}
		list := whatsNewLines{highlights: g.Highlights, moreHighlights: len(g.MoreHighlights), new: g.New, changed: g.Changed, fixed: g.Fixed, versions: true}
		if v.showAllHL {
			list.highlights, list.moreHighlights = append(slices.Clone(g.Highlights), g.MoreHighlights...), 0
		}
		foot := "Before these comes " + u.appVersion + ", yours."
		if g.BeforeChangelog && g.Before != "" {
			foot += fmt.Sprintf(" 0.1.0 to %s came out before the changelog.", g.Before)
		}
		blocks = append(blocks, func(gtx layout.Context) layout.Dimensions { return u.whatsNewIndex(gtx, g.Index, g.NotOut, "", "") },
			u.whatsNewList(gtx, list), u.whatsNewFoot(foot))
	default:
		f.Feed.Sort()
		blocks = append(blocks, func(gtx layout.Context) layout.Dimensions {
			return u.whatsNewIndex(gtx, f.Feed.Releases, nil, u.appVersion, f.Feed.Before)
		})
		yours := -1
		for i, r := range f.Feed.Releases {
			if r.Version == u.appVersion && i > 0 {
				yours = len(blocks)
			}
			blocks = append(blocks, u.whatsNewRelease(gtx, r)...)
		}
		if yours >= 0 && v.scrolled != u.appVersion {
			v.scrolled = u.appVersion
			v.list.Position.First, v.list.Position.Offset = yours, 0
		}
	}
	return append(blocks, layout.Spacer{Height: kit.TabFoot}.Layout)
}

func (u *UI) whatsNewHeader(gtx layout.Context, mode whatsNewMode, s selfupdate.Status, f changelog.Fetched) layout.Dimensions {
	v := &u.whatsNew
	var words string
	switch mode {
	case whatsNewMissing:
		words = fmt.Sprintf("You have %s. %s is out.", u.appVersion, s.Latest)
		if g := u.whatsNewGap(f.Feed, u.appVersion, s.Latest); len(g.Index)+len(g.NotOut) > 1 {
			words = fmt.Sprintf("You have %s. %d versions are out since.", u.appVersion, len(g.Index)+len(g.NotOut))
		}
	case whatsNewCheckout:
		words = fmt.Sprintf("The next release, not out yet: %s on origin/main.", nounCount(s.Commits, "new commit", "new commits"))
	default:
		words = "Every version of bento."
		if u.appVersion != "" {
			words = "You have " + u.appVersion + ", the newest."
		}
	}
	return layout.Inset{Top: kit.TabTop}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.TabHeadView(gtx, kit.TabHead{ID: "whats-new", Title: "What's new", Lead: words, Actions: func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if mode == whatsNewCheckout {
						return layout.Dimensions{}
					}
					return u.Link(gtx, &v.browser, "btn:whats-new-browser", "Open in Browser")
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if mode == whatsNewAll {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: theme.Pad * 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.whatsNewUpdateButton(gtx, s) })
				}),
			)
		}})
	})
}

func (u *UI) whatsNewUpdateButton(gtx layout.Context, s selfupdate.Status) layout.Dimensions {
	v := &u.whatsNew
	switch {
	case s.Busy:
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.Spinner(theme.TextDim)),
			kit.Hspace(6),
			layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSize, theme.TextDim, s.Stage).Layout),
		)
	case s.Ready:
		return u.Button(gtx, &v.update, "btn:whats-new-update", "Restart to Update", true)
	case s.Available || s.Error != "":
		label := "Update"
		if s.Error != "" {
			label = "Retry Update"
		}
		return u.Button(gtx, &v.update, "btn:whats-new-update", label, true)
	}
	return layout.Dimensions{}
}

func (u *UI) whatsNewIndex(gtx layout.Context, rs []changelog.Release, notOut []string, yours, before string) layout.Dimensions {
	type row struct {
		v, date, what string
		mine, faint   bool
	}
	var rows []row
	for _, n := range notOut {
		rows = append(rows, row{v: n, what: n + "'s notes aren't out yet", faint: true})
	}
	for _, r := range rs {
		rows = append(rows, row{v: r.Version, date: whatsNewDay(r.Date, u.now), what: r.TLDR, mine: r.Version == yours})
	}
	if before != "" {
		rows = append(rows, row{v: "0.1.0 to " + before, what: "Released before the changelog", faint: true})
	}
	line := func(top, bottom unit.Dp, v, date, what, end layout.Widget) layout.FlexChild {
		col := func(f layout.Widget) layout.FlexChild {
			return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(whatsNewColumn), gtx.Dp(whatsNewColumn)
				return f(gtx)
			})
		}
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.Pad * 2, Right: theme.Pad * 2, Top: top, Bottom: bottom}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Baseline}.Layout(gtx, col(v), col(date), layout.Flexed(1, what), layout.Rigid(end))
			})
		})
	}
	nothing := func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{} }
	head := func(s string) layout.Widget {
		return u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, s).Layout
	}
	children := []layout.FlexChild{line(10, 6, head("Version"), head("Released"), head("What you get"), nothing)}
	for _, r := range rows {
		ink, end := theme.Text, nothing
		if r.faint {
			ink = theme.TextDim
		}
		if r.mine {
			end = u.whatsNewEnd("yours")
		}
		children = append(children, layout.Rigid(whatsNewHair),
			line(9, 9, u.whatsNewText(theme.FontUI, theme.TextSize, ink, r.v), u.whatsNewText(theme.FontUI, theme.TextSize, theme.TextDim, r.date),
				u.whatsNewText(theme.FontUI, theme.TextSize, ink, r.what), end))
	}
	return layout.Inset{Top: kit.TabHeadGap}.Layout(gtx, u.Area("whats-new:index", func(gtx layout.Context) layout.Dimensions {
		return kit.Group(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})
	}))
}

func whatsNewHair(gtx layout.Context) layout.Dimensions {
	return layout.Inset{Left: theme.Pad * 2, Right: theme.Pad * 2}.Layout(gtx, kit.Hline(kit.PaneRowHair()))
}

func (u *UI) whatsNewRelease(gtx layout.Context, r changelog.Release) []layout.Widget {
	out := []layout.Widget{func(gtx layout.Context) layout.Dimensions { return u.whatsNewVersion(gtx, r) }}
	if r.Empty() {
		return append(out, u.whatsNewFoot("Nothing you'll notice."))
	}
	tag := func(ls []changelog.Line) []changelog.Line {
		out := make([]changelog.Line, len(ls))
		for i, l := range ls {
			l.Version = r.Version
			out[i] = l
		}
		return out
	}
	return append(out, u.whatsNewList(gtx, whatsNewLines{key: r.Version, highlights: tag(r.Highlights), new: tag(r.New), changed: tag(r.Changed), fixed: tag(r.Fixed)}))
}

type whatsNewLines struct {
	key                 string
	highlights          []changelog.Line
	moreHighlights      int
	new, changed, fixed []changelog.Line
	versions            bool
}

func (u *UI) whatsNewHighlights(ls whatsNewLines) layout.Widget {
	figure := func(l changelog.Line) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			w := gtx.Constraints.Max.X
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if l.Shot == nil || l.Version == "" {
						return layout.Dimensions{}
					}
					return layout.Inset{Bottom: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.whatsNewPicture(gtx, l, image.Pt(w, w*10/16)) })
				}),
				layout.Rigid(u.whatsNewText(theme.FontUIBold, theme.TextSize, theme.Text, l.Headline)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if l.Detail == "" {
						return layout.Dimensions{}
					}
					return layout.Inset{Top: 2}.Layout(gtx, u.NoteColour(l.Detail, theme.TextDim))
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !ls.versions || l.Version == "" {
						return layout.Dimensions{}
					}
					return layout.Inset{Top: theme.PadSmall}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, l.Version).Layout)
				}),
			)
		}
	}
	var rows []layout.FlexChild
	for start := 0; start < len(ls.highlights); start += whatsNewPerRow {
		row := ls.highlights[start:min(start+whatsNewPerRow, len(ls.highlights))]
		if start > 0 {
			rows = append(rows, kit.Vspace(20))
		}
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gap := gtx.Dp(theme.Pad * 2)
			w := (gtx.Constraints.Max.X - (whatsNewPerRow-1)*gap) / whatsNewPerRow
			children := make([]layout.FlexChild, 0, 2*len(row))
			for i, l := range row {
				if i > 0 {
					children = append(children, kit.Hspace(theme.Pad*2))
				}
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
					return figure(l)(gtx)
				}))
			}
			return layout.Flex{}.Layout(gtx, children...)
		}))
	}
	if ls.moreHighlights > 0 {
		rows = append(rows, kit.Vspace(14), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = 0
			return u.Link(gtx, &u.whatsNew.moreHL, "btn:whats-new-more-highlights", nounCount(ls.moreHighlights, "more highlight", "more highlights"))
		}))
	}
	return func(gtx layout.Context) layout.Dimensions {
		return kit.Group(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(theme.Pad*2).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
			})
		})
	}
}

func (u *UI) whatsNewList(gtx layout.Context, ls whatsNewLines) layout.Widget {
	var rows []layout.FlexChild
	add := func(w layout.Widget) {
		if len(rows) > 0 {
			rows = append(rows, layout.Rigid(whatsNewHair))
		}
		rows = append(rows, layout.Rigid(w))
	}
	link := func(c *widget.Clickable, id, words string) {
		add(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.Pad * 2, Right: theme.Pad * 2, Top: 10, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = 0
				return u.Link(gtx, c, id, words)
			})
		})
	}
	for i, lines := range [][]changelog.Line{ls.new, ls.changed, ls.fixed} {
		if len(lines) == 0 {
			continue
		}
		kind := changelog.Kinds[i]
		id := ls.key + "/" + kind
		more := u.whatsNewMore(id)
		if more.Clicked(gtx) {
			if u.whatsNew.unfolded == nil {
				u.whatsNew.unfolded = map[string]bool{}
			}
			u.whatsNew.unfolded[id] = true
		}
		shown := lines
		if len(lines) > whatsNewFoldAfter && !u.whatsNew.unfolded[id] {
			shown = lines[:whatsNewFoldAfter]
		}
		for k, l := range shown {
			said := ""
			if k == 0 {
				said = kind
			}
			add(func(gtx layout.Context) layout.Dimensions { return u.whatsNewLine(gtx, l, said, ls.versions) })
		}
		if rest := len(lines) - len(shown); rest > 0 {
			link(more, "btn:whats-new-more:"+id, fmt.Sprintf("%d more %s", rest, strings.ToLower(kind)))
		}
	}
	return func(gtx layout.Context) layout.Dimensions {
		top := kit.TabSectionGap
		if ls.key != "" {
			top = 0
		}
		return layout.Inset{Top: top}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			var parts []layout.FlexChild
			if len(ls.highlights) > 0 {
				parts = append(parts, layout.Rigid(u.whatsNewHighlights(ls)))
			}
			if len(rows) > 0 {
				if len(parts) > 0 {
					parts = append(parts, kit.Vspace(theme.Pad*2))
				}
				parts = append(parts, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return kit.Group(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
					})
				}))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, parts...)
		})
	}
}

func (u *UI) whatsNewVersion(gtx layout.Context, r changelog.Release) layout.Dimensions {
	day := whatsNewDay(r.Date, u.now)
	if r.Version == u.appVersion {
		day += ", yours"
	}
	return layout.Inset{Top: kit.TabSectionGap, Bottom: kit.TabSectionFoot}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(u.Area("whats-new:"+r.Version, u.Label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, r.Version).Layout)),
			kit.Hspace(theme.Pad),
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, day).Layout),
		)
	})
}

func whatsNewDay(date string, now time.Time) string {
	d, err := time.Parse(time.DateOnly, date)
	switch {
	case err != nil:
		return date
	case d.Year() != now.Year():
		return d.Format("Jan 2, 2006")
	}
	return d.Format("Jan 2")
}

func (u *UI) whatsNewMore(id string) *widget.Clickable {
	v := &u.whatsNew
	if v.more == nil {
		v.more = map[string]*widget.Clickable{}
	}
	c := v.more[id]
	if c == nil {
		c = new(widget.Clickable)
		v.more[id] = c
	}
	return c
}

func (u *UI) whatsNewLine(gtx layout.Context, l changelog.Line, kind string, version bool) layout.Dimensions {
	return layout.Inset{Left: theme.Pad * 2, Right: theme.Pad * 2, Top: 12, Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		words := func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if kind == "" {
						return layout.Dimensions{}
					}
					return layout.Inset{Bottom: 3}.Layout(gtx, u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, kind).Layout)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					headline := u.whatsNewText(theme.FontUI, theme.TextSize, theme.Text, l.Headline)
					if !version || l.Version == "" {
						return headline(gtx)
					}
					return layout.Flex{Alignment: layout.Baseline}.Layout(gtx, layout.Flexed(1, headline), layout.Rigid(u.whatsNewEnd(l.Version)))
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if l.Detail == "" {
						return layout.Dimensions{}
					}
					return layout.Inset{Top: 2}.Layout(gtx, u.NoteColour(l.Detail, theme.TextDim))
				}),
			)
		}
		if l.Shot == nil || l.Version == "" {
			return words(gtx)
		}
		w := min(gtx.Dp(whatsNewThumb), gtx.Constraints.Max.X)
		picture := func(gtx layout.Context) layout.Dimensions { return u.whatsNewPicture(gtx, l, image.Pt(w, w*10/16)) }
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(words), kit.Vspace(theme.PadSmall+2), layout.Rigid(picture))
	})
}

func (u *UI) whatsNewText(f font.Font, size unit.Sp, c color.NRGBA, s string) layout.Widget {
	l := u.Label(f, size, c, s)
	l.MaxLines = 0
	return l.Layout
}

func (u *UI) whatsNewEnd(word string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Point{}
		return layout.Inset{Left: theme.Pad * 2}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, word).Layout)
	}
}

func (u *UI) whatsNewFoot(words string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 14}.Layout(gtx, u.NoteColour(words, theme.TextDim))
	}
}

func (u *UI) whatsNewPictureURL(l changelog.Line) string {
	if theme.Current() == theme.Light && u.RemoteImages != nil {
		light := changelog.PictureURL(l.Version, *l.Shot, "light")
		if pic, ok := u.RemoteImages.RemoteImage(light); !ok || pic.Image != nil {
			if ok {
				return light
			}
		}
	}
	return changelog.PictureURL(l.Version, *l.Shot, "dark")
}

func (u *UI) whatsNewPicture(gtx layout.Context, l changelog.Line, size image.Point) layout.Dimensions {
	if u.RemoteImages == nil {
		return layout.Dimensions{}
	}
	url := u.whatsNewPictureURL(l)
	pic, ok := u.RemoteImages.RemoteImage(url)
	if ok && pic.Image == nil {
		return layout.Dimensions{}
	}
	c := u.whatsNewPic(url)
	if c.Clicked(gtx) && pic.Image != nil {
		u.whatsNew.big = url
	}
	return u.Area("btn:whats-new-pic:"+url, func(gtx layout.Context) layout.Dimensions {
		return c.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			border := theme.BorderLight
			if c.Hovered() && pic.Image != nil {
				border = theme.Accent
			}
			return widget.Border{Color: border, CornerRadius: 6, Width: 1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				box := image.Rectangle{Max: size}
				defer clip.UniformRRect(box, gtx.Dp(6)).Push(gtx.Ops).Pop()
				kit.FillRect(gtx, size, theme.SurfaceRaised)
				if pic.Image != nil {
					b := pic.Image.Bounds()
					scale := max(float32(size.X)/float32(b.Dx()), float32(size.Y)/float32(b.Dy()))
					gtx := gtx
					gtx.Constraints = layout.Exact(image.Pt(int(float32(b.Dx())*scale), int(float32(b.Dy())*scale)))
					widget.Image{Src: u.whatsNewOp(pic.Image), Fit: widget.Fill}.Layout(gtx)
				}
				return layout.Dimensions{Size: size}
			})
		})
	})(gtx)
}

func (u *UI) whatsNewPic(url string) *widget.Clickable {
	v := &u.whatsNew
	if v.pics == nil {
		v.pics = map[string]*widget.Clickable{}
	}
	c := v.pics[url]
	if c == nil {
		c = new(widget.Clickable)
		v.pics[url] = c
	}
	return c
}

func (u *UI) whatsNewOp(img image.Image) paint.ImageOp {
	v := &u.whatsNew
	if v.ops == nil || len(v.ops) > 64 {
		v.ops = map[image.Image]paint.ImageOp{}
	}
	o, ok := v.ops[img]
	if !ok {
		o = paint.NewImageOp(img)
		o.Filter = paint.FilterLinear
		v.ops[img] = o
	}
	return o
}

func (u *UI) whatsNewBig(gtx layout.Context) layout.Dimensions {
	v := &u.whatsNew
	if v.closeBig.Clicked(gtx) {
		v.big = ""
	}
	pic, ok := u.RemoteImages.RemoteImage(v.big)
	if !ok || pic.Image == nil {
		v.big = ""
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
	return v.closeBig.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		kit.Fill(gtx, theme.Bg)
		return layout.UniformInset(theme.Pad*2).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return widget.Image{Src: u.whatsNewOp(pic.Image), Fit: widget.ScaleDown, Scale: 1 / gtx.Metric.PxPerDp}.Layout(gtx)
					})
				}),
				kit.Vspace(theme.Pad),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Esc or a click closes it").Layout),
			)
		})
	})
}
