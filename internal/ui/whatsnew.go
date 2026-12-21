package ui

import (
	"fmt"
	"image"
	"strings"

	"image/color"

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

const whatsNewFoldAfter = 10

const whatsNewThumb unit.Dp = 220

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
	return layout.Inset{Left: theme.Pad * 3, Right: theme.Pad * 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.PageList(gtx, &v.list, len(blocks), func(gtx layout.Context, i int) layout.Dimensions {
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
	pad := layout.Spacer{Height: theme.Pad * 2}.Layout
	blocks := []layout.Widget{pad, func(gtx layout.Context) layout.Dimensions { return u.whatsNewHeader(gtx, mode, s) }, pad}
	switch mode {
	case whatsNewCheckout:
		r := s.Pending
		blocks = append(blocks, u.whatsNewGroups(gtx, "", r.New, r.Changed, r.Fixed, false)...)
		lines := len(r.New) + len(r.Changed) + len(r.Fixed)
		if lines == 0 {
			blocks = append(blocks, u.whatsNewFoot(fmt.Sprintf("None of the %s has a Changelog line: nothing a user notices.", nounCount(s.Commits, "commit", "commits"))))
		} else {
			blocks = append(blocks, u.whatsNewFoot(fmt.Sprintf("%s from %s; a commit without one changes nothing a user notices.", nounCount(lines, "Changelog line", "Changelog lines"), nounCount(s.Commits, "commit", "commits"))))
		}
	case whatsNewMissing:
		g := u.whatsNewGap(f.Feed, u.appVersion, s.Latest)
		blocks = append(blocks, func(gtx layout.Context) layout.Dimensions { return u.whatsNewIndex(gtx, g.Index, g.NotOut, "", "") })
		hl := g.Highlights
		if v.moreHL.Clicked(gtx) {
			v.showAllHL = true
		}
		if v.showAllHL {
			hl = append(append([]changelog.Line{}, g.Highlights...), g.MoreHighlights...)
		}
		blocks = append(blocks, u.whatsNewHighlights(hl, true)...)
		if !v.showAllHL && len(g.MoreHighlights) > 0 {
			blocks = append(blocks, func(gtx layout.Context) layout.Dimensions {
				return u.Link(gtx, &v.moreHL, "btn:whats-new-more-highlights", fmt.Sprintf("%s ↓", nounCount(len(g.MoreHighlights), "more highlight", "more highlights")))
			})
		}
		blocks = append(blocks, u.whatsNewGroups(gtx, "", g.New, g.Changed, g.Fixed, true)...)
		foot := u.appVersion + ", yours"
		if g.BeforeChangelog && g.Before != "" {
			foot += fmt.Sprintf(" · 0.1.0 to %s came before the changelog", g.Before)
		}
		blocks = append(blocks, u.whatsNewFoot(foot))
	default:
		f.Feed.Sort()
		blocks = append(blocks, func(gtx layout.Context) layout.Dimensions {
			return u.whatsNewIndex(gtx, f.Feed.Releases, nil, u.appVersion, f.Feed.Before)
		})
		yours := -1
		for _, r := range f.Feed.Releases {
			if r.Version == u.appVersion {
				yours = len(blocks)
			}
			blocks = append(blocks, u.whatsNewRelease(gtx, r)...)
		}
		if yours >= 0 && v.scrolled != u.appVersion {
			v.scrolled = u.appVersion
			v.list.Position.First, v.list.Position.Offset = yours, 0
		}
	}
	return append(blocks, layout.Spacer{Height: theme.Pad * 4}.Layout)
}

func (u *UI) whatsNewHeader(gtx layout.Context, mode whatsNewMode, s selfupdate.Status) layout.Dimensions {
	v := &u.whatsNew
	var words string
	switch mode {
	case whatsNewMissing:
		words = fmt.Sprintf("You have %s · %s is out", u.appVersion, s.Latest)
	case whatsNewCheckout:
		words = fmt.Sprintf("Next release, not out yet · %s on origin/main", nounCount(s.Commits, "new commit", "new commits"))
	default:
		if u.appVersion != "" {
			words = fmt.Sprintf("You have %s, the newest", u.appVersion)
		} else {
			words = "Every version of bento"
		}
	}
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			kit.FillRoundRect(gtx, gtx.Constraints.Min, theme.Selected, gtx.Dp(4))
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(theme.Pad).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, u.Label(theme.FontUIMedium, theme.TextSize, theme.Text, words).Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if mode == whatsNewCheckout {
							return layout.Dimensions{}
						}
						return u.Link(gtx, &v.browser, "btn:whats-new-browser", "Open in Browser")
					}),
					kit.Hspace(theme.Pad),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if mode == whatsNewAll {
							return layout.Dimensions{}
						}
						return u.whatsNewUpdateButton(gtx, s)
					}),
				)
			})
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
		return u.Button(gtx, &v.update, "btn:whats-new-update", label, false)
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
		rows = append(rows, row{v: r.Version, date: r.Date, what: r.TLDR, mine: r.Version == yours})
	}
	if before != "" {
		rows = append(rows, row{v: "0.1.0 – " + before, what: "Released before the changelog", faint: true})
	}
	col := func(gtx layout.Context, w unit.Dp, f layout.Widget) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(w), gtx.Dp(w)
			return f(gtx)
		})
	}
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{}.Layout(gtx,
				col(gtx, 110, u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "Version").Layout),
				col(gtx, 110, u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "Released").Layout),
				layout.Flexed(1, u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "What you get").Layout),
			)
		}),
		kit.Vspace(theme.PadSmall),
		layout.Rigid(kit.Hline(theme.Border)),
	}
	for _, r := range rows {
		r := r
		ink := theme.Text
		if r.faint {
			ink = theme.TextDim
		}
		children = append(children,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: theme.PadSmall + 2, Bottom: theme.PadSmall + 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{}.Layout(gtx,
						col(gtx, 110, u.Label(theme.FontMono, theme.TextSizeMono, ink, r.v).Layout),
						col(gtx, 110, u.Label(theme.FontUI, theme.TextSize, theme.TextDim, r.date).Layout),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							if !r.mine {
								return u.whatsNewText(theme.FontUI, theme.TextSize, ink, r.what)(gtx)
							}
							return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
								layout.Flexed(1, u.whatsNewText(theme.FontUI, theme.TextSize, ink, r.what)),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.whatsNewChip(gtx, "yours") }),
							)
						}),
					)
				})
			}),
			layout.Rigid(kit.Hline(theme.Border)),
		)
	}
	return layout.Inset{Bottom: theme.Pad * 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (u *UI) whatsNewRelease(gtx layout.Context, r changelog.Release) []layout.Widget {
	head := func(gtx layout.Context) layout.Dimensions {
		date := r.Date
		if r.Version == u.appVersion {
			date += " · yours"
		}
		return layout.Inset{Top: theme.Pad * 2, Bottom: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(u.Label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, r.Version).Layout),
				kit.Hspace(theme.Pad),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, date).Layout),
			)
		})
	}
	out := []layout.Widget{head}
	hl := make([]changelog.Line, len(r.Highlights))
	for i, l := range r.Highlights {
		l.Version = r.Version
		hl[i] = l
	}
	out = append(out, u.whatsNewHighlights(hl, false)...)
	tag := func(ls []changelog.Line) []changelog.Line {
		out := make([]changelog.Line, len(ls))
		for i, l := range ls {
			l.Version = r.Version
			out[i] = l
		}
		return out
	}
	out = append(out, u.whatsNewGroups(gtx, r.Version, tag(r.New), tag(r.Changed), tag(r.Fixed), false)...)
	if r.Empty() {
		out = append(out, u.whatsNewFoot("Nothing you'll notice."))
	}
	return out
}

func (u *UI) whatsNewHighlights(hl []changelog.Line, chips bool) []layout.Widget {
	var out []layout.Widget
	for start := 0; start < len(hl); start += 3 {
		row := hl[start:min(start+3, len(hl))]
		out = append(out, func(gtx layout.Context) layout.Dimensions {
			gap := gtx.Dp(theme.Pad * 2)
			w := (gtx.Constraints.Max.X - 2*gap) / 3
			children := make([]layout.FlexChild, 0, 6)
			for i, l := range row {
				l := l
				if i > 0 {
					children = append(children, layout.Rigid(layout.Spacer{Width: unit.Dp(float32(gap) / gtx.Metric.PxPerDp)}.Layout))
				}
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
					return u.whatsNewFigure(gtx, l, chips)
				}))
			}
			return layout.Inset{Bottom: theme.Pad * 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{}.Layout(gtx, children...)
			})
		})
	}
	return out
}

func (u *UI) whatsNewFigure(gtx layout.Context, l changelog.Line, chip bool) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if l.Shot == nil || l.Version == "" {
				return layout.Dimensions{}
			}
			w := gtx.Constraints.Max.X
			return u.whatsNewPicture(gtx, l, image.Pt(w, w*10/16))
		}),
		kit.Vspace(theme.PadSmall+2),
		layout.Rigid(u.whatsNewText(theme.FontUIBold, theme.TextSize, theme.Text, l.Headline)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if l.Detail == "" {
				return layout.Dimensions{}
			}
			return u.whatsNewText(theme.FontUI, theme.TextSizeNote, theme.TextDim, l.Detail)(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !chip || l.Version == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Top: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.whatsNewChip(gtx, l.Version) })
		}),
	)
}

func (u *UI) whatsNewGroups(gtx layout.Context, key string, groups ...any) []layout.Widget {
	lists := [3][]changelog.Line{}
	chips := false
	for i, g := range groups {
		switch x := g.(type) {
		case []changelog.Line:
			lists[i] = x
		case bool:
			chips = x
		}
	}
	var out []layout.Widget
	for k, kind := range changelog.Kinds {
		lines := lists[k]
		if len(lines) == 0 {
			continue
		}
		id := key + "/" + kind
		shown := lines
		folded := len(lines) > whatsNewFoldAfter && !u.whatsNew.unfolded[id]
		if folded {
			shown = lines[:whatsNewFoldAfter]
		}
		more := u.whatsNewMore(id)
		if more.Clicked(gtx) {
			if u.whatsNew.unfolded == nil {
				u.whatsNew.unfolded = map[string]bool{}
			}
			u.whatsNew.unfolded[id] = true
		}
		kind, shown, rest := kind, shown, len(lines)-len(shown)
		out = append(out, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(kit.Hline(theme.Border)),
				kit.Vspace(theme.PadSmall+2),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(90), gtx.Dp(90)
							return u.Label(theme.FontUIMedium, theme.TextSize, theme.TextDim, kind).Layout(gtx)
						}),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							children := make([]layout.FlexChild, 0, len(shown)+1)
							for _, l := range shown {
								l := l
								children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.whatsNewLine(gtx, l, chips) }))
							}
							if rest > 0 {
								children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return layout.Inset{Bottom: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
										return u.Link(gtx, more, "btn:whats-new-more:"+id, fmt.Sprintf("%d more %s ↓", rest, strings.ToLower(kind)))
									})
								}))
							}
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
						}),
					)
				}),
			)
		})
	}
	return out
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

func (u *UI) whatsNewLine(gtx layout.Context, l changelog.Line, chip bool) layout.Dimensions {
	return layout.Inset{Bottom: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !chip || l.Version == "" {
					return u.whatsNewText(theme.FontUI, theme.TextSize, theme.Text, l.Headline)(gtx)
				}
				return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
					layout.Flexed(1, u.whatsNewText(theme.FontUI, theme.TextSize, theme.Text, l.Headline)),
					kit.Hspace(theme.Pad),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.whatsNewChip(gtx, l.Version) }),
				)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if l.Detail == "" {
					return layout.Dimensions{}
				}
				return u.whatsNewText(theme.FontUI, theme.TextSizeNote, theme.TextDim, l.Detail)(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if l.Shot == nil || l.Version == "" {
					return layout.Dimensions{}
				}
				w := min(gtx.Dp(whatsNewThumb), gtx.Constraints.Max.X)
				return layout.Inset{Top: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.whatsNewPicture(gtx, l, image.Pt(w, w*10/16))
				})
			}),
		)
	})
}

func (u *UI) whatsNewText(f font.Font, size unit.Sp, c color.NRGBA, s string) layout.Widget {
	l := u.Label(f, size, c, s)
	l.MaxLines = 0
	return l.Layout
}

func (u *UI) whatsNewChip(gtx layout.Context, text string) layout.Dimensions {
	gtx.Constraints.Min = image.Point{}
	return widget.Border{Color: theme.BorderLight, CornerRadius: 3, Width: 1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 4, Right: 4}.Layout(gtx, u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, text).Layout)
	})
}

func (u *UI) whatsNewFoot(words string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(kit.Hline(theme.Border)),
			kit.Vspace(theme.PadSmall+2),
			layout.Rigid(u.whatsNewText(theme.FontUI, theme.TextSizeNote, theme.TextDim, words)),
		)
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
